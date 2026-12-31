package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// --- Skripte ---

func (s *Server) handleListScripts(w http.ResponseWriter, r *http.Request) {
	scripts, err := s.store.ListScripts(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, scripts)
}

type scriptRequest struct {
	Name      string   `json:"name"`
	Shell     string   `json:"shell"`
	Platforms []string `json:"platforms"`
	Content   string   `json:"content"`
	CheckOnly bool     `json:"check_only"`
}

func (s *Server) handleCreateScript(w http.ResponseWriter, r *http.Request) {
	var req scriptRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Name == "" || (req.Shell != "powershell" && req.Shell != "shell") {
		s.writeErr(w, http.StatusBadRequest, "name und shell (powershell|shell) erforderlich")
		return
	}
	sc := &model.Script{ID: store.NewID(), Name: req.Name, Shell: req.Shell, Platforms: req.Platforms, Content: req.Content, CheckOnly: req.CheckOnly}
	if err := s.store.CreateScript(r.Context(), sc); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, sc)
}

func (s *Server) handleUpdateScript(w http.ResponseWriter, r *http.Request) {
	var req scriptRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	sc := &model.Script{ID: chi.URLParam(r, "id"), Name: req.Name, Shell: req.Shell, Platforms: req.Platforms, Content: req.Content, CheckOnly: req.CheckOnly}
	if err := s.store.UpdateScript(r.Context(), sc); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, sc)
}

func (s *Server) handleDeleteScript(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteScript(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "gelöscht"})
}

// --- Policies ---

func (s *Server) handleListPolicies(w http.ResponseWriter, r *http.Request) {
	policies, err := s.store.ListPolicies(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, policies)
}

type policyRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s *Server) handleCreatePolicy(w http.ResponseWriter, r *http.Request) {
	var req policyRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Name == "" {
		s.writeErr(w, http.StatusBadRequest, "name erforderlich")
		return
	}
	p := &model.Policy{ID: store.NewID(), Name: req.Name, Description: req.Description}
	if err := s.store.CreatePolicy(r.Context(), p); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePolicy(w http.ResponseWriter, r *http.Request) {
	var req policyRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	p := &model.Policy{ID: chi.URLParam(r, "id"), Name: req.Name, Description: req.Description}
	if err := s.store.UpdatePolicy(r.Context(), p); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, p)
}

// validateNotifications prüft und normalisiert den Bereich „Benachrichtigungen“.
func validateNotifications(n model.PolicyNotifications) (model.PolicyNotifications, error) {
	if n.SoftwareAlerts != "" && n.SoftwareAlerts != "on" && n.SoftwareAlerts != "off" {
		return n, errors.New("software_alerts muss on|off (oder leer) sein")
	}
	if n.OfflineAlerts != "" && n.OfflineAlerts != "on" && n.OfflineAlerts != "off" {
		return n, errors.New("offline_alerts muss on|off (oder leer) sein")
	}
	seen := map[string]bool{}
	kinds := []string{}
	for _, k := range n.SoftwareAlertKinds {
		k = strings.TrimSpace(k)
		if !slices.Contains(model.AllSoftwareAlertKinds, k) {
			return n, fmt.Errorf("unbekannte Änderungsart %q", k)
		}
		if !seen[k] {
			seen[k] = true
			kinds = append(kinds, k)
		}
	}
	n.SoftwareAlertKinds = kinds
	seenSec := map[string]bool{}
	secKinds := []string{}
	for _, k := range n.SecurityAlertKinds {
		k = strings.TrimSpace(k)
		if !slices.Contains(model.AllIncidentKinds, k) {
			return n, fmt.Errorf("unbekannte Vorfallsart %q", k)
		}
		if !seenSec[k] {
			seenSec[k] = true
			secKinds = append(secKinds, k)
		}
	}
	n.SecurityAlertKinds = secKinds
	ignore := []string{}
	for _, p := range n.SoftwareIgnore {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, err := path.Match(p, ""); err != nil {
			return n, fmt.Errorf("ungültiges Muster %q", p)
		}
		ignore = append(ignore, p)
	}
	n.SoftwareIgnore = ignore
	return n, nil
}

// handleSetPolicyNotifications speichert den Bereich „Benachrichtigungen“ einer Richtlinie.
func (s *Server) handleSetPolicyNotifications(w http.ResponseWriter, r *http.Request) {
	var req model.PolicyNotifications
	if !s.decodeJSON(w, r, &req) {
		return
	}
	n, err := validateNotifications(req)
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SetPolicyNotifications(r.Context(), chi.URLParam(r, "id"), n); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleDeletePolicy(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeletePolicy(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "gelöscht"})
}

type checkRequest struct {
	Name                string                    `json:"name"`
	Type                string                    `json:"type"`
	Config              map[string]any            `json:"config"`
	ScriptID            *string                   `json:"script_id"`
	Severity            string                    `json:"severity"`
	Frequency           string                    `json:"frequency"`
	RemediationScriptID *string                   `json:"remediation_script_id"`
	RemediationProxmox  *model.ProxmoxRemediation `json:"remediation_proxmox"`
}

