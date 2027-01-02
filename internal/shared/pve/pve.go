// Package pve wertet die Proxmox-VE-API aus: Gäste, Backup-Speicher, vzdump-Läufe
// und Gäste ohne Backup-Job. Die Abfrage selbst ist austauschbar (Getter): der Agent
// nutzt pvesh auf dem Host, der Server die HTTP-API mit einem (Nur-Lese-)Token.
package pve

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

// Getter holt einen API-Pfad und dekodiert das Ergebnis nach out. args sind Paare im
// pvesh-Stil ("--type", "vm"); der HTTP-Getter macht daraus Query-Parameter.
type Getter func(ctx context.Context, out any, path string, args ...string) error

// Replication ist die jüngste erkannte ZFS-Pull-Replikation eines Gasts.
type Replication struct {
	At    time.Time
	Label string
}

// Collector sammelt das PVE-Inventar und hält den Backup-Stand zwischengespeichert.
type Collector struct {
	Get Getter
	// Replication liefert optional ZFS-Replikationen je VMID (nur lokal auf dem Host möglich).
	Replication func(ctx context.Context) map[int]Replication
	// TrustTasks: Backup-Archive sind nicht auflistbar (Nur-Lese-Token: PVE zeigt Backups
	// erst mit Datastore.AllocateSpace + VM.Backup). Dann gilt der letzte erfolgreiche
	// vzdump-Lauf als Backup, samt dem Speicher aus seinem Protokoll.
	TrustTasks bool

	mu     sync.Mutex
	at     time.Time
	cached *pveBackups
	logs   map[string]map[int]VzdumpResult // UPID -> Ergebnis
}

// Inventory liefert Gäste samt Backup-Stand. Fehler nur, wenn schon die Gastliste
// nicht abrufbar war.
func (c *Collector) Inventory(ctx context.Context) (*shared.ProxmoxInfo, error) {
	var res []Resource
	if err := c.Get(ctx, &res, "/cluster/resources", "--type", "vm"); err != nil {
		return nil, err
	}
	guests := parseGuests(res)
	b := c.backups(ctx)
	for i := range guests {
		g := &guests[i]
		mergeBackupState(g, b.state[g.VMID], b.blind || c.TrustTasks)
		if c.TrustTasks && g.BackupStorage == "" && g.BackupAt != nil {
			if st := b.state[g.VMID]; st != nil {
				g.BackupStorage = st.taskStorage
			}
		}
		if b.jobsKnown {
			inJob := !b.notInJob[g.VMID]
			g.BackupJob = &inJob
		}
		if rep, ok := b.replication[g.VMID]; ok {
			at := rep.At
			g.ReplicatedAt, g.ReplicationLabel = &at, rep.Label
		}
	}
	return &shared.ProxmoxInfo{Version: b.version, Guests: guests, Storages: b.storages}, nil
}

const (
	pveBackupTTL     = 10 * time.Minute
	pveTaskLookback  = 14 * 24 * time.Hour // ältere vzdump-Läufe interessieren nicht
	pveMaxLogFetches = 20                  // Protokolle pro Auffrischung (erste Runde)
	pveLogCacheMax   = 500
)

// Resource spiegelt einen Eintrag aus /cluster/resources (type vm bzw. storage).
type Resource struct {
	Type     string  `json:"type"` // qemu | lxc | storage
	Node     string  `json:"node"`
	VMID     int     `json:"vmid"`
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Template int     `json:"template"`
	MaxCPU   float64 `json:"maxcpu"`
	CPU      float64 `json:"cpu"`
	Mem      uint64  `json:"mem"`
	MaxMem   uint64  `json:"maxmem"`
	MaxDisk  uint64  `json:"maxdisk"`
	Uptime   uint64  `json:"uptime"`
	Storage  string  `json:"storage"`
	Content  string  `json:"content"` // Speicher: kommagetrennt, z. B. "backup,iso"
	Shared   int     `json:"shared"`
}

// pveContent ist ein Eintrag aus /nodes/{node}/storage/{storage}/content.
type pveContent struct {
	VolID string `json:"volid"`
	VMID  int    `json:"vmid"`
	CTime int64  `json:"ctime"`
	Size  uint64 `json:"size"`
}

// pveTask ist ein Eintrag aus /nodes/{node}/tasks.
type pveTask struct {
	UPID      string `json:"upid"`
	Node      string `json:"node"`
	ID        string `json:"id"` // VMID bei Einzel-Backups, leer bei Job-Läufen
	StartTime int64  `json:"starttime"`
	EndTime   int64  `json:"endtime"`
	Status    string `json:"status"` // "OK" oder Fehlertext
}

