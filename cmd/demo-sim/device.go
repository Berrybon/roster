package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/boonkerz/roster/internal/agent/collect"
	"github.com/boonkerz/roster/internal/shared"
)

// device ist ein simuliertes Gerät zur Laufzeit. Es spricht dasselbe Protokoll wie der
// echte Agent (Enroll, Checkin, Wake-Poll, Terminal-WebSocket), führt aber nie etwas
// aus: Befehle, Skripte und das Terminal liefern vorbereitete, plausible Antworten.
type device struct {
	spec
	sim *simulator
	log *slog.Logger

	mu          sync.Mutex
	id, token   string
	bootAt      time.Time
	downUntil   time.Time // Neustart: bis dahin kein Checkin
	rebootDue   bool      // ausstehender Neustart (nach Updates; zum Start bei HH-FS01)
	updates     []shared.UpdateItem
	apps        []shared.AppUpdate
	checkedAt   time.Time
	containers  []shared.DockerContainer
	images      []shared.DockerImage
	guests      []shared.ProxmoxGuest
	services    []svc
	procs       []proc
	policy      *shared.PolicyBundle
	results     []shared.CommandResult
	taskResults []shared.TaskResult
	history     []shared.PatchEvent
	authEvents  []shared.AuthEvent
	taskLast    map[string]time.Time
	forceTasks  []string
	checkedIn   bool
	nextAuth    time.Time
	checkinNow  chan struct{}
}

func newDevice(s spec, sim *simulator) *device {
	d := &device{
		spec: s, sim: sim, log: sim.log.With("device", s.Hostname),
		bootAt:     time.Now().Add(-time.Duration(3+rand.IntN(40)) * 24 * time.Hour).Add(-time.Duration(rand.IntN(86400)) * time.Second),
		updates:    slices.Clone(s.Updates),
		apps:       slices.Clone(s.Apps),
		checkedAt:  time.Now().Add(-time.Duration(1+rand.IntN(5)) * time.Hour),
		containers: slices.Clone(s.Docker),
		images:     slices.Clone(s.Images),
		services:   slices.Clone(s.Services),
		procs:      slices.Clone(s.Procs),
		taskLast:   map[string]time.Time{},
		checkinNow: make(chan struct{}, 1),
		nextAuth:   time.Now().Add(time.Duration(rand.IntN(120)) * time.Second),
		rebootDue:  s.Key == "hh-fs01",
	}
	if s.Proxmox != nil {
		d.guests = slices.Clone(pveGuests)
	}
	// Die Agent-Zeile in der Softwareliste trägt die gemeldete Version (steht erst nach dem Start fest).
	d.Software = slices.Clone(s.Software)
	for i := range d.Software {
		if strings.Contains(d.Software[i].Name, "oster") && strings.Contains(strings.ToLower(d.Software[i].Name), "agent") {
			d.Software[i].Version = version
		}
	}
	return d
}

func (d *device) requestCheckin() {
	select {
	case d.checkinNow <- struct{}{}:
	default:
	}
}

func (d *device) addResult(id string, exit int, out string) {
	d.mu.Lock()
	d.results = append(d.results, shared.CommandResult{CommandID: id, ExitCode: exit, Output: out, RanAt: time.Now().UTC()})
	d.mu.Unlock()
	d.requestCheckin()
}

