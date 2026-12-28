package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
	"github.com/boonkerz/roster/internal/shared"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	return storetest.Open(t)
}

func TestUserLifecycle(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	if n, _ := st.CountUsers(ctx); n != 0 {
		t.Fatalf("erwartete 0 benutzer, bekam %d", n)
	}
	u := &model.User{ID: store.NewID(), Username: "alice", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: "x"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	got, err := st.GetUserByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if got.Role != model.RoleAdmin {
		t.Errorf("rolle = %q, erwartet admin", got.Role)
	}
	if _, err := st.GetUserByUsername(ctx, "bob"); err != store.ErrNotFound {
		t.Errorf("erwartete ErrNotFound, bekam %v", err)
	}
}

func TestEnrollmentTokenConsume(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	tok := &model.EnrollmentToken{ID: store.NewID(), Label: "test", MaxUses: 1}
	hash := auth.HashToken("geheim")
	if err := st.CreateEnrollmentToken(ctx, tok, hash); err != nil {
		t.Fatalf("CreateEnrollmentToken: %v", err)
	}
	if _, err := st.ConsumeEnrollmentToken(ctx, hash); err != nil {
		t.Fatalf("erste nutzung sollte ok sein: %v", err)
	}
	if _, err := st.ConsumeEnrollmentToken(ctx, hash); err != store.ErrTokenExhausted {
		t.Errorf("zweite nutzung sollte erschöpft sein, bekam %v", err)
	}
	if _, err := st.ConsumeEnrollmentToken(ctx, auth.HashToken("falsch")); err != store.ErrNotFound {
		t.Errorf("unbekanntes token sollte ErrNotFound geben, bekam %v", err)
	}
}

// TestEnrollmentTokenConcurrent: bei max_uses=3 und 20 gleichzeitigen Enrollments
// dürfen genau 3 durchkommen (Zählen per bedingtem UPDATE statt Lesen-dann-Schreiben).
func TestEnrollmentTokenConcurrent(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	hash := auth.HashToken("parallel")
	if err := st.CreateEnrollmentToken(ctx, &model.EnrollmentToken{ID: store.NewID(), Label: "p", MaxUses: 3}, hash); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := st.ConsumeEnrollmentToken(ctx, hash); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 3 {
		t.Fatalf("%d enrollments durchgekommen, erwartet 3", ok)
	}
}

func TestDeviceInventoryAndRevoke(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	dev := &model.Device{ID: store.NewID(), Hostname: "pc01", OS: "windows"}
	token := auth.HashToken("agent-token")
	if err := st.CreateDevice(ctx, dev, token); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}

	inv := shared.Inventory{
		Hostname:    "pc01",
		CPUModel:    "Test CPU",
		CPUCores:    8,
		MemoryBytes: 1 << 34,
		Interfaces: []shared.Interface{
			{Name: "eth0", MAC: "aa:bb:cc:dd:ee:ff", IPv4: []string{"10.0.0.5"}},
		},
	}
	if err := st.UpdateInventory(ctx, dev.ID, inv); err != nil {
		t.Fatalf("UpdateInventory: %v", err)
	}

	got, err := st.GetDevice(ctx, dev.ID)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if got.LastSeen == nil {
		t.Error("last_seen sollte gesetzt sein")
	}
	if len(got.Interfaces) != 1 || got.Interfaces[0].IPv4 != "10.0.0.5" {
		t.Errorf("interfaces falsch: %+v", got.Interfaces)
	}

	// Zweiter Checkin ersetzt die Interfaces (kein Duplikat).
	if err := st.UpdateInventory(ctx, dev.ID, inv); err != nil {
		t.Fatalf("zweiter UpdateInventory: %v", err)
	}
	got, _ = st.GetDevice(ctx, dev.ID)
	if len(got.Interfaces) != 1 {
		t.Errorf("interfaces sollten ersetzt werden, bekam %d", len(got.Interfaces))
	}

	// Token-Lookup vor und nach Widerruf.
	if _, err := st.DeviceByTokenHash(ctx, token); err != nil {
		t.Fatalf("DeviceByTokenHash: %v", err)
	}
	if err := st.RevokeDevice(ctx, dev.ID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	if _, err := st.DeviceByTokenHash(ctx, token); err != store.ErrNotFound {
		t.Errorf("nach widerruf sollte token nicht mehr auffindbar sein, bekam %v", err)
	}

	// Inventar-Snapshots werden auf ~1×/Tag pro Gerät gedrosselt: zwei Check-ins
	// kurz hintereinander erzeugen nur EINEN Snapshot (sonst würde die Tabelle bei
	// häufigem Check-in unbegrenzt wachsen).
	hist, err := st.InventoryHistory(ctx, dev.ID, 10)
	if err != nil {
		t.Fatalf("InventoryHistory: %v", err)
	}
	if len(hist) != 1 {
		t.Errorf("erwartete 1 gedrosselten snapshot, bekam %d", len(hist))
	}
}

func TestSoftwareDedupeNoPhantomEvents(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "srv", OS: "windows"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	dup := shared.Inventory{Hostname: "srv", Software: []shared.SoftwarePackage{
		{Name: "Runtime", Version: "6.0.27.33320"},
		{Name: "Runtime", Version: "48.108.8836"}, // Doppel-Name (Registry-Artefakt)
		{Name: "Other", Version: "1.0"},
	}}
	if err := st.UpdateInventory(ctx, dev.ID, dup); err != nil { // Baseline
		t.Fatalf("UpdateInventory 1: %v", err)
	}
	start := time.Now().Add(-time.Hour)

	// Zweiter Check-in, gleiche Menge nur umsortiert → darf KEIN Event erzeugen.
	dup.Software = []shared.SoftwarePackage{
		{Name: "Other", Version: "1.0"},
		{Name: "Runtime", Version: "48.108.8836"},
		{Name: "Runtime", Version: "6.0.27.33320"},
	}
	if err := st.UpdateInventory(ctx, dev.ID, dup); err != nil {
		t.Fatalf("UpdateInventory 2: %v", err)
	}
	ev, err := st.SoftwareEventsSince(ctx, dev.ID, start)
	if err != nil {
		t.Fatalf("SoftwareEventsSince: %v", err)
	}
	if len(ev) != 0 {
		t.Fatalf("keine Phantom-Events erwartet, bekam %d: %+v", len(ev), ev)
	}

	// Echte Änderung → genau ein Event.
	dup.Software = []shared.SoftwarePackage{
		{Name: "Runtime", Version: "48.108.8836"},
		{Name: "Runtime", Version: "6.0.27.33320"},
		{Name: "Other", Version: "2.0"},
	}
	if err := st.UpdateInventory(ctx, dev.ID, dup); err != nil {
		t.Fatalf("UpdateInventory 3: %v", err)
	}
	ev, _ = st.SoftwareEventsSince(ctx, dev.ID, start)
	if len(ev) != 1 || ev[0].Name != "Other" || ev[0].Change != "updated" {
		t.Fatalf("erwartete genau 1 updated-Event für Other, bekam %+v", ev)
	}
}

func TestDockerInventory(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "dockerhost", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}

	cs := []shared.DockerContainer{
		{ContainerID: "abc123", Name: "web", Image: "nginx:latest", State: "exited", Status: "Exited (0)"},
		{ContainerID: "def456", Name: "db", Image: "postgres:16", State: "running", Status: "Up 1h", Compose: "shop"},
	}
	if err := st.ReplaceDockerContainers(ctx, dev.ID, cs); err != nil {
		t.Fatalf("ReplaceDockerContainers: %v", err)
	}
	got, err := st.DockerContainersFor(ctx, dev.ID)
	if err != nil {
		t.Fatalf("DockerContainersFor: %v", err)
	}
	// Laufende zuerst.
	if len(got) != 2 || got[0].Name != "db" || got[0].State != "running" || got[0].Compose != "shop" {
		t.Fatalf("Container-Reihenfolge/Inhalt falsch: %+v", got)
	}
	// Replace ersetzt vollständig.
	if err := st.ReplaceDockerContainers(ctx, dev.ID, nil); err != nil {
		t.Fatalf("Replace leer: %v", err)
	}
	if got, _ := st.DockerContainersFor(ctx, dev.ID); len(got) != 0 {
		t.Fatalf("nach leerem Replace sollten 0 Container übrig sein: %d", len(got))
	}

	ims := []shared.DockerImage{{Repository: "nginx", Tag: "latest", ImageID: "111", Size: "142MB"}}
	if err := st.ReplaceDockerImages(ctx, dev.ID, ims); err != nil {
		t.Fatalf("ReplaceDockerImages: %v", err)
	}
	gi, err := st.DockerImagesFor(ctx, dev.ID)
	if err != nil || len(gi) != 1 || gi[0].Repository != "nginx" || gi[0].Size != "142MB" {
		t.Fatalf("DockerImagesFor: %v / %+v", err, gi)
	}
}

