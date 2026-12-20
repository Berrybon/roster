package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/extauth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// Externe Anmeldung: Verzeichnisdienst (LDAP/AD) über das normale Anmeldeformular und
// OIDC/SSO über einen eigenen Knopf. Externe Konten werden beim ersten Anmelden
// angelegt und über ihre externe Kennung wiedererkannt; ein lokales Konto wird nie
// von einer externen Anmeldung übernommen.

const (
	oidcCookie       = "roster_oidc"
	oidcCallbackPath = "/api/v1/auth/oidc/callback"
)

// authConfig liefert die (zwischengespeicherte) Konfiguration der externen Anmeldung.
func (s *Server) authConfig(ctx context.Context) model.AuthConfig {
	if c := s.authCfg.Load(); c != nil {
		return *c
	}
	c, err := s.store.GetAuthConfig(ctx)
	if err != nil {
		s.log.Error("anmelde-konfiguration laden", "err", err)
		return model.AuthConfig{} // im Fehlerfall nur lokale Anmeldung
	}
	s.authCfg.Store(&c)
	return c
}

// needs2FA: muss dieser Benutzer bei der aktuellen Konfiguration Roster-2FA haben?
func (s *Server) needs2FA(ctx context.Context, u *model.User) bool {
	if !s.cfg.Require2FA {
		return false
	}
	return !s.ssoSkips2FA(ctx, u)
}

// ssoSkips2FA: SSO-Konto, und der Anbieter übernimmt die MFA.
func (s *Server) ssoSkips2FA(ctx context.Context, u *model.User) bool {
	if u == nil || u.AuthSource != model.AuthOIDC {
		return false
	}
	c := s.authConfig(ctx).OIDC
	return c.Enabled && c.Skip2FA
}

