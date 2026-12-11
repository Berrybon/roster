package store

import (
	"bufio"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
)

// Sicherung von Roster selbst: ein datenbankneutrales, gzip-komprimiertes JSON-Lines-
// Format. Damit lässt sich eine SQLite-Sicherung auch in PostgreSQL zurückspielen (und
// umgekehrt). Geheimnisse bleiben so verschlüsselt, wie sie in der Datenbank liegen –
// zum Wiederherstellen braucht es denselben Schlüssel (secret.key).
//
// Aufbau: 1. Zeile Kopf (backupHeader), danach je Tabelle eine Zeile backupTable und deren
// Zeilen als JSON-Arrays. Die Tabellen stehen in einer Reihenfolge, in der Fremdschlüssel
// erfüllt sind; Spalten, die einen Zyklus bilden (z. B. Selbstbezug), werden erst
// eingefügt, wenn alle Zeilen da sind (Deferred).

const backupFormat = "roster-backup"

type backupHeader struct {
	Format        string    `json:"format"`
	FormatVersion int       `json:"format_version"`
	SchemaVersion int64     `json:"schema_version"`
	App           string    `json:"app_version"`
	Dialect       string    `json:"dialect"`
	Created       time.Time `json:"created"`
}

type backupTable struct {
	Table    string   `json:"table"`
	Columns  []string `json:"columns"`
	Deferred []string `json:"deferred,omitempty"`
	Rows     int64    `json:"-"`
}

// BackupInfo fasst eine geschriebene Sicherung zusammen.
type BackupInfo struct {
	SchemaVersion int64            `json:"schema_version"`
	Tables        int              `json:"tables"`
	Rows          int64            `json:"rows"`
	PerTable      map[string]int64 `json:"-"`
}

// queryer ist eine Transaktion oder Verbindung, über die gelesen wird.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// SchemaVersion liefert die Version der zuletzt angewendeten Migration.
func (s *Store) SchemaVersion(ctx context.Context) (int64, error) {
	var v int64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&v)
	return v, err
}

// Backup schreibt eine konsistente Sicherung aller Tabellen nach w. Der Server kann
// währenddessen weiterlaufen: SQLite liest in einer eigenen Lese-Transaktion (WAL-
// Snapshot, ohne Schreibsperre), PostgreSQL in einer Repeatable-Read-Transaktion.
func (s *Store) Backup(ctx context.Context, w io.Writer, appVersion string) (BackupInfo, error) {
	info := BackupInfo{PerTable: map[string]int64{}}
	var q queryer
	if s.dialect == DialectPostgres {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
		if err != nil {
			return info, err
		}
		defer tx.Rollback() //nolint:errcheck
		q = tx
	} else {
		conn, err := s.db.Conn(ctx)
		if err != nil {
			return info, err
		}
		defer conn.Close()
		// Bewusst nicht BeginTx: die DSN erzwingt BEGIN IMMEDIATE (Schreibsperre).
		if _, err := conn.ExecContext(ctx, `BEGIN DEFERRED`); err != nil {
			return info, err
		}
		defer conn.ExecContext(context.WithoutCancel(ctx), `ROLLBACK`) //nolint:errcheck
		q = conn
	}

	ver, err := scanInt(ctx, q, `SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied`)
	if err != nil {
		return info, fmt.Errorf("schemaversion: %w", err)
	}
	info.SchemaVersion = ver
	tables, err := s.schema(ctx, q)
	if err != nil {
		return info, err
	}
	order, deferred, err := insertOrder(tables)
	if err != nil {
		return info, err
	}

	zw := gzip.NewWriter(w)
	bw := bufio.NewWriterSize(zw, 256<<10)
	enc := json.NewEncoder(bw)
	dialect := "sqlite"
	if s.dialect == DialectPostgres {
		dialect = "postgres"
	}
	if err := enc.Encode(backupHeader{Format: backupFormat, FormatVersion: 1, SchemaVersion: ver, App: appVersion, Dialect: dialect, Created: time.Now().UTC()}); err != nil {
		return info, err
	}
	for _, name := range order {
		t := tables[name]
		cols := make([]string, len(t.cols))
		for i, c := range t.cols {
			cols[i] = c.name
		}
		if err := enc.Encode(backupTable{Table: name, Columns: cols, Deferred: deferred[name]}); err != nil {
			return info, err
		}
		n, err := dumpTable(ctx, q, enc, name, cols)
		if err != nil {
			return info, fmt.Errorf("tabelle %s: %w", name, err)
		}
		info.PerTable[name] = n
		info.Rows += n
		info.Tables++
	}
	if err := bw.Flush(); err != nil {
		return info, err
	}
	return info, zw.Close()
}

