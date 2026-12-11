// Package store kapselt den DB-Zugriff. Er unterstützt SQLite (modernc, CGo-frei)
// und PostgreSQL (pgx) über denselben Repository-Layer.
package store

import (
	"database/sql"
	"embed"
	"fmt"
	"strings"

	"github.com/pressly/goose/v3"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib" // registriert auch den Treiber "pgx"
	_ "modernc.org/sqlite"           // Treiber "sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Dialect unterscheidet die beiden unterstützten Datenbanken.
type Dialect int

const (
	DialectSQLite Dialect = iota
	DialectPostgres
)

// Store hält den DB-Pool und den erkannten Dialekt.
type Store struct {
	db      *sql.DB
	dialect Dialect
}

// Open verbindet anhand der URL und führt ausstehende Migrationen aus.
//
//	sqlite://./inventory.db        -> lokale Datei
//	postgres://user:pw@host/db     -> PostgreSQL
func Open(databaseURL string) (*Store, error) {
	s, err := openNoMigrate(databaseURL)
	if err != nil {
		return nil, err
	}
	if err := s.migrate(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// openNoMigrate öffnet die Datenbank ohne Migrationen (für das Wiederherstellen).
func openNoMigrate(databaseURL string) (*Store, error) {
	driver, dsn, dialect, err := parseURL(databaseURL)
	if err != nil {
		return nil, err
	}

	var db *sql.DB
	if dialect == DialectPostgres {
		cfg, err := pgx.ParseConfig(dsn)
		if err != nil {
			return nil, fmt.Errorf("db-url: %w", err)
		}
		db = sql.OpenDB(nulStrippingConnector{stdlib.GetConnector(*cfg)})
	} else if db, err = sql.Open(driver, dsn); err != nil {
		return nil, fmt.Errorf("db öffnen: %w", err)
	}
	if dialect == DialectSQLite {
		// WAL erlaubt beliebig viele Leser neben einem Schreiber. Mit nur einer Verbindung
		// warteten Oberfläche und Checkins hintereinander auf jede einzelne Abfrage.
		// Transaktionen starten mit BEGIN IMMEDIATE (_txlock), damit Schreiber sofort die
		// Sperre nehmen und über busy_timeout warten statt in einen Deadlock zu laufen.
		db.SetMaxOpenConns(4)
		db.SetMaxIdleConns(4)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("db erreichen: %w", err)
	}

	return &Store{db: db, dialect: dialect}, nil
}

// DB gibt den darunterliegenden Pool zurück (für Tests).
func (s *Store) DB() *sql.DB { return s.db }

// Close schließt den Pool.
func (s *Store) Close() error { return s.db.Close() }

func parseURL(u string) (driver, dsn string, d Dialect, err error) {
	switch {
	case strings.HasPrefix(u, "sqlite://"):
		path := strings.TrimPrefix(u, "sqlite://")
		if path == "" {
			return "", "", 0, fmt.Errorf("sqlite-pfad fehlt in %q", u)
		}
		// Foreign Keys aktivieren + WAL für bessere Nebenläufigkeit.
		dsn = path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(15000)&_pragma=synchronous(NORMAL)&_txlock=immediate"
		return "sqlite", dsn, DialectSQLite, nil
	case strings.HasPrefix(u, "postgres://"), strings.HasPrefix(u, "postgresql://"):
		return "pgx", u, DialectPostgres, nil
	default:
		return "", "", 0, fmt.Errorf("unbekanntes db-schema in %q (erwartet sqlite:// oder postgres://)", u)
	}
}

func (s *Store) migrate() error { return s.migrateTo(goose.MaxVersion) }

// migrateTo migriert bis einschließlich version.
func (s *Store) migrateTo(version int64) error {
	goose.SetBaseFS(migrationsFS)
	dialect := "sqlite3"
	if s.dialect == DialectPostgres {
		dialect = "postgres"
	}
	if err := goose.SetDialect(dialect); err != nil {
		return fmt.Errorf("goose dialekt: %w", err)
	}
	if err := goose.UpTo(s.db, "migrations", version); err != nil {
		return fmt.Errorf("migrationen: %w", err)
	}
	if s.dialect == DialectPostgres {
		return s.normalizePostgresColumns()
	}
	return nil
}

// normalizePostgresColumns gleicht Spaltentypen auf PostgreSQL an das an, was die für
// SQLite geschriebenen Migrationen meinen:
//   - INTEGER und REAL sind in SQLite immer 8 Byte breit, in PostgreSQL nur 4. Byte-Angaben
//     (RAM, Platten) liefen dort über, Temperaturen bekamen Rundungsreste → BIGINT/DOUBLE.
//   - TIMESTAMP (ohne Zeitzone) speichert die Uhrzeit ohne Offset. Schrieb der Code eine
//     lokale Zeit (time.Now() ohne .UTC()), kam sie als UTC zurück und war auf einem Server
//     außerhalb von UTC um Stunden verschoben → TIMESTAMPTZ. Die App schrieb bisher UTC,
//     vorhandene Werte werden daher als UTC gelesen.
//
// Läuft bei jedem Start; ist nichts mehr zu tun, bleibt es bei der einen Abfrage.
func (s *Store) normalizePostgresColumns() error {
	rows, err := s.db.Query(`
		SELECT table_name, column_name, data_type FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND data_type IN ('integer', 'real', 'timestamp without time zone')
		ORDER BY table_name, column_name`)
	if err != nil {
		return fmt.Errorf("spaltentypen lesen: %w", err)
	}
	type col struct{ table, name, typ string }
	var cols []col
	for rows.Next() {
		var c col
		if err := rows.Scan(&c.table, &c.name, &c.typ); err != nil {
			rows.Close()
			return fmt.Errorf("spaltentypen lesen: %w", err)
		}
		cols = append(cols, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("spaltentypen lesen: %w", err)
	}
	// Je Tabelle ein ALTER TABLE mit allen Spalten: Postgres schreibt die Tabelle dann
	// nur einmal neu statt einmal pro Spalte (merklich beim ersten Start auf großen DBs).
	var parts []string
	flush := func(table string) error {
		if len(parts) == 0 {
			return nil
		}
		q := fmt.Sprintf(`ALTER TABLE %q %s`, table, strings.Join(parts, ", "))
		parts = parts[:0]
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("spalten von %s anpassen: %w", table, err)
		}
		return nil
	}
	for i, c := range cols {
		to := "BIGINT"
		switch c.typ {
		case "real":
			to = "DOUBLE PRECISION"
		case "timestamp without time zone":
			to = fmt.Sprintf(`TIMESTAMPTZ USING %q AT TIME ZONE 'UTC'`, c.name)
		}
		parts = append(parts, fmt.Sprintf(`ALTER COLUMN %q TYPE %s`, c.name, to))
		if i == len(cols)-1 || cols[i+1].table != c.table {
			if err := flush(c.table); err != nil {
				return err
			}
		}
	}
	return nil
}

// Rebind ist rebind für Tests, die eigenes SQL gegen DB() absetzen.
func (s *Store) Rebind(query string) string { return s.rebind(query) }

// rebind wandelt `?`-Platzhalter für PostgreSQL in `$1, $2, ...` um.
// Für SQLite bleibt die Query unverändert.
func (s *Store) rebind(query string) string {
	if s.dialect != DialectPostgres {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(fmt.Sprint(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
