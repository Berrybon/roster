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

// TestParseZFSSnapshotList deckt den real auf pve01 beobachteten Fall ab: ZPUSHLABEL
// war dort "zfs-auto-snap" gesetzt – identisch mit dem Präfix der viel häufigeren
// Standard-"zfs-auto-snapshot"-Cron-Snapshots ("zfs-auto-snap_frequent-..."). Nur die
// zsync-eigenen Snapshots ohne Unterstrich-Sub-Label dürfen als Replikation zählen.
func TestParseZFSSnapshotList(t *testing.T) {
	// -p liefert die Erstellzeit als Unix-Sekunden; Zeilen sind nach creation sortiert.
	out := "ssd-pool/vm-101-disk-0@zfs-auto-snap_frequent-2026-12-08-0030\t1765157400\n" + // Cron-Snapshot, muss ignoriert werden
		"ssd-pool/vm-101-disk-0@zfs-auto-snap-2026-12-08-0028\t1765157280\n" + // zsync-Snapshot (älter)
		"ssd-pool/vm-101-disk-0@zfs-auto-snap-2026-12-08-0031\t1765157460\n" + // zsync-Snapshot (jüngster)
		"ssd-pool/vm-101-disk-0@manual-snap\t1765157500\n" + // kein Datums-Suffix, muss ignoriert werden
		"rpool/data/subvol-110-disk-0@zsync-2026-12-06-0300\t1764990000\n" // anderes Label, muss trotzdem erkannt werden
	times := parseZFSSnapshotList(out)
	got, ok := times["ssd-pool/vm-101-disk-0"]
	if !ok {
		t.Fatal("vm-101-disk-0 fehlt im Ergebnis")
	}
	wantAt := time.Unix(1765157460, 0).UTC() // jüngster zsync-Snapshot, nicht der Cron- oder manual-Snapshot
	if !got.at.Equal(wantAt) {
		t.Errorf("vm-101-disk-0 Zeit: %v, want %v", got.at, wantAt)
	}
	if got.label != "zfs-auto-snap" {
		t.Errorf("vm-101-disk-0 Label: %q, want %q", got.label, "zfs-auto-snap")
	}
	if sub, ok := times["rpool/data/subvol-110-disk-0"]; !ok || sub.label != "zsync" {
		t.Errorf("subvol-110-disk-0: %v, ok=%v – anderes Label (zsync) muss automatisch erkannt werden", sub, ok)
	}
}

func TestProxmoxZFSReplicationMerge(t *testing.T) {
	marked := parseZFSGetOutput("rpool/data/vm-101-disk-0\tall\nrpool/data/vm-102-disk-0\texclude\n")
	snaps := parseZFSSnapshotList("rpool/data/vm-101-disk-0@zfs-auto-snap-2026-12-08-0031\t1765157460\n")

	out := map[int]*zfsReplicationState{}
	for dataset := range marked {
		st, ok := snaps[dataset]
		if !ok {
			continue
		}
		vmid, ok := vmidFromDataset(dataset)
		if !ok {
			continue
		}
		out[vmid] = &st
	}
	if len(out) != 1 || out[101] == nil {
		t.Fatalf("erwarte genau VMID 101 (markiert + Snapshot vorhanden), got %v", out)
	}
	if _, ok := out[102]; ok {
		t.Error("VMID 102 ist exclude und sollte nicht auftauchen")
	}
}
