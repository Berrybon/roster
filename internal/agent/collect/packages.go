package collect

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Paketaktionen der Software-Verteilung.
const (
	PackageInstall = "install" // nur installieren – ein vorhandenes Paket bleibt unverändert
	PackageUpdate  = "update"  // vorhandenes Paket aktualisieren
)

type pkgMgr struct {
	key, bin  string
	install   []string // "{id}" wird durch die Paket-ID ersetzt
	update    []string
	installed []string // Prüfbefehl: Exit 0 (und Ausgabe enthält die ID) = schon installiert; leer = Manager prüft selbst
	env       []string
}

func pkgManagers() []pkgMgr {
	switch runtime.GOOS {
	case "windows":
		return []pkgMgr{
			{key: "winget", bin: "winget",
				// --no-upgrade zusätzlich zur Prüfung: winget list kürzt lange IDs in der Tabelle.
				install:   []string{"install", "--id", "{id}", "-e", "--silent", "--no-upgrade", "--accept-package-agreements", "--accept-source-agreements"},
				update:    []string{"upgrade", "--id", "{id}", "-e", "--silent", "--accept-package-agreements", "--accept-source-agreements"},
				installed: []string{"list", "--id", "{id}", "-e", "--accept-source-agreements"}},
			// choco install lässt ein installiertes Paket ohne --force unverändert.
			{key: "choco", bin: "choco", install: []string{"install", "{id}", "-y"}, update: []string{"upgrade", "{id}", "-y"}},
		}
	case "linux":
		return []pkgMgr{
			{key: "apt", bin: "apt-get", install: []string{"install", "-y", "--no-upgrade", "{id}"},
				update: []string{"install", "-y", "--only-upgrade", "{id}"}, env: []string{"DEBIAN_FRONTEND=noninteractive"}},
			{key: "dnf", bin: "dnf", install: []string{"install", "-y", "{id}"}, update: []string{"upgrade", "-y", "{id}"},
				installed: []string{"@rpm", "-q", "{id}"}},
			{key: "pacman", bin: "pacman", install: []string{"-S", "--noconfirm", "{id}"}, update: []string{"-S", "--noconfirm", "{id}"},
				installed: []string{"@pacman", "-Q", "{id}"}},
			{key: "apk", bin: "apk", install: []string{"add", "{id}"}, update: []string{"add", "-u", "{id}"},
				installed: []string{"@apk", "info", "-e", "{id}"}},
		}
	case "darwin":
		return []pkgMgr{
			{key: "brew", bin: "brew", install: []string{"install", "{id}"}, update: []string{"upgrade", "{id}"},
				env: []string{"HOMEBREW_NO_INSTALL_UPGRADE=1"}},
		}
	}
	return nil
}

func withID(args []string, id string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if a == "{id}" {
			out[i] = id
		} else {
			out[i] = a
		}
	}
	return out
}

