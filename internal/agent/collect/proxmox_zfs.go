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

var reZFSDatasetVMID = regexp.MustCompile(`/(?:vm|subvol)-(\d+)-disk-`)

// reZFSSyncSnapshot erkennt die von bashclub-zsync (Engine "internal", von Miyagi fest
// verdrahtet) selbst erzeugten Replikations-Snapshots: Name = "<Label>-JJJJ-MM-TT-hhmm",
// ohne Unterstrich. Das unterscheidet sie strukturell von den Snapshots des Standard-
// "zfs-auto-snapshot"-Cronjobs ("zfs-auto-snap_frequent-JJJJ-MM-TT-hhmm" usw., immer mit
// Unterstrich vor dem Perioden-Namen) – auch wenn ZPUSHLABEL wie bei einem real beobachteten
// Setup zufällig "zfs-auto-snap" lautet und beide Namen denselben Präfix teilen. So wird kein
// konfiguriertes Label benötigt: jedes beliebige ZPUSHLABEL wird automatisch erkannt, ohne die
// (viel häufigeren) reinen Cron-Snapshots fälschlich als Replikation zu werten.
var reZFSSyncSnapshot = regexp.MustCompile(`^([^_]+)-\d{4}-\d{2}-\d{2}-\d{4}$`)

// zfsReplicationState ist die jüngste erkannte Replikation eines Gasts.
type zfsReplicationState struct {
	at    time.Time
	label string // aus dem Snapshot-Namen abgeleitet, z. B. "zsync" oder "zfs-auto-snap"
}

// zfsAvailable meldet, ob dies ein Host mit ZFS-CLI ist.
func zfsAvailable() bool {
	_, err := exec.LookPath("zfs")
	return err == nil
}

// proxmoxZFSReplication liefert je VMID den jüngsten Replikations-Snapshot, dessen
// Dataset per zsync-Property markiert ist. Kein ZFS auf dem Host oder keine Markierung: nil.
func proxmoxZFSReplication(ctx context.Context) map[int]*zfsReplicationState {
	if !zfsAvailable() {
		return nil
	}
	marked := zfsMarkedDatasets(ctx)
	if len(marked) == 0 {
		return nil
	}
	snapshots := zfsSnapshotTimes(ctx)
	if len(snapshots) == 0 {
		return nil
	}

	out := map[int]*zfsReplicationState{}
	for dataset := range marked {
		st, ok := snapshots[dataset]
		if !ok {
			continue
		}
		vmid, ok := vmidFromDataset(dataset)
		if !ok {
			continue
		}
		cur := out[vmid]
		if cur == nil || st.at.After(cur.at) {
			out[vmid] = &st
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

// zfsSnapshotTimes liefert je Dataset den jüngsten zsync-Replikations-Snapshot
// (erkannt per reZFSSyncSnapshot). -p liefert die Erstellzeit als Unix-Zeitstempel statt
// im lokalisierten Kurzformat von `zfs list`.
func zfsSnapshotTimes(ctx context.Context) map[string]zfsReplicationState {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "zfs", "list", "-t", "snapshot", "-H", "-p", "-o", "name,creation", "-s", "creation").Output()
	if err != nil {
		return nil
	}
	return parseZFSSnapshotList(string(out))
}

// parseZFSSnapshotList wertet `zfs list -t snapshot -H -p -o name,creation -s creation`
// aus (reine Funktion, testbar ohne zfs-Binary).
func parseZFSSnapshotList(out string) map[string]zfsReplicationState {
	res := map[string]zfsReplicationState{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.SplitN(strings.TrimSpace(line), "\t", 2)
		if len(f) != 2 {
			continue
		}
		dataset, snap, ok := strings.Cut(f[0], "@")
		if !ok {
			continue
		}
		m := reZFSSyncSnapshot.FindStringSubmatch(snap)
		if m == nil {
			continue
		}
		sec, err := strconv.ParseInt(strings.TrimSpace(f[1]), 10, 64)
		if err != nil {
			continue
		}
		// Zeilen sind nach Erstellzeit aufsteigend sortiert (-s creation): spätere
		// Treffer überschreiben frühere, am Ende bleibt je Dataset der jüngste Snapshot.
		res[dataset] = zfsReplicationState{at: time.Unix(sec, 0).UTC(), label: m[1]}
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
