package store

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/boonkerz/roster/internal/server/secretbox"
)

// box verschlüsselt Geheimnisse beim Schreiben und entschlüsselt sie beim Lesen
// (TOTP-Secrets, BitLocker-Schlüssel, Proxmox-Token, Alarmkanal-Konfiguration,
// SMTP-Passwort). nil = keine Verschlüsselung (Tests); Klartext-Altbestand wird
// immer gelesen und von EncryptExistingSecrets nachträglich verschlüsselt.
var box atomic.Pointer[secretbox.Box]

// SetSecretBox setzt den Schlüssel für alle Stores des Prozesses.
func SetSecretBox(b *secretbox.Box) { box.Store(b) }

func seal(v string) (string, error) { return box.Load().Seal(v) }

func unseal(v string) (string, error) { return box.Load().Open(v) }

// secretColumns: alle Spalten mit Geheimnissen (Tabelle, Schlüsselspalte, Wertspalte).
var secretColumns = []struct{ table, key, col string }{
	{"users", "id", "totp_secret"},
	{"bitlocker_keys", "device_id || '|' || mount_point", "recovery_key"},
	{"proxmox_hosts", "id", "token_secret"},
	{"alert_channels", "id", "config"},
	{"alert_config", "CAST(id AS TEXT)", "smtp_pass"},
	{"auth_config", "CAST(id AS TEXT)", "config"},
}

// EncryptExistingSecrets prüft zuerst, dass vorhandene verschlüsselte Werte mit dem
// geladenen Schlüssel lesbar sind (sonst Fehler – falscher Schlüssel würde z. B. alle
// 2FA-Konten aussperren), und verschlüsselt danach Klartext-Altbestand. Liefert die
// Zahl neu verschlüsselter Werte.
func (s *Store) EncryptExistingSecrets(ctx context.Context) (int, error) {
	b := box.Load()
	if b == nil {
		return 0, errors.New("kein schlüssel gesetzt")
	}
	for _, c := range secretColumns {
		var sample string
		err := s.db.QueryRowContext(ctx, `SELECT `+c.col+` FROM `+c.table+` WHERE `+c.col+` LIKE 'enc:v1:%' LIMIT 1`).Scan(&sample)
		if err == nil {
			if _, oerr := b.Open(sample); oerr != nil {
				return 0, fmt.Errorf("%s.%s: %w – stimmt der Schlüssel (secret_key_file / ROSTER_SECRET_KEY)?", c.table, c.col, oerr)
			}
		}
	}
	n := 0
	for _, c := range secretColumns {
		rows, err := s.db.QueryContext(ctx, `SELECT `+c.key+`, `+c.col+` FROM `+c.table+
			` WHERE `+c.col+` <> '' AND `+c.col+` <> '{}' AND `+c.col+` NOT LIKE 'enc:v1:%'`)
		if err != nil {
			return n, fmt.Errorf("%s: %w", c.table, err)
		}
		type kv struct{ k, v string }
		var todo []kv
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				rows.Close()
				return n, err
			}
			todo = append(todo, kv{k, v})
		}
		rows.Close()
		for _, t := range todo {
			enc, err := b.Seal(t.v)
			if err != nil {
				return n, err
			}
			if _, err := s.db.ExecContext(ctx, s.rebind(`UPDATE `+c.table+` SET `+c.col+`=? WHERE `+c.key+`=? AND `+c.col+`=?`),
				enc, t.k, t.v); err != nil {
				return n, fmt.Errorf("%s: %w", c.table, err)
			}
			n++
		}
	}
	return n, nil
}
