package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/extauth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// Erneute Bestätigung vor dem Terminal (#53): Ein Terminal läuft als SYSTEM/root auf
// dem Gerät. Ist die Einstellung an, muss sich der Benutzer vor dem Öffnen erneut
// ausweisen – mit dem 2FA-Code, wenn er 2FA nutzt, sonst mit seinem Passwort (lokal
// oder LDAP). Die Bestätigung gilt für den Zugang (Sitzung bzw. Token), mit dem sie
// erfolgte, und eine einstellbare Zeit lang. Eine geklaute Sitzung allein reicht so
// nicht für eine Root-Shell.

const defaultTerminalReauthMinutes = 15

type reauthStore struct {
	mu sync.Mutex
	m  map[string]time.Time // Zugang (Hash) -> gültig bis
}

func (rs *reauthStore) set(key string, until time.Time) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if rs.m == nil {
		rs.m = map[string]time.Time{}
	}
	now := time.Now()
	for k, v := range rs.m { // klein halten: Abgelaufenes verwerfen
		if now.After(v) {
			delete(rs.m, k)
		}
	}
	rs.m[key] = until
}

func (rs *reauthStore) until(key string) time.Time {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.m[key]
}

// credentialKey identifiziert den Zugang der Anfrage: das Session-Cookie hat wie in
// requireUser Vorrang vor dem Bearer-Token.
func credentialKey(r *http.Request) string {
	if h := currentSessionHash(r); h != "" {
		return "session:" + h
	}
	if t := bearerToken(r); t != "" {
		return "token:" + auth.HashToken(t)
	}
	return ""
}

// terminalReauthSettings liefert, ob die Bestätigung verlangt wird, und wie lange sie gilt.
func (s *Server) terminalReauthSettings(ctx context.Context) (bool, int) {
	on, _ := s.store.GetSetting(ctx, store.SettingTerminalReauth)
	mins := defaultTerminalReauthMinutes
	if v, _ := s.store.GetSetting(ctx, store.SettingTerminalReauthMinutes); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			mins = n
		}
	}
	return on == "1", mins
}

// reauthMethod: "totp" (2FA aktiv), "password" (lokal/LDAP) oder "" (keine Möglichkeit,
// z. B. OIDC ohne 2FA – dann muss erst 2FA eingerichtet werden).
func reauthMethod(u *model.User) string {
	switch {
	case u.TOTPEnabled:
		return "totp"
	case u.AuthSource == model.AuthLocal || u.AuthSource == model.AuthLDAP:
		return "password"
	}
	return ""
}

// terminalReauthOK meldet, ob die Anfrage ein Terminal öffnen darf.
func (s *Server) terminalReauthOK(r *http.Request) bool {
	on, _ := s.terminalReauthSettings(r.Context())
	if !on {
		return true
	}
	key := credentialKey(r)
	return key != "" && time.Now().Before(s.reauth.until(key))
}

type reauthStatus struct {
	Required   bool   `json:"required"`              // vor dem nächsten Terminal nötig
	Enabled    bool   `json:"enabled"`               // Einstellung an
	Method     string `json:"method"`                // totp | password | "" (nicht möglich)
	ValidUntil string `json:"valid_until,omitempty"` // laufende Bestätigung
}

func (s *Server) reauthStatusFor(r *http.Request, u *model.User) reauthStatus {
	on, _ := s.terminalReauthSettings(r.Context())
	st := reauthStatus{Enabled: on, Method: reauthMethod(u)}
	if !on {
		return st
	}
	if until := s.reauth.until(credentialKey(r)); time.Now().Before(until) {
		st.ValidUntil = until.UTC().Format(time.RFC3339)
	} else {
		st.Required = true
	}
	return st
}

// handleReauthStatus: GET /auth/reauth.
func (s *Server) handleReauthStatus(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	if u == nil {
		s.writeErr(w, http.StatusUnauthorized, "nicht angemeldet")
		return
	}
	s.writeJSON(w, http.StatusOK, s.reauthStatusFor(r, u))
}

// handleReauth: POST /auth/reauth {password | code}.
func (s *Server) handleReauth(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	key := credentialKey(r)
	if u == nil || key == "" {
		s.writeErr(w, http.StatusUnauthorized, "nicht angemeldet")
		return
	}
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	limKey := "reauth:" + u.ID
	if wait, blocked := s.userLimiter.blocked(limKey); blocked {
		s.writeErr(w, http.StatusTooManyRequests, "zu viele Fehlversuche – bitte in "+wait.Round(time.Minute).String()+" erneut versuchen")
		return
	}
	ok, err := s.verifyReauth(r, u, req.Password, strings.TrimSpace(req.Code))
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !ok {
		s.userLimiter.fail(limKey)
		s.logAuditDetail(r, u.ID, u.Username, "Bestätigung für Terminal fehlgeschlagen", "", http.StatusUnauthorized)
		s.writeErr(w, http.StatusUnauthorized, "Bestätigung fehlgeschlagen")
		return
	}
	s.userLimiter.reset(limKey)
	_, mins := s.terminalReauthSettings(r.Context())
	s.reauth.set(key, time.Now().Add(time.Duration(mins)*time.Minute))
	s.logAuditDetail(r, u.ID, u.Username, "Bestätigung für Terminal", reauthMethod(u), http.StatusOK)
	s.writeJSON(w, http.StatusOK, s.reauthStatusFor(r, u))
}

var errReauthImpossible = errors.New("Für die Bestätigung ist Zwei-Faktor-Anmeldung nötig – bitte unter „Mein Konto“ einrichten")

func (s *Server) verifyReauth(r *http.Request, u *model.User, password, code string) (bool, error) {
	switch reauthMethod(u) {
	case "totp":
		if code == "" {
			return false, nil
		}
		return s.verifySecondFactor(r, u, code), nil
	case "password":
		if password == "" {
			return false, nil
		}
		if u.AuthSource == model.AuthLDAP {
			c := s.authConfig(r.Context()).LDAP
			if !c.Enabled {
				return false, errors.New("LDAP ist nicht aktiv")
			}
			_, err := extauth.LDAPAuthenticate(c, u.Username, password)
			if err != nil && !errors.Is(err, extauth.ErrInvalidCredentials) {
				s.log.Warn("ldap-bestätigung", "user", u.Username, "err", err)
			}
			return err == nil, nil
		}
		select {
		case s.pwSem <- struct{}{}:
		case <-time.After(3 * time.Second):
			return false, errors.New("Server ausgelastet, bitte gleich erneut versuchen")
		}
		ok, err := auth.VerifyPassword(password, u.PasswordHash)
		s.releasePasswordSlot()
		return err == nil && ok, nil
	}
	return false, errReauthImpossible
}
