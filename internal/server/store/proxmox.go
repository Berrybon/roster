package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/shared"
)

// proxmoxHostCols sind die Spalten ohne Token-Secret.
const proxmoxHostCols = `id, name, base_url, token_id, verify_tls, monitor, monitor_rules, monitor_status,
	monitor_output, monitor_error, monitor_at, pve_version, guests`

func scanProxmoxHost(sc interface{ Scan(...any) error }, h *model.ProxmoxHost, extra ...any) error {
	var rules, guests string
	var at sql.NullTime
	dest := []any{&h.ID, &h.Name, &h.BaseURL, &h.TokenID, &h.VerifyTLS, &h.Monitor, &rules, &h.MonitorStatus,
		&h.MonitorOutput, &h.MonitorError, &at, &h.PVEVersion, &guests}
	if err := sc.Scan(append(dest, extra...)...); err != nil {
		return err
	}
	h.MonitorRules = model.ProxmoxMonitorRules{MaxAgeHours: 26, IncludeStopped: true, RequireJob: true}
	if rules != "" {
		_ = json.Unmarshal([]byte(rules), &h.MonitorRules)
	}
	if guests != "" {
		_ = json.Unmarshal([]byte(guests), &h.Guests)
	}
	if at.Valid {
		t := at.Time
		h.MonitorAt = &t
	}
	return nil
}

// ListProxmoxHosts liefert alle Proxmox-Hosts (ohne Token-Secret).
func (s *Store) ListProxmoxHosts(ctx context.Context) ([]model.ProxmoxHost, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT `+proxmoxHostCols+` FROM proxmox_hosts ORDER BY name, base_url`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ProxmoxHost
	for rows.Next() {
		var h model.ProxmoxHost
		if err := scanProxmoxHost(rows, &h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// GetProxmoxHost liefert einen Host inkl. Token-Secret (für serverseitige API-Aufrufe).
func (s *Store) GetProxmoxHost(ctx context.Context, id string) (*model.ProxmoxHost, error) {
	var h model.ProxmoxHost
	row := s.db.QueryRowContext(ctx, s.rebind(`SELECT `+proxmoxHostCols+`, token_secret FROM proxmox_hosts WHERE id=?`), id)
	err := scanProxmoxHost(row, &h, &h.TokenSecret)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if h.TokenSecret, err = unseal(h.TokenSecret); err != nil {
		return nil, err
	}
	return &h, nil
}

// SetProxmoxMonitor schaltet die Überwachung ohne Agent und setzt ihre Regeln.
func (s *Store) SetProxmoxMonitor(ctx context.Context, id string, on bool, rules model.ProxmoxMonitorRules) error {
	raw, _ := json.Marshal(rules)
	q := `UPDATE proxmox_hosts SET monitor=?, monitor_rules=? WHERE id=?`
	if !on {
		q = `UPDATE proxmox_hosts SET monitor=?, monitor_rules=?, monitor_status='', monitor_output='', monitor_error='', guests='' WHERE id=?`
	}
	return s.affect(s.db.ExecContext(ctx, s.rebind(q), on, string(raw), id))
}

// SaveProxmoxMonitorResult speichert das Ergebnis eines Abrufs. guests == nil (Abruf
// gescheitert) lässt den letzten Gäste-Stand stehen und setzt nur den Fehler.
func (s *Store) SaveProxmoxMonitorResult(ctx context.Context, id, status, output, errMsg, version string, guests []shared.ProxmoxGuest, at time.Time) error {
	if guests == nil {
		return s.affect(s.db.ExecContext(ctx, s.rebind(`
			UPDATE proxmox_hosts SET monitor_status=?, monitor_output=?, monitor_error=?, monitor_at=? WHERE id=?`),
			status, output, errMsg, at.UTC(), id))
	}
	raw, _ := json.Marshal(guests)
	return s.affect(s.db.ExecContext(ctx, s.rebind(`
		UPDATE proxmox_hosts SET monitor_status=?, monitor_output=?, monitor_error=?, monitor_at=?, pve_version=?, guests=? WHERE id=?`),
		status, output, errMsg, at.UTC(), version, string(raw), id))
}

// CreateProxmoxHost legt einen Host an (h.ID muss gesetzt sein).
func (s *Store) CreateProxmoxHost(ctx context.Context, h *model.ProxmoxHost) error {
	secret, err := seal(h.TokenSecret)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO proxmox_hosts (id, name, base_url, token_id, token_secret, verify_tls) VALUES (?, ?, ?, ?, ?, ?)`),
		h.ID, h.Name, h.BaseURL, h.TokenID, secret, h.VerifyTLS)
	return err
}

// DeleteProxmoxHost entfernt einen Host.
func (s *Store) DeleteProxmoxHost(ctx context.Context, id string) error {
	return s.affect(s.db.ExecContext(ctx, s.rebind(`DELETE FROM proxmox_hosts WHERE id=?`), id))
}

// ProxmoxRemediationForCheck liefert die Proxmox-Remediation eines Checks samt Host
// (inkl. Secret), oder ErrNotFound, wenn keine konfiguriert ist.
func (s *Store) ProxmoxRemediationForCheck(ctx context.Context, checkID string) (*model.ProxmoxRemediation, *model.ProxmoxHost, error) {
	checks, err := s.checkByID(ctx, checkID)
	if err != nil {
		return nil, nil, err
	}
	if checks.RemediationProxmox == nil || checks.RemediationProxmox.HostID == "" {
		return nil, nil, ErrNotFound
	}
	host, err := s.GetProxmoxHost(ctx, checks.RemediationProxmox.HostID)
	if err != nil {
		return nil, nil, err
	}
	return checks.RemediationProxmox, host, nil
}

// checkByID lädt einen einzelnen Check (nur die für Remediation nötigen Felder).
func (s *Store) checkByID(ctx context.Context, checkID string) (*model.PolicyCheck, error) {
	var c model.PolicyCheck
	var remProxmox string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, name, remediation_proxmox FROM policy_checks WHERE id=?`), checkID).
		Scan(&c.ID, &c.Name, &remProxmox)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if remProxmox != "" {
		var pr model.ProxmoxRemediation
		if json.Unmarshal([]byte(remProxmox), &pr) == nil && pr.HostID != "" {
			c.RemediationProxmox = &pr
		}
	}
	return &c, nil
}
