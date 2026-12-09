package flow

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

// Baustein „.env-Datei“: legt eine .env (z. B. für docker compose) an bzw. pflegt
// einzelne Schlüssel darin – Kommentare, Reihenfolge und fremde Schlüssel bleiben.
//
//	set       KEY=VALUE je Zeile, wird immer geschrieben
//	defaults  KEY=VALUE je Zeile, nur wenn der Schlüssel fehlt oder leer ist – für
//	          erzeugte Geheimnisse ({{random:32}}), die bei erneutem Lauf bleiben sollen
//	remove    Schlüssel je Zeile (oder kommagetrennt), werden entfernt
//	path      Datei; relativ = neben den Dateien des vorigen Bausteins (je Compose-Projekt)
//	mode      Rechte einer neu angelegten Datei (Standard 0600)
//
// Werte, die ein Generator erzeugt hat, und Werte geheim klingender Schlüssel erscheinen
// in Vorschau-Diff und Ausgabe nur als ••••.

var envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.\-]*$`)
var envLineRe = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_.\-]*)\s*=(.*)$`)
var secretKeyRe = regexp.MustCompile(`(?i)(pass|secret|key|token|salt|hash|auth|cred|private)`)

type envAssign struct{ key, value string }

// parseEnvAssigns liest KEY=VALUE-Zeilen aus der Bausteinkonfiguration.
func parseEnvAssigns(text, field string) ([]envAssign, error) {
	var out []envAssign
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		if !ok || !envKeyRe.MatchString(k) {
			return nil, fmt.Errorf("%s, Zeile %d: KEY=WERT erwartet", field, i+1)
		}
		out = append(out, envAssign{k, strings.TrimSpace(v)})
	}
	return out, nil
}

// envQuote schreibt einen Wert so, dass docker compose ihn unverändert liest: einfache
// Werte roh, sonst in einfachen Anführungszeichen (keine $-Auflösung), enthält er selbst
// ein ', in doppelten mit \-Escapes und $$.
func envQuote(v string) string {
	if v == "" || regexp.MustCompile(`^[A-Za-z0-9_./:@,+\-=]*$`).MatchString(v) {
		return v
	}
	if !strings.ContainsAny(v, "'\n") {
		return "'" + v + "'"
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "$", "$$")
	return `"` + r.Replace(v) + `"`
}

