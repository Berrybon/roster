package collect

import (
	"strings"
	"unicode/utf8"

	"github.com/boonkerz/roster/internal/shared"
)

// parseWingetUpgrade liest die Tabelle von `winget upgrade`. winget hat keine
// maschinenlesbare Ausgabe für verfügbare Updates; die Spalten stehen an festen
// Positionen, die der Kopfzeile folgen (Überschriften sind übersetzt: Name/Id/Version/
// Available/Source bzw. Name/ID/Version/Verfügbar/Quelle). Vor der Kopfzeile stehen
// Fortschrittszeichen mit \r, nach der Tabelle eine Zusammenfassung und ggf. eine zweite
// Tabelle mit Paketen, die nur gezielt aktualisiert werden (gepinnt) – die zählt nicht.
func parseWingetUpgrade(text string) []shared.AppUpdate {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := range lines {
		if j := strings.LastIndex(lines[i], "\r"); j >= 0 {
			lines[i] = lines[i][j+1:]
		}
	}
	sep := -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if len(t) >= 10 && strings.Trim(t, "-") == "" && i > 0 {
			sep = i
			break
		}
	}
	if sep < 1 {
		return nil
	}
	header := []rune(lines[sep-1])
	// Spaltenanfänge: Wortanfänge in der Kopfzeile (nach mindestens einem Leerzeichen).
	var starts []int
	for i, r := range header {
		if r != ' ' && (i == 0 || header[i-1] == ' ') {
			starts = append(starts, i)
		}
	}
	if len(starts) < 4 {
		return nil
	}
	col := func(row []rune, k int) string {
		if starts[k] >= len(row) {
			return ""
		}
		end := len(row)
		if k+1 < len(starts) && starts[k+1] < end {
			end = starts[k+1]
		}
		return strings.TrimSpace(string(row[starts[k]:end]))
	}
	var out []shared.AppUpdate
	for _, l := range lines[sep+1:] {
		if strings.TrimSpace(l) == "" {
			break // Ende der ersten Tabelle
		}
		if !utf8.ValidString(l) {
			continue
		}
		row := []rune(l)
		// Zusammenfassung („3 upgrades available.“) hat keine Id-Spalte an der Stelle.
		id := col(row, 1)
		if id == "" || strings.Contains(id, " ") || !ValidPackageName(id) {
			continue
		}
		a := shared.AppUpdate{Manager: "winget", ID: id, Name: col(row, 0), Version: col(row, 2), Available: col(row, 3)}
		if a.Available == "" || a.Version == "" {
			continue
		}
		out = append(out, a)
	}
	return out
}

// parseChocoOutdated liest `choco outdated -r`: name|installiert|verfügbar|gepinnt.
func parseChocoOutdated(out string) []shared.AppUpdate {
	var res []shared.AppUpdate
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimSpace(l), "|")
		if len(f) < 4 || !ValidPackageName(f[0]) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(f[3]), "true") {
			continue // gepinnt: bewusst festgehalten
		}
		res = append(res, shared.AppUpdate{Manager: "choco", ID: f[0], Name: f[0], Version: f[1], Available: f[2]})
	}
	return res
}

// lastLines liefert die letzten n nicht-leeren Zeilen (Fehlerausgabe eines Installers).
func lastLines(s string, n int) string {
	var keep []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", "\n"), "\n") {
		if t := strings.TrimSpace(l); t != "" {
			keep = append(keep, t)
		}
	}
	if len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	return strings.Join(keep, "\n")
}
