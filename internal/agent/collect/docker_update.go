package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// Docker-Image-Updates einspielen: Container aus einem Compose-Projekt werden mit
// `docker compose pull <dienst>` + `up -d <dienst>` neu erstellt (nur die betroffenen Dienste),
// einzeln gestartete Container bekommen nur ein frisches Image (`docker pull`) – sie neu zu
// erstellen hieße, ihre Startparameter zu kennen, das kann der Agent nicht sicher.

// dockerTarget ist ein Container mit den Compose-Angaben aus seinen Labels.
type dockerTarget struct {
	ID, Name, Image                  string
	Project, WorkDir, Files, Service string
}

func inspectTarget(ctx context.Context, id string) (dockerTarget, error) {
	out, err := exec.CommandContext(ctx, "docker", "inspect", "--format",
		`{{json .Config.Labels}}|{{.Config.Image}}|{{.Name}}`, id).Output()
	if err != nil {
		return dockerTarget{}, fmt.Errorf("Container %s nicht gefunden", shortID(id))
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), "|", 3)
	if len(parts) < 3 {
		return dockerTarget{}, fmt.Errorf("Container %s: unerwartete Ausgabe", shortID(id))
	}
	var labels map[string]string
	_ = json.Unmarshal([]byte(parts[0]), &labels)
	return dockerTarget{
		ID: id, Image: parts[1], Name: strings.TrimPrefix(parts[2], "/"),
		Project: labels["com.docker.compose.project"], WorkDir: labels["com.docker.compose.project.working_dir"],
		Files: labels["com.docker.compose.project.config_files"], Service: labels["com.docker.compose.service"],
	}, nil
}

// composeCmd liefert den Aufruf für Docker Compose (Plugin „docker compose“, sonst docker-compose).
func composeCmd(ctx context.Context) []string {
	if exec.CommandContext(ctx, "docker", "compose", "version").Run() == nil {
		return []string{"docker", "compose"}
	}
	if p, err := exec.LookPath("docker-compose"); err == nil {
		return []string{p}
	}
	return nil
}

// composeArgs baut die Projekt-Argumente (-p, --project-directory, -f …).
func composeArgs(t dockerTarget) []string {
	args := []string{"-p", t.Project}
	if t.WorkDir != "" {
		args = append(args, "--project-directory", t.WorkDir)
	}
	for _, f := range strings.Split(t.Files, ",") {
		if f = strings.TrimSpace(f); f != "" {
			args = append(args, "-f", f)
		}
	}
	return args
}

// DockerUpdate aktualisiert die Images der genannten Container (IDs oder Namen).
func DockerUpdate(ctx context.Context, ids []string) (int, string) {
	if !DockerAvailable() {
		return 1, "docker ist auf diesem Gerät nicht verfügbar"
	}
	if len(ids) == 0 {
		return 1, "keine Container angegeben"
	}
	var out []string
	exit := 0
	fail := func(msg string) { out = append(out, "✖ "+msg); exit = 1 }

	// Nach Compose-Projekt gruppieren (gleiches Projekt = ein pull/up mit mehreren Diensten).
	type group struct {
		t        dockerTarget
		services []string
		names    []string
	}
	groups := map[string]*group{}
	var order []string
	var single []dockerTarget
	for _, id := range ids {
		ictx, cancel := context.WithTimeout(ctx, 30*time.Second)
		t, err := inspectTarget(ictx, id)
		cancel()
		if err != nil {
			fail(err.Error())
			continue
		}
		if t.Project == "" || t.Service == "" {
			single = append(single, t)
			continue
		}
		key := t.Project + "|" + t.WorkDir + "|" + t.Files
		g, ok := groups[key]
		if !ok {
			g = &group{t: t}
			groups[key] = g
			order = append(order, key)
		}
		if !containsStr(g.services, t.Service) {
			g.services = append(g.services, t.Service)
		}
		g.names = append(g.names, t.Name)
	}

	var compose []string
	if len(order) > 0 {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		compose = composeCmd(cctx)
		cancel()
	}
	var refs []string // aktualisierte Images → danach neu gegen die Registry prüfen
	for _, key := range order {
		g := groups[key]
		t := g.t
		sort.Strings(g.services)
		head := fmt.Sprintf("Compose-Projekt %s (%s)", t.Project, strings.Join(g.services, ", "))
		if compose == nil {
			fail(head + ": docker compose ist nicht installiert")
			continue
		}
		if missing := missingFiles(t.Files); missing != "" {
			fail(head + ": Compose-Datei fehlt auf dem Host: " + missing)
			continue
		}
		base := append(append([]string{}, compose[1:]...), composeArgs(t)...)
		run := func(args ...string) (string, error) {
			rctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(rctx, compose[0], append(append([]string{}, base...), args...)...)
			if t.WorkDir != "" {
				cmd.Dir = t.WorkDir
			}
			b, err := cmd.CombinedOutput()
			return tail(string(b), 1500), err
		}
		if res, err := run(append([]string{"pull"}, g.services...)...); err != nil {
			fail(head + ": pull fehlgeschlagen\n" + res)
			continue
		}
		if res, err := run(append([]string{"up", "-d", "--no-deps"}, g.services...)...); err != nil {
			fail(head + ": up fehlgeschlagen\n" + res)
			continue
		}
		out = append(out, "✔ "+head+": neues Image geladen, Container neu erstellt")
		for _, n := range g.names {
			if c := containerImage(ctx, n); c != "" {
				refs = append(refs, c)
			}
		}
	}
	for _, t := range single {
		pctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		b, err := exec.CommandContext(pctx, "docker", "pull", t.Image).CombinedOutput()
		cancel()
		if err != nil {
			fail(fmt.Sprintf("%s: docker pull %s fehlgeschlagen\n%s", t.Name, t.Image, tail(string(b), 1500)))
			continue
		}
		refs = append(refs, t.Image)
		out = append(out, fmt.Sprintf("✔ %s: Image %s aktualisiert – der Container läuft noch mit dem alten Image und muss mit seinen bisherigen Parametern neu erstellt werden (nicht per Compose gestartet)", t.Name, t.Image))
	}
	if len(refs) > 0 {
		forgetImageUpdates(refs)
		CheckImageUpdates(ctx, 24*time.Hour)
	}
	return exit, strings.Join(out, "\n")
}

func containerImage(ctx context.Context, name string) string {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	b, err := exec.CommandContext(cctx, "docker", "inspect", "--format", "{{.Config.Image}}", name).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func missingFiles(files string) string {
	for _, f := range strings.Split(files, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		if _, err := os.Stat(f); err != nil {
			return f
		}
	}
	return ""
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return "…" + s[len(s)-n:]
	}
	return s
}

// forgetImageUpdates verwirft den Prüfstand der Images, damit der nächste Abgleich sie neu prüft.
func forgetImageUpdates(refs []string) {
	imageUpdMu.Lock()
	defer imageUpdMu.Unlock()
	for _, r := range refs {
		if ref, ok := parseImageRef(r); ok {
			delete(imageUpd, ref.key())
		}
	}
}
