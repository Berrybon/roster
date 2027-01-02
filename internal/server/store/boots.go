package store

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
)

// Start-Verlauf: Der Server leitet den Startzeitpunkt aus der gemeldeten Laufzeit ab und
// legt bei jedem neuen Start eine Zeile an. Der letzte bekannte Start je Gerät liegt im
// Speicher, damit ein normaler Check-in keine zusätzliche Abfrage kostet.

const (
	bootJitter = 3 * time.Minute // Schwankung von Meldezeit/Uptime, die kein neuer Start ist
	bootsKeep  = 200             // Einträge je Gerät
	bootsPrune = 250             // ab so vielen wird auf bootsKeep gekürzt
)

var lastBoot sync.Map // deviceID -> time.Time

// RecordBoot vermerkt einen Start, wenn bootAt nicht zum zuletzt bekannten passt.
// lastSeenBefore ist die letzte Meldung vor diesem Check-in.
func (s *Store) RecordBoot(ctx context.Context, deviceID string, bootAt time.Time, lastSeenBefore *time.Time) error {
	bootAt = bootAt.UTC().Truncate(time.Second)
	prev, ok := lastBoot.Load(deviceID)
	if !ok {
		// ORDER BY statt MAX(): SQLite liefert MAX() als Text, nicht als Zeitstempel.
		var at time.Time
		err := s.db.QueryRowContext(ctx, s.rebind(`SELECT boot_at FROM device_boots WHERE device_id=? ORDER BY boot_at DESC LIMIT 1`), deviceID).Scan(&at)
		switch {
		case err == nil:
			prev, ok = at.UTC(), true
		case err != sql.ErrNoRows:
			return err
		}
	}
	if ok {
		d := bootAt.Sub(prev.(time.Time))
		if d < bootJitter && d > -bootJitter {
			lastBoot.Store(deviceID, prev)
			return nil
		}
		if d < 0 {
			// Uhr zurückgestellt o. Ä.: nicht als Start werten, nur merken.
			lastBoot.Store(deviceID, bootAt)
			return nil
		}
	}
	var before any
	// Nur eine Meldung vor dem Start zählt als „davor gesehen“ – beim ersten Check-in
	// nach der Anmeldung gibt es keine.
	if lastSeenBefore != nil && lastSeenBefore.Before(bootAt) {
		before = lastSeenBefore.UTC()
	}
	if ok || lastSeenBefore != nil {
		if _, err := s.db.ExecContext(ctx, s.rebind(`
			INSERT INTO device_boots (device_id, boot_at, last_seen_before) VALUES (?, ?, ?)
			ON CONFLICT (device_id, boot_at) DO NOTHING`), deviceID, bootAt, before); err != nil {
			return err
		}
		s.pruneBoots(ctx, deviceID)
	} else {
		// Allererster Check-in: den laufenden Start ohne „davor“ festhalten.
		if _, err := s.db.ExecContext(ctx, s.rebind(`
			INSERT INTO device_boots (device_id, boot_at) VALUES (?, ?)
			ON CONFLICT (device_id, boot_at) DO NOTHING`), deviceID, bootAt); err != nil {
			return err
		}
	}
	lastBoot.Store(deviceID, bootAt)
	return nil
}

func (s *Store) pruneBoots(ctx context.Context, deviceID string) {
	var n int
	if s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM device_boots WHERE device_id=?`), deviceID).Scan(&n) != nil || n <= bootsPrune {
		return
	}
	_, _ = s.db.ExecContext(ctx, s.rebind(`
		DELETE FROM device_boots WHERE device_id=? AND boot_at < (
			SELECT boot_at FROM device_boots WHERE device_id=? ORDER BY boot_at DESC LIMIT 1 OFFSET ?)`),
		deviceID, deviceID, bootsKeep-1)
}

// DeviceBoots liefert die Starts eines Geräts, neueste zuerst.
func (s *Store) DeviceBoots(ctx context.Context, deviceID string, limit int) ([]model.DeviceBoot, error) {
	if limit <= 0 || limit > bootsKeep {
		limit = bootsKeep
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT boot_at, last_seen_before FROM device_boots WHERE device_id=? ORDER BY boot_at DESC LIMIT ?`), deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DeviceBoot{}
	for rows.Next() {
		var b model.DeviceBoot
		var before sql.NullTime
		if err := rows.Scan(&b.BootAt, &before); err != nil {
			return nil, err
		}
		if before.Valid {
			t := before.Time
			b.LastSeenBefore = &t
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// forgetBoot vergisst den gemerkten Start (Gerät gelöscht).
func forgetBoot(deviceID string) { lastBoot.Delete(deviceID) }
