// Package config lädt die Serverkonfiguration aus Defaults, einer optionalen
// YAML-Datei und Umgebungsvariablen (ENV gewinnt vor Datei vor Default).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config bündelt alle Laufzeiteinstellungen des Servers.
type Config struct {
	// Addr ist die Listen-Adresse, z.B. ":8443".
	Addr string `yaml:"addr"`
	// DatabaseURL: "sqlite:///pfad/inventory.db" oder "postgres://user:pw@host/db".
	DatabaseURL string `yaml:"database_url"`
	// SecretKeyFile: Datei mit dem Schlüssel (32 Byte, base64) für die Verschlüsselung
	// gespeicherter Geheimnisse (TOTP, BitLocker, Proxmox, Alarmkanäle). Leer = neben der
	// SQLite-Datei „secret.key“ (bzw. ./secret.key), wird beim ersten Start erzeugt.
	// Alternativ direkt per ROSTER_SECRET_KEY. Schlüssel verloren = Geheimnisse verloren.
	SecretKeyFile string `yaml:"secret_key_file"`
	SecretKey     string `yaml:"-"`
	// TLSCert/TLSKey: Pfade zum Serverzertifikat. Leer => HTTP (nur für lokale Tests).
	TLSCert string `yaml:"tls_cert"`
	TLSKey  string `yaml:"tls_key"`
	// TLSSelfSigned: fehlt das Zertifikat unter TLSCert/TLSKey, erzeugt der Server beim
	// Start ein selbstsigniertes (für Entwicklung/Docker – der Agent pinnt es als CA).
	TLSSelfSigned bool `yaml:"tls_self_signed"`
	// TLSHosts sind die SANs (Hostnamen/IPs) des selbstsignierten Zertifikats.
	TLSHosts string `yaml:"tls_hosts"`
	// CheckinInterval ist das empfohlene Agent-Polling-Intervall.
	CheckinInterval time.Duration `yaml:"checkin_interval"`
	// AgentUpdateSpread verteilt Auto-Updates der Agents nach einem Server-Update über
	// diesen Zeitraum (je Gerät fester Zeitpunkt), statt alle Agents beim nächsten
	// Checkin gleichzeitig zu aktualisieren. 0 = sofort (altes Verhalten).
	AgentUpdateSpread time.Duration `yaml:"agent_update_spread"`
	// OfflineAfter: ab dieser Stille gilt ein Gerät als offline (Default 2.5x Intervall).
	OfflineAfter time.Duration `yaml:"offline_after"`
	// Seed-Admin beim ersten Start (nur wenn noch kein Benutzer existiert).
	SeedAdminUser     string `yaml:"seed_admin_user"`
	SeedAdminPassword string `yaml:"seed_admin_password"`
	// SeedEnrollToken legt beim Start ein festes Enrollment-Token an (für Test-/
	// Automatisierungsumgebungen, z.B. den Docker-Stack). Leer = deaktiviert.
	SeedEnrollToken string `yaml:"seed_enroll_token"`
	// SecureCookie: Cookie nur über HTTPS senden (in Produktion true).
	SecureCookie bool `yaml:"secure_cookie"`
	// Require2FA: alle Benutzer müssen Zwei-Faktor (TOTP) einrichten (Default true).
	Require2FA bool `yaml:"require_2fa"`
	// UpdateCheck: neuestes Release auf GitHub abfragen (höchstens alle 6 h) und in der
	// Oberfläche anzeigen, ob eine neuere Version vorliegt (Default true).
	UpdateCheck bool `yaml:"update_check"`
	// BehindProxy: der Server läuft hinter einem TLS-terminierenden Reverse-Proxy.
	// Dann bleibt SecureCookie aktiv, obwohl der Server selbst nur HTTP spricht.
	BehindProxy bool `yaml:"behind_proxy"`
	// TrustedProxies: Adressen/Netze (CIDR) des Reverse-Proxys. Nur Anfragen von dort
	// dürfen X-Forwarded-* setzen; die Client-IP ist der rechteste X-Forwarded-For-Eintrag,
	// der kein vertrauter Proxy ist. Leer = Loopback + private Netze (Docker-Bridge, LAN).
	TrustedProxies []string `yaml:"trusted_proxies"`
	// InternalTargets: interne Netze (CIDR/IP), die auch Nicht-Admins als Ziel von
	// Alarmkanälen eintragen dürfen und die der Außen-Scan prüfen darf. Leer = keine.
	InternalTargets []string `yaml:"internal_targets"`
	// ExternalURL: von außen sichtbare Basis-URL (z.B. https://inventory.example.com).
	// Wird für Install-Links/One-Liner genutzt; falls leer, aus der Anfrage abgeleitet.
	ExternalURL string `yaml:"external_url"`
	// BackupDir: Ordner für die automatischen Sicherungen von Roster selbst. Leer = bei
	// SQLite „backups“ neben der Datenbankdatei, bei PostgreSQL keine Ablage (nur Download).
	BackupDir string `yaml:"backup_dir"`
	// ResultRetention: Aufbewahrungsdauer der Task-/Befehls-Historie; ältere Läufe
	// werden periodisch gelöscht (0 = nie löschen). Default 30 Tage.
	ResultRetention time.Duration `yaml:"result_retention"`
	// CheckHistoryRetention: Aufbewahrungsdauer des Check-Verlaufs (ein Punkt je
	// Check und Checkin, für Verlaufsdiagramme). Default 10 Tage, 0 = nie löschen.
	CheckHistoryRetention time.Duration `yaml:"check_history_retention"`
	// Demo: öffentliche Demo-Instanz (simulierte Geräte). Sperrt alles, was vom Server
	// nach außen geht oder andere Besucher aussperrt (Benutzer, Passwort, 2FA, Anmeldung,
	// Alarmkanäle, Enrollment …), siehe api/demo.go. DemoUser/DemoPassword zeigt die
	// Login-Seite an.
	Demo         bool   `yaml:"demo"`
	DemoUser     string `yaml:"demo_user"`
	DemoPassword string `yaml:"demo_password"`
}

