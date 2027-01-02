// Package model definiert die Domänentypen des Servers.
package model

import (
	"time"

	"github.com/boonkerz/roster/internal/shared"
	"github.com/boonkerz/roster/internal/shared/mitre"
	"github.com/boonkerz/roster/internal/shared/pbs"
)

// Role legt die Berechtigungsstufe eines Benutzers fest.
type Role string

const (
	RoleAdmin  Role = "admin"      // volle Verwaltung
	RoleTech   Role = "technician" // Geräte bedienen, aber nicht verwalten
	RoleViewer Role = "viewer"     // nur lesen
)

// CanOperate meldet, ob die Rolle Geräte bedienen darf (Techniker oder Admin).
func (r Role) CanOperate() bool { return r == RoleAdmin || r == RoleTech }

// AuthSource gibt an, woher ein Benutzer authentifiziert wird.
type AuthSource string

const (
	AuthLocal AuthSource = "local"
	AuthLDAP  AuthSource = "ldap"
	AuthOIDC  AuthSource = "oidc"
)

// User ist ein Web-/Admin-Benutzer (lokal oder via LDAP).
type User struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	Email        string     `json:"email"`
	PasswordHash string     `json:"-"` // bei LDAP leer
	Role         Role       `json:"role"`
	CustomRoleID string     `json:"custom_role_id,omitempty"` // optionale Custom-Rolle (Rechte-Set)
	AuthSource   AuthSource `json:"auth_source"`
	Theme        string     `json:"theme"` // "light" | "dark" | "" (nicht gesetzt)
	CreatedAt    time.Time  `json:"created_at"`
	LastLogin    *time.Time `json:"last_login,omitempty"`
	// Zwei-Faktor (TOTP). TOTPSecret nie ins JSON.
	TOTPSecret  string `json:"-"`
	TOTPEnabled bool   `json:"totp_enabled"`
	// Require2FA ist berechnet (nicht persistiert): muss der Nutzer 2FA einrichten?
	Require2FA bool `json:"require_2fa"`
	// Permissions ist berechnet (nicht persistiert): effektive Rechte des Benutzers.
	Permissions []string `json:"permissions,omitempty"`
}

// CustomRole ist ein wiederverwendbares Rechte-Set (Seiten/Funktionen).
type CustomRole struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
	UserCount   int       `json:"user_count"` // Anzahl zugeordneter Benutzer (nur lesend)
}

// FailingCheck ist ein fehlschlagender Policy-Check in der Geräteliste.
type FailingCheck struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// Device ist ein inventarisiertes Gerät = genau ein Agent.
type Device struct {
	ID           string     `json:"id"`
	Hostname     string     `json:"hostname"`
	OS           string     `json:"os"`
	OSVersion    string     `json:"os_version"`
	Vendor       string     `json:"vendor"`
	Model        string     `json:"model"`
	Serial       string     `json:"serial"`
	CPUModel     string     `json:"cpu_model"`
	CPUCores     int        `json:"cpu_cores"`
	CPUSockets   int        `json:"cpu_sockets"`
	CPUThreads   int        `json:"cpu_threads"`
	MemoryBytes  uint64     `json:"memory_bytes"`
	AgentVersion string     `json:"agent_version"`
	PublicIP     string     `json:"public_ip,omitempty"`
	FirstSeen    time.Time  `json:"first_seen"`
	LastSeen     *time.Time `json:"last_seen,omitempty"`
	EnrolledAt   time.Time  `json:"enrolled_at"`
	Revoked      bool       `json:"revoked"`
	Managed      bool       `json:"managed"` // false = ohne Agent (z. B. aus Netzwerk-Scan)
	Status       string     `json:"status"`  // berechnet: online/offline/unmanaged (nicht persistiert)

	// Freitext-Notizen zum Gerät (Doku).
	Notes string `json:"notes"`

	// SoftwareAlerts überschreibt die Software-Änderungs-Benachrichtigung für dieses
	// Gerät: "" = wie Richtlinie/Standard, "on" = melden, "off" = nicht melden.
	SoftwareAlerts string `json:"software_alerts"`

	// Organisations-Zuordnung (Client -> Site). SiteID nil = nicht zugeordnet.
	SiteID     *string `json:"site_id,omitempty"`
	SiteName   string  `json:"site_name,omitempty"`
	ClientID   string  `json:"client_id,omitempty"`
	ClientName string  `json:"client_name,omitempty"`

	LoggedInUsers []string          `json:"logged_in_users,omitempty"`
	Interfaces    []Interface       `json:"interfaces,omitempty"`
	Groups        []Group           `json:"groups,omitempty"`
	Software      []SoftwarePackage `json:"software,omitempty"`
	Printers      []Printer         `json:"printers,omitempty"`

	// OS-Updates: UpdatesCount nil = noch nicht geprüft ("unbekannt").
	UpdatesCount     *int         `json:"updates_count,omitempty"`
	UpdatesCheckedAt *time.Time   `json:"updates_checked_at,omitempty"`
	AvailableUpdates []UpdateItem `json:"available_updates,omitempty"`
	// SecurityUpdatesCount zählt die ausstehenden Sicherheits-Updates (nil = ungeprüft).
	SecurityUpdatesCount *int `json:"security_updates_count,omitempty"`

	// Auto-Update-Status ("" unbekannt | enabled | security | download | notify | disabled),
	// Kernel (laufend/installiert) und OS-Details (Build/Codename/Edition) vom Agent.
	AutoUpdates     string `json:"auto_updates,omitempty"`
	KernelRunning   string `json:"kernel_running,omitempty"`
	KernelInstalled string `json:"kernel_installed,omitempty"`
	OSBuild         string `json:"os_build,omitempty"`
	OSCodename      string `json:"os_codename,omitempty"`
	OSEdition       string `json:"os_edition,omitempty"`
	// Rohe /etc/os-release-Felder, für die CVE-Ökosystem-Zuordnung von Ubuntu-/Debian-
	// Derivaten ohne eigene Namenstabelle (siehe shared.Inventory).
	OSID             string         `json:"os_id,omitempty"`
	OSIDLike         string         `json:"os_id_like,omitempty"`
	RebootPending    string         `json:"reboot_pending,omitempty"`     // "yes" | "no" | "" (unbekannt), vom Agent je Check-in
	AgentUpdateError string         `json:"agent_update_error,omitempty"` // letzter Fehler beim Selbst-Update
	AgentDisabled    []string       `json:"agent_disabled,omitempty"`     // lokal in der agent.yaml gesperrte Funktionen
	DomainController *shared.DCInfo `json:"domain_controller,omitempty"`  // AD-DC-Rolle (nil = kein DC)
	EnrollTokenID    string         `json:"-"`                            // nur beim Anlegen: verwendetes Enrollment-Token
	OSVersionID      string         `json:"os_version_id,omitempty"`
	OSBaseCodename   string         `json:"os_base_codename,omitempty"`
	Repos            []PackageRepo  `json:"repos,omitempty"`
	// Support-Ende des Betriebssystems (aus device_eol, kind=os): Status ok|soon|eol|unknown.
	EOLStatus string     `json:"eol_status,omitempty"`
	EOLDate   *time.Time `json:"eol_date,omitempty"`
	// Lebenszyklus (device_lifecycle): Inventarnummer und Garantieende; WarrantyStatus
	// berechnet die API (ok | soon | expired, leer = kein Datum).
	AssetTag       string     `json:"asset_tag,omitempty"`
	WarrantyEnd    *time.Time `json:"warranty_end,omitempty"`
	WarrantyStatus string     `json:"warranty_status,omitempty"`
	// FIMOpen zählt unbestätigte Datei-Änderungen (Datei-Integrität).
	FIMOpen int `json:"fim_open"`
	// IncidentsOpen zählt offene Sicherheitsvorfälle.
	IncidentsOpen int `json:"incidents_open"`
	// Compliance-Score (0–100, nil = nie geprüft) und Zeitpunkt der letzten Prüfung.
	ComplianceScore     *int       `json:"compliance_score,omitempty"`
	ComplianceCheckedAt *time.Time `json:"compliance_checked_at,omitempty"`

	// Policy-Check-Zusammenfassung (für Health-Badge in der Liste).
	ChecksTotal   int `json:"checks_total"`
	ChecksFailing int `json:"checks_failing"`
	// FailingChecks nennt die gerade fehlschlagenden Checks (Liste): damit lässt
	// sich die Geräteliste nach einem bestimmten Check filtern (z. B. „Neustart
	// ausstehend“) und die Treffer per Sammelaktion behandeln.
	FailingChecks []FailingCheck `json:"failing_checks,omitempty"`
	// GroupIDs sind die Tags des Geräts (statisch zugewiesen und per Smart-Regel) – nur in
	// der Geräteliste gesetzt, für den Tag-Filter.
	GroupIDs []string `json:"group_ids,omitempty"`

	// Task-Zusammenfassung (für Task-Badge in der Liste): Gesamt = Tasks mit
	// mindestens einem Lauf, Failing = letzter Lauf mit exit_code != 0.
	TasksTotal   int `json:"tasks_total"`
	TasksFailing int `json:"tasks_failing"`

	// Anzahl erkannter Schwachstellen (CVE/OSV) – für Badge in der Liste + Dashboard.
	VulnCount int `json:"vuln_count"`
	// Davon mit bekannter behobener Version (Fixed != "") – ohne das sagt VulnCount
	// allein nichts darüber aus, wie viele Treffer überhaupt lokal behebbar sind
	// (eine Distribution ohne Fix für eine Lücke ist kein Handlungspunkt).
	VulnFixableCount int `json:"vuln_fixable_count"`

	// Anzahl wirksamer Checks/Tasks laut zugewiesener Policy (für die Statusmeldung).
	AssignedChecks int `json:"assigned_checks"`
	AssignedTasks  int `json:"assigned_tasks"`

	// Zugewiesene Richtlinien (direkt, über Standort oder Kunde).
	Policies []DevicePolicy `json:"policies,omitempty"`
	// Offene Einträge der Geräte-Merkliste (To-dos).
	TodosOpen int `json:"todos_open,omitempty"`

	CheckResults []CheckResult `json:"check_results,omitempty"`
	TaskResults  []TaskResult  `json:"task_results,omitempty"`
	Commands     []Command     `json:"commands,omitempty"`
	ListenPorts  []ListenPort  `json:"listen_ports,omitempty"`

	Disks         []Disk         `json:"disks,omitempty"`
	PhysicalDisks []PhysicalDisk `json:"physical_disks,omitempty"`
	GPUs          []string       `json:"gpus,omitempty"`
	// Ab 0.49: Mainboard/Firmware/TPM/Speicherbänke, DNS-Server, Virenschutz.
	Hardware   *shared.HardwareInfo  `json:"hardware,omitempty"`
	DNSServers []string              `json:"dns_servers,omitempty"`
	Antivirus  *shared.AntivirusInfo `json:"antivirus,omitempty"`

	Containers []DockerContainer `json:"docker_containers,omitempty"`
	Images     []DockerImage     `json:"docker_images,omitempty"`
	ImageScans []DockerImageScan `json:"docker_image_scans,omitempty"`
	Databases  []DockerDatabase  `json:"docker_dbs,omitempty"`

	// Temperatursensoren (leer bei VMs / ohne auslesbare Sensoren).
	Temperatures []Temperature `json:"temperatures,omitempty"`
	Fans         []Fan         `json:"fans,omitempty"`

	// Proxmox VE: gesetzt, wenn der Agent auf einem PVE-Host läuft.
	ProxmoxVersion  string           `json:"proxmox_version,omitempty"`
	ProxmoxGuests   []ProxmoxGuest   `json:"proxmox_guests,omitempty"`
	ProxmoxStorages []ProxmoxStorage `json:"proxmox_storages,omitempty"`
}

