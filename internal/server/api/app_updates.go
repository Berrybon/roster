package api

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/store"
)

// Programme anderer Hersteller (Chrome, Firefox, 7-Zip …) aktuell halten: Der
// Windows-Agent meldet über winget/Chocolatey, was veraltet ist; der Server zeigt es
// flottenweit, aktualisiert auf Knopfdruck und – wenn eingeschaltet – täglich
// automatisch, mit Freigabeliste und Ausnahmen.

const settingAppUpdates = "app_updates_auto"

type appUpdateSettings struct {
	Enabled bool     `json:"enabled"`
	Time    string   `json:"time"`    // HH:MM in der Server-Zeitzone
	Include []string `json:"include"` // leer = alle
	Exclude []string `json:"exclude"`
}

var hhmm = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func (s *Server) appUpdateSettings(ctx context.Context) appUpdateSettings {
	c := appUpdateSettings{Time: "02:00"}
	if raw, _ := s.store.GetSetting(ctx, settingAppUpdates); raw != "" {
		_ = json.Unmarshal([]byte(raw), &c)
	}
	if !hhmm.MatchString(c.Time) {
		c.Time = "02:00"
	}
	if c.Include == nil {
		c.Include = []string{}
	}
	if c.Exclude == nil {
		c.Exclude = []string{}
	}
	return c
}

// appSelected: fällt das Programm unter die Automatik?
func (c appUpdateSettings) appSelected(id, name string) bool {
	if store.MatchAppPattern(c.Exclude, id, name) {
		return false
	}
	return len(c.Include) == 0 || store.MatchAppPattern(c.Include, id, name)
}

// GET /app-updates → je Programm Geräteanzahl (im Daten-Scope) + Automatik-Einstellung.
func (s *Server) handleListAppUpdates(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.AppUpdateDevices(r.Context(), "", "", "", s.scopeFilter(r))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"apps": store.GroupAppUpdates(list), "settings": s.appUpdateSettings(r.Context())})
}

// GET /app-updates/devices?manager=&id= → Geräte mit diesem Programm.
func (s *Server) handleAppUpdateDevices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("manager") == "" || q.Get("id") == "" {
		s.writeErr(w, http.StatusBadRequest, "manager und id angeben")
		return
	}
	list, err := s.store.AppUpdateDevices(r.Context(), q.Get("manager"), q.Get("id"), "", s.scopeFilter(r))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, list)
}

// GET /devices/{id}/app-updates
func (s *Server) handleDeviceAppUpdates(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if s.denyDevice(w, r, id) {
		return
	}
	list, err := s.store.AppUpdateDevices(r.Context(), "", "", id, nil)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, list)
}

