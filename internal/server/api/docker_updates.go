package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/shared"
)

// Docker-Image-Updates einspielen: Der Agent meldet je Image, ob die Registry einen neueren
// Stand hat; hier werden die betroffenen Container aktualisiert – auf Knopfdruck (einzeln,
// je Gerät, flottenweit) oder täglich automatisch mit Freigabeliste und Ausnahmen (Muster auf
// die Image-Angabe, z. B. „nginx:*“, „ghcr.io/org/*“).

const settingDockerUpdates = "docker_updates_auto"

func (s *Server) dockerUpdateSettings(ctx context.Context) appUpdateSettings {
	c := appUpdateSettings{Time: "03:00"}
	if raw, _ := s.store.GetSetting(ctx, settingDockerUpdates); raw != "" {
		_ = json.Unmarshal([]byte(raw), &c)
	}
	if !hhmm.MatchString(c.Time) {
		c.Time = "03:00"
	}
	if c.Include == nil {
		c.Include = []string{}
	}
	if c.Exclude == nil {
		c.Exclude = []string{}
	}
	return c
}

// dockerSelected: fällt der Container unter die Automatik? Muster gelten für die
// Image-Angabe (auch in Kurzform: „docker.io/library/postgres:18“ passt zu „postgres*“) und
// den Container-Namen.
func (c appUpdateSettings) dockerSelected(t store.DockerUpdateTarget) bool {
	match := func(p []string) bool {
		return store.MatchAppPattern(p, t.Image, t.Name) || store.MatchAppPattern(p, shared.ShortImageRef(t.Image), "")
	}
	if match(c.Exclude) {
		return false
	}
	return len(c.Include) == 0 || match(c.Include)
}

// GET /docker-updates → Container mit Image-Update (im Daten-Scope) + Automatik.
func (s *Server) handleListDockerUpdates(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.DockerUpdateTargets(r.Context(), "", s.scopeFilter(r))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"containers": list, "settings": s.dockerUpdateSettings(r.Context())})
}

type dockerUpdateRequest struct {
	// Je Gerät die Container (IDs); leer bei all=true.
	Devices map[string][]string `json:"devices"`
	All     bool                `json:"all"` // alle Container mit Update im Daten-Scope
}

