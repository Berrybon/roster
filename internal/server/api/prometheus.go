package api

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
)

// Prometheus-Endpunkt (GET /api/v1/metrics): Flottenzustand im Text-Exposition-Format
// für Prometheus/Grafana. Zugang wie die übrige API – in Prometheus mit einem API-Token
// (authorization: credentials: <token>); es gilt dessen Daten-Scope.
//
// Je Gerät gibt es eine roster_device_info-Reihe mit beschreibenden Labels und
// schlanke Kennzahlen nur mit device_id/hostname – beschreibende Labels holt man sich
// per Join (… * on(device_id) group_left(site) roster_device_info).

type promWriter struct {
	w    io.Writer
	seen map[string]bool
}

func (p *promWriter) head(name, typ, help string) {
	if p.seen[name] {
		return
	}
	p.seen[name] = true
	fmt.Fprintf(p.w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, typ)
}

// sample schreibt eine Zeile; labels als Schlüssel/Wert-Paare.
func (p *promWriter) sample(name string, v float64, labels ...string) {
	var b strings.Builder
	b.WriteString(name)
	if len(labels) > 0 {
		b.WriteByte('{')
		for i := 0; i+1 < len(labels); i += 2 {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(labels[i])
			b.WriteString(`="`)
			b.WriteString(promEscape(labels[i+1]))
			b.WriteByte('"')
		}
		b.WriteByte('}')
	}
	fmt.Fprintf(p.w, "%s %s\n", b.String(), promFloat(v))
}

func promEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}

