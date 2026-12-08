package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/alert"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// Software-Lizenzen: gekaufte Plätze gegen die tatsächlich installierte Software.
// Lesen mit „Geräte“ (Zählung im eigenen Daten-Scope), Pflege in den Einstellungen.

// licenseStatus bewertet eine Lizenz: over (mehr Installationen als Plätze),
// expiring (Ablauf innerhalb der Vorwarnzeit), expired.
func licenseStatus(l *model.SoftwareLicense, installed int, now time.Time, warnDays int) []string {
	var st []string
	if l.Seats > 0 && installed > l.Seats {
		st = append(st, "over")
	}
	if end, _ := store.ParseDate(l.ExpiresAt); end != nil {
		switch model.WarrantyStatusAt(end, now, warnDays) {
		case model.WarrantyExpired:
			st = append(st, "expired")
		case model.WarrantySoon:
			st = append(st, "expiring")
		}
	}
	return st
}

func (s *Server) handleListLicenses(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListLicenses(r.Context())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	scope := s.scopeFilter(r)
	warn, _ := s.warrantySettings(r.Context())
	for i := range list {
		devs, err := s.store.LicenseDevices(r.Context(), &list[i], scope)
		if err != nil {
			s.mapStoreErr(w, err)
			return
		}
		list[i].Installed = len(devs)
		list[i].Status = licenseStatus(&list[i], len(devs), time.Now(), warn)
	}
	s.writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleLicenseDevices(w http.ResponseWriter, r *http.Request) {
	l, err := s.store.GetLicense(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	devs, err := s.store.LicenseDevices(r.Context(), l, s.scopeFilter(r))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, devs)
}

// handleLicensePreview zeigt, welche Software ein Muster träfe (beim Anlegen).
func (s *Server) handleLicensePreview(w http.ResponseWriter, r *http.Request) {
	l := &model.SoftwareLicense{Pattern: r.URL.Query().Get("pattern"), Exclude: r.URL.Query().Get("exclude")}
	devs, err := s.store.LicenseDevices(r.Context(), l, s.scopeFilter(r))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	names := map[string]int{}
	for _, d := range devs {
		names[d.Software]++
	}
	type entry struct {
		Name    string `json:"name"`
		Devices int    `json:"devices"`
	}
	out := []entry{}
	for n, c := range names {
		out = append(out, entry{n, c})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Devices > out[j].Devices || (out[i].Devices == out[j].Devices && out[i].Name < out[j].Name)
	})
	if len(out) > 50 {
		out = out[:50]
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"devices": len(devs), "software": out})
}

func (s *Server) saveLicense(w http.ResponseWriter, r *http.Request, id string) {
	var l model.SoftwareLicense
	if !s.decodeJSON(w, r, &l) {
		return
	}
	l.ID = id
	l.Name, l.Pattern, l.Exclude = strings.TrimSpace(l.Name), strings.TrimSpace(l.Pattern), strings.TrimSpace(l.Exclude)
	l.Supplier, l.OrderRef, l.Notes = strings.TrimSpace(l.Supplier), strings.TrimSpace(l.OrderRef), strings.TrimSpace(l.Notes)
	switch {
	case l.Name == "" || len(l.Name) > 200:
		s.writeErr(w, http.StatusBadRequest, "name fehlt oder ist zu lang")
		return
	case len(store.LicensePatterns(l.Pattern)) == 0 || len(l.Pattern) > 500 || len(l.Exclude) > 500:
		s.writeErr(w, http.StatusBadRequest, "suchmuster für die software fehlt")
		return
	case l.Seats < 0 || l.Seats > 1_000_000:
		s.writeErr(w, http.StatusBadRequest, "ungültige anzahl lizenzen")
		return
	case len(l.Supplier) > 200 || len(l.OrderRef) > 200 || len(l.Notes) > 4000:
		s.writeErr(w, http.StatusBadRequest, "eingabe zu lang")
		return
	}
	if err := s.store.SaveLicense(r.Context(), &l); err != nil {
		if err == store.ErrNotFound {
			s.mapStoreErr(w, err)
			return
		}
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := s.store.GetLicense(r.Context(), l.ID)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleCreateLicense(w http.ResponseWriter, r *http.Request) { s.saveLicense(w, r, "") }
func (s *Server) handleUpdateLicense(w http.ResponseWriter, r *http.Request) {
	s.saveLicense(w, r, chi.URLParam(r, "id"))
}

func (s *Server) handleDeleteLicense(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteLicense(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CheckLicenses meldet Über-Lizenzierung und Ablauf über die globalen Alarmkanäle – je
// Statuskombination einmal; ist wieder alles in Ordnung, beginnt es von vorn.
func (s *Server) CheckLicenses(ctx context.Context, now time.Time) (notified int) {
	list, err := s.store.ListLicenses(ctx)
	if err != nil {
		s.log.Error("lizenz-prüfung", "err", err)
		return 0
	}
	warn, alerts := s.warrantySettings(ctx)
	for i := range list {
		l := &list[i]
		n, err := s.store.LicenseInstallCount(ctx, l)
		if err != nil {
			continue
		}
		st := strings.Join(licenseStatus(l, n, now, warn), ",")
		prev, err := s.store.LicenseAlerted(ctx, l.ID)
		if err != nil || st == prev {
			continue
		}
		if st != "" && alerts {
			var parts []string
			sev := "warning"
			for _, x := range strings.Split(st, ",") {
				switch x {
				case "over":
					parts = append(parts, fmt.Sprintf("auf %d Geräten installiert, aber nur %d Lizenzen gekauft", n, l.Seats))
				case "expiring":
					parts = append(parts, "läuft am "+l.ExpiresAt+" ab")
				case "expired":
					parts = append(parts, "ist seit "+l.ExpiresAt+" abgelaufen")
					sev = "critical"
				}
			}
			s.dispatchGlobalAlert(ctx, sev, "[Roster] Lizenz: "+l.Name, fmt.Sprintf("Die Lizenz %q %s.", l.Name, strings.Join(parts, " und ")))
			notified++
		}
		_ = s.store.SetLicenseAlerted(ctx, l.ID, st)
	}
	return notified
}

// dispatchGlobalAlert verschickt eine Meldung ohne Gerätebezug an die globalen Kanäle.
func (s *Server) dispatchGlobalAlert(ctx context.Context, severity, subject, body string) {
	if cfg, err := s.store.GetAlertConfig(ctx); err != nil || !cfg.Enabled {
		return
	}
	channels, err := s.store.GlobalAlertChannels(ctx)
	if err != nil {
		return
	}
	for _, ch := range channels {
		if severityRank(severity) < severityRank(ch.MinSeverity) {
			continue
		}
		alert.Dispatch(s.log, ch, alert.Notification{Subject: subject, Body: body})
	}
}