// provisionExternal legt das Konto zur externen Identität an bzw. gleicht es ab und
// bestimmt die Rolle. Ein Fehler mit Text ist für den Benutzer bestimmt.
func (s *Server) provisionExternal(ctx context.Context, src model.AuthSource, id *extauth.Identity, roles model.RoleMapping) (*model.User, error) {
	username := strings.TrimSpace(id.Username)
	if username == "" || id.ExternalID == "" {
		return nil, errors.New("der Anbieter hat keinen Benutzernamen geliefert")
	}
	matched, ok := roles.Match(id.Groups)

	existingID, err := s.store.UserIDByExternal(ctx, src, id.ExternalID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	// Der Name darf nicht schon einem anderen Konto gehören (lokal oder andere Quelle).
	if other, err := s.store.GetUserByUsername(ctx, username); err == nil && other.ID != existingID {
		return nil, errors.New("der Benutzername „" + username + "“ ist bereits durch ein anderes Konto belegt")
	}

	if existingID == "" {
		role := matched
		if !ok {
			role = model.Role(roles.Default)
		}
		if !model.ValidRole(role) {
			return nil, errors.New("kein Zugang: das Konto gehört keiner für Roster freigegebenen Gruppe an")
		}
		u := &model.User{ID: store.NewID(), Username: username, Email: id.Email, Role: role, AuthSource: src}
		if err := s.store.CreateUser(ctx, u); err != nil {
			return nil, err
		}
		if err := s.store.SetUserExternalID(ctx, u.ID, id.ExternalID); err != nil {
			_ = s.store.DeleteUser(ctx, u.ID)
			return nil, err
		}
		s.log.Info("externes konto angelegt", "source", src, "user", username, "role", role)
		return s.store.GetUserByID(ctx, u.ID)
	}

	u, err := s.store.GetUserByID(ctx, existingID)
	if err != nil {
		return nil, err
	}
	role := u.Role
	if roles.Configured() {
		// Gruppen sind maßgeblich: auch Entzug wirkt bei der nächsten Anmeldung.
		role = matched
		if !ok {
			role = model.Role(roles.Default)
		}
		if !model.ValidRole(role) {
			return nil, errors.New("kein Zugang: das Konto gehört keiner für Roster freigegebenen Gruppe an")
		}
	}
	if role != u.Role && u.Role == model.RoleAdmin {
		if n, _ := s.store.CountAdmins(ctx); n <= 1 {
			role = u.Role // den letzten Admin nicht über das Verzeichnis entmachten
		}
	}
	if err := s.store.SyncExternalUser(ctx, u.ID, username, id.Email, role); err != nil {
		return nil, err
	}
	u.Username, u.Email, u.Role = username, id.Email, role
	return u, nil
}

// ldapLogin meldet über den Verzeichnisdienst an. handled=false: LDAP ist nicht
// zuständig, die lokale Prüfung läuft weiter.
func (s *Server) ldapLogin(w http.ResponseWriter, r *http.Request, req loginRequest) (handled bool) {
	c := s.authConfig(r.Context()).LDAP
	if !c.Enabled {
		return false
	}
	ident, err := extauth.LDAPAuthenticate(c, req.Username, req.Password)
	if err != nil {
		s.failLogin(r, req.Username)
		if !errors.Is(err, extauth.ErrInvalidCredentials) {
			s.log.Warn("ldap-anmeldung", "user", req.Username, "err", err)
			s.logAuditDetail(r, "", req.Username, "Anmeldung fehlgeschlagen (Verzeichnis)", err.Error(), http.StatusServiceUnavailable)
			s.writeErr(w, http.StatusServiceUnavailable, "Verzeichnisdienst nicht erreichbar – bitte den Administrator informieren")
			return true
		}
		s.logAudit(r, "", req.Username, "Anmeldung fehlgeschlagen", http.StatusUnauthorized)
		s.writeErr(w, http.StatusUnauthorized, "ungültige anmeldedaten")
		return true
	}
	user, err := s.provisionExternal(r.Context(), model.AuthLDAP, ident, c.Roles)
	if err != nil {
		s.logAuditDetail(r, "", ident.Username, "Anmeldung abgelehnt (Verzeichnis)", err.Error(), http.StatusForbidden)
		s.writeErr(w, http.StatusForbidden, err.Error())
		return true
	}
	s.resetLogin(r, req.Username)
	s.continueLogin(w, r, user)
	return true
}

// continueLogin: Passwort/Verzeichnis ist bestätigt – zweiten Faktor verlangen oder
// die Session ausstellen.
func (s *Server) continueLogin(w http.ResponseWriter, r *http.Request, user *model.User) {
	if user.TOTPEnabled {
		pending, err := s.loginChallenge(r.Context(), user)
		if err != nil {
			s.mapStoreErr(w, err)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"totp_required": true, "pending": pending})
		return
	}
	s.startSession(w, r, user)
}

func (s *Server) loginChallenge(ctx context.Context, user *model.User) (string, error) {
	pending := auth.GenerateToken()
	return pending, s.store.CreateLoginChallenge(ctx, auth.HashToken(pending), user.ID, time.Now().Add(5*time.Minute))
}

// handleAuthProviders (öffentlich) sagt der Anmeldeseite, welche Wege es gibt.
func (s *Server) handleAuthProviders(w http.ResponseWriter, r *http.Request) {
	c := s.authConfig(r.Context())
	out := map[string]any{"ldap": c.LDAP.Enabled}
	if c.OIDC.Enabled {
		out["oidc"] = map[string]string{"name": extauth.OIDCDefaults(c.OIDC).Name}
	}
	s.demoInfo(out)
	s.writeJSON(w, http.StatusOK, out)
}

func (s *Server) oidcRedirectURL(r *http.Request, c model.OIDCConfig) string {
	if c.RedirectURL != "" {
		return c.RedirectURL
	}
	return s.externalBaseURL(r) + oidcCallbackPath
}