// POST /docker-updates/install → reiht je Gerät einen docker_update-Befehl ein.
func (s *Server) handleInstallDockerUpdates(w http.ResponseWriter, r *http.Request) {
	var req dockerUpdateRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	list, err := s.store.DockerUpdateTargets(r.Context(), "", s.scopeFilter(r))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	var sel []store.DockerUpdateTarget
	if req.All {
		sel = list
	} else {
		for _, t := range list {
			for _, id := range req.Devices[t.DeviceID] {
				if id == t.ContainerID {
					sel = append(sel, t)
				}
			}
		}
	}
	if len(sel) == 0 {
		s.writeErr(w, http.StatusBadRequest, "keine Container mit Image-Update ausgewählt")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": s.queueDockerUpdates(r.Context(), sel, "Docker-Images aktualisieren")})
}

// POST /devices/{id}/docker-update {container_ids} → Container eines Geräts aktualisieren
// (auch ohne gemeldetes Update, z. B. „latest“ neu ziehen). Liefert die Befehls-ID.
func (s *Server) handleDeviceDockerUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ContainerIDs []string `json:"container_ids"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	dev := chi.URLParam(r, "id")
	known, err := s.store.DockerContainersFor(r.Context(), dev)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	var ids, names []string
	for _, want := range req.ContainerIDs {
		for _, c := range known {
			if c.ContainerID == want && !contains(ids, want) {
				ids = append(ids, want)
				names = append(names, c.Name)
			}
		}
	}
	if len(ids) == 0 {
		s.writeErr(w, http.StatusBadRequest, "unbekannte Container")
		return
	}
	id, err := s.queueCommand(r.Context(), dev, "docker_update", dockerLabel("Docker-Images aktualisieren", names), map[string]any{"containers": ids})
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id, "status": "eingereiht"})
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func dockerLabel(prefix string, names []string) string {
	l := prefix + ": " + strings.Join(names, ", ")
	if len(l) > 200 {
		l = l[:197] + "…"
	}
	return l
}

// queueDockerUpdates reiht je Gerät einen docker_update-Befehl ein; Geräte mit einem noch
// offenen Docker-Update werden übersprungen. Liefert die Anzahl eingereihter Geräte.
func (s *Server) queueDockerUpdates(ctx context.Context, list []store.DockerUpdateTarget, label string) int {
	byDev := map[string][]string{}
	names := map[string][]string{}
	var order []string
	for _, t := range list {
		if _, ok := byDev[t.DeviceID]; !ok {
			order = append(order, t.DeviceID)
		}
		if !contains(byDev[t.DeviceID], t.ContainerID) {
			byDev[t.DeviceID] = append(byDev[t.DeviceID], t.ContainerID)
			names[t.DeviceID] = append(names[t.DeviceID], t.Name)
		}
	}
	n := 0
	for _, dev := range order {
		if open, _ := s.store.HasOpenCommand(ctx, dev, "docker_update"); open {
			continue
		}
		if _, err := s.queueCommand(ctx, dev, "docker_update", dockerLabel(label, names[dev]), map[string]any{"containers": byDev[dev]}); err == nil {
			n++
		}
	}
	return n
}

// GET /settings/docker-updates
func (s *Server) handleGetDockerUpdateSettings(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, s.dockerUpdateSettings(r.Context()))
}

// PUT /settings/docker-updates
func (s *Server) handleSetDockerUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var c appUpdateSettings
	if !s.decodeJSON(w, r, &c) {
		return
	}
	if !hhmm.MatchString(c.Time) {
		s.writeErr(w, http.StatusBadRequest, "Uhrzeit als HH:MM angeben")
		return
	}
	c.Include, c.Exclude = cleanPatterns(c.Include), cleanPatterns(c.Exclude)
	b, _ := json.Marshal(c)
	if err := s.store.SetSetting(r.Context(), settingDockerUpdates, string(b)); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	// Wie bei den Programm-Updates: Ist die Uhrzeit heute vorbei, erst morgen starten.
	if now := time.Now().In(s.location(r.Context())); c.Enabled && now.Format("15:04") >= c.Time {
		_ = s.store.SetSetting(r.Context(), settingDockerUpdates+"_last", now.Format("2006-01-02"))
	}
	s.writeJSON(w, http.StatusOK, c)
}

// RunDockerUpdates reiht die freigegebenen Docker-Updates aller Geräte ein (Automatik).
func (s *Server) RunDockerUpdates(ctx context.Context) int {
	c := s.dockerUpdateSettings(ctx)
	list, err := s.store.DockerUpdateTargets(ctx, "", nil)
	if err != nil {
		s.log.Warn("docker-updates lesen", "err", err)
		return 0
	}
	var sel []store.DockerUpdateTarget
	for _, t := range list {
		if c.dockerSelected(t) {
			sel = append(sel, t)
		}
	}
	return s.queueDockerUpdates(ctx, sel, "Automatische Docker-Updates")
}

// RunDockerUpdateLoop startet die Automatik einmal täglich zur eingestellten Uhrzeit.
func (s *Server) RunDockerUpdateLoop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	lastDay := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now := time.Now().In(s.location(ctx))
			day := now.Format("2006-01-02")
			c := s.dockerUpdateSettings(ctx)
			if !c.Enabled || day == lastDay || now.Format("15:04") < c.Time {
				continue
			}
			lastDay = day
			if last, _ := s.store.GetSetting(ctx, settingDockerUpdates+"_last"); last == day {
				continue
			}
			_ = s.store.SetSetting(ctx, settingDockerUpdates+"_last", day)
			if n := s.RunDockerUpdates(ctx); n > 0 {
				s.log.Info("automatische docker-updates eingereiht", "geräte", n)
			}
		}
	}
}
