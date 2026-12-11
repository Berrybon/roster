package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxDevice
)

const sessionCookie = "roster_session"

// requireUser verlangt eine gültige Session (Cookie) ODER ein gültiges User-API-Token
// (Authorization: Bearer …, für native Clients/Mobile-App) und legt den Benutzer in den
// Kontext. Das Cookie hat Vorrang; native WS-Clients können den Header setzen, sodass
// mit diesem einen Zugang auch Terminal-/Remote-WebSockets erreichbar sind.
func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var user *model.User
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			user, err = s.store.UserBySession(r.Context(), auth.HashToken(c.Value))
			if err != nil {
				s.writeErr(w, http.StatusUnauthorized, "session ungültig oder abgelaufen")
				return
			}
			if !s.sameSiteRequest(r) {
				s.writeErr(w, http.StatusForbidden, "anfrage von fremder herkunft abgewiesen")
				return
			}
		} else if tok := bearerToken(r); tok != "" {
			user, err = s.store.UserByAPIToken(r.Context(), auth.HashToken(tok))
			if err != nil {
				s.writeErr(w, http.StatusUnauthorized, "api-token ungültig oder widerrufen")
				return
			}
		} else {
			s.writeErr(w, http.StatusUnauthorized, "nicht angemeldet")
			return
		}
		// Effektive Rechte berechnen (Admin = alle; sonst Custom-Rolle oder Default).
		var customPerms []string
		if user.Role != model.RoleAdmin && user.CustomRoleID != "" {
			var perr error
			if customPerms, perr = s.store.CustomRolePermissions(r.Context(), user.CustomRoleID); perr != nil || customPerms == nil {
				// Fehler beim Laden der Custom-Rolle: keine Rechte statt Rückfall auf die
				// (ggf. weitergehende) eingebaute Rolle.
				customPerms = []string{}
			}
		}
		user.Permissions = model.EffectivePermissions(user, customPerms)
		ctx := context.WithValue(r.Context(), ctxUser, user)
		ctx = store.WithActor(ctx, user.Username) // Befehle merken sich ihren Auslöser
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireEnrolled blockiert (bei 2FA-Pflicht) alle Funktionen außer der 2FA-Einrichtung,
// solange der Benutzer noch keinen zweiten Faktor aktiviert hat.
func (s *Server) requireEnrolled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r.Context())
		if u == nil || (!u.TOTPEnabled && s.needs2FA(r.Context(), u)) {
			s.writeErr(w, http.StatusForbidden, "zwei-faktor-einrichtung erforderlich")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireAdmin verlangt zusätzlich die Rolle admin (nach requireUser).
func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := userFrom(r.Context()); u == nil || u.Role != model.RoleAdmin {
			s.writeErr(w, http.StatusForbidden, "adminrechte erforderlich")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireTech erlaubt Geräte-Bedienung für Techniker und Admins (nach requireUser).
func (s *Server) requireTech(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := userFrom(r.Context()); u == nil || !u.Role.CanOperate() {
			s.writeErr(w, http.StatusForbidden, "bedienrechte (Techniker/Admin) erforderlich")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requirePerm verlangt ein bestimmtes Recht aus den effektiven Rechten des Benutzers
// (nach requireUser). Admins haben implizit alle Rechte.
func (s *Server) requirePerm(perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := userFrom(r.Context())
			if u == nil || !model.HasPermission(u.Permissions, perm) {
				s.writeErr(w, http.StatusForbidden, "keine Berechtigung für diesen Bereich")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requirePermAny verlangt mindestens eines der genannten Rechte (nach requireUser).
func (s *Server) requirePermAny(perms ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := userFrom(r.Context())
			if u != nil {
				for _, p := range perms {
					if model.HasPermission(u.Permissions, p) {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			s.writeErr(w, http.StatusForbidden, "keine Berechtigung für diesen Bereich")
		})
	}
}

// requireAgent verlangt ein gültiges, nicht widerrufenes Agent-Token.
func (s *Server) requireAgent(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			s.writeErr(w, http.StatusUnauthorized, "agent-token fehlt")
			return
		}
		device, err := s.store.DeviceByTokenHash(r.Context(), auth.HashToken(token))
		if err != nil || device.Revoked {
			s.writeErr(w, http.StatusUnauthorized, "agent-token ungültig oder widerrufen")
			return
		}
		ctx := context.WithValue(r.Context(), ctxDevice, device)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// allowedSites liefert den Daten-Scope des angemeldeten Benutzers: sites=nil &
// unrestricted=true bedeutet „alle sichtbar" (Admin oder ohne Scope-Einträge).
func (s *Server) allowedSites(ctx context.Context) (sites map[string]bool, unrestricted bool) {
	u := userFrom(ctx)
	if u == nil || u.Role == model.RoleAdmin {
		return nil, true // Admins sehen alles
	}
	m, unrestr, err := s.store.AllowedSites(ctx, u.ID)
	if err != nil {
		return map[string]bool{}, false // im Zweifel nichts (fail-closed)
	}
	return m, unrestr
}

// scopeDevice erzwingt den Daten-Scope für alle /devices/{id}/…-Routen: ein Benutzer
// mit eingeschränktem Scope darf nur Geräte in seinen Standorten sehen/bedienen. Nicht-
// Geräte-Routen (anderes {id}) sind über den Pfad-Präfix ausgenommen.
func (s *Server) scopeDevice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/devices/") {
			if deviceID := chi.URLParam(r, "id"); deviceID != "" {
				if sites, unrestricted := s.allowedSites(r.Context()); !unrestricted {
					siteID, exists, _ := s.store.DeviceSiteID(r.Context(), deviceID)
					if !exists || siteID == "" || !sites[siteID] {
						s.writeErr(w, http.StatusForbidden, "Gerät außerhalb Ihres Bereichs")
						return
					}
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if after, ok := strings.CutPrefix(h, "Bearer "); ok {
		return strings.TrimSpace(after)
	}
	return ""
}

func userFrom(ctx context.Context) *model.User {
	u, _ := ctx.Value(ctxUser).(*model.User)
	return u
}

func deviceFrom(ctx context.Context) *model.Device {
	d, _ := ctx.Value(ctxDevice).(*model.Device)
	return d
}
