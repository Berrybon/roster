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

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

// TestAuditDetail (#5): Gerät, Skript (mit Name), Zielpfad aus der Query und der
// Befehls-Ersteller werden festgehalten – Geheimnisse nicht; Blättern per before.
func TestAuditDetail(t *testing.T) {
	st, err := store.Open(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.CreateDevice(ctx, &model.Device{ID: "dev-1", Hostname: "srv01"}, auth.HashToken("a")); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateScript(ctx, &model.Script{ID: "sc-1", Name: "Cache leeren", Shell: "shell", Content: "rm -rf /tmp/x"}); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil)), term: newTermHub()}
	u := &model.User{ID: "u1", Username: "ada", Role: model.RoleAdmin}

	var cmdID string
	h := s.audit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body) // Handler bekommt den Body unverändert
		if !strings.Contains(string(b), `"password":"geheim"`) {
			t.Errorf("body verändert: %s", b)
		}
		cmdID, _ = s.queueCommand(r.Context(), "dev-1", "run_script", "x", nil)
		w.WriteHeader(http.StatusCreated)
	}))
	do := func(target, body string) {
		r := httptest.NewRequest("POST", target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		rc := chi.NewRouteContext()
		rc.URLParams.Add("id", "dev-1")
		rc.RoutePatterns = []string{"/api/v1/devices/{id}/run"}
		c := context.WithValue(r.Context(), chi.RouteCtxKey, rc)
		c = context.WithValue(c, ctxUser, u)
		c = store.WithActor(c, u.Username)
		h.ServeHTTP(httptest.NewRecorder(), r.WithContext(c))
	}
	do("/api/v1/devices/dev-1/run?path=/etc/ziel.conf&token=GEHEIM", `{"script_id":"sc-1","password":"geheim"}`)

	items, err := st.QueryAudit(ctx, store.AuditFilter{DeviceID: "dev-1"})
	if err != nil || len(items) != 1 {
		t.Fatalf("%v %v", items, err)
	}
	e := items[0]
	if e.Action != "Skript ausgeführt" || e.Hostname != "srv01" || e.Username != "ada" {
		t.Errorf("eintrag: %+v", e)
	}
	if e.Detail != "script_id=Cache leeren (sc-1)" {
		t.Errorf("detail: %q", e.Detail)
	}
	if !strings.Contains(e.Path, "path=%2Fetc%2Fziel.conf") || strings.Contains(e.Path, "GEHEIM") || strings.Contains(e.Detail, "geheim") {
		t.Errorf("pfad/geheimnis: %q / %q", e.Path, e.Detail)
	}
	cmd, err := st.CommandByID(ctx, cmdID)
	if err != nil || cmd.CreatedBy != "ada" {
		t.Errorf("created_by: %q %v", cmd.CreatedBy, err)
	}

	// Blättern: before = ts des letzten Eintrags liefert die älteren.
	for i := 0; i < 5; i++ {
		_ = st.InsertAudit(ctx, model.AuditEntry{TS: time.Now().Add(-time.Duration(i+1) * time.Hour), Username: "x", Action: "alt"})
	}
	page1, _ := st.QueryAudit(ctx, store.AuditFilter{Limit: 3})
	page2, _ := st.QueryAudit(ctx, store.AuditFilter{Limit: 3, Before: &page1[2].TS})
	if len(page1) != 3 || len(page2) != 3 || !page2[0].TS.Before(page1[2].TS) {
		t.Fatalf("paging: %d %d", len(page1), len(page2))
	}
	if got, _ := st.QueryAudit(ctx, store.AuditFilter{Query: "srv01"}); len(got) != 1 {
		t.Fatalf("suche nach hostname: %d", len(got))
	}
}
