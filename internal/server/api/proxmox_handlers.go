package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/proxmox"
	"github.com/boonkerz/roster/internal/server/store"
)

// handleListProxmoxHosts liefert alle Proxmox-Hosts (ohne Token-Secret).
func (s *Server) handleListProxmoxHosts(w http.ResponseWriter, r *http.Request) {
	hosts, err := s.store.ListProxmoxHosts(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if hosts == nil {
		hosts = []model.ProxmoxHost{}
	}
	s.writeJSON(w, http.StatusOK, hosts)
}

type proxmoxHostRequest struct {
	Name        string `json:"name"`
	BaseURL     string `json:"base_url"`
	TokenID     string `json:"token_id"`
	TokenSecret string `json:"token_secret"`
	VerifyTLS   *bool  `json:"verify_tls"` // fehlt = true (Zertifikat prüfen)
}

// handleCreateProxmoxHost legt einen Proxmox-Host an.
func (s *Server) handleCreateProxmoxHost(w http.ResponseWriter, r *http.Request) {
	var req proxmoxHostRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	req.TokenID = strings.TrimSpace(req.TokenID)
	req.TokenSecret = strings.TrimSpace(req.TokenSecret)
	if req.BaseURL == "" || req.TokenID == "" || req.TokenSecret == "" {
		s.writeErr(w, http.StatusBadRequest, "base_url, token_id und token_secret erforderlich")
		return
	}
	if !strings.Contains(req.TokenID, "!") {
		s.writeErr(w, http.StatusBadRequest, "token_id muss das Format user@realm!tokenname haben")
		return
	}
	h := &model.ProxmoxHost{
		ID: store.NewID(), Name: req.Name, BaseURL: req.BaseURL,
		TokenID: req.TokenID, TokenSecret: req.TokenSecret, VerifyTLS: req.VerifyTLS == nil || *req.VerifyTLS,
	}
	if err := s.store.CreateProxmoxHost(r.Context(), h); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	h.TokenSecret = "" // nie zurückgeben
	s.writeJSON(w, http.StatusCreated, h)
}

// handleDeleteProxmoxHost entfernt einen Proxmox-Host.
func (s *Server) handleDeleteProxmoxHost(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteProxmoxHost(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "gelöscht"})
}

// handleListProxmoxGuests fragt die Gäste (LXC/QEMU) eines Hosts live von Proxmox ab.
func (s *Server) handleListProxmoxGuests(w http.ResponseWriter, r *http.Request) {
	host, err := s.store.GetProxmoxHost(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	guests, err := proxmox.New(host).ListGuests(r.Context())
	if err != nil {
		s.writeErr(w, http.StatusBadGateway, "Proxmox nicht erreichbar: "+err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, guests)
}

type proxmoxRebootRequest struct {
	Node   string `json:"node"`
	Type   string `json:"type"`
	VMID   int    `json:"vmid"`
	Action string `json:"action"` // start | stop | shutdown | reboot (leer = reboot)
}

// handleRebootProxmoxGuest rebootet einen Gast manuell (Knopf in der UI).
func (s *Server) handleRebootProxmoxGuest(w http.ResponseWriter, r *http.Request) {
	host, err := s.store.GetProxmoxHost(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	var req proxmoxRebootRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Action == "" {
		req.Action = "reboot"
	}
	label, ok := map[string]string{"start": "gestartet", "stop": "gestoppt", "shutdown": "heruntergefahren", "reboot": "rebootet"}[req.Action]
	if !ok {
		s.writeErr(w, http.StatusBadRequest, "unbekannte Aktion")
		return
	}
	if err := proxmox.New(host).Action(r.Context(), req.Node, req.Type, req.VMID, req.Action); err != nil {
		s.writeErr(w, http.StatusBadGateway, "Aktion fehlgeschlagen: "+err.Error())
		return
	}
	uname := ""
	if u := userFrom(r.Context()); u != nil {
		uname = u.Username
	}
	_ = s.store.InsertAudit(r.Context(), model.AuditEntry{
		TS: time.Now().UTC(), Username: uname,
		Action: "Proxmox-Gast " + label + " (" + host.Name + " " + req.Type + "/" + strconv.Itoa(req.VMID) + ")",
		Method: "POST", Path: r.URL.Path, Status: 200,
	})
	// Überwachte Hosts gleich neu abfragen, damit der Status stimmt (Task läuft kurz).
	if host.Monitor {
		go func(id string) {
			time.Sleep(3 * time.Second)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			s.pollProxmoxHost(ctx, id)
		}(host.ID)
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": req.Action + " ausgelöst"})
}

type proxmoxMonitorRequest struct {
	Monitor bool                      `json:"monitor"`
	Rules   model.ProxmoxMonitorRules `json:"rules"`
}

// handleSetProxmoxMonitor schaltet die Überwachung ohne Agent und fragt sofort einmal ab.
func (s *Server) handleSetProxmoxMonitor(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req proxmoxMonitorRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Rules.MaxAgeHours <= 0 || req.Rules.MaxAgeHours > 24*90 {
		req.Rules.MaxAgeHours = 26
	}
	if req.Rules.MaxChangePct < 0 || req.Rules.MaxChangePct > 100 {
		s.writeErr(w, http.StatusBadRequest, "max_change_pct muss zwischen 0 und 100 liegen")
		return
	}
	if err := s.store.SetProxmoxMonitor(r.Context(), id, req.Monitor, req.Rules); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if req.Monitor {
		// Gleich abfragen, damit die Einstellungen sofort den Stand zeigen.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
		s.pollProxmoxHost(ctx, id)
		cancel()
	}
	h, err := s.store.GetProxmoxHost(r.Context(), id)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	h.TokenSecret = ""
	s.writeJSON(w, http.StatusOK, h)
}