// POST /app-updates/install {device_id?, manager?, id?}
//   - device_id + manager/id: dieses Programm auf diesem Gerät
//   - nur device_id: alle veralteten Programme dieses Geräts
//   - nur manager/id: dieses Programm auf allen Geräten im eigenen Bereich
func (s *Server) handleInstallAppUpdates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceID string `json:"device_id"`
		Manager  string `json:"manager"`
		ID       string `json:"id"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.DeviceID == "" && (req.Manager == "" || req.ID == "") {
		s.writeErr(w, http.StatusBadRequest, "Gerät oder Programm angeben")
		return
	}
	if req.DeviceID != "" && s.denyDevice(w, r, req.DeviceID) {
		return
	}
	list, err := s.store.AppUpdateDevices(r.Context(), req.Manager, req.ID, req.DeviceID, s.scopeFilter(r))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if len(list) == 0 {
		s.writeErr(w, http.StatusBadRequest, "keine passenden veralteten Programme")
		return
	}
	n := s.queueAppUpdates(r.Context(), list, "Programme aktualisieren")
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": n})
}

// queueAppUpdates reiht je Gerät einen update_apps-Befehl ein; Geräte mit einem noch
// offenen Programm-Update werden übersprungen. Liefert die Anzahl eingereihter Geräte.
func (s *Server) queueAppUpdates(ctx context.Context, list []store.AppUpdateDevice, label string) int {
	byDev := map[string][]map[string]any{}
	var order []string
	names := map[string][]string{}
	for _, d := range list {
		if _, ok := byDev[d.DeviceID]; !ok {
			order = append(order, d.DeviceID)
		}
		byDev[d.DeviceID] = append(byDev[d.DeviceID], map[string]any{"manager": d.Manager, "id": d.ID})
		names[d.DeviceID] = append(names[d.DeviceID], d.Name)
	}
	n := 0
	for _, dev := range order {
		if open, _ := s.store.HasOpenCommand(ctx, dev, "update_apps"); open {
			continue
		}
		l := label + ": " + strings.Join(names[dev], ", ")
		if len(l) > 200 {
			l = l[:197] + "…"
		}
		if _, err := s.queueCommand(ctx, dev, "update_apps", l, map[string]any{"apps": byDev[dev]}); err == nil {
			n++
		}
	}
	return n
}

// GET /settings/app-updates
func (s *Server) handleGetAppUpdateSettings(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, s.appUpdateSettings(r.Context()))
}

// PUT /settings/app-updates
func (s *Server) handleSetAppUpdateSettings(w http.ResponseWriter, r *http.Request) {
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
	if err := s.store.SetSetting(r.Context(), settingAppUpdates, string(b)); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	// Ist die Uhrzeit heute schon vorbei, startet die Automatik erst morgen – sonst
	// würde das Einschalten am Nachmittag sofort Programme mitten im Arbeitstag
	// aktualisieren (und z. B. den Browser neu starten).
	if now := time.Now().In(s.location(r.Context())); c.Enabled && now.Format("15:04") >= c.Time {
		_ = s.store.SetSetting(r.Context(), settingAppUpdates+"_last", now.Format("2006-01-02"))
	}
	s.writeJSON(w, http.StatusOK, c)
}

// RunAppUpdates reiht für alle Geräte die freigegebenen Programm-Updates ein
// (Automatik). Liefert die Anzahl Geräte.
func (s *Server) RunAppUpdates(ctx context.Context) int {
	c := s.appUpdateSettings(ctx)
	list, err := s.store.AppUpdateDevices(ctx, "", "", "", nil)
	if err != nil {
		s.log.Warn("programm-updates lesen", "err", err)
		return 0
	}
	var sel []store.AppUpdateDevice
	for _, d := range list {
		if c.appSelected(d.ID, d.Name) {
			sel = append(sel, d)
		}
	}
	return s.queueAppUpdates(ctx, sel, "Automatische Programm-Updates")
}

// RunAppUpdateLoop startet die Automatik einmal täglich zur eingestellten Uhrzeit.
func (s *Server) RunAppUpdateLoop(ctx context.Context) {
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
			c := s.appUpdateSettings(ctx)
			if !c.Enabled || day == lastDay || now.Format("15:04") < c.Time {
				continue
			}
			lastDay = day
			// Nach einem Neustart am selben Tag nicht noch einmal (offene Befehle würden
			// ohnehin übersprungen, erledigte aber erneut eingereiht).
			if last, _ := s.store.GetSetting(ctx, settingAppUpdates+"_last"); last == day {
				continue
			}
			_ = s.store.SetSetting(ctx, settingAppUpdates+"_last", day)
			if n := s.RunAppUpdates(ctx); n > 0 {
				s.log.Info("automatische programm-updates eingereiht", "geräte", n)
			}
		}
	}
}

// cleanPatterns entfernt leere und überlange Muster (höchstens 200).
func cleanPatterns(in []string) []string {
	out := []string{}
	for _, p := range in {
		if p = strings.TrimSpace(p); p != "" && len(p) <= 200 {
			out = append(out, p)
		}
	}
	if len(out) > 200 {
		out = out[:200]
	}
	return out
}
