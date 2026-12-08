package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/store"
)

func TestSelfBackup(t *testing.T) {
	dir := t.TempDir()
	dbURL := "sqlite://" + filepath.Join(dir, "inv.db")
	st, err := store.Open(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := &Server{store: st, cfg: config.Config{DatabaseURL: dbURL}, log: slog.New(slog.NewTextHandler(io.Discard, nil)), version: "test"}
	ctx := context.Background()

	if got := s.selfBackupDir(); got != filepath.Join(dir, "backups") {
		t.Fatalf("ablageordner: %s", got)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.SetSetting(ctx, settingSelfBackup, `{"enabled":true,"time":"03:00","keep":2}`))

	var names []string
	for i := 0; i < 3; i++ {
		res := s.runSelfBackup(ctx)
		if !res.OK || res.Size == 0 {
			t.Fatalf("lauf %d: %+v", i, res)
		}
		names = append(names, res.File)
		time.Sleep(1100 * time.Millisecond) // Dateinamen haben Sekunden-Auflösung
	}
	files, err := s.listSelfBackups()
	must(err)
	if len(files) != 2 || files[0].Name != names[2] || files[1].Name != names[1] {
		t.Fatalf("aufbewahrung: %+v (namen %v)", files, names)
	}
	var last selfBackupResult
	raw, _ := st.GetSetting(ctx, settingSelfBackupLast)
	must(json.Unmarshal([]byte(raw), &last))
	if !last.OK || last.File != names[2] {
		t.Fatalf("letztes ergebnis: %+v", last)
	}

	call := func(h http.HandlerFunc, method, name string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/x", nil)
		rc := chi.NewRouteContext()
		rc.URLParams.Add("name", name)
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
		rec := httptest.NewRecorder()
		h(rec, r)
		return rec
	}
	if rec := call(s.handleDownloadSelfBackup, http.MethodGet, names[2]); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("download: %d", rec.Code)
	}
	for _, bad := range []string{"../inv.db", "inv.db", "roster-20260101-000000.roster.gz/../../inv.db"} {
		if rec := call(s.handleDownloadSelfBackup, http.MethodGet, bad); rec.Code != http.StatusNotFound {
			t.Fatalf("pfad %q: %d", bad, rec.Code)
		}
		if rec := call(s.handleDeleteSelfBackup, http.MethodDelete, bad); rec.Code != http.StatusNotFound {
			t.Fatalf("löschen %q: %d", bad, rec.Code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "inv.db")); err != nil {
		t.Fatal("datenbank angetastet")
	}
	if rec := call(s.handleDeleteSelfBackup, http.MethodDelete, names[1]); rec.Code != http.StatusOK {
		t.Fatalf("löschen: %d", rec.Code)
	}

	// Gestreamte Sicherung lässt sich wiederherstellen.
	rec := httptest.NewRecorder()
	s.handleStreamSelfBackup(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if !strings.Contains(rec.Header().Get("Content-Disposition"), ".roster.gz") {
		t.Fatalf("download-kopf: %v", rec.Header())
	}
	if _, err := store.RestoreBackup(ctx, "sqlite://"+filepath.Join(t.TempDir(), "r.db"), rec.Body, store.RestoreOptions{}); err != nil {
		t.Fatalf("gestreamte sicherung: %v", err)
	}

	// Zu wenig Platz → kein Lauf, verständlicher Fehler.
	old := diskFreeFn
	diskFreeFn = func(string) (uint64, bool) { return 10 << 20, true }
	t.Cleanup(func() { diskFreeFn = old })
	if res := s.runSelfBackup(ctx); res.OK || !strings.Contains(res.Error, "zu wenig freier Speicher") {
		t.Fatalf("platzprüfung: %+v", res)
	}
}
