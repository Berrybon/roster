package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/boonkerz/roster/internal/agent/collect"
	"github.com/boonkerz/roster/internal/shared"
)

// Die Fake-Shell kennt eine Handvoll typischer Admin-Befehle und antwortet mit Daten
// des simulierten Geräts. Es wird nie etwas ausgeführt – weder im Terminal noch bei
// Skripten, Checks, Tasks oder Abläufen.

type shell struct {
	d    *device
	kind string // cmd | powershell | shell
	cwd  string
}

func newShell(d *device, kind string) *shell {
	sh := &shell{d: d, kind: kind}
	switch {
	case d.Platform == "windows":
		if sh.kind != "cmd" {
			sh.kind = "powershell"
		}
		sh.cwd = `C:\Windows\system32`
	default:
		sh.kind = "shell"
		sh.cwd = "/root"
	}
	return sh
}

func (sh *shell) prompt() string {
	switch sh.kind {
	case "cmd":
		return sh.cwd + ">"
	case "powershell":
		return "PS " + sh.cwd + "> "
	}
	host := strings.ToLower(strings.SplitN(sh.d.Hostname, ".", 2)[0])
	return "\x1b[1;32mroot@" + host + "\x1b[0m:\x1b[1;34m" + strings.Replace(sh.cwd, "/root", "~", 1) + "\x1b[0m# "
}

func (sh *shell) banner() string {
	d := sh.d
	if d.Platform == "windows" {
		if sh.kind == "cmd" {
			return "Microsoft Windows [Version " + strings.Fields(d.OSVersion)[0] + "]\r\n(c) Microsoft Corporation. Alle Rechte vorbehalten.\r\n\r\n" +
				"Roster-Demo: simuliertes Gerät, es wird nichts ausgeführt. „help“ zeigt die Befehle.\r\n\r\n"
		}
		return "Windows PowerShell\r\nCopyright (C) Microsoft Corporation. Alle Rechte vorbehalten.\r\n\r\n" +
			"Roster-Demo: simuliertes Gerät, es wird nichts ausgeführt. „help“ zeigt die Befehle.\r\n\r\n"
	}
	return fmt.Sprintf("%s %s (%s)\r\n\r\nRoster-Demo: simuliertes Gerät, es wird nichts ausgeführt. „help“ zeigt die Befehle.\r\n\r\n",
		osPretty(d), d.Kernel, d.Hostname)
}

func osPretty(d *device) string {
	switch d.OS {
	case "ubuntu":
		return "Ubuntu " + d.OSVersion + " LTS"
	case "debian":
		return "Debian GNU/Linux " + strings.Split(d.OSVersion, ".")[0] + " (" + d.Codename + ")"
	case "darwin":
		return "macOS " + d.OSVersion
	case "freebsd":
		return "OPNsense 24.7 (FreeBSD " + d.OSVersion + ")"
	}
	return d.OS + " " + d.OSVersion
}

