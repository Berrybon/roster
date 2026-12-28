package store

import (
	"context"
	"sort"
	"strings"
	"time"
)

// SoftwareNote ist eine Freitext-Notiz zu einem Programm – für die ganze Flotte
// (DeviceID leer) oder für ein einzelnes Gerät.
type SoftwareNote struct {
	Name      string    `json:"name"`
	DeviceID  string    `json:"device_id,omitempty"`
	Note      string    `json:"note"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

// FleetSoftwareNotes liefert alle Flotten-Notizen nach Programmname.
func (s *Store) FleetSoftwareNotes(ctx context.Context) (map[string]SoftwareNote, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, note, updated_by, updated_at FROM software_notes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SoftwareNote{}
	for rows.Next() {
		var n SoftwareNote
		if err := rows.Scan(&n.Name, &n.Note, &n.UpdatedBy, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out[n.Name] = n
	}
	return out, rows.Err()
}

// DeviceSoftwareNotes liefert die Flotten-Notizen und die Notizen dieses Geräts
// (DeviceID gesetzt) – das Frontend zeigt beide an.
func (s *Store) DeviceSoftwareNotes(ctx context.Context, deviceID string) ([]SoftwareNote, error) {
	fleet, err := s.FleetSoftwareNotes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SoftwareNote, 0, len(fleet))
	for _, n := range fleet {
		out = append(out, n)
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT name, note, updated_by, updated_at FROM device_software_notes WHERE device_id = ?`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		n := SoftwareNote{DeviceID: deviceID}
		if err := rows.Scan(&n.Name, &n.Note, &n.UpdatedBy, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].DeviceID < out[j].DeviceID
	})
	return out, nil
}

// SetSoftwareNote speichert eine Notiz (deviceID leer = Flotte); eine leere Notiz löscht sie.
func (s *Store) SetSoftwareNote(ctx context.Context, deviceID, name, note, by string) error {
	note = strings.TrimSpace(note)
	now := time.Now().UTC()
	if deviceID == "" {
		if note == "" {
			_, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM software_notes WHERE name = ?`), name)
			return err
		}
		_, err := s.db.ExecContext(ctx, s.rebind(`INSERT INTO software_notes (name, note, updated_by, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (name) DO UPDATE SET note = excluded.note, updated_by = excluded.updated_by, updated_at = excluded.updated_at`),
			name, note, by, now)
		return err
	}
	if note == "" {
		_, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM device_software_notes WHERE device_id = ? AND name = ?`), deviceID, name)
		return err
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`INSERT INTO device_software_notes (device_id, name, note, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (device_id, name) DO UPDATE SET note = excluded.note, updated_by = excluded.updated_by, updated_at = excluded.updated_at`),
		deviceID, name, note, by, now)
	return err
}
