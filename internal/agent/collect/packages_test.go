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

	exit, out := InstallPackage(ctx, map[string]string{"pacman": "vorhanden"}, PackageInstall)
	if exit != 0 || !strings.Contains(out, "bereits installiert") {
		t.Fatalf("installiert: %d %s", exit, out)
	}
	exit, out = InstallPackage(ctx, map[string]string{"pacman": "neu"}, PackageInstall)
	if exit != 0 || !strings.Contains(out, "ok -S --noconfirm neu") {
		t.Fatalf("neu: %d %s", exit, out)
	}
	exit, out = InstallPackage(ctx, map[string]string{"pacman": "vorhanden"}, PackageUpdate)
	if exit != 0 || !strings.Contains(out, "ok -S --noconfirm vorhanden") {
		t.Fatalf("update: %d %s", exit, out)
	}
	calls, _ := os.ReadFile(log)
	if strings.Count(string(calls), "-S") != 2 {
		t.Fatalf("aufrufe:\n%s", calls)
	}
	if exit, _ := InstallPackage(ctx, map[string]string{"pacman": "--config=x"}, PackageInstall); exit != 2 {
		t.Fatal("ungültige ID akzeptiert")
	}
}