// handleOIDCStart leitet zum Anbieter weiter. state, nonce und PKCE-Verifier liegen in
// einem kurzlebigen HttpOnly-Cookie, das nur für den Rücksprung gilt.
func (s *Server) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	c := s.authConfig(r.Context()).OIDC
	if !c.Enabled {
		s.oidcFail(w, r, "SSO ist nicht eingerichtet")
		return
	}
	state, nonce, verifier := auth.GenerateToken(), auth.GenerateToken(), oauth2.GenerateVerifier()
	target, err := s.oidc.AuthCodeURL(extauth.OIDCDefaults(c), s.oidcRedirectURL(r, c), state, nonce, verifier)
	if err != nil {
		s.log.Warn("oidc-start", "err", err)
		s.oidcFail(w, r, "Anmeldeanbieter nicht erreichbar")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: oidcCookie, Value: state + "." + nonce + "." + verifier,
		Path: "/api/v1/auth/oidc", MaxAge: 600, HttpOnly: true, Secure: s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode, // muss beim Rücksprung (Top-Level-GET) mitkommen
	})
	http.Redirect(w, r, target, http.StatusFound)
}

// handleOIDCCallback nimmt den Rücksprung des Anbieters an.
func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	if s.tooMany(w, "ip:"+s.clientIP(r)) {
		return
	}
	c := s.authConfig(r.Context()).OIDC
	ck, err := r.Cookie(oidcCookie)
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Path: "/api/v1/auth/oidc", MaxAge: -1, HttpOnly: true, Secure: s.cfg.SecureCookie, SameSite: http.SameSiteLaxMode})
	if !c.Enabled {
		s.oidcFail(w, r, "SSO ist nicht eingerichtet")
		return
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		msg := q.Get("error_description")
		if msg == "" {
			msg = e
		}
		s.oidcFail(w, r, "Anmeldung abgebrochen: "+msg)
		return
	}
	parts := []string{}
	if err == nil {
		parts = strings.Split(ck.Value, ".")
	}
	if len(parts) != 3 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(q.Get("state"))) != 1 {
		s.failLogin(r, "")
		s.oidcFail(w, r, "Anmeldung abgelaufen – bitte erneut versuchen")
		return
	}
	ident, err := s.oidc.Exchange(r.Context(), c, s.oidcRedirectURL(r, c), q.Get("code"), parts[1], parts[2])
	if err != nil {
		s.failLogin(r, "")
		s.log.Warn("oidc-anmeldung", "err", err)
		s.logAuditDetail(r, "", "", "Anmeldung fehlgeschlagen (SSO)", err.Error(), http.StatusUnauthorized)
		s.oidcFail(w, r, "Anmeldung beim Anbieter fehlgeschlagen")
		return
	}
	if s.userBlocked(w, ident.Username) {
		return
	}
	user, err := s.provisionExternal(r.Context(), model.AuthOIDC, ident, c.Roles)
	if err != nil {
		s.logAuditDetail(r, "", ident.Username, "Anmeldung abgelehnt (SSO)", err.Error(), http.StatusForbidden)
		s.oidcFail(w, r, err.Error())
		return
	}
	if user.TOTPEnabled && !c.Skip2FA {
		pending, err := s.loginChallenge(r.Context(), user)
		if err != nil {
			s.oidcFail(w, r, "Anmeldung fehlgeschlagen")
			return
		}
		http.Redirect(w, r, "/login#totp="+url.QueryEscape(pending), http.StatusFound)
		return
	}
	if err := s.issueSession(w, r, user); err != nil {
		s.oidcFail(w, r, "Anmeldung fehlgeschlagen")
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

// oidcFail schickt den Browser mit Fehlermeldung zur Anmeldeseite zurück.
func (s *Server) oidcFail(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, "/login#sso_error="+url.QueryEscape(msg), http.StatusFound)
}

// --- Einstellungen (Admin) ---

// authConfigView ist die Konfiguration ohne Geheimnisse, plus Hinweise für die Oberfläche.
type authConfigView struct {
	model.AuthConfig
	LDAPHasPassword     bool   `json:"ldap_has_password"`
	OIDCHasSecret       bool   `json:"oidc_has_secret"`
	OIDCDefaultRedirect string `json:"oidc_default_redirect"`
}

