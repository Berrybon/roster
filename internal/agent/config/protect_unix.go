//go:build !windows

package config

import "os"

// protectFile entzieht Gruppe und anderen alle Rechte (0600 bzw. 0700).
func protectFile(path string) {
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	if perm := st.Mode().Perm(); perm&0o077 != 0 {
		_ = os.Chmod(path, perm&^0o077)
	}
}
