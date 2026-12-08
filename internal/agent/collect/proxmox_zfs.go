package collect

import (
	"context"
	"os/exec"
	"regexp"
	"sort"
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

// proxmoxZFSReplication liefert je VMID den Replikationsstand der per zsync-Property
// markierten Gast-Platten. Kein ZFS auf dem Host oder keine Markierung: nil.
func proxmoxZFSReplication(ctx context.Context) map[int]*zfsReplicationState {
	if !zfsAvailable() {
		return nil
	}
	disks := map[string]int{} // markiertes Dataset → VMID
	for dataset := range zfsMarkedDatasets(ctx) {
		if vmid, ok := vmidFromDataset(dataset); ok {
			disks[dataset] = vmid
		}
	}
	if len(disks) == 0 {
		return nil
	}
	return mergeZFSReplication(disks, zfsSnapshotTimes(ctx, disks))
}

// mergeZFSReplication fasst die Platten je Gast zusammen. Ein Gast gilt nur so aktuell
// wie seine älteste markierte Platte; hat eine markierte Platte noch gar keinen
// Replikations-Snapshot, gilt der Gast als nicht repliziert. Sonst sähe ein Gast grün
// aus, von dem nur eine Platte gesichert wird.
func mergeZFSReplication(disks map[string]int, snapshots map[string]zfsReplicationState) map[int]*zfsReplicationState {
	out := map[int]*zfsReplicationState{}
	missing := map[int]bool{}
	for dataset, vmid := range disks {
		st, ok := snapshots[dataset]
		if !ok {
			missing[vmid] = true
			continue
		}
		if cur := out[vmid]; cur == nil || st.at.Before(cur.at) {
			out[vmid] = &st
		}
	}
	for vmid := range missing {
		delete(out, vmid)
	}
	if len(out) == 0 {
		return nil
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
// (erkannt per reZFSSyncSnapshot). Abgefragt werden nur die Snapshots der übergebenen
// Datasets (-d 1), nicht alle des Hosts – mit zfs-auto-snapshot können das zehntausende
// sein. -p liefert die Erstellzeit als Unix-Zeitstempel statt lokalisiert.
func zfsSnapshotTimes(ctx context.Context, disks map[string]int) map[string]zfsReplicationState {
	names := make([]string, 0, len(disks))
	for d := range disks {
		names = append(names, d)
	}
	sort.Strings(names)
	res := map[string]zfsReplicationState{}
	const batch = 100
	for i := 0; i < len(names); i += batch {
		end := min(i+batch, len(names))
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		args := append([]string{"list", "-t", "snapshot", "-H", "-p", "-o", "name,creation", "-s", "creation", "-d", "1"}, names[i:end]...)
		out, err := exec.CommandContext(cctx, "zfs", args...).Output()
		cancel()
		if err != nil {
			// Ein Dataset kann zwischen get und list verschwunden sein; dann fehlt nur
			// dieser Block, die übrigen Gäste bleiben bewertbar.
			continue
		}
		for k, v := range parseZFSSnapshotList(string(out)) {
			res[k] = v
		}
	}
	return res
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