func TestProxmoxInventory(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pve1", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	backupAt := time.Date(2026, 9, 12, 1, 0, 41, 0, time.UTC)
	yes, no := true, false
	info := &shared.ProxmoxInfo{Version: "8.2.4", Guests: []shared.ProxmoxGuest{
		{Node: "pve1", VMID: 101, Type: "qemu", Name: "win-srv", Status: "running", CPUs: 4, CPU: 0.25,
			Mem: 2 << 30, MaxMem: 8 << 30, MaxDisk: 64 << 30, Uptime: 3600,
			BackupAt: &backupAt, BackupSize: 12 << 30, BackupStorage: "pbs", BackupCount: 14,
			BackupTaskStatus: "failed", BackupTaskAt: &backupAt, BackupTaskMsg: "no space left", BackupJob: &yes},
		{Node: "pve1", VMID: 100, Type: "lxc", Name: "dns", Status: "stopped", BackupJob: &no},
		{Node: "pve2", VMID: 9000, Type: "qemu", Name: "tpl", Status: "stopped", Template: true},
	}}
	if err := st.ReplaceProxmox(ctx, dev.ID, info); err != nil {
		t.Fatalf("ReplaceProxmox: %v", err)
	}

	got, err := st.GetDevice(ctx, dev.ID)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if got.ProxmoxVersion != "8.2.4" || len(got.ProxmoxGuests) != 3 {
		t.Fatalf("Version/Gäste: %q %d", got.ProxmoxVersion, len(got.ProxmoxGuests))
	}
	g := got.ProxmoxGuests
	if g[0].VMID != 100 || g[1].VMID != 101 || g[2].VMID != 9000 {
		t.Errorf("nicht nach VMID sortiert: %+v", g)
	}
	vm := g[1]
	if vm.Mem != 2<<30 || vm.MaxDisk != 64<<30 || vm.CPU != 0.25 || vm.BackupSize != 12<<30 || vm.BackupCount != 14 {
		t.Errorf("Zahlen falsch gespeichert: %+v", vm)
	}
	if vm.BackupAt == nil || !vm.BackupAt.Equal(backupAt) || vm.BackupTaskStatus != "failed" || vm.BackupTaskMsg != "no space left" {
		t.Errorf("Backup-Stand falsch gespeichert: %+v", vm)
	}
	if vm.BackupJob == nil || !*vm.BackupJob || g[0].BackupJob == nil || *g[0].BackupJob || g[2].BackupJob != nil {
		t.Errorf("backup_job (ja/nein/unbekannt) nicht erhalten: %v %v %v", vm.BackupJob, g[0].BackupJob, g[2].BackupJob)
	}
	if !g[2].Template || g[0].BackupAt != nil {
		t.Errorf("Vorlage/fehlendes Backup falsch: %+v %+v", g[2], g[0])
	}

	// Die Geräteliste trägt die Gäste für PVE-Hosts mit (Taskleisten-App).
	list, err := st.ListDevices(ctx, nil)
	if err != nil || len(list) != 1 || len(list[0].ProxmoxGuests) != 3 {
		t.Fatalf("ListDevices: %v / %+v", err, list)
	}

	// Kein PVE mehr gemeldet → Kennzeichnung und Gäste weg.
	if err := st.ReplaceProxmox(ctx, dev.ID, nil); err != nil {
		t.Fatalf("Replace nil: %v", err)
	}
	if got, _ := st.GetDevice(ctx, dev.ID); got.ProxmoxVersion != "" || len(got.ProxmoxGuests) != 0 {
		t.Fatalf("nach nil sollte das Gerät kein PVE-Host mehr sein: %q %d", got.ProxmoxVersion, len(got.ProxmoxGuests))
	}
}

func TestTemperaturesAndHistory(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "srv", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	temps := []shared.Temperature{
		{Sensor: "coretemp_package_id_0", Label: "CPU Package 0", Class: "cpu", Celsius: 61.5, High: 100, Critical: 100},
		{Sensor: "nvme_composite", Label: "NVMe Composite", Class: "disk", Celsius: 38, High: 69.8, Critical: 84.8},
		{Sensor: "acpitz", Label: "ACPI-Zone", Class: "board", Celsius: 27.8},
	}
	if err := st.ReplaceTemperatures(ctx, dev.ID, temps); err != nil {
		t.Fatalf("ReplaceTemperatures: %v", err)
	}
	got, err := st.GetDevice(ctx, dev.ID)
	if err != nil || len(got.Temperatures) != 3 {
		t.Fatalf("GetDevice: %v / %+v", err, got)
	}
	if got.Temperatures[0].Label != "CPU Package 0" || got.Temperatures[1].Critical != 84.8 || got.Temperatures[2].High != 0 {
		t.Errorf("Reihenfolge/Werte falsch: %+v", got.Temperatures)
	}
	if list, _ := st.ListDevices(ctx, nil); len(list) != 1 || len(list[0].Temperatures) != 3 {
		t.Errorf("Liste ohne Sensoren: %+v", list)
	}

	// Verlauf: Buckets mit Temperatur mitteln, ohne Temperatur bleibt temp nil.
	base := time.Now().Add(-time.Hour).UnixMilli() / 300000 * 300000
	t60, t70 := 60.0, 70.0
	for _, smp := range []struct {
		ts   int64
		temp *float64
	}{{base + 1000, &t60}, {base + 2000, &t70}, {base + 300000 + 1000, nil}} {
		if err := st.InsertMetricsSample(ctx, dev.ID, smp.ts, 10, 20, 30, smp.temp); err != nil {
			t.Fatalf("InsertMetricsSample: %v", err)
		}
	}
	pts, err := st.MetricsHistory(ctx, dev.ID, base, 300000)
	if err != nil || len(pts) != 2 {
		t.Fatalf("MetricsHistory: %v / %+v", err, pts)
	}
	if pts[0].Temp == nil || *pts[0].Temp != 65 {
		t.Errorf("Temperatur-Mittel falsch: %v", pts[0].Temp)
	}
	if pts[1].Temp != nil {
		t.Errorf("Bucket ohne Sensordaten muss temp=nil haben: %v", *pts[1].Temp)
	}

	pct := 42
	if err := st.ReplaceFans(ctx, dev.ID, []shared.Fan{
		{Sensor: "nct6798_fan1", Label: "CPU Fan", RPM: 1180, Max: 2200, Percent: &pct},
		{Sensor: "nct6798_fan3", Label: "Mainboard Lüfter 3", RPM: 0, Min: 300, Alarm: true},
	}); err != nil {
		t.Fatalf("ReplaceFans: %v", err)
	}
	gf, err := st.GetDevice(ctx, dev.ID)
	if err != nil || len(gf.Fans) != 2 || gf.Fans[0].Percent == nil || *gf.Fans[0].Percent != 42 ||
		gf.Fans[1].Percent != nil || !gf.Fans[1].Alarm || gf.Fans[1].Min != 300 || gf.Fans[0].Max != 2200 {
		t.Fatalf("Lüfter falsch gespeichert: %v / %+v", err, gf.Fans)
	}

	if err := st.ReplaceTemperatures(ctx, dev.ID, nil); err != nil {
		t.Fatalf("Replace leer: %v", err)
	}
	if got, _ := st.GetDevice(ctx, dev.ID); len(got.Temperatures) != 0 {
		t.Errorf("nach leerem Replace noch Sensoren: %+v", got.Temperatures)
	}
}

func TestBackupRunsAtomicFinish(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pve1", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	pol := &model.Policy{ID: store.NewID(), Name: "Backups"}
	if err := st.CreatePolicy(ctx, pol); err != nil {
		t.Fatalf("CreatePolicy: %v", err)
	}
	b := &model.PolicyBackup{
		PolicyID: pol.ID, Name: "Nachts", Type: "proxmox", Enabled: true,
		Config: map[string]any{"all": true, "storage": "pbs"},
		AtTime: "18:00", CatchUpMinutes: 360, TimeoutMinutes: 720, AfterWhen: "always",
	}
	if err := st.SaveBackup(ctx, b); err != nil {
		t.Fatalf("SaveBackup: %v", err)
	}
	if got, err := st.GetBackup(ctx, b.ID); err != nil || got.Name != "Nachts" || got.Config["storage"] != "pbs" || !got.Enabled {
		t.Fatalf("GetBackup: %v / %+v", err, got)
	}
	// Über die Richtlinie mitgeladen?
	if pols, err := st.ListPolicies(ctx); err != nil || len(pols) != 1 || len(pols[0].Backups) != 1 {
		t.Fatalf("Backups an der Richtlinie: %v / %+v", err, pols)
	}

	// Zeitplan-Anspruch gilt nur einmal je Zeitpunkt.
	slot := time.Date(2026, 9, 18, 18, 0, 0, 0, time.UTC)
	first, err := st.ClaimBackupSchedule(ctx, b.ID, slot)
	second, err2 := st.ClaimBackupSchedule(ctx, b.ID, slot)
	if err != nil || err2 != nil || !first || second {
		t.Fatalf("ClaimBackupSchedule: %v/%v %v/%v", first, err, second, err2)
	}
	if next, _ := st.ClaimBackupSchedule(ctx, b.ID, slot.Add(24*time.Hour)); !next {
		t.Error("am Folgetag muss der Anspruch wieder greifen")
	}

	// Lauf anlegen: derselbe Zeitpunkt darf kein zweites Mal entstehen.
	run := &model.BackupRun{BackupID: b.ID, DeviceID: dev.ID, TriggerType: "schedule", Status: "waiting", ScheduledAt: slot}
	if err := st.InsertBackupRun(ctx, run); err != nil {
		t.Fatalf("InsertBackupRun: %v", err)
	}
	dup := &model.BackupRun{BackupID: b.ID, DeviceID: dev.ID, TriggerType: "schedule", Status: "waiting", ScheduledAt: slot}
	if err := st.InsertBackupRun(ctx, dup); err == nil {
		t.Error("doppelter Lauf für denselben Zeitpunkt muss scheitern")
	}

	// Starten ist ebenfalls einmalig.
	started, err := st.StartBackupRun(ctx, run.ID, "cmd-1", slot.Add(time.Hour))
	again, err2 := st.StartBackupRun(ctx, run.ID, "cmd-2", slot.Add(time.Hour))
	if err != nil || err2 != nil || !started || again {
		t.Fatalf("StartBackupRun: %v/%v %v/%v", started, err, again, err2)
	}
	if got, err := st.BackupRunByCommand(ctx, "cmd-1"); err != nil || got == nil || got.ID != run.ID || got.BackupName != "Nachts" {
		t.Fatalf("BackupRunByCommand: %v / %+v", err, got)
	}

	// Kern der Sache: Checkin-Hook und Watchdog dürfen zusammen nur EINMAL abschließen.
	changed, err := st.FinishBackupRun(ctx, run.ID, "ok", 0, "2 Gäste gesichert", "log")
	changedAgain, err2 := st.FinishBackupRun(ctx, run.ID, "timeout", 1, "zu spät", "")
	if err != nil || err2 != nil || !changed || changedAgain {
		t.Fatalf("FinishBackupRun: %v/%v %v/%v", changed, err, changedAgain, err2)
	}
	got, err := st.BackupRun(ctx, run.ID)
	if err != nil || got.Status != "ok" || got.Summary != "2 Gäste gesichert" {
		t.Fatalf("Lauf nach Abschluss: %v / %+v", err, got)
	}

	// Offene Läufe auf dasselbe Folgegerät zählen (Schutz vor zu früher Folgeaktion).
	other := &model.BackupRun{BackupID: b.ID, DeviceID: dev.ID, TriggerType: "manual", Status: "running", ScheduledAt: slot.Add(time.Minute)}
	if err := st.InsertBackupRun(ctx, other); err != nil {
		t.Fatalf("zweiter Lauf: %v", err)
	}
	b.AfterDeviceID = &dev.ID
	if err := st.SaveBackup(ctx, b); err != nil {
		t.Fatalf("SaveBackup (Folgegerät): %v", err)
	}
	if n, err := st.OpenRunsForFollowDevice(ctx, dev.ID, run.ID); err != nil || n != 1 {
		t.Errorf("offene Läufe: %d (%v), erwartet 1", n, err)
	}
	if runs, err := st.BackupRunsForDevice(ctx, dev.ID, 10); err != nil || len(runs) != 2 {
		t.Errorf("Historie: %d (%v)", len(runs), err)
	}
}

