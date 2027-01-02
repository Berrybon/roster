// Command server ist der zentrale Inventar-Server. Er läuft im Vordergrund
// (Subkommando run / kein Argument) oder als Dienst (install/uninstall/start/stop).
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	// Zeitzonen-Datenbank einbetten: die eingestellte Zone muss auch in schlanken
	// Containern ohne /usr/share/zoneinfo auflösbar sein.
	_ "time/tzdata"

	"github.com/kardianos/service"

	"github.com/boonkerz/roster/internal/server/api"
	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/cve"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/secretbox"
	"github.com/boonkerz/roster/internal/server/selfsign"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/web"
)

// version wird beim Build via -ldflags gesetzt und entspricht der Version der
// eingebetteten Agent-Binaries (für das Agent-Auto-Update).
var version = "dev"

func main() {
	configPath := flag.String("config", "", "Pfad zur YAML-Konfigurationsdatei")
	flag.Parse()

	if flag.Arg(0) == "version" {
		fmt.Println(version)
		return
	}

	// Admin-CLI (ohne laufenden Dienst nutzbar): Konto-Wiederherstellung.
	switch flag.Arg(0) {
	case "list-users", "reset-password", "disable-2fa":
		if err := runAdminCLI(*configPath, flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "Fehler:", err)
			os.Exit(1)
		}
		return
	case "backup", "restore":
		if err := runBackupCLI(*configPath, flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "Fehler:", err)
			os.Exit(1)
		}
		return
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	prg := &program{configPath: *configPath, log: log}
	svcConfig := &service.Config{
		Name:        "roster-server",
		DisplayName: "Roster Server",
		Description: "Zentraler Server für das PC-/Server-Inventar.",
		Arguments:   serviceArgs(*configPath),
	}
	svc, err := service.New(prg, svcConfig)
	if err != nil {
		log.Error("dienst initialisieren", "err", err)
		os.Exit(1)
	}

	// Dienst-Steuerung: server install|uninstall|start|stop|restart
	if action := flag.Arg(0); action != "" && action != "run" {
		if err := service.Control(svc, action); err != nil {
			log.Error("dienst-aktion fehlgeschlagen", "action", action, "err", err)
			os.Exit(1)
		}
		log.Info("dienst-aktion ausgeführt", "action", action)
		return
	}

	if err := svc.Run(); err != nil {
		log.Error("dienst-lauf", "err", err)
		os.Exit(1)
	}
}

// program implementiert service.Interface (Start nicht-blockierend, Stop fährt herunter).
type program struct {
	configPath string
	log        *slog.Logger
	srv        *http.Server
	st         *store.Store
}

