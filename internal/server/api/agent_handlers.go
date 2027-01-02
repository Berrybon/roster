package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/server/alert"
	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/proxmox"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/shared"
)

// handleEnroll tauscht ein gültiges Enrollment-Token gegen ein eindeutiges Agent-Token.
func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	var req shared.EnrollRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.EnrollmentToken == "" {
		s.writeErr(w, http.StatusBadRequest, "enrollment_token fehlt")
		return
	}
	enrollKey := "enroll:" + s.clientIP(r)
	if s.tooMany(w, enrollKey) {
		return
	}

	tokenID, siteID, err := s.store.ConsumeEnrollmentTokenID(r.Context(), auth.HashToken(req.EnrollmentToken))
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrTokenExhausted):
		s.limiter.fail(enrollKey)
		s.writeErr(w, http.StatusUnauthorized, "enrollment-token ungültig, abgelaufen oder aufgebraucht")
		return
	case err != nil:
		s.mapStoreErr(w, err)
		return
	}

	agentToken := auth.GenerateToken()
	device := &model.Device{
		ID:        store.NewID(),
		Hostname:  cleanHostname(req.Hostname),
		OS:        req.OS,
		OSVersion: req.OSVersion,
		SiteID:    siteID,

		EnrollTokenID: tokenID,
	}
	if err := s.store.CreateDevice(r.Context(), device, auth.HashToken(agentToken)); err != nil {
		s.mapStoreErr(w, err)
		return
	}

	s.log.Info("agent enrolled", "device_id", device.ID, "hostname", device.Hostname)
	s.writeJSON(w, http.StatusOK, shared.EnrollResponse{
		AgentID:    device.ID,
		AgentToken: agentToken,
	})
}

