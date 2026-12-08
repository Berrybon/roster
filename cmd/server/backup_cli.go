package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/secretbox"
	"github.com/boonkerz/roster/internal/server/store"
)

// runBackupCLI: „backup <datei|->“ schreibt eine Sicherung (der Dienst darf dabei
// laufen), „restore [-replace] [-to <db-url>] <datei|->“ spielt eine ein – in die
// konfigurierte Datenbank oder (Umzug, z. B. SQLite → PostgreSQL) in -to.
func runBackupCLI(configPath string, args []string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	ctx := context.Background()
	switch args[0] {
	case "backup":
		if len(args) < 2 {
			return errors.New("Aufruf: roster-server backup <datei.roster.gz | ->")
		}
		st, err := store.Open(cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer st.Close()
		var w io.Writer = os.Stdout
		var tmp string
		if args[1] != "-" {
			f, err := os.CreateTemp(filepath.Dir(args[1]), ".roster-backup-*")
			if err != nil {
				return err
			}
			tmp = f.Name()
			defer os.Remove(tmp) // nach erfolgreichem Umbenennen wirkungslos
			defer f.Close()
			if err := f.Chmod(0o600); err != nil {
				return err
			}
			w = f
		}
		info, err := st.Backup(ctx, w, version)
		if err != nil {
			return err
		}
		if tmp != "" {
			if err := w.(*os.File).Sync(); err != nil {
				return err
			}
			if err := os.Rename(tmp, args[1]); err != nil {
				return err
			}
		}
		fmt.Fprintf(os.Stderr, "Sicherung geschrieben: %d Tabellen, %d Zeilen (Schema %d).\n", info.Tables, info.Rows, info.SchemaVersion)
		fmt.Fprintln(os.Stderr, "Hinweis: Den Schlüssel (secret.key bzw. ROSTER_SECRET_KEY) getrennt sichern – ohne ihn sind 2FA-, BitLocker- und Zugangsgeheimnisse nicht lesbar.")
		return nil

	case "restore":
		fs := flag.NewFlagSet("restore", flag.ContinueOnError)
		replace := fs.Bool("replace", false, "vorhandene Daten in der Zieldatenbank ersetzen")
		to := fs.String("to", "", "Zieldatenbank (Standard: database_url der Konfiguration)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return errors.New("Aufruf: roster-server restore [-replace] [-to <db-url>] <datei.roster.gz | ->  (Dienst vorher stoppen)")
		}
		target := cfg.DatabaseURL
		if *to != "" {
			target = *to
		}
		var r io.Reader = os.Stdin
		if fs.Arg(0) != "-" {
			f, err := os.Open(fs.Arg(0))
			if err != nil {
				return err
			}
			defer f.Close()
			r = f
		}
		info, err := store.RestoreBackup(ctx, target, r, store.RestoreOptions{
			Replace: *replace,
			Progress: func(table string, rows int64) {
				if rows > 0 {
					fmt.Fprintf(os.Stderr, "  %-32s %d\n", table, rows)
				}
			},
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Wiederhergestellt: %d Tabellen, %d Zeilen.\n", info.Tables, info.Rows)
		return checkRestoredKey(cfg, target)
	}
	return fmt.Errorf("unbekannter befehl %q", args[0])
}

// checkRestoredKey prüft, ob der konfigurierte Schlüssel die Geheimnisse der
// eingespielten Daten öffnet – ohne einen neuen Schlüssel anzulegen.
func checkRestoredKey(cfg config.Config, target string) error {
	var key []byte
	var err error
	if cfg.SecretKey != "" {
		key, err = secretbox.DecodeKey(cfg.SecretKey)
	} else {
		path := cfg.SecretKeyFile
		if path == "" {
			path = defaultSecretKeyPath(target)
		}
		var raw []byte
		if raw, err = os.ReadFile(path); errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "Achtung: Schlüsseldatei %s fehlt – vor dem Start die secret.key der gesicherten Installation dorthin kopieren (oder secret_key_file setzen).\n", path)
			return nil
		} else if err == nil {
			key, err = secretbox.DecodeKey(string(raw))
		}
	}
	if err != nil {
		return fmt.Errorf("schlüssel: %w", err)
	}
	b, err := secretbox.New(key)
	if err != nil {
		return err
	}
	st, err := store.Open(target)
	if err != nil {
		return err
	}
	defer st.Close()
	store.SetSecretBox(b)
	if _, err := st.EncryptExistingSecrets(context.Background()); err != nil {
		return fmt.Errorf("der Schlüssel passt nicht zu den eingespielten Daten (%w) – die secret.key der gesicherten Installation verwenden", err)
	}
	fmt.Fprintln(os.Stderr, "Schlüssel passt zu den gespeicherten Geheimnissen.")
	return nil
}
