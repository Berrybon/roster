package api

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/shared/pve"
)

// Proxmox-Überwachung ohne Agent: der Server fragt Hosts aus „Einstellungen → Proxmox“,
// bei denen die Überwachung an ist, selbst über die API ab (ein Nur-Lese-Token mit der
// Rolle PVEAuditor genügt) und wertet den Backup-Stand wie der Check proxmox_backup aus.

const proxmoxMonitorInterval = 10 * time.Minute

// pveCollectors hält je Host einen Collector, damit ausgewertete Task-Logs gemerkt
// bleiben. Schlüssel enthält URL und Token, damit eine Änderung frisch beginnt.
var pveCollectors sync.Map // string -> *pve.Collector

func collectorFor(h *model.ProxmoxHost) *pve.Collector {
	key := h.ID + "|" + h.BaseURL + "|" + h.TokenID
	if c, ok := pveCollectors.Load(key); ok {
		return c.(*pve.Collector)
	}
	c := &pve.Collector{Get: pve.HTTPGetter(pve.API{BaseURL: h.BaseURL, TokenID: h.TokenID, TokenSecret: h.TokenSecret, VerifyTLS: h.VerifyTLS}), TrustTasks: true}
	pveCollectors.Store(key, c)
	return c
}

// RunProxmoxMonitorLoop fragt überwachte Proxmox-Hosts alle 10 Minuten ab.
func (s *Server) RunProxmoxMonitorLoop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(time.Minute):
	}
	t := time.NewTicker(proxmoxMonitorInterval)
	defer t.Stop()
	for {
		s.pollProxmoxHosts(ctx)
		s.pollPBSServers(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) pollProxmoxHosts(ctx context.Context) {
	hosts, err := s.store.ListProxmoxHosts(ctx)
	if err != nil {
		return
	}
	for _, h := range hosts {
		if h.Monitor {
			s.pollProxmoxHost(ctx, h.ID)
		}
	}
}

// pollProxmoxHost fragt einen Host ab, speichert den Stand und meldet Statuswechsel.
func (s *Server) pollProxmoxHost(ctx context.Context, id string) {
	h, err := s.store.GetProxmoxHost(ctx, id)
	if err != nil || !h.Monitor {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	now := time.Now()
	prev := h.MonitorStatus
	name := h.Name
	if name == "" {
		name = h.BaseURL
	}

	info, err := collectorFor(h).Inventory(cctx)
	if err != nil {
		_ = s.store.SaveProxmoxMonitorResult(ctx, h.ID, "unknown", "", err.Error(), "", nil, now)
		if prev != "unknown" {
			s.dispatchGlobalAlert(ctx, "warning", "[Roster] Proxmox nicht erreichbar: "+name,
				fmt.Sprintf("Der Proxmox-Host %q (%s) ließ sich nicht abfragen:\n\n%s", name, h.BaseURL, err.Error()))
		}
		return
	}
	r := pve.DefaultBackupRules()
	rules := h.MonitorRules
	if rules.MaxAgeHours > 0 {
		r.MaxAgeHours = rules.MaxAgeHours
	}
	r.MaxChangePct = rules.MaxChangePct
	r.Exclude = pve.VMIDSet(rules.ExcludeVMIDs)
	r.IncludeStopped = rules.IncludeStopped
	r.RequireJob = rules.RequireJob
	status, _, out := pve.EvalBackups(r, info.Guests, now)
	if err := s.store.SaveProxmoxMonitorResult(ctx, h.ID, status, out, "", info.Version, info.Guests, now); err != nil {
		s.log.Warn("proxmox-überwachung speichern", "host", name, "err", err)
		return
	}
	switch {
	case status == "failing" && prev != "failing":
		s.dispatchGlobalAlert(ctx, "critical", "[Roster] Proxmox-Backups: "+name, out)
	case status == "passing" && (prev == "failing" || prev == "unknown"):
		s.dispatchGlobalAlert(ctx, "info", "[Roster] Proxmox-Backups wieder in Ordnung: "+name, out)
	}
}