func scanInt(ctx context.Context, q queryer, query string) (int64, error) {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var v int64
	if rows.Next() {
		err = rows.Scan(&v)
	}
	if err == nil {
		err = rows.Err()
	}
	return v, err
}

func quoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func dumpTable(ctx context.Context, q queryer, enc *json.Encoder, table string, cols []string) (int64, error) {
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = quoteIdent(c)
	}
	rows, err := q.QueryContext(ctx, `SELECT `+strings.Join(quoted, ", ")+` FROM `+quoteIdent(table))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	out := make([]any, len(cols))
	var n int64
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return n, err
		}
		for i, v := range vals {
			out[i] = encodeValue(v)
		}
		if err := enc.Encode(out); err != nil {
			return n, err
		}
		n++
	}
	return n, rows.Err()
}

// encodeValue macht einen gelesenen Wert JSON-tauglich; Typen, die JSON nicht kennt,
// bekommen eine Markierung ({"t":…} Zeit, {"b":…} Bytes, {"f":…} NaN/Inf).
func encodeValue(v any) any {
	switch x := v.(type) {
	case time.Time:
		return map[string]string{"t": x.UTC().Format(time.RFC3339Nano)}
	case []byte:
		return map[string]string{"b": base64.StdEncoding.EncodeToString(x)}
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return map[string]string{"f": strconv.FormatFloat(x, 'g', -1, 64)}
		}
	case float32:
		return encodeValue(float64(x))
	}
	return v
}

// --- Schema ---

type colInfo struct {
	name     string
	kind     string // bool, int, float, time, bytes, text
	nullable bool
}

type fkInfo struct{ col, ref string }

type tableInfo struct {
	name string
	cols []colInfo
	fks  []fkInfo
	pk   []string
}

func kindOf(decl string) string {
	d := strings.ToLower(decl)
	switch {
	case strings.Contains(d, "bool"):
		return "bool"
	case strings.Contains(d, "time") || strings.Contains(d, "date"):
		return "time"
	case strings.Contains(d, "int"):
		return "int"
	case strings.Contains(d, "real") || strings.Contains(d, "double") || strings.Contains(d, "float") || strings.Contains(d, "numeric"):
		return "float"
	case strings.Contains(d, "blob") || strings.Contains(d, "bytea"):
		return "bytes"
	}
	return "text"
}