// InstallPackage installiert (mode install) bzw. aktualisiert (mode update) ein Paket über
// den verfügbaren Paketmanager. ids enthält die Paket-Kennung je Manager. Beim Installieren
// bleibt ein schon vorhandenes Paket unangetastet – ein ungewolltes Upgrade kann Treiber
// entfernen, bevor die neue Version geladen ist (z. B. Netzwerktreiber in virtio-win).
// bootstrapChoco: fehlt Chocolatey, hat das Paket eine Chocolatey-Kennung und kann winget
// es nicht übernehmen, wird zuerst der Chocolatey-Client installiert (Windows).
// Rückgabe: Exit-Code + kombinierte Ausgabe.
func InstallPackage(ctx context.Context, ids map[string]string, mode string, bootstrapChoco bool) (int, string) {
	if mode != PackageUpdate {
		mode = PackageInstall
	}
	if bootstrapChoco && needsChocoBootstrap(runtime.GOOS, ids, pkgExe) {
		if id := ids["choco"]; !ValidPackageName(id) {
			return 2, "ungültige Paket-ID für choco: " + id
		}
		out, err := installChocolatey(ctx)
		if err != nil {
			return 1, "Chocolatey-Installation fehlgeschlagen: " + err.Error() + "\n" + out
		}
		exit, rest := InstallPackage(ctx, ids, mode, false)
		return exit, "Chocolatey installiert.\n" + rest
	}
	var missing []string // Manager mit Paket-ID, die auf dem Gerät fehlen
	for _, m := range pkgManagers() {
		id := ids[m.key]
		if id == "" {
			continue
		}
		if !ValidPackageName(id) {
			return 2, "ungültige Paket-ID für " + m.key + ": " + id
		}
		bin := pkgExe(m.bin)
		if bin == "" {
			missing = append(missing, m.key)
			continue
		}
		env := os.Environ()
		if m.env != nil {
			env = append(env, m.env...)
		}
		if mode == PackageInstall && len(m.installed) > 0 {
			cbin, cargs := bin, withID(m.installed, id)
			if strings.HasPrefix(cargs[0], "@") {
				if cbin = pkgExe(cargs[0][1:]); cbin == "" {
					cbin = bin
				}
				cargs = cargs[1:]
			}
			c := exec.CommandContext(ctx, cbin, cargs...)
			c.Env = env
			if out, err := c.CombinedOutput(); err == nil && strings.Contains(strings.ToLower(string(out)), strings.ToLower(id)) {
				return 0, m.key + " " + id + ": bereits installiert – nichts geändert (zum Aktualisieren „Aktualisieren“ wählen)"
			}
		}
		args := m.install
		if mode == PackageUpdate {
			args = m.update
		}
		cmd := exec.CommandContext(ctx, bin, withID(args, id)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil && m.key == "winget" && strings.Contains(strings.ToLower(string(out)), "no-upgrade") {
			// Ältere winget-Versionen kennen --no-upgrade nicht: ohne erneut versuchen
			// (die Prüfung oben hat ein installiertes Paket dann schon abgefangen).
			var rest []string
			for _, a := range withID(args, id) {
				if a != "--no-upgrade" {
					rest = append(rest, a)
				}
			}
			cmd = exec.CommandContext(ctx, bin, rest...)
			cmd.Env = env
			out, err = cmd.CombinedOutput()
		}
		exit := 0
		if err != nil {
			exit = 1
			if ee, ok := err.(*exec.ExitError); ok {
				exit = ee.ExitCode()
			}
		}
		return exit, m.key + " " + id + ":\n" + string(out)
	}
	if len(missing) > 0 {
		msg := strings.Join(missing, ", ") + " ist auf diesem Gerät nicht installiert"
		if runtime.GOOS == "windows" && containsStr(missing, "winget") {
			msg += " (Windows Server bringt winget nicht mit; z. B. per PowerShell als Admin: Install-Module Microsoft.WinGet.Client; Repair-WinGetPackageManager -AllUsers – oder dem Paket eine Chocolatey-Kennung geben)"
		}
		if runtime.GOOS == "windows" && containsStr(missing, "choco") {
			msg += " (Chocolatey installiert der Agent mit, wenn in der Sammelaktion „Chocolatey bei Bedarf installieren“ gewählt ist)"
		}
		return -1, msg
	}
	return -1, "kein passender Paketmanager oder keine Paket-ID für dieses System (" + runtime.GOOS + ")"
}

// ValidPackageName lässt nur übliche Paketnamen/-IDs zu (Buchstaben, Ziffern und
// . _ + - : @ ~ /), nie mit „-“ am Anfang – der Paketmanager würde sie sonst als
// Option lesen (z. B. „--config=…“ oder „-o APT::…“).
func ValidPackageName(s string) bool {
	if s == "" || len(s) > 256 || s[0] == '-' {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.ContainsRune("._+-:@~/", c):
		default:
			return false
		}
	}
	return true
}

var errChocoMissing = errors.New("choco.exe danach nicht gefunden")

// needsChocoBootstrap: Chocolatey muss erst installiert werden, wenn das Paket eine
// Chocolatey-Kennung hat, choco fehlt und winget das Paket nicht übernehmen kann
// (keine winget-Kennung oder kein winget). Nur unter Windows.
func needsChocoBootstrap(goos string, ids map[string]string, exe func(string) string) bool {
	if goos != "windows" || ids["choco"] == "" || exe("choco") != "" {
		return false
	}
	return ids["winget"] == "" || exe("winget") == ""
}
