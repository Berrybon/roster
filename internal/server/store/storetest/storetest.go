// Package storetest öffnet Test-Datenbanken: SQLite in einem Temp-Verzeichnis oder, wenn
// ROSTER_TEST_POSTGRES_URL gesetzt ist, je Test eine frische PostgreSQL-Datenbank auf
// diesem Server, z. B.:
//
//	docker run --rm -d -p 127.0.0.1:55499:5432 -e POSTGRES_PASSWORD=pw postgres:16
//	ROSTER_TEST_POSTGRES_URL='postgres://postgres:pw@127.0.0.1:55499/postgres?sslmode=disable' go test ./internal/server/...
package storetest

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/boonkerz/roster/internal/server/store"
)

// Open liefert einen frischen Store, der nach dem Test geschlossen (und unter
// PostgreSQL gelöscht) wird.
func Open(t testing.TB) *store.Store {
	t.Helper()
	st, err := store.Open(URL(t))
	if err != nil {
		t.Fatalf("store öffnen: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// URL liefert die Datenbank-URL für einen frischen Store, ohne ihn zu öffnen – für
// Tests, die dieselbe Datenbank mehrfach öffnen.
func URL(t testing.TB) string {
	t.Helper()
	base := os.Getenv("ROSTER_TEST_POSTGRES_URL")
	if base == "" {
		return "sqlite://" + filepath.Join(t.TempDir(), "test.db")
	}
	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatalf("postgres öffnen: %v", err)
	}
	name := "roster_test_" + store.NewID()[:12]
	if _, err := admin.Exec(`CREATE DATABASE "` + name + `"`); err != nil {
		_ = admin.Close()
		t.Fatalf("testdatenbank anlegen: %v", err)
	}
	// Cleanup läuft in umgekehrter Reihenfolge: zuerst schließt der Test den Store,
	// danach wird die Datenbank entfernt.
	t.Cleanup(func() {
		_, _ = admin.Exec(`DROP DATABASE IF EXISTS "` + name + `" WITH (FORCE)`)
		_ = admin.Close()
	})
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("postgres-url: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}
