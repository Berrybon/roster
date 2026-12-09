package flow

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/boonkerz/roster/internal/shared"
)

func TestGenerators(t *testing.T) {
	cases := map[string]*regexp.Regexp{
		"{{random}}":                regexp.MustCompile(`^[A-Za-z0-9]{32}$`),
		"{{ random:12 }}":           regexp.MustCompile(`^[A-Za-z0-9]{12}$`),
		"{{random_hex:64}}":         regexp.MustCompile(`^[0-9a-f]{64}$`),
		"base64:{{random_base64}}":  regexp.MustCompile(`^base64:[A-Za-z0-9+/]{43}=$`),
		"{{uuid}}":                  regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`),
		"{{sha256:abc}}":            regexp.MustCompile(`^ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad$`),
		"{{md5:abc}}":               regexp.MustCompile(`^900150983cd24fb0d6963f7d28e17f72$`),
		"{{base64:hallo}}":          regexp.MustCompile(`^aGFsbG8=$`),
		"{{bcrypt:geheim}}":         regexp.MustCompile(`^\$2a\$10\$[./A-Za-z0-9]{53}$`),
		"{{htpasswd:admin:geheim}}": regexp.MustCompile(`^admin:\$2a\$10\$`),
	}
	for in, re := range cases {
		got, err := expandGenerators(in)
		if err != nil || !re.MatchString(got) {
			t.Errorf("%s → %q (%v)", in, got, err)
		}
	}
	a, _ := expandGenerators("{{random}}")
	b, _ := expandGenerators("{{random}}")
	if a == b {
		t.Error("random liefert zweimal denselben Wert")
	}
	if _, err := expandGenerators("{{random:0}}"); err == nil {
		t.Error("Länge 0 muss scheitern")
	}
	if got, _ := expandGenerators("{{param.X}} {{unbekannt}}"); got != "{{param.X}} {{unbekannt}}" {
		t.Errorf("fremde Platzhalter verändert: %q", got)
	}
}

func TestEditEnv(t *testing.T) {
	in := "# Datenbank\nDB_HOST=db\nexport DB_PASSWORD='alt'\nAPP_KEY=\n\nOTHER=x # Kommentar\n"
	out, log := editEnv(in,
		[]envAssign{{"DB_HOST", "mariadb"}, {"OTHER", "x"}, {"TRAEFIK_AUTH", "admin:$2a$10$abc"}},
		[]envAssign{{"DB_PASSWORD", "neu"}, {"APP_KEY", "base64:xyz"}, {"APP_SECRET", "s3cr3t"}},
		[]string{"GONE", "OTHER"})
	want := "# Datenbank\nDB_HOST=mariadb\nexport DB_PASSWORD='alt'\nAPP_KEY=base64:xyz\n\nAPP_SECRET=s3cr3t\nTRAEFIK_AUTH='admin:$2a$10$abc'\n"
	if out != want {
		t.Fatalf("ergebnis:\n%s\nerwartet:\n%s", out, want)
	}
	if !strings.Contains(strings.Join(log, "|"), "DB_PASSWORD: vorhanden, bleibt") {
		t.Errorf("log: %v", log)
	}
	// Idempotent: zweiter Lauf ändert nichts.
	again, _ := editEnv(out, []envAssign{{"DB_HOST", "mariadb"}}, []envAssign{{"APP_SECRET", "anders"}}, nil)
	if again != out {
		t.Errorf("zweiter Lauf geändert:\n%s", again)
	}
	if q := envQuote("it's $HOME"); q != `"it's $$HOME"` {
		t.Errorf("quote: %s", q)
	}
	if envUnquote(envQuote("it's $HOME")) != "it's $HOME" || envUnquote("'a b'") != "a b" {
		t.Error("unquote")
	}
}

func TestEnvBlock(t *testing.T) {
	dir := t.TempDir()
	compose := filepath.Join(dir, "docker-compose.yml")
	if err := os.WriteFile(compose, []byte("services:\n  web:\n    image: nginx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g := shared.FlowGraph{
		Nodes: []shared.FlowNode{
			{ID: "find", Type: "find_files", Config: map[string]any{"mode": "paths", "paths": compose}},
			{ID: "env", Type: "env", Config: map[string]any{
				"path":     ".env",
				"set":      "APP_URL=https://{{param.HOST}}",
				"defaults": "APP_SECRET={{random_hex:32}}\nDB_PASSWORD={{random:20}}",
			}},
		},
		Edges: []shared.FlowEdge{{From: "find", Port: "ok", To: "env"}},
	}
	run := func(dry bool, id string) shared.FlowResult {
		return Run(context.Background(), g, Options{DryRun: dry, RunID: id, Params: map[string]string{"HOST": "shop.example.com"}})
	}
	res := run(true, "r1")
	if len(res.Nodes) == 0 {
		t.Fatalf("kein Ergebnis: %+v", res)
	}
	envPath := filepath.Join(dir, ".env")
	if _, err := os.Stat(envPath); err == nil {
		t.Fatal("Vorschau hat geschrieben")
	}
	last := res.Nodes[len(res.Nodes)-1]
	if last.Status != "dry" || strings.Contains(last.Diff, "APP_SECRET=") && !strings.Contains(last.Diff, "APP_SECRET=••••") {
		t.Fatalf("vorschau: %+v", last)
	}
	res = run(false, "r2")
	data, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("nicht angelegt: %+v", res)
	}
	if fi, _ := os.Stat(envPath); fi.Mode().Perm() != 0o600 {
		t.Errorf("rechte %v", fi.Mode().Perm())
	}
	if !regexp.MustCompile(`(?m)^APP_SECRET=[0-9a-f]{32}$`).Match(data) || !strings.Contains(string(data), "APP_URL=https://shop.example.com") {
		t.Fatalf("inhalt:\n%s", data)
	}
	// Zweiter Lauf: Geheimnisse bleiben.
	run(false, "r3")
	data2, _ := os.ReadFile(envPath)
	if string(data2) != string(data) {
		t.Fatalf("zweiter Lauf hat geändert:\n%s\n---\n%s", data, data2)
	}
	for _, n := range res.Nodes {
		if strings.Contains(n.Output+n.Diff, string(data[strings.Index(string(data), "APP_SECRET=")+11:][:32])) {
			t.Fatal("erzeugtes Geheimnis steht im Ergebnis")
		}
	}
}
