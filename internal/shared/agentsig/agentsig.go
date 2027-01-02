// Package agentsig signiert und prüft Agent-Binaries (Ed25519).
//
// Signiert wird nicht das Binary allein, sondern Plattform, Version und SHA-256 des
// Binarys. So kann ein kompromittierter Server weder ein fremdes Binary noch eine
// ältere, signierte Version als „Update“ unterschieben (der Agent lehnt Rückstufungen ab).
package agentsig

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Message ist der signierte Inhalt.
func Message(platform, version string, binary []byte) []byte {
	sum := sha256.Sum256(binary)
	return []byte("roster-agent-v1\n" + platform + "\n" + version + "\n" + hex.EncodeToString(sum[:]) + "\n")
}

// Sign erzeugt die Signatur (Base64) für ein Binary.
func Sign(priv ed25519.PrivateKey, platform, version string, binary []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, Message(platform, version, binary)))
}

// Verify prüft die Signatur (Base64) gegen einen öffentlichen Schlüssel (Base64).
func Verify(pubB64, platform, version string, binary []byte, sigB64 string) error {
	pub, err := ParsePublicKey(pubB64)
	if err != nil {
		return err
	}
	if strings.TrimSpace(sigB64) == "" {
		return errors.New("signatur fehlt")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("signatur ungültig formatiert")
	}
	if !ed25519.Verify(pub, Message(platform, version, binary), sig) {
		return errors.New("signatur passt nicht")
	}
	return nil
}

// ParsePublicKey liest einen öffentlichen Schlüssel (Base64, 32 Byte).
func ParsePublicKey(b64 string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("öffentlicher schlüssel ungültig")
	}
	return ed25519.PublicKey(raw), nil
}

// ParsePrivateKey liest einen privaten Schlüssel (Base64 des 32-Byte-Seeds).
func ParsePrivateKey(b64 string) (ed25519.PrivateKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) != ed25519.SeedSize {
		return nil, errors.New("privater schlüssel ungültig (erwartet Base64 eines 32-Byte-Seeds)")
	}
	return ed25519.NewKeyFromSeed(raw), nil
}

// Newer meldet, ob version a echt neuer als b ist (Zahlenteile „x.y.z“, Suffixe nach
// „-“ werden ignoriert). Nicht lesbare Versionen gelten nicht als neuer.
func Newer(a, b string) bool {
	pa, oka := parts(a)
	pb, okb := parts(b)
	if !oka || !okb {
		return false
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func parts(v string) ([]int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v = v[:i]
	}
	if v == "" {
		return nil, false
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// ErrDowngrade meldet eine abgelehnte Rückstufung.
func ErrDowngrade(cur, target string) error {
	return fmt.Errorf("rückstufung von %s auf %s abgelehnt (signierte updates nur vorwärts)", cur, target)
}
