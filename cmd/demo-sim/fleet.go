package main

import (
	"github.com/boonkerz/roster/internal/shared"
)

// Die erfundene Gerätelandschaft der Demo: drei Kunden mit Standorten, eine bunte
// Mischung aus Windows, Linux, macOS, Proxmox und OPNsense. Alle Namen, Adressen und
// Seriennummern sind ausgedacht (IP-Adressen aus Dokumentations- bzw. privaten Netzen).

const gib = 1 << 30

// spec beschreibt ein simuliertes Gerät (unveränderliche Stammdaten + Grundlast).
type spec struct {
	Key       string // stabiler Schlüssel im State
	Hostname  string
	Client    string // Kunde
	Site      string // Standort
	Tags      []string
	OS        string // wie gopsutil Platform: „Microsoft Windows 11 Pro“, „ubuntu“, „darwin“ …
	OSVersion string
	Platform  string // windows | linux | darwin | freebsd
	OSBuild   string
	Codename  string
	Edition   string
	Kernel    string
	Vendor    string
	Model     string
	Serial    string
	CPU       string
	Cores     int
	Threads   int
	MemGiB    int
	Disks     []shared.Disk
	Phys      []shared.PhysicalDisk
	IP        string
	MAC       string
	PublicIP  string
	Users     []string
	Software  []shared.SoftwarePackage
	Services  []svc
	Procs     []proc
	Ports     []shared.ListenPort
	Updates   []shared.UpdateItem
	DC        *shared.DCInfo // Active-Directory-Domänencontroller
	Apps      []shared.AppUpdate
	Docker    []shared.DockerContainer
	Images    []shared.DockerImage
	Proxmox   *shared.ProxmoxInfo
	Temps     bool // hat Sensoren (physische Hardware)
	Printers  []shared.Printer

	BaseCPU, BaseMem float64 // Grundlast in %
	Offline          bool    // meldet sich nach dem ersten Checkin nicht mehr (z. B. Laptop im Urlaub)
	Notes            string
}

type svc struct {
	Name, Display string
	Running       bool
}

type proc struct {
	Name, User string
	MemMB      uint64
}

func pkgs(list ...string) []shared.SoftwarePackage {
	out := make([]shared.SoftwarePackage, 0, len(list)/3)
	for i := 0; i+2 < len(list); i += 3 {
		out = append(out, shared.SoftwarePackage{Name: list[i], Version: list[i+1], Publisher: list[i+2]})
	}
	return out
}

func disk(name, fs string, sizeGiB, usedPct float64) shared.Disk {
	size := uint64(sizeGiB * gib)
	return shared.Disk{Name: name, FSType: fs, SizeBytes: size, UsedPercent: usedPct, FreeBytes: uint64(float64(size) * (100 - usedPct) / 100)}
}

func port(proto string, p int, process string) shared.ListenPort {
	return shared.ListenPort{Proto: proto, Address: "0.0.0.0", Port: p, Process: process, Public: true}
}

func localPort(p int, process string) shared.ListenPort {
	return shared.ListenPort{Proto: "tcp", Address: "127.0.0.1", Port: p, Process: process}
}

var winOffice = pkgs(
	"Microsoft 365 Apps for business - de-de", "16.0.18129.20158", "Microsoft Corporation",
	"Google Chrome", "131.0.6778.140", "Google LLC",
	"Mozilla Firefox (x64 de)", "133.0.3", "Mozilla",
	"7-Zip 24.08 (x64)", "24.08", "Igor Pavlov",
	"Adobe Acrobat Reader (64-bit)", "24.005.20320", "Adobe",
	"Microsoft Teams", "24335.206.3315.4908", "Microsoft Corporation",
	"Microsoft Edge", "131.0.2903.99", "Microsoft Corporation",
	"Notepad++ (64-bit x64)", "8.7.4", "Notepad++ Team",
	"Microsoft Visual C++ 2015-2022 Redistributable (x64)", "14.42.34433.0", "Microsoft Corporation",
	"Roster Agent", version, "Roster",
)

