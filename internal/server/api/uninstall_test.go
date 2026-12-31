package api

import (
	"context"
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

// Deinstallation (Einzelgerät und Sammelaktion) reiht uninstall_software mit Name und
// Version ein; ohne Namen wird abgelehnt.
func TestUninstallSoftware(t *testing.T) {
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
	must(st.CreateDevice(ctx, &model.Device{ID: "d1", Hostname: "win-1"}, auth.HashToken("d1")))
	must(st.CreateDevice(ctx, &model.Device{ID: "d2", Hostname: "win-2"}, auth.HashToken("d2")))
	must(st.CreateUser(ctx, &model.User{ID: "admin", Username: "admin", Role: model.RoleAdmin, AuthSource: model.AuthLocal}))
	must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t", UserID: "admin", Label: "x"}, auth.HashToken("tok")))
	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")
	post := func(path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s → %d %s", path, body, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	post("/api/v1/devices/d1/uninstall-software", `{"name":"  "}`, 400)
	post("/api/v1/devices/d1/uninstall-software", `{"name":"7-Zip 19.00 (x64)","version":"19.00"}`, 201)
	if b := post("/api/v1/bulk/uninstall-software", `{"target_type":"devices","device_ids":["d1","d2"],"software_name":"Java 8 Update 201"}`, 201); !strings.Contains(b, `"queued":2`) {
		t.Fatalf("bulk: %s", b)
	}
	post("/api/v1/bulk/uninstall-software", `{"target_type":"devices","device_ids":["d1"]}`, 400)

	cmds, err := st.PendingCommands(ctx, "d1")
	must(err)
	if len(cmds) != 2 {
		t.Fatalf("befehle d1: %d", len(cmds))
	}
	seen := map[string]bool{}
	for _, c := range cmds {
		if c.Type != "uninstall_software" {
			t.Errorf("typ %q", c.Type)
		}
		seen[c.Payload["name"].(string)+"|"+c.Payload["version"].(string)] = true
	}
	for _, w := range []string{"7-Zip 19.00 (x64)|19.00", "Java 8 Update 201|"} {
		if !seen[w] {
			t.Errorf("fehlt %s (hat %v)", w, seen)
		}
	}
	if !store.RetryableCommand("uninstall_software") {
		t.Error("uninstall_software sollte wiederholbar sein")
	}
}
