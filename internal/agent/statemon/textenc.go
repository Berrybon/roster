package statemon

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// decodeCodepage macht aus Konsolenausgabe (Windows: OEM-Codepage, z. B. 850 auf deutschen
// Systemen) gültiges UTF-8. Schon gültiges UTF-8 bleibt unverändert.
func decodeCodepage(b []byte, cp uint32) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var enc encoding.Encoding
	switch cp {
	case 437:
		enc = charmap.CodePage437
	case 852:
		enc = charmap.CodePage852
	case 858:
		enc = charmap.CodePage858
	case 866:
		enc = charmap.CodePage866
	case 1250:
		enc = charmap.Windows1250
	case 1252:
		enc = charmap.Windows1252
	default:
		enc = charmap.CodePage850 // westeuropäische Standard-OEM-Codepage
	}
	if out, err := enc.NewDecoder().Bytes(b); err == nil {
		return string(out)
	}
	return strings.ToValidUTF8(string(b), "�")
}

// compareKey macht Einträge vergleichbar, auch wenn ein früherer Agent Umlaute falsch
// dekodiert hat (rohe OEM-Bytes bzw. nach dem Speichern U+FFFD): jedes Nicht-ASCII-Zeichen
// zählt als „?“. So meldet ein Update nicht „+ Domänen-Admins, - Dom�nen-Admins“.
func compareKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= utf8.RuneSelf {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}
