package api

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
)

// Zentrale Daten-Scope-Prüfungen. Jede Route, die eine Geräte-, Standort-, Kunden-,
// Asset- oder Befehls-ID aus Pfad, Query oder Body nimmt, prüft damit, ob der
// angemeldete Benutzer das Objekt sehen/bedienen darf. scopeDevice deckt nur
// /devices/{id}/… ab – alles andere muss hier durch.

// deviceAllowed: das Gerät existiert und liegt im Daten-Scope des Benutzers.
func (s *Server) deviceAllowed(ctx context.Context, deviceID string) bool {
	if deviceID == "" {
		return false
	}
	sites, unrestricted := s.allowedSites(ctx)
	siteID, exists, err := s.store.DeviceSiteID(ctx, deviceID)
	if err != nil || !exists {
		return false
	}
	return unrestricted || (siteID != "" && sites[siteID])
}

// siteAllowed: der Standort liegt im Daten-Scope.
func (s *Server) siteAllowed(ctx context.Context, siteID string) bool {
	sites, unrestricted := s.allowedSites(ctx)
	return unrestricted || (siteID != "" && sites[siteID])
}

// clientAllowed: der Kunde ist dem Benutzer zugeordnet bzw. alle seine Standorte
// liegen im Scope. Ein Nutzer mit nur einem Standort eines Kunden darf nichts
// kundenweit ändern oder einsehen.
func (s *Server) clientAllowed(ctx context.Context, clientID string) bool {
	sites, unrestricted := s.allowedSites(ctx)
	if unrestricted {
		return true
	}
	if clientID == "" {
		return false
	}
	ids, err := s.store.ClientSiteIDs(ctx, clientID)
	if err != nil || len(ids) == 0 {
		if u := userFrom(ctx); u != nil && err == nil {
			clients, _, serr := s.store.GetUserScope(ctx, u.ID)
			for _, c := range clients {
				if serr == nil && c == clientID {
					return true
				}
			}
		}
		return false
	}
	for _, id := range ids {
		if !sites[id] {
			return false
		}
	}
	return true
}

// targetAllowed prüft ein Ziel der Form target_type/target_id (client|site|device).
// Unbekannte Typen und „all“ sind nur ohne Scope-Beschränkung erlaubt.
func (s *Server) targetAllowed(ctx context.Context, targetType, targetID string) bool {
	switch targetType {
	case "device":
		return s.deviceAllowed(ctx, targetID)
	case "site":
		return s.siteAllowed(ctx, targetID)
	case "client":
		return s.clientAllowed(ctx, targetID)
	}
	_, unrestricted := s.allowedSites(ctx)
	return unrestricted
}

// denyDevice schreibt 403 und liefert true, wenn das Gerät außerhalb des Scopes liegt.
func (s *Server) denyDevice(w http.ResponseWriter, r *http.Request, deviceID string) bool {
	if s.deviceAllowed(r.Context(), deviceID) {
		return false
	}
	s.writeErr(w, http.StatusForbidden, "Gerät außerhalb Ihres Bereichs")
	return true
}

func (s *Server) denySite(w http.ResponseWriter, r *http.Request, siteID string) bool {
	if s.siteAllowed(r.Context(), siteID) {
		return false
	}
	s.writeErr(w, http.StatusForbidden, "Standort außerhalb Ihres Bereichs")
	return true
}

func (s *Server) denyTarget(w http.ResponseWriter, r *http.Request, targetType, targetID string) bool {
	if s.targetAllowed(r.Context(), targetType, targetID) {
		return false
	}
	s.writeErr(w, http.StatusForbidden, "Ziel außerhalb Ihres Bereichs")
	return true
}

// denyAsset prüft den Standort eines Netzwerk-Assets.
func (s *Server) denyAsset(w http.ResponseWriter, r *http.Request, assetID string) bool {
	siteID, exists, err := s.store.NetworkAssetSiteID(r.Context(), assetID)
	if err == nil && exists && s.siteAllowed(r.Context(), siteID) {
		return false
	}
	if err == nil && !exists {
		s.writeErr(w, http.StatusNotFound, "nicht gefunden")
		return true
	}
	s.writeErr(w, http.StatusForbidden, "Standort außerhalb Ihres Bereichs")
	return true
}

// denyNonAdmin: nur Admins (z. B. für Scans/Abfragen, die der Server selbst ausführt –
// er steht im internen Netz und gehört keinem Standort).
func (s *Server) denyNonAdmin(w http.ResponseWriter, r *http.Request) bool {
	if u := userFrom(r.Context()); u != nil && u.Role == model.RoleAdmin {
		return false
	}
	s.writeErr(w, http.StatusForbidden, "nur für Admins")
	return true
}

// denyScripts: wer in einer Richtlinie ein Bibliotheksskript einplant (Aufgabe,
// Skript-Check, Behebung, Backup, Folgeaktion, Aktive Reaktion), führt es damit auf
// Geräten aus – dafür reicht das Richtlinien-Recht allein nicht, es braucht auch
// „Geräte bedienen“ (wie die Ad-hoc-Ausführung).
func (s *Server) denyScripts(w http.ResponseWriter, r *http.Request, scriptIDs ...*string) bool {
	for _, id := range scriptIDs {
		if id != nil && *id != "" {
			return s.denyOperate(w, r, "Skripte in Richtlinien")
		}
	}
	return false
}

// denyOperate verlangt das Recht „Geräte bedienen“ (what nennt den Grund).
func (s *Server) denyOperate(w http.ResponseWriter, r *http.Request, what string) bool {
	if u := userFrom(r.Context()); u != nil && model.HasPermission(u.Permissions, model.PermDevicesOperate) {
		return false
	}
	s.writeErr(w, http.StatusForbidden, what+" erfordern zusätzlich das Recht „Geräte bedienen“")
	return true
}

// denyDeviceRef prüft eine optionale Geräte-Referenz (nil/leer = keine).
func (s *Server) denyDeviceRef(w http.ResponseWriter, r *http.Request, ids ...*string) bool {
	for _, id := range ids {
		if id != nil && *id != "" && s.denyDevice(w, r, *id) {
			return true
		}
	}
	return false
}

// filterDevicesInScope entfernt Geräte außerhalb des Daten-Scopes.
func (s *Server) filterDevicesInScope(ctx context.Context, ids []string) ([]string, error) {
	sites, unrestricted := s.allowedSites(ctx)
	if unrestricted || len(ids) == 0 {
		return ids, nil
	}
	siteOf, err := s.store.DeviceSiteIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := ids[:0:0]
	for _, id := range ids {
		if sid, ok := siteOf[id]; ok && sid != "" && sites[sid] {
			out = append(out, id)
		}
	}
	return out, nil
}

// denyStoredTarget prüft das Ziel eines gespeicherten Eintrags ({id} im Pfad) vor dem Löschen.
func (s *Server) denyStoredTarget(w http.ResponseWriter, r *http.Request, table string) bool {
	tt, tid, err := s.store.TargetOf(r.Context(), table, chi.URLParam(r, "id"))
	if err != nil {
		s.mapStoreErr(w, err)
		return true
	}
	return s.denyTarget(w, r, tt, tid)
}
