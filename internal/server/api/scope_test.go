package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// TestScopeChecks: ein auf Standort A beschränkter Techniker kommt über keine der
// Routen mit Geräte-/Standort-/Befehls-ID aus Body/Query an Standort B heran (#3).
func TestScopeChecks(t *testing.T) {
	st, err := store.Open("sqlite://" + filepath.Join(t.TempDir(), "t.db"))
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
	must(st.CreateClient(ctx, &model.Client{ID: "c1", Name: "Kunde"}))
	must(st.CreateSite(ctx, &model.Site{ID: "sA", ClientID: "c1", Name: "A"}))
	must(st.CreateSite(ctx, &model.Site{ID: "sB", ClientID: "c1", Name: "B"}))
	mkDev := func(id, site string) {
		must(st.CreateDevice(ctx, &model.Device{ID: id, Hostname: id}, auth.HashToken(id)))
		must(st.SetDeviceSite(ctx, id, &site))
	}
	mkDev("dA", "sA")
	mkDev("dB", "sB")
	cmdB, err := st.CreateCommand(ctx, "dB", "bitlocker_status", "x", nil)
	must(err)

	tech := &model.User{ID: store.NewID(), Username: "tom", Role: model.RoleTech, AuthSource: model.AuthLocal, PasswordHash: "x"}
	must(st.CreateUser(ctx, tech))
	must(st.SetUserScope(ctx, tech.ID, nil, []string{"sA"}))
	tech.Permissions = model.EffectivePermissions(tech, nil)
	// Nur Richtlinien-Recht, ohne Geräte bedienen.
	pol := &model.User{ID: store.NewID(), Username: "paul", Role: model.RoleViewer, Permissions: []string{model.PermPolicies}}

	s := &Server{store: st, cfg: config.Config{OfflineAfter: time.Hour}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	call := func(u *model.User, h http.HandlerFunc, method, target, body string, params map[string]string) int {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		rc := chi.NewRouteContext()
		for k, v := range params {
			rc.URLParams.Add(k, v)
		}
		r = r.WithContext(context.WithValue(context.WithValue(r.Context(), chi.RouteCtxKey, rc), ctxUser, u))
		rec := httptest.NewRecorder()
		h(rec, r)
		return rec.Code
	}
	for _, c := range []struct {
		name string
		code int
	}{
		{"backup run", call(tech, s.handleRunBackup, "POST", "/x", `{"device_id":"dB"}`, map[string]string{"id": "b1"})},
		{"network scan fremder standort", call(tech, s.handleStartNetworkScan, "POST", "/x", `{"cidr":"10.0.0.0/24","site_id":"sB","device_id":"dA"}`, nil)},
		{"network scan fremdes gerät", call(tech, s.handleStartNetworkScan, "POST", "/x", `{"cidr":"10.0.0.0/24","site_id":"sA","device_id":"dB"}`, nil)},
		{"network scan server", call(tech, s.handleStartNetworkScan, "POST", "/x", `{"cidr":"10.0.0.0/24","site_id":"sA","device_id":"server"}`, nil)},
		{"snmp", call(tech, s.handleSNMPPrinter, "POST", "/x", `{"ip":"10.0.0.9","device_id":"dB"}`, nil)},
		{"snmp server", call(tech, s.handleSNMPPrinter, "POST", "/x", `{"ip":"10.0.0.9","device_id":"server"}`, nil)},
		{"site assets", call(tech, s.handleListSiteAssets, "GET", "/x", "", map[string]string{"id": "sB"})},
		{"adopt all", call(tech, s.handleAdoptAllAssets, "POST", "/x", "", map[string]string{"id": "sB"})},
		{"custom fields device", call(tech, s.handleGetCustomFieldValues, "GET", "/x?model=device&entity_id=dB", "", nil)},
		{"custom fields client", call(tech, s.handleGetCustomFieldValues, "GET", "/x?model=client&entity_id=c1", "", nil)},
		{"custom fields write", call(tech, s.handleSetCustomFieldValues, "PUT", "/x", `{"model":"site","entity_id":"sB","values":{}}`, nil)},
		{"command", call(tech, s.handleGetCommand, "GET", "/x", "", map[string]string{"id": cmdB})},
		{"bitlocker fremder befehl", call(tech, s.handleBitLockerResult, "GET", "/x", "", map[string]string{"id": "dA", "cmd": cmdB})},
		{"zuweisung", call(tech, s.handleAddAssignment, "POST", "/x", `{"target_type":"site","target_id":"sB"}`, map[string]string{"id": "p1"})},
		{"zuweisung kunde", call(tech, s.handleAddAssignment, "POST", "/x", `{"target_type":"client","target_id":"c1"}`, map[string]string{"id": "p1"})},
		{"wartung", call(tech, s.handleCreateMaintenance, "POST", "/x", `{"target_type":"device","target_id":"dB","starts_at":"2030-01-01T00:00:00Z","ends_at":"2030-01-02T00:00:00Z"}`, nil)},
		{"task ohne bedienrecht", call(pol, s.handleAddTask, "POST", "/x", `{"name":"t","script_id":"s1"}`, map[string]string{"id": "p1"})},
		{"check-behebung ohne bedienrecht", call(pol, s.handleAddCheck, "POST", "/x", `{"name":"c","type":"ping","remediation_script_id":"s1"}`, map[string]string{"id": "p1"})},
		{"backup-skript ohne bedienrecht", call(pol, s.handleAddBackup, "POST", "/x", `{"name":"b","type":"script","script_id":"s1"}`, map[string]string{"id": "p1"})},
		{"reaktion-skript ohne bedienrecht", call(pol, s.handleAddResponse, "POST", "/x", `{"trigger":"x","action":"script","script_id":"s1"}`, map[string]string{"id": "p1"})},
	} {
		if c.code != http.StatusForbidden && c.code != http.StatusNotFound {
			t.Errorf("%s: %d, erwartet 403/404", c.name, c.code)
		}
	}

	// Positiv: eigener Standort geht.
	if code := call(tech, s.handleListSiteAssets, "GET", "/x", "", map[string]string{"id": "sA"}); code != http.StatusOK {
		t.Errorf("eigener standort: %d", code)
	}
	if code := call(tech, s.handleGetCustomFieldValues, "GET", "/x?model=device&entity_id=dA", "", nil); code != http.StatusOK {
		t.Errorf("eigenes gerät: %d", code)
	}

	// Sammelziel „alle“: nur Geräte im Scope.
	r := httptest.NewRequest("POST", "/x", nil).WithContext(context.WithValue(ctx, ctxUser, tech))
	ids, ok := s.resolveBulkDevices(httptest.NewRecorder(), r, bulkRequest{TargetType: "all"})
	if !ok || len(ids) != 1 || ids[0] != "dA" {
		t.Fatalf("bulk all: %v %v", ids, ok)
	}
}

// TestAlertChannelInternalTarget (#12): Nicht-Admins dürfen Alarmkanäle nicht auf
// interne Adressen richten (außer internal_targets); Admins schon.
func TestAlertChannelInternalTarget(t *testing.T) {
	st, err := store.Open("sqlite://" + filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := &Server{store: st, cfg: config.Config{InternalTargets: []string{"192.168.50.0/24"}},
		log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	settings := &model.User{ID: "u2", Username: "sam", Role: model.RoleViewer, Permissions: []string{model.PermSettings}}
	admin := &model.User{ID: "u1", Username: "ada", Role: model.RoleAdmin}
	create := func(u *model.User, body string) int {
		r := httptest.NewRequest("POST", "/x", strings.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), ctxUser, u))
		rec := httptest.NewRecorder()
		s.handleCreateAlertChannel(rec, r)
		return rec.Code
	}
	for body, want := range map[string]int{
		`{"type":"webhook","name":"w","config":{"url":"http://10.0.0.5/hook"}}`:           http.StatusBadRequest,
		`{"type":"webhook","name":"w","config":{"url":"http://169.254.169.254/latest"}}`:  http.StatusBadRequest,
		`{"type":"email","name":"m","config":{"host":"127.0.0.1","recipient":"a@b"}}`:     http.StatusBadRequest,
		`{"type":"ntfy","name":"n","config":{"server":"http://192.168.1.9","topic":"x"}}`: http.StatusBadRequest,
		`{"type":"webhook","name":"w","config":{"url":"http://192.168.50.7/hook"}}`:       http.StatusCreated,
		`{"type":"webhook","name":"w","config":{"url":"https://8.8.8.8/hook"}}`:           http.StatusCreated,
	} {
		if got := create(settings, body); got != want {
			t.Errorf("einstellungsnutzer %s: %d, erwartet %d", body, got, want)
		}
	}
	if got := create(admin, `{"type":"email","name":"m","config":{"host":"10.0.0.25","recipient":"a@b"}}`); got != http.StatusCreated {
		t.Errorf("admin internes smtp: %d", got)
	}
}
