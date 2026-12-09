package flow

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Generatoren in Bausteinwerten – nach {{param.…}}/{{steps.…}} ausgewertet, damit sich
// beides kombinieren lässt (z. B. {{bcrypt:{{param.PASSWORT}}}}):
//
//	{{random}} / {{random:24}}       Buchstaben+Ziffern (Standard 32)
//	{{random_hex:64}}                Hex-Zeichen (Standard 64)
//	{{random_base64:32}}             N Zufallsbytes als Base64 (Laravel: base64:{{random_base64:32}})
//	{{uuid}}                         UUID v4
//	{{sha256:text}} {{sha1:text}} {{md5:text}}   Hex-Prüfsumme
//	{{base64:text}}                  Text als Base64
//	{{bcrypt:passwort}}              bcrypt-Hash ($2a$, Kosten 10)
//	{{htpasswd:benutzer:passwort}}   benutzer:bcrypt (Traefik/nginx Basic-Auth)
var genRe = regexp.MustCompile(`\{\{\s*(random_hex|random_base64|random|uuid|sha256|sha1|md5|base64|bcrypt|htpasswd)\s*(?::([^{}]*))?\}\}`)

// generatorNames listet die Generatoren (für die Erkennung erzeugter Geheimnisse).
func hasGenerator(s string) bool { return genRe.MatchString(s) }

func expandGenerators(s string) (string, error) {
	var firstErr error
	out := genRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := genRe.FindStringSubmatch(m)
		v, err := generate(sub[1], sub[2])
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %v", strings.TrimSpace(m), err)
		}
		return v
	})
	return out, firstErr
}

func generate(name, arg string) (string, error) {
	n := func(def int) (int, error) {
		a := strings.TrimSpace(arg)
		if a == "" {
			return def, nil
		}
		v, err := strconv.Atoi(a)
		if err != nil || v < 1 || v > 1024 {
			return 0, fmt.Errorf("Länge 1–1024 erwartet")
		}
		return v, nil
	}
	switch name {
	case "random":
		l, err := n(32)
		if err != nil {
			return "", err
		}
		return randomFrom("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789", l)
	case "random_hex":
		l, err := n(64)
		if err != nil {
			return "", err
		}
		return randomFrom("0123456789abcdef", l)
	case "random_base64":
		l, err := n(32)
		if err != nil {
			return "", err
		}
		b := make([]byte, l)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		return base64.StdEncoding.EncodeToString(b), nil
	case "uuid":
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		b[6] = b[6]&0x0f | 0x40
		b[8] = b[8]&0x3f | 0x80
		h := hex.EncodeToString(b)
		return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
	case "sha256":
		s := sha256.Sum256([]byte(arg))
		return hex.EncodeToString(s[:]), nil
	case "sha1":
		s := sha1.Sum([]byte(arg))
		return hex.EncodeToString(s[:]), nil
	case "md5":
		s := md5.Sum([]byte(arg))
		return hex.EncodeToString(s[:]), nil
	case "base64":
		return base64.StdEncoding.EncodeToString([]byte(arg)), nil
	case "bcrypt":
		if arg == "" {
			return "", fmt.Errorf("Passwort fehlt")
		}
		h, err := bcrypt.GenerateFromPassword([]byte(arg), bcrypt.DefaultCost)
		return string(h), err
	case "htpasswd":
		user, pw, ok := strings.Cut(arg, ":")
		if !ok || user == "" || pw == "" {
			return "", fmt.Errorf("benutzer:passwort erwartet")
		}
		h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		return user + ":" + string(h), err
	}
	return "", fmt.Errorf("unbekannter Generator")
}

func randomFrom(alphabet string, l int) (string, error) {
	max := big.NewInt(int64(len(alphabet)))
	b := make([]byte, l)
	for i := range b {
		k, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = alphabet[k.Int64()]
	}
	return string(b), nil
}