var winServer = pkgs(
	"Microsoft Edge", "131.0.2903.99", "Microsoft Corporation",
	"7-Zip 24.08 (x64)", "24.08", "Igor Pavlov",
	"Veeam Agent for Microsoft Windows", "6.2.0.121", "Veeam Software Group GmbH",
	"Microsoft Visual C++ 2015-2022 Redistributable (x64)", "14.42.34433.0", "Microsoft Corporation",
	"Windows Admin Center", "2.4.2311.24", "Microsoft Corporation",
	"Roster Agent", version, "Roster",
)

var winServices = []svc{
	{"wuauserv", "Windows Update", true}, {"WinDefend", "Microsoft Defender Antivirus Service", true},
	{"Spooler", "Druckwarteschlange", true}, {"LanmanServer", "Server", true}, {"LanmanWorkstation", "Arbeitsstationsdienst", true},
	{"EventLog", "Windows-Ereignisprotokoll", true}, {"W32Time", "Windows-Zeitgeber", true}, {"TermService", "Remotedesktopdienste", true},
	{"BITS", "Intelligenter Hintergrundübertragungsdienst", false}, {"RosterAgent", "Roster Agent", true},
}

var winProcs = []proc{
	{"System", "SYSTEM", 2}, {"svchost.exe", "SYSTEM", 64}, {"lsass.exe", "SYSTEM", 38}, {"explorer.exe", "", 145},
	{"MsMpEng.exe", "SYSTEM", 310}, {"roster-agent.exe", "SYSTEM", 42}, {"chrome.exe", "", 520}, {"OUTLOOK.EXE", "", 410},
	{"Teams.exe", "", 380}, {"WINWORD.EXE", "", 220},
}

var linuxServices = []svc{
	{"ssh.service", "OpenBSD Secure Shell server", true}, {"cron.service", "Regular background program processing daemon", true},
	{"systemd-journald.service", "Journal Service", true}, {"systemd-timesyncd.service", "Network Time Synchronization", true},
	{"unattended-upgrades.service", "Unattended Upgrades Shutdown", true}, {"roster-agent.service", "Roster Agent", true},
	{"rsyslog.service", "System Logging Service", true},
}

var linuxProcs = []proc{
	{"systemd", "root", 12}, {"sshd", "root", 8}, {"cron", "root", 3}, {"systemd-journald", "root", 24},
	{"roster-agent", "root", 38}, {"rsyslogd", "syslog", 6},
}

func withSvc(base []svc, extra ...svc) []svc { return append(append([]svc{}, base...), extra...) }
func withProc(base []proc, extra ...proc) []proc {
	return append(append([]proc{}, base...), extra...)
}

func winUpdates(n int) []shared.UpdateItem {
	all := []shared.UpdateItem{
		{Name: "2024-12 Kumulatives Update für Windows 11 Version 23H2 für x64-basierte Systeme (KB5048685)", Severity: "Critical", Security: true, Source: "Security Updates"},
		{Name: "2024-12 Kumulatives Update für .NET Framework 3.5 und 4.8.1 (KB5048167)", Severity: "Important", Security: true, Source: "Security Updates"},
		{Name: "Windows-Tool zum Entfernen bösartiger Software x64 - v5.130 (KB890830)", Source: "Update Rollups"},
		{Name: "Security Intelligence-Update für Microsoft Defender Antivirus - KB2267602 (Version 1.421.1250.0)", Kind: "definition", Source: "Definition Updates"},
		{Name: "Intel Corporation - Display - 31.0.101.5590", Kind: "driver", Source: "Drivers"},
		{Name: "2024-11 Update für Windows 11 Version 23H2 (KB5046732)", Source: "Updates"},
	}
	if n > len(all) {
		n = len(all)
	}
	return all[:n]
}

func aptUpdates(security bool, names ...string) []shared.UpdateItem {
	out := []shared.UpdateItem{}
	for i := 0; i+2 < len(names); i += 3 {
		out = append(out, shared.UpdateItem{Name: names[i], CurrentVersion: names[i+1], Version: names[i+2], Security: security, Source: "noble-security"})
	}
	return out
}

