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

// Sammelaktion „Software installieren“: install_choco landet nur im Befehl, wenn das
// Paket eine Chocolatey-Kennung hat.
func TestBulkInstallPackageChocoBootstrap(t *testing.T) {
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
	must(st.CreateUser(ctx, &model.User{ID: "admin", Username: "admin", Role: model.RoleAdmin, AuthSource: model.AuthLocal}))
	must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t", UserID: "admin", Label: "x"}, auth.HashToken("tok")))
	must(st.CreateDeployPackage(ctx, &model.DeployPackage{ID: "p-choco", Name: "7-Zip", Choco: "7zip"}))
	must(st.CreateDeployPackage(ctx, &model.DeployPackage{ID: "p-winget", Name: "Git", Winget: "Git.Git"}))
	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")
	post := func(body string) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/bulk/install-package", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"queued":1`) {
			t.Fatalf("%s → %d %s", body, rec.Code, rec.Body.String())
		}
	}
	post(`{"target_type":"devices","device_ids":["d1"],"package_id":"p-choco","install_choco":true}`)
	post(`{"target_type":"devices","device_ids":["d1"],"package_id":"p-choco"}`)
	post(`{"target_type":"devices","device_ids":["d1"],"package_id":"p-winget","install_choco":true}`)
	cmds, err := st.PendingCommands(ctx, "d1")
	must(err)
	if len(cmds) != 3 {
		t.Fatalf("befehle: %d", len(cmds))
	}
	got := map[string]any{}
	for _, c := range cmds {
		got[c.Payload["choco"].(string)+c.Payload["winget"].(string)+"|"+boolKey(c.Payload["install_choco"])] = true
	}
	for _, want := range []string{"7zip|true", "7zip|-", "Git.Git|-"} {
		if got[want] == nil {
			t.Errorf("fehlt: %s (hat %v)", want, got)
		}
	}
}

func boolKey(v any) string {
	if b, ok := v.(bool); ok && b {
		return "true"
	}
	return "-"
}
