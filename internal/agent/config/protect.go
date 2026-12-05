package config

import (
	"bytes"
	"os"
	"regexp"
)

// enrollTokenLine trifft die Zeile enrollment_token: … (auch eingerückt/kommentarlos).
var enrollTokenLine = regexp.MustCompile(`(?m)^[ \t]*enrollment_token[ \t]*:.*(\r?\n|$)`)

// StripEnrollmentToken entfernt das Enrollment-Token aus der Konfigurationsdatei,
// sobald der Agent enrolled ist – es wird nicht mehr gebraucht und könnte sonst von
// jedem, der die Datei lesen kann, für weitere (gefälschte) Geräte benutzt werden.
// Formatierung und Kommentare bleiben erhalten. Liefert true, wenn etwas entfernt wurde.
func StripEnrollmentToken(configPath string) (bool, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return false, err
	}
	out := enrollTokenLine.ReplaceAll(data, nil)
	if bytes.Equal(out, data) {
		return false, nil
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(configPath); err == nil {
		mode = st.Mode().Perm() &^ 0o077
	}
	tmp := configPath + ".tmp"
	if err := os.WriteFile(tmp, out, mode); err != nil {
		return false, err
	}
	protectFile(tmp)
	if err := os.Rename(tmp, configPath); err != nil {
		os.Remove(tmp)
		return false, err
	}
	return true, nil
}

// ProtectFiles beschränkt die Zugriffsrechte der Agent-Dateien (Konfiguration, State mit
// Agent-Token, Log) auf root bzw. SYSTEM + Administratoren. Fehlende Dateien werden
// übersprungen; Fehler sind nicht fatal.
func ProtectFiles(paths ...string) {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		protectFile(p)
	}
}
