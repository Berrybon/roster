package api

import (
	"context"
	"slices"
)

// agentLockedMsg ist die Meldung, wenn der Agent eine Funktion lokal sperrt.
func agentLockedMsg(perm string) string {
	return "Auf diesem Gerät lokal gesperrt (agent.yaml: permissions." + perm + ": false)"
}

// agentLocked meldet, ob der Agent des Geräts die Funktion lokal in der agent.yaml
// gesperrt hat. Der Agent prüft selbst; das hier ist nur, damit die Oberfläche
// sofort eine klare Meldung bekommt statt auf eine Sitzung zu warten, die nie kommt.
func (s *Server) agentLocked(ctx context.Context, deviceID, perm string) bool {
	d, err := s.store.GetDevice(ctx, deviceID)
	if err != nil || d == nil {
		return false
	}
	return slices.Contains(d.AgentDisabled, perm)
}
