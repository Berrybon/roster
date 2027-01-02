package collect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/shared"
	"github.com/boonkerz/roster/internal/shared/pve"
)

// Proxmox-VE-Inventar über pvesh – die lokale API-CLI jedes PVE-Nodes. Sie läuft als
// root ohne Token und arbeitet clusterweit (Aufrufe für andere Nodes proxyt PVE
// selbst), ein Agent auf einem Node reicht also für den ganzen Cluster.
//
// Kosten: pvesh startet jedes Mal einen Perl-Prozess (~0,5 s). Die Gastliste wird bei
// jedem Checkin frisch geholt (Status nach Start/Stop soll sofort stimmen), der
// Backup-Status ändert sich selten und wird zwischengespeichert; ausgewertete
// vzdump-Protokolle ändern sich nie und werden je Task (UPID) gemerkt.

// pveCollector wertet das lokale pvesh aus (inkl. ZFS-Replikation auf diesem Host).
var pveCollector = &pve.Collector{Get: pveshGet, Replication: zfsReplications}

// pveResource ist ein Eintrag aus /cluster/resources (siehe Paket pve).
type pveResource = pve.Resource

// proxmoxAPIMode: alles über die HTTP-API mit Token statt über pvesh (agent.yaml
// proxmox_api) – der Agent braucht dafür kein root. Was geht, entscheiden die Rechte
// des Tokens: mit PVEAuditor nur lesen, mit z. B. PVEVMUser auch Start/Stop, mit
// VM.Backup + Datastore.AllocateSpace auch Backups und Aufräumen.
var (
	proxmoxAPIMode bool
	pveAPIDo       pve.Doer
)

// UseProxmoxAPI schaltet Proxmox-Inventar und -Aktionen auf die HTTP-API mit Token um.
func UseProxmoxAPI(a pve.API) {
	proxmoxAPIMode = true
	pveAPIDo = pve.HTTPDo(a)
	pveCollector = &pve.Collector{Get: pve.HTTPGetter(a), Replication: zfsReplications, TrustTasks: true}
}

// pveGet liest über pvesh oder – im API-Modus – über die HTTP-API.
func pveGet(ctx context.Context, out any, path string, args ...string) error {
	return pveCollector.Get(ctx, out, path, args...)
}

// pveWrite führt einen schreibenden Aufruf aus (verb: create | delete) und liefert die
// Ausgabe; bei Aufrufen, die einen Task anlegen, enthält sie dessen UPID.
func pveWrite(ctx context.Context, verb, path string, args ...string) (string, error) {
	if proxmoxAPIMode {
		method := http.MethodPost
		if verb == "delete" {
			method = http.MethodDelete
		}
		data, err := pveAPIDo(ctx, method, path, args...)
		if err != nil {
			return "", err
		}
		var upid string
		if json.Unmarshal(data, &upid) == nil {
			return upid, nil
		}
		return string(data), nil
	}
	out, err := exec.CommandContext(ctx, "pvesh", append([]string{verb, path}, args...)...).CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		return msg, errors.New(msg)
	}
	return msg, nil
}

// ProxmoxAvailable meldet, ob dies ein Proxmox-VE-Host ist (pvesh im PATH bzw. API-Zugang
// konfiguriert).
func ProxmoxAvailable() bool {
	if proxmoxAPIMode {
		return true
	}
	_, err := exec.LookPath("pvesh")
	return err == nil
}

// proxmoxControlAvailable meldet, ob Aktionen (Start/Stop, Backup, Prune) möglich sind.
func proxmoxControlAvailable() (bool, string) {
	if proxmoxAPIMode {
		return true, "" // die Rechte des Tokens entscheiden
	}
	if _, err := exec.LookPath("pvesh"); err != nil {
		return false, "dies ist kein Proxmox-VE-Host (pvesh fehlt)"
	}
	return true, ""
}

// pveshGet ruft `pvesh get <path> --output-format json [args]` auf und dekodiert das
// Ergebnis nach out.
func pveshGet(ctx context.Context, out any, path string, args ...string) error {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	full := append([]string{"get", path, "--output-format", "json"}, args...)
	raw, err := exec.CommandContext(cctx, "pvesh", full...).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return fmt.Errorf("pvesh %s: %s", path, strings.TrimSpace(string(ee.Stderr)))
		}
		return fmt.Errorf("pvesh %s: %w", path, err)
	}
	return json.Unmarshal(raw, out)
}