func promFloat(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%g", v)
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (s *Server) handlePrometheus(w http.ResponseWriter, r *http.Request) {
	sites, unrestricted := s.allowedSites(r.Context())
	filter := sites
	if unrestricted {
		filter = nil
	}
	devices, err := s.store.ListDevices(r.Context(), filter)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].Hostname < devices[j].Hostname })
	warrantyWarn, _ := s.warrantySettings(r.Context())
	now := time.Now()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	p := &promWriter{w: w, seen: map[string]bool{}}

	p.head("roster_build_info", "gauge", "Version des Roster-Servers.")
	p.sample("roster_build_info", 1, "version", s.version)

	byStatus := map[string]int{"online": 0, "offline": 0, "unknown": 0}
	var active []*model.Device
	for i := range devices {
		d := &devices[i]
		if d.Revoked || !d.Managed { // ohne Agent (Netzwerk-Scan) gibt es keine Kennzahlen
			continue
		}
		d.Status = s.computeStatus(d)
		byStatus[d.Status]++
		active = append(active, d)
	}
	p.head("roster_devices", "gauge", "Anzahl Geräte je Status.")
	for _, st := range []string{"online", "offline", "unknown"} {
		p.sample("roster_devices", float64(byStatus[st]), "status", st)
	}

	id := func(d *model.Device) []string { return []string{"device_id", d.ID, "hostname", d.Hostname} }
	with := func(d *model.Device, extra ...string) []string { return append(id(d), extra...) }

	p.head("roster_device_info", "gauge", "Beschreibende Labels je Gerät (Wert immer 1).")
	for _, d := range active {
		p.sample("roster_device_info", 1, with(d, "client", d.ClientName, "site", d.SiteName, "os", d.OS,
			"os_version", d.OSVersion, "vendor", d.Vendor, "model", d.Model, "serial", d.Serial,
			"asset_tag", d.AssetTag, "agent_version", d.AgentVersion)...)
	}
	p.head("roster_device_up", "gauge", "1 = Agent online, 0 = offline oder unbekannt.")
	for _, d := range active {
		p.sample("roster_device_up", b2f(d.Status == "online"), id(d)...)
	}
	p.head("roster_device_last_seen_timestamp_seconds", "gauge", "Letzter Kontakt des Agents (Unix-Zeit).")
	for _, d := range active {
		if d.LastSeen != nil {
			p.sample("roster_device_last_seen_timestamp_seconds", float64(d.LastSeen.Unix()), id(d)...)
		}
	}
	p.head("roster_device_checks", "gauge", "Policy-Checks je Gerät.")
	for _, d := range active {
		p.sample("roster_device_checks", float64(d.ChecksTotal-d.ChecksFailing), with(d, "state", "passing")...)
		p.sample("roster_device_checks", float64(d.ChecksFailing), with(d, "state", "failing")...)
	}
	p.head("roster_device_tasks_failing", "gauge", "Tasks, deren letzter Lauf fehlschlug.")
	for _, d := range active {
		p.sample("roster_device_tasks_failing", float64(d.TasksFailing), id(d)...)
	}
	p.head("roster_device_updates_pending", "gauge", "Ausstehende Updates (kind=all bzw. security).")
	for _, d := range active {
		if d.UpdatesCount != nil {
			p.sample("roster_device_updates_pending", float64(*d.UpdatesCount), with(d, "kind", "all")...)
		}
		if d.SecurityUpdatesCount != nil {
			p.sample("roster_device_updates_pending", float64(*d.SecurityUpdatesCount), with(d, "kind", "security")...)
		}
	}
	p.head("roster_device_reboot_required", "gauge", "1 = installierter Kernel neuer als laufender (Neustart nötig).")
	for _, d := range active {
		if d.KernelInstalled != "" {
			p.sample("roster_device_reboot_required", b2f(d.KernelInstalled != d.KernelRunning), id(d)...)
		}
	}
	p.head("roster_device_vulnerabilities", "gauge", "Bekannte Schwachstellen (CVE) der installierten Software.")
	for _, d := range active {
		p.sample("roster_device_vulnerabilities", float64(d.VulnCount), id(d)...)
	}
	p.head("roster_device_security_incidents_open", "gauge", "Offene Sicherheitsvorfälle.")
	for _, d := range active {
		p.sample("roster_device_security_incidents_open", float64(d.IncidentsOpen), id(d)...)
	}
	p.head("roster_device_fim_changes_open", "gauge", "Unbestätigte Datei-Änderungen (Datei-Integrität).")
	for _, d := range active {
		p.sample("roster_device_fim_changes_open", float64(d.FIMOpen), id(d)...)
	}
	p.head("roster_device_compliance_score", "gauge", "Compliance-Score in Prozent (nur geprüfte Geräte).")
	for _, d := range active {
		if d.ComplianceScore != nil {
			p.sample("roster_device_compliance_score", float64(*d.ComplianceScore), id(d)...)
		}
	}
	p.head("roster_device_os_eol_status", "gauge", "Support-Ende des Betriebssystems: 0 = im Support, 1 = bald, 2 = erreicht.")
	p.head("roster_device_os_eol_timestamp_seconds", "gauge", "Support-Ende des Betriebssystems (Unix-Zeit).")
	for _, d := range active {
		lvl := map[string]float64{"ok": 0, "soon": 1, "eol": 2}
		if v, ok := lvl[d.EOLStatus]; ok {
			p.sample("roster_device_os_eol_status", v, id(d)...)
		}
		if d.EOLDate != nil {
			p.sample("roster_device_os_eol_timestamp_seconds", float64(d.EOLDate.Unix()), id(d)...)
		}
	}
	p.head("roster_device_warranty_status", "gauge", "Garantie: 0 = läuft, 1 = endet bald, 2 = abgelaufen.")
	p.head("roster_device_warranty_end_timestamp_seconds", "gauge", "Garantieende (Unix-Zeit, Tagesbeginn UTC).")
	for _, d := range active {
		if d.WarrantyEnd == nil {
			continue
		}
		lvl := map[string]float64{model.WarrantyOK: 0, model.WarrantySoon: 1, model.WarrantyExpired: 2}
		p.sample("roster_device_warranty_status", lvl[model.WarrantyStatusAt(d.WarrantyEnd, now, warrantyWarn)], id(d)...)
		p.sample("roster_device_warranty_end_timestamp_seconds", float64(d.WarrantyEnd.Unix()), id(d)...)
	}

	// Lizenzen: gekaufte Plätze und Installationen (im Daten-Scope des Tokens).
	if lics, err := s.store.ListLicenses(r.Context()); err == nil && len(lics) > 0 {
		scope := s.scopeFilter(r)
		p.head("roster_license_seats", "gauge", "Gekaufte Lizenzen (0 = nicht begrenzt).")
		p.head("roster_license_installed", "gauge", "Geräte, auf denen die lizenzierte Software installiert ist.")
		for i := range lics {
			l := &lics[i]
			devs, err := s.store.LicenseDevices(r.Context(), l, scope)
			if err != nil {
				continue
			}
			p.sample("roster_license_seats", float64(l.Seats), "license_id", l.ID, "license", l.Name)
			p.sample("roster_license_installed", float64(len(devs)), "license_id", l.ID, "license", l.Name)
		}
	}
}
