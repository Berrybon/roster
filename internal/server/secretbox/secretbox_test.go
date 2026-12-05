package secretbox

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSealOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	k, created, err := LoadOrCreateKeyFile(path)
	if err != nil || !created {
		t.Fatal(err, created)
	}
	k2, created, err := LoadOrCreateKeyFile(path)
	if err != nil || created || string(k) != string(k2) {
		t.Fatal("schlüssel nicht wieder gelesen", err)
	}
	b, _ := New(k)
	enc, _ := b.Seal("JBSWY3DPEHPK3PXP")
	if !strings.HasPrefix(enc, Prefix) || strings.Contains(enc, "JBSWY3") {
		t.Fatal(enc)
	}
	if again, _ := b.Seal(enc); again != enc {
		t.Fatal("doppelt verschlüsselt")
	}
	if pt, err := b.Open(enc); err != nil || pt != "JBSWY3DPEHPK3PXP" {
		t.Fatal(pt, err)
	}
	if pt, _ := b.Open("klartext"); pt != "klartext" {
		t.Fatal("altbestand")
	}
	other, _ := New(make([]byte, 32))
	if _, err := other.Open(enc); err == nil {
		t.Fatal("falscher schlüssel akzeptiert")
	}
	var none *Box
	if _, err := none.Open(enc); err != ErrNoKey {
		t.Fatal(err)
	}
	if _, err := DecodeKey(strings.Repeat("ab", 32)); err != nil {
		t.Fatal("hex", err)
	}
}
