package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
)

// InsertAudit schreibt einen Audit-Eintrag (fehlertolerant vom Aufrufer behandelt).
func (s *Store) InsertAudit(ctx context.Context, e model.AuditEntry) error {
	if e.ID == "" {
		e.ID = newID()
	}
	if e.DeviceID == "" {
		e.DeviceID = deviceIDFromPath(e.Path)
	}
	var uid any
	if e.UserID != "" {
		uid = e.UserID
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO audit_log (id, ts, user_id, username, action, method, path, status, ip, device_id, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		e.ID, e.TS.UTC(), uid, e.Username, e.Action, e.Method, e.Path, e.Status, e.IP, e.DeviceID, e.Detail)
	return err
}

// AuditFilter schränkt die Audit-Liste ein. Before (exklusiv) blättert zurück:
// der ts des letzten Eintrags der vorigen Seite.
type AuditFilter struct {
	Limit    int
	Before   *time.Time
	Username string
	DeviceID string
	Query    string // Teilstring in Aktion, Detail, Pfad oder Hostname
}

// ListAudit liefert die jüngsten Audit-Einträge.
func (s *Store) ListAudit(ctx context.Context, limit int) ([]model.AuditEntry, error) {
	return s.QueryAudit(ctx, AuditFilter{Limit: limit})
}

// QueryAudit liefert Audit-Einträge, neueste zuerst, gefiltert und seitenweise.
func (s *Store) QueryAudit(ctx context.Context, f AuditFilter) ([]model.AuditEntry, error) {
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 300
	}
	var where []string
	var args []any
	if f.Before != nil {
		where = append(where, "a.ts < ?")
		args = append(args, f.Before.UTC())
	}
	if f.Username != "" {
		where = append(where, "a.username = ?")
		args = append(args, f.Username)
	}
	if f.DeviceID != "" {
		where = append(where, "a.device_id = ?")
		args = append(args, f.DeviceID)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, "(LOWER(a.action) LIKE ? OR LOWER(a.detail) LIKE ? OR LOWER(a.path) LIKE ? OR LOWER(COALESCE(d.hostname,'')) LIKE ?)")
		args = append(args, like, like, like, like)
	}
	q := `SELECT a.id, a.ts, a.user_id, a.username, a.action, a.method, a.path, a.status, a.ip,
			a.device_id, a.detail, COALESCE(d.hostname, '')
		FROM audit_log a LEFT JOIN devices d ON d.id = a.device_id AND a.device_id <> ''`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY a.ts DESC LIMIT ?"
	args = append(args, f.Limit)
	rows, err := s.db.QueryContext(ctx, s.rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AuditEntry{}
	for rows.Next() {
		var e model.AuditEntry
		var uid sql.NullString
		if err := rows.Scan(&e.ID, &e.TS, &uid, &e.Username, &e.Action, &e.Method, &e.Path, &e.Status, &e.IP,
			&e.DeviceID, &e.Detail, &e.Hostname); err != nil {
			return nil, err
		}
		e.UserID = uid.String
		out = append(out, e)
	}
	return out, rows.Err()
}

// deviceIDFromPath zieht die Geräte-ID aus /devices/{id}/… bzw. /api/v1/devices/{id}/….
func deviceIDFromPath(p string) string {
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	p = strings.TrimPrefix(p, "/api/v1")
	rest, ok := strings.CutPrefix(p, "/devices/")
	if !ok {
		return ""
	}
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	return rest
}
