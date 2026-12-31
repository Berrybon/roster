package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/kardianos/service"
)

// logWriter liefert das Ziel des Agent-Protokolls: stderr – und als Windows-Dienst
// stattdessen die Datei agent.log neben der Konfiguration (C:\ProgramData\Roster), weil
// der Service Control Manager stderr verwirft und ein Hänger sonst nicht nachvollziehbar
// ist. Ab 5 MB wird die Datei zu agent.log.1 gedreht.
func logWriter(configPath string) io.Writer {
	if runtime.GOOS != "windows" || service.Interactive() {
		return os.Stderr
	}
	path := filepath.Join(filepath.Dir(configPath), "agent.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 5<<20 {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return os.Stderr
	}
	// Nur in die Datei: Ein Dienst hat kein gültiges stderr, und io.MultiWriter bricht
	// beim ersten Fehler ab – mit stderr vorne kam nie etwas in der Datei an, agent.log
	// blieb seit 0.18.12 auf jedem Windows-Dienst leer (Discussion #42).
	return f
}
