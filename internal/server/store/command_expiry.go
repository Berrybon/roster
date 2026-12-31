package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

// Befehle, die nie beim Agenten ankommen oder nie zurückmelden, blieben bisher für
// immer „wartet“/„läuft“ – und ein Neustart für ein Notebook im Urlaub lief Tage später
// doch noch. Jetzt verfallen sie:
//
//   - pending länger als CommandQueueTTL  → expired (wird nie mehr zugestellt)
//   - sent ohne Ergebnis länger als CommandRunTimeout → timeout (ein spät eintreffendes
//     Ergebnis überschreibt den Status wieder mit done)
const (
	CommandExpired = "expired"
	CommandTimeout = "timeout"
)

// Befehle, die bewusst auf ein Gerät warten dürfen, das gerade offline ist
// (Sammelaktionen, Wartung, Sicherheitsreaktionen).
var queueLong = map[string]bool{
	"run_script": true, "run_flow": true, "scan_updates": true, "install_updates": true,
	"install_package": true, "uninstall_software": true, "compliance_scan": true, "rootcheck_now": true, "scan_images": true,
	"fim_rescan": true, "fim_reset": true, "block_ip": true, "unblock_ip": true,
	"lock_user": true, "unlock_user": true, "proxmox_backup": true, "proxmox_prune": true,
	"network_scan": true, "update_apps": true, "docker_update": true, "update_agent": true,
}

// Zustandsänderungen, die verspätet mehr schaden als nützen.
var queueShort = map[string]bool{
	"reboot": true, "service_control": true, "process_kill": true, "set_resolution": true,
	"docker_start": true, "docker_stop": true, "docker_restart": true,
	"proxmox_start": true, "proxmox_stop": true, "proxmox_shutdown": true, "proxmox_reboot": true,
	"wake_lan": true,
}

// Befehle, die lange laufen dürfen, bevor „keine Rückmeldung“ gilt.
var runLong = map[string]bool{
	"run_flow": true, "install_updates": true, "install_package": true, "uninstall_software": true, "scan_updates": true,
	"proxmox_backup": true, "proxmox_prune": true, "scan_images": true, "network_scan": true,
	"compliance_scan": true, "rootcheck_now": true,
	// Dateiübertragungen bis 4 GB und Verzeichnis-Scans großer Platten.
	"read_file": true, "write_file": true, "dir_usage": true, "update_apps": true,
	"docker_update": true,
}

// CommandQueueTTL: so lange darf ein Befehl auf die Zustellung warten. Alles, was nicht
// ausdrücklich warten darf, ist eine Abfrage, auf die jemand in der Oberfläche wartet.
func CommandQueueTTL(typ string) time.Duration {
	switch {
	case queueLong[typ]:
		return 72 * time.Hour
	case queueShort[typ]:
		return time.Hour
	default:
		return 15 * time.Minute
	}
}

// CommandRunTimeout: so lange nach der Zustellung wartet der Server auf ein Ergebnis.
func CommandRunTimeout(typ string) time.Duration {
	switch {
	case runLong[typ]:
		return 24 * time.Hour
	case typ == "run_script":
		return 6 * time.Hour
	default:
		return time.Hour
	}
}

// RetryableCommand: Typen, die „Erneut ausführen“ anbieten – alle mit der Berechtigung
// „Geräte bedienen“ auslösbar und ohne Bezug auf einen anderen Datensatz (Lauf, Sperre …).
func RetryableCommand(typ string) bool {
	switch typ {
	case "run_script", "scan_updates", "install_updates", "install_package", "uninstall_software", "reboot",
		"compliance_scan", "rootcheck_now", "scan_images", "fim_rescan", "update_apps", "docker_update", "update_agent":
		return true
	}
	return false
}

// ExpireCommands markiert überfällige offene Befehle und liefert für jeden ein
// synthetisches Ergebnis (Exit -1), damit Abläufe, Sperren usw. ihn als fehlgeschlagen
// abschließen können.
func (s *Store) ExpireCommands(ctx context.Context, now time.Time) ([]shared.CommandResult, error) {
	type open struct {
		id, typ, status string
		created         time.Time
		sent            sql.NullTime
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, type, status, created_at, sent_at FROM commands WHERE status IN ('pending', 'sent')`)
	if err != nil {
		return nil, err
	}
	var list []open
	for rows.Next() {
		var o open
		if err := rows.Scan(&o.id, &o.typ, &o.status, &o.created, &o.sent); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var out []shared.CommandResult
	for _, o := range list {
		var status, msg string
		switch {
		case o.status == "pending" && now.Sub(o.created) > CommandQueueTTL(o.typ):
			status = CommandExpired
			msg = "Nicht zugestellt: Das Gerät hat sich bis zum Ablauf (" + humanDur(CommandQueueTTL(o.typ)) + ") nicht gemeldet. Der Befehl wird nicht mehr ausgeführt."
		case o.status == "sent" && o.sent.Valid && now.Sub(o.sent.Time) > CommandRunTimeout(o.typ):
			status = CommandTimeout
			msg = "Keine Rückmeldung vom Agenten innerhalb von " + humanDur(CommandRunTimeout(o.typ)) + " nach der Zustellung."
		default:
			continue
		}
		res, _ := json.Marshal(map[string]any{"exit_code": -1, "output": msg})
		r, err := s.db.ExecContext(ctx, s.rebind(`UPDATE commands SET status=?, result=? WHERE id=? AND status=?`),
			status, string(res), o.id, o.status)
		if err != nil {
			return out, err
		}
		if n, _ := r.RowsAffected(); n == 1 {
			out = append(out, shared.CommandResult{CommandID: o.id, ExitCode: -1, Output: msg, RanAt: now})
		}
	}
	return out, nil
}

// CommandForRetry liefert Gerät, Typ, Label und Inhalt eines Befehls zum erneuten Einreihen.
func (s *Store) CommandForRetry(ctx context.Context, id string) (deviceID, typ, label string, payload map[string]any, err error) {
	var raw string
	err = s.db.QueryRowContext(ctx, s.rebind(`SELECT device_id, type, payload FROM commands WHERE id=?`), id).
		Scan(&deviceID, &typ, &raw)
	if err == sql.ErrNoRows {
		return "", "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", "", nil, err
	}
	_ = json.Unmarshal([]byte(raw), &payload)
	label, _ = payload["label"].(string)
	delete(payload, "label")
	return deviceID, typ, label, payload, nil
}

func humanDur(d time.Duration) string {
	if d >= time.Hour {
		h := int(d / time.Hour)
		if h == 1 {
			return "1 Stunde"
		}
		return strconv.Itoa(h) + " Stunden"
	}
	return strconv.Itoa(int(d/time.Minute)) + " Minuten"
}

// HasOpenCommand: Hat das Gerät einen noch nicht abgeschlossenen Befehl dieses Typs?
func (s *Store) HasOpenCommand(ctx context.Context, deviceID, typ string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM commands WHERE device_id=? AND type=? AND status IN ('pending', 'sent')`), deviceID, typ).Scan(&n)
	return n > 0, err
}