func (p *program) Start(s service.Service) error {
	cfg, err := config.Load(p.configPath)
	if err != nil {
		return err
	}
	st, err := openStore(cfg, p.log)
	if err != nil {
		return err
	}
	p.st = st

	if err := seedAdmin(context.Background(), st, cfg, p.log); err != nil {
		return err
	}
	if cfg.SeedEnrollToken != "" {
		if err := st.EnsureEnrollmentToken(context.Background(), "seed (env)", auth.HashToken(cfg.SeedEnrollToken), "system"); err != nil {
			return err
		}
		p.log.Warn("festes Seed-Enrollment-Token aktiv (nur für Test-/Automatisierung gedacht)")
	}

	// Für Entwicklung/Docker: fehlt das Zertifikat, ein selbstsigniertes erzeugen.
	if cfg.TLSSelfSigned && cfg.TLSCert != "" && cfg.TLSKey != "" {
		hosts := strings.Split(cfg.TLSHosts, ",")
		if err := selfsign.EnsureCert(cfg.TLSCert, cfg.TLSKey, hosts); err != nil {
			return fmt.Errorf("selbstsigniertes zertifikat: %w", err)
		}
		p.log.Info("selbstsigniertes TLS-Zertifikat bereit", "cert", cfg.TLSCert, "hosts", cfg.TLSHosts)
	}

	srv := api.New(st, cfg, p.log, web.FS(), version)
	p.srv = &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		// Leerlaufende Keep-Alive-Verbindungen schließen. Bewusst kein Read-/WriteTimeout:
		// Terminal/Fernsteuerung (WebSocket) und Dateiübertragungen bis 4 GB laufen lange.
		IdleTimeout:    2 * time.Minute,
		MaxHeaderBytes: 64 << 10,
	}

	if cfg.ResultRetention > 0 {
		go p.pruneLoop(cfg.ResultRetention, cfg.CheckHistoryRetention)
	}
	go srv.RunReportLoop(context.Background())
	go srv.RunOfflineLoop(context.Background())
	go srv.RunBackupLoop(context.Background())
	go srv.RunSelfBackupLoop(context.Background())
	go srv.RunWarrantyLoop(context.Background())
	go srv.RunCommandExpiryLoop(context.Background())
	go srv.RunAppUpdateLoop(context.Background())
	go srv.RunDockerUpdateLoop(context.Background())
	go srv.RunEOLLoop(context.Background())
	go srv.RunThreatLoop(context.Background())
	go srv.RunBlockMaintenanceLoop(context.Background())
	go srv.RunWarmLoop(context.Background())
	go srv.RunFlowDispatchLoop(context.Background())
	go srv.RunImageVulnLoop(context.Background())
	go srv.RunProxmoxMonitorLoop(context.Background())
	go p.cveScanLoop()
	go p.statsLoop(srv)

	if addr := os.Getenv("ROSTER_PPROF_ADDR"); addr != "" {
		// Diagnose: Go-Profile (CPU, Goroutines, Heap) nur auf der angegebenen Adresse,
		// z. B. 127.0.0.1:6060 – nie nach außen freigeben.
		go func() {
			mux := http.NewServeMux()
			mux.HandleFunc("/debug/pprof/", pprof.Index)
			mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
			mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
			p.log.Info("pprof aktiv", "addr", addr)
			if err := http.ListenAndServe(addr, mux); err != nil {
				p.log.Warn("pprof", "err", err)
			}
		}()
	}
	go p.serve(cfg)
	return nil
}

// cveScanLoop gleicht täglich (und ~2 Min. nach dem Start) die installierte Software
// aller Geräte gegen OSV.dev ab – schonend, sequenziell mit Pause je Gerät.
func (p *program) cveScanLoop() {
	ctx := context.Background()
	client := &http.Client{Timeout: 20 * time.Second}
	p.wireCVECache()
	scan := func() {
		devs, err := p.st.ListDevices(ctx, nil)
		if err != nil {
			p.log.Warn("cve-scan: geräte laden fehlgeschlagen", "err", err)
			return
		}
		scanned, found := 0, 0
		for _, d := range devs {
			if d.Revoked {
				continue
			}
			eco := cve.EcosystemForDevice(d.OS, d.OSVersion, d.OSID, d.OSIDLike, d.OSBaseCodename)
			if eco == "" {
				// Unbekanntes OS: ohne Ökosystem gliche OSV sonst über alle 29 Ökosysteme ab.
				// Fehltreffer aus früheren Scans entfernen, sonst blieben sie für immer stehen.
				_ = p.st.ReplaceVulnerabilities(ctx, d.ID, nil)
				continue
			}
			sw, err := p.st.DeviceSoftware(ctx, d.ID)
			if err != nil || len(sw) == 0 {
				continue
			}
			in := make([]cve.SW, 0, len(sw))
			for _, s := range sw {
				in = append(in, cve.SW{Name: s.Name, Version: s.Version})
			}
			vulns, err := cve.Scan(ctx, client, in, eco)
			if err != nil {
				continue
			}
			mv := make([]model.Vulnerability, 0, len(vulns))
			for _, v := range vulns {
				mv = append(mv, model.Vulnerability{
					Package: v.Package, Version: v.Version, VulnID: v.ID,
					Severity: v.Severity, Summary: v.Summary, Fixed: v.Fixed, URL: v.URL,
				})
			}
			if err := p.st.ReplaceVulnerabilities(ctx, d.ID, mv); err == nil {
				scanned++
				found += len(mv)
			}
			time.Sleep(3 * time.Second) // schonend zu OSV.dev
		}
		p.log.Info("cve-hintergrund-scan fertig", "geräte", scanned, "treffer", found)
	}
	time.Sleep(2 * time.Minute) // nicht direkt beim Start scannen
	scan()
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for range t.C {
		scan()
	}
}

