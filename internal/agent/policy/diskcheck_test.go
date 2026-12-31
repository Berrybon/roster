package policy

import (
	"testing"

	"github.com/shirou/gopsutil/v4/disk"
)

func TestAddZFSPartitions(t *testing.T) {
	base := []disk.PartitionStat{
		{Mountpoint: "/boot/efi", Fstype: "vfat"},
		{Mountpoint: "/data", Fstype: "ext4"},
	}
	all := []disk.PartitionStat{
		{Mountpoint: "/", Device: "rpool/ROOT/pve-1", Fstype: "zfs"},
		{Mountpoint: "/rpool", Device: "rpool", Fstype: "ZFS"}, // Schreibweise egal
		{Mountpoint: "/etc/pve", Device: "/dev/fuse", Fstype: "fuse"},
		{Mountpoint: "/proc", Device: "proc", Fstype: "proc"},
		{Mountpoint: "/data", Device: "/dev/sdb1", Fstype: "zfs"}, // bereits vorhanden
	}
	got := addZFSPartitions(base, all)
	want := []string{"/boot/efi", "/data", "/", "/rpool"}
	if len(got) != len(want) {
		t.Fatalf("erwartet %d Partitionen, erhalten %d: %+v", len(want), len(got), got)
	}
	for i, m := range want {
		if got[i].Mountpoint != m {
			t.Errorf("Partition %d: erwartet %q, erhalten %q", i, m, got[i].Mountpoint)
		}
	}
}

func TestAddZFSPartitionsWithoutZFS(t *testing.T) {
	base := []disk.PartitionStat{{Mountpoint: "/", Fstype: "ext4"}}
	all := []disk.PartitionStat{{Mountpoint: "/", Fstype: "ext4"}, {Mountpoint: "/proc", Fstype: "proc"}}
	if got := addZFSPartitions(base, all); len(got) != 1 {
		t.Fatalf("ohne ZFS darf sich nichts ändern, erhalten: %+v", got)
	}
}
