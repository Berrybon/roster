package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
)

// LicensePatterns zerlegt eine Muster-Liste ("Office*, Visio") in LIKE-Muster.
func LicensePatterns(list string) []string {
	var out []string
	for _, p := range strings.Split(list, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		p = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(p)
		if strings.Contains(p, "*") {
			p = strings.ReplaceAll(p, "*", "%")
		} else {
			p = "%" + p + "%"
		}
		out = append(out, p)
	}
	return out
}

// licenseWhere baut die Bedingung auf software sw für Muster und Ausschlüsse.
func licenseWhere(l *model.SoftwareLicense) (string, []any) {
	var inc []string
	var args []any
	for _, p := range LicensePatterns(l.Pattern) {
		inc = append(inc, `lower(sw.name) LIKE ? ESCAPE '\'`)
		args = append(args, p)
	}
	if len(inc) == 0 {
		return "1=0", nil
	}
	where := "(" + strings.Join(inc, " OR ") + ")"
	for _, p := range LicensePatterns(l.Exclude) {
		where += ` AND lower(sw.name) NOT LIKE ? ESCAPE '\'`
		args = append(args, p)
	}
	return where, args
}

const licenseCols = `id, name, pattern, exclude, seats, supplier, order_ref, expires_at, notes, created_at, updated_at`

func scanLicense(row scanner) (*model.SoftwareLicense, error) {
	var l model.SoftwareLicense
	var exp sql.NullTime
	var upd time.Time
	if err := row.Scan(&l.ID, &l.Name, &l.Pattern, &l.Exclude, &l.Seats, &l.Supplier, &l.OrderRef, &exp, &l.Notes, &l.CreatedAt, &upd); err != nil {
		return nil, err
	}
	l.ExpiresAt = fmtDate(exp)
	l.UpdatedAt = &upd
	return &l, nil
}

// ListLicenses liefert alle Lizenzen (ohne Zählung).
func (s *Store) ListLicenses(ctx context.Context) ([]model.SoftwareLicense, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+licenseCols+` FROM software_licenses ORDER BY lower(name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SoftwareLicense{}
	for rows.Next() {
		l, err := scanLicense(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// GetLicense liefert eine Lizenz.
func (s *Store) GetLicense(ctx context.Context, id string) (*model.SoftwareLicense, error) {
	l, err := scanLicense(s.db.QueryRowContext(ctx, s.rebind(`SELECT `+licenseCols+` FROM software_licenses WHERE id=?`), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return l, err
}

// SaveLicense legt an (ID leer) oder ändert. Ändert sich das Ablaufdatum, die Platzzahl
// oder das Muster, wird der Alarm-Merker zurückgesetzt.
func (s *Store) SaveLicense(ctx context.Context, l *model.SoftwareLicense) error {
	exp, err := ParseDate(l.ExpiresAt)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if l.ID == "" {
		l.ID, l.CreatedAt = NewID(), now
		_, err = s.db.ExecContext(ctx, s.rebind(`INSERT INTO software_licenses (`+licenseCols+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			l.ID, l.Name, l.Pattern, l.Exclude, l.Seats, l.Supplier, l.OrderRef, exp, l.Notes, now, now)
		return err
	}
	res, err := s.db.ExecContext(ctx, s.rebind(`UPDATE software_licenses SET name=?, pattern=?, exclude=?, seats=?,
		supplier=?, order_ref=?, expires_at=?, notes=?, updated_at=?, alerted_status='' WHERE id=?`),
		l.Name, l.Pattern, l.Exclude, l.Seats, l.Supplier, l.OrderRef, exp, l.Notes, now, l.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteLicense entfernt eine Lizenz.
func (s *Store) DeleteLicense(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM software_licenses WHERE id=?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// LicenseDevices liefert die Geräte (nicht widerrufen), auf denen die Lizenz-Software
// installiert ist – je Gerät ein Eintrag (erster Treffer). allowed begrenzt auf
// Standorte (nil = alle).
func (s *Store) LicenseDevices(ctx context.Context, l *model.SoftwareLicense, allowed map[string]bool) ([]model.LicenseDevice, error) {
	where, args := licenseWhere(l)
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT d.id, d.hostname, COALESCE(d.site_id, ''), COALESCE(st.name, ''), COALESCE(c.name, ''), sw.name, sw.version, d.last_seen
		FROM software sw
		JOIN devices d ON d.id = sw.device_id
		LEFT JOIN sites st ON st.id = d.site_id
		LEFT JOIN clients c ON c.id = st.client_id
		WHERE d.revoked = FALSE AND `+where+`
		ORDER BY lower(d.hostname), sw.name`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.LicenseDevice{}
	seen := map[string]bool{}
	for rows.Next() {
		var d model.LicenseDevice
		var siteID string
		var last sql.NullTime
		if err := rows.Scan(&d.DeviceID, &d.Hostname, &siteID, &d.SiteName, &d.ClientName, &d.Software, &d.Version, &last); err != nil {
			return nil, err
		}
		if seen[d.DeviceID] || (allowed != nil && !allowed[siteID]) {
			continue
		}
		seen[d.DeviceID] = true
		if last.Valid {
			t := last.Time
			d.LastSeen = &t
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LicenseInstallCount zählt die Geräte mit der Software (alle Standorte).
func (s *Store) LicenseInstallCount(ctx context.Context, l *model.SoftwareLicense) (int, error) {
	where, args := licenseWhere(l)
	var n int
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(DISTINCT sw.device_id) FROM software sw JOIN devices d ON d.id = sw.device_id
		WHERE d.revoked = FALSE AND `+where), args...).Scan(&n)
	return n, err
}

// LicenseAlerted / SetLicenseAlerted: zuletzt gemeldeter Status (für einmalige Alarme).
func (s *Store) LicenseAlerted(ctx context.Context, id string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT alerted_status FROM software_licenses WHERE id=?`), id).Scan(&v)
	return v, err
}

func (s *Store) SetLicenseAlerted(ctx context.Context, id, status string) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`UPDATE software_licenses SET alerted_status=? WHERE id=?`), status, id)
	return err
}

// GlobalAlertChannels liefert aktive Kanäle ohne Geltungsbereich (für Meldungen, die
// kein einzelnes Gerät betreffen).
func (s *Store) GlobalAlertChannels(ctx context.Context) ([]model.AlertChannel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.type, c.name, c.enabled, c.config, c.min_severity FROM alert_channels c
		WHERE c.enabled = TRUE AND NOT EXISTS (SELECT 1 FROM alert_channel_assignments a WHERE a.channel_id = c.id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.AlertChannel
	for rows.Next() {
		ch, cfg := model.AlertChannel{}, ""
		if err := rows.Scan(&ch.ID, &ch.Type, &ch.Name, &ch.Enabled, &cfg, &ch.MinSeverity); err != nil {
			return nil, err
		}
		ch.Config = decodeChannelConfig(cfg)
		out = append(out, ch)
	}
	return out, rows.Err()
}