// schema liest Tabellen, Spalten, Primärschlüssel und Fremdschlüssel (ohne goose_db_version).
func (s *Store) schema(ctx context.Context, q queryer) (map[string]*tableInfo, error) {
	out := map[string]*tableInfo{}
	if s.dialect == DialectPostgres {
		rows, err := q.QueryContext(ctx, `
			SELECT c.table_name, c.column_name, c.data_type, c.is_nullable = 'YES'
			FROM information_schema.columns c JOIN information_schema.tables t
			  ON t.table_schema = c.table_schema AND t.table_name = c.table_name
			WHERE c.table_schema = current_schema() AND t.table_type = 'BASE TABLE' AND c.table_name <> 'goose_db_version'
			ORDER BY c.table_name, c.ordinal_position`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var tbl, col, typ string
			var null bool
			if err := rows.Scan(&tbl, &col, &typ, &null); err != nil {
				rows.Close()
				return nil, err
			}
			t := out[tbl]
			if t == nil {
				t = &tableInfo{name: tbl}
				out[tbl] = t
			}
			t.cols = append(t.cols, colInfo{name: col, kind: kindOf(typ), nullable: null})
		}
		rows.Close()
		rows, err = q.QueryContext(ctx, `
			SELECT tc.table_name, tc.constraint_type, kcu.column_name, COALESCE(ccu.table_name, '')
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON kcu.constraint_name = tc.constraint_name AND kcu.table_schema = tc.table_schema
			LEFT JOIN information_schema.constraint_column_usage ccu
			  ON tc.constraint_type = 'FOREIGN KEY' AND ccu.constraint_name = tc.constraint_name AND ccu.table_schema = tc.table_schema
			WHERE tc.table_schema = current_schema() AND tc.constraint_type IN ('PRIMARY KEY', 'FOREIGN KEY')
			ORDER BY tc.table_name, kcu.ordinal_position`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var tbl, typ, col, ref string
			if err := rows.Scan(&tbl, &typ, &col, &ref); err != nil {
				return nil, err
			}
			t := out[tbl]
			if t == nil {
				continue
			}
			if typ == "PRIMARY KEY" {
				t.pk = append(t.pk, col)
			} else {
				t.fks = append(t.fks, fkInfo{col: col, ref: ref})
			}
		}
		return out, rows.Err()
	}

	rows, err := q.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name <> 'goose_db_version' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, n)
	}
	rows.Close()
	for _, n := range names {
		t := &tableInfo{name: n}
		out[n] = t
		cr, err := q.QueryContext(ctx, `SELECT name, type, "notnull", pk FROM pragma_table_info(?) ORDER BY cid`, n)
		if err != nil {
			return nil, err
		}
		type pkc struct {
			name string
			pos  int
		}
		var pks []pkc
		for cr.Next() {
			var col, typ string
			var notnull, pk int
			if err := cr.Scan(&col, &typ, &notnull, &pk); err != nil {
				cr.Close()
				return nil, err
			}
			t.cols = append(t.cols, colInfo{name: col, kind: kindOf(typ), nullable: notnull == 0 && pk == 0})
			if pk > 0 {
				pks = append(pks, pkc{col, pk})
			}
		}
		cr.Close()
		sort.Slice(pks, func(i, j int) bool { return pks[i].pos < pks[j].pos })
		for _, p := range pks {
			t.pk = append(t.pk, p.name)
		}
		fr, err := q.QueryContext(ctx, `SELECT "table", "from" FROM pragma_foreign_key_list(?)`, n)
		if err != nil {
			return nil, err
		}
		for fr.Next() {
			var ref, col string
			if err := fr.Scan(&ref, &col); err != nil {
				fr.Close()
				return nil, err
			}
			t.fks = append(t.fks, fkInfo{col: col, ref: ref})
		}
		fr.Close()
	}
	return out, nil
}