// Default liefert eine sinnvolle Basiskonfiguration.
func Default() Config {
	return Config{
		Addr:                  ":8443",
		DatabaseURL:           "sqlite://./inventory.db",
		CheckinInterval:       5 * time.Minute,
		AgentUpdateSpread:     30 * time.Minute,
		OfflineAfter:          0, // 0 => abgeleitet aus CheckinInterval
		SeedAdminUser:         "admin",
		SeedAdminPassword:     "",
		SecureCookie:          true,
		Require2FA:            true,
		UpdateCheck:           true,
		ResultRetention:       30 * 24 * time.Hour,
		CheckHistoryRetention: 10 * 24 * time.Hour,
	}
}

// Load liest die Konfiguration. configPath darf leer sein.
func Load(configPath string) (Config, error) {
	cfg := Default()

	if configPath != "" {
		data, err := os.ReadFile(configPath)
		if err != nil {
			return cfg, fmt.Errorf("konfig lesen: %w", err)
		}
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("konfig parsen: %w", err)
		}
	}

	applyEnv(&cfg)

	if cfg.OfflineAfter == 0 {
		cfg.OfflineAfter = cfg.CheckinInterval*2 + cfg.CheckinInterval/2
	}
	if cfg.TLSCert == "" && !cfg.BehindProxy && cfg.SecureCookie {
		// Ohne TLS (und ohne TLS-terminierenden Proxy) kann der Browser kein
		// Secure-Cookie senden – sonst käme man nicht mehr rein.
		cfg.SecureCookie = false
	}
	return cfg, nil
}

// migrateLegacyEnv übernimmt gesetzte PCINV_*-Variablen (alter Name „PC-Inventory")
// in die neuen ROSTER_*-Namen, sofern die neue Variante nicht gesetzt ist. So läuft
// eine bestehende Installation nach dem Rebranding ohne Anpassung weiter.
func migrateLegacyEnv() {
	for _, e := range os.Environ() {
		i := strings.IndexByte(e, '=')
		if i < 0 || !strings.HasPrefix(e[:i], "PCINV_") {
			continue
		}
		newKey := "ROSTER_" + strings.TrimPrefix(e[:i], "PCINV_")
		if os.Getenv(newKey) == "" {
			_ = os.Setenv(newKey, e[i+1:])
		}
	}
}

