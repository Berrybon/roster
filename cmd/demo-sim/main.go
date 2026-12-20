// Command demo-sim simuliert eine Geräteflotte für die öffentliche Roster-Demo.
//
// Jedes simulierte Gerät spricht das echte Agent-Protokoll (Enroll, Checkin,
// Wake-Poll, Terminal-WebSocket), liefert erfundene, aber plausible Daten und
// beantwortet Befehle, ohne je etwas auszuführen. Beim ersten Start legt es über die
// REST-API Kunden, Standorte, Tags, Skripte und Richtlinien an (Seeding).
//
//	demo-sim -server http://127.0.0.1:8081 -token <enroll-token> \
//	         -user demo -password demo -state /var/lib/roster-demo/sim.json
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/boonkerz/roster/internal/agent/transport"
)

var version = "dev" // per -ldflags; die Geräte melden die Server-Version, damit kein Update angeboten wird

var berlin = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return l
	}
	return time.FixedZone("CET", 3600)
}()

type simulator struct {
	client      *transport.Client
	enrollToken string
	log         *slog.Logger
	statePath   string

	mu    sync.Mutex
	state simState
}

type simState struct {
	Devices map[string]devState `json:"devices"`
	Seeded  bool                `json:"seeded"`
}

type devState struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

func (s *simulator) saveDevice(key, id, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Devices[key] = devState{ID: id, Token: token}
	s.saveLocked()
}

func (s *simulator) saveLocked() {
	b, _ := json.MarshalIndent(s.state, "", "  ")
	tmp := s.statePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		_ = os.Rename(tmp, s.statePath)
	}
}

func main() {
	server := flag.String("server", "http://127.0.0.1:8081", "URL des Roster-Servers")
	token := flag.String("token", os.Getenv("DEMO_ENROLL_TOKEN"), "Enrollment-Token (oder DEMO_ENROLL_TOKEN)")
	user := flag.String("user", os.Getenv("DEMO_USER"), "Admin-Benutzer fürs Seeding (oder DEMO_USER)")
	pass := flag.String("password", os.Getenv("DEMO_PASSWORD"), "Passwort fürs Seeding (oder DEMO_PASSWORD)")
	statePath := flag.String("state", "demo-sim.json", "Zustandsdatei (Agent-Tokens, Seeding erledigt)")
	ver := flag.String("version", "", "gemeldete Agent-Version (Standard: Server-Version abfragen)")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if *token == "" {
		log.Error("enrollment-token fehlt (-token)")
		os.Exit(2)
	}
	client, err := transport.New(*server, "", false)
	if err != nil {
		log.Error("transport", "err", err)
		os.Exit(1)
	}
	sim := &simulator{client: client, enrollToken: *token, log: log, statePath: *statePath, state: simState{Devices: map[string]devState{}}}
	if b, err := os.ReadFile(*statePath); err == nil {
		_ = json.Unmarshal(b, &sim.state)
		if sim.state.Devices == nil {
			sim.state.Devices = map[string]devState{}
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Gleiche Version wie der Server melden: sonst bietet er den Geräten ein Agent-Update an.
	version = *ver
	if version == "" {
		version = serverVersion(ctx, *server, log)
	}

	devices := make([]*device, 0, len(fleet))
	for _, sp := range fleet {
		d := newDevice(sp, sim)
		if st, ok := sim.state.Devices[sp.Key]; ok {
			d.id, d.token = st.ID, st.Token
		}
		devices = append(devices, d)
	}
	var wg sync.WaitGroup
	for _, d := range devices {
		wg.Add(1)
		go func(d *device) { defer wg.Done(); d.run(ctx) }(d)
	}

	if !sim.state.Seeded && *user != "" {
		go func() {
			if err := seed(ctx, *server, *user, *pass, devices, log); err != nil {
				log.Error("seeding fehlgeschlagen", "err", err)
				return
			}
			sim.mu.Lock()
			sim.state.Seeded = true
			sim.saveLocked()
			sim.mu.Unlock()
			log.Info("seeding abgeschlossen")
		}()
	}
	log.Info("demo-sim läuft", "geräte", len(devices), "server", *server, "version", version)
	wg.Wait()
}

// flagValue liefert den Wert eines bereits geparsten Flags.
func flagValue(name string) string {
	if f := flag.Lookup(name); f != nil {
		return f.Value.String()
	}
	return ""
}