// insertOrder sortiert die Tabellen so, dass referenzierte zuerst kommen. Selbstbezüge
// und Zyklen werden über nullbare Spalten aufgelöst, die erst nach allen Zeilen gesetzt
// werden (deferred).
func insertOrder(tables map[string]*tableInfo) ([]string, map[string][]string, error) {
	deferred := map[string][]string{}
	nullable := func(t *tableInfo, col string) bool {
		for _, c := range t.cols {
			if c.name == col {
				return c.nullable
			}
		}
		return false
	}
	// offene Abhängigkeiten: tabelle → (referenzierte tabelle → spalten)
	deps := map[string]map[string][]string{}
	for name, t := range tables {
		deps[name] = map[string][]string{}
		for _, fk := range t.fks {
			if _, ok := tables[fk.ref]; !ok {
				continue
			}
			if fk.ref == name {
				if !nullable(t, fk.col) {
					return nil, nil, fmt.Errorf("%s.%s: nicht-nullbarer Selbstbezug", name, fk.col)
				}
				deferred[name] = append(deferred[name], fk.col)
				continue
			}
			deps[name][fk.ref] = append(deps[name][fk.ref], fk.col)
		}
	}
	names := make([]string, 0, len(tables))
	for n := range tables {
		names = append(names, n)
	}
	sort.Strings(names)
	done := map[string]bool{}
	var order []string
	for len(order) < len(names) {
		progress := false
		for _, n := range names {
			if done[n] {
				continue
			}
			ready := true
			for ref := range deps[n] {
				if !done[ref] {
					ready = false
					break
				}
			}
			if ready {
				done[n], progress = true, true
				order = append(order, n)
			}
		}
		if progress {
			continue
		}
		// Zyklus: eine nullbare Abhängigkeit zurückstellen.
		broke := false
		for _, n := range names {
			if done[n] {
				continue
			}
			for ref, cols := range deps[n] {
				if done[ref] {
					continue
				}
				all := true
				for _, c := range cols {
					if !nullable(tables[n], c) {
						all = false
					}
				}
				if all {
					deferred[n] = append(deferred[n], cols...)
					delete(deps[n], ref)
					broke = true
					break
				}
			}
			if broke {
				break
			}
		}
		if !broke {
			return nil, nil, errors.New("fremdschlüssel-zyklus ohne nullbare spalte")
		}
	}
	for n := range deferred {
		sort.Strings(deferred[n])
	}
	return order, deferred, nil
}

// --- Wiederherstellen ---

// RestoreOptions steuert RestoreBackup.
type RestoreOptions struct {
	// Replace leert eine nicht leere Zieldatenbank vorher. Ohne Replace muss sie leer sein
	// (frisch angelegt bzw. nur Migrationen).
	Replace bool
	// Progress wird nach jeder Tabelle aufgerufen (optional).
	Progress func(table string, rows int64)
}

