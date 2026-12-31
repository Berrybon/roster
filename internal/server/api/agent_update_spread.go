package api

import (
	"hash/fnv"
	"time"
)

// offeredAgentVersion liefert die Agent-Version, die ein Gerät beim Checkin angeboten
// bekommt. Nach einem Server-Update bekäme sonst jeder Agent beim nächsten Checkin
// gleichzeitig die neue Version: alle laden das Binary, starten neu und melden sich
// sofort mit vollem Inventar – der Schub legte die Datenbank kurz lahm (Zeitüberschreitungen,
// SQLITE_BUSY). Deshalb bekommt jedes Gerät innerhalb von AgentUpdateSpread einen festen,
// aus seiner ID abgeleiteten Zeitpunkt; bis dahin wird ihm seine eigene Version gemeldet,
// sodass es nicht aktualisiert (current = die im Checkin gemeldete, also aktuelle
// Version – nie den evtl. veralteten DB-Stand, sonst installierte ein frisch
// aktualisierter Agent erneut). Wirkt serverseitig, also auch für bereits verteilte Agents.
// Ein gezielter Update-Befehl (update_agent) ist davon nicht betroffen.
func (s *Server) offeredAgentVersion(deviceID, current string, now time.Time) string {
	spread := s.cfg.AgentUpdateSpread
	if spread <= 0 || current == "" || current == s.version {
		return s.version
	}
	if now.Sub(s.startedAt) >= updateSlot(deviceID, spread) {
		return s.version
	}
	return current
}

// updateSlot ist der feste Versatz eines Geräts innerhalb des Verteilzeitraums.
func updateSlot(deviceID string, spread time.Duration) time.Duration {
	h := fnv.New64a()
	_, _ = h.Write([]byte(deviceID))
	return time.Duration(h.Sum64() % uint64(spread))
}
