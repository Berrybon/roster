package api

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

func TestWarrantyStatusAt(t *testing.T) {
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	d := func(s string) *time.Time { t, _ := store.ParseDate(s); return t }
	for _, c := range []struct {
		end  *time.Time
		want string
	}{
		{nil, ""}, {d("2026-12-08"), model.WarrantySoon}, {d("2026-12-07"), model.WarrantyExpired},
		{d("2027-01-07"), model.WarrantySoon}, {d("2027-01-08"), model.WarrantyOK},
	} {
		if got := model.WarrantyStatusAt(c.end, now, 30); got != c.want {
			t.Errorf("%v: %q, erwartet %q", c.end, got, c.want)
		}
	}
}

func TestLifecycleImportAndAlerts(t *testing.T) {
	st, err := store.Open(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.CreateClient(ctx, &model.Client{ID: "c1", Name: "K"}))
	must(st.CreateSite(ctx, &model.Site{ID: "sA", ClientID: "c1", Name: "A"}))
	must(st.CreateSite(ctx, &model.Site{ID: "sB", ClientID: "c1", Name: "B"}))
	mk := func(id, host, serial, site string) {
		must(st.CreateDevice(ctx, &model.Device{ID: id, Hostname: host, Serial: serial}, auth.HashToken(id)))
		_, err := st.DB().ExecContext(ctx, st.Rebind(`UPDATE devices SET serial=? WHERE id=?`), serial, id)
		must(err)
		must(st.SetDeviceSite(ctx, id, &site))
	}
	mk("d1", "pc-1", "ABC123", "sA")
	mk("d2", "pc-2", "", "sA")
	mk("d3", "pc-3", "DUP", "sA")
	mk("d4", "pc-4", "DUP", "sA")
	mk("d5", "pc-5", "XYZ", "sB")
	s := &Server{store: st, cfg: config.Config{OfflineAfter: time.Hour}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	csv := "\ufeffSeriennummer;Hostname;Inventarnummer;Kaufdatum;Garantie bis;Lieferant\n" +
		"abc123;;INV-001;03.02.2024;2027-02-03;Bechtle\n" + // Seriennr. ohne Groß-/Kleinschreibung
		";PC-2;INV-002;;31.12.2026;\n" + // Hostname
		"DUP;;INV-X;;;\n" + // mehrdeutig
		"NOPE;;INV-9;;;\n" + // unbekannt
		"ABC123;;;kaputt;;\n" // Datum unlesbar
	res, err := s.importLifecycle(ctx, csv, true)
	must(err)
	if len(res.Matched) != 2 || len(res.Unmatched) != 1 || len(res.Errors) != 2 || res.Applied {
		t.Fatalf("probelauf: %+v", res)
	}
	if l, _ := st.GetDeviceLifecycle(ctx, "d1"); l.AssetTag != "" {
		t.Fatal("probelauf hat gespeichert")
	}
	_, err = s.importLifecycle(ctx, csv, false)
	must(err)
	l1, _ := st.GetDeviceLifecycle(ctx, "d1")
	if l1.AssetTag != "INV-001" || l1.PurchaseDate != "2024-02-03" || l1.WarrantyEnd != "2027-02-03" || l1.Supplier != "Bechtle" {
		t.Fatalf("d1: %+v", l1)
	}
	// Leere Zellen lassen Werte stehen.
	_, err = s.importLifecycle(ctx, "serial,supplier\nABC123,\n", false)
	must(err)
	if l, _ := st.GetDeviceLifecycle(ctx, "d1"); l.Supplier != "Bechtle" {
		t.Fatalf("leere zelle überschrieb: %+v", l)
	}
	// Ohne Schlüsselspalte: Fehler.
	if _, err := s.importLifecycle(ctx, "foo,bar\n1,2\n", true); err == nil {
		t.Fatal("csv ohne schlüssel angenommen")
	}

	// Liste trägt Inventarnummer und Garantieende; Suche findet die Inventarnummer.
	d1, err := st.GetDevice(ctx, "d1")
	must(err)
	if d1.AssetTag != "INV-001" || d1.WarrantyEnd == nil || d1.WarrantyEnd.Format("2006-01-02") != "2027-02-03" {
		t.Fatalf("gerät: tag=%q end=%v", d1.AssetTag, d1.WarrantyEnd)
	}
	if found, err := st.SearchDevices(ctx, "inv-002"); err != nil || len(found) != 1 || found[0].ID != "d2" {
		t.Fatalf("suche: %v %v", found, err)
	}

	// Alarme: d2 (31.12.2026) ist am 08.12. „bald“, d1 (03.02.2027) ok.
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	if n := s.CheckWarranties(ctx, now); n != 1 {
		t.Fatalf("erste prüfung: %d meldungen", n)
	}
	if n := s.CheckWarranties(ctx, now); n != 0 {
		t.Fatalf("wiederholt gemeldet: %d", n)
	}
	if n := s.CheckWarranties(ctx, time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)); n != 2 { // d2 abgelaufen, d1 bald
		t.Fatalf("nach ablauf: %d", n)
	}
	// Verlängert → Merker zurück, später neue Meldung möglich.
	l2, _ := st.GetDeviceLifecycle(ctx, "d2")
	l2.WarrantyEnd = "2029-12-31"
	must(st.SaveDeviceLifecycle(ctx, l2))
	if n := s.CheckWarranties(ctx, time.Date(2029, 12, 20, 9, 0, 0, 0, time.UTC)); n != 2 {
		t.Fatalf("nach verlängerung: %d", n)
	}
}