// run meldet das Gerät an und hält es am Leben, bis ctx endet.
func (d *device) run(ctx context.Context) {
	// Versetzt starten, damit nicht alle Geräte im selben Moment einchecken.
	sleepCtx(ctx, time.Duration(rand.IntN(4000))*time.Millisecond)
	waitStarted := false
	for ctx.Err() == nil {
		if d.token == "" {
			if err := d.enroll(ctx); err != nil {
				d.log.Warn("enroll fehlgeschlagen", "err", err)
				sleepCtx(ctx, 15*time.Second)
				continue
			}
		}
		if !waitStarted {
			waitStarted = true
			go d.waitLoop(ctx)
		}
		next := 60 * time.Second
		d.mu.Lock()
		down := time.Until(d.downUntil)
		offline := d.Offline && d.checkedIn
		d.mu.Unlock()
		switch {
		case offline:
			next = time.Hour // „Laptop im Urlaub“: bleibt nach dem ersten Checkin stumm
		case down > 0:
			next = down
		default:
			n, err := d.checkin(ctx)
			var unauth *unauthorizedError
			if errors.As(err, &unauth) {
				d.log.Info("token ungültig (Gerät gelöscht?) – melde neu an")
				d.mu.Lock()
				d.token, d.id = "", ""
				d.mu.Unlock()
				continue
			}
			if err != nil {
				d.log.Warn("checkin fehlgeschlagen", "err", err)
			}
			if n > 0 {
				next = n
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(next):
		case <-d.checkinNow:
		}
	}
}

func (d *device) enroll(ctx context.Context) error {
	resp, err := d.sim.client.Enroll(ctx, shared.EnrollRequest{
		EnrollmentToken: d.sim.enrollToken, Hostname: d.Hostname, OS: d.OS, OSVersion: d.OSVersion, AgentVersion: version,
	})
	if err != nil {
		return err
	}
	d.mu.Lock()
	d.id, d.token = resp.AgentID, resp.AgentToken
	d.mu.Unlock()
	d.sim.saveDevice(d.Key, resp.AgentID, resp.AgentToken)
	d.log.Info("angemeldet", "id", resp.AgentID)
	return nil
}

type unauthorizedError struct{ err error }

func (e *unauthorizedError) Error() string { return e.err.Error() }

func (d *device) checkin(ctx context.Context) (time.Duration, error) {
	inv, sample := d.inventory()
	d.mu.Lock()
	bundle := d.policy
	cmds := d.results
	tasks := d.taskResults
	hist := d.history
	auth := d.authEvents
	d.results, d.taskResults, d.history, d.authEvents = nil, nil, nil, nil
	d.mu.Unlock()
	var checks []shared.CheckResult
	if bundle != nil {
		checks = d.evalChecks(bundle.Checks, sample)
		tasks = append(tasks, d.dueTasks(bundle.Tasks)...)
	}
	auth = append(auth, d.maybeAuthEvents()...)
	resp, err := d.sim.client.Checkin(ctx, d.token, shared.CheckinRequest{
		Inventory: inv, CheckResults: checks, TaskResults: tasks, CommandResults: cmds,
		Sample: sample, PatchHistory: hist, AuthEvents: auth,
	})
	if err != nil {
		// Nichts verlieren: Ergebnisse für den nächsten Versuch zurücklegen.
		d.mu.Lock()
		d.results = append(cmds, d.results...)
		d.taskResults = append(tasks, d.taskResults...)
		d.history = append(hist, d.history...)
		d.mu.Unlock()
		if strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "403") {
			return 0, &unauthorizedError{err}
		}
		return 0, err
	}
	d.mu.Lock()
	d.policy = resp.Policy
	d.checkedIn = true
	d.mu.Unlock()
	for _, c := range resp.Commands {
		d.handle(ctx, c)
	}
	return time.Duration(resp.NextCheckinSec) * time.Second, nil
}

// waitLoop hält den Wake-Long-Poll offen (sofortiger Checkin, Terminal-Sitzungen).
func (d *device) waitLoop(ctx context.Context) {
	for ctx.Err() == nil {
		d.mu.Lock()
		tok, offline, down := d.token, d.Offline && d.checkedIn, time.Now().Before(d.downUntil)
		d.mu.Unlock()
		if tok == "" || offline || down {
			sleepCtx(ctx, 10*time.Second)
			continue
		}
		wr, err := d.sim.client.Wait(ctx, tok)
		if err != nil {
			sleepCtx(ctx, 5*time.Second)
			continue
		}
		switch wr.Type {
		case "checkin":
			d.requestCheckin()
		case "open_terminal":
			go d.terminal(ctx, wr)
		case "open_files":
			go d.files(ctx, wr)
		}
	}
}

// --- Inventar & Messwerte ---

// load liefert eine Auslastung mit Tagesgang (Bürozeiten höher) und etwas Rauschen.
func load(base float64, t time.Time) float64 {
	h := float64(t.In(berlin).Hour()) + float64(t.Minute())/60
	day := 0.55 + 0.6*math.Max(0, math.Sin((h-7)/11*math.Pi)) // 7–18 Uhr Buckel
	if wd := t.In(berlin).Weekday(); wd == time.Saturday || wd == time.Sunday {
		day = 0.55
	}
	v := base*day + rand.NormFloat64()*base*0.12
	return math.Max(0.5, math.Min(99, v))
}