// pruneLoop löscht periodisch die Task-/Befehls-Historie, die älter als die
// Aufbewahrungsdauer ist (einmal beim Start, danach alle 6 Stunden).
func (p *program) pruneLoop(retention, checkHistory time.Duration) {
	prune := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		// Audit-Log doppelt so lange aufbewahren (sicherheitsrelevant).
		tasks, cmds, err := p.st.PruneHistory(ctx, time.Now().Add(-retention), time.Now().Add(-2*retention))
		if err != nil {
			p.log.Warn("historie aufräumen fehlgeschlagen", "err", err)
			return
		}
		if tasks > 0 || cmds > 0 {
			p.log.Info("historie aufgeräumt", "task_läufe", tasks, "befehle", cmds, "älter_als", retention)
		}
		// Auslastungs-Historie 90 Tage aufbewahren (unabhängig von der Task-Retention).
		_ = p.st.PruneMetrics(ctx, 90*24*time.Hour)
		// Backup-Läufe wie die übrige Historie aufräumen (Ausgabe steht in der Zeile,
		// nicht im Befehl – der wird früher gelöscht).
		_ = p.st.PruneBackupRuns(ctx, retention)
		// Dashboard-Statistik (stündliche Snapshots) ein Jahr aufbewahren.
		_ = p.st.PruneStats(ctx, 365*24*time.Hour)
		// Check-Verlauf (ein Punkt je Check und Checkin) nach eigener Aufbewahrung.
		_ = p.st.PruneCheckSamples(ctx, checkHistory)
		// Patch-Verlauf ein Jahr aufbewahren (Compliance-Nachweis).
		_ = p.st.PrunePatchHistory(ctx, 365*24*time.Hour)
	}
	prune()
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for range t.C {
		prune()
	}
}

// statsLoop schreibt die Dashboard-Statistik: kurz nach dem Start einmal, danach zu
// jeder vollen Stunde (ein Snapshot je Stunde – Wiederholungen ersetzen ihn).
func (p *program) statsLoop(srv *api.Server) {
	snap := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := srv.SnapshotStats(ctx); err != nil {
			p.log.Warn("statistik-snapshot fehlgeschlagen", "err", err)
		}
	}
	time.Sleep(time.Minute)
	snap()
	for {
		next := time.Now().Truncate(time.Hour).Add(time.Hour)
		time.Sleep(time.Until(next) + 5*time.Second)
		snap()
	}
}

func (p *program) serve(cfg config.Config) {
	useTLS := cfg.TLSCert != "" && cfg.TLSKey != ""
	p.log.Info("server startet", "addr", cfg.Addr, "tls", useTLS, "db", redactDSN(cfg.DatabaseURL))
	var err error
	if useTLS {
		err = p.srv.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
	} else {
		if cfg.BehindProxy {
			p.log.Info("HTTP-Modus – TLS wird vom vorgelagerten Reverse-Proxy terminiert")
		} else {
			p.log.Warn("TLS deaktiviert – nur für lokale Tests verwenden")
		}
		err = p.srv.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		p.log.Error("server beendet", "err", err)
	}
}

func (p *program) Stop(s service.Service) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if p.srv != nil {
		_ = p.srv.Shutdown(ctx)
	}
	if p.st != nil {
		_ = p.st.Close()
	}
	return nil
}

