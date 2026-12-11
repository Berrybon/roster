package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// Geräte-Merkliste (To-dos): gemeinsame Einträge je Gerät mit Notiz und optionaler
// Fälligkeit. Lesen mit page.devices, Anlegen/Abhaken/Löschen mit devices.operate.

type todoRequest struct {
	Note    string `json:"note"`
	DueDate string `json:"due_date"`
	Done    *bool  `json:"done"`
}

func validTodo(w http.ResponseWriter, req *todoRequest, s *Server) bool {
	req.Note = strings.TrimSpace(req.Note)
	if req.Note == "" {
		s.writeErr(w, http.StatusBadRequest, "Notiz fehlt")
		return false
	}
	if len(req.Note) > 4000 {
		s.writeErr(w, http.StatusBadRequest, "Notiz zu lang (max. 4000 Zeichen)")
		return false
	}
	if req.DueDate != "" {
		if _, err := time.Parse("2006-01-02", req.DueDate); err != nil {
			s.writeErr(w, http.StatusBadRequest, "Fälligkeit als JJJJ-MM-TT angeben")
			return false
		}
	}
	return true
}

func userName(r *http.Request) string {
	if u := userFrom(r.Context()); u != nil {
		return u.Username
	}
	return ""
}

// handleListTodos: GET /todos?open=1 – alle To-dos im Daten-Scope.
func (s *Server) handleListTodos(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListTodos(r.Context(), store.TodoFilter{OpenOnly: r.URL.Query().Get("open") == "1", Allowed: s.scopeFilter(r)})
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, list)
}

// handleDeviceTodos: GET /devices/{id}/todos (Scope über scopeDevice).
func (s *Server) handleDeviceTodos(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListTodos(r.Context(), store.TodoFilter{DeviceID: chi.URLParam(r, "id")})
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, list)
}

// handleCreateTodo: POST /devices/{id}/todos.
func (s *Server) handleCreateTodo(w http.ResponseWriter, r *http.Request) {
	var req todoRequest
	if !s.decodeJSON(w, r, &req) || !validTodo(w, &req, s) {
		return
	}
	id := chi.URLParam(r, "id")
	if _, err := s.store.GetDevice(r.Context(), id); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	t := &model.DeviceTodo{DeviceID: id, Note: req.Note, DueDate: req.DueDate, CreatedBy: userName(r)}
	if err := s.store.CreateTodo(r.Context(), t); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, t)
}

// todoInScope lädt einen Eintrag; außerhalb des Daten-Scopes wie nicht vorhanden (404).
func (s *Server) todoInScope(w http.ResponseWriter, r *http.Request) (model.DeviceTodo, bool) {
	t, err := s.store.GetTodo(r.Context(), chi.URLParam(r, "id"))
	if err == nil && !s.deviceAllowed(r.Context(), t.DeviceID) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.mapStoreErr(w, err)
		return t, false
	}
	return t, true
}

// handleUpdateTodo: PATCH /todos/{id} – Notiz/Fälligkeit ändern und/oder abhaken.
func (s *Server) handleUpdateTodo(w http.ResponseWriter, r *http.Request) {
	t, ok := s.todoInScope(w, r)
	if !ok {
		return
	}
	var req todoRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Note != "" || req.DueDate != "" || req.Done == nil {
		if req.Note == "" {
			req.Note = t.Note
		}
		if !validTodo(w, &req, s) {
			return
		}
		if err := s.store.UpdateTodo(r.Context(), t.ID, req.Note, req.DueDate); err != nil {
			s.mapStoreErr(w, err)
			return
		}
	}
	if req.Done != nil {
		if err := s.store.SetTodoDone(r.Context(), t.ID, *req.Done, userName(r)); err != nil {
			s.mapStoreErr(w, err)
			return
		}
	}
	t, err := s.store.GetTodo(r.Context(), t.ID)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, t)
}

// handleDeleteTodo: DELETE /todos/{id}.
func (s *Server) handleDeleteTodo(w http.ResponseWriter, r *http.Request) {
	t, ok := s.todoInScope(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteTodo(r.Context(), t.ID); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