// Proxmox liefert das PVE-Inventar oder nil, wenn dies kein Proxmox-Host ist bzw.
// die Gastliste nicht abrufbar war.
func Proxmox(ctx context.Context) *shared.ProxmoxInfo {
	if !ProxmoxAvailable() {
		return nil
	}
	info, err := pveCollector.Inventory(ctx)
	if err != nil {
		return nil
	}
	return info
}

// zfsReplications übersetzt die lokal erkannten ZFS-Replikationen für das Paket pve.
func zfsReplications(ctx context.Context) map[int]pve.Replication {
	out := map[int]pve.Replication{}
	for id, st := range proxmoxZFSReplication(ctx) {
		if st != nil {
			out[id] = pve.Replication{At: st.at, Label: st.label}
		}
	}
	return out
}

var pveNodeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,62}$`)

// ProxmoxControl startet, stoppt, fährt herunter oder rebootet einen Gast. Die
// Aktion läuft als PVE-Task; pvesh wartet auf dessen Ende (Herunterfahren kann
// dauern, daher großzügiger Timeout). Liefert Exit-Code (0=ok) und Ausgabe.
func ProxmoxControl(ctx context.Context, node, gtype string, vmid int, action string) (int, string) {
	if ok, msg := proxmoxControlAvailable(); !ok {
		return 1, msg
	}
	switch action {
	case "start", "stop", "shutdown", "reboot":
	default:
		return 1, "unbekannte Aktion: " + action
	}
	if gtype != "qemu" && gtype != "lxc" {
		return 1, "ungültiger Gast-Typ: " + gtype
	}
	if vmid < 100 || !pveNodeName.MatchString(node) {
		return 1, "node und vmid ungültig"
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	path := fmt.Sprintf("/nodes/%s/%s/%d/status/%s", node, gtype, vmid, action)
	out, err := pveWrite(cctx, "create", path)
	if err != nil {
		return 1, out + errSuffix(out, err)
	}
	// Über die API kehrt der Aufruf sofort mit der UPID zurück (pvesh wartet selbst).
	if upid := reUPID.FindString(out); proxmoxAPIMode && upid != "" {
		if status, _ := waitForTask(cctx, node, upid, nil); !taskOK(status) {
			return 1, status
		}
	}
	label := map[string]string{"start": "gestartet", "stop": "gestoppt", "shutdown": "heruntergefahren", "reboot": "neu gestartet"}[action]
	return 0, fmt.Sprintf("%s %d %s", map[string]string{"qemu": "VM", "lxc": "Container"}[gtype], vmid, label)
}

// --- Backups auslösen -------------------------------------------------------

// BackupGuest ist ein zu sichernder Gast (Node aus dem Inventar des Servers).
type BackupGuest struct {
	Node string `json:"node"`
	VMID int    `json:"vmid"`
	Type string `json:"type"`
	// Storage ist das Ziel dieses Gasts. Leer = Vorgabe des Eintrags (BackupSpec.Storage).
	// So kann ein Eintrag mehrere Gäste auf verschiedene Speicher sichern.
	Storage string `json:"storage,omitempty"`
}

// BackupSpec beschreibt einen Backup-Lauf, wie ihn der Server schickt.
type BackupSpec struct {
	Guests     []BackupGuest `json:"guests"`
	Storage    string        `json:"storage"`
	Mode       string        `json:"mode"`     // snapshot | suspend | stop
	Compress   string        `json:"compress"` // zstd | gzip | lzo | 0
	Notes      string        `json:"notes"`    // notes-template, z. B. {{guestname}}
	MaxMinutes int           `json:"max_minutes"`
	// KeepLast > 0: vzdump entfernt nach dem Lauf ältere Archive desselben Gasts auf
	// dem Ziel, bis noch KeepLast übrig sind (--prune-backups keep-last=N). 0 = die
	// Aufbewahrung des Speichers in PVE gilt (ohne Einstellung: alles behalten).
	KeepLast int `json:"keep_last"`
}

var (
	pveStorageName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	pveModes       = map[string]bool{"snapshot": true, "suspend": true, "stop": true}
	pveCompress    = map[string]bool{"zstd": true, "gzip": true, "lzo": true, "0": true}
	reUPID         = regexp.MustCompile(`UPID:[^\s"']+`)
)

