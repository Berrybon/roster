package collect

import (
	"testing"
	"time"
)

func TestVmidFromDataset(t *testing.T) {
	cases := []struct {
		name string
		want int
		ok   bool
	}{
		{"rpool/data/vm-101-disk-0", 101, true},
		{"ssd-pool/data/subvol-110-disk-0", 110, true},
		{"rpool/data/vm-101-disk-1", 101, true},
		{"rpool/ROOT/pve-1", 0, false},
		{"rpool/data", 0, false},
	}
	for _, c := range cases {
		got, ok := vmidFromDataset(c.name)
		if ok != c.ok || got != c.want {
			t.Errorf("vmidFromDataset(%q) = %d, %v; want %d, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestParseZFSGetOutput(t *testing.T) {
	out := "rpool/data/vm-101-disk-0\tall\n" +
		"rpool/data/vm-102-disk-0\texclude\n" +
		"rpool/data/subvol-110-disk-0\tsubvols\n" +
		"rpool/data/vm-103-disk-0\t-\n" +
		"rpool/data/vm-104-disk-0\tnone\n" + // laut bashclub-zsync-Doku explizit "nicht repliziert"
		"rpool/ROOT/pve-1\t-\n"
	marked := parseZFSGetOutput(out)
	want := map[string]bool{
		"rpool/data/vm-101-disk-0":     true,
		"rpool/data/subvol-110-disk-0": true,
	}
	if len(marked) != len(want) {
		t.Fatalf("marked = %v, want %v", marked, want)
	}
	for k := range want {
		if !marked[k] {
			t.Errorf("%q sollte markiert sein", k)
		}
	}
}

func TestParseZFSSnapshotList(t *testing.T) {
	// -p liefert die Erstellzeit als Unix-Sekunden; Zeilen sind nach creation sortiert.
	out := "rpool/data/vm-101-disk-0@zsync_2026-12-05_030000\t1764898800\n" +
		"rpool/data/vm-101-disk-0@zsync_2026-12-06_030000\t1764985200\n" +
		"rpool/data/vm-101-disk-0@manual-snap\t1764990000\n" + // kein zsync-Label
		"rpool/data/subvol-110-disk-0@zsync_2026-12-06_030000\t1764985200\n"
	times := parseZFSSnapshotList(out, "zsync")
	got, ok := times["rpool/data/vm-101-disk-0"]
	if !ok {
		t.Fatal("vm-101-disk-0 fehlt im Ergebnis")
	}
	want := time.Unix(1764985200, 0).UTC() // jüngster zsync-Snapshot, nicht manual-snap
	if !got.Equal(want) {
		t.Errorf("vm-101-disk-0: %v, want %v", got, want)
	}
	if _, ok := times["rpool/data/subvol-110-disk-0"]; !ok {
		t.Error("subvol-110-disk-0 fehlt im Ergebnis")
	}
}

func TestProxmoxZFSReplicationMerge(t *testing.T) {
	marked := parseZFSGetOutput("rpool/data/vm-101-disk-0\tall\nrpool/data/vm-102-disk-0\texclude\n")
	snaps := parseZFSSnapshotList("rpool/data/vm-101-disk-0@zsync_2026-12-06_030000\t1764985200\n", "zsync")

	out := map[int]*zfsReplicationState{}
	for dataset := range marked {
		at, ok := snaps[dataset]
		if !ok {
			continue
		}
		vmid, ok := vmidFromDataset(dataset)
		if !ok {
			continue
		}
		out[vmid] = &zfsReplicationState{at: at, label: "zsync"}
	}
	if len(out) != 1 || out[101] == nil {
		t.Fatalf("erwarte genau VMID 101 (markiert + Snapshot vorhanden), got %v", out)
	}
	if _, ok := out[102]; ok {
		t.Error("VMID 102 ist exclude und sollte nicht auftauchen")
	}
}