func TestCustomFieldProps(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	// Quell-Liste mit den neuen Eigenschaften + Begleitfeld (wie der Handler es anlegt).
	f := &model.CustomField{ID: store.NewID(), Model: "device", Name: "domains", Type: "list",
		Managed: true, Link: true, SelectionField: "domains_selected"}
	if err := st.CreateCustomField(ctx, f); err != nil {
		t.Fatalf("CreateCustomField: %v", err)
	}
	if _, err := st.EnsureCustomField(ctx, "device", "domains_selected", "list"); err != nil {
		t.Fatalf("EnsureCustomField Begleitfeld: %v", err)
	}

	fields, err := st.CustomFields(ctx, "device")
	if err != nil {
		t.Fatalf("CustomFields: %v", err)
	}
	var src, comp *model.CustomField
	for i := range fields {
		switch fields[i].Name {
		case "domains":
			src = &fields[i]
		case "domains_selected":
			comp = &fields[i]
		}
	}
	if src == nil || !src.Managed || !src.Link || src.SelectionField != "domains_selected" {
		t.Fatalf("Eigenschaften nicht übernommen: %+v", src)
	}
	if comp == nil {
		t.Fatal("Begleitfeld domains_selected fehlt")
	}
	if comp.Managed || comp.SelectionField != "" {
		t.Fatalf("Begleitfeld sollte schlicht sein: %+v", comp)
	}

	// CustomFieldValues liefert die Flags je Feld mit.
	vals, err := st.CustomFieldValues(ctx, "device", "dev-x")
	if err != nil {
		t.Fatalf("CustomFieldValues: %v", err)
	}
	var found bool
	for _, cv := range vals {
		if cv.Field.Name == "domains" {
			found = cv.Field.Managed && cv.Field.Link && cv.Field.SelectionField == "domains_selected"
		}
	}
	if !found {
		t.Fatal("Flags kamen über CustomFieldValues nicht durch")
	}
}

func TestAlertChannelScopeAndSeverity(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}

	save := func(c model.AlertChannel) {
		if err := st.SaveAlertChannel(ctx, c); err != nil {
			t.Fatalf("SaveAlertChannel: %v", err)
		}
	}
	cfg := map[string]string{"url": "http://x"}
	save(model.AlertChannel{ID: store.NewID(), Type: "webhook", Name: "G", Enabled: true, Config: cfg, MinSeverity: "warning"})
	scopedID := store.NewID()
	save(model.AlertChannel{ID: scopedID, Type: "webhook", Name: "S", Enabled: true, Config: cfg, MinSeverity: "critical",
		Assignments: []model.ChannelScope{{TargetType: "device", TargetID: dev.ID}}})
	save(model.AlertChannel{ID: store.NewID(), Type: "webhook", Name: "O", Enabled: true, Config: cfg,
		Assignments: []model.ChannelScope{{TargetType: "device", TargetID: "anderes-geraet"}}})
	save(model.AlertChannel{ID: store.NewID(), Type: "webhook", Name: "Off", Enabled: false, Config: cfg})

	chs, err := st.ChannelsForDevice(ctx, dev.ID)
	if err != nil {
		t.Fatalf("ChannelsForDevice: %v", err)
	}
	names := map[string]bool{}
	for _, c := range chs {
		names[c.Name] = true
	}
	if len(chs) != 2 || !names["G"] || !names["S"] || names["O"] || names["Off"] {
		t.Fatalf("Geltungsbereich falsch aufgelöst: %v", names)
	}

	got, err := st.AlertChannel(ctx, scopedID)
	if err != nil {
		t.Fatalf("AlertChannel: %v", err)
	}
	if got.MinSeverity != "critical" || len(got.Assignments) != 1 || got.Assignments[0].TargetID != dev.ID {
		t.Fatalf("Round-Trip falsch: %+v", got)
	}

	// AlertChannels lädt je Kanal die Zuweisungen nach – muss ohne Verbindungs-
	// Deadlock laufen (SetMaxOpenConns(1)).
	all, err := st.AlertChannels(ctx)
	if err != nil || len(all) != 4 {
		t.Fatalf("AlertChannels: %v / %d", err, len(all))
	}
	for _, c := range all {
		if c.Name == "S" && (len(c.Assignments) != 1 || c.Assignments[0].TargetID != dev.ID) {
			t.Fatalf("AlertChannels-Zuweisung falsch: %+v", c)
		}
	}

	pol := &model.Policy{ID: store.NewID(), Name: "p"}
	if err := st.CreatePolicy(ctx, pol); err != nil {
		t.Fatalf("CreatePolicy: %v", err)
	}
	chk := &model.PolicyCheck{ID: store.NewID(), PolicyID: pol.ID, Name: "c", Type: "disk", Severity: "warning"}
	if err := st.AddCheck(ctx, chk); err != nil {
		t.Fatalf("AddCheck: %v", err)
	}
	sev, err := st.CheckSeverities(ctx, []string{chk.ID})
	if err != nil || sev[chk.ID] != "warning" {
		t.Fatalf("CheckSeverities: %v / %v", sev, err)
	}

	// UpdateCheck: Typ/Name/Config/Severity ändern und zurücklesen.
	chk.Name = "web"
	chk.Type = "http"
	chk.Severity = "critical"
	chk.Config = map[string]any{"url": "https://x.de", "contains": "OK"}
	if err := st.UpdateCheck(ctx, chk); err != nil {
		t.Fatalf("UpdateCheck: %v", err)
	}
	pols, err := st.ListPolicies(ctx)
	if err != nil {
		t.Fatalf("ListPolicies: %v", err)
	}
	var gotChk *model.PolicyCheck
	for i := range pols {
		for j := range pols[i].Checks {
			if pols[i].Checks[j].ID == chk.ID {
				gotChk = &pols[i].Checks[j]
			}
		}
	}
	if gotChk == nil {
		t.Fatal("aktualisierter Check nicht gefunden")
	}
	if gotChk.Name != "web" || gotChk.Type != "http" || gotChk.Severity != "critical" || gotChk.Config["contains"] != "OK" {
		t.Fatalf("UpdateCheck nicht übernommen: %+v", gotChk)
	}
}