var fleet = []spec{
	{
		Key: "hh-dc01", Hostname: "HH-DC01", Client: "Müller Maschinenbau GmbH", Site: "Zentrale Hamburg", Tags: []string{"Server", "Kritisch"},
		OS: "Microsoft Windows Server 2022 Standard", OSVersion: "10.0.20348.2966 Build 20348.2966", Platform: "windows",
		OSBuild: "21H2 (20348.2966)", Codename: "21H2", Edition: "ServerStandard",
		Vendor: "Microsoft Corporation", Model: "Virtual Machine", Serial: "8213-4410-9921-1157-2210-4415-87",
		CPU: "Intel(R) Xeon(R) Silver 4314 CPU @ 2.40GHz", Cores: 4, Threads: 4, MemGiB: 8,
		Disks: []shared.Disk{disk("C:", "NTFS", 127, 48)}, IP: "10.10.0.10", MAC: "00:15:5d:0a:00:10", PublicIP: "198.51.100.24",
		Software: append(pkgs("Active Directory Domain Services", "10.0.20348", "Microsoft Corporation", "DNS Server", "10.0.20348", "Microsoft Corporation"), winServer...),
		Services: withSvc(winServices, svc{"NTDS", "Active Directory-Domänendienste", true}, svc{"DNS", "DNS-Server", true}, svc{"Netlogon", "Anmeldedienst", true}, svc{"DFSR", "DFS-Replikation", true}),
		Procs:    withProc(winProcs[:6], proc{"ntds.exe", "SYSTEM", 420}, proc{"dns.exe", "SYSTEM", 95}),
		Ports:    []shared.ListenPort{port("tcp", 53, "dns.exe"), port("tcp", 88, "lsass.exe"), port("tcp", 389, "lsass.exe"), port("tcp", 445, "System"), port("tcp", 3389, "svchost.exe")},
		Updates:  winUpdates(2), BaseCPU: 9, BaseMem: 58,
		DC: &shared.DCInfo{Kind: "windows", Domain: "mueller.local", Forest: "mueller.local", Site: "Hamburg", GlobalCatalog: true,
			Roles: []string{"SchemaMaster", "DomainNamingMaster", "PDCEmulator", "RIDMaster", "InfrastructureMaster"}},
	},
	{
		Key: "hh-fs01", Hostname: "HH-FS01", Client: "Müller Maschinenbau GmbH", Site: "Zentrale Hamburg", Tags: []string{"Server"},
		OS: "Microsoft Windows Server 2019 Standard", OSVersion: "10.0.17763.6659 Build 17763.6659", Platform: "windows",
		OSBuild: "1809 (17763.6659)", Codename: "1809", Edition: "ServerStandard",
		Vendor: "Dell Inc.", Model: "PowerEdge T350", Serial: "7XK2LM3",
		CPU: "Intel(R) Xeon(R) E-2336 CPU @ 2.90GHz", Cores: 6, Threads: 12, MemGiB: 32,
		Disks: []shared.Disk{disk("C:", "NTFS", 240, 52), disk("D:", "NTFS", 3726, 91.4)},
		Phys:  []shared.PhysicalDisk{{Model: "DELL BOSS-S1 240GB", SizeBytes: 240 * gib}, {Model: "PERC H355 Virtual Disk", SizeBytes: 3726 * gib}},
		IP:    "10.10.0.20", MAC: "b0:7b:25:4a:11:20", PublicIP: "198.51.100.24", Temps: true,
		Software: append(pkgs("Veeam Backup & Replication", "12.2.0.334", "Veeam Software Group GmbH"), winServer...),
		Services: withSvc(winServices, svc{"DFSR", "DFS-Replikation", true}, svc{"VeeamBackupSvc", "Veeam Backup Service", true}),
		Procs:    withProc(winProcs[:6], proc{"Veeam.Backup.Service.exe", "SYSTEM", 640}),
		Ports:    []shared.ListenPort{port("tcp", 445, "System"), port("tcp", 3389, "svchost.exe"), port("tcp", 9392, "Veeam.Backup.Service.exe")},
		Updates:  winUpdates(4), BaseCPU: 14, BaseMem: 41,
		Printers: []shared.Printer{{Name: "HP LaserJet M507 (Buchhaltung)", Driver: "HP Universal Printing PCL 6", Port: "IP_10.10.0.71"}},
		Notes:    "Freigaben: Projekte, Buchhaltung, Scans. D: wird knapp – Archiv 2019–2021 auf NAS verschieben.",
	},
	{
		Key: "hh-ws014", Hostname: "HH-WS-014", Client: "Müller Maschinenbau GmbH", Site: "Zentrale Hamburg", Tags: []string{"Arbeitsplatz"},
		OS: "Microsoft Windows 11 Pro", OSVersion: "10.0.22631.4602 Build 22631.4602", Platform: "windows",
		OSBuild: "23H2 (22631.4602)", Codename: "23H2", Edition: "Professional",
		Vendor: "Dell Inc.", Model: "Latitude 5440", Serial: "4HQ8RT3",
		CPU: "13th Gen Intel(R) Core(TM) i5-1345U", Cores: 10, Threads: 12, MemGiB: 16,
		Disks: []shared.Disk{disk("C:", "NTFS", 476, 63)}, Phys: []shared.PhysicalDisk{{Model: "KIOXIA KBG50ZNV512G", SizeBytes: 512 * 1e9}},
		IP: "10.10.1.114", MAC: "9c:2d:cd:41:0e:14", PublicIP: "198.51.100.24", Users: []string{"MUELLER\\a.schmidt"}, Temps: true,
		Software: winOffice, Services: winServices, Procs: winProcs,
		Ports:   []shared.ListenPort{port("tcp", 445, "System"), localPort(5939, "TeamViewer_Service.exe")},
		Updates: winUpdates(6),
		Apps: []shared.AppUpdate{
			{Manager: "winget", ID: "Google.Chrome", Name: "Google Chrome", Version: "131.0.6778.140", Available: "131.0.6778.205"},
			{Manager: "winget", ID: "Notepad++.Notepad++", Name: "Notepad++", Version: "8.7.4", Available: "8.7.5"},
		},
		BaseCPU: 18, BaseMem: 67,
	},
	{
		Key: "hh-ws022", Hostname: "HH-WS-022", Client: "Müller Maschinenbau GmbH", Site: "Zentrale Hamburg", Tags: []string{"Arbeitsplatz", "CAD"},
		OS: "Microsoft Windows 11 Pro", OSVersion: "10.0.26100.2605 Build 26100.2605", Platform: "windows",
		OSBuild: "24H2 (26100.2605)", Codename: "24H2", Edition: "Professional",
		Vendor: "Lenovo", Model: "ThinkStation P360", Serial: "S1H09KQ2",
		CPU: "12th Gen Intel(R) Core(TM) i7-12700", Cores: 12, Threads: 20, MemGiB: 64,
		Disks: []shared.Disk{disk("C:", "NTFS", 953, 44)}, Phys: []shared.PhysicalDisk{{Model: "Samsung SSD 980 PRO 1TB", SizeBytes: 1000 * 1e9}},
		IP: "10.10.1.122", MAC: "e8:80:88:3c:22:22", PublicIP: "198.51.100.24", Users: []string{"MUELLER\\j.becker"}, Temps: true,
		Software: append(pkgs("Autodesk Inventor Professional 2025", "29.2.1", "Autodesk", "SOLIDWORKS 2024 SP5", "32.5.0", "Dassault Systemes"), winOffice...),
		Services: winServices, Procs: withProc(winProcs, proc{"Inventor.exe", "", 3800}),
		Ports:    []shared.ListenPort{port("tcp", 445, "System")}, Updates: winUpdates(1), BaseCPU: 31, BaseMem: 54,
	},
	{
		Key: "hl-ws003", Hostname: "HL-WS-003", Client: "Müller Maschinenbau GmbH", Site: "Werk Lübeck", Tags: []string{"Arbeitsplatz", "Werkstatt"},
		OS: "Microsoft Windows 10 Pro", OSVersion: "10.0.19045.5247 Build 19045.5247", Platform: "windows",
		OSBuild: "22H2 (19045.5247)", Codename: "22H2", Edition: "Professional",
		Vendor: "HP", Model: "EliteDesk 800 G4 SFF", Serial: "CZC8417XQ1",
		CPU: "Intel(R) Core(TM) i5-8500 CPU @ 3.00GHz", Cores: 6, Threads: 6, MemGiB: 8,
		Disks: []shared.Disk{disk("C:", "NTFS", 237, 71)}, IP: "10.20.1.3", MAC: "ec:8e:b5:70:03:03", PublicIP: "203.0.113.77",
		Users: []string{"MUELLER\\werkstatt"}, Temps: true, Software: winOffice, Services: winServices, Procs: winProcs,
		Updates: winUpdates(3), BaseCPU: 12, BaseMem: 78,
		Notes:   "Windows 10 – Support endet 14.10.2025. Austausch gegen neuen Rechner ist für Q1 geplant.",
	},
	{
		Key: "hl-nb007", Hostname: "HL-NB-007", Client: "Müller Maschinenbau GmbH", Site: "Werk Lübeck", Tags: []string{"Laptop"},
		OS: "Microsoft Windows 11 Pro", OSVersion: "10.0.22631.4460 Build 22631.4460", Platform: "windows",
		OSBuild: "23H2 (22631.4460)", Codename: "23H2", Edition: "Professional",
		Vendor: "LENOVO", Model: "ThinkPad T14 Gen 3", Serial: "PF3XK7Q9",
		CPU: "12th Gen Intel(R) Core(TM) i5-1245U", Cores: 10, Threads: 12, MemGiB: 16,
		Disks: []shared.Disk{disk("C:", "NTFS", 476, 58)}, IP: "10.20.1.57", MAC: "38:7c:76:20:07:07", PublicIP: "203.0.113.77",
		Software: winOffice, Services: winServices, Procs: winProcs, Updates: winUpdates(5), BaseCPU: 8, BaseMem: 49, Offline: true,
	},
	{
		Key: "praxis-empfang", Hostname: "EMPFANG-01", Client: "Praxis Dr. Schneider", Site: "Praxis", Tags: []string{"Arbeitsplatz"},
		OS: "Microsoft Windows 11 Pro", OSVersion: "10.0.22631.4602 Build 22631.4602", Platform: "windows",
		OSBuild: "23H2 (22631.4602)", Codename: "23H2", Edition: "Professional",
		Vendor: "Fujitsu", Model: "ESPRIMO G6012", Serial: "YM2C014417",
		CPU: "12th Gen Intel(R) Core(TM) i3-12100T", Cores: 4, Threads: 8, MemGiB: 16,
		Disks: []shared.Disk{disk("C:", "NTFS", 476, 39)}, IP: "192.168.40.21", MAC: "4c:52:62:1a:40:21", PublicIP: "192.0.2.150",
		Users: []string{"PRAXIS\\empfang"}, Temps: true,
		Software: append(pkgs("TurboMed", "24.4.1", "CompuGroup Medical", "Kartenterminal-Treiber ORGA 6141", "3.9.2", "Worldline"), winOffice...),
		Services: winServices, Procs: winProcs, Updates: winUpdates(0), BaseCPU: 7, BaseMem: 44,
		Printers: []shared.Printer{{Name: "Brother HL-L5100DN", Driver: "Brother HL-L5100DN series", Port: "USB001", Default: true}},
	},
	{
		Key: "praxis-mac", Hostname: "MacBook-Dr-Schneider", Client: "Praxis Dr. Schneider", Site: "Praxis", Tags: []string{"Laptop"},
		OS: "darwin", OSVersion: "15.2", Platform: "darwin", OSBuild: "24C101", Kernel: "24.2.0",
		Vendor: "Apple Inc.", Model: "MacBook Pro (14-inch, M3, 2023)", Serial: "C02FK3MQ1Q",
		CPU: "Apple M3", Cores: 8, Threads: 8, MemGiB: 16,
		Disks: []shared.Disk{disk("/", "apfs", 460, 57)}, IP: "192.168.40.35", MAC: "f4:d4:88:5c:40:35", PublicIP: "192.0.2.150",
		Users: []string{"dr.schneider"},
		Software: pkgs("Microsoft Word", "16.92", "Microsoft Corporation", "Google Chrome", "131.0.6778.140", "Google LLC",
			"Zoom", "6.3.1", "Zoom Video Communications", "1Password 8", "8.10.56", "AgileBits", "Roster Agent", version, "Roster"),
		Services: []svc{{"com.apple.screensharing", "Bildschirmfreigabe", false}, {"de.roster.agent", "Roster Agent", true}},
		Procs:    []proc{{"launchd", "root", 18}, {"WindowServer", "_windowserver", 410}, {"Google Chrome", "dr.schneider", 820}, {"Microsoft Word", "dr.schneider", 360}, {"roster-agent", "root", 32}},
		Updates:  []shared.UpdateItem{{Name: "macOS Sequoia 15.2.1", Version: "15.2.1", Security: true, Source: "softwareupdate"}},
		BaseCPU:  11, BaseMem: 72,
	},
	{
		Key: "web01", Hostname: "web01", Client: "Eigene IT", Site: "Rechenzentrum", Tags: []string{"Server", "Docker"},
		OS: "ubuntu", OSVersion: "24.04", Platform: "linux", Codename: "noble", Kernel: "6.8.0-50-generic",
		Vendor: "QEMU", Model: "Standard PC (Q35 + ICH9, 2009)", Serial: "",
		CPU: "AMD EPYC 7313P 16-Core Processor", Cores: 4, Threads: 4, MemGiB: 8,
		Disks: []shared.Disk{disk("/", "ext4", 78, 61), disk("/var/lib/docker", "ext4", 196, 47)}, IP: "10.0.50.11", MAC: "bc:24:11:3e:50:11", PublicIP: "198.51.100.80",
		Software: pkgs("docker-ce", "5:27.4.1-1~ubuntu.24.04~noble", "Docker", "nginx", "1.24.0-2ubuntu7.1", "Ubuntu", "openssh-server", "1:9.6p1-3ubuntu13.5", "Ubuntu",
			"openssl", "3.0.13-0ubuntu3.4", "Ubuntu", "curl", "8.5.0-2ubuntu10.5", "Ubuntu", "roster-agent", version, "Roster"),
		Services: withSvc(linuxServices, svc{"docker.service", "Docker Application Container Engine", true}, svc{"containerd.service", "containerd container runtime", true}),
		Procs:    withProc(linuxProcs, proc{"dockerd", "root", 92}, proc{"containerd", "root", 48}, proc{"nginx", "www-data", 22}, proc{"node", "1000", 310}, proc{"postgres", "999", 260}),
		Ports:    []shared.ListenPort{port("tcp", 22, "sshd"), port("tcp", 80, "docker-proxy"), port("tcp", 443, "docker-proxy"), localPort(5432, "docker-proxy")},
		Updates: aptUpdates(true, "openssl", "3.0.13-0ubuntu3.4", "3.0.13-0ubuntu3.5", "libssl3t64", "3.0.13-0ubuntu3.4", "3.0.13-0ubuntu3.5",
			"curl", "8.5.0-2ubuntu10.5", "8.5.0-2ubuntu10.6"),
		Docker: []shared.DockerContainer{
			{ContainerID: "3f1c2a9b8d10", Name: "proxy", Image: "nginx:1.27-alpine", State: "running", Status: "Up 12 days", Ports: "0.0.0.0:80->80/tcp, 0.0.0.0:443->443/tcp", Compose: "shop", Health: "healthy"},
			{ContainerID: "a81e44c0f2d7", Name: "shop-app", Image: "ghcr.io/example/shop:2.14.3", State: "running", Status: "Up 12 days (healthy)", Compose: "shop", Health: "healthy"},
			{ContainerID: "c2d9f7e1a344", Name: "shop-db", Image: "postgres:16", State: "running", Status: "Up 12 days", Ports: "127.0.0.1:5432->5432/tcp", Compose: "shop"},
			{ContainerID: "77ab0e3c9d21", Name: "redis", Image: "redis:7.4", State: "running", Status: "Up 12 days", Compose: "shop"},
			{ContainerID: "e04f1b6a2c88", Name: "backup-job", Image: "offen/docker-volume-backup:v2", State: "exited", Status: "Exited (1) 3 hours ago"},
		},
		Images: []shared.DockerImage{
			{Repository: "nginx", Tag: "1.27-alpine", ImageID: "91734281c0eb", Size: "48.4MB", Created: "3 weeks ago", Update: "available"},
			{Repository: "ghcr.io/example/shop", Tag: "2.14.3", ImageID: "5d0a7e2f13c9", Size: "312MB", Created: "2 weeks ago", Update: "current"},
			{Repository: "postgres", Tag: "16", ImageID: "b781f3a4ce50", Size: "435MB", Created: "5 weeks ago", Update: "available"},
			{Repository: "redis", Tag: "7.4", ImageID: "e6a1b3c9f702", Size: "117MB", Created: "6 weeks ago", Update: "current"},
			{Repository: "offen/docker-volume-backup", Tag: "v2", ImageID: "0c3d5e7f9a11", Size: "24.1MB", Created: "2 months ago", Update: "current"},
		},
		BaseCPU: 22, BaseMem: 63,
	},
	{
		Key: "db01", Hostname: "db01", Client: "Eigene IT", Site: "Rechenzentrum", Tags: []string{"Server", "Kritisch"},
		OS: "debian", OSVersion: "12.8", Platform: "linux", Codename: "bookworm", Kernel: "6.1.0-28-amd64",
		Vendor: "QEMU", Model: "Standard PC (Q35 + ICH9, 2009)",
		CPU: "AMD EPYC 7313P 16-Core Processor", Cores: 8, Threads: 8, MemGiB: 32,
		Disks: []shared.Disk{disk("/", "ext4", 30, 38), disk("/var/lib/postgresql", "xfs", 500, 72)}, IP: "10.0.50.12", MAC: "bc:24:11:3e:50:12", PublicIP: "198.51.100.80",
		Software: pkgs("postgresql-16", "16.6-1.pgdg120+1", "PostgreSQL Global Development Group", "pgbackrest", "2.54.0-1.pgdg120+1", "PostgreSQL Global Development Group",
			"openssh-server", "1:9.2p1-2+deb12u3", "Debian", "roster-agent", version, "Roster"),
		Services: withSvc(linuxServices, svc{"postgresql@16-main.service", "PostgreSQL Cluster 16-main", true}, svc{"pgbackrest.timer", "pgBackRest Backup", true}),
		Procs:    withProc(linuxProcs, proc{"postgres", "postgres", 9800}),
		Ports:    []shared.ListenPort{port("tcp", 22, "sshd"), port("tcp", 5432, "postgres")},
		Updates:  nil, BaseCPU: 27, BaseMem: 88,
	},
	{
		Key: "pve01", Hostname: "pve01", Client: "Eigene IT", Site: "Rechenzentrum", Tags: []string{"Server", "Proxmox"},
		OS: "debian", OSVersion: "12.8", Platform: "linux", Codename: "bookworm", Kernel: "6.8.12-5-pve",
		Vendor: "Supermicro", Model: "AS -1115HS-TNR", Serial: "S512283X4A27711",
		CPU: "AMD EPYC 7313P 16-Core Processor", Cores: 16, Threads: 32, MemGiB: 256,
		Disks: []shared.Disk{disk("/", "zfs", 220, 9), disk("/rpool/data", "zfs", 7130, 46)},
		Phys:  []shared.PhysicalDisk{{Model: "SAMSUNG MZQL23T8HCLS-00A07", SizeBytes: 3840 * 1e9}, {Model: "SAMSUNG MZQL23T8HCLS-00A07", SizeBytes: 3840 * 1e9}},
		IP:    "10.0.50.2", MAC: "3c:ec:ef:91:50:02", PublicIP: "198.51.100.80", Temps: true,
		Software: pkgs("proxmox-ve", "8.3.0", "Proxmox Server Solutions GmbH", "pve-manager", "8.3.2", "Proxmox Server Solutions GmbH",
			"zfsutils-linux", "2.2.6-pve1", "Proxmox Server Solutions GmbH", "roster-agent", version, "Roster"),
		Services: withSvc(linuxServices, svc{"pveproxy.service", "PVE API Proxy Server", true}, svc{"pvedaemon.service", "PVE API Daemon", true}, svc{"pve-cluster.service", "The Proxmox VE cluster filesystem", true}),
		Procs:    withProc(linuxProcs, proc{"kvm", "root", 8400}, proc{"kvm", "root", 33100}, proc{"pveproxy worker", "www-data", 140}),
		Ports:    []shared.ListenPort{port("tcp", 22, "sshd"), port("tcp", 8006, "pveproxy")},
		Updates: []shared.UpdateItem{{Name: "pve-manager", CurrentVersion: "8.3.2", Version: "8.3.3", Source: "pve-no-subscription"},
			{Name: "proxmox-kernel-6.8", CurrentVersion: "6.8.12-5", Version: "6.8.12-6", Source: "pve-no-subscription"}},
		Proxmox: &shared.ProxmoxInfo{Version: "8.3.2"}, BaseCPU: 19, BaseMem: 61,
	},
	{
		Key: "fw01", Hostname: "fw01.mueller.local", Client: "Müller Maschinenbau GmbH", Site: "Zentrale Hamburg", Tags: []string{"Netzwerk"},
		OS: "freebsd", OSVersion: "14.1-RELEASE-p6", Platform: "freebsd", Kernel: "14.1-RELEASE-p6",
		Vendor: "Deciso", Model: "DEC750", Serial: "D750A2310442",
		CPU: "AMD Ryzen Embedded V1500B", Cores: 4, Threads: 8, MemGiB: 8,
		Disks: []shared.Disk{disk("/", "zfs", 220, 6)}, IP: "10.10.0.1", MAC: "f4:90:ea:00:10:01", PublicIP: "198.51.100.24", Temps: true,
		Software: pkgs("opnsense", "24.7.11", "Deciso B.V.", "os-roster-agent", version, "Roster", "os-wireguard", "2.6", "Deciso B.V."),
		Services: []svc{{"unbound", "Unbound DNS", true}, {"dhcpd", "DHCPv4 Server", true}, {"openvpn", "OpenVPN", true}, {"rosteragent", "Roster Agent", true}},
		Procs:    []proc{{"unbound", "unbound", 64}, {"php-cgi", "root", 48}, {"openvpn", "root", 12}, {"roster-agent", "root", 30}},
		Ports:    []shared.ListenPort{port("udp", 1194, "openvpn"), port("udp", 51820, "wireguard"), port("tcp", 443, "lighttpd")},
		Updates:  []shared.UpdateItem{{Name: "opnsense", CurrentVersion: "24.7.11", Version: "24.7.12", Security: true, Source: "OPNsense"}},
		BaseCPU:  4, BaseMem: 28,
	},
}