// handleCheckin nimmt das Inventar entgegen, aktualisiert last_seen und liefert
// ausstehende Befehle (aktuell leer; Befehlsausführung folgt in einer späteren Phase).
func (s *Server) handleCheckin(w http.ResponseWriter, r *http.Request) {
	device := deviceFrom(r.Context())
	var req shared.CheckinRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	before := time.Now()
	req.Inventory.Hostname = cleanHostname(req.Inventory.Hostname)
	if err := s.store.UpdateInventory(r.Context(), device.ID, req.Inventory); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if up := req.Inventory.UptimeSec; up > 0 && up < 20*365*86400 {
		if err := s.store.RecordBoot(r.Context(), device.ID, before.Add(-time.Duration(up)*time.Second), device.LastSeen); err != nil {
			s.log.Warn("start-verlauf", "err", err)
		}
	}
	if err := s.store.ReplaceListenPorts(r.Context(), device.ID, req.Inventory.ListenPorts); err != nil {
		s.log.Error("lauschende ports speichern", "err", err)
	}
	if err := s.store.ReplaceDockerContainers(r.Context(), device.ID, req.Inventory.Containers); err != nil {
		s.log.Error("docker-container speichern", "err", err)
	}
	if err := s.store.ReplaceDockerImages(r.Context(), device.ID, req.Inventory.Images); err != nil {
		s.log.Error("docker-images speichern", "err", err)
	}
	if len(req.ImageScans) > 0 {
		if err := s.store.UpsertImageScans(r.Context(), device.ID, req.ImageScans); err != nil {
			s.log.Error("image-scans speichern", "err", err)
		} else {
			s.kickImageVulns()
		}
	}
	// Nach dem Ersetzen von Containern/Images: Scans von Images, die kein Container mehr nutzt
	// oder die nicht mehr vorhanden sind, entfernen (auch wenn Docker ganz weg ist).
	if err := s.store.PruneImageScans(r.Context(), device.ID); err != nil {
		s.log.Error("image-scans bereinigen", "err", err)
	}
	// Datenbank-Bestand je Checkin ersetzen; ohne Container bleibt nichts stehen (der Vergleich
	// bewertet nur Container, die in beiden Ständen vorkommen – kein Fehlalarm).
	{
		old, err := s.store.ReplaceDockerDBs(r.Context(), device.ID, req.Inventory.Databases)
		if err != nil {
			s.log.Error("docker-datenbanken speichern", "err", err)
		} else if inc := s.alertDBChanges(r.Context(), device, old, req.Inventory.Databases); inc != nil {
			s.queueResponses(device, []model.SecurityIncident{*inc})
			s.alertIncidents(r.Context(), device, []model.SecurityIncident{*inc})
		}
	}
	if err := s.store.ReplaceTemperatures(r.Context(), device.ID, req.Inventory.Temperatures); err != nil {
		s.log.Error("temperaturen speichern", "err", err)
	}
	if err := s.store.ReplaceFans(r.Context(), device.ID, req.Inventory.Fans); err != nil {
		s.log.Error("lüfter speichern", "err", err)
	}
	if err := s.store.ReplaceProxmox(r.Context(), device.ID, req.Inventory.Proxmox); err != nil {
		s.log.Error("proxmox-gäste speichern", "err", err)
	}
	if err := s.store.ReplacePackageRepos(r.Context(), device.ID, req.Inventory.Repos); err != nil {
		s.log.Error("paketquellen speichern", "err", err)
	}
	if len(req.AuthEvents) > 0 {
		incidents := s.processAuthEvents(r.Context(), device, req.AuthEvents)
		s.queueResponses(device, incidents)
		s.alertIncidents(r.Context(), device, incidents)
	}
	if req.LogSources != nil {
		if err := s.store.ReplaceLogSourceStatus(r.Context(), device.ID, req.LogSources); err != nil {
			s.log.Error("log-quellen-status speichern", "err", err)
		}
	}
	if req.Compliance != nil {
		if err := s.store.ReplaceCompliance(r.Context(), device.ID, req.Compliance); err != nil {
			s.log.Error("compliance speichern", "err", err)
		}
	}
	if len(req.FIMEvents) > 0 {
		if err := s.store.InsertFIMEvents(r.Context(), device.ID, req.FIMEvents); err != nil {
			s.log.Error("fim-ereignisse speichern", "err", err)
		} else if inc := s.alertFIMEvents(r.Context(), device, req.FIMEvents); inc != nil {
			s.queueResponses(device, []model.SecurityIncident{*inc})
			s.alertIncidents(r.Context(), device, []model.SecurityIncident{*inc})
		}
	}
	if len(req.PatchHistory) > 0 {
		if n, err := s.store.InsertPatchHistory(r.Context(), device.ID, req.PatchHistory); err != nil {
			s.log.Error("patch-verlauf speichern", "err", err)
		} else if n > 0 {
			s.log.Info("patch-verlauf ergänzt", "device_id", device.ID, "neu", n)
		}
	}
	// Nach dem Inventar (MAC/IP bekannt) etwaige Scan-Platzhalter desselben Hosts
	// zusammenführen – z. B. wenn ein zuvor per Scan übernommenes Gerät jetzt einen
	// Agenten bekommen hat.
	if n, err := s.store.MergeUnmanagedDuplicates(r.Context(), device.ID); err != nil {
		s.log.Error("scan-duplikate zusammenführen", "err", err)
	} else if n > 0 {
		s.log.Info("scan-platzhalter zusammengeführt", "device_id", device.ID, "entfernt", n)
	}
	s.alertSoftwareChanges(r.Context(), device, before)
	if req.Sample != nil {
		_ = s.store.InsertMetricsSample(r.Context(), device.ID, time.Now().UnixMilli(), req.Sample.CPU, req.Sample.Mem, req.Sample.Disk, req.Sample.Temp)
	}
	if len(req.CheckResults) > 0 {
		events, err := s.store.SaveCheckResults(r.Context(), device.ID, req.CheckResults)
		if err != nil {
			s.log.Error("check-ergebnisse speichern", "err", err)
		} else {
			if len(events) > 0 {
				// Erst die Remediation anstoßen: für Checks mit Selbstheilung wird der
				// Alarm aufgeschoben, bis klar ist, ob sie geholfen hat.
				triggers := s.runRemediations(r.Context(), device, events)
				skip := s.deferAlerts(r.Context(), device, triggers)
				s.alertTransitions(r.Context(), device, events, skip)
			}
			s.resolveDeferredAlerts(r.Context(), device, req.CheckResults)
		}
	}
	if len(req.TaskResults) > 0 {
		if err := s.store.SaveTaskResults(r.Context(), device.ID, req.TaskResults); err != nil {
			s.log.Error("task-ergebnisse speichern", "err", err)
		}
		s.collectFields(r.Context(), device.ID, req.TaskResults)
	}
	if len(req.CommandResults) > 0 {
		if err := s.store.SaveCommandResults(r.Context(), req.CommandResults); err != nil {
			s.log.Error("befehls-ergebnisse speichern", "err", err)
		}
		s.importNetworkScans(r.Context(), req.CommandResults)
		s.completeBackupRuns(r.Context(), req.CommandResults)
		s.completeFlowRuns(r.Context(), req.CommandResults)
		s.completeResponses(r.Context(), req.CommandResults)
	}
	policy, err := s.store.EffectivePolicy(r.Context(), device.ID)
	if err != nil {
		s.log.Error("effektive policy", "err", err)
	}
	if policy != nil {
		// Zeitpläne des Agents laufen in der zentral eingestellten Zone (leer = lokal).
		policy.Timezone = s.timezoneName(r.Context())
	}
	if n, err := s.store.ExpireUndeliveredBlocks(r.Context(), device.ID); err == nil && n > 0 {
		s.log.Info("abgelaufene sperrbefehle verworfen", "device", device.Hostname, "n", n)
	}
	commands, err := s.store.PendingCommands(r.Context(), device.ID)
	if err != nil {
		s.log.Error("offene befehle", "err", err)
	}
	s.writeJSON(w, http.StatusOK, shared.CheckinResponse{
		NextCheckinSec:     int(s.cfg.CheckinInterval.Seconds()),
		Commands:           commands,
		LatestAgentVersion: s.offeredAgentVersion(device.ID, req.Inventory.AgentVersion, time.Now()),
		Policy:             policy,
		Network:            s.agentNetwork(r.Context()),
	})
}

