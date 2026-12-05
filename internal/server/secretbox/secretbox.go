// Package secretbox verschlüsselt Geheimnisse, die der Server im Klartext braucht
// (TOTP-Secrets, BitLocker-Schlüssel, Proxmox-Token, Zugangsdaten von Alarmkanälen),
// mit AES-256-GCM. Der Schlüssel liegt außerhalb der Datenbank – ein DB-Dump oder
// -Backup allein verrät die Geheimnisse nicht.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Prefix kennzeichnet verschlüsselte Werte; alles ohne Präfix ist (Alt-)Klartext.
const Prefix = "enc:v1:"

// ErrNoKey: verschlüsselter Wert, aber kein Schlüssel geladen.
var ErrNoKey = errors.New("secretbox: kein schlüssel geladen")

// Box ver- und entschlüsselt mit einem festen Schlüssel.
type Box struct{ aead cipher.AEAD }

// New erzeugt eine Box aus 32 Schlüssel-Bytes.
func New(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("secretbox: schlüssel muss 32 bytes haben, hat %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Encrypted: der Wert ist bereits verschlüsselt.
func Encrypted(v string) bool { return strings.HasPrefix(v, Prefix) }

// Seal verschlüsselt v (leere und bereits verschlüsselte Werte bleiben unverändert).
func (b *Box) Seal(v string) (string, error) {
	if b == nil || v == "" || Encrypted(v) {
		return v, nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := b.aead.Seal(nonce, nonce, []byte(v), nil)
	return Prefix + base64.RawStdEncoding.EncodeToString(ct), nil
}

// Open entschlüsselt v; Klartext ohne Präfix wird unverändert geliefert (Altbestand).
func (b *Box) Open(v string) (string, error) {
	if !Encrypted(v) {
		return v, nil
	}
	if b == nil {
		return "", ErrNoKey
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(v, Prefix))
	if err != nil {
		return "", fmt.Errorf("secretbox: ungültige kodierung: %w", err)
	}
	ns := b.aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("secretbox: wert zu kurz")
	}
	pt, err := b.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", errors.New("secretbox: entschlüsselung fehlgeschlagen (falscher schlüssel?)")
	}
	return string(pt), nil
}

// DecodeKey liest einen Schlüssel als Base64 (Std/URL, mit oder ohne Padding) oder Hex.
func DecodeKey(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if k, err := enc.DecodeString(s); err == nil && len(k) == 32 {
			return k, nil
		}
	}
	if len(s) == 64 {
		k := make([]byte, 32)
		if _, err := fmt.Sscanf(s, "%64x", &k); err == nil {
			return k, nil
		}
	}
	return nil, errors.New("schlüssel muss 32 bytes sein (base64 oder hex)")
}

// LoadOrCreateKeyFile liest den Schlüssel aus path oder legt ihn neu an (0600).
// created meldet, dass ein neuer Schlüssel erzeugt wurde.
func LoadOrCreateKeyFile(path string) (key []byte, created bool, err error) {
	data, err := os.ReadFile(path)
	if err == nil {
		k, derr := DecodeKey(string(data))
		if derr != nil {
			return nil, false, fmt.Errorf("%s: %w", path, derr)
		}
		return k, false, nil
	}
	if !os.IsNotExist(err) {
		return nil, false, err
	}
	key = make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, false, err
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(key) + "\n"); err != nil {
		f.Close()
		return nil, false, err
	}
	return key, true, f.Close()
}
