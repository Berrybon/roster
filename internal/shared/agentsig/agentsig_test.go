package agentsig

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func TestSignVerify(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	bin := []byte("agent-binary")
	sig := Sign(priv, "linux-amd64", "0.49.0", bin)
	if err := Verify(pubB64, "linux-amd64", "0.49.0", bin, sig); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func() error{
		"binary":   func() error { return Verify(pubB64, "linux-amd64", "0.49.0", []byte("x"), sig) },
		"version":  func() error { return Verify(pubB64, "linux-amd64", "0.50.0", bin, sig) },
		"platform": func() error { return Verify(pubB64, "windows-amd64", "0.49.0", bin, sig) },
		"leer":     func() error { return Verify(pubB64, "linux-amd64", "0.49.0", bin, "") },
	} {
		if f() == nil {
			t.Errorf("%s: manipulierte Angabe wurde akzeptiert", name)
		}
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.49.0", "0.48.2", true}, {"0.48.2", "0.49.0", false}, {"0.49.0", "0.49.0", false},
		{"1.0", "0.99.9", true}, {"0.10.0", "0.9.9", true}, {"dev", "0.1.0", false}, {"v0.49.1", "0.49.0", true},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q,%q)=%v", c.a, c.b, got)
		}
	}
}
