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

func TestPromiscuousSkipsBridgePorts(t *testing.T) {
	root := t.TempDir()
	mk := func(name, flags string, brport bool) {
		d := filepath.Join(root, name)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "flags"), []byte(flags+"\n"), 0o644)
		if brport {
			_ = os.MkdirAll(filepath.Join(d, "brport"), 0o755)
		}
	}
	mk("veth0b9f2bb", "0x1303", true) // Docker, Port an docker0/br-*
	mk("fwpr113p0", "0x1303", true)   // Proxmox-Firewall-Bridge
	mk("eth0", "0x1303", false)       // echte Schnittstelle im Promiscuous-Modus
	mk("eth1", "0x1003", false)       // normal
	f := promiscuousIn(root)
	if len(f) != 1 || f[0].Item != "eth0" {
		t.Fatalf("erwartet nur eth0: %+v", f)
	}
}

func TestBenignTempDir(t *testing.T) {
	for p, want := range map[string]bool{
		"/tmp/oscap.0BIARk":        true,
		"/tmp/oscap.0BIARk/debian": false, // nur die oberste Ebene zählt (SkipDir greift dort)
		"/tmp/evil":                false,
		"/var/tmp/oscap.x":         true,
	} {
		root := "/tmp"
		if p[:8] == "/var/tmp" {
			root = "/var/tmp"
		}
		if got := benignTempDir(p, root); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
}
