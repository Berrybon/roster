package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

func (s *Server) handleListTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.store.ListEnrollmentTokens(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, tokens)
}

type createTokenRequest struct {
	Label      string  `json:"label"`
	MaxUses    int     `json:"max_uses"`
	ExpiresInH int     `json:"expires_in_hours"` // 0 = Standard (24 h), höchstens 1 Jahr
	SiteID     *string `json:"site_id"`          // optional: Token an Standort binden
}

const (
	enrollTokenDefaultTTL = 24 * time.Hour
	enrollTokenMaxTTL     = 365 * 24 * time.Hour
)

// handleCreateToken erzeugt ein Enrollment-Token und gibt es EINMALIG im Klartext zurück.
func (s *Server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	var req createTokenRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	user := userFrom(r.Context())
	plain := auth.GenerateToken()
	tok := &model.EnrollmentToken{
		ID:        store.NewID(),
		Label:     req.Label,
		MaxUses:   req.MaxUses,
		CreatedBy: user.Username,
		SiteID:    req.SiteID,
	}
	// Enrollment-Tokens laufen immer ab: ein vergessenes, nie ablaufendes Token in
	// einem Skript oder einer GPO erlaubt sonst dauerhaft fremde Geräte.
	ttl := enrollTokenDefaultTTL
	if req.ExpiresInH > 0 {
		ttl = time.Duration(req.ExpiresInH) * time.Hour
	}
	if ttl > enrollTokenMaxTTL {
		ttl = enrollTokenMaxTTL
	}
	if req.MaxUses < 0 {
		req.MaxUses = 0
	}
	tok.MaxUses = req.MaxUses
	exp := time.Now().Add(ttl).UTC()
	tok.ExpiresAt = &exp
	if err := s.store.CreateEnrollmentToken(r.Context(), tok, auth.HashToken(plain)); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	tok.Token = plain // nur in dieser Antwort
	s.writeJSON(w, http.StatusCreated, tok)
}

func (s *Server) handleDeleteToken(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteEnrollmentToken(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "gelöscht"})
}
