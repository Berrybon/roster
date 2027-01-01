package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/server/store"
)

// Zentrale Zeitzone. Sie entscheidet, was "täglich 21:00" bedeutet – für die
// serverseitig geplanten Backups ebenso wie für die Tasks/Checks, die der Agent selbst
// plant (er bekommt den Namen im Policy-Bundle mitgeschickt). Ohne sie rechnete jedes
// Gerät in seiner eigenen Systemzeit, und derselbe Zeitplan liefe überall anders.
//
// Leer = wie bisher: der Server nimmt time.Local, der Agent seine eigene lokale Zone.

// location liefert die eingestellte Zone. Der Wert wird bei jedem Aufruf gelesen (ein
// Index-Treffer) und nur beim Auflösen gecacht, damit eine Änderung in den Einstellungen
// ohne Serverneustart greift.
func (s *Server) location(ctx context.Context) *time.Location {
	name := s.timezoneName(ctx)
	if name == "" {
		return time.Local
	}
	s.tzMu.RLock()
	if s.tzName == name && s.tzLoc != nil {
		loc := s.tzLoc
		s.tzMu.RUnlock()
		return loc
	}
	s.tzMu.RUnlock()

	loc, err := time.LoadLocation(name)
	if err != nil {
		// Unbekannter Name (z.B. Tippfehler): lieber weiterlaufen als Zeitpläne verlieren.
		s.log.Warn("zeitzone nicht auflösbar", "zone", name, "err", err)
		return time.Local
	}
	s.tzMu.Lock()
	s.tzName, s.tzLoc = name, loc
	s.tzMu.Unlock()
	return loc
}

// timezoneName liefert den eingestellten IANA-Namen ("" = nicht gesetzt).
func (s *Server) timezoneName(ctx context.Context) string {
	name, err := s.store.GetSetting(ctx, store.SettingTimezone)
	if err != nil {
		s.log.Error("zeitzone lesen", "err", err)
		return ""
	}
	return strings.TrimSpace(name)
}

type generalSettings struct {
	Timezone  string `json:"timezone"`             // "" = Systemzeit des jeweiligen Geräts
	ServerNow string `json:"server_now,omitempty"` // aktuelle Zeit in der wirksamen Zone (nur lesend)
	Effective string `json:"effective,omitempty"`  // tatsächlich verwendete Zone (Fallback sichtbar machen)
	// Support-Ende (EOL): Vorwarnzeit in Tagen und Alarm-Schalter.
	EOLWarnDays int  `json:"eol_warn_days"`
	EOLAlerts   bool `json:"eol_alerts"`
	// Garantie: Vorwarnzeit in Tagen und Alarm-Schalter.
	WarrantyWarnDays int  `json:"warranty_warn_days"`
	WarrantyAlerts   bool `json:"warranty_alerts"`
	// Erneute Bestätigung vor dem Terminal und deren Gültigkeit in Minuten.
	TerminalReauth        bool `json:"terminal_reauth"`
	TerminalReauthMinutes int  `json:"terminal_reauth_minutes"`
}

// generalSettingsPatch ist der Schreib-Body: nur gesetzte Felder werden geändert, damit
// die Zeitzonen-Karte und die EOL-Karte sich nicht gegenseitig überschreiben.
type generalSettingsPatch struct {
	Timezone    *string `json:"timezone"`
	EOLWarnDays *int    `json:"eol_warn_days"`
	EOLAlerts   *bool   `json:"eol_alerts"`

	WarrantyWarnDays *int  `json:"warranty_warn_days"`
	WarrantyAlerts   *bool `json:"warranty_alerts"`

	TerminalReauth        *bool `json:"terminal_reauth"`
	TerminalReauthMinutes *int  `json:"terminal_reauth_minutes"`
}

