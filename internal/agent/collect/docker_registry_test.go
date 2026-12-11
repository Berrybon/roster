package collect

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/boonkerz/roster/internal/shared"
)

func TestParseImageRef(t *testing.T) {
	cases := map[string]string{
		"nginx":                        "docker.io/library/nginx:latest",
		"nginx:1.27":                   "docker.io/library/nginx:1.27",
		"atmoz/sftp:debian":            "docker.io/atmoz/sftp:debian",
		"ghcr.io/Org/App:2.0":          "ghcr.io/org/app:2.0",
		"registry.local:5000/team/app": "registry.local:5000/team/app:latest",
		"localhost/app:dev":            "localhost/app:dev",
		"mailcow/dovecot:2.2":          "docker.io/mailcow/dovecot:2.2",
	}
	for in, want := range cases {
		r, ok := parseImageRef(in)
		if !ok || r.key() != want {
			t.Errorf("%s → %v %q", in, ok, r.key())
		}
	}
	for _, in := range []string{"nginx@sha256:abc", "sha256:0123", "<none>:<none>", ""} {
		if _, ok := parseImageRef(in); ok {
			t.Errorf("%q sollte nicht prüfbar sein", in)
		}
	}
}

// Registry mit Bearer-Token wie Docker Hub/ghcr: erst 401 mit Challenge, dann Token holen.
func TestRemoteDigestBearer(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			if r.URL.Query().Get("scope") != "repository:library/nginx:pull" {
				http.Error(w, "scope", 400)
				return
			}
			fmt.Fprint(w, `{"token":"t0k"}`)
		case r.URL.Path == "/v2/library/nginx/manifests/latest":
			if r.Header.Get("Authorization") != "Bearer t0k" {
				w.Header().Set("Www-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="reg",scope="repository:library/nginx:pull"`, srv.URL))
				w.WriteHeader(401)
				return
			}
			if !strings.Contains(r.Header.Get("Accept"), "manifest.list.v2") {
				http.Error(w, "accept", 400)
				return
			}
			w.Header().Set("Docker-Content-Digest", "sha256:neu")
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	d, err := remoteDigest(context.Background(), srv.Client(), srv.URL, "library/nginx", "latest", "")
	if err != nil || d != "sha256:neu" {
		t.Fatalf("%q %v", d, err)
	}
	if _, err := remoteDigest(context.Background(), srv.Client(), srv.URL, "library/nginx", "fehlt", ""); err == nil || !strings.Contains(err.Error(), "nicht gefunden") {
		t.Fatalf("404: %v", err)
	}
}

func TestApplyImageUpdates(t *testing.T) {
	imageUpdMu.Lock()
	imageUpd = map[string]imageUpdateState{
		"docker.io/library/nginx:latest": {Status: ImageUpdateAvailable},
		"ghcr.io/org/app:1":              {Status: ImageUpdateCurrent},
	}
	imageUpdMu.Unlock()
	t.Cleanup(func() { imageUpdMu.Lock(); imageUpd = map[string]imageUpdateState{}; imageUpdMu.Unlock() })
	imgs := []sharedImage{{"nginx", "latest"}, {"ghcr.io/org/app", "1"}, {"<none>", "<none>"}}
	list := toImages(imgs)
	applyImageUpdates(list)
	if list[0].Update != ImageUpdateAvailable || list[1].Update != ImageUpdateCurrent || list[2].Update != "" {
		t.Fatalf("%+v", list)
	}
	if got, n := ImageUpdatesAvailable(); len(got) != 1 || got[0] != "nginx:latest" || n != 2 {
		t.Fatalf("verfügbar: %v %d", got, n)
	}
}

type sharedImage struct{ repo, tag string }

func toImages(in []sharedImage) []shared.DockerImage {
	out := make([]shared.DockerImage, len(in))
	for i, x := range in {
		out[i].Repository, out[i].Tag = x.repo, x.tag
	}
	return out
}