// Gäste des Proxmox-Hosts pve01 (Backup-Stand wird zur Laufzeit relativ zu „jetzt“ gesetzt).
var pveGuests = []shared.ProxmoxGuest{
	{Node: "pve01", VMID: 101, Type: "qemu", Name: "web01", Status: "running", CPUs: 4, MaxMem: 8 * gib, MaxDisk: 280 * gib},
	{Node: "pve01", VMID: 102, Type: "qemu", Name: "db01", Status: "running", CPUs: 8, MaxMem: 32 * gib, MaxDisk: 530 * gib},
	{Node: "pve01", VMID: 103, Type: "qemu", Name: "HH-DC01", Status: "running", CPUs: 4, MaxMem: 8 * gib, MaxDisk: 127 * gib},
	{Node: "pve01", VMID: 110, Type: "lxc", Name: "monitoring", Status: "running", CPUs: 2, MaxMem: 4 * gib, MaxDisk: 32 * gib},
	{Node: "pve01", VMID: 111, Type: "lxc", Name: "mail-relay", Status: "running", CPUs: 1, MaxMem: 1 * gib, MaxDisk: 8 * gib},
	{Node: "pve01", VMID: 120, Type: "qemu", Name: "win11-test", Status: "stopped", CPUs: 4, MaxMem: 8 * gib, MaxDisk: 64 * gib},
	{Node: "pve01", VMID: 9000, Type: "qemu", Name: "debian12-template", Status: "stopped", Template: true, CPUs: 2, MaxMem: 2 * gib, MaxDisk: 10 * gib},
}