// ProxmoxStorage ist ein backup-fähiger Speicher des PVE-Clusters (Zielauswahl im
// Backup-Formular). Gleiche JSON-Felder wie shared.ProxmoxStorage.
type ProxmoxStorage struct {
	Name   string `json:"name"`
	Node   string `json:"node"`
	Shared bool   `json:"shared,omitempty"`
}

// Temperature ist ein Temperatursensor eines Geräts (Momentaufnahme vom Checkin).
// Gleiche JSON-Felder wie shared.Temperature; die Bewertung (Status) machen Agent,
// Web-UI und Taskleisten-App anhand high/critical selbst.
type Temperature struct {
	Sensor   string  `json:"sensor"`
	Label    string  `json:"label"`
	Class    string  `json:"class"`
	Celsius  float64 `json:"celsius"`
	High     float64 `json:"high,omitempty"`
	Critical float64 `json:"critical,omitempty"`
}

// Fan ist ein Lüfter eines Geräts (gleiche JSON-Felder wie shared.Fan).
type Fan struct {
	Sensor  string `json:"sensor"`
	Label   string `json:"label"`
	RPM     int    `json:"rpm"`
	Min     int    `json:"min,omitempty"`
	Max     int    `json:"max,omitempty"`
	Percent *int   `json:"percent,omitempty"`
	Alarm   bool   `json:"alarm,omitempty"`
}

// ProxmoxGuest ist eine VM (qemu) oder ein Container (lxc) auf einem Proxmox-Host,
// samt Backup-Status (Momentaufnahme vom letzten Checkin).
type ProxmoxGuest struct {
	Node     string  `json:"node"`
	VMID     int     `json:"vmid"`
	Type     string  `json:"type"`
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Template bool    `json:"template,omitempty"`
	CPUs     float64 `json:"cpus,omitempty"`
	CPU      float64 `json:"cpu,omitempty"`
	Mem      int64   `json:"mem,omitempty"`
	MaxMem   int64   `json:"maxmem,omitempty"`
	MaxDisk  int64   `json:"maxdisk,omitempty"`
	Uptime   int64   `json:"uptime,omitempty"`

	BackupAt         *time.Time `json:"backup_at,omitempty"`
	BackupSize       int64      `json:"backup_size,omitempty"`
	BackupStorage    string     `json:"backup_storage,omitempty"`
	BackupCount      int        `json:"backup_count,omitempty"`
	BackupTaskStatus string     `json:"backup_task_status,omitempty"` // ok | failed | ""
	BackupTaskAt     *time.Time `json:"backup_task_at,omitempty"`
	BackupTaskMsg    string     `json:"backup_task_msg,omitempty"`
	BackupJob        *bool      `json:"backup_job,omitempty"` // in einem Backup-Job? nil = unbekannt
	// Änderungsmenge des letzten erfolgreichen Laufs (PBS-inkrementell), nil = unbekannt.
	BackupChangedBytes int64    `json:"backup_changed_bytes,omitempty"`
	BackupChangedPct   *float64 `json:"backup_changed_pct,omitempty"`

	// ReplicatedAt: jüngster Snapshot einer ZFS-Pull-Replikation (z. B. bashclub/miyagi-backup
	// via "zsync"-Property), die am Backup-Subsystem oben komplett vorbeiläuft.
	ReplicatedAt     *time.Time `json:"replicated_at,omitempty"`
	ReplicationLabel string     `json:"replication_label,omitempty"`
}

// DockerContainer ist ein Docker-Container eines Geräts (Momentaufnahme).
type DockerContainer struct {
	ContainerID string `json:"container_id"`
	Name        string `json:"name"`
	Image       string `json:"image"`
	State       string `json:"state"`
	Status      string `json:"status"`
	Ports       string `json:"ports,omitempty"`
	Compose     string `json:"compose,omitempty"`
	Created     string `json:"created,omitempty"`
	Health      string `json:"health,omitempty"`
}

