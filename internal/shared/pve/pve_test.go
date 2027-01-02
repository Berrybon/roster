package pve

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

// Auszug aus `pvesh get /cluster/resources --type vm --output-format json` (PVE 8).
const pveVMResources = `[
 {"cpu":0.0123,"disk":0,"id":"qemu/101","maxcpu":4,"maxdisk":34359738368,"maxmem":8589934592,"mem":2147483648,"name":"win-srv","node":"pve1","status":"running","template":0,"type":"qemu","uptime":86400,"vmid":101},
 {"cpu":0,"disk":0,"id":"lxc/100","maxcpu":2,"maxdisk":8589934592,"maxmem":1073741824,"mem":0,"name":"dns","node":"pve1","status":"stopped","template":0,"type":"lxc","uptime":0,"vmid":100},
 {"id":"qemu/9000","maxcpu":2,"name":"debian-tpl","node":"pve2","status":"stopped","template":1,"type":"qemu","vmid":9000}
]`

// Auszug aus `pvesh get /cluster/resources --type storage --output-format json`.
const pveStorageResources = `[
 {"content":"iso,vztmpl,backup","id":"storage/pve1/local","node":"pve1","plugintype":"dir","shared":0,"status":"available","storage":"local","type":"storage"},
 {"content":"images,rootdir","id":"storage/pve1/local-lvm","node":"pve1","shared":0,"status":"available","storage":"local-lvm","type":"storage"},
 {"content":"backup","id":"storage/pve1/pbs","node":"pve1","plugintype":"pbs","shared":1,"status":"available","storage":"pbs","type":"storage"},
 {"content":"backup","id":"storage/pve2/pbs","node":"pve2","plugintype":"pbs","shared":1,"status":"available","storage":"pbs","type":"storage"},
 {"content":"backup","id":"storage/pve2/nfs-off","node":"pve2","shared":1,"status":"unknown","storage":"nfs-off","type":"storage"}
]`




// Auszug aus einem echten vzdump-Jobprotokoll (gekürzt).
var vzdumpLog = []string{
	"INFO: starting new backup job: vzdump 100 101 102 --mode snapshot --storage pbs --compress zstd",
	"INFO: Starting Backup of VM 100 (lxc)",
	"INFO: Backup started at 2026-09-12 01:00:02",
	"INFO: Finished Backup of VM 100 (00:00:41)",
	"INFO: Starting Backup of VM 101 (qemu)",
	"ERROR: Backup of VM 101 failed - unable to find VM '101'",
	"INFO: Starting Backup of VM 102 (qemu)",
	"INFO: Backup job finished with errors",
}






func TestParseGuests(t *testing.T) {
	var res []Resource
	if err := json.Unmarshal([]byte(pveVMResources), &res); err != nil {
		t.Fatal(err)
	}
	g := parseGuests(res)
	if len(g) != 3 {
		t.Fatalf("%d Gäste, erwartet 3", len(g))
	}
	if g[0].VMID != 100 || g[1].VMID != 101 || g[2].VMID != 9000 {
		t.Errorf("nicht nach VMID sortiert: %d %d %d", g[0].VMID, g[1].VMID, g[2].VMID)
	}
	if g[1].Type != "qemu" || g[1].Status != "running" || g[1].CPUs != 4 || g[1].Mem != 2147483648 || g[1].Uptime != 86400 {
		t.Errorf("laufende VM falsch übernommen: %+v", g[1])
	}
	if g[0].Type != "lxc" || g[0].Mem != 0 || g[0].MaxMem != 1073741824 {
		t.Errorf("gestoppter Container falsch übernommen: %+v", g[0])
	}
	if !g[2].Template {
		t.Error("Vorlage nicht erkannt")
	}
}

func TestBackupStorages(t *testing.T) {
	var res []Resource
	if err := json.Unmarshal([]byte(pveStorageResources), &res); err != nil {
		t.Fatal(err)
	}
	got := backupStorages(res)
	want := [][2]string{{"pve1", "local"}, {"pve1", "pbs"}}
	if len(got) != len(want) {
		t.Fatalf("got %v, erwartet %v (geteilt nur einmal, nicht verfügbar raus)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %v, erwartet %v", i, got[i], want[i])
		}
	}
}

