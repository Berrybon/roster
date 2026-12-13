//go:build linux || darwin || freebsd

package collect

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Fake-docker: protokolliert Aufrufe; inspect liefert für „app1“/„app2“ Compose-Labels
// (gleiches Projekt), für „solo“ keine.
func fakeDocker(t *testing.T, composeFile string) string {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := `#!/bin/sh
echo "$@" >> ` + log + `
case "$1 $2" in
  "inspect --format")
    case "$3" in
      *Labels*)
        case "$4" in
          app1) echo '{"com.docker.compose.project":"stack","com.docker.compose.service":"web","com.docker.compose.project.working_dir":"` + filepath.Dir(composeFile) + `","com.docker.compose.project.config_files":"` + composeFile + `"}|nginx:latest|/stack-web-1' ;;
          app2) echo '{"com.docker.compose.project":"stack","com.docker.compose.service":"db","com.docker.compose.project.working_dir":"` + filepath.Dir(composeFile) + `","com.docker.compose.project.config_files":"` + composeFile + `"}|postgres:17|/stack-db-1' ;;
          solo) echo 'null|redis:7|/solo' ;;
          *) exit 1 ;;
        esac ;;
      *) echo "nginx:latest" ;;
    esac ;;
  "compose version") echo "Docker Compose version v2" ;;
  "compose -p") exit 0 ;;
  "pull redis:7") exit 0 ;;
  *) exit 0 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestDockerUpdate(t *testing.T) {
	compose := filepath.Join(t.TempDir(), "compose.yaml")
	_ = os.WriteFile(compose, []byte("services: {}\n"), 0o644)
	log := fakeDocker(t, compose)
	exit, out := DockerUpdate(context.Background(), []string{"app1", "app2", "solo", "weg"})
	calls, _ := os.ReadFile(log)
	c := string(calls)
	// Ein pull/up für beide Dienste des Projekts, mit -p/-f, und ein docker pull für solo.
	if !strings.Contains(c, "compose -p stack --project-directory "+filepath.Dir(compose)+" -f "+compose+" pull db web") ||
		!strings.Contains(c, "up -d --no-deps db web") || !strings.Contains(c, "pull redis:7") {
		t.Fatalf("aufrufe:\n%s", c)
	}
	if exit != 1 || !strings.Contains(out, "✔ Compose-Projekt stack (db, web)") || !strings.Contains(out, "solo: Image redis:7 aktualisiert") || !strings.Contains(out, "✖ Container weg nicht gefunden") {
		t.Fatalf("%d\n%s", exit, out)
	}
	// Compose-Datei weg → klare Meldung, kein pull.
	_ = os.Remove(compose)
	_ = os.Remove(log)
	exit, out = DockerUpdate(context.Background(), []string{"app1"})
	calls, _ = os.ReadFile(log)
	if exit != 1 || !strings.Contains(out, "Compose-Datei fehlt") || strings.Contains(string(calls), " pull ") {
		t.Fatalf("%d %s\n%s", exit, out, calls)
	}
}