// DockerImage ist ein lokal vorhandenes Docker-Image eines Geräts.
type DockerImage struct {
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	ImageID    string `json:"image_id"`
	Size       string `json:"size,omitempty"`
	Created    string `json:"created,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
	// Registry-Abgleich: current | available | unknown; leer = nie geprüft.
	Update        string `json:"update,omitempty"`
	UpdateError   string `json:"update_error,omitempty"`
	UpdateChecked string `json:"update_checked,omitempty"`
}

// DockerImageScan ist die gescannte Paketliste eines Container-Images inkl. OSV-Trefferzahlen.
type DockerImageScan struct {
	ImageID       string     `json:"image_id"`
	Image         string     `json:"image"`
	OS            string     `json:"os,omitempty"`
	OSVersion     string     `json:"os_version,omitempty"`
	OSName        string     `json:"os_name,omitempty"`
	Pkg           string     `json:"pkg,omitempty"`
	PackageCount  int        `json:"package_count"`
	Services      []string   `json:"services,omitempty"`
	Error         string     `json:"error,omitempty"`
	ScannedAt     time.Time  `json:"scanned_at"`
	VulnScannedAt *time.Time `json:"vuln_scanned_at,omitempty"`
	Vulns         int        `json:"vulns"`
	Critical      int        `json:"critical"`
	High          int        `json:"high"`
	Fixable       int        `json:"fixable"` // Treffer mit Korrektur im eigenen Release (neues Image hilft)
}

// ContainerVulnerability ist ein OSV-Treffer in einem Container-Image.
type ContainerVulnerability struct {
	DeviceID   string    `json:"device_id,omitempty"`
	Hostname   string    `json:"hostname,omitempty"`
	ImageID    string    `json:"image_id"`
	Image      string    `json:"image"`
	Package    string    `json:"package"`
	Version    string    `json:"version"`
	VulnID     string    `json:"vuln_id"`
	Severity   string    `json:"severity"`
	Summary    string    `json:"summary"`
	Fixed      string    `json:"fixed"`
	URL        string    `json:"url"`
	DetectedAt time.Time `json:"detected_at"`
}

// DockerDatabase ist eine Datenbank in einem DB-Container (Bestand des letzten Checkins).
type DockerDatabase struct {
	ContainerID string    `json:"container_id"`
	Container   string    `json:"container"`
	Engine      string    `json:"engine"`
	Name        string    `json:"name,omitempty"`
	Collections int       `json:"collections"`
	Error       string    `json:"error,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Disk ist ein Volume inkl. Belegung (für die Anzeige).
type Disk struct {
	Name        string  `json:"name"`
	SizeBytes   uint64  `json:"size_bytes"`
	FreeBytes   uint64  `json:"free_bytes"`
	UsedPercent float64 `json:"used_percent"`
	FSType      string  `json:"fs_type"`
	Encryption  string  `json:"encryption,omitempty"`
}

// PhysicalDisk ist ein physisches Laufwerk (Modell, Größe, ab 0.49 Typ und SMART).
type PhysicalDisk = shared.PhysicalDisk

// UpdateItem ist ein verfügbarer Patch/Update (für den Patches-Tab).
type UpdateItem struct {
	Name           string `json:"name"`
	Severity       string `json:"severity"`
	URL            string `json:"url,omitempty"`
	Approved       bool   `json:"approved"`
	Version        string `json:"version,omitempty"`
	CurrentVersion string `json:"current_version,omitempty"`
	Source         string `json:"source,omitempty"`
	Security       bool   `json:"security"`
	Kind           string `json:"kind,omitempty"`   // "" | driver | definition (Windows)
	Phased         bool   `json:"phased,omitempty"` // Ubuntu: per Phasing zurückgestellt
}

// PendingPatch ist eine Zeile der flottenweiten Patch-Übersicht (Gerät × Update).
type PendingPatch struct {
	DeviceID       string `json:"device_id"`
	Hostname       string `json:"hostname"`
	OS             string `json:"os"`
	SiteID         string `json:"site_id,omitempty"`
	SiteName       string `json:"site_name,omitempty"`
	ClientID       string `json:"client_id,omitempty"`
	ClientName     string `json:"client_name,omitempty"`
	Name           string `json:"name"`
	Severity       string `json:"severity"`
	URL            string `json:"url,omitempty"`
	Version        string `json:"version,omitempty"`
	CurrentVersion string `json:"current_version,omitempty"`
	Source         string `json:"source,omitempty"`
	Security       bool   `json:"security"`
	Kind           string `json:"kind,omitempty"`
	Phased         bool   `json:"phased,omitempty"`
	Approved       bool   `json:"approved"`
}

// DeviceEOL ist die Lebenszyklus-Bewertung eines Geräts (OS bzw. Proxmox VE).
type DeviceEOL struct {
	DeviceID    string     `json:"device_id"`
	Hostname    string     `json:"hostname,omitempty"`
	OS          string     `json:"os,omitempty"`
	OSVersion   string     `json:"os_version,omitempty"`
	ClientName  string     `json:"client_name,omitempty"`
	SiteName    string     `json:"site_name,omitempty"`
	Kind        string     `json:"kind"`    // os | proxmox
	Product     string     `json:"product"` // endoflife.date-Slug
	Cycle       string     `json:"cycle"`
	Label       string     `json:"label,omitempty"`
	EOLDate     *time.Time `json:"eol_date,omitempty"`
	SupportDate *time.Time `json:"support_date,omitempty"`
	Status      string     `json:"status"` // ok | soon | eol | unknown
	CheckedAt   time.Time  `json:"checked_at"`
}

// PackageRepo ist eine Paketquelle eines Geräts (flottenweit mit Gerätedaten).
type PackageRepo struct {
	DeviceID   string `json:"device_id,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
	ClientName string `json:"client_name,omitempty"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Type       string `json:"type"`
	Enabled    bool   `json:"enabled"`
	GPGCheck   bool   `json:"gpg_check"`
	Suite      string `json:"suite,omitempty"`
	ThirdParty bool   `json:"third_party"`
}

// PackageVersionCount ist eine Zeile der paketzentrierten Flottensicht.
type PackageVersionCount struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Devices int    `json:"devices"`
}

// PackageDevice ist ein Gerät mit einem bestimmten installierten Paket.
type PackageDevice struct {
	DeviceID   string `json:"device_id"`
	Hostname   string `json:"hostname"`
	OS         string `json:"os"`
	ClientName string `json:"client_name,omitempty"`
	SiteName   string `json:"site_name,omitempty"`
	Version    string `json:"version"`
}

// PatchEvent ist ein Eintrag des Patch-Verlaufs eines Geräts.
type PatchEvent struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"device_id"`
	Hostname   string    `json:"hostname,omitempty"`
	ClientName string    `json:"client_name,omitempty"`
	SiteName   string    `json:"site_name,omitempty"`
	TS         time.Time `json:"ts"`
	Action     string    `json:"action"` // install | upgrade | remove
	Name       string    `json:"name"`
	OldVersion string    `json:"old_version,omitempty"`
	NewVersion string    `json:"new_version,omitempty"`
	Source     string    `json:"source,omitempty"`
	Detail     string    `json:"detail,omitempty"`
}

// PatchSummary sind die Kopfzahlen der Patch-Seite.
type PatchSummary struct {
	DevicesTotal    int `json:"devices_total"`    // verwaltete, nicht widerrufene Geräte
	DevicesChecked  int `json:"devices_checked"`  // davon mit Update-Scan
	DevicesPending  int `json:"devices_pending"`  // mit ausstehenden Updates
	DevicesSecurity int `json:"devices_security"` // mit ausstehenden Sicherheits-Updates
	Pending         int `json:"pending"`
	Security        int `json:"security"`
	Approved        int `json:"approved"`
	// CompliantPct = Anteil der geprüften Geräte ohne Sicherheits-Updates (0–100).
	CompliantPct int `json:"compliant_pct"`
}

// SoftwarePackage ist ein installiertes Programm/Paket.
type SoftwarePackage struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Publisher string `json:"publisher,omitempty"`
}

// Printer ist ein installierter Drucker.
type Printer struct {
	Name    string `json:"name"`
	Driver  string `json:"driver,omitempty"`
	Port    string `json:"port,omitempty"`
	Default bool   `json:"default"`
}

// Interface ist eine im Inventar gemeldete Netzwerkschnittstelle.
// Schnittstellen werden bei jedem Checkin komplett ersetzt und nie einzeln
// referenziert, daher ohne eigenen Primärschlüssel (DB-dialekt-portabel).
type Interface struct {
	Name string `json:"name"`
	MAC  string `json:"mac"`
	IPv4 string `json:"ipv4"`
	IPv6 string `json:"ipv6"`
	// Primary: Schnittstelle mit der Standardroute (Agent ab 0.45.0).
	Primary bool `json:"primary,omitempty"`
	// SpeedMbps: Link-Geschwindigkeit (Agent ab 0.49; 0 = unbekannt).
	SpeedMbps int `json:"speed_mbps,omitempty"`
}

// ListenPort ist ein lauschender Socket des Geräts (Angriffsfläche). Public=true,
// wenn nicht nur an Loopback gebunden.
type ListenPort struct {
	Proto   string `json:"proto"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	Process string `json:"process,omitempty"`
	PID     int    `json:"pid,omitempty"`
	Public  bool   `json:"public"`
	// Außen-Check (nur TCP): ExtChecked=true, wenn der Server die öffentliche IP auf
	// diesem Port getestet hat; ExtReachable = tatsächlich von außen erreichbar.
	ExtChecked   bool `json:"ext_checked,omitempty"`
	ExtReachable bool `json:"ext_reachable,omitempty"`
}