func TestApplyBackupContents(t *testing.T) {
	state := map[int]*pveBackupState{}
	seen := map[string]bool{}
	applyBackupContents(state, "local", []pveContent{
		{VolID: "local:backup/vzdump-qemu-101-2026_09_10-01_00_02.vma.zst", VMID: 101, CTime: 1757466002, Size: 100},
		{VolID: "local:backup/vzdump-qemu-101-2026_09_11-01_00_02.vma.zst", VMID: 101, CTime: 1757552402, Size: 200},
	}, seen)
	applyBackupContents(state, "pbs", []pveContent{
		{VolID: "pbs:backup/vm/101/2026-09-12T01:00:00Z", VMID: 101, CTime: 1757638800, Size: 300},
		{VolID: "pbs:backup/vm/101/2026-09-12T01:00:00Z", VMID: 101, CTime: 1757638800, Size: 300}, // doppelt gemeldet
	}, seen)
	st := state[101]
	if st == nil || st.count != 3 {
		t.Fatalf("count = %+v, erwartet 3 (Duplikat zählt einmal)", st)
	}
	if st.storage != "pbs" || st.size != 300 || st.at.Unix() != 1757638800 {
		t.Errorf("neuestes Backup falsch: %+v", st)
	}
}

func TestParseVzdumpLog(t *testing.T) {
	r := ParseVzdumpLog(vzdumpLog, "job errors")
	if !r[100].OK {
		t.Errorf("100 sollte ok sein: %+v", r[100])
	}
	if r[101].OK || r[101].Msg != "unable to find VM '101'" {
		t.Errorf("101 sollte mit Meldung fehlschlagen: %+v", r[101])
	}
	if res, ok := r[102]; !ok || res.OK || res.Msg != "Lauf abgebrochen: job errors" {
		t.Errorf("102 gestartet ohne Ende muss als abgebrochen gelten: %+v", r[102])
	}
	// Bei OK-Lauf wird ein fehlendes „Finished" nicht zum Fehler erklärt.
	if _, ok := ParseVzdumpLog([]string{"INFO: Starting Backup of VM 105 (qemu)"}, "OK")[105]; ok {
		t.Error("ohne Fehlerstatus darf kein Ergebnis erfunden werden")
	}
}

func TestApplyTaskResultNewestWins(t *testing.T) {
	state := map[int]*pveBackupState{}
	newer := time.Date(2026, 9, 12, 1, 0, 0, 0, time.UTC)
	older := newer.Add(-24 * time.Hour)
	applyTaskResult(state, 101, newer, VzdumpResult{OK: true})
	applyTaskResult(state, 101, older, VzdumpResult{OK: false, Msg: "alt"})
	if st := state[101]; st.taskOK == nil || !*st.taskOK || !st.taskAt.Equal(newer) {
		t.Errorf("älterer Lauf hat neueren überschrieben: %+v", st)
	}
}

func TestMergeBackupState(t *testing.T) {
	at := time.Date(2026, 9, 12, 1, 0, 0, 0, time.UTC)
	no := false
	st := &pveBackupState{at: at, size: 42, storage: "pbs", count: 7, taskOK: &no, taskAt: at, taskMsg: "kaputt"}
	var g shared.ProxmoxGuest
	mergeBackupState(&g, st, false)
	if g.BackupAt == nil || !g.BackupAt.Equal(at) || g.BackupSize != 42 || g.BackupStorage != "pbs" || g.BackupCount != 7 {
		t.Errorf("Backup nicht übernommen: %+v", g)
	}
	if g.BackupTaskStatus != "failed" || g.BackupTaskMsg != "kaputt" {
		t.Errorf("Laufstatus nicht übernommen: %+v", g)
	}
	var empty shared.ProxmoxGuest
	mergeBackupState(&empty, nil, false)
	if empty.BackupAt != nil || empty.BackupTaskStatus != "" {
		t.Error("ohne Stand darf nichts gesetzt werden")
	}
}