func TestRemediation(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	fix := &model.Script{ID: store.NewID(), Name: "Restart svc", Shell: "shell", Content: "echo fix"}
	if err := st.CreateScript(ctx, fix); err != nil {
		t.Fatalf("CreateScript: %v", err)
	}
	pol := &model.Policy{ID: store.NewID(), Name: "p"}
	if err := st.CreatePolicy(ctx, pol); err != nil {
		t.Fatalf("CreatePolicy: %v", err)
	}
	// Check ohne Remediation -> kein Skript.
	plain := &model.PolicyCheck{ID: store.NewID(), PolicyID: pol.ID, Name: "plain", Type: "disk", Severity: "critical"}
	if err := st.AddCheck(ctx, plain); err != nil {
		t.Fatalf("AddCheck plain: %v", err)
	}
	if _, err := st.RemediationScript(ctx, plain.ID); err != store.ErrNotFound {
		t.Fatalf("erwartet ErrNotFound, bekam: %v", err)
	}
	// Check mit Remediation -> Skript wird geliefert und in checksOf zurückgegeben.
	chk := &model.PolicyCheck{ID: store.NewID(), PolicyID: pol.ID, Name: "c", Type: "disk", Severity: "critical", RemediationScriptID: &fix.ID}
	if err := st.AddCheck(ctx, chk); err != nil {
		t.Fatalf("AddCheck: %v", err)
	}
	sc, err := st.RemediationScript(ctx, chk.ID)
	if err != nil || sc.ID != fix.ID || sc.Content != "echo fix" {
		t.Fatalf("RemediationScript: %+v / %v", sc, err)
	}
	got, err := st.ListPolicies(ctx)
	if err != nil || len(got) != 1 || len(got[0].Checks) != 2 {
		t.Fatalf("ListPolicies: %v / %+v", err, got)
	}
	var found bool
	for _, c := range got[0].Checks {
		if c.ID == chk.ID {
			if c.RemediationScriptID == nil || *c.RemediationScriptID != fix.ID {
				t.Fatalf("RemediationScriptID nicht durchgereicht: %+v", c)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("Check nicht in ListPolicies gefunden")
	}
	// Cooldown: erst fällig, nach Markierung nicht mehr, nach Ablauf wieder.
	dev := "dev1"
	if !st.RemediationDue(ctx, dev, chk.ID, time.Hour) {
		t.Fatalf("erste Remediation sollte fällig sein")
	}
	if err := st.MarkRemediation(ctx, dev, chk.ID, time.Now()); err != nil {
		t.Fatalf("MarkRemediation: %v", err)
	}
	if st.RemediationDue(ctx, dev, chk.ID, time.Hour) {
		t.Fatalf("innerhalb Cooldown sollte nicht fällig sein")
	}
	if !st.RemediationDue(ctx, dev, chk.ID, time.Nanosecond) {
		t.Fatalf("nach Ablauf sollte wieder fällig sein")
	}
	// Upsert: erneutes Markieren aktualisiert nur (kein Fehler).
	if err := st.MarkRemediation(ctx, dev, chk.ID, time.Now()); err != nil {
		t.Fatalf("MarkRemediation upsert: %v", err)
	}
}

func TestCustomFieldsAndCollector(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	// Hierarchie: client -> site -> device.
	cl := &model.Client{ID: store.NewID(), Name: "Acme"}
	if err := st.CreateClient(ctx, cl); err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	site := &model.Site{ID: store.NewID(), ClientID: cl.ID, Name: "HQ"}
	if err := st.CreateSite(ctx, site); err != nil {
		t.Fatalf("CreateSite: %v", err)
	}
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	if err := st.SetDeviceSite(ctx, dev.ID, &site.ID); err != nil {
		t.Fatalf("SetDeviceSite: %v", err)
	}

	// Definition + manueller Wert (Liste als JSON).
	f := &model.CustomField{ID: store.NewID(), Model: "device", Name: "tags", Type: "list", Options: []string{}, Default: ""}
	if err := st.CreateCustomField(ctx, f); err != nil {
		t.Fatalf("CreateCustomField: %v", err)
	}
	if err := st.SetCustomFieldValue(ctx, f.ID, dev.ID, `["a","b"]`); err != nil {
		t.Fatalf("SetCustomFieldValue: %v", err)
	}
	vals, err := st.CustomFieldValues(ctx, "device", dev.ID)
	if err != nil || len(vals) != 1 || vals[0].Value != `["a","b"]` {
		t.Fatalf("CustomFieldValues: %v / %+v", err, vals)
	}
	// Sammelabruf: alle gesetzten Werte, wahlweise auf Standorte begrenzt.
	all, err := st.AllCustomFieldValues(ctx, "device", nil)
	if err != nil || len(all) != 1 || all[0].EntityID != dev.ID || all[0].Field.Name != "tags" || all[0].Value != `["a","b"]` {
		t.Fatalf("AllCustomFieldValues: %v / %+v", err, all)
	}
	if all, err = st.AllCustomFieldValues(ctx, "device", map[string]bool{site.ID: true}); err != nil || len(all) != 1 {
		t.Fatalf("AllCustomFieldValues(site): %v / %+v", err, all)
	}
	if all, err = st.AllCustomFieldValues(ctx, "device", map[string]bool{"other": true}); err != nil || len(all) != 0 {
		t.Fatalf("AllCustomFieldValues(fremder Standort): %v / %+v", err, all)
	}
	if all, err = st.AllCustomFieldValues(ctx, "device", map[string]bool{}); err != nil || len(all) != 0 {
		t.Fatalf("AllCustomFieldValues(leer): %v / %+v", err, all)
	}

	// JSON-Collector mit Typ-Inferenz und Auto-Anlage auf allen Ebenen.
	out := `{"status":0,"agent":{"anydeskId":"123456","online":true,"hosts":["x","y"]},"client":{"vertrag":"Gold"},"site":{"vlan":"42"}}`
	if err := st.ApplyCollected(ctx, dev.ID, out); err != nil {
		t.Fatalf("ApplyCollected: %v", err)
	}
	byName := func(mdl, eid string) map[string]model.CustomFieldValue {
		vs, e := st.CustomFieldValues(ctx, mdl, eid)
		if e != nil {
			t.Fatalf("CustomFieldValues(%s): %v", mdl, e)
		}
		m := map[string]model.CustomFieldValue{}
		for _, v := range vs {
			m[v.Field.Name] = v
		}
		return m
	}
	dm := byName("device", dev.ID)
	if dm["anydeskId"].Field.Type != "text" || dm["anydeskId"].Value != "123456" {
		t.Fatalf("anydeskId falsch: %+v", dm["anydeskId"])
	}
	if dm["online"].Field.Type != "checkbox" || dm["online"].Value != "true" {
		t.Fatalf("online falsch: %+v", dm["online"])
	}
	if dm["hosts"].Field.Type != "list" || dm["hosts"].Value != `["x","y"]` {
		t.Fatalf("hosts falsch: %+v", dm["hosts"])
	}
	if byName("client", cl.ID)["vertrag"].Value != "Gold" {
		t.Fatalf("client.vertrag falsch")
	}
	if byName("site", site.ID)["vlan"].Value != "42" {
		t.Fatalf("site.vlan falsch")
	}

	// Platzhalter-Ersetzung (Liste komma-getrennt, Client-/Site-Ebene).
	agent, client, siteM, err := st.FieldMapsForDevice(ctx, dev.ID)
	if err != nil {
		t.Fatalf("FieldMapsForDevice: %v", err)
	}
	script := "id={{agent.anydeskId}} hosts={{agent.hosts}} vertrag={{client.vertrag}} vlan={{site.vlan}}"
	got := store.SubstituteFields(script, agent, client, siteM)
	want := "id=123456 hosts=x,y vertrag=Gold vlan=42"
	if got != want {
		t.Fatalf("Substitution falsch:\n got=%q\nwant=%q", got, want)
	}
}

func TestSubstituteFieldsFilters(t *testing.T) {
	agent := map[string]string{
		"domains": `["a.de","b.de","c.de"]`,
		"name":    "srv1",
	}
	none := map[string]string{}
	cases := map[string]string{
		"{{agent.domains}}":                      "a.de,b.de,c.de",
		"{{ agent.domains | first }}":            "a.de",
		"{{agent.domains|last}}":                 "c.de",
		"{{ agent.domains | nth(1) }}":           "b.de",
		"{{ agent.domains | count }}":            "3",
		`{{ agent.domains | join(" ") }}`:        "a.de b.de c.de",
		"{{ agent.name | upper }}":               "SRV1",
		`{{ agent.fehlt | default("x") }}`:       "x",
		"https://{{agent.domains|first}}/x":      "https://a.de/x",
		"{{agent.domains|first}}-{{agent.name}}": "a.de-srv1",
	}
	for in, want := range cases {
		if got := store.SubstituteFields(in, agent, none, none); got != want {
			t.Errorf("SubstituteFields(%q) = %q, erwartet %q", in, got, want)
		}
	}
}

func TestPruneHistory(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	pol := &model.Policy{ID: store.NewID(), Name: "p"}
	if err := st.CreatePolicy(ctx, pol); err != nil {
		t.Fatalf("CreatePolicy: %v", err)
	}
	if err := st.AddTask(ctx, &model.PolicyTask{ID: "task-a", PolicyID: pol.ID, Name: "a"}); err != nil {
		t.Fatalf("AddTask: %v", err)
	}
	old := time.Now().Add(-40 * 24 * time.Hour)
	recent := time.Now().Add(-2 * 24 * time.Hour)
	if err := st.SaveTaskResults(ctx, dev.ID, []shared.TaskResult{
		{TaskID: "task-a", ExitCode: 0, Output: "alt", RanAt: old},
		{TaskID: "task-a", ExitCode: 0, Output: "neu", RanAt: recent},
	}); err != nil {
		t.Fatalf("SaveTaskResults: %v", err)
	}
	tasks, _, err := st.PruneHistory(ctx, time.Now().Add(-30*24*time.Hour), time.Now().Add(-60*24*time.Hour))
	if err != nil {
		t.Fatalf("PruneHistory: %v", err)
	}
	if tasks != 1 {
		t.Fatalf("erwartete 1 gelöschten Task-Lauf, bekam %d", tasks)
	}
	res, err := st.TaskResultsFor(ctx, dev.ID, 10)
	if err != nil {
		t.Fatalf("TaskResultsFor: %v", err)
	}
	if len(res) != 1 || res[0].Output != "neu" {
		t.Fatalf("erwartete nur den neuen Lauf, bekam %+v", res)
	}
}

func TestCheckEvents(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	cid := "check-1"
	save := func(status string) []model.CheckEvent {
		ev, err := st.SaveCheckResults(ctx, dev.ID, []shared.CheckResult{{CheckID: cid, Status: status, Output: status}})
		if err != nil {
			t.Fatalf("SaveCheckResults(%s): %v", status, err)
		}
		return ev
	}
	// Erstmeldung gut -> kein Ereignis.
	if ev := save("passing"); len(ev) != 0 {
		t.Fatalf("Erstmeldung passing sollte kein Ereignis erzeugen, bekam %d", len(ev))
	}
	// gut -> warning = Ereignis.
	if ev := save("warning"); len(ev) != 1 || ev[0].OldStatus != "passing" || ev[0].NewStatus != "warning" {
		t.Fatalf("erwartete passing→warning, bekam %+v", ev)
	}
	// gleich bleiben -> kein Ereignis.
	if ev := save("warning"); len(ev) != 0 {
		t.Fatalf("unveränderter Status sollte kein Ereignis erzeugen, bekam %d", len(ev))
	}
	// warning -> passing = Recovery-Ereignis.
	if ev := save("passing"); len(ev) != 1 || ev[0].OldStatus != "warning" || ev[0].NewStatus != "passing" {
		t.Fatalf("erwartete warning→passing (Recovery), bekam %+v", ev)
	}
	hist, err := st.CheckEventsFor(ctx, dev.ID, 10)
	if err != nil {
		t.Fatalf("CheckEventsFor: %v", err)
	}
	if len(hist) != 2 {
		t.Fatalf("erwartete 2 Verlaufseinträge, bekam %d", len(hist))
	}
	// notified markieren.
	if err := st.MarkEventsNotified(ctx, []string{hist[0].ID}, time.Now()); err != nil {
		t.Fatalf("MarkEventsNotified: %v", err)
	}
	hist, _ = st.CheckEventsFor(ctx, dev.ID, 10)
	if !hist[0].Notified || hist[0].NotifiedAt == nil {
		t.Fatalf("jüngstes Ereignis sollte als benachrichtigt markiert sein: %+v", hist[0])
	}
}

func TestLatestTaskResults(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	pol := &model.Policy{ID: store.NewID(), Name: "p"}
	if err := st.CreatePolicy(ctx, pol); err != nil {
		t.Fatalf("CreatePolicy: %v", err)
	}
	if err := st.AddTask(ctx, &model.PolicyTask{ID: "task-a", PolicyID: pol.ID, Name: "a"}); err != nil {
		t.Fatalf("AddTask a: %v", err)
	}
	if err := st.AddTask(ctx, &model.PolicyTask{ID: "task-b", PolicyID: pol.ID, Name: "b"}); err != nil {
		t.Fatalf("AddTask b: %v", err)
	}
	old := time.Now().Add(-2 * time.Hour)
	mid := time.Now().Add(-1 * time.Hour)
	now := time.Now()
	// task-a: zwei Läufe (alt + neu), task-b: ein Lauf.
	if err := st.SaveTaskResults(ctx, dev.ID, []shared.TaskResult{
		{TaskID: "task-a", ExitCode: 1, Output: "a-alt", RanAt: old},
		{TaskID: "task-a", ExitCode: 0, Output: "a-neu", RanAt: now},
		{TaskID: "task-b", ExitCode: 0, Output: "b", RanAt: mid},
	}); err != nil {
		t.Fatalf("SaveTaskResults: %v", err)
	}
	latest, err := st.LatestTaskResultsFor(ctx, dev.ID)
	if err != nil {
		t.Fatalf("LatestTaskResultsFor: %v", err)
	}
	if len(latest) != 2 {
		t.Fatalf("erwartete 2 Einträge (je Task einer), bekam %d: %+v", len(latest), latest)
	}
	byTask := map[string]model.TaskResult{}
	for _, r := range latest {
		byTask[r.TaskID] = r
	}
	if byTask["task-a"].Output != "a-neu" || byTask["task-a"].ExitCode != 0 {
		t.Fatalf("task-a sollte den neuesten Lauf liefern: %+v", byTask["task-a"])
	}
	// Historie liefert weiterhin alle Läufe.
	all, _ := st.TaskResultsFor(ctx, dev.ID, 10)
	if len(all) != 3 {
		t.Fatalf("Historie sollte 3 Läufe haben, bekam %d", len(all))
	}
}

func TestSoftwareChangeTracking(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	inv := func(sw ...shared.SoftwarePackage) shared.Inventory {
		return shared.Inventory{Hostname: "pc", Software: sw}
	}
	// 1) Erstinventar = Baseline -> keine Events.
	if err := st.UpdateInventory(ctx, dev.ID, inv(
		shared.SoftwarePackage{Name: "Firefox", Version: "120"},
		shared.SoftwarePackage{Name: "7zip", Version: "23"},
	)); err != nil {
		t.Fatalf("UpdateInventory 1: %v", err)
	}
	if ev, _ := st.SoftwareEventsFor(ctx, dev.ID, 10); len(ev) != 0 {
		t.Fatalf("Baseline sollte keine Events erzeugen, bekam %d", len(ev))
	}
	// 2) Firefox aktualisiert, 7zip entfernt, VLC neu.
	if err := st.UpdateInventory(ctx, dev.ID, inv(
		shared.SoftwarePackage{Name: "Firefox", Version: "121"},
		shared.SoftwarePackage{Name: "VLC", Version: "3.0"},
	)); err != nil {
		t.Fatalf("UpdateInventory 2: %v", err)
	}
	ev, _ := st.SoftwareEventsFor(ctx, dev.ID, 10)
	got := map[string]model.SoftwareEvent{}
	for _, e := range ev {
		got[e.Name] = e
	}
	if got["Firefox"].Change != "updated" || got["Firefox"].OldVersion != "120" || got["Firefox"].Version != "121" {
		t.Fatalf("Firefox-Update falsch: %+v", got["Firefox"])
	}
	if got["7zip"].Change != "removed" || got["7zip"].Version != "23" {
		t.Fatalf("7zip-Entfernung falsch: %+v", got["7zip"])
	}
	if got["VLC"].Change != "added" || got["VLC"].Version != "3.0" {
		t.Fatalf("VLC-Installation falsch: %+v", got["VLC"])
	}
	if len(ev) != 3 {
		t.Fatalf("erwartete 3 Events, bekam %d", len(ev))
	}
}

// Nach einem Agent-Update kann sich die Erfassung geändert haben (z. B. Store-Apps
// neu dabei): dieser eine Checkin ist neue Baseline, kein Schwall „installiert".
func TestSoftwareBaselineOnAgentUpdate(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "windows"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	inv := func(ver string, sw ...shared.SoftwarePackage) shared.Inventory {
		return shared.Inventory{Hostname: "pc", AgentVersion: ver, Software: sw}
	}
	ff := shared.SoftwarePackage{Name: "Firefox", Version: "120"}
	ps := shared.SoftwarePackage{Name: "PowerShell", Version: "7.5.4.0"}
	calc := shared.SoftwarePackage{Name: "Rechner", Version: "11.2"}
	vlc := shared.SoftwarePackage{Name: "VLC", Version: "3.0"}
	for i, in := range []shared.Inventory{
		inv("0.43.0", ff),           // Baseline
		inv("0.43.1", ff, ps, calc), // Agent-Update: neue Baseline
		inv("0.43.1", ff, ps, calc, vlc),
	} {
		if err := st.UpdateInventory(ctx, dev.ID, in); err != nil {
			t.Fatalf("UpdateInventory %d: %v", i, err)
		}
	}
	ev, _ := st.SoftwareEventsFor(ctx, dev.ID, 10)
	if len(ev) != 1 || ev[0].Name != "VLC" || ev[0].Change != "added" {
		t.Fatalf("erwartet nur VLC added, bekam %+v", ev)
	}
}

func TestDeviceInMaintenance(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	cl := &model.Client{ID: store.NewID(), Name: "Acme"}
	st.CreateClient(ctx, cl)
	site := &model.Site{ID: store.NewID(), ClientID: cl.ID, Name: "HQ"}
	st.CreateSite(ctx, site)
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	st.CreateDevice(ctx, dev, auth.HashToken("t"))
	st.SetDeviceSite(ctx, dev.ID, &site.ID)
	now := time.Now()

	check := func() bool {
		in, err := st.DeviceInMaintenance(ctx, dev.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		return in
	}

	if check() {
		t.Fatal("ohne Fenster sollte keine Wartung aktiv sein")
	}
	// aktives Fenster direkt am Gerät
	w := &model.MaintenanceWindow{TargetType: "device", TargetID: dev.ID, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)}
	st.CreateMaintenanceWindow(ctx, w)
	if !check() {
		t.Fatal("Gerät-Fenster sollte aktiv sein")
	}
	st.DeleteMaintenanceWindow(ctx, w.ID)
	// über die Site
	ws := &model.MaintenanceWindow{TargetType: "site", TargetID: site.ID, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)}
	st.CreateMaintenanceWindow(ctx, ws)
	if !check() {
		t.Fatal("Site-Fenster sollte für das Gerät gelten")
	}
	st.DeleteMaintenanceWindow(ctx, ws.ID)
	// über den Client
	wc := &model.MaintenanceWindow{TargetType: "client", TargetID: cl.ID, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)}
	st.CreateMaintenanceWindow(ctx, wc)
	if !check() {
		t.Fatal("Client-Fenster sollte für das Gerät gelten")
	}
	st.DeleteMaintenanceWindow(ctx, wc.ID)
	// abgelaufenes Fenster -> inaktiv
	wp := &model.MaintenanceWindow{TargetType: "device", TargetID: dev.ID, StartsAt: now.Add(-2 * time.Hour), EndsAt: now.Add(-time.Hour)}
	st.CreateMaintenanceWindow(ctx, wp)
	if check() {
		t.Fatal("abgelaufenes Fenster sollte inaktiv sein")
	}
}

