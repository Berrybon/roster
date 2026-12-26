package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"
)

// api ist ein minimaler Client für die Benutzer-API (Session-Cookie).
type api struct {
	base string
	hc   *http.Client
}

func login(ctx context.Context, base, user, pass string) (*api, error) {
	jar, _ := cookiejar.New(nil)
	a := &api{base: strings.TrimRight(base, "/") + "/api/v1", hc: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
	var out map[string]any
	if err := a.call(ctx, "POST", "/auth/login", map[string]string{"username": user, "password": pass}, &out); err != nil {
		return nil, err
	}
	if out["totp_required"] == true {
		return nil, fmt.Errorf("demo-konto verlangt 2FA – ROSTER_REQUIRE_2FA=false setzen")
	}
	return a, nil
}

func (a *api) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (a *api) create(ctx context.Context, path string, in any) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := a.call(ctx, "POST", path, in, &out)
	return out.ID, err
}

func serverVersion(ctx context.Context, base string, log *slog.Logger) string {
	user, pass := flagValue("user"), flagValue("password")
	if user == "" {
		return "dev"
	}
	for i := 0; i < 30 && ctx.Err() == nil; i++ {
		if a, err := login(ctx, base, user, pass); err == nil {
			var v struct {
				Version string `json:"version"`
			}
			if a.call(ctx, "GET", "/version", nil, &v) == nil && v.Version != "" {
				return v.Version
			}
		} else {
			log.Info("warte auf server", "err", err)
		}
		sleepCtx(ctx, 2*time.Second)
	}
	return "dev"
}