// RestoreBackup spielt eine Sicherung in die Datenbank databaseURL ein. Die Datenbank
// wird dafür genau auf den Schemastand der Sicherung migriert, befüllt und danach auf
// den aktuellen Stand gebracht – so laufen auch Daten-Migrationen nach einer älteren
// Sicherung korrekt.
func RestoreBackup(ctx context.Context, databaseURL string, r io.Reader, opt RestoreOptions) (BackupInfo, error) {
	info := BackupInfo{PerTable: map[string]int64{}}
	zr, err := gzip.NewReader(r)
	if err != nil {
		return info, fmt.Errorf("keine roster-sicherung (gzip): %w", err)
	}
	defer zr.Close()
	dec := json.NewDecoder(bufio.NewReaderSize(zr, 256<<10))
	dec.UseNumber()
	var h backupHeader
	if err := dec.Decode(&h); err != nil || h.Format != backupFormat {
		return info, errors.New("keine roster-sicherung (kopf fehlt)")
	}
	if h.FormatVersion != 1 {
		return info, fmt.Errorf("sicherungsformat %d wird nicht unterstützt", h.FormatVersion)
	}
	info.SchemaVersion = h.SchemaVersion
	latest, err := latestMigration()
	if err != nil {
		return info, err
	}
	if h.SchemaVersion > latest {
		return info, fmt.Errorf("die sicherung stammt aus einer neueren roster-version (schema %d, dieser server kennt %d) – bitte zuerst den server aktualisieren", h.SchemaVersion, latest)
	}

	s, err := openAt(databaseURL, h.SchemaVersion)
	if err != nil {
		return info, err
	}
	defer s.Close()
	if cur, err := s.SchemaVersion(ctx); err != nil {
		return info, err
	} else if cur != h.SchemaVersion {
		return info, fmt.Errorf("die zieldatenbank ist bereits auf schema %d, die sicherung auf %d – bitte in eine leere datenbank wiederherstellen", cur, h.SchemaVersion)
	}
	tables, err := s.schema(ctx, s.db)
	if err != nil {
		return info, err
	}
	if err := s.prepareTarget(ctx, tables, opt.Replace); err != nil {
		return info, err
	}

	type pendingUpdate struct {
		table string
		pk    []string
		cols  []string
		rows  [][]any // pk-werte gefolgt von den zurückgestellten werten
	}
	var pending []pendingUpdate

	var next json.RawMessage // bereits gelesener Kopf der nächsten Tabelle
	for {
		var bt backupTable
		if next == nil {
			if err := dec.Decode(&next); err == io.EOF {
				break
			} else if err != nil {
				return info, fmt.Errorf("sicherung lesen: %w", err)
			}
		}
		if err := json.Unmarshal(next, &bt); err != nil || bt.Table == "" {
			return info, errors.New("sicherung beschädigt (tabellenkopf erwartet)")
		}
		next = nil
		t := tables[bt.Table]
		if t == nil {
			return info, fmt.Errorf("tabelle %s gibt es in der zieldatenbank nicht", bt.Table)
		}
		kinds := map[string]colInfo{}
		for _, c := range t.cols {
			kinds[c.name] = c
		}
		for _, c := range bt.Columns {
			if _, ok := kinds[c]; !ok {
				return info, fmt.Errorf("spalte %s.%s gibt es in der zieldatenbank nicht", bt.Table, c)
			}
		}
		isDeferred := map[string]bool{}
		for _, c := range bt.Deferred {
			isDeferred[c] = true
		}
		pu := pendingUpdate{table: bt.Table, pk: t.pk, cols: bt.Deferred}
		pkIdx := make([]int, len(t.pk))
		for i, p := range t.pk {
			pkIdx[i] = -1
			for j, c := range bt.Columns {
				if c == p {
					pkIdx[i] = j
				}
			}
			if pkIdx[i] < 0 && len(bt.Deferred) > 0 {
				return info, fmt.Errorf("tabelle %s: primärschlüssel fehlt in der sicherung", bt.Table)
			}
		}
		if len(bt.Deferred) > 0 && len(t.pk) == 0 {
			return info, fmt.Errorf("tabelle %s: zurückgestellte spalten ohne primärschlüssel", bt.Table)
		}

		quoted := make([]string, len(bt.Columns))
		for i, c := range bt.Columns {
			quoted[i] = quoteIdent(c)
		}
		// Mehrzeilige INSERTs: ein Vielfaches schneller als eine Anweisung je Zeile. Die
		// Zahl der Platzhalter bleibt unter den Grenzen beider Datenbanken (SQLite 32766).
		perRow := "(" + strings.TrimSuffix(strings.Repeat("?, ", len(bt.Columns)), ", ") + ")"
		batch := 30000 / len(bt.Columns)
		if batch > 500 {
			batch = 500
		}
		insertSQL := func(rows int) string {
			return s.rebind(`INSERT INTO ` + quoteIdent(bt.Table) + ` (` + strings.Join(quoted, ", ") + `) VALUES ` +
				strings.TrimSuffix(strings.Repeat(perRow+", ", rows), ", "))
		}
		fullInsert := ""

		var n int64
		var buf []any
		bufRows := 0
		var tx *sql.Tx
		var full *sql.Stmt
		flush := func(end bool) error {
			if bufRows == 0 {
				return nil
			}
			if tx == nil {
				var err error
				if tx, err = s.db.BeginTx(ctx, nil); err != nil {
					return err
				}
			}
			var err error
			if bufRows == batch {
				if full == nil {
					if fullInsert == "" {
						fullInsert = insertSQL(batch)
					}
					full, err = tx.PrepareContext(ctx, fullInsert)
				}
				if err == nil {
					_, err = full.ExecContext(ctx, buf...)
				}
			} else {
				_, err = tx.ExecContext(ctx, insertSQL(bufRows), buf...)
			}
			if err != nil {
				tx.Rollback() //nolint:errcheck
				tx, full = nil, nil
				return fmt.Errorf("tabelle %s, zeilen bis %d: %w", bt.Table, n, err)
			}
			buf, bufRows = buf[:0], 0
			// Alle ~20 000 Zeilen festschreiben: begrenzt WAL/Sperren bei großen Tabellen.
			if end || n%20000 < int64(batch) {
				if full != nil {
					full.Close()
					full = nil
				}
				err = tx.Commit()
				tx = nil
			}
			return err
		}
		for {
			// Zeilen sind Arrays; die nächste Tabellen-Kopfzeile ist ein Objekt.
			var item json.RawMessage
			if err := dec.Decode(&item); err == io.EOF {
				break
			} else if err != nil {
				return info, fmt.Errorf("tabelle %s: %w", bt.Table, err)
			}
			if len(item) > 0 && item[0] == '{' {
				next = item
				break
			}
			var raw []json.RawMessage
			if err := json.Unmarshal(item, &raw); err != nil {
				return info, fmt.Errorf("tabelle %s: %w", bt.Table, err)
			}
			if len(raw) != len(bt.Columns) {
				return info, fmt.Errorf("tabelle %s: zeile mit %d statt %d werten", bt.Table, len(raw), len(bt.Columns))
			}
			args := make([]any, len(raw))
			var later []any
			for i, rm := range raw {
				v, err := decodeValue(rm, kinds[bt.Columns[i]].kind)
				if err != nil {
					return info, fmt.Errorf("%s.%s: %w", bt.Table, bt.Columns[i], err)
				}
				if isDeferred[bt.Columns[i]] {
					later = append(later, v)
					v = nil
				}
				args[i] = v
			}
			if len(bt.Deferred) > 0 {
				row := make([]any, 0, len(pkIdx)+len(later))
				for _, j := range pkIdx {
					row = append(row, args[j])
				}
				pu.rows = append(pu.rows, append(row, later...))
			}
			buf = append(buf, args...)
			bufRows++
			n++
			if bufRows == batch {
				if err := flush(false); err != nil {
					return info, err
				}
			}
		}
		if err := flush(true); err != nil {
			return info, err
		}
		if tx != nil {
			if full != nil {
				full.Close()
			}
			if err := tx.Commit(); err != nil {
				return info, err
			}
		}
		if len(pu.rows) > 0 {
			pending = append(pending, pu)
		}
		info.PerTable[bt.Table] = n
		info.Rows += n
		info.Tables++
		if opt.Progress != nil {
			opt.Progress(bt.Table, n)
		}
	}

	// Zurückgestellte Fremdschlüssel nachtragen.
	for _, pu := range pending {
		sets := make([]string, len(pu.cols))
		for i, c := range pu.cols {
			sets[i] = quoteIdent(c) + " = ?"
		}
		where := make([]string, len(pu.pk))
		for i, p := range pu.pk {
			where[i] = quoteIdent(p) + " = ?"
		}
		q := s.rebind(`UPDATE ` + quoteIdent(pu.table) + ` SET ` + strings.Join(sets, ", ") + ` WHERE ` + strings.Join(where, " AND "))
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return info, err
		}
		for _, row := range pu.rows {
			pkv, vals := row[:len(pu.pk)], row[len(pu.pk):]
			skip := true
			for _, v := range vals {
				if v != nil {
					skip = false
				}
			}
			if skip {
				continue
			}
			if _, err := tx.ExecContext(ctx, q, append(append([]any{}, vals...), pkv...)...); err != nil {
				tx.Rollback() //nolint:errcheck
				return info, fmt.Errorf("tabelle %s: verweise nachtragen: %w", pu.table, err)
			}
		}
		if err := tx.Commit(); err != nil {
			return info, err
		}
	}
	// Auf den aktuellen Stand bringen (inkl. Daten-Migrationen).
	if err := s.migrate(); err != nil {
		return info, err
	}
	return info, nil
}

