package collect

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ZFS-Pull-Replikation (z. B. bashclub/miyagi-backup via "zsync") läuft komplett am
// PVE-Backup-Subsystem vorbei: keine Storage mit content=backup, kein vzdump-Aufruf,
// kein Eintrag in /cluster/backup-info/not-backed-up. Erkennbar ist sie nur über die
// ZFS-Property auf dem Quell-Dataset und das Alter des jüngsten passenden Snapshots.
//
// Proxmox legt ZFS-gestützte Disks nach festem Muster an (vm-<vmid>-disk-* für VMs,
// subvol-<vmid>-disk-* für Container) – die VMID lässt sich daher direkt aus dem
// Dataset-Namen lesen, ohne jede Gast-Config einzeln über pvesh abzufragen.

const zfsReplicationProperty = "bashclub:zsync"
const zfsDefaultReplicationLabel = "zsync"

var reZFSDatasetVMID = regexp.MustCompile(`/(?:vm|subvol)-(\d+)-disk-`)

// zfsReplicationState ist die jüngste erkannte Replikation eines Gasts.
type zfsReplicationState struct {
	at    time.Time
	label string
}

// zfsAvailable meldet, ob dies ein Host mit ZFS-CLI ist.
func zfsAvailable() bool {
	_, err := exec.LookPath("zfs")
	return err == nil
}

// proxmoxZFSReplication liefert je VMID den jüngsten Replikations-Snapshot, dessen
// Dataset per zsync-Property markiert ist. label filtert die Snapshot-Namen (leer =
// zfsDefaultReplicationLabel). Kein ZFS auf dem Host oder keine Markierung: nil.
func proxmoxZFSReplication(ctx context.Context, label string) map[int]*zfsReplicationState {
	if label == "" {
		label = zfsDefaultReplicationLabel
	}
	if !zfsAvailable() {
		return nil
	}
	marked := zfsMarkedDatasets(ctx)
	if len(marked) == 0 {
		return nil
	}
	snapshots := zfsSnapshotTimes(ctx, label)
	if len(snapshots) == 0 {
		return nil
	}

	out := map[int]*zfsReplicationState{}
	for dataset := range marked {
		at, ok := snapshots[dataset]
		if !ok {
			continue
		}
		vmid, ok := vmidFromDataset(dataset)
		if !ok {
			continue
		}
		st := out[vmid]
		if st == nil || at.After(st.at) {
			out[vmid] = &zfsReplicationState{at: at, label: label}
		}
	}
	return out
}

// zfsMarkedDatasets liefert alle Datasets, deren zsync-Property auf Replikation steht
// (ZFS löst vererbte Properties beim get bereits selbst auf). -t filesystem,volume
// blendet Snapshot-/Bookmark-Zeilen aus, die die Property ebenfalls erben würden.
func zfsMarkedDatasets(ctx context.Context) map[string]bool {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "zfs", "get", "-H", "-t", "filesystem,volume", "-o", "name,value", zfsReplicationProperty).Output()
	if err != nil {
		return nil
	}
	return parseZFSGetOutput(string(out))
}

// parseZFSGetOutput wertet `zfs get -H -o name,value <property>` aus (reine Funktion,
// testbar ohne zfs-Binary). Laut bashclub-zsync-Doku ist das eine Einschlussliste:
// nur "all" (Dataset + alle Kinder) und "subvols" (nur Kinder – der Proxmox-Standardfall,
// da z. B. rpool/data selbst keine VM-Daten hält) zählen als repliziert markiert. Jeder
// andere Wert – ausdrücklich auch "none" – gilt laut Doku als nicht repliziert.
func parseZFSGetOutput(out string) map[string]bool {
	marked := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.SplitN(strings.TrimSpace(line), "\t", 2)
		if len(f) != 2 {
			continue
		}
		name, value := f[0], strings.TrimSpace(f[1])
		if value == "all" || value == "subvols" {
			marked[name] = true
		}
	}
	return marked
}

// zfsSnapshotTimes liefert je Dataset den Zeitpunkt seines jüngsten Snapshots, dessen
// Name label enthält (z. B. "...@zsync_2026-12-06_030000"). -p liefert die Erstellzeit
// als Unix-Zeitstempel statt im lokalisierten Kurzformat von `zfs list`.
func zfsSnapshotTimes(ctx context.Context, label string) map[string]time.Time {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "zfs", "list", "-t", "snapshot", "-H", "-p", "-o", "name,creation", "-s", "creation").Output()
	if err != nil {
		return nil
	}
	return parseZFSSnapshotList(string(out), label)
}

// parseZFSSnapshotList wertet `zfs list -t snapshot -H -p -o name,creation -s creation`
// aus (reine Funktion, testbar ohne zfs-Binary).
func parseZFSSnapshotList(out, label string) map[string]time.Time {
	res := map[string]time.Time{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.SplitN(strings.TrimSpace(line), "\t", 2)
		if len(f) != 2 {
			continue
		}
		dataset, snap, ok := strings.Cut(f[0], "@")
		if !ok || !strings.Contains(snap, label) {
			continue
		}
		sec, err := strconv.ParseInt(strings.TrimSpace(f[1]), 10, 64)
		if err != nil {
			continue
		}
		// Zeilen sind nach Erstellzeit aufsteigend sortiert (-s creation): spätere
		// Treffer überschreiben frühere, am Ende bleibt je Dataset der jüngste Snapshot.
		res[dataset] = time.Unix(sec, 0).UTC()
	}
	return res
}

// vmidFromDataset liest die VMID aus einem Proxmox-ZFS-Dataset-Namen
// (.../vm-<vmid>-disk-* bzw. .../subvol-<vmid>-disk-*).
func vmidFromDataset(name string) (int, bool) {
	m := reZFSDatasetVMID.FindStringSubmatch(name)
	if m == nil {
		return 0, false
	}
	vmid, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return vmid, true
}
