package pve

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

// BackupRules sind die Regeln für die Backup-Prüfung der Gäste (Check proxmox_backup
// auf dem Agent bzw. Überwachung per API auf dem Server).
type BackupRules struct {
	MaxAgeHours      float64      // letztes Backup höchstens so alt (Standard 26)
	Only             map[int]bool // nur diese VMIDs (leer = alle)
	Exclude          map[int]bool // diese VMIDs auslassen
	IncludeStopped   bool
	IncludeTemplates bool
	RequireJob       bool    // Gast muss in einem Backup-Job stecken
	MaxChangePct     float64 // Warnung, wenn sich das letzte Backup stärker änderte (0 = aus)
}

// DefaultBackupRules sind die Standardwerte des Checks.
func DefaultBackupRules() BackupRules {
	return BackupRules{MaxAgeHours: 26, IncludeStopped: true, RequireJob: true}
}

// EvalBackups wertet den Backup-Stand aus: Status (passing|failing|unknown), Anzahl
// der Problem-Gäste und Text.
func EvalBackups(r BackupRules, guests []shared.ProxmoxGuest, now time.Time) (status string, value float64, output string) {
	maxAge := r.MaxAgeHours
	if maxAge <= 0 {
		maxAge = 26
	}
	var problems []string
	checked := 0
	fromLog := 0    // Stand nur aus dem vzdump-Protokoll (Archiv-Speicher nicht lesbar)
	replicated := 0 // kein PVE-Backup, aber eine aktuelle ZFS-Replikation (z. B. Miyagi) deckt ab
	var oldest time.Duration
	for _, g := range guests {
		switch {
		case len(r.Only) > 0 && !r.Only[g.VMID], r.Exclude[g.VMID]:
			continue
		case g.Template && !r.IncludeTemplates:
			continue
		case g.Status != "running" && !r.IncludeStopped:
			continue
		}
		checked++
		label := strconv.Itoa(g.VMID)
		if g.Name != "" {
			label += " " + g.Name
		}
		// effectiveAt: das jüngere von BackupAt (PVE-Backup) und ReplicatedAt (ZFS-Pull-
		// Replikation, z. B. Miyagi via zsync-Property). Die Replikation läuft komplett am
		// PVE-Backup-Subsystem vorbei (kein vzdump, keine Backup-Storage) und ist sonst für
		// diesen Check unsichtbar – ein Gast, der nur so gesichert wird, soll trotzdem grün sein.
		effectiveAt := g.BackupAt
		if g.ReplicatedAt != nil && (effectiveAt == nil || g.ReplicatedAt.After(*effectiveAt)) {
			effectiveAt = g.ReplicatedAt
		}
		fresh := effectiveAt != nil && now.Sub(*effectiveAt) <= time.Duration(maxAge*float64(time.Hour))
		switch {
		case g.BackupTaskStatus == "failed":
			msg := "letzter Lauf fehlgeschlagen"
			if g.BackupTaskMsg != "" {
				msg += ": " + g.BackupTaskMsg
			}
			problems = append(problems, label+" ("+msg+")")
		case effectiveAt == nil:
			problems = append(problems, label+" (kein Backup)")
		case !fresh:
			problems = append(problems, fmt.Sprintf("%s (letztes Backup vor %s)", label, ageText(now.Sub(*effectiveAt))))
		case r.RequireJob && g.BackupJob != nil && !*g.BackupJob && g.ReplicatedAt == nil:
			problems = append(problems, label+" (in keinem Backup-Job)")
		case r.MaxChangePct > 0 && g.BackupChangedPct != nil && *g.BackupChangedPct > r.MaxChangePct:
			problems = append(problems, fmt.Sprintf("%s (letztes Backup %.0f %% geändert, Schwelle %.0f %%)", label, *g.BackupChangedPct, r.MaxChangePct))
		default:
			if age := now.Sub(*effectiveAt); age > oldest {
				oldest = age
			}
			switch {
			case g.BackupAt == nil:
				// Keine Spur im PVE-Backup-Subsystem – ausschließlich per ZFS-Replikation gesichert.
				replicated++
			case g.BackupStorage == "":
				// Der Collector lässt BackupStorage leer, wenn er den Stand aus einem
				// erfolgreichen vzdump-Lauf ableitet, weil der Zielspeicher gerade nicht
				// lesbar ist (z. B. Backup-Rechner schläft).
				fromLog++
			}
		}
	}

	if checked == 0 {
		return "unknown", 0, "keine passenden Gäste gefunden"
	}
	if len(problems) > 0 {
		out := fmt.Sprintf("%d von %d Gästen ohne aktuelles Backup: %s", len(problems), checked, strings.Join(problems, ", "))
		return "failing", float64(len(problems)), out
	}
	out := fmt.Sprintf("%d Gäste gesichert, ältestes Backup vor %s", checked, ageText(oldest))
	if fromLog > 0 {
		out += fmt.Sprintf(" – %d davon laut vzdump-Protokoll (Backup-Ziel gerade nicht erreichbar)", fromLog)
	}
	if replicated > 0 {
		out += fmt.Sprintf(" – %d davon nur per ZFS-Replikation (kein PVE-Backup)", replicated)
	}
	return "passing", 0, out
}


// VMIDSet liest eine kommagetrennte VMID-Liste.
func VMIDSet(s string) map[int]bool {
	out := map[int]bool{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if id, err := strconv.Atoi(part); err == nil {
			out[id] = true
		}
	}
	return out
}

// ageText formatiert ein Alter knapp (Minuten, Stunden, Tage).
func ageText(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	default:
		return fmt.Sprintf("%d Tagen", int(d.Hours()/24))
	}
}
