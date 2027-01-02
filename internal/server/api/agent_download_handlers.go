package api

import (
	"bytes"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/agentdist"
	"github.com/boonkerz/roster/internal/server/traydist"
	"github.com/boonkerz/roster/internal/server/viewerdist"
)

// handleAgentList liefert die verfügbaren Agent-Plattformen (für den "Neuer Computer"-Dialog).
func (s *Server) handleAgentList(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]any{"platforms": agentdist.Available()})
}

// handleAgentDownload streamt das Agent-Binary einer Plattform.
// Öffentlich erreichbar, damit Install-Skripte auf frischen Maschinen es ohne Login laden können.
func (s *Server) handleAgentDownload(w http.ResponseWriter, r *http.Request) {
	platform := chi.URLParam(r, "platform")
	data, filename, ok := agentdist.Read(platform)
	if !ok {
		s.writeErr(w, http.StatusNotFound, "agent für plattform nicht verfügbar: "+platform)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	// Signatur für das Selbst-Update (signierte Builds): der Agent prüft sie mit seinem
	// eingebauten bzw. lokal hinterlegten Schlüssel.
	if ver, sig, ok := agentdist.Signature(platform); ok {
		w.Header().Set("X-Roster-Agent-Version", ver)
		w.Header().Set("X-Roster-Agent-Signature", sig)
	}
	http.ServeContent(w, r, filename, time.Time{}, bytes.NewReader(data))
}

// handleViewerList liefert die eingebetteten Viewer-Pakete (Plattform, Dateiname,
// Größe) für die Download-Übersicht in den Einstellungen.
func (s *Server) handleViewerList(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]any{"platforms": viewerdist.List(), "version": s.version})
}

// handleViewerDownload streamt das native Fernsteuerungs-Viewer-Binary (roster-viewer)
// einer Plattform. Enthält keine Geheimnisse (die Berechtigung steckt im pro-Sitzung
// erzeugten Startcode), daher wie der Agent öffentlich ladbar.
func (s *Server) handleViewerDownload(w http.ResponseWriter, r *http.Request) {
	platform := chi.URLParam(r, "platform")
	data, filename, ok := viewerdist.Read(platform)
	if !ok {
		s.writeErr(w, http.StatusNotFound, "viewer für plattform nicht verfügbar: "+platform)
		return
	}
	serveEmbedded(w, r, data, filename)
}

// handleTrayList liefert die eingebetteten Pakete der Taskleisten-App (roster-tray)
// für die Download-Übersicht in den Einstellungen.
func (s *Server) handleTrayList(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]any{"platforms": traydist.List(), "version": s.version})
}

// handleTrayDownload streamt die Taskleisten-App einer Plattform. Wie der Viewer
// öffentlich: das Binary enthält keine Geheimnisse, Zugangsdaten legt der Nutzer
// erst beim Anmelden in der App an.
func (s *Server) handleTrayDownload(w http.ResponseWriter, r *http.Request) {
	platform := chi.URLParam(r, "platform")
	data, filename, ok := traydist.Read(platform)
	if !ok {
		s.writeErr(w, http.StatusNotFound, "taskleisten-app für plattform nicht verfügbar: "+platform)
		return
	}
	serveEmbedded(w, r, data, filename)
}

// serveEmbedded liefert ein eingebettetes Paket als Datei-Download aus.
func serveEmbedded(w http.ResponseWriter, r *http.Request, data []byte, filename string) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	http.ServeContent(w, r, filename, time.Time{}, bytes.NewReader(data))
}
