package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/shared/pbs"
)

// Überwachung von Proxmox Backup Servern ohne Agent: der Server fragt sie mit einem
// Nur-Lese-Token ab (zusammen mit den Proxmox-Hosts alle 10 Minuten).

func (s *Server) pollPBSServers(ctx context.Context) {
	list, err := s.store.ListPBSServers(ctx)
	if err != nil {
		return
	}
	for _, p := range list {
		s.pollPBSServer(ctx, p.ID)
	}
}

// pollPBSServer fragt einen Backup-Server ab, speichert den Stand und meldet Statuswechsel.
func (s *Server) pollPBSServer(ctx context.Context, id string) {
	p, err := s.store.GetPBSServer(ctx, id)
	if err != nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	now := time.Now()
	name := p.Name
	if name == "" {
		name = p.BaseURL
	}
	st, err := pbs.Collect(cctx, pbs.HTTPGetter(pbs.API{BaseURL: p.BaseURL, TokenID: p.TokenID, TokenSecret: p.TokenSecret, VerifyTLS: p.VerifyTLS}))
	if err != nil {
		_ = s.store.SavePBSResult(ctx, p.ID, "unknown", "", err.Error(), nil, now)
		if p.Status != "unknown" {
			s.dispatchGlobalAlert(ctx, "warning", "[Roster] Backup-Server nicht erreichbar: "+name,
				fmt.Sprintf("Der Proxmox Backup Server %q (%s) ließ sich nicht abfragen:\n\n%s", name, p.BaseURL, err.Error()))
		}
		return
	}
	status, out := pbs.Eval(p.Rules, st, now)
	if err := s.store.SavePBSResult(ctx, p.ID, status, out, "", st, now); err != nil {
		s.log.Warn("pbs-überwachung speichern", "pbs", name, "err", err)
		return
	}
	switch {
	case status == "failing" && p.Status != "failing":
		s.dispatchGlobalAlert(ctx, "critical", "[Roster] Backup-Server: "+name, out)
	case status == "passing" && (p.Status == "failing" || p.Status == "unknown"):
		s.dispatchGlobalAlert(ctx, "info", "[Roster] Backup-Server wieder in Ordnung: "+name, out)
	}
}

func (s *Server) handleListPBSServers(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListPBSServers(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if list == nil {
		list = []model.PBSServer{}
	}
	s.writeJSON(w, http.StatusOK, list)
}

type pbsServerRequest struct {
	Name        string     `json:"name"`
	BaseURL     string     `json:"base_url"`
	TokenID     string     `json:"token_id"`
	TokenSecret string     `json:"token_secret"`
	VerifyTLS   bool       `json:"verify_tls"`
	Rules       *pbs.Rules `json:"rules"`
}

func validPBSRules(r pbs.Rules) string {
	switch {
	case r.MaxUsagePct < 0 || r.MaxUsagePct > 100:
		return "max_usage_pct muss zwischen 0 und 100 liegen"
	case r.MaxJobAgeHours < 0 || r.MaxJobAgeHours > 24*90:
		return "max_job_age_hours muss zwischen 0 und 2160 liegen"
	case r.MaxGCAgeDays < 0 || r.MaxGCAgeDays > 365:
		return "max_gc_age_days muss zwischen 0 und 365 liegen"
	case r.MaxBackupHours < 0 || r.MaxBackupHours > 24*90:
		return "max_backup_hours muss zwischen 0 und 2160 liegen"
	}
	return ""
}

// handleCreatePBSServer legt einen Backup-Server an und fragt ihn gleich einmal ab.
func (s *Server) handleCreatePBSServer(w http.ResponseWriter, r *http.Request) {
	var req pbsServerRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	req.BaseURL, req.TokenID, req.TokenSecret = strings.TrimSpace(req.BaseURL), strings.TrimSpace(req.TokenID), strings.TrimSpace(req.TokenSecret)
	if req.BaseURL == "" || req.TokenID == "" || req.TokenSecret == "" {
		s.writeErr(w, http.StatusBadRequest, "base_url, token_id und token_secret erforderlich")
		return
	}
	if !strings.Contains(req.TokenID, "!") {
		s.writeErr(w, http.StatusBadRequest, "token_id muss das Format user@realm!tokenname haben")
		return
	}
	rules := pbs.DefaultRules()
	if req.Rules != nil {
		rules = *req.Rules
	}
	if msg := validPBSRules(rules); msg != "" {
		s.writeErr(w, http.StatusBadRequest, msg)
		return
	}
	p := &model.PBSServer{ID: store.NewID(), Name: strings.TrimSpace(req.Name), BaseURL: pbs.Normalize(req.BaseURL),
		TokenID: req.TokenID, TokenSecret: req.TokenSecret, VerifyTLS: req.VerifyTLS, Rules: rules}
	if err := s.store.CreatePBSServer(r.Context(), p); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.pollAndReturnPBS(w, r, p.ID, http.StatusCreated)
}

// handleSetPBSRules ändert die Regeln und wertet sofort neu aus.
func (s *Server) handleSetPBSRules(w http.ResponseWriter, r *http.Request) {
	var rules pbs.Rules
	if !s.decodeJSON(w, r, &rules) {
		return
	}
	if msg := validPBSRules(rules); msg != "" {
		s.writeErr(w, http.StatusBadRequest, msg)
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.store.SetPBSRules(r.Context(), id, rules); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.pollAndReturnPBS(w, r, id, http.StatusOK)
}

// handleRefreshPBS fragt einen Backup-Server sofort ab.
func (s *Server) handleRefreshPBS(w http.ResponseWriter, r *http.Request) {
	s.pollAndReturnPBS(w, r, chi.URLParam(r, "id"), http.StatusOK)
}

func (s *Server) pollAndReturnPBS(w http.ResponseWriter, r *http.Request, id string, code int) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
	s.pollPBSServer(ctx, id)
	cancel()
	p, err := s.store.GetPBSServer(r.Context(), id)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	p.TokenSecret = ""
	s.writeJSON(w, code, p)
}

func (s *Server) handleDeletePBSServer(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeletePBSServer(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "gelöscht"})
}