// seedAdmin legt beim ersten Start einen Admin an, falls noch kein Benutzer existiert.
// runAdminCLI führt Konto-Wiederherstellungs-Befehle direkt gegen die Datenbank aus
// (list-users, reset-password, disable-2fa) – z.B. bei vergessenem Passwort oder
// verlorenem 2FA-Gerät. Läuft der Dienst, sollte er dafür kurz gestoppt werden,
// damit die SQLite-Datei nicht gesperrt ist.
func runAdminCLI(configPath string, args []string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	st, err := openStore(cfg, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()

	switch args[0] {
	case "list-users":
		users, err := st.ListUsers(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("%-24s %-8s %-8s %s\n", "BENUTZER", "ROLLE", "2FA", "QUELLE")
		for _, u := range users {
			tfa := "aus"
			if u.TOTPEnabled {
				tfa = "an"
			}
			fmt.Printf("%-24s %-8s %-8s %s\n", u.Username, u.Role, tfa, u.AuthSource)
		}
		return nil

	case "reset-password":
		if len(args) < 2 {
			return fmt.Errorf("Aufruf: server reset-password <benutzer> [neues-passwort]")
		}
		u, err := st.GetUserByUsername(ctx, args[1])
		if err != nil {
			return fmt.Errorf("Benutzer %q nicht gefunden", args[1])
		}
		password := ""
		generated := false
		if len(args) >= 3 {
			password = args[2]
		} else {
			b := make([]byte, 12)
			_, _ = rand.Read(b)
			password = base64.RawURLEncoding.EncodeToString(b)
			generated = true
		}
		hash, err := auth.HashPassword(password)
		if err != nil {
			return err
		}
		if err := st.SetUserPassword(ctx, u.ID, hash); err != nil {
			return err
		}
		if err := st.RevokeUserAccess(ctx, u.ID, ""); err != nil {
			return fmt.Errorf("sessions/api-tokens widerrufen: %w", err)
		}
		fmt.Println("Alle Sessions und API-Tokens des Benutzers wurden beendet.")
		if generated {
			fmt.Printf("\n=== Passwort zurückgesetzt ===\n  Benutzer:  %s\n  Passwort:  %s\n==============================\n\n", u.Username, password)
		} else {
			fmt.Printf("Passwort für %q gesetzt.\n", u.Username)
		}
		return nil

	case "disable-2fa":
		if len(args) < 2 {
			return fmt.Errorf("Aufruf: server disable-2fa <benutzer>")
		}
		u, err := st.GetUserByUsername(ctx, args[1])
		if err != nil {
			return fmt.Errorf("Benutzer %q nicht gefunden", args[1])
		}
		if err := st.ClearUserTOTP(ctx, u.ID); err != nil {
			return err
		}
		if err := st.RevokeUserAccess(ctx, u.ID, ""); err != nil {
			return fmt.Errorf("sessions/api-tokens widerrufen: %w", err)
		}
		fmt.Printf("2FA für %q deaktiviert (Secret + Backup-Codes entfernt, Sessions und API-Tokens beendet).\n", u.Username)
		if cfg.Require2FA {
			fmt.Println("Hinweis: 2FA ist Pflicht – beim nächsten Login wird die Einrichtung erneut erzwungen.")
		}
		return nil
	}
	return fmt.Errorf("unbekannter Befehl: %s", args[0])
}

func seedAdmin(ctx context.Context, st *store.Store, cfg config.Config, log *slog.Logger) error {
	n, err := st.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	password := cfg.SeedAdminPassword
	generated := false
	if password == "" {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		password = base64.RawURLEncoding.EncodeToString(b)
		generated = true
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	u := &model.User{
		ID:           store.NewID(),
		Username:     cfg.SeedAdminUser,
		PasswordHash: hash,
		Role:         model.RoleAdmin,
		AuthSource:   model.AuthLocal,
	}
	if err := st.CreateUser(ctx, u); err != nil {
		return err
	}
	if generated {
		// Passwort nicht ins strukturierte Log (landet in Log-Sammlern), nur einmal auf stderr.
		log.Warn("Seed-Admin erstellt – Passwort steht einmalig in der Startausgabe, jetzt notieren!",
			"username", cfg.SeedAdminUser)
		fmt.Fprintf(os.Stderr, "\n=== Seed-Admin angelegt ===\n  Benutzer:  %s\n  Passwort:  %s\n===========================\n\n",
			cfg.SeedAdminUser, password)
	} else {
		log.Info("Seed-Admin erstellt", "username", cfg.SeedAdminUser)
	}
	return nil
}

// serviceArgs sorgt dafür, dass der installierte Dienst mit derselben Konfig startet.
func serviceArgs(configPath string) []string {
	if configPath == "" {
		return []string{"run"}
	}
	return []string{"-config", configPath, "run"}
}

// wireCVECache lässt den OSV-Scanner bekannte Details aus der Datenbank wiederverwenden
// (Stufe/Zusammenfassung werden so nicht je Gerät neu geladen).
func (p *program) wireCVECache() {
	cve.Default.Known = func(ctx context.Context, ids []string) map[string]cve.Known {
		known, err := p.st.KnownVulnDetails(ctx, ids)
		if err != nil {
			return nil
		}
		out := make(map[string]cve.Known, len(known))
		for id, k := range known {
			out[id] = cve.Known{Severity: k.Severity, Summary: k.Summary, Fixed: k.Fixed}
		}
		return out
	}
}

// redactDSN maskiert ein Passwort in der Datenbank-URL, bevor sie geloggt wird
// (postgres://user:pw@host/db oder key=value-Form mit password=…).
func redactDSN(dsn string) string {
	if strings.Contains(dsn, "://") {
		if u, err := url.Parse(dsn); err == nil {
			return u.Redacted()
		}
		return "(unlesbare datenbank-url)"
	}
	return dsnPasswordRe.ReplaceAllString(dsn, "${1}xxxxx")
}

var dsnPasswordRe = regexp.MustCompile(`(?i)(password\s*=\s*)('[^']*'|\S+)`)

// openStore öffnet die Datenbank, lädt den Schlüssel für gespeicherte Geheimnisse und
// verschlüsselt Klartext-Altbestand. Passt der Schlüssel nicht zu bereits
// verschlüsselten Werten, startet der Server nicht (sonst wären z. B. alle 2FA-Konten
// stillschweigend ausgesperrt).
func openStore(cfg config.Config, log *slog.Logger) (*store.Store, error) {
	st, err := store.Open(cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	var key []byte
	if cfg.SecretKey != "" {
		if key, err = secretbox.DecodeKey(cfg.SecretKey); err != nil {
			st.Close()
			return nil, fmt.Errorf("ROSTER_SECRET_KEY: %w", err)
		}
	} else {
		path := cfg.SecretKeyFile
		if path == "" {
			path = defaultSecretKeyPath(cfg.DatabaseURL)
		}
		var created bool
		if key, created, err = secretbox.LoadOrCreateKeyFile(path); err != nil {
			st.Close()
			return nil, fmt.Errorf("schlüsseldatei: %w", err)
		}
		if created {
			log.Warn("neuer Schlüssel für gespeicherte Geheimnisse angelegt – mit sichern, ohne ihn sind TOTP-, BitLocker-, Proxmox- und Alarmkanal-Geheimnisse verloren", "datei", path)
		}
	}
	b, err := secretbox.New(key)
	if err != nil {
		st.Close()
		return nil, err
	}
	store.SetSecretBox(b)
	n, err := st.EncryptExistingSecrets(context.Background())
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("gespeicherte geheimnisse: %w", err)
	}
	if n > 0 {
		log.Info("gespeicherte Geheimnisse verschlüsselt", "anzahl", n)
	}
	return st, nil
}

// defaultSecretKeyPath: secret.key neben der SQLite-Datei, sonst im Arbeitsverzeichnis.
func defaultSecretKeyPath(dbURL string) string {
	if p, ok := strings.CutPrefix(dbURL, "sqlite://"); ok && p != "" && p != ":memory:" {
		if i := strings.IndexByte(p, '?'); i >= 0 {
			p = p[:i]
		}
		return filepath.Join(filepath.Dir(p), "secret.key")
	}
	return "secret.key"
}