// Client ist die oberste Organisationsebene (Firma/Kunde). Enthält Sites.
type Client struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DeviceCount int    `json:"device_count"`
	Sites       []Site `json:"sites,omitempty"`
}

// Site ist ein Standort innerhalb eines Clients. Geräte gehören zu genau einer Site.
type Site struct {
	ID          string `json:"id"`
	ClientID    string `json:"client_id"`
	Name        string `json:"name"`
	DeviceCount int    `json:"device_count"`
}

// Group bündelt Geräte (n:m). Im UI als „Tags" geführt.
type Group struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	ParentID    *string `json:"parent_id,omitempty"`
	DeviceCount int     `json:"device_count,omitempty"`
	// Rule ist die JSON-Regel einer Smart Group (leer = statische Gruppe).
	Rule string `json:"rule"`
}

// Script ist ein wiederverwendbares Skript (für Script-Checks und Tasks).
type Script struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Shell     string    `json:"shell"`     // powershell | shell
	Platforms []string  `json:"platforms"` // windows|linux|darwin; leer = keine Extra-Einschränkung
	Content   string    `json:"content"`
	CheckOnly bool      `json:"check_only"` // nur als Check verwendbar (nicht in Ausführen/Sammelaktion)
	CreatedAt time.Time `json:"created_at"`
}

// Policy bündelt Checks, Tasks, Backups und Benachrichtigungs-Einstellungen und wird
// Clients/Sites/Geräten zugewiesen.
type Policy struct {
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	Description   string              `json:"description"`
	Checks        []PolicyCheck       `json:"checks,omitempty"`
	Tasks         []PolicyTask        `json:"tasks,omitempty"`
	Backups       []PolicyBackup      `json:"backups,omitempty"`
	Notifications PolicyNotifications `json:"notifications"`
	Security      PolicySecurity      `json:"security"`
	FIMRules      []PolicyFIMRule     `json:"fim_rules"`
	Responses     []PolicyResponse    `json:"responses"`
	LogSources    []PolicyLogSource   `json:"log_sources"`
	Assignments   []Assignment        `json:"assignments,omitempty"`
}

// PolicySecurity ist der Bereich „Sicherheitsüberwachung“ einer Richtlinie (Schalter und
// Intervalle). Bei mehreren Richtlinien: Regeln vereinigt, Schalter ODER, Intervall Minimum.
type PolicySecurity struct {
	FIMIntervalMin      int      `json:"fim_interval_min"`
	AuthMonitor         bool     `json:"auth_monitor"`
	ComplianceEnabled   bool     `json:"compliance_enabled"`
	ComplianceProfile   string   `json:"compliance_profile"` // server | workstation
	ComplianceDisabled  []string `json:"compliance_disabled"`
	ComplianceIntervalH int      `json:"compliance_interval_h"`
	FIMWhoData          bool     `json:"fim_whodata"`   // Verursacher ermitteln (auditd / SACL+4663)
	StateMonitor        bool     `json:"state_monitor"` // Systemzustand überwachen
	Rootcheck           bool     `json:"rootcheck"`     // Rootkit-/Malware-Prüfung
	// RootcheckIgnore sind Glob-Muster gegen den Fund-Namen (z. B. Interface-Namen bei
	// „Netzwerkschnittstelle im Promiscuous-Modus"), um bekannte Fehlalarme (Proxmox-
	// Bridges: fwln*/fwpr*/tap*) nicht bei jedem Scan erneut bestätigen zu müssen.
	RootcheckIgnore []string `json:"rootcheck_ignore"`
}

// PolicyFIMRule ist ein überwachter Pfad der Datei-Integritätsüberwachung.
type PolicyFIMRule struct {
	ID        string   `json:"id"`
	PolicyID  string   `json:"policy_id"`
	Path      string   `json:"path"`
	Recursive bool     `json:"recursive"`
	Exclude   []string `json:"exclude"`
	Platforms []string `json:"platforms"`
	Alert     bool     `json:"alert"`
}

// PolicyLogSource ist ein zusätzliches Protokoll (Datei oder Docker-Container), aus dem der
// Agent Anmelde-/Angriffsereignisse liest (nginx, SFTP-Container, eigene Muster).
type PolicyLogSource struct {
	ID       string `json:"id"`
	PolicyID string `json:"policy_id"`
	Name     string `json:"name"`
	Type     string `json:"type"`   // file | docker
	Target   string `json:"target"` // Pfad (Glob) bzw. Container-Name/-Muster
	Format   string `json:"format"` // nginx_access | nginx_error | sshd | ftp | regex
	Pattern  string `json:"pattern,omitempty"`
	Kind     string `json:"kind,omitempty"` // regex: login_failed | probe
	Enabled  bool   `json:"enabled"`
}

// DeviceLogSource ist eine auf einem Gerät wirksame Log-Quelle samt dem vom Agent
// gemeldeten Lesestatus (Reported = Agent hat schon berichtet).
type DeviceLogSource struct {
	ID          string     `json:"id"`
	PolicyID    string     `json:"policy_id,omitempty"`
	PolicyName  string     `json:"policy_name,omitempty"`
	Name        string     `json:"name"`
	Type        string     `json:"type"`
	Target      string     `json:"target"`
	Format      string     `json:"format,omitempty"`
	Pattern     string     `json:"pattern,omitempty"`
	Kind        string     `json:"kind,omitempty"`
	Reported    bool       `json:"reported"`
	Targets     int        `json:"targets"` // gefundene Dateien bzw. laufende Container
	Events      int        `json:"events"`  // Ereignisse seit Agent-Start
	LastEventAt *time.Time `json:"last_event_at,omitempty"`
	LastRunAt   *time.Time `json:"last_run_at,omitempty"`
	Error       string     `json:"error,omitempty"`
}

// SecurityMonitoring beschreibt, welche Sicherheitsüberwachung auf einem Gerät wirkt.
type SecurityMonitoring struct {
	AuthMonitor      bool              `json:"auth_monitor"`
	AuthMonitorSince *time.Time        `json:"auth_monitor_since,omitempty"`
	FIMRules         int               `json:"fim_rules"`
	Compliance       bool              `json:"compliance"`
	LogSources       []DeviceLogSource `json:"log_sources"`
	FIMWhoData       bool              `json:"fim_whodata"`
	StateMonitor     bool              `json:"state_monitor"`
	Rootcheck        bool              `json:"rootcheck"`
}

// PolicyResponse ist eine Active-Response-Regel einer Richtlinie (Auslöser → Aktion).
type PolicyResponse struct {
	ID        string   `json:"id"`
	PolicyID  string   `json:"policy_id"`
	Trigger   string   `json:"trigger"` // brute_force | brute_force_success | new_source_ip | account_change | lockout | fim_change
	Action    string   `json:"action"`  // block_ip | lock_user | run_script
	Minutes   int      `json:"minutes"` // block_ip: 0 = dauerhaft
	ScriptID  string   `json:"script_id,omitempty"`
	Platforms []string `json:"platforms"`
	Enabled   bool     `json:"enabled"`
}

