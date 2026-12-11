package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// Lebenszyklus der Geräte: Inventarnummer, Kauf, Garantie. Gepflegt im Gerät oder per
// CSV-Import (Abgleich über Seriennummer, sonst Hostname); täglich prüft der Server die
// Garantie und meldet nahendes und erreichtes Ende über die Alarmkanäle.

// warrantySettings liest Vorwarnzeit und Alarm-Schalter (Standard 30 Tage, Alarme an).
func (s *Server) warrantySettings(ctx context.Context) (warnDays int, alerts bool) {
	warnDays, alerts = 30, true
	if v, _ := s.store.GetSetting(ctx, store.SettingWarrantyWarnDays); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			warnDays = n
		}
	}
	if v, _ := s.store.GetSetting(ctx, store.SettingWarrantyAlerts); v == "0" {
		alerts = false
	}
	return warnDays, alerts
}

func (s *Server) handleGetDeviceLifecycle(w http.ResponseWriter, r *http.Request) {
	l, err := s.store.GetDeviceLifecycle(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	warn, _ := s.warrantySettings(r.Context())
	if end, _ := store.ParseDate(l.WarrantyEnd); end != nil {
		l.WarrantyStatus = model.WarrantyStatusAt(end, time.Now(), warn)
	}
	s.writeJSON(w, http.StatusOK, l)
}

func trimLifecycle(l *model.DeviceLifecycle) error {
	l.AssetTag, l.Supplier, l.OrderRef = strings.TrimSpace(l.AssetTag), strings.TrimSpace(l.Supplier), strings.TrimSpace(l.OrderRef)
	l.Notes = strings.TrimSpace(l.Notes)
	if len(l.AssetTag) > 100 || len(l.Supplier) > 200 || len(l.OrderRef) > 200 || len(l.Notes) > 4000 {
		return fmt.Errorf("eingabe zu lang")
	}
	return nil
}

func (s *Server) handleSetDeviceLifecycle(w http.ResponseWriter, r *http.Request) {
	var l model.DeviceLifecycle
	if !s.decodeJSON(w, r, &l) {
		return
	}
	l.DeviceID = chi.URLParam(r, "id")
	if _, err := s.store.GetDevice(r.Context(), l.DeviceID); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if err := trimLifecycle(&l); err != nil {
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SaveDeviceLifecycle(r.Context(), l); err != nil {
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.handleGetDeviceLifecycle(w, r)
}

// --- CSV-Import ---

// lifecycleColumns ordnet Spaltenüberschriften (deutsch/englisch, ohne Groß-/Klein-
// schreibung, Leer- und Sonderzeichen) den Feldern zu.
var lifecycleColumns = map[string]string{
	"serial": "serial", "serialnumber": "serial", "seriennummer": "serial", "seriennr": "serial", "sn": "serial", "servicetag": "serial",
	"hostname": "hostname", "host": "hostname", "gerät": "hostname", "geraet": "hostname", "computername": "hostname", "name": "hostname",
	"assettag": "asset_tag", "asset": "asset_tag", "inventarnummer": "asset_tag", "inventarnr": "asset_tag", "inventar": "asset_tag",
	"purchasedate": "purchase_date", "kaufdatum": "purchase_date", "gekauft": "purchase_date", "shipdate": "purchase_date", "lieferdatum": "purchase_date",
	"warrantyend": "warranty_end", "garantieende": "warranty_end", "garantiebis": "warranty_end", "warrantyenddate": "warranty_end", "warrantyexpiration": "warranty_end", "enddate": "warranty_end",
	"supplier": "supplier", "lieferant": "supplier", "vendor": "supplier", "händler": "supplier", "haendler": "supplier",
	"orderref": "order_ref", "ordernumber": "order_ref", "bestellnummer": "order_ref", "bestellung": "order_ref", "auftrag": "order_ref", "rechnung": "order_ref", "invoice": "order_ref",
	"notes": "notes", "notiz": "notes", "notizen": "notes", "bemerkung": "notes",
}

func normHeader(h string) string {
	h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
	var b strings.Builder
	for _, r := range h {
		if r == ' ' || r == '_' || r == '-' || r == '.' || r == '/' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

type lifecycleImportRow struct {
	Line     int               `json:"line"`
	DeviceID string            `json:"device_id,omitempty"`
	Hostname string            `json:"hostname,omitempty"`
	Key      string            `json:"key"`
	Changes  map[string]string `json:"changes,omitempty"`
	Error    string            `json:"error,omitempty"`
}

type lifecycleImportResult struct {
	Columns   []string             `json:"columns"`
	Matched   []lifecycleImportRow `json:"matched"`
	Unmatched []lifecycleImportRow `json:"unmatched"`
	Errors    []lifecycleImportRow `json:"errors"`
	Applied   bool                 `json:"applied"`
}

// handleImportLifecycle gleicht eine CSV mit den Geräten ab. dry_run zeigt nur, was sich
// ändern würde. Leere Zellen lassen vorhandene Werte stehen.
func (s *Server) handleImportLifecycle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CSV    string `json:"csv"`
		DryRun bool   `json:"dry_run"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	res, err := s.importLifecycle(r.Context(), req.CSV, req.DryRun)
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) importLifecycle(ctx context.Context, data string, dryRun bool) (*lifecycleImportResult, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	first, _, _ := strings.Cut(data, "\n")
	cr := csv.NewReader(strings.NewReader(data))
	if strings.Count(first, ";") > strings.Count(first, ",") { // Excel (deutsch)
		cr.Comma = ';'
	} else if strings.Count(first, "\t") > strings.Count(first, ",") {
		cr.Comma = '\t'
	}
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("csv ohne kopfzeile")
	}
	cols := make([]string, len(header))
	res := &lifecycleImportResult{Matched: []lifecycleImportRow{}, Unmatched: []lifecycleImportRow{}, Errors: []lifecycleImportRow{}}
	hasKey := false
	for i, h := range header {
		cols[i] = lifecycleColumns[normHeader(h)]
		if cols[i] != "" {
			res.Columns = append(res.Columns, cols[i])
		}
		if cols[i] == "serial" || cols[i] == "hostname" {
			hasKey = true
		}
	}
	if !hasKey {
		return nil, fmt.Errorf("die csv braucht eine spalte für seriennummer oder hostname")
	}

	keys, err := s.store.ListDeviceMatchKeys(ctx)
	if err != nil {
		return nil, err
	}
	sites, unrestricted := s.allowedSites(ctx)
	bySerial, byHost := map[string][]store.DeviceMatchKeys{}, map[string][]store.DeviceMatchKeys{}
	for _, k := range keys {
		if !unrestricted && (k.SiteID == "" || !sites[k.SiteID]) {
			continue // Daten-Scope
		}
		if sn := strings.ToLower(strings.TrimSpace(k.Serial)); sn != "" {
			bySerial[sn] = append(bySerial[sn], k)
		}
		if h := strings.ToLower(strings.TrimSpace(k.Hostname)); h != "" {
			byHost[h] = append(byHost[h], k)
		}
	}

	line := 1
	const maxRows = 20000
	for {
		rec, err := cr.Read()
		line++
		if err == io.EOF {
			break
		}
		if err != nil {
			res.Errors = append(res.Errors, lifecycleImportRow{Line: line, Error: err.Error()})
			continue
		}
		if line > maxRows+1 {
			return nil, fmt.Errorf("höchstens %d zeilen je import", maxRows)
		}
		vals := map[string]string{}
		for i, v := range rec {
			if i < len(cols) && cols[i] != "" {
				if v = strings.TrimSpace(v); v != "" {
					vals[cols[i]] = v
				}
			}
		}
		if len(vals) == 0 {
			continue // leere Zeile
		}
		row := lifecycleImportRow{Line: line, Key: vals["serial"]}
		if row.Key == "" {
			row.Key = vals["hostname"]
		}
		var cand []store.DeviceMatchKeys
		if sn := strings.ToLower(vals["serial"]); sn != "" {
			cand = bySerial[sn]
		}
		if len(cand) == 0 && vals["hostname"] != "" {
			cand = byHost[strings.ToLower(vals["hostname"])]
		}
		if len(cand) != 1 {
			if len(cand) > 1 {
				row.Error = "mehrdeutig – mehrere Geräte passen"
				res.Errors = append(res.Errors, row)
			} else {
				res.Unmatched = append(res.Unmatched, row)
			}
			continue
		}
		row.DeviceID, row.Hostname = cand[0].ID, cand[0].Hostname
		cur, err := s.store.GetDeviceLifecycle(ctx, row.DeviceID)
		if err != nil {
			return nil, err
		}
		next := cur
		row.Changes = map[string]string{}
		set := func(field string, dst *string, date bool) error {
			v, ok := vals[field]
			if !ok {
				return nil
			}
			if date {
				t, err := store.ParseDate(v)
				if err != nil {
					return err
				}
				v = t.Format("2006-01-02")
			}
			if v != *dst {
				row.Changes[field] = v
				*dst = v
			}
			return nil
		}
		for _, f := range []struct {
			name string
			dst  *string
			date bool
		}{{"asset_tag", &next.AssetTag, false}, {"purchase_date", &next.PurchaseDate, true}, {"warranty_end", &next.WarrantyEnd, true},
			{"supplier", &next.Supplier, false}, {"order_ref", &next.OrderRef, false}, {"notes", &next.Notes, false}} {
			if err := set(f.name, f.dst, f.date); err != nil {
				row.Error = err.Error()
				break
			}
		}
		if row.Error == "" {
			row.Error = func() string {
				if err := trimLifecycle(&next); err != nil {
					return err.Error()
				}
				return ""
			}()
		}
		if row.Error != "" {
			row.Changes = nil
			res.Errors = append(res.Errors, row)
			continue
		}
		if len(row.Changes) > 0 && !dryRun {
			if err := s.store.SaveDeviceLifecycle(ctx, next); err != nil {
				row.Error = err.Error()
				res.Errors = append(res.Errors, row)
				continue
			}
		}
		res.Matched = append(res.Matched, row)
	}
	res.Applied = !dryRun
	return res, nil
}

// --- Tägliche Prüfung ---

// CheckWarranties meldet Geräte, deren Garantie bald endet oder abgelaufen ist – je
// Status einmal. Wird die Garantie verlängert, beginnt es von vorn.
func (s *Server) CheckWarranties(ctx context.Context, now time.Time) (notified int) {
	warn, alerts := s.warrantySettings(ctx)
	entries, err := s.store.ListWarranties(ctx)
	if err != nil {
		s.log.Error("garantie-prüfung", "err", err)
		return 0
	}
	for _, e := range entries {
		end := e.WarrantyEnd
		st := model.WarrantyStatusAt(&end, now, warn)
		if st == model.WarrantyOK {
			if e.AlertedStatus != "" {
				_ = s.store.SetWarrantyAlerted(ctx, e.DeviceID, "")
			}
			continue
		}
		if st == e.AlertedStatus {
			continue
		}
		if alerts {
			d, err := s.store.GetDevice(ctx, e.DeviceID)
			if err != nil {
				continue
			}
			date := end.UTC().Format("02.01.2006")
			sev, subject := "warning", fmt.Sprintf("[Roster] Garantie endet bald: %s", d.Hostname)
			body := fmt.Sprintf("Die Garantie von %q (%s %s, Seriennr. %s) endet am %s.", d.Hostname, d.Vendor, d.Model, d.Serial, date)
			if st == model.WarrantyExpired {
				sev, subject = "critical", fmt.Sprintf("[Roster] Garantie abgelaufen: %s", d.Hostname)
				body = fmt.Sprintf("Die Garantie von %q (%s %s, Seriennr. %s) ist seit %s abgelaufen. Verlängern oder Ersatz einplanen.", d.Hostname, d.Vendor, d.Model, d.Serial, date)
			}
			s.dispatchDeviceAlert(ctx, d, sev, subject, body)
			notified++
		}
		_ = s.store.SetWarrantyAlerted(ctx, e.DeviceID, st)
	}
	return notified
}

// RunWarrantyLoop prüft Garantien und Lizenzen kurz nach dem Start und danach alle 6 Stunden (der Statuswechsel
// fällt auf den Tag; öfter zu prüfen kostet nichts, Meldungen gibt es je Status einmal).
func (s *Server) RunWarrantyLoop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(4 * time.Minute):
	}
	s.CheckWarranties(ctx, time.Now().In(s.location(ctx)))
	s.CheckLicenses(ctx, time.Now().In(s.location(ctx)))
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.CheckWarranties(ctx, time.Now().In(s.location(ctx)))
			s.CheckLicenses(ctx, time.Now().In(s.location(ctx)))
		}
	}
}
