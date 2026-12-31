//go:build linux

package collect

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// UninstallSoftware entfernt ein Paket aus der Softwareliste über den Paketmanager. Auf
// Linux ist der Name in der Softwareliste der Paketname (dpkg/rpm/pacman). Entfernt wird
// ohne Purge: Konfigurationsdateien bleiben, wie bei „apt remove“.
func UninstallSoftware(ctx context.Context, name, _ string) (int, string) {
	if !ValidPackageName(name) {
		return 2, "ungültiger Paketname: " + name
	}
	var args []string
	var env []string
	switch {
	case have("pacman"):
		args = []string{"pacman", "-R", "--noconfirm", "--", name}
	case have("apt-get"):
		args = []string{"apt-get", "remove", "-y", "--", name}
		env = []string{"DEBIAN_FRONTEND=noninteractive"}
	case have("dnf"):
		args = []string{"dnf", "-y", "remove", "--", name}
	case have("apk"):
		args = []string{"apk", "del", "--", name}
	default:
		return -1, "kein unterstützter Paketmanager gefunden"
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	text := strings.Join(args, " ") + "\n" + string(out)
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), capOutput(text)
		}
		return 1, capOutput(text + err.Error())
	}
	return 0, capOutput(text)
}