// IPBlock ist eine (angestoßene) IP-Sperre auf einem Gerät.
type IPBlock struct {
	ID         string     `json:"id"`
	DeviceID   string     `json:"device_id"`
	Hostname   string     `json:"hostname,omitempty"`
	IP         string     `json:"ip"`
	Reason     string     `json:"reason,omitempty"`
	IncidentID string     `json:"incident_id,omitempty"`
	Until      *time.Time `json:"until,omitempty"`   // nil = dauerhaft
	Status     string     `json:"status"`            // pending | active | expired | released | failed
	Country    string     `json:"country,omitempty"` // ISO-3166-Code der IP (eingebettete GeoIP-Datenbank)
	Threat     []string   `json:"threat,omitempty"`  // Blocklisten, in denen die IP steht (beim Lesen)
	Detail     string     `json:"detail,omitempty"`
	CommandID  string     `json:"command_id,omitempty"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
}

// ComplianceResult ist das gespeicherte Ergebnis einer Regel auf einem Gerät.
type ComplianceResult struct {
	DeviceID  string    `json:"device_id"`
	Hostname  string    `json:"hostname,omitempty"`
	RuleID    string    `json:"rule_id"`
	Status    string    `json:"status"` // pass | fail | na | error
	Evidence  string    `json:"evidence,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
}

// ComplianceDevice ist die Flottenzeile eines geprüften Geräts.
type ComplianceDevice struct {
	DeviceID   string    `json:"device_id"`
	Hostname   string    `json:"hostname"`
	OS         string    `json:"os"`
	ClientName string    `json:"client_name,omitempty"`
	SiteName   string    `json:"site_name,omitempty"`
	Score      int       `json:"score"`
	Profile    string    `json:"profile"`
	Passed     int       `json:"passed"`
	Failed     int       `json:"failed"`
	Skipped    int       `json:"skipped"`
	CheckedAt  time.Time `json:"checked_at"`
}

// ComplianceRuleStat zählt je Regel die Geräte nach Status.
type ComplianceRuleStat struct {
	RuleID  string `json:"rule_id"`
	Passed  int    `json:"passed"`
	Failed  int    `json:"failed"`
	Skipped int    `json:"skipped"`
}

// AuthEvent ist ein gespeichertes Anmelde-/Kontoereignis.
type AuthEvent struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"device_id"`
	Hostname   string    `json:"hostname,omitempty"`
	ClientName string    `json:"client_name,omitempty"`
	TS         time.Time `json:"ts"`
	Kind       string    `json:"kind"`
	Username   string    `json:"username,omitempty"`
	SourceIP   string    `json:"source_ip,omitempty"`
	Country    string    `json:"country,omitempty"` // Land der Quell-IP
	Threat     []string  `json:"threat,omitempty"`  // Blocklisten, in denen die Quell-IP steht
	Service    string    `json:"service,omitempty"`
	Detail     string    `json:"detail,omitempty"`
}

// SecurityIncident ist ein abgeleiteter Sicherheitsvorfall eines Geräts.
type SecurityIncident struct {
	ID                string            `json:"id"`
	DeviceID          string            `json:"device_id"`
	Hostname          string            `json:"hostname,omitempty"`
	ClientName        string            `json:"client_name,omitempty"`
	SiteName          string            `json:"site_name,omitempty"`
	TS                time.Time         `json:"ts"`
	Kind              string            `json:"kind"`     // brute_force | brute_force_success | new_source_ip | account_change | lockout | fim_change | scan
	Severity          string            `json:"severity"` // info | warning | critical
	SourceIP          string            `json:"source_ip,omitempty"`
	Country           string            `json:"country,omitempty"`
	Mitre             []mitre.Technique `json:"mitre,omitempty"`  // ATT&CK-Techniken der Art (beim Lesen aus dem Katalog)
	Threat            []string          `json:"threat,omitempty"` // Blocklisten, in denen die Quell-IP steht (beim Lesen) // Land der Quell-IP
	Username          string            `json:"username,omitempty"`
	Title             string            `json:"title"`
	Detail            string            `json:"detail,omitempty"`
	Status            string            `json:"status"` // open | acknowledged | resolved
	Response          string            `json:"response,omitempty"`
	ResponseStatus    string            `json:"response_status,omitempty"`
	ResponseCommandID string            `json:"response_command_id,omitempty"`
	AcknowledgedBy    string            `json:"acknowledged_by,omitempty"`
	AcknowledgedAt    *time.Time        `json:"acknowledged_at,omitempty"`
}

// IPCount ist eine Quell-IP mit Trefferzahl.
type IPCount struct {
	IP      string `json:"ip"`
	Country string `json:"country,omitempty"`
	Count   int    `json:"count"`
}

// CountryCount ist ein Land mit Anzahl verschiedener Quell-IPs und Trefferzahl.
type CountryCount struct {
	Country string `json:"country"` // ISO-3166-Code, "" = unbekannt
	IPs     int    `json:"ips"`
	Count   int    `json:"count"`
}

// SecuritySummary sind die Kopfzahlen der Sicherheitsseite.
type SecuritySummary struct {
	OpenIncidents    int       `json:"open_incidents"`
	CriticalOpen     int       `json:"critical_open"`
	FailedLogins24h  int       `json:"failed_logins_24h"`
	DevicesMonitored int       `json:"devices_monitored"`
	TopIPs           []IPCount `json:"top_ips"`
	// TopCountries sind die Herkunftsländer der Fehlversuche (24 h) nach Zahl der IPs.
	TopCountries []CountryCount `json:"top_countries"`
	// BlockedCountries sind die Länder der in den letzten 30 Tagen gesperrten IPs.
	BlockedCountries []CountryCount `json:"blocked_countries"`
}

// FIMEvent ist eine gespeicherte Datei-Änderung.
type FIMEvent struct {
	ID           string    `json:"id"`
	DeviceID     string    `json:"device_id"`
	Hostname     string    `json:"hostname,omitempty"`
	ClientName   string    `json:"client_name,omitempty"`
	TS           time.Time `json:"ts"`
	RuleID       string    `json:"rule_id,omitempty"`
	Path         string    `json:"path"`
	Change       string    `json:"change"`
	OldHash      string    `json:"old_hash,omitempty"`
	NewHash      string    `json:"new_hash,omitempty"`
	OldMode      string    `json:"old_mode,omitempty"`
	NewMode      string    `json:"new_mode,omitempty"`
	OldOwner     string    `json:"old_owner,omitempty"`
	NewOwner     string    `json:"new_owner,omitempty"`
	Size         int64     `json:"size"`
	Alert        bool      `json:"alert"`
	User         string    `json:"user,omitempty"`    // Who-Data: Benutzer der Änderung
	Process      string    `json:"process,omitempty"` // Who-Data: Prozess der Änderung
	Acknowledged bool      `json:"acknowledged"`
}

// PolicyNotifications ist der Bereich „Benachrichtigungen“ einer Richtlinie.
// Bei mehreren zugewiesenen Richtlinien gewinnt die ranghöchste, die etwas regelt
// (Gerät > Standort > Client); sie liefert Schalter und Filter.
type PolicyNotifications struct {
	SoftwareAlerts     string   `json:"software_alerts"`      // "" = Standard (globaler Schalter) | on | off
	SoftwareAlertKinds []string `json:"software_alert_kinds"` // added | removed | updated
	SoftwareIgnore     []string `json:"software_ignore"`      // Glob-Muster auf den Programmnamen, Groß/Klein egal
	// SecurityAlertKinds sind die Sicherheitsvorfälle, die über die Alarmkanäle gemeldet
	// werden (Standard: alle; leer = keine). SecurityAlertSkipBlocked unterdrückt die
	// Meldung, wenn Active Response die Quell-IP bereits gesperrt hat.
	SecurityAlertKinds       []string `json:"security_alert_kinds"`
	SecurityAlertSkipBlocked bool     `json:"security_alert_skip_blocked"`
	// OfflineAlerts: "" = Standard (globaler Schalter) | on | off für Offline/Online-Meldungen.
	OfflineAlerts string `json:"offline_alerts"`
}

// AllSoftwareAlertKinds sind die Änderungsarten, über die berichtet werden kann.
var AllSoftwareAlertKinds = []string{"added", "removed", "updated"}

// ThreatFeedStatus ist der Stand einer Blockliste für die Oberfläche.
type ThreatFeedStatus struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	URL       string     `json:"url"`
	Enabled   bool       `json:"enabled"`
	Entries   int        `json:"entries"`
	FetchedAt *time.Time `json:"fetched_at,omitempty"`
	Error     string     `json:"error,omitempty"`
}

// AllIncidentKinds sind die Vorfallsarten der Sicherheitsüberwachung.
var AllIncidentKinds = mitre.AllKinds()

// PolicyBackup ist ein Backup-Eintrag einer Richtlinie: was gesichert wird, wann, und
// was danach passiert. Geplant wird serverseitig (siehe RunBackupLoop), ausgeführt über
// einen Agent-Befehl auf dem zugewiesenen Gerät.
type PolicyBackup struct {
	ID       string         `json:"id"`
	PolicyID string         `json:"policy_id"`
	Name     string         `json:"name"`
	Type     string         `json:"type"` // proxmox | script
	Enabled  bool           `json:"enabled"`
	Config   map[string]any `json:"config"`              // typabhängig, siehe BackupConfig
	ScriptID *string        `json:"script_id,omitempty"` // Typ script: auszuführendes Skript

	// Zeitplan in Serverzeit. Weekdays wie time.Weekday ("1,3,5"), leer = täglich.
	Weekdays       string `json:"weekdays"`
	AtTime         string `json:"at_time"` // "18:00"
	CatchUpMinutes int    `json:"catch_up_minutes"`

	// Startbedingung: erst starten, wenn dieses Gerät online ist (leer = sofort).
	WaitDeviceID   *string `json:"wait_device_id,omitempty"`
	WaitMinutes    int     `json:"wait_minutes"`
	TimeoutMinutes int     `json:"timeout_minutes"`

	// Folgeaktion auf einem anderen Gerät, nach Abschluss des Laufs.
	AfterDeviceID *string    `json:"after_device_id,omitempty"`
	AfterScriptID *string    `json:"after_script_id,omitempty"`
	AfterWhen     string     `json:"after_when"` // always | success | failure
	LastRunAt     *time.Time `json:"last_run_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// BackupRun ist ein einzelner (geplanter oder manueller) Backup-Lauf auf einem Gerät.
