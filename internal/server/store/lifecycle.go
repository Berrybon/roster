package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
)

// Einstellungen der Garantie-Überwachung.
const (
	SettingWarrantyWarnDays = "warranty_warn_days" // Vorwarnzeit in Tagen (Standard 30)
	SettingWarrantyAlerts   = "warranty_alerts"    // "0" = keine Alarme, sonst an
)

const dateLayout = "2006-01-02"

// ParseDate liest ein Datum "2006-01-02" ("" = nil). Auch "02.01.2006" und
// "01/02/2006" (US, aus Hersteller-Exporten) werden akzeptiert.
func ParseDate(v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	if len(v) > 10 && v[10] == 'T' { // ISO mit Uhrzeit
		v = v[:10]
	}
	for _, l := range []string{dateLayout, "02.01.2006", "2.1.2006", "01/02/2006", "1/2/2006"} {
		if t, err := time.Parse(l, v); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("datum %q nicht lesbar (erwartet JJJJ-MM-TT)", v)
}

func fmtDate(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return t.Time.UTC().Format(dateLayout)
}

// GetDeviceLifecycle liefert die Lebenszyklus-Daten (leer, wenn keine gepflegt).
func (s *Store) GetDeviceLifecycle(ctx context.Context, deviceID string) (model.DeviceLifecycle, error) {
	l := model.DeviceLifecycle{DeviceID: deviceID}
	var purchase, warranty, updated sql.NullTime
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT asset_tag, purchase_date, warranty_end, supplier, order_ref, notes, updated_at
		FROM device_lifecycle WHERE device_id=?`), deviceID).
		Scan(&l.AssetTag, &purchase, &warranty, &l.Supplier, &l.OrderRef, &l.Notes, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	l.PurchaseDate, l.WarrantyEnd = fmtDate(purchase), fmtDate(warranty)
	if updated.Valid {
		t := updated.Time
		l.UpdatedAt = &t
	}
	return l, nil
}

// SaveDeviceLifecycle speichert die Daten (Upsert). Ändert sich das Garantieende, wird
// der Alarm-Merker zurückgesetzt – ein verlängerter Vertrag meldet sich neu.
func (s *Store) SaveDeviceLifecycle(ctx context.Context, l model.DeviceLifecycle) error {
	purchase, err := ParseDate(l.PurchaseDate)
	if err != nil {
		return fmt.Errorf("kaufdatum: %w", err)
	}
	warranty, err := ParseDate(l.WarrantyEnd)
	if err != nil {
		return fmt.Errorf("garantieende: %w", err)
	}
	old, err := s.GetDeviceLifecycle(ctx, l.DeviceID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if old.UpdatedAt != nil {
		reset := ""
		newEnd := ""
		if warranty != nil {
			newEnd = warranty.Format(dateLayout)
		}
		q := `UPDATE device_lifecycle SET asset_tag=?, purchase_date=?, warranty_end=?, supplier=?, order_ref=?, notes=?, updated_at=?`
		args := []any{l.AssetTag, purchase, warranty, l.Supplier, l.OrderRef, l.Notes, now}
		if newEnd != old.WarrantyEnd {
			q += `, alerted_status=?`
			args = append(args, reset)
		}
		args = append(args, l.DeviceID)
		_, err = s.db.ExecContext(ctx, s.rebind(q+` WHERE device_id=?`), args...)
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO device_lifecycle (device_id, asset_tag, purchase_date, warranty_end, supplier, order_ref, notes, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`),
		l.DeviceID, l.AssetTag, purchase, warranty, l.Supplier, l.OrderRef, l.Notes, now)
	return err
}

// WarrantyEntry ist ein Gerät mit Garantieende für die tägliche Prüfung.
type WarrantyEntry struct {
	DeviceID      string
	WarrantyEnd   time.Time
	AlertedStatus string
}

// ListWarranties liefert alle Geräte mit Garantieende.
func (s *Store) ListWarranties(ctx context.Context) ([]WarrantyEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.device_id, l.warranty_end, l.alerted_status FROM device_lifecycle l
		JOIN devices d ON d.id = l.device_id
		WHERE l.warranty_end IS NOT NULL AND d.revoked = FALSE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WarrantyEntry
	for rows.Next() {
		var e WarrantyEntry
		if err := rows.Scan(&e.DeviceID, &e.WarrantyEnd, &e.AlertedStatus); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetWarrantyAlerted merkt sich den gemeldeten Status.
func (s *Store) SetWarrantyAlerted(ctx context.Context, deviceID, status string) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`UPDATE device_lifecycle SET alerted_status=? WHERE device_id=?`), status, deviceID)
	return err
}

// DeviceMatchKeys liefert je Gerät Seriennummer und Hostname (für den CSV-Import).
type DeviceMatchKeys struct {
	ID, Serial, Hostname string
	SiteID               string
}

// ListDeviceMatchKeys liefert alle nicht widerrufenen Geräte mit Seriennummer/Hostname.
func (s *Store) ListDeviceMatchKeys(ctx context.Context) ([]DeviceMatchKeys, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, serial, hostname, COALESCE(site_id, '') FROM devices WHERE revoked = FALSE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeviceMatchKeys
	for rows.Next() {
		var k DeviceMatchKeys
		if err := rows.Scan(&k.ID, &k.Serial, &k.Hostname, &k.SiteID); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