func (s *Server) handleAddCheck(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if s.denyScripts(w, r, req.ScriptID, req.RemediationScriptID) {
		return
	}
	if req.RemediationProxmox != nil && req.RemediationProxmox.HostID != "" &&
		(s.denyOperate(w, r, "Proxmox-Behebungen") || s.denyDevice(w, r, req.RemediationProxmox.HostID)) {
		return
	}
	rp := req.RemediationProxmox
	if rp != nil && rp.HostID == "" {
		rp = nil // leeres Objekt = keine Proxmox-Remediation
	}
	c := &model.PolicyCheck{
		ID: store.NewID(), PolicyID: chi.URLParam(r, "id"),
		Name: req.Name, Type: req.Type, Config: req.Config, ScriptID: req.ScriptID, Severity: req.Severity,
		Frequency: req.Frequency, RemediationScriptID: req.RemediationScriptID, RemediationProxmox: rp,
	}
	if err := s.store.AddCheck(r.Context(), c); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if s.denyScripts(w, r, req.ScriptID, req.RemediationScriptID) {
		return
	}
	if req.RemediationProxmox != nil && req.RemediationProxmox.HostID != "" &&
		(s.denyOperate(w, r, "Proxmox-Behebungen") || s.denyDevice(w, r, req.RemediationProxmox.HostID)) {
		return
	}
	rp := req.RemediationProxmox
	if rp != nil && rp.HostID == "" {
		rp = nil
	}
	c := &model.PolicyCheck{
		ID: chi.URLParam(r, "id"), Name: req.Name, Type: req.Type, Config: req.Config,
		ScriptID: req.ScriptID, Severity: req.Severity, Frequency: req.Frequency,
		RemediationScriptID: req.RemediationScriptID, RemediationProxmox: rp,
	}
	if err := s.store.UpdateCheck(r.Context(), c); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteCheck(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteCheck(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "gelöscht"})
}

type taskRequest struct {
	Name            string  `json:"name"`
	ScriptID        *string `json:"script_id"`
	IntervalMinutes int     `json:"interval_minutes"`
	ScheduleType    string  `json:"schedule_type"`
	DailyTime       string  `json:"daily_time"`
	Weekdays        string  `json:"weekdays"`
	Frequency       string  `json:"frequency"`
	CollectFields   bool    `json:"collect_fields"`
}

func (s *Server) handleAddTask(w http.ResponseWriter, r *http.Request) {
	var req taskRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.ScriptID == nil {
		s.writeErr(w, http.StatusBadRequest, "script_id erforderlich")
		return
	}
	if s.denyScripts(w, r, req.ScriptID) {
		return
	}
	t := &model.PolicyTask{
		ID: store.NewID(), PolicyID: chi.URLParam(r, "id"),
		Name: req.Name, ScriptID: req.ScriptID, IntervalMinutes: req.IntervalMinutes,
		ScheduleType: req.ScheduleType, DailyTime: req.DailyTime, Weekdays: req.Weekdays,
		Frequency: req.Frequency, CollectFields: req.CollectFields,
	}
	if err := s.store.AddTask(r.Context(), t); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteTask(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "gelöscht"})
}

type assignRequest struct {
	TargetType string `json:"target_type"` // client | site | device
	TargetID   string `json:"target_id"`
}

func (s *Server) handleAddAssignment(w http.ResponseWriter, r *http.Request) {
	var req assignRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	switch req.TargetType {
	case "client", "site", "device":
	default:
		s.writeErr(w, http.StatusBadRequest, "target_type muss client|site|device sein")
		return
	}
	if s.denyTarget(w, r, req.TargetType, req.TargetID) {
		return
	}
	a := &model.Assignment{
		ID: store.NewID(), PolicyID: chi.URLParam(r, "id"),
		TargetType: req.TargetType, TargetID: req.TargetID,
	}
	if err := s.store.AddAssignment(r.Context(), a); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleDeleteAssignment(w http.ResponseWriter, r *http.Request) {
	if s.denyStoredTarget(w, r, "policy_assignments") {
		return
	}
	if err := s.store.DeleteAssignment(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "entfernt"})
}

// --- Ad-hoc-Ausführung ---

type runRequest struct {
	ScriptID string `json:"script_id"`
}

