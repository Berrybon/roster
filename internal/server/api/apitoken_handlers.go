package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// handleListAPITokens listet die (nicht widerrufenen) API-Tokens des angemeldeten
// Benutzers – ohne Klartext/Hash.
func (s *Server) handleListAPITokens(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	tokens, err := s.store.ListUserAPITokens(r.Context(), u.ID)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, tokens)
}

type createAPITokenRequest struct {
	Label      string `json:"label"`
	ExpiresInH int    `json:"expires_in_hours"` // 0 = Standard (90 Tage)
	Password   string `json:"password"`         // nötig, wenn die Session nicht frisch ist
}

const (
	apiTokenDefaultTTL = 90 * 24 * time.Hour
	apiTokenMaxTTL     = 365 * 24 * time.Hour
	// apiTokenFreshLogin: so jung muss die Session sein, damit ein Token ohne erneute
	// Passworteingabe angelegt werden darf (native Clients tauschen direkt nach dem Login).
	apiTokenFreshLogin = 10 * time.Minute
)

// handleCreateAPIToken erzeugt ein User-API-Token und gibt es EINMALIG im Klartext
// zurück. Erfordert eine voll authentifizierte Sitzung (Passwort + ggf. TOTP, siehe
// requireEnrolled) – und zwar eine frische (≤ 10 min) oder die erneute Eingabe des
// Passworts. Sonst würde aus einem geklauten 12-h-Session-Cookie ein Dauerzugang.
// Ein API-Token kann kein weiteres Token erzeugen. Tokens laufen immer ab
// (Standard 90 Tage, höchstens 1 Jahr).
func (s *Server) handleCreateAPIToken(w http.ResponseWriter, r *http.Request) {
	var req createAPITokenRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	u := userFrom(r.Context())
	if !s.recentlyAuthenticated(r, u, req.Password) {
		s.writeErr(w, http.StatusForbidden, "bitte erneut anmelden oder das passwort angeben, um ein api-token anzulegen")
		return
	}
	ttl := apiTokenDefaultTTL
	if req.ExpiresInH > 0 {
		ttl = time.Duration(req.ExpiresInH) * time.Hour
	}
	if ttl > apiTokenMaxTTL {
		ttl = apiTokenMaxTTL
	}
	plain := auth.GenerateToken()
	exp := time.Now().Add(ttl).UTC()
	tok := &model.UserAPIToken{
		ID:        store.NewID(),
		UserID:    u.ID,
		Label:     req.Label,
		ExpiresAt: &exp,
	}
	if err := s.store.CreateUserAPIToken(r.Context(), tok, auth.HashToken(plain)); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	tok.Token = plain // nur in dieser Antwort
	s.writeJSON(w, http.StatusCreated, tok)
}

// recentlyAuthenticated: die Anfrage kommt über eine frische Session, oder das
// mitgeschickte Passwort stimmt (nur lokale Konten). Fehlversuche zählen in die
// Anmeldesperre des Benutzers.
func (s *Server) recentlyAuthenticated(r *http.Request, u *model.User, password string) bool {
	if h := currentSessionHash(r); h != "" {
		if created, err := s.store.SessionCreatedAt(r.Context(), h); err == nil && time.Since(created) <= apiTokenFreshLogin {
			return true
		}
	}
	if password == "" || u.AuthSource != model.AuthLocal {
		return false
	}
	key := "user:" + strings.ToLower(u.Username)
	if _, blocked := s.limiter.blocked(key); blocked {
		return false
	}
	s.pwSem <- struct{}{}
	ok, err := auth.VerifyPassword(password, u.PasswordHash)
	<-s.pwSem
	if err != nil || !ok {
		s.limiter.fail(key)
		return false
	}
	return true
}

// handleRevokeAPIToken widerruft ein eigenes API-Token.
func (s *Server) handleRevokeAPIToken(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	if err := s.store.RevokeUserAPIToken(r.Context(), chi.URLParam(r, "id"), u.ID); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "widerrufen"})
}