func (s *Server) handleGetAuthConfig(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetAuthConfig(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	v := authConfigView{AuthConfig: c, LDAPHasPassword: c.LDAP.BindPassword != "", OIDCHasSecret: c.OIDC.ClientSecret != "",
		OIDCDefaultRedirect: s.externalBaseURL(r) + oidcCallbackPath}
	v.LDAP = extauth.LDAPDefaults(v.LDAP)
	v.OIDC = extauth.OIDCDefaults(v.OIDC)
	v.LDAP.BindPassword, v.OIDC.ClientSecret = "", ""
	s.writeJSON(w, http.StatusOK, v)
}

// mergeAuthSecrets übernimmt gespeicherte Geheimnisse, wenn das Formular sie leer lässt.
func mergeAuthSecrets(in, old model.AuthConfig) model.AuthConfig {
	if in.LDAP.BindPassword == "" {
		in.LDAP.BindPassword = old.LDAP.BindPassword
	}
	if in.OIDC.ClientSecret == "" {
		in.OIDC.ClientSecret = old.OIDC.ClientSecret
	}
	return in
}

func cleanRoles(m model.RoleMapping) (model.RoleMapping, error) {
	clean := func(l []string) []string {
		var out []string
		for _, g := range l {
			if g = strings.TrimSpace(g); g != "" {
				out = append(out, g)
			}
		}
		return out
	}
	m.Admin, m.Technician, m.Viewer = clean(m.Admin), clean(m.Technician), clean(m.Viewer)
	if m.Default != "" && !model.ValidRole(model.Role(m.Default)) {
		return m, errors.New("unbekannte Standardrolle")
	}
	return m, nil
}

func (s *Server) handleSetAuthConfig(w http.ResponseWriter, r *http.Request) {
	var in model.AuthConfig
	if !s.decodeJSON(w, r, &in) {
		return
	}
	old, err := s.store.GetAuthConfig(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	in = mergeAuthSecrets(in, old)
	in.LDAP.URL, in.OIDC.Issuer = strings.TrimSpace(in.LDAP.URL), strings.TrimRight(strings.TrimSpace(in.OIDC.Issuer), "/")
	if in.LDAP.Roles, err = cleanRoles(in.LDAP.Roles); err == nil {
		in.OIDC.Roles, err = cleanRoles(in.OIDC.Roles)
	}
	if err == nil && in.LDAP.Enabled {
		err = extauth.ValidateLDAP(in.LDAP)
	}
	if err == nil && in.OIDC.Enabled {
		err = extauth.ValidateOIDC(in.OIDC)
	}
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SaveAuthConfig(r.Context(), in); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.authCfg.Store(&in)
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleTestLDAP prüft Verbindung und Dienstkonto mit den Formularwerten und findet
// optional ein Konto (ohne dessen Passwort) – inkl. der Rolle, die es bekäme.
func (s *Server) handleTestLDAP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config   model.AuthConfig `json:"config"`
		Username string           `json:"username"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	old, err := s.store.GetAuthConfig(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	c := mergeAuthSecrets(req.Config, old).LDAP
	if err := extauth.ValidateLDAP(c); err != nil {
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ident, err := extauth.LDAPTest(c, req.Username)
	if errors.Is(err, extauth.ErrInvalidCredentials) {
		s.writeErr(w, http.StatusBadRequest, "Verbindung ok, aber das Konto wurde nicht (eindeutig) gefunden")
		return
	}
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	out := map[string]any{"status": "ok"}
	if ident != nil {
		roles, _ := cleanRoles(c.Roles)
		role, ok := roles.Match(ident.Groups)
		if !ok {
			role = model.Role(roles.Default)
		}
		out["user"] = map[string]any{"username": ident.Username, "email": ident.Email, "groups": ident.Groups, "role": role}
	}
	s.writeJSON(w, http.StatusOK, out)
}
