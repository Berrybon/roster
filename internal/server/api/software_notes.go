package api

import (
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/store"
)

const maxSoftwareNote = 2000 // Zeichen

type softwareNoteRequest struct {
	Name string `json:"name"`
	Note string `json:"note"`
}

func (s *Server) decodeSoftwareNote(w http.ResponseWriter, r *http.Request) (softwareNoteRequest, bool) {
	var req softwareNoteRequest
	if !s.decodeJSON(w, r, &req) {
		return req, false
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		s.writeErr(w, http.StatusBadRequest, "name fehlt")
		return req, false
	}
	if utf8.RuneCountInString(req.Note) > maxSoftwareNote {
		s.writeErr(w, http.StatusBadRequest, "Notiz zu lang (max. 2000 Zeichen)")
		return req, false
	}
	return req, true
}

func noteAuthor(r *http.Request) string {
	if u := userFrom(r.Context()); u != nil {
		return u.Username
	}
	return ""
}

// handleFleetSoftwareNotes liefert alle Flotten-Notizen (GET /software/notes), sortiert nach Name.
func (s *Server) handleFleetSoftwareNotes(w http.ResponseWriter, r *http.Request) {
	m, err := s.store.FleetSoftwareNotes(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	out := make([]store.SoftwareNote, 0, len(m))
	for _, n := range m {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	s.writeJSON(w, http.StatusOK, out)
}

// handleSetFleetSoftwareNote setzt die Flotten-Notiz eines Programms (PUT /software/notes).
// Sie gilt für alle Geräte – daher nur für Benutzer ohne Bereichs-Einschränkung.
func (s *Server) handleSetFleetSoftwareNote(w http.ResponseWriter, r *http.Request) {
	if _, unrestricted := s.allowedSites(r.Context()); !unrestricted {
		s.writeErr(w, http.StatusForbidden, "Notizen für alle Geräte nur ohne Bereichs-Einschränkung")
		return
	}
	req, ok := s.decodeSoftwareNote(w, r)
	if !ok {
		return
	}
	if err := s.store.SetSoftwareNote(r.Context(), "", req.Name, req.Note, noteAuthor(r)); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleDeviceSoftwareNotes liefert Flotten- und Geräte-Notizen (GET /devices/{id}/software-notes).
func (s *Server) handleDeviceSoftwareNotes(w http.ResponseWriter, r *http.Request) {
	notes, err := s.store.DeviceSoftwareNotes(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, notes)
}

// handleSetDeviceSoftwareNote setzt die Notiz eines Programms auf einem Gerät
// (PUT /devices/{id}/software-notes); leere Notiz löscht sie.
func (s *Server) handleSetDeviceSoftwareNote(w http.ResponseWriter, r *http.Request) {
	req, ok := s.decodeSoftwareNote(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if _, exists, err := s.store.DeviceSiteID(r.Context(), id); err != nil || !exists {
		s.writeErr(w, http.StatusNotFound, "Gerät nicht gefunden")
		return
	}
	if err := s.store.SetSoftwareNote(r.Context(), id, req.Name, req.Note, noteAuthor(r)); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
