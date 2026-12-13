package collect

import (
	"strings"
	"unicode/utf8"

	"github.com/boonkerz/roster/internal/shared"
)

// parseWingetUpgrade liest die Tabelle von `winget upgrade` (Name, Id, Version, Verfügbar, …).
func parseWingetUpgrade(text string) []shared.AppUpdate {
	var out []shared.AppUpdate
	for _, c := range wingetTable(text, 4) {
		a := shared.AppUpdate{Manager: "winget", ID: c[1], Name: c[0], Version: c[2], Available: c[3]}
		if a.Available == "" || a.Version == "" {
			continue
		}
		out = append(out, a)
	}
	return out
}

// PackageCandidate ist ein Treffer der Paketsuche („Als Paket übernehmen“).
// PackageLookup ist das Ergebnis der Paketsuche: Treffer und welche Paketmanager auf dem
// Gerät vorhanden sind (fehlt winget, kann die Oberfläche das sagen statt „nichts gefunden“).
type PackageLookup struct {
	Candidates []PackageCandidate `json:"candidates"`
	Winget     bool               `json:"winget"`
	Choco      bool               `json:"choco"`
}

type PackageCandidate struct {
	Manager string `json:"manager"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// parseWingetList liest `winget list`/`winget search` (Name, Id, Version, …); nur Zeilen
// mit installierbarer Kennung (keine ARP\…- oder MSIX\…-Einträge ohne winget-Quelle).
func parseWingetList(text string) []PackageCandidate {
	var out []PackageCandidate
	for _, c := range wingetTable(text, 3) {
		out = append(out, PackageCandidate{Manager: "winget", ID: c[1], Name: c[0], Version: c[2]})
	}
	return out
}

// wingetTable liest die erste Tabelle einer winget-Ausgabe. winget hat keine maschinen-
// lesbare Ausgabe; die Spalten stehen an festen Positionen, die der Kopfzeile folgen
// (Überschriften sind übersetzt: Name/Id/Version/Available/Source bzw. Name/ID/Version/
// Verfügbar/Quelle). Vor der Kopfzeile stehen Fortschrittszeichen mit \r, nach der Tabelle
// eine Zusammenfassung und ggf. eine zweite Tabelle (z. B. gepinnte Pakete) – die zählt nicht.
// Liefert je Zeile alle Spalten; Spalte 1 ist eine gültige Paket-ID.
func wingetTable(text string, minCols int) [][]string {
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
	if len(starts) < minCols {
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
	var out [][]string
	for _, l := range lines[sep+1:] {
		if strings.TrimSpace(l) == "" {
			break // Ende der ersten Tabelle
		}
		if !utf8.ValidString(l) {
			continue
		}
		row := []rune(l)
		// Zusammenfassung („3 upgrades available.“) hat keine Id-Spalte an der Stelle;
		// gekürzte IDs enden auf „…“ und sind nicht verwendbar.
		id := col(row, 1)
		if id == "" || strings.Contains(id, " ") || !ValidPackageName(id) {
			continue
		}
		cols := make([]string, len(starts))
		for k := range starts {
			cols[k] = col(row, k)
		}
		out = append(out, cols)
	}
	return out
}

// parseChocoList liest `choco list|search -r`: name|version.
func parseChocoList(out string) []PackageCandidate {
	var res []PackageCandidate
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimSpace(l), "|")
		if len(f) < 2 || !ValidPackageName(f[0]) {
			continue
		}
		res = append(res, PackageCandidate{Manager: "choco", ID: f[0], Name: f[0], Version: f[1]})
	}
	return res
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
