package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/shared/pbs"
)

// pbsCols sind die Spalten ohne Token-Secret.
const pbsCols = `id, name, base_url, token_id, verify_tls, rules, status, output, error, checked_at, version, data`

func scanPBS(sc interface{ Scan(...any) error }, p *model.PBSServer, extra ...any) error {
	var rules, data string
	var at sql.NullTime
	dest := []any{&p.ID, &p.Name, &p.BaseURL, &p.TokenID, &p.VerifyTLS, &rules, &p.Status, &p.Output, &p.Error, &at, &p.Version, &data}
	if err := sc.Scan(append(dest, extra...)...); err != nil {
		return err
	}
	p.Rules = pbs.DefaultRules()
	if rules != "" {
		_ = json.Unmarshal([]byte(rules), &p.Rules)
	}
	if data != "" {
		var st pbs.Status
		if json.Unmarshal([]byte(data), &st) == nil {
			p.Data = &st
		}
	}
	if at.Valid {
		t := at.Time
		p.CheckedAt = &t
	}
	return nil
}

// ListPBSServers liefert alle Backup-Server (ohne Token-Secret).
func (s *Store) ListPBSServers(ctx context.Context) ([]model.PBSServer, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT `+pbsCols+` FROM pbs_servers ORDER BY name, base_url`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.PBSServer
	for rows.Next() {
		var p model.PBSServer
		if err := scanPBS(rows, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPBSServer liefert einen Backup-Server inkl. Token-Secret.
func (s *Store) GetPBSServer(ctx context.Context, id string) (*model.PBSServer, error) {
	var p model.PBSServer
	err := scanPBS(s.db.QueryRowContext(ctx, s.rebind(`SELECT `+pbsCols+`, token_secret FROM pbs_servers WHERE id=?`), id), &p, &p.TokenSecret)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if p.TokenSecret, err = unseal(p.TokenSecret); err != nil {
		return nil, err
	}
	return &p, nil
}

// CreatePBSServer legt einen Backup-Server an (p.ID muss gesetzt sein).
func (s *Store) CreatePBSServer(ctx context.Context, p *model.PBSServer) error {
	secret, err := seal(p.TokenSecret)
	if err != nil {
		return err
	}
	rules, _ := json.Marshal(p.Rules)
	_, err = s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO pbs_servers (id, name, base_url, token_id, token_secret, verify_tls, rules) VALUES (?, ?, ?, ?, ?, ?, ?)`),
		p.ID, p.Name, p.BaseURL, p.TokenID, secret, p.VerifyTLS, string(rules))
	return err
}

// SetPBSRules setzt die Regeln eines Backup-Servers.
func (s *Store) SetPBSRules(ctx context.Context, id string, r pbs.Rules) error {
	raw, _ := json.Marshal(r)
	return s.affect(s.db.ExecContext(ctx, s.rebind(`UPDATE pbs_servers SET rules=? WHERE id=?`), string(raw), id))
}

// SavePBSResult speichert einen Abruf. data == nil (Abruf gescheitert) lässt den letzten
// Stand stehen und setzt nur Status und Fehler.
func (s *Store) SavePBSResult(ctx context.Context, id, status, output, errMsg string, data *pbs.Status, at time.Time) error {
	if data == nil {
		return s.affect(s.db.ExecContext(ctx, s.rebind(`
			UPDATE pbs_servers SET status=?, output=?, error=?, checked_at=? WHERE id=?`),
			status, output, errMsg, at.UTC(), id))
	}
	raw, _ := json.Marshal(data)
	return s.affect(s.db.ExecContext(ctx, s.rebind(`
		UPDATE pbs_servers SET status=?, output=?, error=?, checked_at=?, version=?, data=? WHERE id=?`),
		status, output, errMsg, at.UTC(), data.Version, string(raw), id))
}

// DeletePBSServer entfernt einen Backup-Server.
func (s *Store) DeletePBSServer(ctx context.Context, id string) error {
	return s.affect(s.db.ExecContext(ctx, s.rebind(`DELETE FROM pbs_servers WHERE id=?`), id))
}
