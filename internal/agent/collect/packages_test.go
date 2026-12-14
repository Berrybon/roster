//go:build linux

package collect

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Installieren lässt ein vorhandenes Paket unangetastet; Aktualisieren ruft den Manager auf.
func TestInstallPackageModes(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	script := `#!/bin/sh
echo "$@" >> ` + log + `
if [ "$1" = "-Q" ]; then
  [ "$2" = "vorhanden" ] && { echo "vorhanden 1.0-1"; exit 0; }
  echo "error: package '$2' was not found"; exit 1
fi
echo "ok $@"
`
	if err := os.WriteFile(filepath.Join(dir, "pacman"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ctx := context.Background()

	exit, out := InstallPackage(ctx, map[string]string{"pacman": "vorhanden"}, PackageInstall, false)
	if exit != 0 || !strings.Contains(out, "bereits installiert") {
		t.Fatalf("installiert: %d %s", exit, out)
	}
	exit, out = InstallPackage(ctx, map[string]string{"pacman": "neu"}, PackageInstall, false)
	if exit != 0 || !strings.Contains(out, "ok -S --noconfirm neu") {
		t.Fatalf("neu: %d %s", exit, out)
	}
	exit, out = InstallPackage(ctx, map[string]string{"pacman": "vorhanden"}, PackageUpdate, false)
	if exit != 0 || !strings.Contains(out, "ok -S --noconfirm vorhanden") {
		t.Fatalf("update: %d %s", exit, out)
	}
	calls, _ := os.ReadFile(log)
	if strings.Count(string(calls), "-S") != 2 {
		t.Fatalf("aufrufe:\n%s", calls)
	}
	if exit, _ := InstallPackage(ctx, map[string]string{"pacman": "--config=x"}, PackageInstall, false); exit != 2 {
		t.Fatal("ungültige ID akzeptiert")
	}
}

func TestNeedsChocoBootstrap(t *testing.T) {
	have := func(m ...string) func(string) string {
		return func(n string) string {
			for _, x := range m {
				if x == n {
					return `C:\\` + n + ".exe"
				}
			}
			return ""
		}
	}
	cases := []struct {
		name string
		goos string
		ids  map[string]string
		exe  func(string) string
		want bool
	}{
		{"choco fehlt, nur choco-ID", "windows", map[string]string{"choco": "7zip"}, have("winget"), true},
		{"choco fehlt, winget übernimmt", "windows", map[string]string{"choco": "7zip", "winget": "7zip.7zip"}, have("winget"), false},
		{"choco fehlt, winget fehlt auch", "windows", map[string]string{"choco": "7zip", "winget": "7zip.7zip"}, have(), true},
		{"choco vorhanden", "windows", map[string]string{"choco": "7zip"}, have("choco"), false},
		{"keine choco-ID", "windows", map[string]string{"winget": "x"}, have(), false},
		{"nicht Windows", "linux", map[string]string{"choco": "7zip"}, have(), false},
	}
	for _, c := range cases {
		if got := needsChocoBootstrap(c.goos, c.ids, c.exe); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
