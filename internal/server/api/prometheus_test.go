package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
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

func TestPrometheusMetrics(t *testing.T) {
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
	must(st.CreateClient(ctx, &model.Client{ID: "c1", Name: "Kunde \"A\""}))
	must(st.CreateSite(ctx, &model.Site{ID: "sA", ClientID: "c1", Name: "Zentrale"}))
	must(st.CreateSite(ctx, &model.Site{ID: "sB", ClientID: "c1", Name: "Filiale"}))
	for _, d := range []struct{ id, host, site string }{{"d1", "pc-1", "sA"}, {"d2", "pc-2", "sB"}} {
		must(st.CreateDevice(ctx, &model.Device{ID: d.id, Hostname: d.host}, auth.HashToken(d.id)))
		site := d.site
		must(st.SetDeviceSite(ctx, d.id, &site))
	}
	_, err = st.DB().ExecContext(ctx, st.Rebind(`UPDATE devices SET last_seen=?, updates_count=5, security_updates_count=2 WHERE id='d1'`), time.Now().UTC())
	must(err)
	must(st.SaveDeviceLifecycle(ctx, model.DeviceLifecycle{DeviceID: "d1", AssetTag: "INV-1", WarrantyEnd: "2020-01-01"}))

	// Admin mit API-Token und ein Techniker, der nur Standort B sehen darf.
	mkUser := func(id string, role model.Role, token string) {
		must(st.CreateUser(ctx, &model.User{ID: id, Username: id, Role: role, AuthSource: model.AuthLocal}))
		must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t-" + id, UserID: id, Label: "prom"}, auth.HashToken(token)))
	}
	mkUser("admin", model.RoleAdmin, "tok-admin")
	mkUser("tech", model.RoleTech, "tok-tech")
	must(st.SetUserScope(ctx, "tech", nil, []string{"sB"}))

	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "9.9.9")
	get := func(token string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	if code, _ := get(""); code != http.StatusUnauthorized {
		t.Fatalf("ohne token: %d", code)
	}
	code, body := get("tok-admin")
	if code != 200 {
		t.Fatalf("admin: %d %s", code, body)
	}
	for _, want := range []string{
		`roster_build_info{version="9.9.9"} 1`,
		`roster_devices{status="online"} 1`,
		`roster_devices{status="unknown"} 1`,
		`roster_device_up{device_id="d1",hostname="pc-1"} 1`,
		`roster_device_up{device_id="d2",hostname="pc-2"} 0`,
		`client="Kunde \"A\"",site="Zentrale"`,
		`asset_tag="INV-1"`,
		`roster_device_updates_pending{device_id="d1",hostname="pc-1",kind="security"} 2`,
		`roster_device_warranty_status{device_id="d1",hostname="pc-1"} 2`,
		"# TYPE roster_device_up gauge",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("fehlt: %s", want)
		}
	}
	if strings.Count(body, "# TYPE roster_device_up ") != 1 {
		t.Error("TYPE doppelt")
	}
	// Daten-Scope: Techniker sieht nur pc-2.
	_, body = get("tok-tech")
	if strings.Contains(body, `hostname="pc-1"`) || !strings.Contains(body, `hostname="pc-2"`) {
		t.Fatalf("scope verletzt:\n%s", body)
	}
}
