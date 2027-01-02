// Package perm hält die lokal in der agent.yaml gesetzten Sperren (permissions).
// Der Agent prüft sie selbst; der Server kann sie weder sehen noch ändern – er
// bekommt nur die Liste der gesperrten Funktionen zur Anzeige.
//
// Regel: nicht gesetzt = erlaubt (bestehende Installationen laufen unverändert),
// true = erlaubt, false = gesperrt.
package perm

import (
	"sort"
	"sync"
)

// Funktionen, die sich in der agent.yaml sperren lassen.
const (
	Terminal       = "terminal"        // Remote-Terminal
	RemoteDesktop  = "remote_desktop"  // Fernsteuerung (VNC)
	Files          = "files"           // Dateien lesen/schreiben/löschen, Datei-Sitzung
	Scripts        = "scripts"         // Skripte, Tasks, Skript-Checks, Abläufe
	Software       = "software"        // Updates/Pakete/Apps installieren oder entfernen
	Services       = "services"        // Dienste, Prozesse, Container steuern; Auflösung setzen
	GuestPower     = "guest_power"     // Proxmox-Gäste starten/stoppen, Backups/Prune anstoßen
	Reboot         = "reboot"          // Neustart des Geräts
	ActiveResponse = "active_response" // IPs sperren, Benutzer sperren
	AgentUpdate    = "agent_update"    // Agent-Update (automatisch und auf Anforderung)
)

// All ist die Liste aller sperrbaren Funktionen (für Doku und Validierung).
var All = []string{Terminal, RemoteDesktop, Files, Scripts, Software, Services, GuestPower, Reboot, ActiveResponse, AgentUpdate}

var (
	mu     sync.RWMutex
	denied = map[string]bool{}
)

// Set übernimmt die Einstellungen aus der Konfiguration. Nur ausdrücklich auf
// false gesetzte Einträge sperren.
func Set(p map[string]bool) {
	mu.Lock()
	defer mu.Unlock()
	denied = map[string]bool{}
	for k, v := range p {
		if !v {
			denied[k] = true
		}
	}
}

// Deny sperrt Funktionen zusätzlich (z. B. aus den älteren disable_*-Schaltern).
func Deny(names ...string) {
	mu.Lock()
	defer mu.Unlock()
	for _, n := range names {
		denied[n] = true
	}
}

// Allowed meldet, ob eine Funktion erlaubt ist.
func Allowed(name string) bool {
	mu.RLock()
	defer mu.RUnlock()
	return !denied[name]
}

// Disabled liefert die gesperrten Funktionen sortiert (für das Inventar).
func Disabled() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(denied))
	for k := range denied {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Message ist die Rückmeldung an den Server, wenn eine gesperrte Funktion angefordert wird.
func Message(name string) string {
	return "Auf diesem Gerät lokal gesperrt (agent.yaml: permissions." + name + ": false)"
}

// ForCommand ordnet einem Server-Befehl die Funktion zu, die er braucht.
// "" = immer erlaubt (reine Abfragen wie Inventar, Dienstliste, Update-Suche).
func ForCommand(cmdType string) string {
	switch cmdType {
	case "run_script", "run_flow", "run_task":
		return Scripts
	case "install_updates", "install_package", "uninstall_software", "update_apps", "docker_update":
		return Software
	case "service_control", "process_kill", "docker_start", "docker_stop", "docker_restart", "set_resolution":
		return Services
	case "proxmox_backup", "proxmox_prune", "proxmox_start", "proxmox_stop", "proxmox_shutdown", "proxmox_reboot":
		return GuestPower
	case "read_file", "write_file", "make_dir", "delete_path", "browse_dir":
		return Files
	case "block_ip", "unblock_ip", "lock_user", "unlock_user":
		return ActiveResponse
	case "reboot":
		return Reboot
	case "update_agent":
		return AgentUpdate
	}
	return ""
}
