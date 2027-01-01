package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
)

// TodoFilter schränkt ListTodos ein. Allowed nil = alle Standorte (Daten-Scope).
type TodoFilter struct {
	DeviceID string
	OpenOnly bool
	Allowed  map[string]bool
}

const todoCols = `t.id, t.device_id, d.hostname, t.note, t.due_date, t.created_by, t.created_at, t.done_at, t.done_by, COALESCE(d.site_id, ''),
	COALESCE(st.name, ''), COALESCE(st.client_id, ''), COALESCE(cl.name, '')`

// todoFrom verbindet To-dos mit Gerät, Standort und Client (Namen für die To-do-Seite).
const todoFrom = ` FROM device_todos t JOIN devices d ON d.id = t.device_id
	LEFT JOIN sites st ON st.id = d.site_id LEFT JOIN clients cl ON cl.id = st.client_id`

func scanTodo(sc interface{ Scan(...any) error }) (model.DeviceTodo, string, error) {
	var t model.DeviceTodo
	var done sql.NullTime
	var site string
	err := sc.Scan(&t.ID, &t.DeviceID, &t.Hostname, &t.Note, &t.DueDate, &t.CreatedBy, &t.CreatedAt, &done, &t.DoneBy, &site,
		&t.SiteName, &t.ClientID, &t.ClientName)
	t.SiteID = site
	if done.Valid {
		v := done.Time
		t.DoneAt = &v
	}
	return t, site, err
}

// ListTodos liefert To-dos: offene zuerst (fällige vorn), dann erledigte (neueste vorn).
func (s *Store) ListTodos(ctx context.Context, f TodoFilter) ([]model.DeviceTodo, error) {
	q := `SELECT ` + todoCols + todoFrom + ` WHERE 1=1`
	var args []any
	if f.DeviceID != "" {
		q += ` AND t.device_id = ?`
		args = append(args, f.DeviceID)
	}
	if f.OpenOnly {
		q += ` AND t.done_at IS NULL`
	}
	q += ` ORDER BY CASE WHEN t.done_at IS NULL THEN 0 ELSE 1 END,
		CASE WHEN t.due_date = '' THEN 1 ELSE 0 END, t.due_date, t.created_at DESC`
	rows, err := s.db.QueryContext(ctx, s.rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DeviceTodo{}
	var done []model.DeviceTodo
	for rows.Next() {
		t, site, err := scanTodo(rows)
		if err != nil {
			return nil, err
		}
		if f.Allowed != nil && !f.Allowed[site] {
			continue
		}
		if t.DoneAt != nil {
			done = append(done, t)
		} else {
			out = append(out, t)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Erledigte: zuletzt erledigte zuerst.
	for i := 1; i < len(done); i++ {
		for j := i; j > 0 && done[j].DoneAt.After(*done[j-1].DoneAt); j-- {
			done[j], done[j-1] = done[j-1], done[j]
		}
	}
	return append(out, done...), nil
}

// GetTodo liefert einen Eintrag samt Standort des Geräts (für die Scope-Prüfung).
func (s *Store) GetTodo(ctx context.Context, id string) (model.DeviceTodo, error) {
	t, _, err := scanTodo(s.db.QueryRowContext(ctx, s.rebind(`SELECT `+todoCols+todoFrom+` WHERE t.id = ?`), id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// CreateTodo legt einen Eintrag an.
func (s *Store) CreateTodo(ctx context.Context, t *model.DeviceTodo) error {
	t.ID = newID()
	t.Note = strings.TrimSpace(t.Note)
	t.CreatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx, s.rebind(`INSERT INTO device_todos (id, device_id, note, due_date, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`), t.ID, t.DeviceID, t.Note, t.DueDate, t.CreatedBy, t.CreatedAt)
	return err
}

// UpdateTodo ändert Notiz und Fälligkeit.
func (s *Store) UpdateTodo(ctx context.Context, id, note, due string) error {
	return s.execOne(ctx, `UPDATE device_todos SET note = ?, due_date = ? WHERE id = ?`, strings.TrimSpace(note), due, id)
}

// SetTodoDone hakt einen Eintrag ab (by = Benutzer) bzw. öffnet ihn wieder (done false).
// Ein schon erledigter Eintrag behält beim erneuten Abhaken Zeit und Benutzer.
func (s *Store) SetTodoDone(ctx context.Context, id string, done bool, by string) error {
	if !done {
		return s.execOne(ctx, `UPDATE device_todos SET done_at = NULL, done_by = '' WHERE id = ?`, id)
	}
	if _, err := s.db.ExecContext(ctx, s.rebind(`UPDATE device_todos SET done_at = ?, done_by = ? WHERE id = ? AND done_at IS NULL`),
		time.Now().UTC(), by, id); err != nil {
		return err
	}
	_, err := s.GetTodo(ctx, id)
	return err
}

// DeleteTodo löscht einen Eintrag.
func (s *Store) DeleteTodo(ctx context.Context, id string) error {
	return s.execOne(ctx, `DELETE FROM device_todos WHERE id = ?`, id)
}

func (s *Store) execOne(ctx context.Context, q string, args ...any) error {
	res, err := s.db.ExecContext(ctx, s.rebind(q), args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// attachTodoCounts trägt die Zahl offener To-dos in die Geräte ein (eine Abfrage).
func (s *Store) attachTodoCounts(ctx context.Context, devs []model.Device) error {
	if len(devs) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT device_id, COUNT(*) FROM device_todos WHERE done_at IS NULL GROUP BY device_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	n := map[string]int{}
	for rows.Next() {
		var id string
		var c int
		if err := rows.Scan(&id, &c); err != nil {
			return err
		}
		n[id] = c
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range devs {
		devs[i].TodosOpen = n[devs[i].ID]
	}
	return nil
}
