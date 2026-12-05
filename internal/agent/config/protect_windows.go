//go:build windows

package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// protectFile setzt eine eigene ACL ohne Vererbung: nur SYSTEM (S-1-5-18) und die
// Administratoren (S-1-5-32-544) haben Zugriff. Unter C:\ProgramData erben Dateien
// sonst Lesezugriff für alle Benutzer – samt Agent-Token im State. icacls gehört zu
// jedem Windows (auch Server 2012) und versteht SIDs mit *.
func protectFile(path string) {
	icacls := filepath.Join(os.Getenv("SystemRoot"), "System32", "icacls.exe")
	if os.Getenv("SystemRoot") == "" {
		icacls = "icacls.exe"
	}
	cmd := exec.Command(icacls, path, "/inheritance:r",
		"/grant:r", "*S-1-5-18:F", "*S-1-5-32-544:F", "/C", "/Q")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
}
