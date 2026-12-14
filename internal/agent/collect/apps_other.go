//go:build !windows

package collect

import (
	"context"
	"os/exec"

	"github.com/boonkerz/roster/internal/shared"
)

// Unter Linux/macOS/BSD aktualisiert der Paketmanager auch die Programme anderer
// Hersteller (Repos von Google, Mozilla …) – die stehen bei den OS-Updates.
func appUpdateList(context.Context) ([]shared.AppUpdate, bool) { return nil, false }

func UpgradeApps(context.Context, []shared.AppUpdate) (int, string) {
	return -1, "Programm-Updates gibt es nur unter Windows (winget/Chocolatey)"
}

// installChocolatey gibt es nur unter Windows.
func installChocolatey(context.Context) (string, error) { return "", errChocoMissing }

// pkgExe findet einen Paketmanager im PATH. "" = nicht vorhanden.
func pkgExe(name string) string {
	p, _ := exec.LookPath(name)
	return p
}

// LookupPackages: außerhalb von Windows ist der Name in der Softwareliste schon die
// Paketkennung (dpkg/rpm/pacman/apk) – keine Suche nötig.
func LookupPackages(context.Context, string) PackageLookup {
	return PackageLookup{Candidates: []PackageCandidate{}}
}
