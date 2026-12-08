package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
)

// GetAuthConfig lädt die Konfiguration der externen Anmeldung (leer, wenn keine).
func (s *Store) GetAuthConfig(ctx context.Context) (model.AuthConfig, error) {
	var c model.AuthConfig
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT config FROM auth_config WHERE id=1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if raw, err = unseal(raw); err != nil {
		return c, err
	}
	if raw == "" {
		return c, nil
	}
	return c, json.Unmarshal([]byte(raw), &c)
}

// SaveAuthConfig speichert die Konfiguration verschlüsselt (Upsert).
func (s *Store) SaveAuthConfig(ctx context.Context, c model.AuthConfig) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	enc, err := seal(string(b))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, s.rebind(`UPDATE auth_config SET config=?, updated_at=? WHERE id=1`), enc, now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_, err = s.db.ExecContext(ctx, s.rebind(`INSERT INTO auth_config (id, config, updated_at) VALUES (1, ?, ?)`), enc, now)
	}
	return err
}

// UserIDByExternal liefert die ID des Kontos zu einer externen Kennung.
func (s *Store) UserIDByExternal(ctx context.Context, src model.AuthSource, externalID string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT id FROM users WHERE auth_source=? AND external_id=?`),
		string(src), externalID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// SetUserExternalID verknüpft ein Konto mit seiner externen Kennung.
func (s *Store) SetUserExternalID(ctx context.Context, id, externalID string) error {
	return s.affect(s.db.ExecContext(ctx, s.rebind(`UPDATE users SET external_id=? WHERE id=?`), externalID, id))
}

// SyncExternalUser übernimmt Name, E-Mail und Rolle aus dem Verzeichnis/Anbieter.
func (s *Store) SyncExternalUser(ctx context.Context, id, username, email string, role model.Role) error {
	return s.affect(s.db.ExecContext(ctx, s.rebind(`UPDATE users SET username=?, email=?, role=? WHERE id=?`),
		username, email, string(role), id))
}
