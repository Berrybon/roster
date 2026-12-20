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

func TestDockerUpdates(t *testing.T) {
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
	for id, site := range map[string]string{"d1": "sA", "d2": "sB"} {
		must(st.CreateDevice(ctx, &model.Device{ID: id, Hostname: "host-" + id}, auth.HashToken(id)))
		site := site
		must(st.SetDeviceSite(ctx, id, &site))
	}
	// d1: nginx (latest, Update), redis:7 (aktuell), app:1 (Update, Compose)
	must(st.ReplaceDockerImages(ctx, "d1", []shared.DockerImage{
		{Repository: "nginx", Tag: "latest", ImageID: "a", Update: "available"},
		{Repository: "redis", Tag: "7", ImageID: "b", Update: "current"},
		{Repository: "ghcr.io/org/app", Tag: "1", ImageID: "c", Update: "available"},
	}))
	must(st.ReplaceDockerContainers(ctx, "d1", []shared.DockerContainer{
		{ContainerID: "n1", Name: "web", Image: "nginx", State: "running"},
		{ContainerID: "r1", Name: "cache", Image: "redis:7", State: "running"},
		{ContainerID: "a1", Name: "app", Image: "ghcr.io/org/app:1", State: "running", Compose: "stack"},
	}))
	must(st.ReplaceDockerImages(ctx, "d2", []shared.DockerImage{{Repository: "nginx", Tag: "1.27", ImageID: "x", Update: "available"}}))
	must(st.ReplaceDockerContainers(ctx, "d2", []shared.DockerContainer{{ContainerID: "n2", Name: "proxy", Image: "docker.io/library/nginx:1.27", State: "running"}}))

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
		Containers []store.DockerUpdateTarget `json:"containers"`
	}
	_, body := call("admin", "GET", "/api/v1/docker-updates", "")
	must(json.Unmarshal([]byte(body), &res))
	if len(res.Containers) != 3 {
		t.Fatalf("admin: %s", body)
	}
	_, body = call("tech", "GET", "/api/v1/docker-updates", "")
	must(json.Unmarshal([]byte(body), &res))
	if len(res.Containers) != 1 || res.Containers[0].ContainerID != "n2" {
		t.Fatalf("techniker (nur B): %s", body)
	}
	// Techniker „alle“: nur d2; fremder Container (d1) wird nicht ausgewählt.
	if code, body := call("tech", "POST", "/api/v1/docker-updates/install", `{"all":true}`); code != 201 || !strings.Contains(body, `"queued":1`) {
		t.Fatalf("tech all: %d %s", code, body)
	}
	if code, _ := call("tech", "POST", "/api/v1/docker-updates/install", `{"devices":{"d1":["n1"]}}`); code != 400 {
		t.Fatalf("fremdes gerät: %d", code)
	}
	if code, _ := call("tech", "POST", "/api/v1/devices/d1/docker-update", `{"container_ids":["n1"]}`); code != 403 && code != 404 {
		t.Fatalf("fremdes gerät direkt: %d", code)
	}
	// Admin: gezielt zwei Container auf d1 → ein Befehl mit beiden.
	if code, body := call("admin", "POST", "/api/v1/docker-updates/install", `{"devices":{"d1":["n1","a1"]}}`); code != 201 || !strings.Contains(body, `"queued":1`) {
		t.Fatalf("admin gezielt: %d %s", code, body)
	}
	cmds, err := st.PendingCommands(ctx, "d1")
	must(err)
	if len(cmds) != 1 || cmds[0].Type != "docker_update" || len(cmds[0].Payload["containers"].([]any)) != 2 {
		t.Fatalf("befehl: %+v", cmds)
	}
	// Offener Befehl → übersprungen.
	if _, body := call("admin", "POST", "/api/v1/docker-updates/install", `{"devices":{"d1":["n1"]}}`); !strings.Contains(body, `"queued":0`) {
		t.Fatalf("offener befehl: %s", body)
	}
	// Direkt am Gerät, unbekannter Container → 400.
	if code, _ := call("admin", "POST", "/api/v1/devices/d1/docker-update", `{"container_ids":["zz"]}`); code != 400 {
		t.Fatalf("unbekannt: %d", code)
	}

	// Automatik: Ausnahme nginx:* → nur app auf d1 (offen → übersprungen), d2 proxy ausgenommen.
	c := appUpdateSettings{Enabled: true, Time: "03:00", Exclude: []string{"nginx*"}}
	if c.dockerSelected(store.DockerUpdateTarget{Image: "nginx:1.27", Name: "proxy"}) || !c.dockerSelected(store.DockerUpdateTarget{Image: "ghcr.io/org/app:1", Name: "app"}) {
		t.Fatal("muster")
	}
	if !(appUpdateSettings{Include: []string{"postgres*"}}).dockerSelected(store.DockerUpdateTarget{Image: "docker.io/library/postgres:18", Name: "db"}) {
		t.Error("Muster postgres* soll docker.io/library/postgres:18 treffen")
	}
	if code, _ := call("tech", "PUT", "/api/v1/settings/docker-updates", `{"enabled":true,"time":"03:00","exclude":["nginx*"]}`); code != 403 {
		t.Fatalf("tech settings: %d", code)
	}
	if code, body := call("admin", "PUT", "/api/v1/settings/docker-updates", `{"enabled":true,"time":"03:00","exclude":["nginx*"," "]}`); code != 200 || !strings.Contains(body, `"exclude":["nginx*"]`) {
		t.Fatalf("settings: %d %s", code, body)
	}
	if n := s.RunDockerUpdates(ctx); n != 0 {
		t.Fatalf("automatik: %d (d1 offen, d2 ausgenommen)", n)
	}
}
