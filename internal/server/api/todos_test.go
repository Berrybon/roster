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

// Geräte-To-dos: anlegen, abhaken, wieder öffnen, löschen – nur im Daten-Scope;
// Lese-Rolle darf sehen, aber nicht ändern.
func TestDeviceTodos(t *testing.T) {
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
	for id, site := range map[string]string{"dA": "sA", "dB": "sB"} {
		must(st.CreateDevice(ctx, &model.Device{ID: id, Hostname: "srv-" + id}, auth.HashToken(id)))
		site := site
		must(st.SetDeviceSite(ctx, id, &site))
	}
	for _, u := range []struct {
		id   string
		role model.Role
	}{{"tech", model.RoleTech}, {"view", model.RoleViewer}} {
		must(st.CreateUser(ctx, &model.User{ID: u.id, Username: u.id, Role: u.role, AuthSource: model.AuthLocal}))
		must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t-" + u.id, UserID: u.id, Label: "x"}, auth.HashToken("tok-"+u.id)))
	}
	must(st.SetUserScope(ctx, "tech", nil, []string{"sB"}))
	foreign := &model.DeviceTodo{DeviceID: "dA", Note: "fremd", CreatedBy: "admin"}
	must(st.CreateTodo(ctx, foreign))

	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")
	call := func(tok, method, path, body string) (int, string) {
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	if code, _ := call("tok-tech", "POST", "/api/v1/devices/dB/todos", `{"note":"  "}`); code != 400 {
		t.Fatalf("leere Notiz: %d", code)
	}
	if code, _ := call("tok-tech", "POST", "/api/v1/devices/dB/todos", `{"note":"x","due_date":"morgen"}`); code != 400 {
		t.Fatalf("falsches Datum: %d", code)
	}
	code, body := call("tok-tech", "POST", "/api/v1/devices/dB/todos", `{"note":"Kernel-Update einspielen","due_date":"2026-12-20"}`)
	if code != 201 {
		t.Fatalf("anlegen: %d %s", code, body)
	}
	var td model.DeviceTodo
	must(json.Unmarshal([]byte(body), &td))
	if td.CreatedBy != "tech" {
		t.Fatalf("Ersteller: %+v", td)
	}
	if code, _ := call("tok-tech", "POST", "/api/v1/devices/dA/todos", `{"note":"x"}`); code != 404 && code != 403 {
		t.Fatalf("fremdes Gerät anlegen: %d", code)
	}
	if code, _ := call("tok-view", "POST", "/api/v1/devices/dB/todos", `{"note":"x"}`); code != 403 {
		t.Fatalf("Viewer anlegen: %d", code)
	}

	// Liste: nur eigener Scope; Zähler in der Geräteliste.
	code, body = call("tok-tech", "GET", "/api/v1/todos?open=1", "")
	if code != 200 || !strings.Contains(body, "Kernel-Update") || strings.Contains(body, "fremd") || !strings.Contains(body, `"hostname":"srv-dB"`) {
		t.Fatalf("liste: %d %s", code, body)
	}
	if _, body = call("tok-tech", "GET", "/api/v1/devices", ""); !strings.Contains(body, `"todos_open":1`) {
		t.Fatalf("zähler fehlt: %s", body)
	}

	// Fremder Eintrag: wie nicht vorhanden.
	for _, m := range []string{"PATCH", "DELETE"} {
		if code, _ := call("tok-tech", m, "/api/v1/todos/"+foreign.ID, `{"done":true}`); code != 404 {
			t.Fatalf("%s fremd: %d", m, code)
		}
	}

	// Abhaken, Notiz bleibt; offene Liste leer; wieder öffnen.
	code, body = call("tok-tech", "PATCH", "/api/v1/todos/"+td.ID, `{"done":true}`)
	if code != 200 || !strings.Contains(body, `"done_by":"tech"`) || !strings.Contains(body, "Kernel-Update") || !strings.Contains(body, "2026-12-20") {
		t.Fatalf("abhaken: %d %s", code, body)
	}
	if _, body = call("tok-tech", "GET", "/api/v1/todos?open=1", ""); body != "[]\n" && body != "[]" {
		t.Fatalf("offen nach abhaken: %s", body)
	}
	if _, body = call("tok-view", "GET", "/api/v1/devices/dB/todos", ""); !strings.Contains(body, `"done_at"`) {
		t.Fatalf("viewer sieht erledigte nicht: %s", body)
	}
	code, body = call("tok-tech", "PATCH", "/api/v1/todos/"+td.ID, `{"done":false,"note":"Kernel 6.12 einspielen","due_date":""}`)
	if code != 200 || strings.Contains(body, "done_at") || strings.Contains(body, "due_date") || !strings.Contains(body, "6.12") {
		t.Fatalf("wieder öffnen/ändern: %d %s", code, body)
	}
	if code, _ := call("tok-tech", "DELETE", "/api/v1/todos/"+td.ID, ""); code != 204 {
		t.Fatalf("löschen: %d", code)
	}
	if _, err := st.GetTodo(ctx, foreign.ID); err != nil {
		t.Fatalf("fremder Eintrag weg: %v", err)
	}
}