// ProxmoxBackup sichert die angegebenen Gäste per vzdump. Je Node läuft ein
// vzdump-Task; der Agent verfolgt ihn über seine UPID und wertet am Ende das
// Task-Protokoll je Gast aus (dieselbe Auswertung wie beim Backup-Status im Inventar).
// progress meldet Zwischenstände, damit die Oberfläche bei stundenlangen Läufen etwas
// zu zeigen hat. Rückgabe: Exit-Code (0 = alle Gäste ok) und Ausgabe, deren ERSTE Zeile
// die Zusammenfassung ist.
func ProxmoxBackup(ctx context.Context, spec BackupSpec, progress func(string)) (int, string) {
	if ok, msg := proxmoxControlAvailable(); !ok {
		return 1, msg
	}
	if spec.Storage != "" && !pveStorageName.MatchString(spec.Storage) {
		return 1, "ungültiger Speichername: " + spec.Storage
	}
	mode := spec.Mode
	if !pveModes[mode] {
		mode = "snapshot"
	}
	compress := spec.Compress
	if !pveCompress[compress] {
		compress = "zstd"
	}
	byNode, err := groupBackupGuests(ctx, spec.Guests)
	if err != nil {
		return 1, err.Error()
	}
	if len(byNode) == 0 {
		return 1, "keine gültigen Gäste angegeben"
	}

	deadline := time.Duration(spec.MaxMinutes) * time.Minute
	if deadline <= 0 {
		deadline = 12 * time.Hour
	}
	cctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()

	results := map[int]pve.VzdumpResult{}
	var logs []string
	failed := false
	for _, grp := range sortedGroups(byNode) {
		node, vmids := grp.node, byNode[grp]
		// Leeres Gruppen-Ziel heißt "Vorgabe des Eintrags"; ist auch die leer, entscheidet
		// die Speicher-Vorgabe von PVE selbst.
		storage := grp.storage
		if storage == "" {
			storage = spec.Storage
		}
		args := []string{"create", "/nodes/" + node + "/vzdump",
			"--vmid", joinInts(vmids), "--mode", mode, "--compress", compress}
		if storage != "" {
			args = append(args, "--storage", storage)
		}
		if strings.TrimSpace(spec.Notes) != "" {
			args = append(args, "--notes-template", spec.Notes)
		}
		if spec.KeepLast > 0 {
			args = append(args, "--prune-backups", pruneOption(spec.KeepLast))
		}
		note := fmt.Sprintf("%s: vzdump %s gestartet", node, joinInts(vmids))
		if storage != "" {
			note += " → " + storage
		}
		report(progress, note)

		out, err := pveWrite(cctx, args[0], args[1], args[2:]...)
		upid := reUPID.FindString(out)
		if upid == "" {
			failed = true
			msg := out
			if err != nil {
				msg = err.Error()
			}
			logs = append(logs, node+": Start fehlgeschlagen: "+msg)
			for _, id := range vmids {
				results[id] = pve.VzdumpResult{OK: false, Msg: "Start fehlgeschlagen"}
			}
			continue
		}
		status, lines := waitForTask(cctx, node, upid, progress)
		nodeResults := pve.ParseVzdumpLog(lines, status)
		for id, r := range nodeResults {
			results[id] = r
			if !r.OK {
				failed = true
			}
		}
		// Gäste, über die das Protokoll nichts sagt (Abbruch vor dem Start).
		for _, id := range vmids {
			if _, ok := results[id]; !ok {
				failed = true
				results[id] = pve.VzdumpResult{OK: false, Msg: "kein Ergebnis im Protokoll (" + status + ")"}
			}
		}
		logs = append(logs, lines...)
	}

	summary := backupSummary(results)
	exit := 0
	if failed {
		exit = 1
	}
	return exit, summary + "\n" + tailLines(logs, 120)
}

// backupGroup ist ein vzdump-Aufruf: alle Gäste eines Nodes mit demselben Ziel. Ohne die
// Gruppierung nach Speicher könnte ein Eintrag nur ein einziges Ziel bedienen.
type backupGroup struct {
	node    string
	storage string // "" = Vorgabe des Eintrags
}

// sortedGroups liefert die Gruppen in fester Reihenfolge (Node, dann Speicher), damit
// Ausgabe und Tests reproduzierbar sind.
func sortedGroups(m map[backupGroup][]int) []backupGroup {
	out := make([]backupGroup, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].node != out[j].node {
			return out[i].node < out[j].node
		}
		return out[i].storage < out[j].storage
	})
	return out
}