// handleCommandProgress nimmt einen Zwischenstand eines laufenden Befehls entgegen
// (z.B. Verzeichnis-Scan) und legt ihn als Teil-Ergebnis ab – für Live-Polling.
func (s *Server) handleCommandProgress(w http.ResponseWriter, r *http.Request) {
	device := deviceFrom(r.Context())
	var req shared.CommandProgress
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.CommandID == "" {
		s.writeErr(w, http.StatusBadRequest, "command_id fehlt")
		return
	}
	if err := s.store.UpdateCommandProgress(r.Context(), device.ID, req.CommandID, req.Output); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// collectFields übernimmt die JSON-Ausgabe von Collector-Tasks in benutzerdefinierte Felder.
func (s *Server) collectFields(ctx context.Context, deviceID string, results []shared.TaskResult) {
	collectors, err := s.store.CollectorTaskIDs(ctx)
	if err != nil || len(collectors) == 0 {
		return
	}
	for _, r := range results {
		if !collectors[r.TaskID] || r.Output == "" {
			continue
		}
		if err := s.store.ApplyCollected(ctx, deviceID, r.Output); err != nil {
			s.log.Warn("collector-felder übernehmen", "task", r.TaskID, "err", err)
		}
	}
}

// severityRank ordnet Schweregrade: warning < critical. Ein Kanal mit
// min_severity="critical" erhält nur Checks ab Rang 2.
func severityRank(s string) int {
	if s == "critical" {
		return 2
	}
	return 1 // warning (und alles Unbekannte)
}

// resultSeverity bestimmt den Alarm-Schweregrad eines Ergebnisses: ein „warning"-
// Ergebnis ist immer Warnung; ein „failing"-Ergebnis nutzt den am Check
// konfigurierten Schweregrad (Standard critical).
func resultSeverity(status, checkSeverity string) string {
	if status == "warning" {
		return "warning"
	}
	if checkSeverity == "warning" {
		return "warning"
	}
	return "critical"
}

// eventSeverity bestimmt den Alarm-Rang eines Statuswechsels. Eine Wiederherstellung
// (→ passing) nutzt den Schweregrad des Zustands, aus dem sie kommt – damit eine
// „behoben"-Meldung dieselben Kanäle erreicht wie zuvor der Alarm.
func eventSeverity(ev model.CheckEvent, checkSeverity string) string {
	if ev.NewStatus == "passing" {
		return resultSeverity(ev.OldStatus, checkSeverity)
	}
	return resultSeverity(ev.NewStatus, checkSeverity)
}

// eventLabel liefert das Präfix einer Verlaufsmeldung.
func eventLabel(status string) string {
	switch status {
	case "passing":
		return "BEHOBEN"
	case "warning":
		return "WARNUNG"
	case "failing":
		return "FEHLER"
	default:
		return strings.ToUpper(status)
	}
}

// alertTransitions versendet bei Check-Statuswechseln Benachrichtigungen – auch bei
// Wiederherstellung (→ passing). Nur an die für das Gerät geltenden Kanäle und nur,
// wenn der Schweregrad den Mindest-Schweregrad des Kanals erreicht. Versendete
// Ereignisse werden im Verlauf als „benachrichtigt" markiert.
// remediationCooldown verhindert wiederholte Auto-Remediation bei flappenden Checks.
const remediationCooldown = 30 * time.Minute

// runRemediations führt bei Checks, die neu auf „failing" wechseln, ein hinterlegtes
// Remediation-Skript aus und/oder rebootet einen zugeordneten Proxmox-Gast
// (Self-Healing) – mit gemeinsamem Cooldown je Gerät/Check.
func (s *Server) runRemediations(ctx context.Context, device *model.Device, events []model.CheckEvent) []remediationTrigger {
	var triggers []remediationTrigger
	for _, ev := range events {
		if ev.NewStatus != "failing" {
			continue
		}
		sc, scErr := s.store.RemediationScript(ctx, ev.CheckID)
		pr, host, pxErr := s.store.ProxmoxRemediationForCheck(ctx, ev.CheckID)
		if scErr != nil && pxErr != nil {
			continue // keine Remediation konfiguriert
		}
		if !s.store.RemediationDue(ctx, device.ID, ev.CheckID, remediationCooldown) {
			continue // Cooldown noch aktiv
		}
		name := ev.CheckName
		if name == "" {
			name = ev.CheckID
		}
		ran := false
		cmdID := ""

		// (1) Remediation-Skript auf dem Gerät ausführen.
		if scErr == nil {
			content := sc.Content
			if agent, client, site, ferr := s.store.FieldMapsForDevice(ctx, device.ID); ferr == nil {
				content = store.SubstituteFields(content, agent, client, site)
			}
			payload := map[string]any{"shell": sc.Shell, "script": content, "platforms": sc.Platforms}
			if id, err := s.queueCommand(ctx, device.ID, "run_script", "Auto-Remediation: "+name, payload); err != nil {
				s.log.Warn("remediation einreihen", "check", ev.CheckID, "err", err)
			} else {
				ran = true
				cmdID = id
				_ = s.store.InsertAudit(ctx, model.AuditEntry{
					TS: time.Now().UTC(), Username: "system",
					Action: "Auto-Remediation ausgelöst (" + name + ")", Method: "AUTO",
					Path: "/devices/" + device.ID, Status: 200,
				})
				s.log.Info("auto-remediation ausgelöst", "device", device.Hostname, "check", name, "script", sc.Name)
			}
		}

		// (2) Proxmox-Gast rebooten (serverseitig, per API-Token). Netz-Aufruf im
		// Hintergrund, damit die Geräte-Antwort nicht blockiert.
		if pxErr == nil {
			ran = true
			go s.proxmoxReboot(host, pr, device.Hostname, name)
		}

		if ran {
			_ = s.store.MarkRemediation(ctx, device.ID, ev.CheckID, time.Now())
			triggers = append(triggers, remediationTrigger{event: ev, commandID: cmdID})
		}
	}
	return triggers
}

// proxmoxReboot rebootet einen Gast als Auto-Remediation (eigener Timeout, Audit).
func (s *Server) proxmoxReboot(host *model.ProxmoxHost, pr *model.ProxmoxRemediation, deviceName, checkName string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	target := host.Name + " " + pr.Type + "/" + strconv.Itoa(pr.VMID)
	if err := proxmox.New(host).Reboot(ctx, pr.Node, pr.Type, pr.VMID); err != nil {
		s.log.Warn("proxmox-remediation fehlgeschlagen", "check", checkName, "target", target, "err", err)
		_ = s.store.InsertAudit(ctx, model.AuditEntry{
			TS: time.Now().UTC(), Username: "system",
			Action: "Proxmox-Remediation FEHLGESCHLAGEN (" + checkName + " → " + target + "): " + err.Error(),
			Method: "AUTO", Path: "/proxmox", Status: 502,
		})
		return
	}
	_ = s.store.InsertAudit(ctx, model.AuditEntry{
		TS: time.Now().UTC(), Username: "system",
		Action: "Proxmox-Remediation: Gast rebootet (" + checkName + " → " + target + ")",
		Method: "AUTO", Path: "/proxmox", Status: 200,
	})
	s.log.Info("proxmox-remediation ausgelöst", "device", deviceName, "check", checkName, "target", target)
}

// alertSoftwareChanges benachrichtigt über seit `since` erfasste Software-Änderungen.
// Ob und was gemeldet wird, entscheidet ResolveSoftwareAlerts (Geräte-Override >
// Richtlinie > globaler Standard, inkl. Filter nach Änderungsart und Ignorier-Mustern).
// Behandelt als Warnung (informativ).
func (s *Server) alertSoftwareChanges(ctx context.Context, device *model.Device, since time.Time) {
	cfg, err := s.store.GetAlertConfig(ctx)
	if err != nil || !cfg.Enabled {
		return // Alarmierung insgesamt aus
	}
	setting, err := s.store.ResolveSoftwareAlerts(ctx, device.ID)
	if err != nil || !setting.Enabled {
		return
	}
	events, err := s.store.SoftwareEventsSince(ctx, device.ID, since)
	if err != nil {
		return
	}
	if events = setting.Filter(events); len(events) == 0 {
		return // nach Filter nichts Meldenswertes
	}
	if inMaint, err := s.store.DeviceInMaintenance(ctx, device.ID, time.Now()); err == nil && inMaint {
		return
	}
	channels, err := s.store.ChannelsForDevice(ctx, device.ID)
	if err != nil || len(channels) == 0 {
		return
	}
	label := map[string]string{"added": "installiert", "removed": "entfernt", "updated": "aktualisiert"}
	subject := fmt.Sprintf("[Roster] Software-Änderung auf %s", device.Hostname)
	for _, ch := range channels {
		if severityRank("warning") < severityRank(ch.MinSeverity) {
			continue // Kanal will nur kritische Meldungen
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Software-Änderungen auf Gerät %q:\n\n", device.Hostname)
		for _, ev := range events {
			ver := ev.Version
			if ev.Change == "updated" {
				ver = ev.OldVersion + " → " + ev.Version
			}
			fmt.Fprintf(&b, "  • [%s] %s %s\n", label[ev.Change], ev.Name, ver)
		}
		alert.Dispatch(s.log, ch, alert.Notification{Subject: subject, Body: b.String()})
	}
}

// skip enthält Ereignisse, deren Alarm aufgeschoben ist (Remediation läuft).
func (s *Server) alertTransitions(ctx context.Context, device *model.Device, events []model.CheckEvent, skip map[string]bool) {
	// Nur „meldewürdige" Statuswechsel: nach failing/warning oder Wiederherstellung
	// aus einem dieser Zustände. unbekannt-Übergänge lösen keine Meldung aus.
	var notify []model.CheckEvent
	for _, ev := range events {
		if skip[ev.ID] {
			continue
		}
		switch {
		case ev.NewStatus == "failing" || ev.NewStatus == "warning":
			notify = append(notify, ev)
		case ev.NewStatus == "passing" && (ev.OldStatus == "failing" || ev.OldStatus == "warning"):
			// Lag für diesen Check ein aufgeschobener Alarm vor, hat die Selbstheilung
			// gewirkt: nichts melden – der Fehler war nie gemeldet.
			if deferred, _ := s.store.DeleteDeferredAlertFor(ctx, device.ID, ev.CheckID); deferred {
				s.log.Info("auto-remediation erfolgreich – kein alarm", "device", device.Hostname, "check", ev.CheckName)
				continue
			}
			notify = append(notify, ev)
		}
	}
	if len(notify) == 0 {
		return
	}
	s.notifyCheckEvents(ctx, device, notify)
}

// notifyCheckEvents verschickt die Ereignisse an die Kanäle des Geräts (Mindest-
// Schweregrad je Kanal, Wartungsfenster) und markiert sie als benachrichtigt.
func (s *Server) notifyCheckEvents(ctx context.Context, device *model.Device, notify []model.CheckEvent) {
	cfg, err := s.store.GetAlertConfig(ctx)
	if err != nil || !cfg.Enabled {
		return
	}
	// Wartungsfenster aktiv? Dann Statuswechsel weiter protokollieren, aber nicht melden.
	if inMaint, err := s.store.DeviceInMaintenance(ctx, device.ID, time.Now()); err == nil && inMaint {
		return
	}
	channels, err := s.store.ChannelsForDevice(ctx, device.ID)
	if err != nil || len(channels) == 0 {
		return
	}
	ids := make([]string, 0, len(notify))
	for _, ev := range notify {
		ids = append(ids, ev.CheckID)
	}
	severities, _ := s.store.CheckSeverities(ctx, ids)

	subject := fmt.Sprintf("[Roster] Check-Meldung auf %s", device.Hostname)
	notifiedIDs := map[string]bool{}
	for _, ch := range channels {
		minRank := severityRank(ch.MinSeverity)
		var b strings.Builder
		fmt.Fprintf(&b, "Statuswechsel auf Gerät %q:\n\n", device.Hostname)
		matched := 0
		for _, ev := range notify {
			if severityRank(eventSeverity(ev, severities[ev.CheckID])) < minRank {
				continue // erfüllt den Mindest-Schweregrad dieses Kanals nicht
			}
			name := ev.CheckName
			if name == "" {
				name = ev.CheckID
			}
			fmt.Fprintf(&b, "  • [%s] %s: %s\n", eventLabel(ev.NewStatus), name, ev.Output)
			notifiedIDs[ev.ID] = true
			matched++
		}
		if matched == 0 {
			continue
		}
		alert.Dispatch(s.log, ch, alert.Notification{Subject: subject, Body: b.String()})
	}
	if len(notifiedIDs) > 0 {
		ids := make([]string, 0, len(notifiedIDs))
		for id := range notifiedIDs {
			ids = append(ids, id)
		}
		if err := s.store.MarkEventsNotified(ctx, ids, time.Now()); err != nil {
			s.log.Warn("ereignisse als benachrichtigt markieren", "err", err)
		}
	}
}

// cleanHostname entfernt Steuerzeichen (CR/LF, Tab …) aus einem vom Agent gemeldeten
// Hostnamen und begrenzt die Länge. Der Name landet in Mail-Betreffs, Logs und der UI –
// ein Name mit Zeilenumbruch könnte sonst Mail-Header einschleusen.
func cleanHostname(h string) string {
	h = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 {
			return -1
		}
		return r
	}, h)
	h = strings.TrimSpace(h)
	if len(h) > 253 {
		h = strings.ToValidUTF8(h[:253], "")
	}
	return h
}