func decodeValue(rm json.RawMessage, kind string) (any, error) {
	if len(rm) == 0 || string(rm) == "null" {
		return nil, nil
	}
	switch rm[0] {
	case '{':
		var m map[string]string
		if err := json.Unmarshal(rm, &m); err != nil {
			return nil, err
		}
		switch {
		case m["t"] != "":
			t, err := time.Parse(time.RFC3339Nano, m["t"])
			if err != nil {
				return nil, err
			}
			if kind == "text" {
				return t.Format(time.RFC3339Nano), nil
			}
			return t, nil
		case m["b"] != "" || len(m) == 1 && hasKey(m, "b"):
			b, err := base64.StdEncoding.DecodeString(m["b"])
			if err != nil {
				return nil, err
			}
			if kind == "text" {
				return string(b), nil
			}
			return b, nil
		case m["f"] != "":
			return strconv.ParseFloat(m["f"], 64)
		}
		return nil, fmt.Errorf("unbekannter wert %s", rm)
	case '"':
		var s string
		if err := json.Unmarshal(rm, &s); err != nil {
			return nil, err
		}
		switch kind {
		case "bool":
			return s == "1" || strings.EqualFold(s, "true") || strings.EqualFold(s, "t"), nil
		case "time":
			return parseLooseTime(s)
		case "int":
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				return n, nil
			}
		case "float":
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				return f, nil
			}
		case "bytes":
			return []byte(s), nil
		}
		return s, nil
	case 't', 'f':
		b := string(rm) == "true"
		switch kind {
		case "int", "float":
			if b {
				return int64(1), nil
			}
			return int64(0), nil
		case "text":
			return strconv.FormatBool(b), nil
		}
		return b, nil
	default: // Zahl
		num := json.Number(rm)
		switch kind {
		case "bool":
			return num.String() != "0", nil
		case "float":
			return num.Float64()
		case "text":
			return num.String(), nil
		case "time":
			if n, err := num.Int64(); err == nil {
				return time.Unix(n, 0).UTC(), nil
			}
		}
		if n, err := num.Int64(); err == nil {
			return n, nil
		}
		return num.Float64()
	}
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