// groupBackupGuests gruppiert die Gäste nach Node und Ziel und korrigiert den Node anhand
// des aktuellen Clusterzustands – ein Gast kann seit der Planung migriert worden sein.
func groupBackupGuests(ctx context.Context, guests []BackupGuest) (map[backupGroup][]int, error) {
	current := map[int]string{}
	var res []pveResource
	if err := pveGet(ctx, &res, "/cluster/resources", "--type", "vm"); err == nil {
		for _, r := range res {
			if r.Type == "qemu" || r.Type == "lxc" {
				current[r.VMID] = r.Node
			}
		}
	}
	byNode := map[backupGroup][]int{}
	for _, g := range guests {
		if g.VMID < 100 {
			continue
		}
		node := g.Node
		if live, ok := current[g.VMID]; ok && live != "" {
			node = live // Gast wurde verschoben
		}
		if !pveNodeName.MatchString(node) {
			continue
		}
		storage := strings.TrimSpace(g.Storage)
		if storage != "" && !pveStorageName.MatchString(storage) {
			continue // ungültiger Speichername – Gast überspringen statt irgendwohin sichern
		}
		key := backupGroup{node: node, storage: storage}
		byNode[key] = append(byNode[key], g.VMID)
	}
	for k := range byNode {
		sort.Ints(byNode[k])
	}
	return byNode, nil
}

// waitForTask verfolgt einen PVE-Task bis zum Ende und liefert Status und Protokoll.
func waitForTask(ctx context.Context, node, upid string, progress func(string)) (string, []string) {
	type taskStatus struct {
		Status     string `json:"status"`     // running | stopped
		ExitStatus string `json:"exitstatus"` // OK | Fehlertext
	}
	lastNote := time.Now()
	for {
		var st taskStatus
		if err := pveGet(ctx, &st, "/nodes/"+node+"/tasks/"+upid+"/status"); err != nil {
			return "Statusabfrage fehlgeschlagen: " + err.Error(), nil
		}
		if st.Status != "running" {
			lines := taskLog(ctx, node, upid)
			status := st.ExitStatus
			if status == "" {
				status = "unbekannt"
			}
			return status, lines
		}
		if time.Since(lastNote) >= time.Minute {
			lastNote = time.Now()
			if lines := taskLog(ctx, node, upid); len(lines) > 0 {
				report(progress, lines[len(lines)-1])
			}
		}
		select {
		case <-ctx.Done():
			return "abgebrochen (Zeitlimit)", taskLog(ctx, node, upid)
		case <-time.After(10 * time.Second):
		}
	}
}

// taskLog liest das Protokoll eines Tasks.
func taskLog(ctx context.Context, node, upid string) []string {
	var lines []struct {
		T string `json:"t"`
	}
	if err := pveGet(ctx, &lines, "/nodes/"+node+"/tasks/"+upid+"/log", "--limit", "50000"); err != nil {
		return nil
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.T
	}
	return out
}

// backupSummary fasst das Ergebnis je Gast in einer Zeile zusammen.
func backupSummary(results map[int]pve.VzdumpResult) string {
	var okIDs, failIDs []int
	for id, r := range results {
		if r.OK {
			okIDs = append(okIDs, id)
		} else {
			failIDs = append(failIDs, id)
		}
	}
	sort.Ints(okIDs)
	sort.Ints(failIDs)
	if len(failIDs) == 0 {
		return fmt.Sprintf("%d Gäste gesichert (%s)", len(okIDs), joinInts(okIDs))
	}
	parts := make([]string, 0, len(failIDs))
	for _, id := range failIDs {
		parts = append(parts, fmt.Sprintf("%d: %s", id, results[id].Msg))
	}
	return fmt.Sprintf("%d von %d Gästen fehlgeschlagen – %s",
		len(failIDs), len(failIDs)+len(okIDs), strings.Join(parts, "; "))
}

// tailLines liefert die letzten n Zeilen (das Ende eines vzdump-Protokolls ist das
// Interessante; trunc kappt die Ausgabe sonst mitten im Vorspann).
func tailLines(lines []string, n int) string {
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func report(progress func(string), msg string) {
	if progress != nil {
		progress(msg)
	}
}

func sortedKeys(m map[string][]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func joinInts(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

// errSuffix hängt den Fehler an, wenn die Ausgabe ihn nicht schon enthält.
func errSuffix(out string, err error) string {
	if out == "" {
		return err.Error()
	}
	if strings.Contains(out, err.Error()) {
		return ""
	}
	return ": " + err.Error()
}

// taskOK: "OK" oder "WARNINGS: n" – mit Warnungen ist der Task trotzdem gelaufen
// (z. B. der Hinweis auf nesting bei Containern mit neuem systemd).
func taskOK(status string) bool {
	return status == "OK" || strings.HasPrefix(status, "WARNINGS")
}
