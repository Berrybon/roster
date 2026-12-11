package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// ExpireCommands schließt überfällige Befehle ab (siehe store.ExpireCommands) und meldet
// sie den Bereichen, die auf ein Ergebnis warten: Ablauf-Läufe und IP-Sperren/Reaktionen.
// Backup-Läufe haben eine eigene Frist (deadline_at) und brauchen das nicht.
func (s *Server) ExpireCommands(ctx context.Context, now time.Time) int {
	results, err := s.store.ExpireCommands(ctx, now)
	if err != nil {
		s.log.Warn("befehle ablaufen lassen", "err", err)
	}
	if len(results) > 0 {
		s.completeFlowRuns(ctx, results)
		s.completeResponses(ctx, results)
	}
	return len(results)
}

// RunCommandExpiryLoop prüft jede Minute auf überfällige Befehle.
func (s *Server) RunCommandExpiryLoop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if n := s.ExpireCommands(ctx, now.UTC()); n > 0 {
				s.log.Info("befehle abgelaufen", "anzahl", n)
			}
		}
	}
}

// handleRetryCommand reiht einen nicht zugestellten oder unbeantworteten Befehl neu ein.
func (s *Server) handleRetryCommand(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	cmd, err := s.store.CommandByID(r.Context(), id)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if !s.deviceAllowed(r.Context(), cmd.DeviceID) {
		s.writeErr(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	if !cmd.Retryable {
		s.writeErr(w, http.StatusConflict, "dieser Befehl kann nicht erneut ausgeführt werden")
		return
	}
	deviceID, typ, label, payload, err := s.store.CommandForRetry(r.Context(), id)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	newID, err := s.queueCommand(r.Context(), deviceID, typ, label, payload)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": newID, "status": "eingereiht"})
}