type BackupRun struct {
	ID          string     `json:"id"`
	BackupID    string     `json:"backup_id"`
	BackupName  string     `json:"backup_name,omitempty"` // aus dem Join, für die Anzeige
	DeviceID    string     `json:"device_id"`
	TriggerType string     `json:"trigger_type"` // schedule | manual
	Status      string     `json:"status"`       // waiting|running|ok|failed|timeout|skipped
	ScheduledAt time.Time  `json:"scheduled_at"`
	WaitUntil   *time.Time `json:"wait_until,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	DeadlineAt  *time.Time `json:"deadline_at,omitempty"`
	ExitCode    int        `json:"exit_code"`
	Summary     string     `json:"summary"`
	Output      string     `json:"output,omitempty"`
	CommandID   *string    `json:"command_id,omitempty"`
	FollowID    *string    `json:"follow_command_id,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// PolicyCheck ist ein Check innerhalb einer Policy.
type PolicyCheck struct {
	ID        string         `json:"id"`
	PolicyID  string         `json:"policy_id"`
	Name      string         `json:"name"`
	Type      string         `json:"type"` // disk | memory | cpu | updates | script
	Config    map[string]any `json:"config"`
	ScriptID  *string        `json:"script_id,omitempty"`
	Severity  string         `json:"severity"`  // warning | critical (Standard critical)
	Frequency string         `json:"frequency"` // "" = jeden Checkin, sonst Preset
	// RemediationScriptID: bei „failing" automatisch ausgeführtes Skript (Self-Healing).
	RemediationScriptID *string `json:"remediation_script_id,omitempty"`
	// RemediationProxmox: bei „failing" automatisch rebooteter Proxmox-Gast (optional).
	RemediationProxmox *ProxmoxRemediation `json:"remediation_proxmox,omitempty"`
}

// ProxmoxRemediation zeigt auf einen Proxmox-Gast (LXC/QEMU), der bei Check-Fehler
// automatisch rebootet wird.
type ProxmoxRemediation struct {
	HostID string `json:"host_id"`
	Node   string `json:"node"`
	Type   string `json:"type"` // lxc | qemu
	VMID   int    `json:"vmid"`
}

// ProxmoxHost ist der Zugang zu einer Proxmox-VE-API (API-Token). TokenSecret wird
// nie an Clients zurückgegeben (nur beim Anlegen entgegengenommen).
type ProxmoxHost struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	BaseURL     string `json:"base_url"`
	TokenID     string `json:"token_id"`
	TokenSecret string `json:"token_secret,omitempty"`
	VerifyTLS   bool   `json:"verify_tls"`

	// Überwachung ohne Agent: der Server fragt Gäste und Backup-Stand selbst ab.
	Monitor       bool                  `json:"monitor"`
	MonitorRules  ProxmoxMonitorRules   `json:"monitor_rules"`
	MonitorStatus string                `json:"monitor_status,omitempty"` // passing | failing | unknown | ""
	MonitorOutput string                `json:"monitor_output,omitempty"`
	MonitorError  string                `json:"monitor_error,omitempty"` // letzter Abruffehler
	MonitorAt     *time.Time            `json:"monitor_at,omitempty"`
	PVEVersion    string                `json:"pve_version,omitempty"`
	Guests        []shared.ProxmoxGuest `json:"guests,omitempty"`
}

// ProxmoxMonitorRules sind die Regeln der Überwachung ohne Agent (wie Check proxmox_backup).
type ProxmoxMonitorRules struct {
	MaxAgeHours    float64 `json:"max_age_hours"`
	MaxChangePct   float64 `json:"max_change_pct,omitempty"`
	ExcludeVMIDs   string  `json:"exclude_vmids,omitempty"`
	IncludeStopped bool    `json:"include_stopped"`
	RequireJob     bool    `json:"require_job"`
}

// DeviceBoot ist ein Start eines Geräts. LastSeenBefore ist die letzte Meldung davor
// (≈ Herunterfahren); liegt sie kurz vor BootAt, war es ein Neustart.
type DeviceBoot struct {
	BootAt         time.Time  `json:"boot_at"`
	LastSeenBefore *time.Time `json:"last_seen_before,omitempty"`
}

// PBSServer ist ein Proxmox Backup Server, den der Server selbst überwacht (Nur-Lese-
// Token). TokenSecret wird nie an Clients zurückgegeben.
type PBSServer struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	BaseURL     string      `json:"base_url"`
	TokenID     string      `json:"token_id"`
	TokenSecret string      `json:"token_secret,omitempty"`
	VerifyTLS   bool        `json:"verify_tls"`
	Rules       pbs.Rules   `json:"rules"`
	Status      string      `json:"status,omitempty"` // passing | failing | unknown | ""
	Output      string      `json:"output,omitempty"`
	Error       string      `json:"error,omitempty"` // letzter Abruffehler
	CheckedAt   *time.Time  `json:"checked_at,omitempty"`
	Version     string      `json:"version,omitempty"`
	Data        *pbs.Status `json:"data,omitempty"`
}

// PolicyTask ist ein geplanter Skript-Task innerhalb einer Policy.
type PolicyTask struct {
	ID              string  `json:"id"`
	PolicyID        string  `json:"policy_id"`
	Name            string  `json:"name"`
	ScriptID        *string `json:"script_id,omitempty"`
	IntervalMinutes int     `json:"interval_minutes"`
	ScheduleType    string  `json:"schedule_type"` // interval | daily (Legacy)
	DailyTime       string  `json:"daily_time"`
	Weekdays        string  `json:"weekdays"`
	Frequency       string  `json:"frequency"` // Preset; überschreibt ScheduleType
	// CollectFields: JSON-Ausgabe des Tasks in benutzerdefinierte Felder übernehmen.
	CollectFields bool `json:"collect_fields"`
}

// CustomField ist eine benutzerdefinierte Feld-Definition für eine Entität.
type CustomField struct {
	ID       string   `json:"id"`
	Model    string   `json:"model"` // client | site | device
	Name     string   `json:"name"`
	Type     string   `json:"type"` // text|number|checkbox|select|multiselect|datetime|list
	Options  []string `json:"options"`
	Default  string   `json:"default_value"`
	Required bool     `json:"required"`
	// Zusatz-Eigenschaften (v.a. für list): Managed = agent-verwaltet (schreibgeschützt
	// im Editor), Link = Einträge als Links rendern, SelectionField = Name des Begleit-
	// Listenfelds für die Auswahl (leer => nicht auswählbar).
	Managed        bool   `json:"managed"`
	Link           bool   `json:"link"`
	SelectionField string `json:"selection_field"`
}