// envUnquote liefert den Wert einer .env-Zeile ohne Anführungszeichen/Kommentar.
func envUnquote(raw string) string {
	v := strings.TrimSpace(raw)
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return v[1 : len(v)-1]
	}
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		r := strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\n`, "\n", "$$", "$")
		return r.Replace(v[1 : len(v)-1])
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return v
}

// editEnv wendet set/defaults/remove auf den Text einer .env an. Liefert den neuen Text
// und ein Protokoll je Schlüssel.
func editEnv(text string, set, defaults []envAssign, remove []string) (string, []string) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if text == "" {
		lines = nil
	}
	find := func(key string) int {
		for i, l := range lines {
			if m := envLineRe.FindStringSubmatch(l); m != nil && m[1] == key {
				return i
			}
		}
		return -1
	}
	var log []string
	apply := func(a envAssign, onlyMissing bool) {
		i := find(a.key)
		line := a.key + "=" + envQuote(a.value)
		switch {
		case i < 0:
			lines = append(lines, line)
			log = append(log, a.key+": neu")
		case onlyMissing && envUnquote(envLineRe.FindStringSubmatch(lines[i])[2]) != "":
			log = append(log, a.key+": vorhanden, bleibt")
		case envUnquote(envLineRe.FindStringSubmatch(lines[i])[2]) == a.value:
			log = append(log, a.key+": unverändert")
		default:
			lines[i] = line
			log = append(log, a.key+": geändert")
		}
	}
	for _, a := range defaults {
		apply(a, true)
	}
	for _, a := range set {
		apply(a, false)
	}
	for _, k := range remove {
		if i := find(k); i >= 0 {
			lines = append(lines[:i], lines[i+1:]...)
			log = append(log, k+": entfernt")
		}
	}
	if len(lines) == 0 {
		return "", log
	}
	return strings.Join(lines, "\n") + "\n", log
}

// maskEnv ersetzt die Werte der genannten Schlüssel (und geheim klingender) durch ••••.
func maskEnv(text string, hide map[string]bool) string {
	ls := strings.Split(text, "\n")
	for i, l := range ls {
		m := envLineRe.FindStringSubmatch(l)
		if m == nil || strings.TrimSpace(m[2]) == "" {
			continue
		}
		if hide[m[1]] || secretKeyRe.MatchString(m[1]) {
			ls[i] = l[:len(l)-len(m[2])] + "••••"
		}
	}
	return strings.Join(ls, "\n")
}

func (r *runner) envFile(c config, raw map[string]any) (shared.NodeResult, *step) {
	st := &step{}
	set, err := parseEnvAssigns(c.str("set"), "Setzen")
	if err != nil {
		return shared.NodeResult{Status: "fail", Output: err.Error()}, st
	}
	defaults, err := parseEnvAssigns(c.str("defaults"), "Nur wenn fehlt")
	if err != nil {
		return shared.NodeResult{Status: "fail", Output: err.Error()}, st
	}
	var remove []string
	for _, k := range strings.FieldsFunc(c.str("remove"), func(r rune) bool { return r == '\n' || r == ',' || r == ' ' }) {
		if envKeyRe.MatchString(k) {
			remove = append(remove, k)
		}
	}
	if len(set)+len(defaults)+len(remove) == 0 {
		return shared.NodeResult{Status: "fail", Output: "nichts zu tun: Schlüssel unter „Setzen“, „Nur wenn fehlt“ oder „Entfernen“ angeben"}, st
	}
	// Schlüssel mit Generator-Werten (aus der unexpandierten Konfiguration) maskieren.
	hide := map[string]bool{}
	for _, field := range []string{"set", "defaults"} {
		rawText, _ := raw[field].(string)
		for _, l := range strings.Split(rawText, "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok && hasGenerator(v) {
				hide[strings.TrimSpace(strings.TrimPrefix(k, "export "))] = true
			}
		}
	}

	path := strings.TrimSpace(c.str("path"))
	if path == "" {
		path = ".env"
	}
	var targets []string
	if filepath.IsAbs(path) {
		targets = []string{path}
	} else {
		if r.last == nil || len(r.last.Files) == 0 {
			return shared.NodeResult{Status: "fail", Output: "relativer Pfad „" + path + "“, aber keine Dateien vom vorigen Baustein – absoluten Pfad angeben"}, st
		}
		seen := map[string]bool{}
		for _, f := range r.last.Files {
			t := filepath.Join(filepath.Dir(f), path)
			if !seen[t] {
				seen[t] = true
				targets = append(targets, t)
			}
		}
		sort.Strings(targets)
		// Durchreichen: Ein folgendes „Docker Compose“ arbeitet weiter auf den Projekten
		// des vorigen Bausteins (die .env ist keine Compose-Datei).
		st.Files, st.Projects = r.last.Files, r.last.Projects
	}
	mode := os.FileMode(0o600)
	if m := strings.TrimSpace(c.str("mode")); m != "" {
		v, err := strconv.ParseUint(m, 8, 32)
		if err != nil || v > 0o777 {
			return shared.NodeResult{Status: "fail", Output: "Rechte als Oktalzahl angeben, z. B. 0600"}, st
		}
		mode = os.FileMode(v)
	}

	var diffs, changed, log []string
	for _, f := range targets {
		data, err := os.ReadFile(f)
		exists := err == nil
		if err != nil && !os.IsNotExist(err) {
			return shared.NodeResult{Status: "fail", Output: f + ": " + err.Error()}, st
		}
		if !exists {
			if fi, err := os.Stat(filepath.Dir(f)); err != nil || !fi.IsDir() {
				return shared.NodeResult{Status: "fail", Output: "Verzeichnis " + filepath.Dir(f) + " fehlt"}, st
			}
		}
		orig := string(data)
		next, l := editEnv(orig, set, defaults, remove)
		for _, x := range l {
			log = append(log, f+": "+x)
		}
		if next == orig {
			continue
		}
		changed = append(changed, f)
		diffs = append(diffs, unifiedDiff(f, maskEnv(orig, hide), maskEnv(next, hide)))
		if r.opt.DryRun {
			continue
		}
		if exists {
			fi, _ := os.Stat(f)
			if !r.hasBackup(f) {
				bk := f + ".roster-bak-" + r.opt.RunID
				if err := os.WriteFile(bk, data, 0o600); err != nil {
					return shared.NodeResult{Status: "fail", Output: "Backup fehlgeschlagen: " + err.Error()}, st
				}
				r.backups = append(r.backups, backup{Path: f, Backup: bk})
			}
			if err := writeAtomic(f, []byte(next), fi.Mode().Perm()); err != nil {
				return shared.NodeResult{Status: "fail", Output: f + ": " + err.Error()}, st
			}
		} else {
			if err := writeAtomic(f, []byte(next), mode); err != nil {
				return shared.NodeResult{Status: "fail", Output: f + ": " + err.Error()}, st
			}
			target := f
			r.undo = append(r.undo, undoEntry{desc: "Datei " + target + " entfernt", fn: func() error { return os.Remove(target) }})
		}
	}
	if st.Files == nil {
		st.Files = targets
	}
	out := fmt.Sprintf("%d Datei(en) geändert", len(changed))
	if len(changed) == 0 {
		out = "nichts zu ändern"
	} else if r.opt.DryRun {
		out += " (Vorschau – nichts geändert)"
	}
	out += "\n" + strings.Join(log, "\n")
	status := "ok"
	if r.opt.DryRun && len(changed) > 0 {
		status = "dry"
	}
	return shared.NodeResult{Status: status, Output: out, Diff: strings.Join(diffs, "\n"), Files: changed}, st
}