// pveBackupState ist der zusammengeführte Backup-Stand eines Gasts.
type pveBackupState struct {
	at      time.Time
	size    uint64
	storage string
	count   int
	taskOK  *bool
	taskAt  time.Time
	taskMsg string
	// Änderungsmenge des letzten erfolgreichen Laufs (changedPct < 0 = unbekannt).
	changedBytes uint64
	changedPct   float64
	changedKnown bool
	taskStorage  string // Zielspeicher laut Protokoll des letzten Laufs
}

// pveBackups ist der zwischengespeicherte Backup-Stand des Clusters.
type pveBackups struct {
	version   string
	state     map[int]*pveBackupState
	jobsKnown bool                    // not-backed-up abrufbar (PVE ≥ 7.1)?
	notInJob  map[int]bool            // Gäste, die in keinem Backup-Job stecken
	storages  []shared.ProxmoxStorage // Speicher, die Backups aufnehmen
	// blind: mindestens ein Backup-Speicher war nicht lesbar (z. B. NFS-Ziel auf einem
	// schlafenden Backup-Rechner). Dann fehlen dessen Archive im Listing, und ein
	// erfolgreicher vzdump-Lauf ist der einzige Beleg für das Backup.
	blind bool
	// replication: ZFS-Pull-Replikation je Gast (z. B. bashclub/miyagi-backup), die am
	// Backup-Subsystem oben komplett vorbeiläuft (siehe proxmox_zfs.go).
	replication map[int]Replication
}

// parseGuests filtert qemu/lxc aus /cluster/resources und sortiert nach VMID.
func parseGuests(res []Resource) []shared.ProxmoxGuest {
	out := make([]shared.ProxmoxGuest, 0, len(res))
	for _, r := range res {
		if r.Type != "qemu" && r.Type != "lxc" {
			continue
		}
		g := shared.ProxmoxGuest{
			Node: r.Node, VMID: r.VMID, Type: r.Type, Name: r.Name, Status: r.Status,
			Template: r.Template == 1, CPUs: r.MaxCPU, MaxMem: r.MaxMem, MaxDisk: r.MaxDisk,
		}
		if r.Status == "running" {
			g.CPU, g.Mem, g.Uptime = r.CPU, r.Mem, r.Uptime
		}
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VMID < out[j].VMID })
	return out
}

