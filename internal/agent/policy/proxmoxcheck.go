package policy

import (
	"context"
	"fmt"
	"time"

	"github.com/boonkerz/roster/internal/agent/collect"
	"github.com/boonkerz/roster/internal/shared"
	"github.com/boonkerz/roster/internal/shared/pve"
)

// proxmoxBackupCheck prüft den Backup-Stand der Proxmox-Gäste. Konfiguration:
//
//	max_age_hours      – letztes Backup höchstens so alt (Standard 26 = tägliche Sicherung + Puffer)
//	vmids              – nur diese Gäste, kommagetrennt (leer = alle)
//	exclude_vmids      – diese Gäste auslassen, kommagetrennt
//	include_stopped    – auch gestoppte Gäste prüfen (Standard true)
//	include_templates  – auch Vorlagen prüfen (Standard false)
//	require_job        – Gast muss in einem Backup-Job stecken (Standard true)
//
// Rot, sobald ein geprüfter Gast kein Backup hat, sein letztes Backup zu alt ist,
// der letzte vzdump-Lauf für ihn fehlschlug oder er in keinem Backup-Job steckt.
func proxmoxBackupCheck(ctx context.Context, c shared.CheckSpec) shared.CheckResult {
	if !collect.ProxmoxAvailable() {
		return unknownCheck(c, "kein Proxmox-VE-Host (pvesh nicht gefunden)")
	}
	info := collect.Proxmox(ctx)
	if info == nil {
		return unknownCheck(c, "Proxmox-Gäste nicht abrufbar (pvesh-Fehler)")
	}
	return evalProxmoxBackup(c, info.Guests, time.Now())
}

// evalProxmoxBackup wertet den Backup-Stand gegen die Konfiguration aus (rein, testbar).
//
//	max_change_pct     – Warnung, wenn sich das letzte Backup um mehr als so viel Prozent
//	                     geändert hat (PBS-inkrementell; z. B. Ransomware-Verdacht; 0 = aus)
func evalProxmoxBackup(c shared.CheckSpec, guests []shared.ProxmoxGuest, now time.Time) shared.CheckResult {
	r := pve.DefaultBackupRules()
	if v, ok := numConfig(c, "max_age_hours"); ok && v > 0 {
		r.MaxAgeHours = v
	}
	if v, ok := numConfig(c, "max_change_pct"); ok && v > 0 {
		r.MaxChangePct = v
	}
	r.Only = pve.VMIDSet(strConfig(c, "vmids"))
	r.Exclude = pve.VMIDSet(strConfig(c, "exclude_vmids"))
	r.IncludeStopped = boolConfig(c, "include_stopped", true)
	r.IncludeTemplates = boolConfig(c, "include_templates", false)
	r.RequireJob = boolConfig(c, "require_job", true)
	status, value, out := pve.EvalBackups(r, guests, now)
	if status == "unknown" {
		return unknownCheck(c, out)
	}
	return shared.CheckResult{CheckID: c.ID, Status: status, Value: value, Output: trunc(out)}
}

// boolConfig liest einen Wahrheitswert mit Standard.
func boolConfig(c shared.CheckSpec, key string, def bool) bool {
	if v, ok := c.Config[key].(bool); ok {
		return v
	}
	return def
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
