//go:build !windows

package collect

import (
	"context"

	"github.com/boonkerz/roster/internal/shared"
)

// Unter Linux/macOS/BSD aktualisiert der Paketmanager auch die Programme anderer
// Hersteller (Repos von Google, Mozilla …) – die stehen bei den OS-Updates.
func appUpdateList(context.Context) ([]shared.AppUpdate, bool) { return nil, false }

func UpgradeApps(context.Context, []shared.AppUpdate) (int, string) {
	return -1, "Programm-Updates gibt es nur unter Windows (winget/Chocolatey)"
}