// CustomFieldValue verbindet eine Feld-Definition mit dem Wert einer Entität.
type CustomFieldValue struct {
	Field CustomField `json:"field"`
	Value string      `json:"value"` // list/multiselect: JSON-Array, sonst String
}

// EntityFieldValue ist ein gesetzter Feldwert samt Entität – für den Sammelabruf
// aller Werte eines Modells (z. B. Suche in der Taskleisten-App).
type EntityFieldValue struct {
	EntityID string `json:"entity_id"`
	CustomFieldValue
}

// AlertConfig steuert Benachrichtigungen bei fehlschlagenden Checks. Nach der
// Modularisierung wird nur noch Enabled (Master-Schalter) genutzt; die smtp_*-
// Felder bleiben für Abwärtskompatibilität der Tabelle erhalten.
type AlertConfig struct {
	Enabled       bool `json:"enabled"`
	AlertSoftware bool `json:"alert_software"` // bei Software-Änderungen benachrichtigen
	// AlertAfterRemediation: Checks mit Auto-Remediation erst melden, wenn sie nach der
	// Remediation immer noch fehlschlagen (false = sofort melden wie vor 0.16.3).
	AlertAfterRemediation bool `json:"alert_after_remediation"`
	// AlertOffline: Meldungen „Gerät offline“/„wieder online“ senden (Standard an).
	AlertOffline bool   `json:"alert_offline"`
	SMTPHost     string `json:"smtp_host,omitempty"`
	SMTPPort     int    `json:"smtp_port,omitempty"`
	SMTPUser     string `json:"smtp_user,omitempty"`
	SMTPPass     string `json:"smtp_pass,omitempty"`
	SMTPFrom     string `json:"smtp_from,omitempty"`
	SMTPTLS      bool   `json:"smtp_tls,omitempty"`
	Recipient    string `json:"recipient,omitempty"`
	WebhookURL   string `json:"webhook_url,omitempty"`
}

// AlertChannel ist eine konfigurierte Instanz eines Benachrichtigungs-Providers.
type AlertChannel struct {
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	Name    string            `json:"name"`
	Enabled bool              `json:"enabled"`
	Config  map[string]string `json:"config"`
	// MinSeverity: "warning" = bei jedem Fehler, "critical" = nur kritische Checks.
	MinSeverity string `json:"min_severity"`
	// Assignments schränkt den Geltungsbereich ein (leer = global/alle Geräte).
	Assignments []ChannelScope `json:"assignments"`
	// OfflineAlerts: dieser Kanal bekommt Offline/Online-Meldungen (Standard an).
	OfflineAlerts bool `json:"offline_alerts"`
}

// ChannelScope bindet einen Kanal an einen Client/eine Site/ein Gerät.
type ChannelScope struct {
	TargetType string `json:"target_type"` // client | site | device
	TargetID   string `json:"target_id"`
}

// Command ist ein Ad-hoc-Befehl an ein Gerät (z.B. Skript ausführen).
type Command struct {
	ID        string     `json:"id"`
	DeviceID  string     `json:"device_id"`
	Type      string     `json:"type"`
	Label     string     `json:"label"`
	Status    string     `json:"status"`               // pending | sent | done | expired | timeout
	Retryable bool       `json:"retryable,omitempty"`  // „Erneut ausführen“ möglich (expired/timeout)
	CreatedBy string     `json:"created_by,omitempty"` // Nutzer, der den Befehl ausgelöst hat ("" = System)
	CreatedAt time.Time  `json:"created_at"`
	ExitCode  int        `json:"exit_code"`
	Output    string     `json:"output,omitempty"`
	RanAt     *time.Time `json:"ran_at,omitempty"`
}

// Assignment verknüpft eine Policy mit einem Ziel (client|site|device).
type Assignment struct {
	ID         string `json:"id"`
	PolicyID   string `json:"policy_id"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
}

// CheckResult ist der aktuelle Status eines Checks auf einem Gerät.
type CheckResult struct {
	CheckID   string    `json:"check_id"`
	Status    string    `json:"status"`
	Output    string    `json:"output,omitempty"`
	Value     float64   `json:"value,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`

	// für die Anzeige angereichert:
	Name string `json:"name,omitempty"`
	Type string `json:"type,omitempty"`
}

