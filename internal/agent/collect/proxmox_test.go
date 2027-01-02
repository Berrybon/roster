package collect

import (
	"context"
	"fmt"
	"testing"

	"github.com/boonkerz/roster/internal/shared/pve"
)

func TestProxmoxControlValidation(t *testing.T) {
	if ProxmoxAvailable() {
		t.Skip("echter Proxmox-Host – Validierung wird hier nicht ohne Wirkung getestet")
	}
	if code, _ := ProxmoxControl(t.Context(), "pve1", "qemu", 101, "start"); code == 0 {
		t.Error("ohne pvesh darf keine Aktion als erfolgreich gelten")
	}
}

func TestGroupBackupGuests(t *testing.T) {
	// Ohne pvesh bleibt die Live-Abfrage leer → die vom Server gelieferten Nodes gelten.
	got, err := groupBackupGuests(t.Context(), []BackupGuest{
		{Node: "pve2", VMID: 110, Type: "qemu"},
		{Node: "pve1", VMID: 101, Type: "qemu"},
		{Node: "pve1", VMID: 100, Type: "lxc"},
		{Node: "pve1", VMID: 42, Type: "qemu"},      // unter 100: keine gültige VMID
		{Node: "bad node", VMID: 105, Type: "qemu"}, // ungültiger Node-Name
	})
	if err != nil {
		t.Fatalf("groupBackupGuests: %v", err)
	}
	pve1, pve2 := backupGroup{node: "pve1"}, backupGroup{node: "pve2"}
	if len(got) != 2 || len(got[pve1]) != 2 || got[pve1][0] != 100 || got[pve1][1] != 101 {
		t.Fatalf("Gruppierung/Sortierung falsch: %+v", got)
	}
	if len(got[pve2]) != 1 || got[pve2][0] != 110 {
		t.Errorf("zweiter Node: %+v", got[pve2])
	}
}

func TestBackupSummary(t *testing.T) {
	ok := backupSummary(map[int]pve.VzdumpResult{100: {OK: true}, 101: {OK: true}})
	if ok != "2 Gäste gesichert (100,101)" {
		t.Errorf("Erfolg: %q", ok)
	}
	bad := backupSummary(map[int]pve.VzdumpResult{
		100: {OK: true},
		102: {OK: false, Msg: "no space left"},
	})
	if bad != "1 von 2 Gästen fehlgeschlagen – 102: no space left" {
		t.Errorf("Fehlschlag: %q", bad)
	}
}

func TestTailLinesAndJoinInts(t *testing.T) {
	lines := []string{"a", "b", "c", "d"}
	if tailLines(lines, 2) != "c\nd" {
		t.Errorf("tailLines: %q", tailLines(lines, 2))
	}
	if tailLines(lines, 10) != "a\nb\nc\nd" {
		t.Error("kürzer als n: alles behalten")
	}
	if joinInts([]int{100, 101}) != "100,101" {
		t.Errorf("joinInts: %q", joinInts([]int{100, 101}))
	}
}

func TestProxmoxBackupValidation(t *testing.T) {
	if ProxmoxAvailable() {
		t.Skip("echter Proxmox-Host")
	}
	if code, msg := ProxmoxBackup(t.Context(), BackupSpec{Guests: []BackupGuest{{Node: "pve", VMID: 100}}}, nil); code == 0 {
		t.Errorf("ohne pvesh darf nichts als erfolgreich gelten: %q", msg)
	}
}


func TestGroupBackupGuestsByStorage(t *testing.T) {
	// Ohne pvesh bleibt die Migrationsprüfung wirkungslos – der Node aus dem Inventar gilt.
	guests := []BackupGuest{
		{Node: "pve", VMID: 107},
		{Node: "pve", VMID: 110, Storage: "backup-pi_2"},
		{Node: "pve", VMID: 105},
		{Node: "pve2", VMID: 200, Storage: "backup-pi_2"},
		{Node: "pve", VMID: 99},                         // zu kleine VMID
		{Node: "pve", VMID: 120, Storage: "böser;name"}, // ungültiger Speichername
	}
	got, err := groupBackupGuests(context.Background(), guests)
	if err != nil {
		t.Fatalf("unerwarteter Fehler: %v", err)
	}
	want := map[backupGroup][]int{
		{node: "pve", storage: ""}:             {105, 107},
		{node: "pve", storage: "backup-pi_2"}:  {110},
		{node: "pve2", storage: "backup-pi_2"}: {200},
	}
	if len(got) != len(want) {
		t.Fatalf("erwartet %d Gruppen, bekam %d: %+v", len(want), len(got), got)
	}
	for k, v := range want {
		if fmt.Sprint(got[k]) != fmt.Sprint(v) {
			t.Errorf("Gruppe %+v: erwartet %v, bekam %v", k, v, got[k])
		}
	}
	// Reihenfolge muss stabil sein (Node, dann Speicher).
	order := sortedGroups(got)
	if order[0].node != "pve" || order[0].storage != "" || order[2].node != "pve2" {
		t.Errorf("unerwartete Reihenfolge: %+v", order)
	}
}