// handleRunScript stellt einen Ad-hoc-Skriptbefehl für ein Gerät in die Queue.
func (s *Server) handleRunScript(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	scripts, err := s.store.ListScripts(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	var found *model.Script
	for i := range scripts {
		if scripts[i].ID == req.ScriptID {
			found = &scripts[i]
			break
		}
	}
	if found == nil {
		s.writeErr(w, http.StatusBadRequest, "skript nicht gefunden")
		return
	}
	deviceID := chi.URLParam(r, "id")
	content := found.Content
	if agent, client, site, ferr := s.store.FieldMapsForDevice(r.Context(), deviceID); ferr == nil {
		content = store.SubstituteFields(content, agent, client, site)
	}
	payload := map[string]any{"shell": found.Shell, "script": content, "platforms": found.Platforms}
	id, err := s.queueCommand(r.Context(), deviceID, "run_script", found.Name, payload)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id, "status": "eingereiht"})
}

// handleScanUpdates reiht einen Ad-hoc-Update-Scan für ein Gerät ein.
func (s *Server) handleScanUpdates(w http.ResponseWriter, r *http.Request) {
	id, err := s.queueCommand(r.Context(), chi.URLParam(r, "id"), "scan_updates", "Update-Scan", nil)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id, "status": "eingereiht"})
}

type installRequest struct {
	Approved     bool   `json:"approved"`      // true = nur genehmigte Patches installieren
	SecurityOnly bool   `json:"security_only"` // true = nur Sicherheits-Updates installieren
	AptMode      string `json:"apt_mode"`      // "safe" = apt upgrade; sonst full-upgrade (Default)
	Phased       bool   `json:"phased"`        // Ubuntu: per Phasing zurückgestellte Updates mitnehmen
}

// installPayload baut Label + Payload für install_updates: genehmigte und/oder nur
// Sicherheits-Updates werden als explizite Paketliste übergeben. ok=false, wenn die
// Auswahl leer ist (dann msg als 400-Text).
func (s *Server) installPayload(r *http.Request, deviceID string, req installRequest) (label string, payload map[string]any, msg string, err error) {
	label = "Updates installieren"
	payload = map[string]any{"full": req.AptMode != "safe", "phased": req.Phased}
	var names []string
	switch {
	case req.Approved && req.SecurityOnly:
		approved, aerr := s.store.ApprovedPatches(r.Context(), deviceID)
		if aerr != nil {
			return "", nil, "", aerr
		}
		sec, serr := s.store.SecurityPatches(r.Context(), deviceID)
		if serr != nil {
			return "", nil, "", serr
		}
		isSec := map[string]bool{}
		for _, n := range sec {
			isSec[n] = true
		}
		for _, n := range approved {
			if isSec[n] {
				names = append(names, n)
			}
		}
		if len(names) == 0 {
			return "", nil, "keine genehmigten Sicherheits-Updates", nil
		}
		label = "Genehmigte Sicherheits-Updates installieren"
	case req.Approved:
		names, err = s.store.ApprovedPatches(r.Context(), deviceID)
		if err != nil {
			return "", nil, "", err
		}
		if len(names) == 0 {
			return "", nil, "keine Patches genehmigt", nil
		}
		label = "Genehmigte Updates installieren"
	case req.SecurityOnly:
		names, err = s.store.SecurityPatches(r.Context(), deviceID)
		if err != nil {
			return "", nil, "", err
		}
		if len(names) == 0 {
			return "", nil, "keine Sicherheits-Updates ausstehend", nil
		}
		label = "Sicherheits-Updates installieren"
	}
	if names != nil {
		payload["packages"] = names
	}
	return label, payload, "", nil
}

// handleInstallUpdates reiht das Installieren ausstehender Updates ein – alle oder
// (approved=true) nur die genehmigten.
func (s *Server) handleInstallUpdates(w http.ResponseWriter, r *http.Request) {
	var req installRequest
	_ = json.NewDecoder(r.Body).Decode(&req) // leerer Body = alle installieren

	deviceID := chi.URLParam(r, "id")
	// apt-Strategie: Default full-upgrade; "safe" = konservatives apt upgrade.
	label, payload, msg, err := s.installPayload(r, deviceID, req)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if msg != "" {
		s.writeErr(w, http.StatusBadRequest, msg)
		return
	}
	id, err := s.queueCommand(r.Context(), deviceID, "install_updates", label, payload)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id, "status": "eingereiht"})
}

type approvePatchRequest struct {
	Name     string `json:"name"`
	Approved bool   `json:"approved"`
}

// handleApprovePatch genehmigt einen Patch bzw. hebt die Genehmigung auf.
func (s *Server) handleApprovePatch(w http.ResponseWriter, r *http.Request) {
	var req approvePatchRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Name == "" {
		s.writeErr(w, http.StatusBadRequest, "name erforderlich")
		return
	}
	if err := s.store.ApprovePatch(r.Context(), chi.URLParam(r, "id"), req.Name, req.Approved); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleReboot reiht einen Neustart-Befehl für ein Gerät ein.
func (s *Server) handleReboot(w http.ResponseWriter, r *http.Request) {
	id, err := s.queueCommand(r.Context(), chi.URLParam(r, "id"), "reboot", "Neustart", nil)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id, "status": "eingereiht"})
}
