package api

import (
	"net/http"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

type bulkRequest struct {
	TargetType  string   `json:"target_type"` // device | devices | site | client | group | all
	TargetID    string   `json:"target_id"`
	DeviceIDs   []string `json:"device_ids"`   // nur bei devices: Auswahl aus der Geräteliste
	ScriptID    string   `json:"script_id"`    // nur bei run-script
	PackageID   string   `json:"package_id"`   // nur bei install-package
	PackageMode string   `json:"package_mode"` // nur bei install-package: install (Standard) | update
	// Nur bei install-package: fehlt Chocolatey (und kann winget nicht übernehmen), installiert
	// der Agent zuerst den Chocolatey-Client (Windows).
	InstallChoco bool `json:"install_choco"`
	// Nur bei install-updates: Auswahl wie am Einzelgerät (genehmigte / nur Sicherheit /
	// apt-Strategie). Ohne Angaben: alle Updates, apt full-upgrade (wie bisher).
	Approved     bool   `json:"approved"`
	SecurityOnly bool   `json:"security_only"`
	AptMode      string `json:"apt_mode"`
	Phased       bool   `json:"phased"`
	// Nur bei uninstall-software: exakter Programmname aus der Softwareliste, optional
	// die Version (leer = jede Version).
	SoftwareName    string `json:"software_name"`
	SoftwareVersion string `json:"software_version"`
}

// resolveBulkDevices löst die Zielgeräte auf oder schreibt eine Fehlerantwort.
// Bei einer expliziten Auswahl (devices) greift der Daten-Scope des Nutzers.
func (s *Server) resolveBulkDevices(w http.ResponseWriter, r *http.Request, req bulkRequest) ([]string, bool) {
	if req.TargetType == "devices" {
		if len(req.DeviceIDs) == 0 {
			s.writeErr(w, http.StatusBadRequest, "device_ids fehlt")
			return nil, false
		}
		sites, unrestricted := s.allowedSites(r.Context())
		if unrestricted {
			sites = nil
		}
		ids, err := s.store.ManagedDeviceIDs(r.Context(), req.DeviceIDs, sites)
		if err != nil {
			s.mapStoreErr(w, err)
			return nil, false
		}
		return ids, true
	}
	if req.TargetType != "all" && req.TargetID == "" {
		s.writeErr(w, http.StatusBadRequest, "target_id fehlt")
		return nil, false
	}
	ids, err := s.store.DevicesForTarget(r.Context(), req.TargetType, req.TargetID, time.Now().Add(-s.cfg.OfflineAfter))
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, "ungültiges Ziel")
		return nil, false
	}
	// Auch bei Standort/Kunde/Gruppe/„alle“ nur Geräte im Daten-Scope – sonst erreicht
	// ein eingeschränkter Nutzer über target_type=all die ganze Flotte.
	if ids, err = s.filterDevicesInScope(r.Context(), ids); err != nil {
		s.mapStoreErr(w, err)
		return nil, false
	}
	return ids, true
}

// handleBulkRunScript stellt ein Skript für alle Geräte eines Ziels in die Queue.
func (s *Server) handleBulkRunScript(w http.ResponseWriter, r *http.Request) {
	var req bulkRequest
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
	ids, ok := s.resolveBulkDevices(w, r, req)
	if !ok {
		return
	}
	queued := 0
	for _, dev := range ids {
		content := found.Content
		if agent, client, site, ferr := s.store.FieldMapsForDevice(r.Context(), dev); ferr == nil {
			content = store.SubstituteFields(content, agent, client, site)
		}
		payload := map[string]any{"shell": found.Shell, "script": content, "platforms": found.Platforms}
		if _, err := s.queueCommand(r.Context(), dev, "run_script", found.Name, payload); err == nil {
			queued++
		}
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": queued})
}

// handleBulkScanUpdates reiht einen Update-Scan für alle Geräte eines Ziels ein.
func (s *Server) handleBulkScanUpdates(w http.ResponseWriter, r *http.Request) {
	var req bulkRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	ids, ok := s.resolveBulkDevices(w, r, req)
	if !ok {
		return
	}
	queued := 0
	for _, dev := range ids {
		if _, err := s.queueCommand(r.Context(), dev, "scan_updates", "Update-Scan", nil); err == nil {
			queued++
		}
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": queued})
}

// handleBulkReboot reiht einen Neustart für alle Geräte eines Ziels ein – typisch
// für die Auswahl „alle mit fehlerhaftem Check ‚Neustart ausstehend‘“ in der Liste.
func (s *Server) handleBulkReboot(w http.ResponseWriter, r *http.Request) {
	var req bulkRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	ids, ok := s.resolveBulkDevices(w, r, req)
	if !ok {
		return
	}
	queued := 0
	for _, dev := range ids {
		if _, err := s.queueCommand(r.Context(), dev, "reboot", "Neustart", nil); err == nil {
			queued++
		}
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": queued})
}

// handleBulkInstallUpdates reiht das Installieren von Updates für alle Geräte eines
// Ziels ein – alle, nur genehmigte und/oder nur Sicherheits-Updates (apt-Strategie
// wählbar, Standard full-upgrade). Geräte ohne passende Updates werden übersprungen.
func (s *Server) handleBulkInstallUpdates(w http.ResponseWriter, r *http.Request) {
	var req bulkRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	ids, ok := s.resolveBulkDevices(w, r, req)
	if !ok {
		return
	}
	ireq := installRequest{Approved: req.Approved, SecurityOnly: req.SecurityOnly, AptMode: req.AptMode, Phased: req.Phased}
	queued, skipped := 0, 0
	for _, dev := range ids {
		label, payload, msg, err := s.installPayload(r, dev, ireq)
		if err != nil || msg != "" {
			skipped++
			continue
		}
		if _, err := s.queueCommand(r.Context(), dev, "install_updates", label, payload); err == nil {
			queued++
		}
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": queued, "skipped": skipped})
}