func (d *device) inventory() (shared.Inventory, *shared.MetricsSample) {
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	cpu := load(d.BaseCPU, now)
	mem := math.Min(98, d.BaseMem+rand.NormFloat64()*2)
	disks := slices.Clone(d.Disks)
	worst := 0.0
	for i := range disks {
		disks[i].UsedPercent = math.Min(99.5, disks[i].UsedPercent+rand.Float64()*0.3)
		disks[i].FreeBytes = uint64(float64(disks[i].SizeBytes) * (100 - disks[i].UsedPercent) / 100)
		worst = math.Max(worst, disks[i].UsedPercent)
	}
	sample := &shared.MetricsSample{CPU: round1(cpu), Mem: round1(mem), Disk: round1(worst)}
	inv := shared.Inventory{
		Hostname: d.Hostname, OS: d.OS, OSVersion: d.OSVersion, Vendor: d.Vendor, Model: d.Model, Serial: d.Serial,
		CPUModel: d.CPU, CPUCores: d.Cores, CPUThreads: d.Threads, CPUSockets: 1,
		MemoryBytes: uint64(d.MemGiB) * gib, UptimeSec: uint64(now.Sub(d.bootAt).Seconds()), AgentVersion: version,
		Disks: disks, PhysicalDisks: d.Phys, PublicIP: d.PublicIP,
		Interfaces:    []shared.Interface{{Name: ifName(d.Platform), MAC: d.MAC, IPv4: []string{d.IP}, Primary: true}},
		Software:      d.Software, Printers: d.Printers, LoggedInUsers: d.Users, ListenPorts: d.Ports,
		KernelRunning: d.Kernel, KernelInstalled: d.Kernel, OSBuild: d.OSBuild, OSCodename: d.Codename, OSEdition: d.Edition,
		Containers: d.containers, Images: d.images, CollectedAt: now.UTC(), DomainController: d.DC,
	}
	applyDemoHardware(d, &inv)
	sec := 0
	for _, u := range d.updates {
		if u.Security {
			sec++
		}
	}
	inv.OSUpdates = &shared.OSUpdateInfo{Count: len(d.updates), SecurityCount: sec, CheckedAt: d.checkedAt.UTC(), Items: d.updates,
		Apps: d.apps, AppsChecked: d.Platform == "windows"}
	if d.Platform != "darwin" {
		inv.RebootPending = map[bool]string{true: "yes", false: "no"}[d.rebootDue]
	}
	switch d.Platform {
	case "windows":
		inv.AutoUpdates = "download"
	case "linux":
		inv.AutoUpdates = "security"
	}
	if d.Temps {
		t := 38 + cpu*0.35 + rand.NormFloat64()
		sample.Temp = &t
		inv.Temperatures = []shared.Temperature{
			{Sensor: "coretemp_package_id_0", Label: "CPU Package", Class: "cpu", Celsius: round1(t), High: 90, Critical: 100},
			{Sensor: "nvme_composite", Label: "NVMe Composite", Class: "disk", Celsius: round1(t - 6), High: 80, Critical: 85},
		}
		if d.Platform == "linux" || d.Platform == "freebsd" {
			inv.Fans = []shared.Fan{{Sensor: "fan1", Label: "CPU Fan", RPM: 900 + int(cpu*12)}}
		}
	}
	if d.Proxmox != nil {
		inv.Proxmox = d.proxmoxInfo(now)
	}
	if d.Platform == "linux" {
		inv.Repos = []shared.PackageRepo{{ID: "main", Name: "main", URL: repoURL(d.OS), Type: "apt", Enabled: true, GPGCheck: true, Suite: d.Codename + " main"}}
	}
	return inv, sample
}

func (d *device) proxmoxInfo(now time.Time) *shared.ProxmoxInfo {
	nb := now.In(berlin)
	night := time.Date(nb.Year(), nb.Month(), nb.Day(), 1, 0, 0, 0, berlin).UTC() // UTC senden wie echte Agents
	if night.After(now) {
		night = night.Add(-24 * time.Hour)
	}
	yes := true
	for i := range d.guests {
		g := &d.guests[i]
		if g.Status == "running" {
			g.CPU = math.Min(1, load(18, now)/100)
			g.Mem = uint64(float64(g.MaxMem) * (0.45 + rand.Float64()*0.2))
			g.Uptime = uint64(now.Sub(d.bootAt).Seconds())
		} else {
			g.CPU, g.Mem, g.Uptime = 0, 0, 0
		}
		if g.Template || g.Name == "win11-test" {
			continue
		}
		if g.BackupAt == nil || g.BackupAt.Before(night) {
			at := night.Add(time.Duration(g.VMID%7) * 6 * time.Minute)
			g.BackupAt, g.BackupTaskAt = &at, &at
			g.BackupStorage, g.BackupCount, g.BackupSize = "pbs-backup", 14, g.MaxDisk/3
			g.BackupTaskStatus, g.BackupJob = "ok", &yes
			// Änderungsmenge wie bei PBS-inkrementellen Läufen: meist wenige Prozent.
			pct := float64(1 + g.VMID%6)
			g.BackupChangedPct, g.BackupChangedBytes = &pct, uint64(float64(g.MaxDisk)*pct/100)
			if g.Name == "HH-DC01" { // ein Problemfall für den Check proxmox_backup
				g.BackupTaskStatus, g.BackupTaskMsg = "failed", "job failed with err -5 - Input/output error"
				old := at.Add(-72 * time.Hour)
				g.BackupAt = &old
			}
		}
	}
	return &shared.ProxmoxInfo{Version: d.Proxmox.Version, Guests: d.guests,
		Storages: []shared.ProxmoxStorage{{Name: "pbs-backup", Node: "pve01", Shared: true}, {Name: "local", Node: "pve01"}}}
}

