//go:build linux

package collect

import (
	"context"
	"testing"
)

// Namen, die keine Paketnamen sind (Leerzeichen, Optionen), erreichen den Paketmanager nie.
func TestUninstallSoftwareRejectsInvalidNames(t *testing.T) {
	for _, n := range []string{"", "-y", "foo bar", "x;rm -rf /", "$(id)"} {
		if exit, _ := UninstallSoftware(context.Background(), n, ""); exit != 2 {
			t.Errorf("%q: exit %d, erwartet 2", n, exit)
		}
	}
}