// exec führt eine Zeile aus und liefert Exit-Code und Ausgabe (mit \n).
func (sh *shell) exec(line string) (int, string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "REM ") || strings.HasPrefix(line, "::") {
		return 0, ""
	}
	// Ketten (&&, ;) der Reihe nach.
	for _, sep := range []string{"&&", ";"} {
		if strings.Contains(line, sep) {
			var out strings.Builder
			code := 0
			for _, part := range strings.Split(line, sep) {
				c, o := sh.exec(part)
				out.WriteString(o)
				if c != 0 {
					code = c
					if sep == "&&" {
						break
					}
				}
			}
			return code, out.String()
		}
	}
	line = strings.SplitN(line, "|", 2)[0] // Pipes: nur der erste Befehl zählt
	f := strings.Fields(line)
	cmd, args := strings.ToLower(f[0]), f[1:]
	d := sh.d
	d.mu.Lock()
	defer d.mu.Unlock()
	win := d.Platform == "windows"
	switch cmd {
	case "help", "?":
		if win {
			return 0, "Verfügbar (simuliert): hostname, whoami, ipconfig, systeminfo, dir, cd, echo, Get-Service, Get-Process,\n" +
				"Get-ComputerInfo, Get-Volume, Get-HotFix, Get-Date, Test-NetConnection, ping, cls, exit\n"
		}
		return 0, "Verfügbar (simuliert): hostname, whoami, uptime, uname -a, df -h, free -h, ip a, ps aux, ls, cd, pwd, cat,\n" +
			"echo, date, systemctl status|list-units, docker ps, apt list --upgradable, journalctl, ping, clear, exit\n"
	case "hostname":
		return 0, d.Hostname + "\n"
	case "whoami":
		if win {
			return 0, "nt authority\\system\n"
		}
		return 0, "root\n"
	case "echo", "write-host", "write-output":
		return 0, strings.Trim(strings.Join(args, " "), `"'`) + "\n"
	case "date", "get-date":
		return 0, time.Now().In(berlin).Format("Mon 02 Jan 2006 15:04:05 MST") + "\n"
	case "pwd", "get-location":
		return 0, sh.cwd + "\n"
	case "cd", "set-location", "chdir":
		if len(args) > 0 {
			sh.cd(args[0])
		}
		return 0, ""
	case "uptime":
		up := time.Since(d.bootAt)
		return 0, fmt.Sprintf(" %s up %d days, %2d:%02d,  1 user,  load average: %.2f, %.2f, %.2f\n", time.Now().In(berlin).Format("15:04:05"),
			int(up.Hours())/24, int(up.Hours())%24, int(up.Minutes())%60, d.BaseCPU/25, d.BaseCPU/28, d.BaseCPU/30)
	case "uname":
		return 0, fmt.Sprintf("Linux %s %s #1 SMP PREEMPT_DYNAMIC x86_64 GNU/Linux\n", strings.ToLower(d.Hostname), d.Kernel)
	case "df", "get-volume", "get-psdrive":
		var b strings.Builder
		if win {
			b.WriteString("DriveLetter FileSystem   Size(GB) Remaining(GB) HealthStatus\n----------- ----------   -------- ------------- ------------\n")
			for _, dk := range d.Disks {
				fmt.Fprintf(&b, "%-11s %-12s %8.0f %13.0f Healthy\n", strings.TrimSuffix(dk.Name, ":"), dk.FSType, float64(dk.SizeBytes)/gib, float64(dk.FreeBytes)/gib)
			}
			return 0, b.String()
		}
		b.WriteString("Filesystem      Size  Used Avail Use% Mounted on\n")
		for i, dk := range d.Disks {
			used := float64(dk.SizeBytes) * dk.UsedPercent / 100
			fmt.Fprintf(&b, "%-15s %4.0fG %4.0fG %4.0fG %3.0f%% %s\n", fmt.Sprintf("/dev/sda%d", i+1), float64(dk.SizeBytes)/gib, used/gib, float64(dk.FreeBytes)/gib, dk.UsedPercent, dk.Name)
		}
		return 0, b.String()
	case "free":
		t := float64(d.MemGiB)
		u := t * d.BaseMem / 100
		return 0, fmt.Sprintf("               total        used        free      shared  buff/cache   available\nMem:          %5.1fGi      %5.1fGi      %5.1fGi       0.1Gi       %4.1fGi      %5.1fGi\nSwap:          2.0Gi       0.0Gi       2.0Gi\n",
			t, u, (t-u)*0.4, (t-u)*0.6, t-u)
	case "ip", "ifconfig":
		return 0, fmt.Sprintf("1: lo: <LOOPBACK,UP,LOWER_UP> mtu 65536\n    inet 127.0.0.1/8 scope host lo\n2: %s: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500\n    link/ether %s brd ff:ff:ff:ff:ff:ff\n    inet %s/24 brd %s.255 scope global %s\n",
			ifName(d.Platform), d.MAC, d.IP, d.IP[:strings.LastIndex(d.IP, ".")], ifName(d.Platform))
	case "ipconfig":
		gw := d.IP[:strings.LastIndex(d.IP, ".")] + ".1"
		return 0, fmt.Sprintf("\nWindows-IP-Konfiguration\n\n\nEthernet-Adapter Ethernet:\n\n   Verbindungsspezifisches DNS-Suffix: mueller.local\n   IPv4-Adresse  . . . . . . . . . . : %s\n   Subnetzmaske  . . . . . . . . . . : 255.255.255.0\n   Standardgateway . . . . . . . . . : %s\n", d.IP, gw)
	case "systeminfo", "get-computerinfo":
		return 0, fmt.Sprintf("Hostname:                  %s\nBetriebssystemname:        %s\nBetriebssystemversion:     %s\nSystemhersteller:          %s\nSystemmodell:              %s\nProzessor(en):             %s\nGesamter physischer Speicher: %d.384 MB\nSystemstartzeit:           %s\n",
			d.Hostname, d.OS, d.OSVersion, d.Vendor, d.Model, d.CPU, d.MemGiB, d.bootAt.In(berlin).Format("02.01.2006, 15:04:05"))
	case "ps", "get-process", "tasklist", "top", "htop":
		var b strings.Builder
		if win {
			b.WriteString("Handles  NPM(K)    PM(K)      WS(K)     CPU(s)     Id ProcessName\n-------  ------    -----      -----     ------     -- -----------\n")
			for i, p := range d.procs {
				fmt.Fprintf(&b, "%7d %7d %8d %10d %10.2f %6d %s\n", 200+i*37, 12+i, p.MemMB*700, p.MemMB*1024, float64(i)*3.7, 400+i*137, strings.TrimSuffix(p.Name, ".exe"))
			}
			return 0, b.String()
		}
		b.WriteString("USER         PID %CPU %MEM    RSS COMMAND\n")
		for i, p := range d.procs {
			fmt.Fprintf(&b, "%-12s %4d %4.1f %4.1f %6d %s\n", p.User, 400+i*137, rand.Float64()*d.BaseCPU/3, float64(p.MemMB)/float64(d.MemGiB*1024)*100, p.MemMB*1024, p.Name)
		}
		return 0, b.String()
	case "get-service", "sc", "net":
		var b strings.Builder
		b.WriteString("Status   Name               DisplayName\n------   ----               -----------\n")
		for _, s := range d.services {
			st := "Stopped"
			if s.Running {
				st = "Running"
			}
			fmt.Fprintf(&b, "%-8s %-18s %s\n", st, s.Name, s.Display)
		}
		return 0, b.String()
	case "systemctl", "service":
		if len(args) >= 2 && args[0] == "status" {
			for _, s := range d.services {
				if strings.TrimSuffix(s.Name, ".service") == strings.TrimSuffix(args[1], ".service") {
					st := "\x1b[1;32mactive (running)\x1b[0m"
					if !s.Running {
						st = "inactive (dead)"
					}
					return 0, fmt.Sprintf("● %s - %s\n     Loaded: loaded (/lib/systemd/system/%s; enabled; preset: enabled)\n     Active: %s since %s\n", s.Name, s.Display, s.Name, st, d.bootAt.In(berlin).Format("Mon 2006-01-02 15:04:05 MST"))
				}
			}
			return 4, "Unit " + args[1] + " could not be found.\n"
		}
		var b strings.Builder
		for _, s := range d.services {
			st := "running"
			if !s.Running {
				st = "dead   "
			}
			fmt.Fprintf(&b, "  %-32s loaded active %s %s\n", s.Name, st, s.Display)
		}
		return 0, b.String()
	case "docker":
		if len(d.containers) == 0 {
			return 127, "docker: command not found\n"
		}
		var b strings.Builder
		b.WriteString("CONTAINER ID   IMAGE                              STATUS                    NAMES\n")
		for _, c := range d.containers {
			fmt.Fprintf(&b, "%-14s %-34s %-25s %s\n", c.ContainerID, c.Image, c.Status, c.Name)
		}
		return 0, b.String()
	case "apt", "apt-get":
		if len(args) > 0 && (args[0] == "update") {
			return 0, "Hit:1 http://archive.ubuntu.com/ubuntu noble InRelease\nReading package lists... Done\n"
		}
		var b strings.Builder
		b.WriteString("Listing... Done\n")
		for _, u := range d.updates {
			fmt.Fprintf(&b, "%s/%s %s amd64 [upgradable from: %s]\n", u.Name, u.Source, u.Version, u.CurrentVersion)
		}
		return 0, b.String()
	case "get-hotfix":
		return 0, "Source        Description      HotFixID      InstalledOn\n------        -----------      --------      -----------\n" +
			d.Hostname + "  Security Update  KB5046617     12.11.2024 00:00:00\n" + d.Hostname + "  Update           KB5044033     08.10.2024 00:00:00\n"
	case "journalctl":
		return 0, time.Now().In(berlin).Add(-2*time.Minute).Format("Jan 02 15:04:05") + " " + d.Hostname + " systemd[1]: Started roster-agent.service - Roster Agent.\n"
	case "ping", "test-netconnection", "tnc":
		host := "8.8.8.8"
		if len(args) > 0 {
			host = args[len(args)-1]
		}
		return 0, fmt.Sprintf("PING %s: 4 Pakete gesendet, 4 empfangen, 0%% Verlust, Zeit min/avg/max = 8.1/9.4/11.2 ms\n", host)
	case "ls", "dir", "get-childitem", "gci":
		p := sh.cwd
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			p = sh.resolve(args[0])
		}
		var b strings.Builder
		for _, e := range fakeDir(d, p) {
			if win {
				kind := "     "
				if e.Dir {
					kind = "<DIR>"
				}
				fmt.Fprintf(&b, "%s    %s          %s\n", time.Unix(e.Modified, 0).In(berlin).Format("02.01.2006  15:04"), kind, e.Name)
			} else {
				fmt.Fprintf(&b, "%s\n", e.Name)
			}
		}
		return 0, b.String()
	case "cat", "type", "get-content":
		if len(args) > 0 && strings.Contains(args[0], "os-release") {
			return 0, fmt.Sprintf("PRETTY_NAME=\"%s\"\nID=%s\nVERSION_ID=\"%s\"\nVERSION_CODENAME=%s\n", osPretty(d), d.OS, d.OSVersion, d.Codename)
		}
		if len(args) > 0 && strings.Contains(args[0], "hostname") {
			return 0, d.Hostname + "\n"
		}
		return 1, "cat: " + strings.Join(args, " ") + ": Datei ist in der Demo nicht lesbar\n"
	case "exit", "logout", "clear", "cls":
		return 0, ""
	case "sudo":
		if len(args) > 0 {
			d.mu.Unlock()
			code, out := sh.exec(strings.Join(args, " "))
			d.mu.Lock()
			return code, out
		}
		return 0, ""
	case "true", "set", "export", "$erroractionpreference":
		return 0, ""
	}
	if strings.HasPrefix(cmd, "$") { // PowerShell-Zuweisung
		return 0, ""
	}
	if win && sh.kind == "cmd" {
		return 1, fmt.Sprintf("Der Befehl \"%s\" ist entweder falsch geschrieben oder\nkonnte nicht gefunden werden. (Demo: simuliertes Gerät, „help“ zeigt die Befehle.)\n", f[0])
	}
	if win {
		return 1, fmt.Sprintf("%s : Die Benennung \"%s\" wurde nicht erkannt. (Demo: simuliertes Gerät, „help“ zeigt die Befehle.)\n", f[0], f[0])
	}
	return 127, fmt.Sprintf("%s: command not found (Demo: simuliertes Gerät, „help“ zeigt die Befehle)\n", f[0])
}

