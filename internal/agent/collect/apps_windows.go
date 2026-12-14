//go:build windows

package collect

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

// wingetExe findet winget auch im Dienstkontext (SYSTEM): Dort fehlt der App-Alias
// im PATH, die Datei liegt aber im Paket von „App Installer“ unter WindowsApps.
func wingetExe() string {
	if p, err := exec.LookPath("winget"); err == nil {
		return p
	}
	pf := os.Getenv("ProgramFiles")
	if pf == "" {
		pf = `C:\Program Files`
	}
	var found []string
	for _, arch := range []string{"x64", "arm64"} {
		m, _ := filepath.Glob(filepath.Join(pf, "WindowsApps", "Microsoft.DesktopAppInstaller_*_"+arch+"__8wekyb3d8bbwe", "winget.exe"))
		found = append(found, m...)
	}
	if len(found) == 0 {
		return ""
	}
	sort.Strings(found) // höchste Version zuletzt (gleich lange Versionsteile vorausgesetzt)
	return found[len(found)-1]
}

func chocoExe() string {
	if p, err := exec.LookPath("choco"); err == nil {
		return p
	}
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	p := filepath.Join(pd, "chocolatey", "bin", "choco.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

// runWinget ruft winget auf; ältere Versionen kennen --disable-interactivity nicht
// und bekommen den Aufruf dann ohne.
func runWinget(ctx context.Context, exe string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, exe, append(args, "--disable-interactivity")...).CombinedOutput()
	if err != nil && strings.Contains(strings.ToLower(string(out)), "disable-interactivity") {
		out, err = exec.CommandContext(ctx, exe, args...).CombinedOutput()
	}
	return string(out), err
}

func appUpdateList(ctx context.Context) ([]shared.AppUpdate, bool) {
	var apps []shared.AppUpdate
	checked := false
	if exe := wingetExe(); exe != "" {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		out, _ := runWinget(cctx, exe, "upgrade", "--accept-source-agreements")
		cancel()
		// winget beendet sich auch bei Erfolg mit Codes ≠ 0 – die Tabelle zählt.
		if cctx.Err() == nil {
			apps = append(apps, parseWingetUpgrade(out)...)
			checked = true
		}
	}
	if exe := chocoExe(); exe != "" {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		out, err := exec.CommandContext(cctx, exe, "outdated", "-r", "--ignore-unfound").Output()
		cancel()
		if err == nil || len(out) > 0 {
			apps = append(apps, parseChocoOutdated(string(out))...)
			checked = true
		}
	}
	return apps, checked
}

// UpgradeApps aktualisiert die angegebenen Programme nacheinander.
func UpgradeApps(ctx context.Context, apps []shared.AppUpdate) (int, string) {
	var b strings.Builder
	failed := 0
	winget, choco := wingetExe(), chocoExe()
	for _, a := range apps {
		if !ValidPackageName(a.ID) {
			failed++
			b.WriteString(a.ID + ": ungültige Paket-ID\n")
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		var out string
		var err error
		switch {
		case a.Manager == "winget" && winget != "":
			out, err = runWinget(cctx, winget, "upgrade", "--id", a.ID, "--exact", "--silent",
				"--accept-package-agreements", "--accept-source-agreements")
		case a.Manager == "choco" && choco != "":
			var o []byte
			o, err = exec.CommandContext(cctx, choco, "upgrade", a.ID, "-y", "--no-progress").CombinedOutput()
			out = string(o)
		default:
			err = os.ErrNotExist
			out = a.Manager + " ist auf diesem Gerät nicht verfügbar"
		}
		cancel()
		status := "ok"
		if err != nil {
			failed++
			status = "fehlgeschlagen"
		}
		b.WriteString(a.Manager + " " + a.ID + ": " + status + "\n")
		if err != nil {
			b.WriteString(lastLines(out, 6) + "\n")
		}
	}
	exit := 0
	if failed > 0 {
		exit = 1
	}
	return exit, capOutput(b.String())
}

// pkgExe findet einen Paketmanager auch dort, wo er nicht im PATH des Dienstes liegt
// (winget unter SYSTEM, choco nach frischer Installation). "" = nicht vorhanden.
func pkgExe(name string) string {
	switch name {
	case "winget":
		return wingetExe()
	case "choco":
		return chocoExe()
	}
	p, _ := exec.LookPath(name)
	return p
}

// LookupPackages sucht winget-/Chocolatey-Kennungen zu einem Programmnamen aus der
// Softwareliste: zuerst unter den installierten Paketen (winget list), sonst im
// winget-Katalog; dazu passende Chocolatey-Pakete, falls Chocolatey vorhanden ist.
func LookupPackages(ctx context.Context, name string) PackageLookup {
	res := PackageLookup{Candidates: []PackageCandidate{}}
	if exe := wingetExe(); exe != "" {
		res.Winget = true
		cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		out, _ := runWinget(cctx, exe, "list", "--name", name, "--accept-source-agreements")
		found := parseWingetList(out)
		if len(found) == 0 {
			out, _ = runWinget(cctx, exe, "search", "--name", name, "--source", "winget", "--accept-source-agreements")
			found = parseWingetList(out)
		}
		cancel()
		res.Candidates = append(res.Candidates, firstN(found, 10)...)
	}
	if exe := chocoExe(); exe != "" {
		res.Choco = true
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		out, _ := exec.CommandContext(cctx, exe, "list", "-r").Output() // installierte (choco ≥ 2)
		first := strings.ToLower(strings.Fields(name + " x")[0])        // erstes Wort des Programmnamens
		var found []PackageCandidate
		for _, c := range parseChocoList(string(out)) {
			if strings.Contains(strings.ToLower(name), strings.ToLower(c.ID)) || strings.Contains(strings.ToLower(c.ID), first) {
				found = append(found, c)
			}
		}
		if len(found) == 0 { // nicht lokal über choco installiert: im Community-Repository suchen
			out, _ = exec.CommandContext(cctx, exe, "search", first, "-r", "--page-size", "10").Output()
			found = parseChocoList(string(out))
		}
		cancel()
		res.Candidates = append(res.Candidates, firstN(found, 10)...)
	}
	return res
}

func firstN(l []PackageCandidate, n int) []PackageCandidate {
	if len(l) > n {
		return l[:n]
	}
	return l
}

// chocoInstallScript ist der offizielle Installationsweg von Chocolatey
// (https://chocolatey.org/install): TLS 1.2 erzwingen, install.ps1 laden und ausführen.
const chocoInstallScript = `Set-ExecutionPolicy Bypass -Scope Process -Force; ` +
	`[System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor 3072; ` +
	`iex ((New-Object System.Net.WebClient).DownloadString('https://community.chocolatey.org/install.ps1'))`

// installChocolatey installiert den Chocolatey-Client (nur auf ausdrücklichen Wunsch einer
// Sammelaktion). Danach liegt choco.exe unter %ProgramData%\chocolatey\bin – chocoExe findet
// es dort, auch wenn der PATH des Agent-Prozesses noch alt ist.
func installChocolatey(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", chocoInstallScript).CombinedOutput()
	if err == nil && chocoExe() == "" {
		err = errChocoMissing
	}
	return string(out), err
}
