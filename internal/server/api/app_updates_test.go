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
	"github.com/boonkerz/roster/internal/shared"
)

func TestMatchAppPattern(t *testing.T) {
	cases := []struct {
		pats     []string
		id, name string
		want     bool
	}{
		{[]string{"Google.Chrome"}, "Google.Chrome", "Google Chrome", true},
		{[]string{"google.*"}, "Google.Chrome", "x", true},
		{[]string{"*firefox*"}, "Mozilla.Firefox.de", "Mozilla Firefox", true},
		{[]string{"chrome"}, "Google.Chrome", "Google Chrome", false}, // ohne * ganz
		{[]string{"7zip.7zip", " "}, "7zip.7zip", "7-Zip", true},
		{nil, "a", "b", false},
	}
	for _, c := range cases {
		if got := store.MatchAppPattern(c.pats, c.id, c.name); got != c.want {
			t.Errorf("%v %s: %v", c.pats, c.id, got)
		}
	}
}

func TestAppUpdates(t *testing.T) {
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
	chrome := shared.AppUpdate{Manager: "winget", ID: "Google.Chrome", Name: "Google Chrome", Version: "120", Available: "131"}
	zip := shared.AppUpdate{Manager: "winget", ID: "7zip.7zip", Name: "7-Zip", Version: "22", Available: "24"}
	vlc := shared.AppUpdate{Manager: "choco", ID: "vlc", Name: "vlc", Version: "3.0.18", Available: "3.0.21"}
	inv := func(apps ...shared.AppUpdate) shared.Inventory {
		return shared.Inventory{Hostname: "x", OSUpdates: &shared.OSUpdateInfo{CheckedAt: time.Now(), Apps: apps, AppsChecked: true}}
	}
	for id, site := range map[string]string{"w1": "sA", "w2": "sA", "w3": "sB", "old": "sB"} {
		must(st.CreateDevice(ctx, &model.Device{ID: id, Hostname: "pc-" + id}, auth.HashToken(id)))
		site := site
		must(st.SetDeviceSite(ctx, id, &site))
	}
	must(st.UpdateInventory(ctx, "w1", inv(chrome, zip)))
	must(st.UpdateInventory(ctx, "w2", inv(chrome)))
	must(st.UpdateInventory(ctx, "w3", inv(chrome, vlc)))
	// Älterer Agent ohne App-Prüfung: Einträge bleiben, wie sie sind (hier: keine).
	must(st.UpdateInventory(ctx, "old", shared.Inventory{Hostname: "old", OSUpdates: &shared.OSUpdateInfo{CheckedAt: time.Now()}}))
	// Erneute Meldung ersetzt die Liste.
	must(st.UpdateInventory(ctx, "w2", inv(chrome)))

	for _, u := range []struct {
		id   string
		role model.Role
	}{{"admin", model.RoleAdmin}, {"tech", model.RoleTech}} {
		must(st.CreateUser(ctx, &model.User{ID: u.id, Username: u.id, Role: u.role, AuthSource: model.AuthLocal}))
		must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t-" + u.id, UserID: u.id, Label: "x"}, auth.HashToken("tok-"+u.id)))
	}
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
	var res struct {
		Apps []store.AppUpdateGroup `json:"apps"`
	}
	_, body := call("admin", "GET", "/api/v1/app-updates", "")
	must(json.Unmarshal([]byte(body), &res))
	if len(res.Apps) != 3 || res.Apps[0].ID != "Google.Chrome" || res.Apps[0].Devices != 3 {
		t.Fatalf("admin: %s", body)
	}
	_, body = call("tech", "GET", "/api/v1/app-updates", "")
	must(json.Unmarshal([]byte(body), &res))
	if len(res.Apps) != 2 || res.Apps[0].Devices != 1 {
		t.Fatalf("techniker (nur B): %s", body)
	}

	// Techniker: Chrome überall → nur w3 (sein Bereich); fremdes Gerät verboten.
	if code, body := call("tech", "POST", "/api/v1/app-updates/install", `{"manager":"winget","id":"Google.Chrome"}`); code != 201 || !strings.Contains(body, `"queued":1`) {
		t.Fatalf("tech install: %d %s", code, body)
	}
	if code, _ := call("tech", "POST", "/api/v1/app-updates/install", `{"device_id":"w1"}`); code != 403 {
		t.Fatalf("fremdes gerät: %d", code)
	}
	// Erneut: w3 hat noch einen offenen Befehl → übersprungen.
	if _, body := call("tech", "POST", "/api/v1/app-updates/install", `{"device_id":"w3"}`); !strings.Contains(body, `"queued":0`) {
		t.Fatalf("offener befehl: %s", body)
	}
	cmds, err := st.PendingCommands(ctx, "w3")
	must(err)
	if len(cmds) != 1 || cmds[0].Type != "update_apps" {
		t.Fatalf("w3: %+v", cmds)
	}
	apps, _ := cmds[0].Payload["apps"].([]any)
	if len(apps) != 1 || apps[0].(map[string]any)["id"] != "Google.Chrome" {
		t.Fatalf("payload: %+v", cmds[0].Payload)
	}

	// Einstellungen: nur Admin, Uhrzeit geprüft.
	if code, _ := call("tech", "PUT", "/api/v1/settings/app-updates", `{"enabled":true,"time":"03:00"}`); code != 403 {
		t.Fatalf("tech settings: %d", code)
	}
	if code, _ := call("admin", "PUT", "/api/v1/settings/app-updates", `{"enabled":true,"time":"25:00"}`); code != 400 {
		t.Fatalf("uhrzeit: %d", code)
	}
	if code, body := call("admin", "PUT", "/api/v1/settings/app-updates", `{"enabled":true,"time":"03:00","include":[],"exclude":["google.*"," "]}`); code != 200 || !strings.Contains(body, `"exclude":["google.*"]`) {
		t.Fatalf("settings: %d %s", code, body)
	}
	// Nach dem Speichern um 23:59 o. ä. darf die Automatik heute nicht mehr loslaufen:
	// bei Uhrzeit 00:00 ist „heute schon vorbei“ immer wahr.
	if code, _ := call("admin", "PUT", "/api/v1/settings/app-updates", `{"enabled":true,"time":"00:00","exclude":["google.*"]}`); code != 200 {
		t.Fatalf("settings 00:00: %d", code)
	}
	if last, _ := st.GetSetting(ctx, settingAppUpdates+"_last"); last != time.Now().In(s.location(ctx)).Format("2006-01-02") {
		t.Fatalf("automatik würde heute noch starten: last=%q", last)
	}
	// Automatik: Chrome ausgenommen → w1 (7-Zip) und w3 (vlc; Chrome-Befehl noch offen,
	// das Gerät wird übersprungen). w2 hat nur Chrome.
	if n := s.RunAppUpdates(ctx); n != 1 {
		t.Fatalf("automatik: %d Geräte, erwartet 1 (w1)", n)
	}
	cmds, err = st.PendingCommands(ctx, "w1")
	must(err)
	if len(cmds) != 1 || !strings.Contains(cmds[0].Payload["label"].(string), "7-Zip") || strings.Contains(cmds[0].Payload["label"].(string), "Chrome") {
		t.Fatalf("w1: %+v", cmds)
	}
	if cmds, _ := st.PendingCommands(ctx, "w2"); len(cmds) != 0 {
		t.Fatalf("w2 (nur Chrome, ausgenommen): %+v", cmds)
	}
}