// handleGetGeneralSettings liefert die allgemeinen Einstellungen samt aktueller Serverzeit
// – so sieht man in der Oberfläche sofort, ob die Zone die gemeinte ist.
func (s *Server) handleGetGeneralSettings(w http.ResponseWriter, r *http.Request) {
	loc := s.location(r.Context())
	warn, alerts := s.eolSettings(r.Context())
	wWarn, wAlerts := s.warrantySettings(r.Context())
	reauthOn, reauthMins := s.terminalReauthSettings(r.Context())
	s.writeJSON(w, http.StatusOK, generalSettings{
		TerminalReauth:        reauthOn,
		TerminalReauthMinutes: reauthMins,
		WarrantyWarnDays:      wWarn,
		WarrantyAlerts:        wAlerts,
		Timezone:              s.timezoneName(r.Context()),
		ServerNow:             time.Now().In(loc).Format(time.RFC3339),
		Effective:             loc.String(),
		EOLWarnDays:           warn,
		EOLAlerts:             alerts,
	})
}

// handleSetGeneralSettings speichert die Zeitzone. Der Name wird geprüft, bevor er in die
// Datenbank geht – ein Tippfehler würde sonst still auf time.Local zurückfallen.
func (s *Server) handleSetGeneralSettings(w http.ResponseWriter, r *http.Request) {
	var req generalSettingsPatch
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Timezone != nil {
		name := strings.TrimSpace(*req.Timezone)
		if name != "" {
			if _, err := time.LoadLocation(name); err != nil {
				s.writeErr(w, http.StatusBadRequest, "unbekannte Zeitzone: "+name)
				return
			}
		}
		if err := s.store.SetSetting(r.Context(), store.SettingTimezone, name); err != nil {
			s.mapStoreErr(w, err)
			return
		}
		s.tzMu.Lock()
		s.tzName, s.tzLoc = "", nil // Cache verwerfen, nächster Zugriff löst neu auf
		s.tzMu.Unlock()
		s.log.Info("zeitzone gesetzt", "zone", name)
	}
	if req.EOLWarnDays != nil {
		if *req.EOLWarnDays < 0 || *req.EOLWarnDays > 3650 {
			s.writeErr(w, http.StatusBadRequest, "Vorwarnzeit muss zwischen 0 und 3650 Tagen liegen")
			return
		}
		if err := s.store.SetSetting(r.Context(), store.SettingEOLWarnDays, strconv.Itoa(*req.EOLWarnDays)); err != nil {
			s.mapStoreErr(w, err)
			return
		}
	}
	if req.EOLAlerts != nil {
		v := "1"
		if !*req.EOLAlerts {
			v = "0"
		}
		if err := s.store.SetSetting(r.Context(), store.SettingEOLAlerts, v); err != nil {
			s.mapStoreErr(w, err)
			return
		}
	}
	if req.WarrantyWarnDays != nil {
		if *req.WarrantyWarnDays < 0 || *req.WarrantyWarnDays > 3650 {
			s.writeErr(w, http.StatusBadRequest, "Vorwarnzeit muss zwischen 0 und 3650 Tagen liegen")
			return
		}
		if err := s.store.SetSetting(r.Context(), store.SettingWarrantyWarnDays, strconv.Itoa(*req.WarrantyWarnDays)); err != nil {
			s.mapStoreErr(w, err)
			return
		}
	}
	if req.WarrantyAlerts != nil {
		v := "1"
		if !*req.WarrantyAlerts {
			v = "0"
		}
		if err := s.store.SetSetting(r.Context(), store.SettingWarrantyAlerts, v); err != nil {
			s.mapStoreErr(w, err)
			return
		}
	}
	if req.TerminalReauthMinutes != nil {
		if *req.TerminalReauthMinutes < 1 || *req.TerminalReauthMinutes > 480 {
			s.writeErr(w, http.StatusBadRequest, "Gültigkeit muss zwischen 1 und 480 Minuten liegen")
			return
		}
		if err := s.store.SetSetting(r.Context(), store.SettingTerminalReauthMinutes, strconv.Itoa(*req.TerminalReauthMinutes)); err != nil {
			s.mapStoreErr(w, err)
			return
		}
	}
	if req.TerminalReauth != nil {
		v := "0"
		if *req.TerminalReauth {
			v = "1"
		}
		if err := s.store.SetSetting(r.Context(), store.SettingTerminalReauth, v); err != nil {
			s.mapStoreErr(w, err)
			return
		}
	}
	s.handleGetGeneralSettings(w, r)
}