func ifName(platform string) string {
	switch platform {
	case "windows":
		return "Ethernet"
	case "darwin":
		return "en0"
	case "freebsd":
		return "igc0"
	}
	return "ens18"
}

func repoURL(os string) string {
	if os == "ubuntu" {
		return "http://archive.ubuntu.com/ubuntu"
	}
	return "http://deb.debian.org/debian"
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// --- Checks & Tasks ---

func threshold(c shared.CheckSpec, def float64) float64 {
	if f, ok := c.Config["threshold"].(float64); ok {
		return f
	}
	return def
}

func cfgStr(c shared.CheckSpec, k string) string { s, _ := c.Config[k].(string); return s }

func (d *device) evalChecks(checks []shared.CheckSpec, s *shared.MetricsSample) []shared.CheckResult {
	out := make([]shared.CheckResult, 0, len(checks))
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range checks {
		if len(c.Platforms) > 0 && !slices.Contains(c.Platforms, platformOf(d.Platform)) {
			continue
		}
		r := shared.CheckResult{CheckID: c.ID, Status: "passing"}
		fail := func(b bool) {
			if b {
				r.Status = "failing"
			}
		}
		switch c.Type {
		case "disk":
			free := 100 - s.Disk
			r.Value = round1(free)
			fail(free < threshold(c, 15))
			r.Output = fmt.Sprintf("geringster freier Platz: %.1f%% (%s), Schwelle %.0f%%", free, d.worstDisk(), threshold(c, 15))
		case "memory":
			r.Value = s.Mem
			fail(s.Mem > threshold(c, 90))
			r.Output = fmt.Sprintf("RAM-Auslastung %.1f%%, Schwelle %.0f%%", s.Mem, threshold(c, 90))
		case "cpu":
			r.Value = s.CPU
			fail(s.CPU > threshold(c, 90))
			r.Output = fmt.Sprintf("CPU-Auslastung %.1f%%, Schwelle %.0f%%", s.CPU, threshold(c, 90))
		case "updates":
			n := len(d.updates)
			r.Value = float64(n)
			fail(float64(n) > threshold(c, 0))
			r.Output = fmt.Sprintf("%d ausstehende Updates, Schwelle %.0f", n, threshold(c, 0))
		case "service", "process":
			name := cfgStr(c, "name")
			running := false
			for _, sv := range d.services {
				if strings.EqualFold(sv.Name, name) || strings.EqualFold(sv.Display, name) {
					running = sv.Running
				}
			}
			for _, p := range d.procs {
				if c.Type == "process" && strings.EqualFold(p.Name, name) {
					running = true
				}
			}
			fail(!running)
			r.Output = map[bool]string{true: name + " läuft", false: name + " läuft nicht"}[running]
		case "uptime":
			days := time.Since(d.bootAt).Hours() / 24
			r.Value = round1(days)
			fail(days > threshold(c, 30))
			r.Output = fmt.Sprintf("Laufzeit %.1f Tage, Schwelle %.0f", days, threshold(c, 30))
		case "temperature":
			if s.Temp == nil {
				r.Status, r.Output = "unknown", "keine Temperatursensoren"
			} else {
				r.Value = round1(*s.Temp)
				r.Output = fmt.Sprintf("CPU Package %.1f °C", *s.Temp)
			}
		case "docker":
			bad := []string{}
			for _, ct := range d.containers {
				if ct.State != "running" {
					bad = append(bad, ct.Name+" ("+ct.State+")")
				}
			}
			if len(d.containers) == 0 {
				r.Status, r.Output = "unknown", "Docker nicht installiert"
				break
			}
			fail(len(bad) > 0)
			r.Output = fmt.Sprintf("%d Container, nicht laufend: %s", len(d.containers), orNone(bad))
		case "ad":
			if d.DC == nil {
				r.Status, r.Output = "unknown", "kein Domänencontroller"
				break
			}
			switch cfgStr(c, "mode") {
			case "backup":
				r.Status, r.Value = "failing", 12
				r.Output = "letzte AD-Sicherung " + time.Now().AddDate(0, 0, -12).Format("02.01.2006") + " 02:10 (vor 12 Tagen), Schwelle 7 Tage"
			case "time":
				r.Output = "PDC-Emulator synchronisiert extern (ptbtime1.ptb.de,0x8 ptbtime2.ptb.de,0x8)"
			case "services":
				r.Output = "AD-Dienste laufen: NTDS, Netlogon, Kdc, W32Time, DNS, DFSR, ADWS"
			default:
				r.Output = "Replikation fehlerfrei mit HL-DC01 (5 Verbindungen)"
			}
		case "proxmox_backup":
			if d.guests == nil {
				r.Status, r.Output = "unknown", "kein Proxmox-Host"
				break
			}
			bad := []string{}
			for _, g := range d.guests {
				if g.BackupTaskStatus == "failed" {
					bad = append(bad, fmt.Sprintf("%s (%d): %s", g.Name, g.VMID, g.BackupTaskMsg))
				}
			}
			fail(len(bad) > 0)
			r.Output = "fehlgeschlagene Backups: " + orNone(bad)
		case "script":
			d.mu.Unlock() // die Fake-Shell sperrt selbst
			exit, o := runScript(d, c.Shell, c.Script)
			d.mu.Lock()
			r.Output = o
			fail(exit != 0)
		default: // ping, tcp, http, cert, smart, av, bitlocker, zfs, reboot, fan, compliance …
			r.Output = "OK (simuliert)"
		}
		out = append(out, r)
	}
	return out
}

func (d *device) worstDisk() string {
	worst, name := -1.0, ""
	for _, dk := range d.Disks {
		if dk.UsedPercent > worst {
			worst, name = dk.UsedPercent, dk.Name
		}
	}
	return name
}

func orNone(l []string) string {
	if len(l) == 0 {
		return "keine"
	}
	return strings.Join(l, ", ")
}

func platformOf(p string) string {
	if p == "freebsd" {
		return "linux"
	}
	return p
}

func (d *device) dueTasks(tasks []shared.TaskSpec) []shared.TaskResult {
	var out []shared.TaskResult
	d.mu.Lock()
	force := d.forceTasks
	d.forceTasks = nil
	d.mu.Unlock()
	for _, t := range tasks {
		if len(t.Platforms) > 0 && !slices.Contains(t.Platforms, platformOf(d.Platform)) {
			continue
		}
		every := time.Duration(t.IntervalMinutes) * time.Minute
		if every <= 0 {
			every = 6 * time.Hour
		}
		d.mu.Lock()
		last := d.taskLast[t.ID]
		d.mu.Unlock()
		if time.Since(last) < every && !slices.Contains(force, t.ID) {
			continue
		}
		exit, o := runScript(d, t.Shell, t.Script)
		d.mu.Lock()
		d.taskLast[t.ID] = time.Now()
		d.mu.Unlock()
		out = append(out, shared.TaskResult{TaskID: t.ID, ExitCode: exit, Output: o, RanAt: time.Now().UTC()})
	}
	return out
}

// maybeAuthEvents erzeugt auf den „von außen erreichbaren“ Geräten ab und zu
// fehlgeschlagene Anmeldungen (Futter für Sicherheit → Vorfälle).
func (d *device) maybeAuthEvents() []shared.AuthEvent {
	if d.Key != "web01" && d.Key != "fw01" {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if time.Now().Before(d.nextAuth) {
		return nil
	}
	d.nextAuth = time.Now().Add(time.Duration(8+rand.IntN(15)) * time.Minute)
	ips := []string{"203.0.113.45", "198.51.100.199", "192.0.2.77", "203.0.113.180"}
	users := []string{"root", "admin", "ubuntu", "test", "oracle", "postgres"}
	ip := ips[rand.IntN(len(ips))]
	n := 3 + rand.IntN(8)
	out := make([]shared.AuthEvent, 0, n)
	for i := 0; i < n; i++ {
		u := users[rand.IntN(len(users))]
		t := time.Now().Add(-time.Duration(n-i) * 7 * time.Second)
		out = append(out, shared.AuthEvent{Time: t.UTC(), Kind: "login_failed", User: u, SourceIP: ip, Service: "sshd",
			Detail:   fmt.Sprintf("Failed password for invalid user %s from %s port %d ssh2", u, ip, 40000+rand.IntN(20000)),
			RecordID: fmt.Sprintf("%s-%d-%d", d.Key, t.UnixNano(), i)})
	}
	return out
}

// --- Befehle ---

func (d *device) handle(ctx context.Context, c shared.Command) {
	p := c.Payload
	str := func(k string) string { s, _ := p[k].(string); return s }
	num := func(k string) int { f, _ := p[k].(float64); return int(f) }
	ok := func(out string) { d.addResult(c.ID, 0, out) }
	later := func(delay time.Duration, f func()) {
		go func() { sleepCtx(ctx, delay); f() }()
	}
	switch c.Type {
	case "run_check":
		ok("Check wird neu ausgewertet")
	case "run_task":
		d.mu.Lock()
		d.forceTasks = append(d.forceTasks, str("task_id"))
		d.mu.Unlock()
		ok("Task wird neu gestartet")
	case "run_script":
		exit, out := runScript(d, str("shell"), str("script"))
		if pl, ok := p["platforms"].([]any); ok && len(pl) > 0 && !slices.ContainsFunc(pl, func(v any) bool { s, _ := v.(string); return s == d.Platform }) {
			exit, out = -1, "Nicht unterstützt auf diesem Betriebssystem ("+d.Platform+")"
		} else if strings.Contains(str("script"), "Microsoft.WinGet.Client") {
			exit, out = 0, "winget ist bereits installiert: C:\\Program Files\\WindowsApps\\Microsoft.DesktopAppInstaller_1.9.25200.0_x64__8wekyb3d8bbwe\\winget.exe"
		}
		later(time.Duration(1+rand.IntN(3))*time.Second, func() { d.addResult(c.ID, exit, out) })
	case "run_flow":
		// Nicht flow.Run: das liest selbst in der Vorschau das echte Dateisystem (find_files).
		var g shared.FlowGraph
		if b, err := json.Marshal(p["graph"]); err == nil {
			_ = json.Unmarshal(b, &g)
		}
		dry, _ := p["dry_run"].(bool)
		res := shared.FlowResult{Status: "ok"}
		if dry {
			res.Status = "dry"
		}
		for _, n := range g.Nodes {
			nr := shared.NodeResult{ID: n.ID, Type: n.Type, Label: n.Label, Status: "ok", Output: "simuliert", DurationMs: int64(200 + rand.IntN(1800))}
			if dry {
				nr.Status = "dry"
			}
			if sc, _ := n.Config["script"].(string); sc != "" {
				sh, _ := n.Config["shell"].(string)
				_, nr.Output = runScript(d, sh, sc)
			}
			res.Nodes = append(res.Nodes, nr)
		}
		b, _ := json.Marshal(res)
		later(3*time.Second, func() { d.addResult(c.ID, 0, string(b)) })
	case "scan_updates":
		later(8*time.Second, func() {
			d.mu.Lock()
			d.checkedAt = time.Now()
			n := len(d.updates)
			d.mu.Unlock()
			d.addResult(c.ID, 0, fmt.Sprintf("%d Updates gefunden", n))
		})
	case "install_updates":
		go d.installUpdates(ctx, c.ID, p)
	case "update_apps":
		later(10*time.Second, func() {
			d.mu.Lock()
			names := []string{}
			for _, a := range d.apps {
				names = append(names, fmt.Sprintf("%s %s → %s", a.Name, a.Version, a.Available))
			}
			d.apps = nil
			d.mu.Unlock()
			d.addResult(c.ID, 0, "Aktualisiert:\n"+strings.Join(names, "\n"))
		})
	case "install_package":
		later(12*time.Second, func() { d.addResult(c.ID, 0, "Paket installiert (simuliert)") })
	case "uninstall_software":
		name := str("name")
		later(8*time.Second, func() {
			d.mu.Lock()
			n := len(d.Software)
			d.Software = slices.DeleteFunc(d.Software, func(sp shared.SoftwarePackage) bool { return sp.Name == name })
			removed := n != len(d.Software)
			d.mu.Unlock()
			if removed {
				d.addResult(c.ID, 0, "Entfernt: "+name+" (simuliert)")
			} else {
				d.addResult(c.ID, 3, "Nicht installiert (kein Eintrag mit dem Namen '"+name+"').")
			}
		})
	case "package_lookup":
		b, _ := json.Marshal(collect.PackageLookup{Candidates: []collect.PackageCandidate{}})
		ok(string(b))
	case "docker_start", "docker_stop", "docker_restart":
		action := strings.TrimPrefix(c.Type, "docker_")
		id := str("container_id")
		later(2*time.Second, func() {
			d.mu.Lock()
			name := id
			for i := range d.containers {
				ct := &d.containers[i]
				if ct.ContainerID == id || ct.Name == id {
					name = ct.Name
					if action == "stop" {
						ct.State, ct.Status = "exited", "Exited (0) Less than a second ago"
					} else {
						ct.State, ct.Status = "running", "Up Less than a second"
					}
				}
			}
			d.mu.Unlock()
			d.addResult(c.ID, 0, name)
		})
	case "docker_update":
		later(15*time.Second, func() {
			d.mu.Lock()
			for i := range d.images {
				d.images[i].Update = "current"
			}
			d.mu.Unlock()
			d.addResult(c.ID, 0, "Images aktualisiert, Container neu erstellt (simuliert)")
		})
	case "proxmox_start", "proxmox_stop", "proxmox_shutdown", "proxmox_reboot":
		action, vmid := strings.TrimPrefix(c.Type, "proxmox_"), num("vmid")
		later(5*time.Second, func() {
			d.mu.Lock()
			for i := range d.guests {
				if d.guests[i].VMID == vmid {
					if action == "stop" || action == "shutdown" {
						d.guests[i].Status = "stopped"
					} else {
						d.guests[i].Status = "running"
					}
				}
			}
			d.mu.Unlock()
			d.addResult(c.ID, 0, fmt.Sprintf("UPID:pve01:%08X:qm%s:%d:root@pam: OK", rand.Uint32(), action, vmid))
		})
	case "proxmox_backup":
		go func() {
			for i, line := range []string{"INFO: starting new backup job: vzdump --mode snapshot --storage pbs-backup",
				"INFO: Starting Backup of VM (qemu)", "INFO: transferred 12.4 GiB in 41 seconds (309.7 MiB/s)", "INFO: Backup job finished successfully"} {
				sleepCtx(ctx, time.Duration(2+i)*time.Second)
				_ = d.sim.client.ReportProgress(ctx, d.token, c.ID, line)
			}
			d.mu.Lock()
			now := time.Now()
			for i := range d.guests {
				if d.guests[i].BackupJob != nil {
					d.guests[i].BackupAt, d.guests[i].BackupTaskAt, d.guests[i].BackupTaskStatus, d.guests[i].BackupTaskMsg = &now, &now, "ok", ""
				}
			}
			d.mu.Unlock()
			d.addResult(c.ID, 0, "Backup erfolgreich (simuliert)")
		}()
	case "proxmox_prune":
		later(4*time.Second, func() { d.addResult(c.ID, 0, "0 alte Sicherungen entfernt (simuliert)") })
	case "wake_lan":
		ok("Magic Packet an " + str("mac") + " gesendet")
	case "list_services":
		d.mu.Lock()
		list := make([]collect.ServiceInfo, 0, len(d.services))
		for _, s := range d.services {
			list = append(list, collect.ServiceInfo{Name: s.Name, Display: s.Display, Running: s.Running, StartType: "auto"})
		}
		d.mu.Unlock()
		b, _ := json.Marshal(map[string]any{"services": list})
		ok(string(b))
	case "service_control":
		name, action := str("name"), str("action")
		d.mu.Lock()
		for i := range d.services {
			if d.services[i].Name == name {
				d.services[i].Running = action != "stop"
			}
		}
		d.mu.Unlock()
		ok(fmt.Sprintf("Dienst %s: %s ausgeführt", name, action))
	case "list_processes":
		d.mu.Lock()
		list := make([]collect.ProcInfo, 0, len(d.procs))
		for i, p := range d.procs {
			list = append(list, collect.ProcInfo{PID: int32(400 + i*137), Name: p.Name, User: p.User, MemBytes: p.MemMB << 20})
		}
		d.mu.Unlock()
		slices.SortFunc(list, func(a, b collect.ProcInfo) int { return int(b.MemBytes>>20) - int(a.MemBytes>>20) })
		b, _ := json.Marshal(map[string]any{"processes": list})
		ok(string(b))
	case "process_kill":
		ok(fmt.Sprintf("Prozess %d beendet", num("pid")))
	case "metrics":
		ok(d.metricsJSON())
	case "browse_dir":
		ok(browseJSON(d, str("path")))
	case "network_scan":
		later(6*time.Second, func() { d.addResult(c.ID, 0, d.networkScan()) })
	case "update_agent":
		ok("Agent ist bereits aktuell (" + version + ")")
	case "reboot":
		ok("Neustart wird eingeleitet")
		later(5*time.Second, func() {
			d.mu.Lock()
			d.downUntil = time.Now().Add(70 * time.Second)
			d.bootAt = d.downUntil
			d.rebootDue = false
			d.mu.Unlock()
		})
	case "av_status":
		ok(`{"info":"Virenschutz: Microsoft Defender aktiv, Signaturen aktuell (simuliert)"}`)
	case "smart_status":
		ok(`{"disks":[],"info":"SMART-Abfrage in der Demo nicht verfügbar"}`)
	case "bitlocker_status":
		ok(`{"volumes":[],"info":"BitLocker-Abfrage in der Demo nicht verfügbar"}`)
	case "event_log":
		ok(`{"events":[],"info":"Ereignisprotokoll in der Demo nicht verfügbar"}`)
	case "block_ip", "unblock_ip", "lock_user", "unlock_user":
		ok("ausgeführt (simuliert)")
	case "list_blocks":
		ok(`[]`)
	case "read_file", "write_file", "make_dir", "delete_path", "dir_usage", "set_resolution", "list_resolutions", "test_log_source", "snmp_query":
		d.addResult(c.ID, 1, "In der Demo nicht verfügbar (simuliertes Gerät)")
	default:
		ok("ausgeführt (simuliert)")
	}
}

func (d *device) installUpdates(ctx context.Context, cmdID string, p map[string]any) {
	var only []string
	if l, ok := p["packages"].([]any); ok {
		for _, v := range l {
			if s, ok := v.(string); ok {
				only = append(only, s)
			}
		}
	}
	secOnly, _ := p["security_only"].(bool)
	d.mu.Lock()
	var todo, keep []shared.UpdateItem
	for _, u := range d.updates {
		if (len(only) == 0 || slices.Contains(only, u.Name)) && (!secOnly || u.Security) {
			todo = append(todo, u)
		} else {
			keep = append(keep, u)
		}
	}
	d.mu.Unlock()
	var log strings.Builder
	for _, u := range todo {
		sleepCtx(ctx, 3*time.Second)
		if d.Platform == "windows" {
			fmt.Fprintf(&log, "Installiere: %s … erfolgreich\n", u.Name)
		} else {
			fmt.Fprintf(&log, "Setting up %s (%s) ...\n", u.Name, u.Version)
		}
		_ = d.sim.client.ReportProgress(ctx, d.token, cmdID, log.String())
	}
	d.mu.Lock()
	d.updates = keep
	d.checkedAt = time.Now()
	if len(todo) > 0 {
		d.rebootDue = true
	}
	src := map[string]string{"windows": "wua", "darwin": "softwareupdate"}[d.Platform]
	if src == "" {
		src = "apt"
	}
	for _, u := range todo {
		d.history = append(d.history, shared.PatchEvent{Time: time.Now().UTC(), Action: "upgrade", Name: u.Name, OldVersion: u.CurrentVersion, NewVersion: u.Version, Source: src})
	}
	d.mu.Unlock()
	fmt.Fprintf(&log, "%d Update(s) installiert.", len(todo))
	d.addResult(cmdID, 0, log.String())
}

func (d *device) metricsJSON() string {
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	cpu := load(d.BaseCPU, now)
	cores := make([]float64, d.Threads)
	for i := range cores {
		cores[i] = round1(math.Max(0, math.Min(100, cpu+rand.NormFloat64()*8)))
	}
	total := uint64(d.MemGiB) * gib
	memPct := d.BaseMem + rand.NormFloat64()*2
	m := collect.Metrics{Timestamp: now.UnixMilli(), CPUPercent: round1(cpu), CPUPerCore: cores,
		MemUsedPercent: round1(memPct), MemUsed: uint64(float64(total) * memPct / 100), MemTotal: total}
	for _, dk := range d.Disks {
		m.Disks = append(m.Disks, collect.DiskUse{Name: dk.Name, UsedPercent: dk.UsedPercent, Total: dk.SizeBytes, Used: dk.SizeBytes - dk.FreeBytes})
	}
	// Kumulative Zähler: wachsen mit der Zeit, der Client bildet die Rate.
	secs := uint64(now.Unix() % 1_000_000)
	m.Net = []collect.NetIO{{Name: ifName(d.Platform), BytesSent: secs * uint64(40_000+rand.IntN(20_000)), BytesRecv: secs * uint64(120_000+rand.IntN(60_000))}}
	b, _ := json.Marshal(m)
	return string(b)
}

func (d *device) networkScan() string {
	prefix := d.IP[:strings.LastIndex(d.IP, ".")+1]
	hosts := []shared.NetworkHost{
		{IP: prefix + "1", MAC: "f4:90:ea:00:10:01", Hostname: "gateway", Ports: []int{53, 443}},
		{IP: prefix + "71", MAC: "a0:d3:c1:55:17:71", Hostname: "NPI5517A1", Ports: []int{80, 443, 631, 9100}},
		{IP: prefix + "80", MAC: "00:11:32:9a:40:80", Hostname: "nas01", Ports: []int{80, 443, 445, 5000}},
		{IP: prefix + "200", MAC: "24:5a:4c:7e:02:00", Hostname: "unifi-ap-og", Ports: []int{22}},
		{IP: d.IP, MAC: d.MAC, Hostname: d.Hostname},
	}
	b, _ := json.Marshal(hosts)
	return string(b)
}

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