// Das NFS-Ziel schläft nach dem Backup: das Archiv ist nicht zu sehen, der vzdump-Lauf
// war aber erfolgreich. Dann muss der Lauf als Backup zählen – sonst meldet der Check
// jeden Tag "kein Backup", obwohl die Sicherung heute Nacht durchlief.
func TestMergeBackupStateBlindStorage(t *testing.T) {
	ok, fail := true, false
	night := time.Date(2026, 9, 22, 0, 58, 0, 0, time.UTC)
	older := night.Add(-72 * time.Hour)

	// Kein Archiv sichtbar, Lauf ok, Speicher nicht lesbar → Stand aus dem Protokoll.
	var g shared.ProxmoxGuest
	mergeBackupState(&g, &pveBackupState{taskOK: &ok, taskAt: night}, true)
	if g.BackupAt == nil || !g.BackupAt.Equal(night) || g.BackupStorage != "" {
		t.Errorf("erfolgreicher Lauf hätte zählen müssen: %+v", g)
	}

	// Älteres Archiv auf einem lesbaren Speicher, neuerer Lauf auf dem schlafenden:
	// der neuere gilt.
	g = shared.ProxmoxGuest{}
	mergeBackupState(&g, &pveBackupState{at: older, storage: "backup-pi_1", size: 9, taskOK: &ok, taskAt: night}, true)
	if g.BackupAt == nil || !g.BackupAt.Equal(night) || g.BackupStorage != "" {
		t.Errorf("neuerer Lauf hätte das ältere Archiv ablösen müssen: %+v", g)
	}

	// Alle Speicher lesbar, Archiv fehlt trotz erfolgreichem Lauf: dann ist es wirklich
	// weg (z. B. von Hand gelöscht) – kein Backup.
	g = shared.ProxmoxGuest{}
	mergeBackupState(&g, &pveBackupState{taskOK: &ok, taskAt: night}, false)
	if g.BackupAt != nil {
		t.Errorf("bei lesbaren Speichern zählt nur das Listing: %+v", g)
	}

	// Fehlgeschlagener Lauf ist kein Beleg, auch wenn der Speicher schläft.
	g = shared.ProxmoxGuest{}
	mergeBackupState(&g, &pveBackupState{taskOK: &fail, taskAt: night, taskMsg: "device busy"}, true)
	if g.BackupAt != nil || g.BackupTaskStatus != "failed" {
		t.Errorf("fehlgeschlagener Lauf darf nicht als Backup zählen: %+v", g)
	}
}

// Statuswerte wie auf dem echten PVE 9.2 beobachtet: ein schlafendes NFS-Ziel meldet
// "unknown", deaktivierte Speicher fehlen in /cluster/resources ganz.
func TestHasUnreadableBackupStorage(t *testing.T) {
	awake := []Resource{
		{Type: "storage", Storage: "local", Content: "vztmpl,backup,import,iso", Status: "available"},
		{Type: "storage", Storage: "local-lvm", Content: "images,rootdir", Status: "available"},
		{Type: "storage", Storage: "backup-pi_1", Content: "backup", Status: "available", Shared: 1},
	}
	if hasUnreadableBackupStorage(awake) {
		t.Error("alle Backup-Speicher verfügbar – nicht blind")
	}
	asleep := append(awake[:2:2],
		Resource{Type: "storage", Storage: "backup-pi_1", Content: "backup", Status: "unknown", Shared: 1})
	if !hasUnreadableBackupStorage(asleep) {
		t.Error("schlafendes NFS-Ziel muss erkannt werden")
	}
	// Ein nicht verfügbarer Speicher OHNE Backup-Inhalt spielt keine Rolle.
	other := append(awake[:1:1],
		Resource{Type: "storage", Storage: "iso-nfs", Content: "iso", Status: "unknown"})
	if hasUnreadableBackupStorage(other) {
		t.Error("Speicher ohne Backup-Inhalt darf den Blick nicht trüben")
	}
}

