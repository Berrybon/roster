//go:build linux

package rootcheck

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsELF(t *testing.T) {
	dir := t.TempDir()
	elf := filepath.Join(dir, "a.bin")
	_ = os.WriteFile(elf, []byte("\x7fELF\x02\x01\x01"), 0o644)
	txt := filepath.Join(dir, "b.txt")
	_ = os.WriteFile(txt, []byte("hello"), 0o644)
	if !isELF(elf) || isELF(txt) {
		t.Fatal("ELF-Erkennung")
	}
}

func TestKnownPathsGlob(t *testing.T) {
	// Nur Syntaxprüfung der Muster – auf dem Entwicklungsrechner darf nichts gefunden werden.
	for _, p := range knownRootkitPaths {
		if _, err := filepath.Match(p, ""); err != nil {
			t.Errorf("ungültiges Muster %q: %v", p, err)
		}
	}
	if f := knownPaths(); len(f) != 0 {
		t.Logf("Hinweis: Rootkit-Marker auf diesem System: %+v", f)
	}
}

func TestFilterDevFiles(t *testing.T) {
	names := []string{"core", "null", "tty1", "tty", ".lxc-boot-id", "ttyS0x", "evil"}
	host := filterDevFiles(names, false)
	if len(host) != 6 || host[0] != "null" {
		t.Fatalf("Host: %v", host)
	}
	ct := filterDevFiles(names, true)
	if len(ct) != 2 || ct[0] != "ttyS0x" || ct[1] != "evil" {
		t.Fatalf("Container: %v", ct)
	}
	if !containerEnv([]byte("PATH=/bin\x00container=lxc\x00")) || containerEnv([]byte("PATH=/bin\x00HOME=/root")) {
		t.Fatal("containerEnv")
	}
}
