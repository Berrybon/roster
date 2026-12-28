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

// Flotten- und Geräte-Notizen zu Programmen lassen sich setzen, lesen und mit
// leerem Text löschen; Geräte-Notizen fallen mit dem Gerät weg.
func TestSoftwareNotes(t *testing.T) {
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
	for _, id := range []string{"d1", "d2", "d3"} {
		must(st.CreateDevice(ctx, &model.Device{ID: id, Hostname: id}, auth.HashToken(id)))
	}
	sw := func(v string) shared.SoftwarePackage {
		return shared.SoftwarePackage{Name: "7-Zip", Version: v, Publisher: "Igor Pavlov"}
	}
	must(st.UpdateInventory(ctx, "d1", shared.Inventory{Hostname: "d1", Software: []shared.SoftwarePackage{sw("24.08"), {Name: "VLC", Version: "3.0"}}}))
	must(st.UpdateInventory(ctx, "d2", shared.Inventory{Hostname: "d2", Software: []shared.SoftwarePackage{sw("24.08")}}))
	must(st.UpdateInventory(ctx, "d3", shared.Inventory{Hostname: "d3", Software: []shared.SoftwarePackage{sw("19.00")}}))
	must(st.CreateUser(ctx, &model.User{ID: "admin", Username: "admin", Role: model.RoleAdmin, AuthSource: model.AuthLocal}))
	must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t", UserID: "admin", Label: "x"}, auth.HashToken("tok")))
	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")
	do := func(method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s %s → %d %s", method, path, body, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	do("PUT", "/api/v1/software/notes", `{"name":" ","note":"x"}`, 400)
	do("PUT", "/api/v1/software/notes", `{"name":"7-Zip","note":"  Nicht updaten – Altsystem braucht 19.00  "}`, 200)
	do("PUT", "/api/v1/devices/d3/software-notes", `{"name":"7-Zip","note":"Bleibt bis Q2"}`, 200)
	do("PUT", "/api/v1/devices/nope/software-notes", `{"name":"7-Zip","note":"x"}`, 404)

	var fleet []store.SoftwareNote
	must(json.Unmarshal([]byte(do("GET", "/api/v1/software/notes", "", 200)), &fleet))
	if len(fleet) != 1 || fleet[0].Name != "7-Zip" || fleet[0].Note != "Nicht updaten – Altsystem braucht 19.00" {
		t.Fatalf("flotten-notizen: %+v", fleet)
	}

	var notes []store.SoftwareNote
	must(json.Unmarshal([]byte(do("GET", "/api/v1/devices/d3/software-notes", "", 200)), &notes))
	if len(notes) != 2 || notes[0].DeviceID != "" || notes[1].DeviceID != "d3" || notes[1].Note != "Bleibt bis Q2" || notes[1].UpdatedBy != "admin" {
		t.Fatalf("geräte-notizen: %+v", notes)
	}
	// Leere Notiz löscht; mit dem Gerät fällt dessen Notiz weg.
	do("PUT", "/api/v1/software/notes", `{"name":"7-Zip","note":""}`, 200)
	must(st.DeleteDevice(ctx, "d3"))
	got, err := st.DeviceSoftwareNotes(ctx, "d3")
	must(err)
	if len(got) != 0 {
		t.Fatalf("nach Löschen: %+v", got)
	}
}
