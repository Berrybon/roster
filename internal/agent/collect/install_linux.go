//go:build linux

package collect

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// InstallUpdates installiert ausstehende Updates über den vorhandenen Paketmanager.
// Ist names leer, werden alle Updates installiert, sonst nur die genannten Pakete.
// full=true nutzt bei apt „full-upgrade" (dist-upgrade), das auch Updates mit neuen
// Abhängigkeiten / Paketwechseln durchzieht (z. B. Kernel); false = konservatives
// „upgrade" (entfernt nie etwas). Läuft mit den Rechten des Agent-Dienstes (i.d.R. root).
// phased=true nimmt unter Ubuntu auch per Phasing zurückgestellte Updates mit
// (APT::Get::Always-Include-Phased-Updates).
func InstallUpdates(ctx context.Context, names []string, full, phased bool) (int, string) {
	// Paketnamen kommen vom Server: nie in eine Shell-Zeile einsetzen und nichts
	// annehmen, was der Paketmanager als Option lesen würde.
	for _, n := range names {
		if !ValidPackageName(n) {
			return 2, "ungültiger Paketname: " + n
		}
	}
	var aptOpt []string
	if phased {
		aptOpt = []string{"-o", "APT::Get::Always-Include-Phased-Updates=true"}
	}
	specific := len(names) > 0
	var steps [][]string // nacheinander, Abbruch beim ersten Fehler (wie „&&“)
	var env []string
	switch {
	case have("pacman"):
		if specific {
			// Arch unterstützt keine Teil-Upgrades (Arch Wiki „Partial upgrades are
			// unsupported“): pacman -S <Paket> ohne vorherige Vollsynchronisation kann
			// das System inkonsistent und pacman selbst unbrauchbar machen.
			return 2, "Arch Linux unterstützt keine Teil-Upgrades (pacman -S <Paket>) – das kann pacman selbst unbrauchbar machen. Nur vollständige Aktualisierung (pacman -Syu) möglich."
		}
		steps = [][]string{{"pacman", "-Syu", "--noconfirm"}}
	case have("apt-get"):
		env = []string{"DEBIAN_FRONTEND=noninteractive"}
		install := append([]string{"apt-get"}, aptOpt...)
		if specific {
			install = append(append(install, "install", "--only-upgrade", "-y", "--"), names...)
		} else {
			if full {
				// dist-upgrade installiert neue Abhängigkeiten ohnehin; --with-new-pkgs gilt
				// nur für upgrade – apt 3 (Debian 13, Proxmox 9) bricht mit der Kombination ab
				// („--with-new-pkgs is not understood in combination with the other options“).
				install = append(install, "-y", "dist-upgrade")
			} else {
				install = append(install, "--with-new-pkgs", "-y", "upgrade")
			}
		}
		steps = [][]string{{"apt-get", "update"}, install}
	case have("dnf"):
		if specific {
			steps = [][]string{append([]string{"dnf", "-y", "upgrade", "--"}, names...)}
		} else {
			steps = [][]string{{"dnf", "-y", "upgrade"}}
		}
	case have("apk"):
		upgrade := []string{"apk", "upgrade"}
		if specific {
			// apk upgrade erwartet den bloßen Paketnamen, nicht den voll
			// versionierten Token (z. B. "busybox", nicht "busybox-1.36.0-r9").
			upgrade = append(upgrade, apkBaseNames(names)...)
		}
		steps = [][]string{{"apk", "update"}, upgrade}
	default:
		return -1, "kein unterstützter Paketmanager gefunden"
	}
	var all strings.Builder
	for _, st := range steps {
		cmd := exec.CommandContext(ctx, st[0], st[1:]...)
		if env != nil {
			cmd.Env = append(os.Environ(), env...)
		}
		out, err := cmd.CombinedOutput()
		all.Write(out)
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode(), capOutput(all.String())
			}
			return -1, capOutput(all.String() + err.Error())
		}
	}
	return 0, capOutput(all.String())
}

// apkBaseNames wandelt voll versionierte apk-Tokens (wie sie `apk version -l`
// liefert) in bloße Paketnamen um, getrennt durch Leerzeichen. Das Suffix
// "-<version>-r<rev>" wird entfernt; sieht ein Token nicht danach aus, bleibt es
// unverändert (z. B. wenn schon ein bloßer Name übergeben wurde).
func apkBaseNames(names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, apkBaseName(n))
	}
	return out
}

func apkBaseName(s string) string {
	i := strings.LastIndex(s, "-")
	if i < 0 || i == len(s)-1 {
		return s
	}
	rev := s[i+1:] // erwartet "rN"
	if len(rev) < 2 || rev[0] != 'r' || !isDigits(rev[1:]) {
		return s
	}
	j := strings.LastIndex(s[:i], "-")
	if j < 0 || i == j+1 {
		return s
	}
	ver := s[j+1 : i] // erwartet Versionsteil, beginnend mit Ziffer
	if ver == "" || ver[0] < '0' || ver[0] > '9' {
		return s
	}
	return s[:j]
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
