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

func TestCommandExpiry(t *testing.T) {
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
	must(st.CreateDevice(ctx, &model.Device{ID: "d1", Hostname: "pc"}, auth.HashToken("d1")))
	must(st.CreateUser(ctx, &model.User{ID: "tech", Username: "tech", Role: model.RoleTech, AuthSource: model.AuthLocal}))
	must(st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: "t1", UserID: "tech", Label: "x"}, auth.HashToken("tok")))
	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")

	now := time.Now().UTC()
	mk := func(typ, status string, created time.Time, sent *time.Time) string {
		t.Helper()
		id, err := st.CreateCommand(ctx, "d1", typ, "L-"+typ, map[string]any{"x": 1})
		must(err)
		_, err = st.DB().ExecContext(ctx, st.Rebind(`UPDATE commands SET status=?, created_at=?, sent_at=? WHERE id=?`), status, created, sent, id)
		must(err)
		return id
	}
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	sentLong := ago(2 * time.Hour)

	rebootOld := mk("reboot", "pending", ago(2*time.Hour), nil)              // > 1 h  → expired
	scriptWaiting := mk("run_script", "pending", ago(48*time.Hour), nil)     // < 72 h → bleibt
	browseOld := mk("browse_dir", "pending", ago(20*time.Minute), nil)       // > 15 min → expired
	hung := mk("reboot", "sent", ago(3*time.Hour), &sentLong)                // > 1 h ohne Ergebnis → timeout
	updRunning := mk("install_updates", "sent", ago(3*time.Hour), &sentLong) // < 24 h → bleibt

	// Noch nicht von der Prüfung erfasst, aber überfällig: wird nicht mehr ausgeliefert.
	cmds, err := st.PendingCommands(ctx, "d1")
	must(err)
	if len(cmds) != 1 || cmds[0].ID != scriptWaiting {
		t.Fatalf("ausgeliefert: %+v – nur das wartende Skript erwartet", cmds)
	}
	// PendingCommands hat das Skript auf sent gesetzt – für den Rest des Tests zurück.
	_, err = st.DB().ExecContext(ctx, st.Rebind(`UPDATE commands SET status='pending', sent_at=NULL WHERE id=?`), scriptWaiting)
	must(err)

	if n := s.ExpireCommands(ctx, now); n != 3 {
		t.Fatalf("abgelaufen: %d, erwartet 3", n)
	}
	want := map[string]string{rebootOld: "expired", scriptWaiting: "pending", browseOld: "expired", hung: "timeout", updRunning: "sent"}
	for id, st2 := range want {
		c, err := st.CommandByID(ctx, id)
		must(err)
		if c.Status != st2 {
			t.Errorf("%s: %s, erwartet %s", c.Type, c.Status, st2)
		}
	}
	c, _ := st.CommandByID(ctx, rebootOld)
	if c.ExitCode != -1 || !strings.Contains(c.Output, "Nicht zugestellt") || !c.Retryable {
		t.Fatalf("reboot abgelaufen: %+v", c)
	}
	if c, _ := st.CommandByID(ctx, browseOld); c.Retryable {
		t.Fatal("browse_dir darf nicht erneut ausführbar sein")
	}
	if n := s.ExpireCommands(ctx, now); n != 0 {
		t.Fatalf("zweiter Durchlauf: %d", n)
	}

	// Spätes Ergebnis überschreibt timeout.
	_, err = st.DB().ExecContext(ctx, st.Rebind(`UPDATE commands SET status='done', result='{"exit_code":0,"output":"ok"}' WHERE id=?`), hung)
	must(err)

	call := func(path string) (int, string) {
		req := httptest.NewRequest("POST", path, nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	if code, body := call("/api/v1/commands/" + rebootOld + "/retry"); code != 201 {
		t.Fatalf("retry: %d %s", code, body)
	}
	if code, _ := call("/api/v1/commands/" + browseOld + "/retry"); code != 409 {
		t.Fatalf("retry browse_dir: %d", code)
	}
	if code, _ := call("/api/v1/commands/" + scriptWaiting + "/retry"); code != 409 {
		t.Fatalf("retry wartend: %d", code)
	}
	cmds, err = st.PendingCommands(ctx, "d1")
	must(err)
	var gotReboot bool
	for _, c := range cmds {
		if c.Type == "reboot" {
			gotReboot = true
			if c.Payload["x"] != float64(1) || c.Payload["label"] != "L-reboot" {
				t.Errorf("neu eingereiht ohne Inhalt: %+v", c.Payload)
			}
		}
	}
	if !gotReboot {
		t.Fatalf("erneuter Neustart nicht ausgeliefert: %+v", cmds)
	}
}