// parseBackupStorages liefert die backup-fähigen Speicher, je Name einmal. Anders als
// backupStorages geht es hier nicht ums Abfragen, sondern um die Liste für die
// Zielauswahl im Backup-Formular – deshalb auch geteilte Speicher nur einmal und ohne
// Status-Filter: ein NFS-Ziel auf einem nachts schlafenden Backup-Rechner ist gerade
// dann "unavailable", wenn man es auswählen will.
func parseBackupStorages(res []Resource) []shared.ProxmoxStorage {
	seen := map[string]bool{}
	var out []shared.ProxmoxStorage
	for _, r := range res {
		if r.Type != "storage" || !hasContent(r.Content, "backup") || seen[r.Storage] {
			continue
		}
		seen[r.Storage] = true
		out = append(out, shared.ProxmoxStorage{Name: r.Storage, Node: r.Node, Shared: r.Shared == 1})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// backupStorages liefert (node, storage)-Paare mit Backup-Inhalt. Geteilte Speicher
// (NFS, PBS …) tauchen je Node auf, werden aber nur einmal abgefragt.
func backupStorages(res []Resource) [][2]string {
	var out [][2]string
	seenShared := map[string]bool{}
	for _, r := range res {
		if r.Type != "storage" || r.Status != "available" || !hasContent(r.Content, "backup") {
			continue
		}
		if r.Shared == 1 {
			if seenShared[r.Storage] {
				continue
			}
			seenShared[r.Storage] = true
		}
		out = append(out, [2]string{r.Node, r.Storage})
	}
	return out
}

func hasContent(csv, want string) bool {
	for _, c := range strings.Split(csv, ",") {
		if strings.TrimSpace(c) == want {
			return true
		}
	}
	return false
}

// applyBackupContents trägt die vorhandenen Backups (neuestes je VMID) ein.
// Doppelte Volumes (gleicher Speicher über mehrere Nodes gemeldet) zählen einmal.
func applyBackupContents(state map[int]*pveBackupState, storage string, items []pveContent, seen map[string]bool) {
	for _, it := range items {
		if it.VMID <= 0 || seen[it.VolID] {
			continue
		}
		seen[it.VolID] = true
		st := stateFor(state, it.VMID)
		st.count++
		at := time.Unix(it.CTime, 0).UTC()
		if at.After(st.at) {
			st.at, st.size, st.storage = at, it.Size, storage
		}
	}
}

func stateFor(state map[int]*pveBackupState, vmid int) *pveBackupState {
	st := state[vmid]
	if st == nil {
		st = &pveBackupState{}
		state[vmid] = st
	}
	return st
}

var (
	reVzdumpStart  = regexp.MustCompile(`Starting Backup of VM (\d+)`)
	reVzdumpDone   = regexp.MustCompile(`Finished Backup of VM (\d+)`)
	reVzdumpFailed = regexp.MustCompile(`Backup of VM (\d+) failed - (.*)`)
	// VM nach PBS: "backup was done incrementally, reused 30.51 GiB (95%)". Nach einem
	// Stop/Start fehlt die Dirty-Bitmap – dann ist „reused" trotzdem richtig, „dirty" nicht.
	reVzdumpReused = regexp.MustCompile(`backup was done incrementally, reused ([\d.]+ ?[KMGTP]?i?B) \((\d+(?:\.\d+)?)%\)`)
	// Container nach PBS: "had to backup 157.18 MiB of 1.65 GiB (compressed …)".
	reVzdumpHadTo = regexp.MustCompile(`had to backup ([\d.]+ ?[KMGTP]?i?B) of ([\d.]+ ?[KMGTP]?i?B)`)
	// Erste Zeile: "starting new backup job: vzdump 100 --mode snapshot --storage pbs".
	reVzdumpStorage = regexp.MustCompile(`starting new backup job: vzdump .*--storage[ =](\S+)`)
)

// VzdumpResult ist das Ergebnis eines Gasts innerhalb eines vzdump-Laufs.
type VzdumpResult struct {
	OK  bool
	Msg string
	// Änderungsmenge gegenüber dem vorigen Backup (nur PBS-inkrementell bekannt).
	// ChangedPct < 0 = unbekannt.
	ChangedBytes uint64
	ChangedPct   float64
	Storage      string // Zielspeicher laut Aufruf ("--storage …"), leer = unbekannt
}

// ParseVzdumpLog wertet das Protokoll eines vzdump-Laufs aus: je VMID erfolgreich
// oder fehlgeschlagen, dazu die Änderungsmenge, falls PBS sie meldet. Gestartet, aber
// weder beendet noch als Fehler gemeldet (Lauf abgebrochen) zählt als fehlgeschlagen,
// sofern der Lauf nicht OK war.
func ParseVzdumpLog(lines []string, taskStatus string) map[int]VzdumpResult {
	out := map[int]VzdumpResult{}
	started := map[int]bool{}
	type change struct {
		bytes uint64
		pct   float64
	}
	changes := map[int]change{}
	cur := 0 // Gast, dessen Abschnitt gerade läuft
	storage := ""
	for _, l := range lines {
		if m := reVzdumpStorage.FindStringSubmatch(l); m != nil {
			storage = m[1]
			continue
		}
		if m := reVzdumpFailed.FindStringSubmatch(l); m != nil {
			id, _ := strconv.Atoi(m[1])
			out[id] = VzdumpResult{OK: false, Msg: strings.TrimSpace(m[2]), ChangedPct: -1}
			cur = 0
			continue
		}
		if m := reVzdumpDone.FindStringSubmatch(l); m != nil {
			id, _ := strconv.Atoi(m[1])
			r := VzdumpResult{OK: true, ChangedPct: -1}
			if c, ok := changes[id]; ok {
				r.ChangedBytes, r.ChangedPct = c.bytes, c.pct
			}
			out[id] = r
			cur = 0
			continue
		}
		if m := reVzdumpStart.FindStringSubmatch(l); m != nil {
			id, _ := strconv.Atoi(m[1])
			started[id] = true
			cur = id
			continue
		}
		if cur == 0 {
			continue
		}
		if m := reVzdumpReused.FindStringSubmatch(l); m != nil {
			reused := parseSize(m[1])
			pct, _ := strconv.ParseFloat(m[2], 64)
			c := change{pct: 100 - pct}
			if pct > 0 && pct < 100 {
				total := float64(reused) * 100 / pct
				c.bytes = uint64(total - float64(reused))
			}
			changes[cur] = c
		} else if m := reVzdumpHadTo.FindStringSubmatch(l); m != nil {
			part, total := parseSize(m[1]), parseSize(m[2])
			c := change{bytes: part, pct: -1}
			if total > 0 {
				c.pct = float64(part) * 100 / float64(total)
			}
			changes[cur] = c
		}
	}
	for id, r := range out {
		r.Storage = storage
		out[id] = r
	}
	for id := range started {
		if _, done := out[id]; !done && taskStatus != "OK" {
			msg := "Lauf abgebrochen"
			if taskStatus != "" {
				msg += ": " + taskStatus
			}
			out[id] = VzdumpResult{OK: false, Msg: msg, ChangedPct: -1}
		}
	}
	return out
}

// parseSize liest Größen wie "30.51 GiB" oder "512 B" (PVE rechnet in 1024er-Einheiten).
func parseSize(s string) uint64 {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if i < 0 {
		i = len(s)
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0
	}
	mult := map[string]float64{"B": 1, "KIB": 1 << 10, "MIB": 1 << 20, "GIB": 1 << 30, "TIB": 1 << 40, "PIB": 1 << 50,
		"KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}[strings.ToUpper(strings.TrimSpace(s[i:]))]
	if mult == 0 {
		mult = 1
	}
	return uint64(v * mult)
}

// applyTaskResult trägt ein Laufergebnis ein, sofern für den Gast noch kein neueres steht.
func applyTaskResult(state map[int]*pveBackupState, vmid int, at time.Time, r VzdumpResult) {
	st := stateFor(state, vmid)
	if st.taskOK != nil && !at.After(st.taskAt) {
		return
	}
	ok := r.OK
	st.taskOK, st.taskAt, st.taskMsg = &ok, at, r.Msg
	st.changedKnown = r.OK && r.ChangedPct >= 0
	st.changedBytes, st.changedPct = r.ChangedBytes, r.ChangedPct
	st.taskStorage = r.Storage
}

// mergeBackupState überträgt den Backup-Stand auf einen Gast.
// blind heißt: nicht jeder Backup-Speicher war lesbar. Dann zählt ein erfolgreicher
// vzdump-Lauf als Backup, auch wenn das Archiv gerade nicht zu sehen ist – vzdump meldet
// "Finished Backup" erst, wenn das Archiv geschrieben ist. Typischer Fall: das NFS-Ziel
// liegt auf einem Rechner, der sich nach dem Backup schlafen legt. BackupStorage bleibt
// dann leer; daran erkennen Oberfläche und Check, dass der Stand aus dem Protokoll kommt.
// Sind alle Speicher lesbar, gilt nur das Listing – fehlt dort das Archiv, ist es weg.
func mergeBackupState(g *shared.ProxmoxGuest, st *pveBackupState, blind bool) {
	if st == nil {
		return
	}
	if !st.at.IsZero() {
		at := st.at
		g.BackupAt, g.BackupSize, g.BackupStorage = &at, st.size, st.storage
	}
	g.BackupCount = st.count
	if st.taskOK != nil {
		taskAt := st.taskAt
		g.BackupTaskAt, g.BackupTaskMsg = &taskAt, st.taskMsg
		g.BackupTaskStatus = "failed"
		if *st.taskOK {
			g.BackupTaskStatus = "ok"
			if st.changedKnown {
				pct := st.changedPct
				g.BackupChangedBytes, g.BackupChangedPct = st.changedBytes, &pct
			}
			if blind && (g.BackupAt == nil || taskAt.After(*g.BackupAt)) {
				// Neuer als das sichtbare Archiv (oder gar keins sichtbar): das
				// frischere Backup liegt auf dem nicht lesbaren Speicher.
				g.BackupAt, g.BackupSize, g.BackupStorage = &taskAt, 0, ""
			}
		}
	}
}

// hasUnreadableBackupStorage meldet, ob ein aktiver Speicher mit Backup-Inhalt gerade
// nicht verfügbar ist. Deaktivierte Speicher ("disable" in storage.cfg) tauchen in
// /cluster/resources gar nicht erst auf und machen den Blick nicht blind.
func hasUnreadableBackupStorage(res []Resource) bool {
	for _, r := range res {
		if r.Type == "storage" && hasContent(r.Content, "backup") && r.Status != "available" {
			return true
		}
	}
	return false
}

// backups liefert Version und Backup-Stand, bei Bedarf frisch ermittelt.
func (c *Collector) backups(ctx context.Context) *pveBackups {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cached != nil && time.Since(c.at) < pveBackupTTL {
		return c.cached
	}
	if c.logs == nil {
		c.logs = map[string]map[int]VzdumpResult{}
	}

	b := &pveBackups{state: map[int]*pveBackupState{}, notInJob: map[int]bool{}}
	var ver struct {
		Version string `json:"version"`
	}
	if err := c.Get(ctx, &ver, "/version"); err == nil {
		b.version = ver.Version
	}
	state := b.state

	// 1) Vorhandene Backups auf allen Backup-Speichern.
	var storages []Resource
	if err := c.Get(ctx, &storages, "/cluster/resources", "--type", "storage"); err == nil {
		b.storages = parseBackupStorages(storages)
		b.blind = hasUnreadableBackupStorage(storages)
		seen := map[string]bool{}
		for _, ns := range backupStorages(storages) {
			var items []pveContent
			path := "/nodes/" + ns[0] + "/storage/" + ns[1] + "/content"
			if err := c.Get(ctx, &items, path, "--content", "backup"); err == nil {
				applyBackupContents(state, ns[1], items, seen)
			} else {
				b.blind = true // als verfügbar gemeldet, aber Listing scheiterte
			}
		}
	}

	// 2) Ergebnisse der letzten vzdump-Läufe je Node.
	nodes := map[string]bool{}
	var nodeRes []Resource
	if err := c.Get(ctx, &nodeRes, "/cluster/resources", "--type", "node"); err == nil {
		for _, n := range nodeRes {
			if n.Node != "" && n.Status == "online" {
				nodes[n.Node] = true
			}
		}
	}
	fetched := 0
	cutoff := time.Now().Add(-pveTaskLookback).Unix()
	for node := range nodes {
		var tasks []pveTask
		if err := c.Get(ctx, &tasks, "/nodes/"+node+"/tasks", "--typefilter", "vzdump", "--limit", "100"); err != nil {
			continue
		}
		sort.Slice(tasks, func(i, j int) bool { return tasks[i].StartTime > tasks[j].StartTime })
		for _, t := range tasks {
			if t.StartTime < cutoff || t.EndTime == 0 {
				continue // zu alt oder läuft noch
			}
			at := time.Unix(t.EndTime, 0).UTC()
			// Protokoll auswerten (einmal je UPID): Ergebnis je Gast und Änderungsmenge.
			results, cached := c.logs[t.UPID]
			if !cached && fetched < pveMaxLogFetches {
				fetched++
				var lines []struct {
					T string `json:"t"`
				}
				if err := c.Get(ctx, &lines, "/nodes/"+node+"/tasks/"+t.UPID+"/log", "--limit", "50000"); err == nil {
					texts := make([]string, len(lines))
					for i, l := range lines {
						texts[i] = l.T
					}
					results = ParseVzdumpLog(texts, t.Status)
					if len(c.logs) >= pveLogCacheMax {
						c.logs = map[string]map[int]VzdumpResult{}
					}
					c.logs[t.UPID] = results
					cached = true
				}
			}
			if vmid, err := strconv.Atoi(t.ID); err == nil && vmid > 0 {
				// Einzel-Backup: Taskstatus gilt direkt für diesen Gast (Protokoll nur
				// für die Änderungsmenge).
				r := VzdumpResult{OK: t.Status == "OK", ChangedPct: -1}
				if !r.OK {
					r.Msg = t.Status
				}
				if lr, ok := results[vmid]; ok {
					r.ChangedBytes, r.ChangedPct, r.Storage = lr.ChangedBytes, lr.ChangedPct, lr.Storage
				}
				applyTaskResult(state, vmid, at, r)
				continue
			}
			if !cached {
				continue // Job-Lauf ohne lesbares Protokoll: nichts Belastbares
			}
			for vmid, r := range results {
				applyTaskResult(state, vmid, at, r)
			}
		}
	}

	// 3) Gäste ohne Backup-Job (PVE ≥ 7.1). Ohne diese Abfrage bleibt es „unbekannt".
	var notBacked []struct {
		VMID int `json:"vmid"`
	}
	if err := c.Get(ctx, &notBacked, "/cluster/backup-info/not-backed-up"); err == nil {
		b.jobsKnown = true
		for _, n := range notBacked {
			b.notInJob[n.VMID] = true
		}
	}

	// 4) ZFS-Pull-Replikation (z. B. Miyagi) – eigener Mechanismus, läuft an 1)–3) vorbei.
	if c.Replication != nil {
		b.replication = c.Replication(ctx)
	}

	c.at, c.cached = time.Now(), b
	return b
}