// parseLooseTime liest Zeitangaben, wie SQLite sie als Text speichern kann.
func parseLooseTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999", "2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("zeitangabe %q nicht lesbar", s)
}

// prepareTarget prüft, dass die Zieldatenbank leer ist, oder leert sie (Replace).
func (s *Store) prepareTarget(ctx context.Context, tables map[string]*tableInfo, replace bool) error {
	order, _, err := insertOrder(tables)
	if err != nil {
		return err
	}
	var filled []string
	for _, n := range order {
		c, err := scanInt(ctx, s.db, `SELECT COUNT(*) FROM `+quoteIdent(n))
		if err != nil {
			return err
		}
		if c > 0 {
			filled = append(filled, n)
		}
	}
	if len(filled) == 0 {
		return nil
	}
	if !replace {
		return fmt.Errorf("die zieldatenbank enthält schon daten (%s) – leere datenbank verwenden oder ersetzen erlauben", strings.Join(filled, ", "))
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if s.dialect == DialectPostgres {
		quoted := make([]string, len(order))
		for i, n := range order {
			quoted[i] = quoteIdent(n)
		}
		if _, err := tx.ExecContext(ctx, `TRUNCATE `+strings.Join(quoted, ", ")+` CASCADE`); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		for i := len(order) - 1; i >= 0; i-- {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+quoteIdent(order[i])); err != nil {
				return fmt.Errorf("%s leeren: %w", order[i], err)
			}
		}
	}
	return tx.Commit()
}

// latestMigration liefert die höchste eingebettete Migrationsversion.
func latestMigration() (int64, error) {
	goose.SetBaseFS(migrationsFS)
	ms, err := goose.CollectMigrations("migrations", 0, goose.MaxVersion)
	if err != nil {
		return 0, err
	}
	if len(ms) == 0 {
		return 0, errors.New("keine migrationen eingebettet")
	}
	return ms[len(ms)-1].Version, nil
}

// openAt öffnet die Datenbank und migriert sie höchstens bis version.
func openAt(databaseURL string, version int64) (*Store, error) {
	s, err := openNoMigrate(databaseURL)
	if err != nil {
		return nil, err
	}
	if err := s.migrateTo(version); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}
