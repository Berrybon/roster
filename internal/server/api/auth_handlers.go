package api

import (
	"net/http"
	"time"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
)

const sessionTTL = 12 * time.Hour

// dummyPasswordHash wird für unbekannte Nutzernamen geprüft (gleiche Rechenzeit).
var dummyPasswordHash = func() string { h, _ := auth.HashPassword("roster-dummy"); return h }()

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// handleLogin prüft die Anmeldedaten – lokal oder, wenn eingerichtet, gegen den
// Verzeichnisdienst – und setzt ein Session-Cookie (bzw. verlangt den 2. Faktor).
// Lokale Konten werden immer lokal geprüft, nie gegen das Verzeichnis.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if s.tooMany(w, s.loginKeys(r, req.Username)...) || s.userBlocked(w, req.Username) {
		return
	}
	user, err := s.store.GetUserByUsername(r.Context(), req.Username)
	if err != nil || user.AuthSource == model.AuthLDAP {
		if s.ldapLogin(w, r, req) {
			return
		}
	}
	if !s.acquirePasswordSlot(w) {
		return
	}
	if err != nil {
		// Unbekannter Nutzer: trotzdem eine Prüfung rechnen, damit die Antwortzeit
		// keine Nutzernamen verrät.
		_, _ = auth.VerifyPassword(req.Password, dummyPasswordHash)
		s.releasePasswordSlot()
		s.failLogin(r, req.Username)
		s.logAudit(r, "", req.Username, "Anmeldung fehlgeschlagen", http.StatusUnauthorized)
		s.writeErr(w, http.StatusUnauthorized, "ungültige anmeldedaten")
		return
	}
	ok := false
	if user.AuthSource == model.AuthLocal {
		ok, err = auth.VerifyPassword(req.Password, user.PasswordHash)
	} else {
		// Externes Konto bei abgeschalteter Quelle: kein lokales Passwort.
		_, _ = auth.VerifyPassword(req.Password, dummyPasswordHash)
	}
	s.releasePasswordSlot()
	if err != nil || !ok {
		s.failLogin(r, req.Username)
		s.logAudit(r, user.ID, req.Username, "Anmeldung fehlgeschlagen", http.StatusUnauthorized)
		s.writeErr(w, http.StatusUnauthorized, "ungültige anmeldedaten")
		return
	}
	s.resetLogin(r, req.Username)
	// Hat der Benutzer 2FA aktiv, zuerst den zweiten Faktor verlangen (keine Session).
	// Sonst Session ausstellen; ist 2FA Pflicht und noch nicht eingerichtet, erzwingt das
	// Frontend die Einrichtung (Backend beschränkt die Session via requireEnrolled).
	s.continueLogin(w, r, user)
}

// startSession stellt die Session aus und antwortet mit dem Benutzer.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user *model.User) {
	if err := s.issueSession(w, r, user); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	user.Require2FA = s.needs2FA(r.Context(), user)
	// Effektive Rechte für die direkte Login-Antwort berechnen (kein requireUser davor).
	var customPerms []string
	if user.Role != model.RoleAdmin && user.CustomRoleID != "" {
		var perr error
		if customPerms, perr = s.store.CustomRolePermissions(r.Context(), user.CustomRoleID); perr != nil || customPerms == nil {
			customPerms = []string{} // fail closed wie requireUser
		}
	}
	user.Permissions = model.EffectivePermissions(user, customPerms)
	s.writeJSON(w, http.StatusOK, user)
}

// issueSession erstellt Session-Datensatz und -Cookie.
func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, user *model.User) error {
	token := auth.GenerateToken()
	expires := time.Now().Add(sessionTTL)
	if err := s.store.CreateSession(r.Context(), auth.HashToken(token), user.ID, expires); err != nil {
		return err
	}
	_ = s.store.UpdateLastLogin(r.Context(), user.ID, time.Now().UTC())
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	action := "Anmeldung"
	switch user.AuthSource {
	case model.AuthLDAP:
		action = "Anmeldung (Verzeichnis)"
	case model.AuthOIDC:
		action = "Anmeldung (SSO)"
	}
	s.logAudit(r, user.ID, user.Username, action, http.StatusOK)
	return nil
}

// handleLogout löscht die Session serverseitig und das Cookie clientseitig.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		_ = s.store.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "abgemeldet"})
}

// handleMe gibt den angemeldeten Benutzer zurück (inkl. 2FA-Pflicht-Hinweis).
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := *userFrom(r.Context())
	u.Require2FA = s.needs2FA(r.Context(), &u)
	s.writeJSON(w, http.StatusOK, &u)
}

type setThemeRequest struct {
	Theme string `json:"theme"`
}

// handleSetTheme speichert die Theme-Präferenz des angemeldeten Benutzers.
func (s *Server) handleSetTheme(w http.ResponseWriter, r *http.Request) {
	var req setThemeRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Theme != "light" && req.Theme != "dark" {
		s.writeErr(w, http.StatusBadRequest, "theme muss 'light' oder 'dark' sein")
		return
	}
	if err := s.store.UpdateUserTheme(r.Context(), userFrom(r.Context()).ID, req.Theme); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"theme": req.Theme})
}

type changePasswordRequest struct {
	Current string `json:"current_password"`
	New     string `json:"new_password"`
}

// handleChangePassword ändert das Passwort des angemeldeten Benutzers nach
// Bestätigung des aktuellen Passworts (nur lokale Konten).
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	var req changePasswordRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if u.AuthSource != model.AuthLocal {
		s.writeErr(w, http.StatusBadRequest, "Passwort kann nur bei lokalen Konten geändert werden")
		return
	}
	if len(req.New) < 8 {
		s.writeErr(w, http.StatusBadRequest, "das neue Passwort muss mindestens 8 Zeichen haben")
		return
	}
	ok, err := auth.VerifyPassword(req.Current, u.PasswordHash)
	if err != nil || !ok {
		s.writeErr(w, http.StatusUnauthorized, "das aktuelle Passwort ist falsch")
		return
	}
	hash, err := auth.HashPassword(req.New)
	if err != nil {
		s.writeErr(w, http.StatusInternalServerError, "passwort konnte nicht verarbeitet werden")
		return
	}
	if err := s.store.SetUserPassword(r.Context(), u.ID, hash); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	// Alle anderen Sessions und sämtliche API-Tokens beenden – wer das alte Passwort
	// oder eine geklaute Session hatte, ist damit draußen. Die eigene Session bleibt.
	if err := s.store.RevokeUserAccess(r.Context(), u.ID, currentSessionHash(r)); err != nil {
		s.log.Error("zugänge nach passwortänderung widerrufen", "user", u.Username, "err", err)
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// currentSessionHash liefert den Hash des Session-Cookies der Anfrage ("" ohne Cookie).
func currentSessionHash(r *http.Request) string {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		return auth.HashToken(c.Value)
	}
	return ""
}
