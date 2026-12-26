package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// agentUpdatePayload nennt die Zielversion; der Agent lädt das Binary wie beim
// automatischen Update vom Server und meldet einen Fehler als Befehlsergebnis.
func (s *Server) agentUpdatePayload() map[string]any {
	return map[string]any{"version": s.version}
}

// handleUpdateAgent reiht ein sofortiges Agent-Update für ein Gerät ein (auch wenn das
// automatische Update in der agent.yaml abgeschaltet ist).
func (s *Server) handleUpdateAgent(w http.ResponseWriter, r *http.Request) {
	id, err := s.queueCommand(r.Context(), chi.URLParam(r, "id"), "update_agent", "Agent aktualisieren", s.agentUpdatePayload())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id, "status": "eingereiht"})
}

// handleBulkUpdateAgent reiht das Agent-Update für alle Geräte eines Ziels ein; aktuelle
// Agents melden „bereits aktuell“.
func (s *Server) handleBulkUpdateAgent(w http.ResponseWriter, r *http.Request) {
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
		if _, err := s.queueCommand(r.Context(), dev, "update_agent", "Agent aktualisieren", s.agentUpdatePayload()); err == nil {
			queued++
		}
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": queued})
}

// handleTokenDevices listet die Geräte, die sich mit einem Enrollment-Token registriert
// haben – das Fenster „Computer hinzufügen“ zeigt damit, dass der Agent verbunden ist.
func (s *Server) handleTokenDevices(w http.ResponseWriter, r *http.Request) {
	devs, err := s.store.DevicesByEnrollToken(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, devs)
}
