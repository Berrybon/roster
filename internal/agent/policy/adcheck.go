package policy

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/agent/collect"
	"github.com/boonkerz/roster/internal/shared"
)

// adCheck prüft die Gesundheit eines Active-Directory-Domänencontrollers (Windows oder Samba).
// Konfiguration „mode“:
//
//	replication – Replikation mit allen Partnern fehlerfrei (max_age_hours: letzte erfolgreiche
//	              Replikation höchstens so alt, Standard 24; nur Windows)
//	backup      – letzte AD-Sicherung (Systemstatus) höchstens max_days alt (Standard 7; nur Windows)
//	time        – Zeit: PDC-Emulator hat eine externe NTP-Quelle, andere DCs weichen höchstens
//	              max_offset_s vom PDC ab (Standard 60; Kerberos bricht ab 300 s)
//	services    – die AD-Dienste laufen
func adCheck(ctx context.Context, c shared.CheckSpec) shared.CheckResult {
	if !collect.IsDomainController() {
		return unknownCheck(c, "kein Domänencontroller")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	switch mode := strConfig(c, "mode"); mode {
	case "", "replication":
		links, err := adReplication(ctx)
		if err != nil {
			return unknownCheck(c, "Replikationsstatus nicht lesbar: "+err.Error())
		}
		return evalADReplication(c, links, time.Now())
	case "backup":
		at, never, err := adLastBackup(ctx)
		if err != nil {
			return unknownCheck(c, err.Error())
		}
		return evalADBackup(c, at, never, time.Now())
	case "time":
		ti, err := adTime(ctx)
		if err != nil {
			return unknownCheck(c, "Zeitstatus nicht lesbar: "+err.Error())
		}
		return evalADTime(c, ti)
	case "services":
		svcs, err := adServices(ctx)
		if err != nil {
			return unknownCheck(c, "Dienste nicht lesbar: "+err.Error())
		}
		return evalADServices(c, svcs)
	default:
		return unknownCheck(c, "unbekannter AD-Prüfmodus: "+mode)
	}
}

// adLink ist eine eingehende Replikationsverbindung (Partner × Partition).
type adLink struct {
	Partner   string
	Partition string
	Result    int       // letzter Fehlercode (0 = Erfolg)
	Failures  int       // aufeinanderfolgende Fehlschläge
	Success   time.Time // letzte erfolgreiche Replikation (Null = unbekannt)
	Message   string
}

// cnOf liefert den Namen aus einem DN („CN=NTDS Settings,CN=DC2,…“ → DC2, „DC=corp,DC=local“ bleibt).
func cnOf(dn string) string {
	parts := strings.Split(dn, ",")
	if len(parts) > 1 && strings.EqualFold(strings.TrimSpace(parts[0]), "CN=NTDS Settings") {
		return strings.TrimPrefix(strings.TrimSpace(parts[1]), "CN=")
	}
	if strings.Contains(dn, `\`) { // Samba: „Site\DC2“
		return dn[strings.LastIndex(dn, `\`)+1:]
	}
	return dn
}

func evalADReplication(c shared.CheckSpec, links []adLink, now time.Time) shared.CheckResult {
	maxAge := 24.0
	if v, ok := numConfig(c, "max_age_hours"); ok && v > 0 {
		maxAge = v
	}
	if len(links) == 0 {
		return shared.CheckResult{CheckID: c.ID, Status: "passing", Output: "keine Replikationspartner (einziger Domänencontroller)"}
	}
	partners := map[string]bool{}
	var problems []string
	for _, l := range links {
		p := cnOf(l.Partner)
		partners[p] = true
		where := p
		if l.Partition != "" {
			where += " / " + l.Partition
		}
		switch {
		case l.Result != 0 || l.Failures > 0:
			msg := fmt.Sprintf("%s: %d Fehlschläge in Folge", where, l.Failures)
			if l.Result != 0 {
				msg += fmt.Sprintf(", Fehler %d", l.Result)
			}
			if l.Message != "" {
				msg += " (" + l.Message + ")"
			}
			problems = append(problems, msg)
		case !l.Success.IsZero() && now.Sub(l.Success) > time.Duration(maxAge*float64(time.Hour)):
			problems = append(problems, fmt.Sprintf("%s: letzte erfolgreiche Replikation vor %s", where, ageText(now.Sub(l.Success))))
		}
	}
	names := make([]string, 0, len(partners))
	for p := range partners {
		names = append(names, p)
	}
	sort.Strings(names)
	if len(problems) > 0 {
		sort.Strings(problems)
		return shared.CheckResult{CheckID: c.ID, Status: "failing", Value: float64(len(problems)), Output: "Replikationsfehler:\n" + strings.Join(problems, "\n")}
	}
	return shared.CheckResult{CheckID: c.ID, Status: "passing", Output: fmt.Sprintf("Replikation fehlerfrei mit %s (%d Verbindungen)", strings.Join(names, ", "), len(links))}
}

func evalADBackup(c shared.CheckSpec, at time.Time, never bool, now time.Time) shared.CheckResult {
	maxDays := 7.0
	if v, ok := numConfig(c, "max_days"); ok && v > 0 {
		maxDays = v
	}
	if never {
		return shared.CheckResult{CheckID: c.ID, Status: "failing", Output: "AD wurde noch nie gesichert (keine Systemstatus-Sicherung)"}
	}
	age := now.Sub(at)
	days := age.Hours() / 24
	out := fmt.Sprintf("letzte AD-Sicherung %s (vor %s), Schwelle %.0f Tage", at.Local().Format("02.01.2006 15:04"), ageText(age), maxDays)
	if days > maxDays {
		return shared.CheckResult{CheckID: c.ID, Status: "failing", Value: math.Round(days*10) / 10, Output: out}
	}
	return shared.CheckResult{CheckID: c.ID, Status: "passing", Value: math.Round(days*10) / 10, Output: out}
}

// adTimeInfo beschreibt die Zeitquelle eines DCs.
type adTimeInfo struct {
	IsPDC     bool
	PDC       string
	Type      string  // W32Time-Typ: NTP | NT5DS | NoSync | AllSync (Samba: leer)
	NTPServer string  // konfigurierte Quelle(n)
	Offset    float64 // Abweichung zum PDC in Sekunden (nur wenn HasOffset)
	HasOffset bool
	OffsetErr string
	Synced    *bool // Samba/Linux: Systemzeit per NTP synchronisiert
}

func evalADTime(c shared.CheckSpec, t adTimeInfo) shared.CheckResult {
	maxOff := 60.0
	if v, ok := numConfig(c, "max_offset_s"); ok && v > 0 {
		maxOff = v
	}
	if t.Synced != nil { // Samba: Zeit kommt vom Betriebssystem (chrony/ntpd/systemd-timesyncd)
		if *t.Synced {
			return shared.CheckResult{CheckID: c.ID, Status: "passing", Output: "Systemzeit per NTP synchronisiert"}
		}
		return shared.CheckResult{CheckID: c.ID, Status: "failing", Output: "Systemzeit nicht per NTP synchronisiert – Kerberos bricht ab 5 Minuten Abweichung"}
	}
	if t.IsPDC {
		ntp := strings.TrimSpace(t.NTPServer)
		if !strings.EqualFold(t.Type, "NTP") || ntp == "" {
			return shared.CheckResult{CheckID: c.ID, Status: "failing", Output: fmt.Sprintf("PDC-Emulator ohne externe Zeitquelle (Typ %s%s) – w32tm /config /manualpeerlist:<NTP-Server> /syncfromflags:manual /reliable:yes /update",
				firstNonEmptyStr(t.Type, "unbekannt"), map[bool]string{true: ", Quelle " + ntp, false: ""}[ntp != ""])}
		}
		return shared.CheckResult{CheckID: c.ID, Status: "passing", Output: "PDC-Emulator synchronisiert extern (" + ntp + ")"}
	}
	if !t.HasOffset {
		return shared.CheckResult{CheckID: c.ID, Status: "unknown", Output: "Abweichung zum PDC-Emulator " + t.PDC + " nicht messbar" + map[bool]string{true: ": " + t.OffsetErr, false: ""}[t.OffsetErr != ""]}
	}
	abs := math.Abs(t.Offset)
	out := fmt.Sprintf("Abweichung zum PDC-Emulator %s: %+.3f s (Schwelle %.0f s, Typ %s)", t.PDC, t.Offset, maxOff, firstNonEmptyStr(t.Type, "?"))
	if abs > maxOff {
		return shared.CheckResult{CheckID: c.ID, Status: "failing", Value: abs, Output: out}
	}
	return shared.CheckResult{CheckID: c.ID, Status: "passing", Value: abs, Output: out}
}

// adService ist ein für AD relevanter Dienst.
type adService struct {
	Name, State, Start string // State: Running/Stopped bzw. active/inactive; Start: Auto/Manual/Disabled
	Required           bool
}

func evalADServices(c shared.CheckSpec, svcs []adService) shared.CheckResult {
	var bad, ok []string
	for _, s := range svcs {
		running := strings.EqualFold(s.State, "Running") || strings.EqualFold(s.State, "active")
		switch {
		case running:
			ok = append(ok, s.Name)
		case s.Required, strings.EqualFold(s.Start, "Auto"):
			bad = append(bad, s.Name+" ("+firstNonEmptyStr(s.State, "fehlt")+")")
		}
	}
	if len(bad) > 0 {
		return shared.CheckResult{CheckID: c.ID, Status: "failing", Value: float64(len(bad)), Output: "AD-Dienste nicht aktiv: " + strings.Join(bad, ", ")}
	}
	if len(ok) == 0 {
		return shared.CheckResult{CheckID: c.ID, Status: "unknown", Output: "keine AD-Dienste gefunden"}
	}
	return shared.CheckResult{CheckID: c.ID, Status: "passing", Output: "AD-Dienste laufen: " + strings.Join(ok, ", ")}
}

// offsetRe findet die Abweichung in einer w32tm-/stripchart-Zeile („18:20:31, +00.0123456s“).
var offsetRe = regexp.MustCompile(`([+-]\d+(?:[.,]\d+)?)s\s*$`)

func parseStripchart(line string) (float64, bool) {
	m := offsetRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	return f, err == nil
}

func firstNonEmptyStr(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
