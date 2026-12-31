package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// Software-Verteilung: ein Katalog verteilbarer Pakete (Kennung je Paketmanager)
// plus eine Bulk-Aktion, die die Installation auf allen Geräten eines Ziels einreiht.

func (s *Server) handleListPackages(w http.ResponseWriter, r *http.Request) {
	pkgs, err := s.store.ListDeployPackages(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if pkgs == nil {
		pkgs = []model.DeployPackage{}
	}
	s.writeJSON(w, http.StatusOK, pkgs)
}

func (s *Server) handleCreatePackage(w http.ResponseWriter, r *http.Request) {
	var p model.DeployPackage
	if !s.decodeJSON(w, r, &p) {
		return
	}
	if p.Name == "" {
		s.writeErr(w, http.StatusBadRequest, "Name fehlt")
		return
	}
	p.ID = store.NewID()
	if err := s.store.CreateDeployPackage(r.Context(), &p); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePackage(w http.ResponseWriter, r *http.Request) {
	var p model.DeployPackage
	if !s.decodeJSON(w, r, &p) {
		return
	}
	p.ID = chi.URLParam(r, "id")
	if err := s.store.UpdateDeployPackage(r.Context(), &p); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePackage(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteDeployPackage(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleBulkInstallPackage reiht die Installation eines Katalog-Pakets für alle
// Geräte eines Ziels ein.
func (s *Server) handleBulkInstallPackage(w http.ResponseWriter, r *http.Request) {
	var req bulkRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	pkg, err := s.store.GetDeployPackage(r.Context(), req.PackageID)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	ids, ok := s.resolveBulkDevices(w, r, req)
	if !ok {
		return
	}
	payload := map[string]any{
		"winget": pkg.Winget, "choco": pkg.Choco, "apt": pkg.Apt, "dnf": pkg.Dnf, "brew": pkg.Brew, "pacman": pkg.Pacman, "apk": pkg.Apk,
	}
	if req.InstallChoco && pkg.Choco != "" {
		payload["install_choco"] = true
	}
	label := "Installieren: " + pkg.Name
	switch req.PackageMode {
	case "", "install":
		payload["mode"] = "install"
	case "update":
		payload["mode"] = "update"
		label = "Aktualisieren: " + pkg.Name
	default:
		s.writeErr(w, http.StatusBadRequest, "package_mode: install oder update")
		return
	}
	queued := 0
	for _, dev := range ids {
		if _, err := s.queueCommand(r.Context(), dev, "install_package", label, payload); err == nil {
			queued++
		}
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": queued})
}

// handlePackageLookup sucht auf einem Gerät die Paketkennungen zu einem Programm aus
// seiner Softwareliste (Windows: winget/Chocolatey) – für „Als Paket übernehmen“.
// POST /devices/{id}/package-lookup {"name": "…"} → {"command_id": "…"}; das Ergebnis
// (JSON-Liste der Treffer) steht in der Ausgabe des Befehls.
func (s *Server) handlePackageLookup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 200 {
		s.writeErr(w, http.StatusBadRequest, "Programmname fehlt")
		return
	}
	id := chi.URLParam(r, "id")
	if _, err := s.store.GetDevice(r.Context(), id); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	cid, err := s.queueCommand(r.Context(), id, "package_lookup", "Paketkennung suchen: "+req.Name, map[string]any{"name": req.Name})
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusAccepted, map[string]string{"command_id": cid})
}

// uninstallPayload prüft Name/Version eines zu entfernenden Programms.
func uninstallPayload(name, version string) (map[string]any, string, bool) {
	name, version = strings.TrimSpace(name), strings.TrimSpace(version)
	if name == "" || len(name) > 300 || len(version) > 100 {
		return nil, "", false
	}
	label := "Deinstallieren: " + name
	if version != "" {
		label += " " + version
	}
	return map[string]any{"name": name, "version": version}, label, true
}

// handleUninstallSoftware reiht die stille Deinstallation eines Programms aus der
// Softwareliste eines Geräts ein. POST /devices/{id}/uninstall-software {"name","version"}
func (s *Server) handleUninstallSoftware(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	payload, label, ok := uninstallPayload(req.Name, req.Version)
	if !ok {
		s.writeErr(w, http.StatusBadRequest, "Programmname fehlt oder ist zu lang")
		return
	}
	id, err := s.queueCommand(r.Context(), chi.URLParam(r, "id"), "uninstall_software", label, payload)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id, "status": "eingereiht"})
}

// handleBulkUninstallSoftware reiht die Deinstallation eines Programms (exakter Name)
// für alle Geräte eines Ziels ein; Geräte ohne das Programm melden „nicht installiert“.
func (s *Server) handleBulkUninstallSoftware(w http.ResponseWriter, r *http.Request) {
	var req bulkRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	payload, label, ok := uninstallPayload(req.SoftwareName, req.SoftwareVersion)
	if !ok {
		s.writeErr(w, http.StatusBadRequest, "software_name fehlt oder ist zu lang")
		return
	}
	ids, ok := s.resolveBulkDevices(w, r, req)
	if !ok {
		return
	}
	queued := 0
	for _, dev := range ids {
		if _, err := s.queueCommand(r.Context(), dev, "uninstall_software", label, payload); err == nil {
			queued++
		}
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": queued})
}
