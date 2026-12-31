//go:build !linux && !windows

package collect

import "context"

// UninstallSoftware ist auf diesem OS nicht umgesetzt (macOS-Apps haben keinen
// einheitlichen Deinstallationsweg).
func UninstallSoftware(_ context.Context, _, _ string) (int, string) {
	return -1, "Deinstallation auf diesem Betriebssystem nicht unterstützt"
}