func applyEnv(cfg *Config) {
	migrateLegacyEnv() // Rückwärtskompatibilität: alte PCINV_*-Variablen weiter akzeptieren
	if v := os.Getenv("ROSTER_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("ROSTER_DB"); v != "" {
		cfg.DatabaseURL = v
	}
	if v := os.Getenv("ROSTER_TLS_CERT"); v != "" {
		cfg.TLSCert = v
	}
	if v := os.Getenv("ROSTER_TLS_KEY"); v != "" {
		cfg.TLSKey = v
	}
	if v := os.Getenv("ROSTER_TLS_SELFSIGNED"); v != "" {
		cfg.TLSSelfSigned = v == "true" || v == "1"
	}
	if v := os.Getenv("ROSTER_TLS_HOSTS"); v != "" {
		cfg.TLSHosts = v
	}
	if v := os.Getenv("ROSTER_SEED_ADMIN_USER"); v != "" {
		cfg.SeedAdminUser = v
	}
	if v := os.Getenv("ROSTER_SEED_ADMIN_PASSWORD"); v != "" {
		cfg.SeedAdminPassword = v
	}
	if v := os.Getenv("ROSTER_SEED_ENROLL_TOKEN"); v != "" {
		cfg.SeedEnrollToken = v
	}
	if v := os.Getenv("ROSTER_CHECKIN_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.CheckinInterval = d
		}
	}
	if v := os.Getenv("ROSTER_AGENT_UPDATE_SPREAD"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			cfg.AgentUpdateSpread = d
		}
	}
	if v := os.Getenv("ROSTER_UPDATE_CHECK"); v != "" {
		cfg.UpdateCheck = v == "true" || v == "1"
	}
	if v := os.Getenv("ROSTER_DEMO"); v != "" {
		cfg.Demo = v == "true" || v == "1"
	}
	if v := os.Getenv("ROSTER_DEMO_USER"); v != "" {
		cfg.DemoUser = v
	}
	if v := os.Getenv("ROSTER_DEMO_PASSWORD"); v != "" {
		cfg.DemoPassword = v
	}
	if v := os.Getenv("ROSTER_REQUIRE_2FA"); v != "" {
		cfg.Require2FA = v == "true" || v == "1"
	}
	if v := os.Getenv("ROSTER_BEHIND_PROXY"); v != "" {
		cfg.BehindProxy = v == "true" || v == "1"
	}
	if v := os.Getenv("ROSTER_TRUSTED_PROXIES"); v != "" {
		cfg.TrustedProxies = nil
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				cfg.TrustedProxies = append(cfg.TrustedProxies, p)
			}
		}
	}
	if v := os.Getenv("ROSTER_SECRET_KEY_FILE"); v != "" {
		cfg.SecretKeyFile = v
	}
	if v := os.Getenv("ROSTER_SECRET_KEY"); v != "" {
		cfg.SecretKey = v
	}
	if v := os.Getenv("ROSTER_INTERNAL_TARGETS"); v != "" {
		cfg.InternalTargets = nil
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				cfg.InternalTargets = append(cfg.InternalTargets, p)
			}
		}
	}
	if v := os.Getenv("ROSTER_EXTERNAL_URL"); v != "" {
		cfg.ExternalURL = v
	}
	if v := os.Getenv("ROSTER_BACKUP_DIR"); v != "" {
		cfg.BackupDir = v
	}
	if v := os.Getenv("ROSTER_SECURE_COOKIE"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.SecureCookie = b
		}
	}
	if v := os.Getenv("ROSTER_RESULT_RETENTION_DAYS"); v != "" {
		if d, err := strconv.Atoi(v); err == nil && d >= 0 {
			cfg.ResultRetention = time.Duration(d) * 24 * time.Hour
		}
	}
	if v := os.Getenv("ROSTER_CHECK_HISTORY_DAYS"); v != "" {
		if d, err := strconv.Atoi(v); err == nil && d >= 0 {
			cfg.CheckHistoryRetention = time.Duration(d) * 24 * time.Hour
		}
	}
}