func TestParseBackupStorages(t *testing.T) {
	res := []Resource{
		{Type: "storage", Node: "pve", Storage: "local", Content: "iso,vztmpl"},
		{Type: "storage", Node: "pve", Storage: "backup-pi_2", Content: "backup", Status: "available"},
		{Type: "storage", Node: "pve", Storage: "backup-pi_1", Content: "images,backup", Status: "unavailable"},
		{Type: "storage", Node: "pve2", Storage: "backup-pi_1", Content: "backup", Shared: 1},
		{Type: "qemu", Node: "pve", VMID: 107},
	}
	got := parseBackupStorages(res)
	if len(got) != 2 {
		t.Fatalf("erwartet 2 Speicher, bekam %d: %+v", len(got), got)
	}
	// Nach Namen sortiert, je Name einmal – und "unavailable" bleibt drin (ein NFS-Ziel
	// auf einem schlafenden Rechner soll wählbar bleiben).
	if got[0].Name != "backup-pi_1" || got[1].Name != "backup-pi_2" {
		t.Errorf("falsche Reihenfolge/Namen: %+v", got)
	}
}

func TestParseVzdumpChange(t *testing.T) {
	log := []string{
		"INFO: Starting Backup of VM 100 (qemu)",
		"INFO: using fast incremental mode (dirty-bitmap), 1.6 GiB dirty of 32.0 GiB total",
		"INFO: backup was done incrementally, reused 30.40 GiB (95%)",
		"INFO: Finished Backup of VM 100 (00:00:21)",
		"INFO: Starting Backup of VM 101 (lxc)",
		"INFO: had to backup 157.18 MiB of 1.65 GiB (compressed 56.50 MiB) in 7.33s",
		"INFO: Finished Backup of VM 101 (00:00:09)",
		"INFO: Starting Backup of VM 102 (qemu)",
		"INFO: Finished Backup of VM 102 (00:01:00)", // z. B. vzdump auf Verzeichnis: keine Angabe
	}
	r := ParseVzdumpLog(log, "OK")
	if r[100].ChangedPct != 5 || r[100].ChangedBytes < 1500<<20 || r[100].ChangedBytes > 1700<<20 {
		t.Errorf("VM 100: %+v", r[100])
	}
	if r[101].ChangedBytes != parseSize("157.18 MiB") || r[101].ChangedPct < 9 || r[101].ChangedPct > 10 {
		t.Errorf("CT 101: %+v", r[101])
	}
	if r[102].ChangedPct != -1 {
		t.Errorf("102 ohne Angabe muss unbekannt sein: %+v", r[102])
	}
	if parseSize("1.5 GiB") != 1610612736 || parseSize("512 B") != 512 {
		t.Error("parseSize")
	}
}

// Echter Auszug (PVE 9.3, Container nach PBS 4.2): beide Zeilen stehen im Log.
func TestParseVzdumpChangeRealCT(t *testing.T) {
	log := []string{
		"INFO: starting new backup job: vzdump 100 --mode snapshot --storage pbs-test",
		"INFO: Starting Backup of VM 100 (lxc)",
		"INFO: root.pxar: had to backup 307.493 MiB of 824.067 MiB (compressed 302.974 MiB) in 5.57 s (average 55.196 MiB/s)",
		"INFO: root.pxar: backup was done incrementally, reused 516.574 MiB (62.7%)",
		"INFO: Finished Backup of VM 100 (00:00:07)",
	}
	r := ParseVzdumpLog(log, "OK")[100]
	if r.Storage != "pbs-test" {
		t.Fatalf("Speicher aus dem Aufruf: %q", r.Storage)
	}
	if r.ChangedPct < 37 || r.ChangedPct > 37.5 || r.ChangedBytes < 300<<20 || r.ChangedBytes > 315<<20 {
		t.Fatalf("CT 100: %+v", r)
	}
}