// seed legt die Demo-Landschaft an, sobald alle Geräte angemeldet sind.
func seed(ctx context.Context, base, user, pass string, devices []*device, log *slog.Logger) error {
	// Warten, bis alle Geräte eine ID haben (Enroll ist durch).
	for {
		missing := 0
		for _, d := range devices {
			d.mu.Lock()
			if d.id == "" {
				missing++
			}
			d.mu.Unlock()
		}
		if missing == 0 {
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		sleepCtx(ctx, 2*time.Second)
	}
	a, err := login(ctx, base, user, pass)
	if err != nil {
		return err
	}
	byKey := map[string]*device{}
	for _, d := range devices {
		byKey[d.Key] = d
	}
	ids := func(keys ...string) []string {
		out := []string{}
		for _, k := range keys {
			out = append(out, byKey[k].id)
		}
		return out
	}

	// Kunden und Standorte.
	clients, sites := map[string]string{}, map[string]string{}
	for _, d := range devices {
		if _, ok := clients[d.Client]; !ok {
			if clients[d.Client], err = a.create(ctx, "/clients", map[string]string{"name": d.Client}); err != nil {
				return err
			}
		}
		sk := d.Client + "/" + d.Site
		if _, ok := sites[sk]; !ok {
			if sites[sk], err = a.create(ctx, "/sites", map[string]string{"client_id": clients[d.Client], "name": d.Site}); err != nil {
				return err
			}
		}
		site := sites[sk]
		if err := a.call(ctx, "PUT", "/devices/"+d.id+"/site", map[string]any{"site_id": site}, nil); err != nil {
			return err
		}
	}

	// Tags.
	tags := map[string]string{}
	for _, d := range devices {
		var gids []string
		for _, t := range d.Tags {
			if _, ok := tags[t]; !ok {
				if tags[t], err = a.create(ctx, "/groups", map[string]string{"name": t}); err != nil {
					return err
				}
			}
			gids = append(gids, tags[t])
		}
		if err := a.call(ctx, "PUT", "/devices/"+d.id+"/groups", map[string]any{"group_ids": gids}, nil); err != nil {
			return err
		}
		if d.Notes != "" {
			_ = a.call(ctx, "PUT", "/devices/"+d.id+"/notes", map[string]string{"notes": d.Notes}, nil)
		}
	}

	// Skripte.
	scripts := map[string]string{}
	for _, s := range []struct{ name, shell, content string }{
		{"Temp-Ordner aufräumen", "powershell", "Get-ChildItem $env:TEMP -Recurse\necho \"Temporäre Dateien entfernt: 1.284 (612 MB)\""},
		{"Laufende Dienste anzeigen", "powershell", "Get-Service"},
		{"Systeminfo", "powershell", "systeminfo"},
		{"Speicherplatz prüfen", "shell", "df -h"},
		{"Docker-Container anzeigen", "shell", "docker ps"},
		{"Paketquellen aktualisieren", "shell", "apt update && apt list --upgradable"},
	} {
		if scripts[s.name], err = a.create(ctx, "/scripts", map[string]any{"name": s.name, "shell": s.shell, "content": s.content}); err != nil {
			return err
		}
	}

	// Richtlinien mit Checks, Tasks und Zuweisungen.
	type check struct {
		name, typ, sev string
		cfg            map[string]any
	}
	type task struct {
		name, script string
		minutes      int
	}
	for _, p := range []struct {
		name, desc string
		checks     []check
		tasks      []task
		devices    []string
	}{
		{"Windows-Arbeitsplätze", "Grundüberwachung für Büro-PCs und Laptops",
			[]check{{"Freier Speicherplatz", "disk", "warning", map[string]any{"threshold": 15}},
				{"Arbeitsspeicher", "memory", "warning", map[string]any{"threshold": 90}},
				{"Windows-Updates", "updates", "warning", map[string]any{"threshold": 3}},
				{"Defender aktiv", "service", "critical", map[string]any{"name": "WinDefend"}}},
			[]task{{"Temp-Ordner aufräumen", "Temp-Ordner aufräumen", 24 * 60}},
			[]string{"hh-ws014", "hh-ws022", "hl-ws003", "hl-nb007", "praxis-empfang"}},
		{"Windows-Server", "Server: Platz, Last, Updates, Laufzeit",
			[]check{{"Freier Speicherplatz", "disk", "critical", map[string]any{"threshold": 10}},
				{"CPU-Last", "cpu", "warning", map[string]any{"threshold": 85}},
				{"Arbeitsspeicher", "memory", "warning", map[string]any{"threshold": 90}},
				{"Ausstehende Updates", "updates", "warning", map[string]any{"threshold": 0}},
				{"Neustart fällig", "uptime", "warning", map[string]any{"threshold": 45}}},
			nil, []string{"hh-dc01", "hh-fs01"}},
		{"Domänencontroller", "Active Directory: Replikation, Sicherung, Zeit, Dienste",
			[]check{{"AD-Replikation", "ad", "critical", map[string]any{"mode": "replication", "max_age_hours": 24}},
				{"AD-Sicherung", "ad", "warning", map[string]any{"mode": "backup", "max_days": 7}},
				{"Zeit (PDC/Kerberos)", "ad", "critical", map[string]any{"mode": "time", "max_offset_s": 60}},
				{"AD-Dienste", "ad", "critical", map[string]any{"mode": "services"}}},
			nil, []string{"hh-dc01"}},
		{"Linux-Server", "Platz, RAM, SSH und Docker",
			[]check{{"Freier Speicherplatz", "disk", "critical", map[string]any{"threshold": 10}},
				{"Arbeitsspeicher", "memory", "warning", map[string]any{"threshold": 85}},
				{"SSH-Dienst", "service", "critical", map[string]any{"name": "ssh.service"}},
				{"Docker-Container", "docker", "critical", map[string]any{"mode": "running"}},
				{"Sicherheitsupdates", "updates", "warning", map[string]any{"threshold": 0}}},
			[]task{{"Paketquellen aktualisieren", "Paketquellen aktualisieren", 12 * 60}},
			[]string{"web01", "db01"}},
		{"Proxmox", "Backups der Gäste",
			[]check{{"Backups der Gäste", "proxmox_backup", "critical", map[string]any{"max_age_hours": 26}},
				{"Freier Speicherplatz", "disk", "warning", map[string]any{"threshold": 15}}},
			nil, []string{"pve01"}},
		{"Mac", "Grundüberwachung macOS",
			[]check{{"Freier Speicherplatz", "disk", "warning", map[string]any{"threshold": 15}},
				{"macOS-Updates", "updates", "warning", map[string]any{"threshold": 0}}},
			nil, []string{"praxis-mac"}},
	} {
		pid, err := a.create(ctx, "/policies", map[string]string{"name": p.name, "description": p.desc})
		if err != nil {
			return err
		}
		for _, c := range p.checks {
			if _, err := a.create(ctx, "/policies/"+pid+"/checks", map[string]any{"name": c.name, "type": c.typ, "severity": c.sev, "config": c.cfg}); err != nil {
				return err
			}
		}
		for _, t := range p.tasks {
			sid := scripts[t.script]
			if _, err := a.create(ctx, "/policies/"+pid+"/tasks", map[string]any{"name": t.name, "script_id": sid, "interval_minutes": t.minutes, "schedule_type": "interval"}); err != nil {
				return err
			}
		}
		for _, id := range ids(p.devices...) {
			if _, err := a.create(ctx, "/policies/"+pid+"/assignments", map[string]string{"target_type": "device", "target_id": id}); err != nil {
				return err
			}
		}
	}

	// Ein paar To-dos.
	for _, t := range []struct{ dev, note string }{
		{"hl-ws003", "Ersatz-PC bestellen (Windows 10 läuft aus)"},
		{"hh-fs01", "Archiv 2019–2021 von D: auf das NAS verschieben"},
		{"pve01", "Backup von HH-DC01 schlägt fehl – Speicher pbs-backup prüfen"},
	} {
		_, _ = a.create(ctx, "/devices/"+byKey[t.dev].id+"/todos", map[string]string{"note": t.note, "due_date": time.Now().AddDate(0, 0, 14).Format("2006-01-02")})
	}

	// Sofort einchecken lassen, damit die Richtlinien gleich greifen.
	for _, d := range devices {
		d.requestCheckin()
	}
	log.Info("demo-daten angelegt", "kunden", len(clients), "standorte", len(sites), "tags", len(tags))
	return nil
}