func (sh *shell) resolve(p string) string {
	if sh.d.Platform == "windows" {
		if len(p) >= 2 && p[1] == ':' {
			return strings.TrimRight(p, `\`)
		}
		if p == ".." {
			if i := strings.LastIndex(sh.cwd, `\`); i > 2 {
				return sh.cwd[:i]
			}
			return sh.cwd[:2] + `\`
		}
		return strings.TrimRight(sh.cwd, `\`) + `\` + p
	}
	if strings.HasPrefix(p, "~") {
		p = "/root" + p[1:]
	}
	if !strings.HasPrefix(p, "/") {
		p = path.Join(sh.cwd, p)
	}
	return path.Clean(p)
}

func (sh *shell) cd(p string) { sh.cwd = sh.resolve(p) }

// runScript „führt“ ein Skript zeilenweise in der Fake-Shell aus.
func runScript(d *device, kind, script string) (int, string) {
	sh := newShell(d, map[string]string{"powershell": "powershell", "shell": "shell", "cmd": "cmd"}[kind])
	var out strings.Builder
	code := 0
	for _, line := range strings.Split(strings.ReplaceAll(script, "\r", ""), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#!") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(t), "exit ") {
			fmt.Sscanf(t[5:], "%d", &code)
			break
		}
		c, o := sh.exec(t)
		out.WriteString(o)
		if c != 0 {
			code = c
		}
	}
	if out.Len() == 0 {
		out.WriteString("(Demo: Skript simuliert ausgeführt – keine Ausgabe)\n")
	}
	return code, strings.TrimRight(out.String(), "\n")
}

// --- Terminal über die Agent-WebSocket ---

func (d *device) terminal(ctx context.Context, wr shared.WaitResponse) {
	d.mu.Lock()
	tok := d.token
	d.mu.Unlock()
	conn, err := d.sim.client.DialTerminal(ctx, tok, wr.Session)
	if err != nil {
		d.log.Warn("terminal-ws fehlgeschlagen", "err", err)
		return
	}
	defer conn.CloseNow()
	sh := newShell(d, wr.Shell)
	write := func(s string) error {
		return conn.Write(ctx, websocket.MessageBinary, []byte(strings.ReplaceAll(s, "\n", "\r\n")))
	}
	_ = conn.Write(ctx, websocket.MessageBinary, []byte(sh.banner()+sh.prompt()))
	var line []rune
	idle := time.NewTimer(15 * time.Minute)
	defer idle.Stop()
	go func() { <-idle.C; conn.CloseNow() }()
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		idle.Reset(15 * time.Minute)
		if typ != websocket.MessageBinary {
			continue // resize u. Ä.
		}
		for _, r := range string(data) {
			switch r {
			case '\r', '\n':
				_ = write("\n")
				cmd := strings.TrimSpace(string(line))
				line = line[:0]
				lc := strings.ToLower(cmd)
				if lc == "exit" || lc == "logout" {
					msg, _ := json.Marshal(shared.TermControl{Type: "exit", Code: 0})
					_ = conn.Write(ctx, websocket.MessageText, msg)
					conn.Close(websocket.StatusNormalClosure, "exit")
					return
				}
				if lc == "clear" || lc == "cls" {
					_ = write("\x1b[2J\x1b[H")
				} else if _, out := sh.exec(cmd); out != "" {
					_ = write(out)
				}
				_ = write(sh.prompt())
			case 0x7f, 0x08:
				if len(line) > 0 {
					line = line[:len(line)-1]
					_ = write("\b \b")
				}
			case 0x03: // Strg+C
				line = line[:0]
				_ = write("^C\n" + sh.prompt())
			case 0x04: // Strg+D
				if len(line) == 0 {
					msg, _ := json.Marshal(shared.TermControl{Type: "exit", Code: 0})
					_ = conn.Write(ctx, websocket.MessageText, msg)
					conn.Close(websocket.StatusNormalClosure, "exit")
					return
				}
			case 0x1b:
				// Escape-Sequenzen (Pfeiltasten) ignorieren – die Folgezeichen landen sonst im Puffer.
			default:
				if r >= 0x20 && len(line) < 500 {
					line = append(line, r)
					_ = write(string(r))
				}
			}
		}
	}
}

// --- Dateibrowser ---

func fakeDir(d *device, p string) []collect.FileEntry {
	old := time.Now().Add(-90 * 24 * time.Hour).Unix()
	recent := time.Now().Add(-26 * time.Hour).Unix()
	dir := func(names ...string) []collect.FileEntry {
		out := []collect.FileEntry{}
		for _, n := range names {
			isDir := !strings.Contains(n, ".")
			e := collect.FileEntry{Name: n, Dir: isDir, Modified: old}
			if !isDir {
				e.Size = int64(1200 + len(n)*3301)
				e.Modified = recent
			}
			out = append(out, e)
		}
		return out
	}
	if d.Platform == "windows" {
		user := "Administrator"
		if len(d.Users) > 0 {
			user = d.Users[0][strings.LastIndex(d.Users[0], `\`)+1:]
		}
		switch strings.ToLower(strings.TrimRight(p, `\`)) {
		case "c:":
			return dir("PerfLogs", "Program Files", "Program Files (x86)", "ProgramData", "Users", "Windows")
		case `c:\users`:
			return dir("Default", "Public", user)
		case `c:\users\` + strings.ToLower(user):
			return dir("Desktop", "Documents", "Downloads", "Pictures")
		case `c:\users\` + strings.ToLower(user) + `\documents`:
			return dir("Angebote", "Angebot_2024-117.docx", "Kalkulation Q4.xlsx", "Notizen.txt")
		case `c:\program files`:
			return dir("Common Files", "Google", "Microsoft Office", "Mozilla Firefox", "Roster", "Windows Defender")
		case `c:\windows`:
			return dir("System32", "Temp", "explorer.exe", "notepad.exe", "WindowsUpdate.log")
		case "d:":
			return dir("Archiv", "Buchhaltung", "Projekte", "Scans")
		}
		return nil
	}
	switch path.Clean(p) {
	case "/":
		return dir("bin", "boot", "etc", "home", "opt", "root", "srv", "tmp", "usr", "var")
	case "/etc":
		return dir("cron.d", "nginx", "ssh", "systemd", "fstab.conf", "hostname.conf", "hosts.conf", "os-release.conf")
	case "/home":
		return dir("deploy")
	case "/root":
		return dir("scripts", "backup.sh", "notes.txt")
	case "/var":
		return dir("backups", "cache", "lib", "log", "www")
	case "/var/log":
		return dir("apt", "journal", "nginx", "auth.log", "syslog", "dpkg.log")
	case "/srv":
		return dir("shop", "docker-compose.yml")
	}
	return nil
}

func browseJSON(d *device, p string) string {
	var l collect.FileListing
	if p == "" {
		roots := []string{"/"}
		if d.Platform == "windows" {
			roots = nil
			for _, dk := range d.Disks {
				roots = append(roots, dk.Name+`\`)
			}
		}
		for _, r := range roots {
			l.Entries = append(l.Entries, collect.FileEntry{Name: r, Path: r, Dir: true})
		}
		b, _ := json.Marshal(l)
		return string(b)
	}
	sep := "/"
	if d.Platform == "windows" {
		sep = `\`
	}
	l.Path = p
	if i := strings.LastIndex(strings.TrimRight(p, sep), sep); i >= 0 && strings.TrimRight(p, sep) != "" {
		l.Parent = p[:i+1]
		if d.Platform != "windows" && l.Parent != "/" {
			l.Parent = strings.TrimRight(l.Parent, "/")
		}
	}
	if l.Parent == p {
		l.Parent = ""
	}
	entries := fakeDir(d, p)
	for i := range entries {
		entries[i].Path = strings.TrimRight(p, sep) + sep + entries[i].Name
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Dir && !entries[j].Dir })
	l.Entries = entries
	if entries == nil {
		l.Entries = []collect.FileEntry{}
	}
	b, _ := json.Marshal(l)
	return string(b)
}

// files bedient eine Datei-Sitzung (Dateien-Tab, Viewer): Auflisten und Herunterladen
// mit Platzhalter-Inhalt; Schreiben, Anlegen und Löschen lehnt die Demo ab.
func (d *device) files(ctx context.Context, wr shared.WaitResponse) {
	d.mu.Lock()
	tok := d.token
	d.mu.Unlock()
	conn, err := d.sim.client.DialFiles(ctx, tok, wr.Session)
	if err != nil {
		d.log.Warn("datei-ws fehlgeschlagen", "err", err)
		return
	}
	defer conn.CloseNow()
	reply := func(r shared.FileResp) error {
		b, _ := json.Marshal(r)
		return conn.Write(ctx, websocket.MessageText, b)
	}
	for {
		rctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
		typ, data, err := conn.Read(rctx)
		cancel()
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		var req shared.FileReq
		if json.Unmarshal(data, &req) != nil {
			return
		}
		switch req.Op {
		case "hello", "begin", "end":
			err = reply(shared.FileResp{OK: true})
		case "list":
			err = reply(shared.FileResp{OK: true, Listing: json.RawMessage(browseJSON(d, req.Path))})
		case "stat":
			r := shared.FileResp{OK: true}
			if e, ok := fakeEntry(d, req.Path); ok {
				r.Exists, r.Dir, r.Size = true, e.Dir, e.Size
			}
			err = reply(r)
		case "get":
			body := []byte(fmt.Sprintf("Roster-Demo – simulierte Datei\r\nGerät: %s\r\nPfad: %s\r\n\r\nAuf einem echten Gerät steht hier der Dateiinhalt.\r\n", d.Hostname, req.Path))
			if err = reply(shared.FileResp{OK: true, Size: int64(len(body))}); err == nil {
				if req.Offset < int64(len(body)) {
					err = conn.Write(ctx, websocket.MessageBinary, body[req.Offset:])
				}
				if err == nil {
					err = reply(shared.FileResp{OK: true, EOF: true})
				}
			}
		default: // put, mkdir, delete, walk
			err = reply(shared.FileResp{Error: "In der Demo nicht verfügbar (simuliertes Gerät)"})
		}
		if err != nil {
			return
		}
	}
}

// fakeEntry sucht einen Pfad in der erfundenen Verzeichnisstruktur.
func fakeEntry(d *device, p string) (collect.FileEntry, bool) {
	sep := "/"
	if d.Platform == "windows" {
		sep = `\`
	}
	p = strings.TrimRight(p, sep)
	i := strings.LastIndex(p, sep)
	if i < 0 {
		return collect.FileEntry{Dir: true}, len(fakeDir(d, p)) > 0
	}
	parent, name := p[:i], p[i+1:]
	if parent == "" {
		parent = "/"
	}
	for _, e := range fakeDir(d, parent) {
		if strings.EqualFold(e.Name, name) {
			return e, true
		}
	}
	return collect.FileEntry{}, false
}
