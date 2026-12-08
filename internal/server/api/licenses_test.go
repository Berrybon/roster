package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

func TestLicensePatterns(t *testing.T) {
	got := store.LicensePatterns(" Microsoft Office*, visio ,,50%_x")
	want := []string{"microsoft office%", "%visio%", `%50\%\_x%`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
}

func TestLicenses(t *testing.T) {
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
	sw := map[string][]string{
		"d1": {"Microsoft Office Professional Plus 2021", "Microsoft Office Proofing Tools", "7-Zip"},
		"d2": {"Microsoft Office Professional Plus 2021"},
		"d3": {"Microsoft Office 365 ProPlus - de-de"},
		"d4": {"Microsoft Office Viewer"},
	}
	for id, names := range sw {
		must(st.CreateDevice(ctx, &model.Device{ID: id, Hostname: "pc-" + id}, auth.HashToken(id)))
		site := "sA"
		if id == "d3" {
			site = "sB"
		}
		must(st.SetDeviceSite(ctx, id, &site))
		for _, n := range names {
			_, err := st.DB().ExecContext(ctx, st.Rebind(`INSERT INTO software (device_id, name, version, publisher) VALUES (?, ?, '1', 'Microsoft')`), id, n)
			must(err)
		}
	}
	mkUser := func(id string, role model.Role) {
		must(st.CreateUser(ctx, &model.User{ID: id, Username: id, Role: role, AuthSource: model.AuthLocal}))
		must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t-" + id, UserID: id, Label: "x"}, auth.HashToken("tok-"+id)))
	}
	mkUser("admin", model.RoleAdmin)
	mkUser("tech", model.RoleTech)
	must(st.SetUserScope(ctx, "tech", nil, []string{"sB"}))
	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")
	call := func(user, method, path, body string) (int, string) {
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("Authorization", "Bearer tok-"+user)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	// Ohne Muster abgewiesen; Techniker darf nicht anlegen.
	if code, _ := call("admin", "POST", "/api/v1/licenses", `{"name":"Office"}`); code != 400 {
		t.Fatalf("ohne muster: %d", code)
	}
	if code, _ := call("tech", "POST", "/api/v1/licenses", `{"name":"Office","pattern":"office"}`); code != 403 {
		t.Fatalf("techniker legt an: %d", code)
	}
	// Vorschau: Office Pro + 365, Viewer ausgeschlossen, Proofing auch.
	code, body := call("admin", "GET", "/api/v1/licenses/preview?pattern=microsoft+office*&exclude=viewer,proofing", "")
	if code != 200 || !strings.Contains(body, `"devices":3`) || strings.Contains(body, "Viewer") {
		t.Fatalf("vorschau: %d %s", code, body)
	}
	code, body = call("admin", "POST", "/api/v1/licenses", `{"name":"Office","pattern":"microsoft office*","exclude":"viewer, proofing","seats":2,"expires_at":"2020-05-01"}`)
	if code != 200 {
		t.Fatalf("anlegen: %d %s", code, body)
	}
	var lic model.SoftwareLicense
	must(json.Unmarshal([]byte(body), &lic))

	_, body = call("admin", "GET", "/api/v1/licenses", "")
	var list []model.SoftwareLicense
	must(json.Unmarshal([]byte(body), &list))
	if len(list) != 1 || list[0].Installed != 3 || strings.Join(list[0].Status, ",") != "over,expired" {
		t.Fatalf("liste admin: %+v", list)
	}
	// Daten-Scope: Techniker sieht nur Standort B (ein Gerät, nicht über Plätze).
	_, body = call("tech", "GET", "/api/v1/licenses", "")
	must(json.Unmarshal([]byte(body), &list))
	if list[0].Installed != 1 || strings.Join(list[0].Status, ",") != "expired" {
		t.Fatalf("liste techniker: %+v", list)
	}
	_, body = call("tech", "GET", "/api/v1/licenses/"+lic.ID+"/devices", "")
	if !strings.Contains(body, "pc-d3") || strings.Contains(body, "pc-d1") {
		t.Fatalf("geräte techniker: %s", body)
	}
	// Prometheus führt die Lizenz.
	_, body = call("admin", "GET", "/api/v1/metrics", "")
	if !strings.Contains(body, `roster_license_installed{license_id="`+lic.ID+`",license="Office"} 3`) {
		t.Fatalf("metrics ohne lizenz")
	}
	// Alarm einmal je Status; nach Änderung (mehr Plätze, verlängert) zurückgesetzt.
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	if n := s.CheckLicenses(ctx, now); n != 1 {
		t.Fatalf("erste prüfung: %d", n)
	}
	if n := s.CheckLicenses(ctx, now); n != 0 {
		t.Fatalf("wiederholt: %d", n)
	}
	if code, body := call("admin", "PUT", "/api/v1/licenses/"+lic.ID, `{"name":"Office","pattern":"microsoft office*","exclude":"viewer, proofing","seats":5,"expires_at":"2030-01-01"}`); code != 200 {
		t.Fatalf("ändern: %d %s", code, body)
	}
	if n := s.CheckLicenses(ctx, now); n != 0 {
		t.Fatalf("nach behebung gemeldet: %d", n)
	}
	if code, _ := call("admin", "DELETE", "/api/v1/licenses/"+lic.ID, ""); code != 204 {
		t.Fatalf("löschen: %d", code)
	}
}