// CheckEvent protokolliert einen Statuswechsel eines Checks (z.B. passing→warning,
// failing→passing) inkl. ob/wann darüber benachrichtigt wurde.
type CheckEvent struct {
	ID         string     `json:"id"`
	DeviceID   string     `json:"device_id"`
	Hostname   string     `json:"hostname,omitempty"` // nur in der globalen Übersicht gefüllt
	CheckID    string     `json:"check_id"`
	CheckName  string     `json:"check_name"`
	OldStatus  string     `json:"old_status"`
	NewStatus  string     `json:"new_status"`
	Output     string     `json:"output,omitempty"`
	Notified   bool       `json:"notified"`
	NotifiedAt *time.Time `json:"notified_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// DeferredAlert ist ein aufgeschobener Check-Alarm: der Check ist auf „failing"
// gewechselt und eine Auto-Remediation läuft. Gemeldet wird erst, wenn der Check
// danach immer noch fehlschlägt (siehe api.resolveDeferredAlerts).
type DeferredAlert struct {
	ID        string    `json:"id"`
	DeviceID  string    `json:"device_id"`
	CheckID   string    `json:"check_id"`
	CheckName string    `json:"check_name"`
	EventID   string    `json:"event_id"`   // ursprünglicher Statuswechsel (wird bei Meldung als benachrichtigt markiert)
	CommandID string    `json:"command_id"` // Remediation-Skript; leer = nur Proxmox-Reboot
	NotBefore time.Time `json:"not_before"`
	CreatedAt time.Time `json:"created_at"`
}

// ReportSchedule versendet regelmäßig einen Health-Bericht über einen Alarm-Kanal.
type ReportSchedule struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Frequency   string     `json:"frequency"` // daily | weekly | monthly
	ChannelID   string     `json:"channel_id"`
	ChannelName string     `json:"channel_name,omitempty"`
	LastRun     *time.Time `json:"last_run,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// MaintenanceWindow unterdrückt Alarme für ein Ziel (Client/Site/Device) im Zeitraum.
type MaintenanceWindow struct {
	ID         string    `json:"id"`
	TargetType string    `json:"target_type"` // client | site | device
	TargetID   string    `json:"target_id"`
	TargetName string    `json:"target_name,omitempty"`
	Note       string    `json:"note,omitempty"`
	StartsAt   time.Time `json:"starts_at"`
	EndsAt     time.Time `json:"ends_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// AuditEntry protokolliert eine ändernde Aktion eines Benutzers.
type AuditEntry struct {
	ID       string    `json:"id"`
	TS       time.Time `json:"ts"`
	UserID   string    `json:"user_id,omitempty"`
	Username string    `json:"username"`
	Action   string    `json:"action"`
	Method   string    `json:"method"`
	Path     string    `json:"path"`
	Status   int       `json:"status"`
	IP       string    `json:"ip,omitempty"`
	DeviceID string    `json:"device_id,omitempty"`
	Detail   string    `json:"detail,omitempty"`   // z. B. Skript, Zielpfad (aus Query/Body, ohne Geheimnisse)
	Hostname string    `json:"hostname,omitempty"` // nur in Listen, aufgelöst
}

// DashboardSummary ist die aggregierte Übersicht über alle (nicht widerrufenen) Geräte.
type DashboardSummary struct {
	DevicesTotal               int `json:"devices_total"`
	DevicesOnline              int `json:"devices_online"`
	DevicesOffline             int `json:"devices_offline"`
	DevicesUnknown             int `json:"devices_unknown"`
	DevicesWithFailingChecks   int `json:"devices_with_failing_checks"`
	FailingChecks              int `json:"failing_checks"`
	DevicesWithFailingTasks    int `json:"devices_with_failing_tasks"`
	FailingTasks               int `json:"failing_tasks"`
	DevicesWithPendingPatches  int `json:"devices_with_pending_patches"`
	PendingPatches             int `json:"pending_patches"`
	DevicesWithSecurityPatches int `json:"devices_with_security_patches"`
	SecurityPatches            int `json:"security_patches"`
	DevicesEOL                 int `json:"devices_eol"`              // Support-Ende erreicht
	DevicesEOLSoon             int `json:"devices_eol_soon"`         // Support-Ende innerhalb der Vorwarnzeit
	DevicesWarrantyExpired     int `json:"devices_warranty_expired"` // Garantie abgelaufen
	DevicesWarrantySoon        int `json:"devices_warranty_soon"`    // Garantie endet innerhalb der Vorwarnzeit
	OpenIncidents              int `json:"open_incidents"`           // offene Sicherheitsvorfälle
	FailedLogins24h            int `json:"failed_logins_24h"`
	ComplianceAvg              int `json:"compliance_avg"`         // Ø-Score geprüfter Geräte
	DevicesLowCompliance       int `json:"devices_low_compliance"` // Score < 80
	DevicesComplianceChecked   int `json:"devices_compliance_checked"`
	DevicesWithVulns           int `json:"devices_with_vulns"`
	Vulnerabilities            int `json:"vulnerabilities"`
	// VulnerabilitiesFixable zählt davon die mit bekannter behobener Version (Fixed !=
	// ""). Getrennt von Vulnerabilities statt es zu ersetzen, damit vorhandene
	// Auswertungen/Alarme auf dem Gesamtwert ihr Verhalten behalten.
	VulnerabilitiesFixable int          `json:"vulnerabilities_fixable"`
	RecentEvents           []CheckEvent `json:"recent_events"`
}

// SoftwareEvent protokolliert eine Software-Änderung (installiert/entfernt/aktualisiert).
type SoftwareEvent struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"device_id"`
	Change     string    `json:"change"` // added | removed | updated
	Name       string    `json:"name"`
	Version    string    `json:"version,omitempty"`
	OldVersion string    `json:"old_version,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// TaskResult ist ein Task-Lauf-Ergebnis auf einem Gerät.
type TaskResult struct {
	ID       string    `json:"id"`
	TaskID   string    `json:"task_id"`
	ExitCode int       `json:"exit_code"`
	Output   string    `json:"output,omitempty"`
	RanAt    time.Time `json:"ran_at"`
	Name     string    `json:"name,omitempty"`
}

// EnrollmentToken wird von Admins erzeugt und per GPO verteilt.
// NetworkAsset ist ein beim Netzwerk-Scan gefundener Host, einer Site zugeordnet.
type NetworkAsset struct {
	ID        string    `json:"id"`
	SiteID    string    `json:"site_id"`
	SiteName  string    `json:"site_name,omitempty"`
	IP        string    `json:"ip"`
	MAC       string    `json:"mac"`
	Hostname  string    `json:"hostname"`
	Ports     string    `json:"ports"`
	Note      string    `json:"note"`
	Managed   bool      `json:"managed"` // entspricht einem verwalteten Gerät
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
}

// Vulnerability ist eine für ein Gerät erkannte Schwachstelle (CVE/OSV).
type Vulnerability struct {
	DeviceID   string    `json:"device_id,omitempty"`
	Hostname   string    `json:"hostname,omitempty"`
	Package    string    `json:"package"`
	Version    string    `json:"version"`
	VulnID     string    `json:"vuln_id"`
	Severity   string    `json:"severity"` // CRITICAL | HIGH | MEDIUM | LOW | ""
	Summary    string    `json:"summary"`
	Fixed      string    `json:"fixed"`
	URL        string    `json:"url"`
	DetectedAt time.Time `json:"detected_at"`
}

// DeployPackage ist ein verteilbares Software-Paket mit Kennung je Paketmanager.
type DeployPackage struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Winget string `json:"winget"`
	Choco  string `json:"choco"`
	Apt    string `json:"apt"`
	Dnf    string `json:"dnf"`
	Brew   string `json:"brew"`
	Pacman string `json:"pacman"`
	Apk    string `json:"apk"`
}

type EnrollmentToken struct {
	ID        string     `json:"id"`
	Label     string     `json:"label"`
	Token     string     `json:"token,omitempty"` // nur bei Erstellung im Klartext zurückgegeben
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	MaxUses   int        `json:"max_uses"` // 0 = unbegrenzt
	UsedCount int        `json:"used_count"`
	CreatedBy string     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	// SiteID bindet das Token an einen Standort; damit enrollte Geräte landen dort.
	SiteID *string `json:"site_id,omitempty"`
}

// UserAPIToken ist ein langlebiges Bearer-Token eines Benutzers für native Clients
// (Mobile-App). Der Klartext wird nur bei der Erzeugung zurückgegeben; gespeichert
// wird ausschließlich der Hash.
type UserAPIToken struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	Label      string     `json:"label"`
	Token      string     `json:"token,omitempty"` // nur bei Erstellung im Klartext
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	Revoked    bool       `json:"revoked"`
}

// Flow ist ein Ablauf aus dem Flow-Designer.
type Flow struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Graph       shared.FlowGraph   `json:"graph"`
	Params      []shared.FlowParam `json:"params"`
	CreatedBy   string             `json:"created_by,omitempty"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

// FlowRun ist ein Lauf eines Ablaufs (Vorschau → Test → Rollout) mit Ergebnis je Gerät.
type FlowRun struct {
	ID           string            `json:"id"`
	FlowID       string            `json:"flow_id"`
	FlowName     string            `json:"flow_name"`
	Graph        shared.FlowGraph  `json:"graph"`
	Params       map[string]string `json:"params"`
	TestDeviceID string            `json:"test_device_id"`
	StartedBy    string            `json:"started_by,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	// Gestufter Rollout: höchstens Parallel Geräte gleichzeitig (0 = alle sofort); bei
	// StopOnFail werden nach einem Fehler keine wartenden Geräte mehr gestartet (Halted),
	// bis „Trotzdem fortsetzen“ ResumedAt setzt.
	Parallel   int             `json:"parallel"`
	StopOnFail bool            `json:"stop_on_fail"`
	ResumedAt  *time.Time      `json:"resumed_at,omitempty"`
	Halted     bool            `json:"halted,omitempty"`
	Devices    []FlowRunDevice `json:"devices"`
}

// FlowRunDevice ist das Ergebnis eines Geräts in einer Stufe.
type FlowRunDevice struct {
	DeviceID  string             `json:"device_id"`
	Hostname  string             `json:"hostname"`
	Stage     string             `json:"stage"` // preview | test | rollout
	CommandID string             `json:"command_id"`
	Status    string             `json:"status"` // pending | queued | ok | fail | rolled_back | dry | nothing | cancelled
	Result    *shared.FlowResult `json:"result,omitempty"`
	UpdatedAt time.Time          `json:"updated_at"`
}

// FlowRunSummary ist ein Lauf in der Verlaufsliste.
type FlowRunSummary struct {
	ID        string    `json:"id"`
	FlowName  string    `json:"flow_name"`
	StartedBy string    `json:"started_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	Devices   int       `json:"devices"`
	OK        int       `json:"ok"`
	Failed    int       `json:"failed"`
	Pending   int       `json:"pending"`
}

// DevicePolicy ist eine auf ein Gerät wirkende Richtlinie samt Herkunft der Zuweisung.
type DevicePolicy struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Via  string `json:"via"` // device | site | client
}

// DeviceTodo ist ein Eintrag der Geräte-Merkliste.
type DeviceTodo struct {
	ID       string `json:"id"`
	DeviceID string `json:"device_id"`
	Hostname string `json:"hostname,omitempty"`
	// Standort/Client des Geräts (für Filter und Anzeige auf der To-do-Seite).
	SiteID     string     `json:"site_id,omitempty"`
	SiteName   string     `json:"site_name,omitempty"`
	ClientID   string     `json:"client_id,omitempty"`
	ClientName string     `json:"client_name,omitempty"`
	Note       string     `json:"note"`
	DueDate    string     `json:"due_date,omitempty"`
	CreatedBy  string     `json:"created_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	DoneAt     *time.Time `json:"done_at,omitempty"`
	DoneBy     string     `json:"done_by,omitempty"`
}