func TestDevicesForTarget(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	cl := &model.Client{ID: store.NewID(), Name: "Acme"}
	st.CreateClient(ctx, cl)
	site := &model.Site{ID: store.NewID(), ClientID: cl.ID, Name: "HQ"}
	st.CreateSite(ctx, site)
	d1 := &model.Device{ID: store.NewID(), Hostname: "a", OS: "linux"}
	d2 := &model.Device{ID: store.NewID(), Hostname: "b", OS: "linux"}
	st.CreateDevice(ctx, d1, auth.HashToken("t1"))
	st.CreateDevice(ctx, d2, auth.HashToken("t2"))
	st.SetDeviceSite(ctx, d1.ID, &site.ID)
	st.SetDeviceSite(ctx, d2.ID, &site.ID)
	g := &model.Group{ID: store.NewID(), Name: "srv"}
	st.CreateGroup(ctx, g)
	st.SetDeviceGroups(ctx, d1.ID, []string{g.ID})

	count := func(tt, id string) int {
		ids, err := st.DevicesForTarget(ctx, tt, id, time.Now().Add(-5*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		return len(ids)
	}
	if count("device", d1.ID) != 1 {
		t.Fatal("device")
	}
	if count("site", site.ID) != 2 {
		t.Fatal("site")
	}
	if count("client", cl.ID) != 2 {
		t.Fatal("client")
	}
	if count("group", g.ID) != 1 {
		t.Fatal("group")
	}
	if count("all", "") != 2 {
		t.Fatal("all")
	}

	// Smart Group: Regel os=linux matcht beide, os=windows keins.
	sg := &model.Group{ID: store.NewID(), Name: "linux", Rule: `{"match":"all","conditions":[{"field":"os","op":"eq","value":"linux"}]}`}
	st.CreateGroup(ctx, sg)
	if count("group", sg.ID) != 2 {
		t.Fatal("smart group linux")
	}
	sg.Rule = `{"match":"all","conditions":[{"field":"os","op":"eq","value":"windows"}]}`
	st.UpdateGroup(ctx, sg)
	if count("group", sg.ID) != 0 {
		t.Fatal("smart group windows")
	}
}

func TestSearchDevices(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	d1 := &model.Device{ID: store.NewID(), Hostname: "web01", OS: "linux"}
	d2 := &model.Device{ID: store.NewID(), Hostname: "pc02", OS: "windows"}
	st.CreateDevice(ctx, d1, auth.HashToken("t1"))
	st.CreateDevice(ctx, d2, auth.HashToken("t2"))
	// d1 hat fail2ban installiert, d2 nicht.
	st.UpdateInventory(ctx, d1.ID, shared.Inventory{Hostname: "web01", Software: []shared.SoftwarePackage{{Name: "fail2ban", Version: "1.0"}}})
	st.UpdateInventory(ctx, d2.ID, shared.Inventory{Hostname: "pc02", Software: []shared.SoftwarePackage{{Name: "7zip"}}})

	res, err := st.SearchDevices(ctx, "fail2ban")
	if err != nil {
		t.Fatalf("SearchDevices: %v", err)
	}
	if len(res) != 1 || res[0].Hostname != "web01" {
		t.Fatalf("Software-Suche fehlgeschlagen: %+v", res)
	}
	// Hostname-Treffer
	if res, _ := st.SearchDevices(ctx, "pc0"); len(res) != 1 || res[0].Hostname != "pc02" {
		t.Fatalf("Hostname-Suche fehlgeschlagen: %+v", res)
	}
	// Custom Field Treffer
	f := &model.CustomField{ID: store.NewID(), Model: "device", Name: "anydesk", Type: "text"}
	st.CreateCustomField(ctx, f)
	st.SetCustomFieldValue(ctx, f.ID, d2.ID, "123456789")
	if res, _ := st.SearchDevices(ctx, "123456"); len(res) != 1 || res[0].Hostname != "pc02" {
		t.Fatalf("Custom-Field-Suche fehlgeschlagen: %+v", res)
	}
}

func TestReportSchedules(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	// Kanal anlegen (FK-frei, aber für Join)
	ch := model.AlertChannel{ID: store.NewID(), Type: "email", Name: "Mail", Enabled: true, Config: map[string]string{"host": "x"}}
	if err := st.SaveAlertChannel(ctx, ch); err != nil {
		t.Fatalf("SaveAlertChannel: %v", err)
	}
	rs := &model.ReportSchedule{Title: "Wöchentlich", Frequency: "weekly", ChannelID: ch.ID}
	if err := st.CreateReportSchedule(ctx, rs); err != nil {
		t.Fatalf("CreateReportSchedule: %v", err)
	}
	list, _ := st.ListReportSchedules(ctx)
	if len(list) != 1 || list[0].ChannelName != "Mail" {
		t.Fatalf("Liste falsch: %+v", list)
	}
	// Neu (last_run nil) -> fällig
	due, _ := st.DueReportSchedules(ctx, time.Now())
	if len(due) != 1 {
		t.Fatalf("sollte fällig sein, bekam %d", len(due))
	}
	// gerade gelaufen -> nicht mehr fällig
	st.MarkReportRun(ctx, rs.ID, time.Now())
	due, _ = st.DueReportSchedules(ctx, time.Now())
	if len(due) != 0 {
		t.Fatalf("sollte nicht fällig sein, bekam %d", len(due))
	}
	// vor 8 Tagen gelaufen -> weekly wieder fällig
	st.MarkReportRun(ctx, rs.ID, time.Now().Add(-8*24*time.Hour))
	due, _ = st.DueReportSchedules(ctx, time.Now())
	if len(due) != 1 {
		t.Fatalf("nach 8 Tagen wieder fällig, bekam %d", len(due))
	}
}

func TestRemoteConsent(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "windows"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	// Default: unbeaufsichtigt
	if m, err := st.ResolveRemoteConsent(ctx, dev.ID); err != nil || m != "unattended" {
		t.Fatalf("default: %v / %v", m, err)
	}
	// Gerät auf prompt setzen
	if err := st.SetRemoteConsent(ctx, "device", dev.ID, "prompt"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if m, _ := st.ResolveRemoteConsent(ctx, dev.ID); m != "prompt" {
		t.Fatalf("nach set: %s", m)
	}
	if m, _ := st.GetRemoteConsent(ctx, "device", dev.ID); m != "prompt" {
		t.Fatalf("GetRemoteConsent: %s", m)
	}
	// Wieder erben (löschen) -> Default
	if err := st.SetRemoteConsent(ctx, "device", dev.ID, ""); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if m, _ := st.ResolveRemoteConsent(ctx, dev.ID); m != "unattended" {
		t.Fatalf("nach clear: %s", m)
	}
}

func TestMergeUnmanagedDuplicates(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	client := &model.Client{ID: store.NewID(), Name: "c"}
	if err := st.CreateClient(ctx, client); err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	site := &model.Site{ID: store.NewID(), ClientID: client.ID, Name: "s"}
	if err := st.CreateSite(ctx, site); err != nil {
		t.Fatalf("CreateSite: %v", err)
	}

	// Scan -> Asset -> als nicht verwaltetes Gerät übernehmen (MAC + IP).
	if _, err := st.UpsertNetworkAssets(ctx, site.ID, []shared.NetworkHost{
		{IP: "192.168.178.163", MAC: "aa:bb:cc:dd:ee:ff", Hostname: "canbus", Ports: []int{22}},
	}); err != nil {
		t.Fatalf("UpsertNetworkAssets: %v", err)
	}
	assets, err := st.NetworkAssetsForSite(ctx, site.ID)
	if err != nil || len(assets) != 1 {
		t.Fatalf("NetworkAssetsForSite: %v / %d", err, len(assets))
	}
	placeholderID, err := st.AdoptNetworkAsset(ctx, assets[0].ID)
	if err != nil {
		t.Fatalf("AdoptNetworkAsset: %v", err)
	}
	// Notiz am Platzhalter -> soll übernommen werden.
	if err := st.SetDeviceNotes(ctx, placeholderID, "am Scan hinterlegt"); err != nil {
		t.Fatalf("SetDeviceNotes: %v", err)
	}

	// Jetzt Agent auf demselben Host: verwaltetes Gerät mit gleicher MAC (andere Schreibweise).
	sid := site.ID
	dev := &model.Device{ID: store.NewID(), Hostname: "canbus", OS: "linux", SiteID: &sid}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("tok")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	if err := st.UpdateInventory(ctx, dev.ID, shared.Inventory{
		Hostname:   "canbus",
		Interfaces: []shared.Interface{{Name: "eth0", MAC: "AA:BB:CC:DD:EE:FF", IPv4: []string{"192.168.178.163"}}},
	}); err != nil {
		t.Fatalf("UpdateInventory: %v", err)
	}

	n, err := st.MergeUnmanagedDuplicates(ctx, dev.ID)
	if err != nil {
		t.Fatalf("MergeUnmanagedDuplicates: %v", err)
	}
	if n != 1 {
		t.Fatalf("erwartete 1 entfernten Platzhalter, bekam %d", n)
	}
	// Platzhalter ist weg, Agent-Gerät bleibt und hat die Notiz übernommen.
	if _, err := st.GetDevice(ctx, placeholderID); err != store.ErrNotFound {
		t.Fatalf("Platzhalter sollte gelöscht sein, err=%v", err)
	}
	got, err := st.GetDevice(ctx, dev.ID)
	if err != nil {
		t.Fatalf("GetDevice Agent: %v", err)
	}
	if got.Notes != "am Scan hinterlegt" {
		t.Fatalf("Notiz sollte übernommen sein, bekam %q", got.Notes)
	}
	// Idempotent: zweiter Lauf entfernt nichts mehr.
	if n2, _ := st.MergeUnmanagedDuplicates(ctx, dev.ID); n2 != 0 {
		t.Fatalf("zweiter Lauf sollte 0 sein, bekam %d", n2)
	}
}

// TestUserAPITokenLifecycle deckt Erzeugung, Auflösung (inkl. last_used), Auflistung,
// Widerruf und Ablauf der User-API-Tokens ab.
func TestUserAPITokenLifecycle(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	u := &model.User{ID: store.NewID(), Username: "carol", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: "x"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	plain := auth.GenerateToken()
	tok := &model.UserAPIToken{ID: store.NewID(), UserID: u.ID, Label: "iPhone"}
	if err := st.CreateUserAPIToken(ctx, tok, auth.HashToken(plain)); err != nil {
		t.Fatalf("CreateUserAPIToken: %v", err)
	}

	got, err := st.UserByAPIToken(ctx, auth.HashToken(plain))
	if err != nil {
		t.Fatalf("UserByAPIToken: %v", err)
	}
	if got.ID != u.ID {
		t.Errorf("falscher Benutzer: %s", got.ID)
	}

	list, err := st.ListUserAPITokens(ctx, u.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("Liste: err=%v len=%d", err, len(list))
	}
	if list[0].Token != "" {
		t.Errorf("Klartext darf nicht in der Liste stehen")
	}
	if list[0].LastUsedAt == nil {
		t.Errorf("last_used_at sollte nach Nutzung gesetzt sein")
	}

	if _, err := st.UserByAPIToken(ctx, auth.HashToken("nope")); err != store.ErrNotFound {
		t.Errorf("unbekanntes Token: erwartete ErrNotFound, bekam %v", err)
	}

	if err := st.RevokeUserAPIToken(ctx, tok.ID, u.ID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, err := st.UserByAPIToken(ctx, auth.HashToken(plain)); err != store.ErrNotFound {
		t.Errorf("widerrufenes Token: erwartete ErrNotFound, bekam %v", err)
	}

	// Abgelaufenes Token ist nicht auflösbar.
	past := time.Now().Add(-time.Hour)
	expTok := &model.UserAPIToken{ID: store.NewID(), UserID: u.ID, Label: "alt", ExpiresAt: &past}
	plain2 := auth.GenerateToken()
	if err := st.CreateUserAPIToken(ctx, expTok, auth.HashToken(plain2)); err != nil {
		t.Fatalf("Create expired: %v", err)
	}
	if _, err := st.UserByAPIToken(ctx, auth.HashToken(plain2)); err != store.ErrNotFound {
		t.Errorf("abgelaufenes Token: erwartete ErrNotFound, bekam %v", err)
	}
}

func TestAppSettings(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	// Unbekannter Schlüssel liefert "" ohne Fehler – Aufrufer sollen keinen Sonderfall
	// behandeln müssen ("" heißt überall: wie bisher, lokale Zeit).
	if v, err := st.GetSetting(ctx, store.SettingTimezone); err != nil || v != "" {
		t.Fatalf("leerer Schlüssel: %q, %v", v, err)
	}
	if err := st.SetSetting(ctx, store.SettingTimezone, "Europe/Berlin"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if v, _ := st.GetSetting(ctx, store.SettingTimezone); v != "Europe/Berlin" {
		t.Errorf("nach INSERT: %q", v)
	}
	// Zweites Schreiben muss aktualisieren, nicht scheitern (Upsert).
	if err := st.SetSetting(ctx, store.SettingTimezone, "Pacific/Auckland"); err != nil {
		t.Fatalf("zweites SetSetting: %v", err)
	}
	if v, _ := st.GetSetting(ctx, store.SettingTimezone); v != "Pacific/Auckland" {
		t.Errorf("nach UPDATE: %q", v)
	}
	if err := st.SetSetting(ctx, store.SettingTimezone, ""); err != nil {
		t.Fatalf("zurücksetzen: %v", err)
	}
	if v, _ := st.GetSetting(ctx, store.SettingTimezone); v != "" {
		t.Errorf("nach Zurücksetzen: %q", v)
	}
}

func TestProxmoxStoragesRoundTrip(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pve", OS: "debian"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	info := &shared.ProxmoxInfo{Version: "8.2.4",
		Guests:   []shared.ProxmoxGuest{{Node: "pve", VMID: 107, Type: "lxc", Name: "caddy"}},
		Storages: []shared.ProxmoxStorage{{Name: "backup-pi_1", Node: "pve"}, {Name: "backup-pi_2", Node: "pve"}},
	}
	if err := st.ReplaceProxmox(ctx, dev.ID, info); err != nil {
		t.Fatalf("ReplaceProxmox: %v", err)
	}
	got, err := st.GetDevice(ctx, dev.ID)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if len(got.ProxmoxStorages) != 2 || got.ProxmoxStorages[1].Name != "backup-pi_2" {
		t.Fatalf("Speicher nicht zurückgelesen: %+v", got.ProxmoxStorages)
	}
	// Kein PVE mehr (Agent meldet nil): Liste muss verschwinden, nicht stehenbleiben.
	if err := st.ReplaceProxmox(ctx, dev.ID, nil); err != nil {
		t.Fatalf("ReplaceProxmox(nil): %v", err)
	}
	got, _ = st.GetDevice(ctx, dev.ID)
	if len(got.ProxmoxStorages) != 0 {
		t.Errorf("Speicher hätten geleert werden müssen: %+v", got.ProxmoxStorages)
	}
}

func TestUserPrefs(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	u := &model.User{ID: store.NewID(), Username: "pref", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: "x"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if p, err := st.UserPrefs(ctx, u.ID); err != nil || len(p) != 0 {
		t.Fatalf("leer erwartet: %v / %v", err, p)
	}
	if err := st.SetUserPref(ctx, u.ID, "devices.columns", json.RawMessage(`["hostname","os"]`)); err != nil {
		t.Fatalf("SetUserPref: %v", err)
	}
	if err := st.SetUserPref(ctx, u.ID, "devices.columns", json.RawMessage(`["hostname"]`)); err != nil {
		t.Fatalf("SetUserPref (update): %v", err)
	}
	if err := st.SetUserPref(ctx, u.ID, "export.off", json.RawMessage(`{"a":1}`)); err != nil {
		t.Fatalf("SetUserPref 2: %v", err)
	}
	p, err := st.UserPrefs(ctx, u.ID)
	if err != nil || len(p) != 2 || string(p["devices.columns"]) != `["hostname"]` || string(p["export.off"]) != `{"a":1}` {
		t.Fatalf("UserPrefs: %v / %v", err, p)
	}
	if err := st.DeleteUserPref(ctx, u.ID, "export.off"); err != nil {
		t.Fatalf("DeleteUserPref: %v", err)
	}
	if p, _ := st.UserPrefs(ctx, u.ID); len(p) != 1 {
		t.Fatalf("nach Löschen 1 erwartet: %v", p)
	}
	// Benutzer löschen räumt die Einstellungen mit auf (FK CASCADE).
	if err := st.DeleteUser(ctx, u.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if p, _ := st.UserPrefs(ctx, u.ID); len(p) != 0 {
		t.Fatalf("nach DeleteUser leer erwartet: %v", p)
	}
}

func TestStatSamples(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	// AllCheckStatuses liefert nur Ergebnisse zu Checks, die es noch gibt.
	pol := &model.Policy{Name: "p"}
	if err := st.CreatePolicy(ctx, pol); err != nil {
		t.Fatalf("CreatePolicy: %v", err)
	}
	chk := &model.PolicyCheck{PolicyID: pol.ID, Name: "disk", Type: "disk", Config: map[string]any{}}
	if err := st.AddCheck(ctx, chk); err != nil {
		t.Fatalf("AddCheck: %v", err)
	}
	if _, err := st.SaveCheckResults(ctx, dev.ID, []shared.CheckResult{{CheckID: chk.ID, Status: "failing"}, {CheckID: "verwaist", Status: "passing"}}); err != nil {
		t.Fatalf("SaveCheckResults: %v", err)
	}
	cs, err := st.AllCheckStatuses(ctx)
	if err != nil {
		t.Fatalf("AllCheckStatuses: %v", err)
	}
	if len(cs) != 1 || cs[0].CheckID != chk.ID || cs[0].Status != "failing" || cs[0].DeviceID != dev.ID {
		t.Fatalf("erwartete genau den Disk-Check als failing, bekam %+v", cs)
	}

	// Snapshots: zwei Standorte, Ersetzen derselben Stunde, Summe im Scope, Pruning.
	ts1, ts2 := int64(1_700_000_000_000), int64(1_700_003_600_000)
	write := func(ts int64, s []store.StatSample) {
		if err := st.ReplaceStatSamples(ctx, ts, s); err != nil {
			t.Fatalf("ReplaceStatSamples: %v", err)
		}
	}
	write(ts1, []store.StatSample{{SiteID: "a", Kind: "field", Key: "f", Label: "1.0", Value: 99}})
	write(ts1, []store.StatSample{
		{SiteID: "a", Kind: "field", Key: "f", Label: "1.0", Value: 2},
		{SiteID: "b", Kind: "field", Key: "f", Label: "1.0", Value: 3},
		{SiteID: "b", Kind: "field", Key: "f", Label: "2.0", Value: 1},
		{SiteID: "a", Kind: "summary", Key: "devices_total", Label: "", Value: 2},
	})
	write(ts2, []store.StatSample{{SiteID: "a", Kind: "field", Key: "f", Label: "1.0", Value: 4}})

	all, err := st.StatHistory(ctx, "field", "f", 0, nil)
	if err != nil {
		t.Fatalf("StatHistory: %v", err)
	}
	want := []store.StatPoint{{TS: ts1, Label: "1.0", Value: 5}, {TS: ts1, Label: "2.0", Value: 1}, {TS: ts2, Label: "1.0", Value: 4}}
	if len(all) != len(want) {
		t.Fatalf("erwartete %d Punkte, bekam %+v", len(want), all)
	}
	for i := range want {
		if all[i] != want[i] {
			t.Fatalf("punkt %d: erwartete %+v, bekam %+v", i, want[i], all[i])
		}
	}
	onlyA, err := st.StatHistory(ctx, "field", "f", ts2, map[string]bool{"a": true})
	if err != nil {
		t.Fatalf("StatHistory(a): %v", err)
	}
	if len(onlyA) != 1 || onlyA[0].Value != 4 {
		t.Fatalf("erwartete nur Standort a ab ts2, bekam %+v", onlyA)
	}
	if none, _ := st.StatHistory(ctx, "field", "f", 0, map[string]bool{}); len(none) != 0 {
		t.Fatalf("leerer Scope muss leer liefern, bekam %+v", none)
	}
	if err := st.PruneStats(ctx, time.Hour); err != nil {
		t.Fatalf("PruneStats: %v", err)
	}
	if rest, _ := st.StatHistory(ctx, "field", "f", 0, nil); len(rest) != 0 {
		t.Fatalf("alte Samples müssen weg sein, bekam %+v", rest)
	}
}

func TestCheckHistory(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	// Drei Checkins: jedes Ergebnis landet im Verlauf, nicht nur Statuswechsel.
	for _, r := range []shared.CheckResult{{CheckID: "c1", Status: "passing", Value: 40}, {CheckID: "c1", Status: "passing", Value: 60}, {CheckID: "c1", Status: "failing", Value: 95}} {
		if _, err := st.SaveCheckResults(ctx, dev.ID, []shared.CheckResult{r}); err != nil {
			t.Fatalf("SaveCheckResults: %v", err)
		}
	}
	// Alles in einem großen Fenster: Mittel/Min/Max und schlechtester Status.
	pts, err := st.CheckHistory(ctx, dev.ID, "c1", 0, 24*3600*1000)
	if err != nil {
		t.Fatalf("CheckHistory: %v", err)
	}
	if len(pts) != 1 || pts[0].N != 3 || pts[0].Min != 40 || pts[0].Max != 95 || pts[0].Value != 65 || pts[0].Status != "failing" {
		t.Fatalf("unerwartete Zusammenfassung: %+v", pts)
	}
	// Anderer Check / Zeitraum in der Zukunft: leer.
	if pts, _ := st.CheckHistory(ctx, dev.ID, "c2", 0, 0); len(pts) != 0 {
		t.Fatalf("erwartete keine Punkte für c2, bekam %+v", pts)
	}
	if pts, _ := st.CheckHistory(ctx, dev.ID, "c1", time.Now().Add(time.Hour).UnixMilli(), 0); len(pts) != 0 {
		t.Fatalf("erwartete keine Punkte in der Zukunft, bekam %+v", pts)
	}
	// Aufräumen: Retention greift, 0 lässt alles stehen.
	if err := st.PruneCheckSamples(ctx, 0); err != nil {
		t.Fatalf("PruneCheckSamples(0): %v", err)
	}
	if pts, _ := st.CheckHistory(ctx, dev.ID, "c1", 0, 0); len(pts) == 0 {
		t.Fatal("Retention 0 darf nichts löschen")
	}
	time.Sleep(5 * time.Millisecond) // Samples liegen in Millisekunden – der Cutoff muss dahinter liegen
	if err := st.PruneCheckSamples(ctx, time.Nanosecond); err != nil {
		t.Fatalf("PruneCheckSamples: %v", err)
	}
	if pts, _ := st.CheckHistory(ctx, dev.ID, "c1", 0, 0); len(pts) != 0 {
		t.Fatalf("erwartete leeren Verlauf nach Prune, bekam %+v", pts)
	}
}

// TestBlockMaintenanceRounds: maxRows begrenzt einen Aufruf auf ganze Häppchen (5.000) und
// meldet done=false, solange noch Zeilen offen sind.
func TestBlockMaintenanceRounds(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-3 * 24 * time.Hour)
	tx, err := st.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5001; i++ {
		if _, err := tx.ExecContext(ctx, st.Rebind("INSERT INTO ip_blocks (id, device_id, ip, status, until_at, created_by, created_at) VALUES (?, ?, ?, 'active', ?, 'system', ?)"),
			store.NewID(), dev.ID, fmt.Sprintf("198.51.%d.%d", i/256, i%256), past, past); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	n, done, err := st.ExpireBlocks(ctx, time.Now(), 1)
	if err != nil || n != 5000 || done {
		t.Fatalf("runde 1: n=%d done=%v err=%v", n, done, err)
	}
	n, done, err = st.ExpireBlocks(ctx, time.Now(), 1)
	if err != nil || n != 1 || !done {
		t.Fatalf("runde 2: n=%d done=%v err=%v", n, done, err)
	}
}

// TestBlockMaintenance: abgelaufene wirksame Sperren werden als abgelaufen nachgetragen,
// beendete Sperren älter als der Stichtag gelöscht – laufende und junge bleiben.
func TestBlockMaintenance(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "linux"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("t")); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-3 * 24 * time.Hour)
	future := time.Now().Add(24 * time.Hour)
	mk := func(ip, status string, until *time.Time) *model.IPBlock {
		b := &model.IPBlock{DeviceID: dev.ID, IP: ip, Status: status, Until: until, CreatedBy: "system"}
		if err := st.InsertIPBlock(ctx, b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	oldExpired := mk("198.51.100.1", "active", &past)  // abgelaufen, alt → expired → gelöscht
	running := mk("198.51.100.2", "active", &future)   // läuft → bleibt
	permanent := mk("198.51.100.3", "active", nil)     // dauerhaft → bleibt
	failedOld := mk("198.51.100.4", "failed", &future) // beendet, aber created_at = jetzt → bleibt (Stichtag)
	n, done, err := st.ExpireBlocks(ctx, time.Now(), 0)
	if err != nil || n != 1 || !done {
		t.Fatalf("expire: %d %v", n, err)
	}
	if b, _ := st.GetIPBlock(ctx, oldExpired.ID); b == nil || b.Status != "expired" {
		t.Fatalf("nicht als abgelaufen markiert: %+v", b)
	}
	// created_at zurückdatieren, damit der Stichtag greift.
	if _, err := st.DB().ExecContext(ctx, st.Rebind("UPDATE ip_blocks SET created_at = ? WHERE id = ?"), past, oldExpired.ID); err != nil {
		t.Fatal(err)
	}
	d, done, err := st.PruneEndedBlocks(ctx, time.Now().AddDate(0, 0, -2), 0)
	if err != nil || d != 1 || !done {
		t.Fatalf("prune: %d %v", d, err)
	}
	if _, _, err := st.CheckpointWAL(ctx); err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	for _, b := range []*model.IPBlock{running, permanent, failedOld} {
		if got, _ := st.GetIPBlock(ctx, b.ID); got == nil {
			t.Fatalf("%s fälschlich gelöscht", b.IP)
		}
	}
	if got, _ := st.GetIPBlock(ctx, oldExpired.ID); got != nil {
		t.Fatal("abgelaufene alte Sperre nicht gelöscht")
	}
}

// TestNulBytesInStrings: Agenten liefern teils Zeichenketten mit Null-Byte (Registry,
// DMI). PostgreSQL lehnt 0x00 in TEXT ab („ungültige Byte-Sequenz“, Discussion #16).
func TestNulBytesInStrings(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	host := "srv\x00"
	dev := &model.Device{ID: store.NewID(), Hostname: "srv\x00", OS: "windows"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("nul")); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	got, err := st.GetDevice(ctx, dev.ID)
	if err != nil || got == nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if strings.ReplaceAll(got.Hostname, "\x00", "") != strings.ReplaceAll(host, "\x00", "") {
		t.Fatalf("hostname: %q", got.Hostname)
	}
	// Auch über benannte String-Typen und Zeiger.
	name := "pkg\x00"
	if _, err := st.DB().ExecContext(ctx, st.Rebind("UPDATE devices SET os_version = ? WHERE id = ?"), &name, dev.ID); err != nil {
		t.Fatalf("zeiger: %v", err)
	}
}

func TestDeviceGroupIDs(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	d1 := &model.Device{ID: store.NewID(), Hostname: "web01", OS: "linux"}
	d2 := &model.Device{ID: store.NewID(), Hostname: "pc02", OS: "windows"}
	st.CreateDevice(ctx, d1, auth.HashToken("t1"))
	st.CreateDevice(ctx, d2, auth.HashToken("t2"))
	st.UpdateInventory(ctx, d1.ID, shared.Inventory{Hostname: "web01", OS: "linux"})
	st.UpdateInventory(ctx, d2.ID, shared.Inventory{Hostname: "pc02", OS: "windows"})
	static := &model.Group{ID: store.NewID(), Name: "prod"}
	smart := &model.Group{ID: store.NewID(), Name: "linux", Rule: `{"match":"all","conditions":[{"field":"os","op":"eq","value":"linux"}]}`}
	if err := st.CreateGroup(ctx, static); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateGroup(ctx, smart); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDeviceGroups(ctx, d2.ID, []string{static.ID}); err != nil {
		t.Fatal(err)
	}
	m, err := st.DeviceGroupIDs(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(m[d1.ID]) != 1 || m[d1.ID][0] != smart.ID {
		t.Fatalf("d1: %v", m[d1.ID])
	}
	if len(m[d2.ID]) != 1 || m[d2.ID][0] != static.ID {
		t.Fatalf("d2: %v", m[d2.ID])
	}
}

// TestDevicesByEnrollToken: ein Gerät merkt sich das Token, mit dem es sich registriert hat
// (Anzeige „Agent verbunden“ im Token-Fenster); Geräte anderer Tokens erscheinen nicht.
func TestDevicesByEnrollToken(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	tok := &model.EnrollmentToken{ID: store.NewID(), Label: "watch"}
	hash := auth.HashToken("watch-geheim")
	if err := st.CreateEnrollmentToken(ctx, tok, hash); err != nil {
		t.Fatal(err)
	}
	id, _, err := st.ConsumeEnrollmentTokenID(ctx, hash)
	if err != nil || id != tok.ID {
		t.Fatalf("ConsumeEnrollmentTokenID = %q, %v; erwartet %q", id, err, tok.ID)
	}
	if err := st.CreateDevice(ctx, &model.Device{ID: store.NewID(), Hostname: "neu-01", OS: "linux", EnrollTokenID: id}, "h1"); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateDevice(ctx, &model.Device{ID: store.NewID(), Hostname: "anders", OS: "linux"}, "h2"); err != nil {
		t.Fatal(err)
	}
	devs, err := st.DevicesByEnrollToken(ctx, tok.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 || devs[0].Hostname != "neu-01" {
		t.Fatalf("geräte = %+v, erwartet nur neu-01", devs)
	}
}
