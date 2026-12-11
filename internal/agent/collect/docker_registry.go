package collect

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

// Image-Updates: Für die Images der Container vergleicht der Agent einmal täglich den
// lokalen Digest (RepoDigests) mit dem Digest, den die Registry für denselben Tag meldet
// (HEAD /v2/<repo>/manifests/<tag>, zählt bei Docker Hub nicht gegen das Pull-Limit).
// Zugangsdaten kommen aus der docker-config (`docker login`); Credential-Helper werden
// nicht ausgewertet – private Images dort bleiben „nicht prüfbar“.

const (
	ImageUpdateCurrent   = "current"   // lokaler Stand = Registry
	ImageUpdateAvailable = "available" // Registry hat für den Tag einen neueren Stand
	ImageUpdateUnknown   = "unknown"   // nicht prüfbar (Registry nicht erreichbar, privat, lokal gebaut …)
)

type imageRef struct{ Registry, Repo, Tag string }

// parseImageRef zerlegt eine Image-Angabe wie „nginx“, „ghcr.io/org/app:1.2“ oder
// „registry:5000/team/app:latest“. Angaben mit Digest (…@sha256:…) oder Image-IDs sind fest
// und haben kein Update → false.
func parseImageRef(ref string) (imageRef, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.Contains(ref, "@") || strings.HasPrefix(ref, "sha256:") || ref == "<none>" || strings.Contains(ref, "<none>") {
		return imageRef{}, false
	}
	r := imageRef{Registry: "docker.io", Tag: "latest"}
	name := ref
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		r.Tag, name = name[i+1:], name[:i]
	}
	first, rest, hasSlash := strings.Cut(name, "/")
	if hasSlash && (strings.ContainsAny(first, ".:") || first == "localhost") {
		r.Registry, name = first, rest
	}
	if r.Registry == "docker.io" && !strings.Contains(name, "/") {
		name = "library/" + name
	}
	r.Repo = strings.ToLower(name)
	if r.Repo == "" || r.Tag == "" {
		return imageRef{}, false
	}
	return r, true
}

// registryHost liefert den API-Host einer Registry (Docker Hub hat einen eigenen).
func registryHost(reg string) string {
	if reg == "docker.io" || reg == "index.docker.io" {
		return "registry-1.docker.io"
	}
	return reg
}

// dockerCreds liest „benutzer:passwort“ für eine Registry aus der docker-config.
func dockerCreds(reg string) string {
	var paths []string
	if d := os.Getenv("DOCKER_CONFIG"); d != "" {
		paths = append(paths, filepath.Join(d, "config.json"))
	}
	if h, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(h, ".docker", "config.json"))
	}
	paths = append(paths, "/root/.docker/config.json")
	keys := []string{reg, "https://" + reg, "https://" + reg + "/v1/", "https://" + reg + "/v2/"}
	if reg == "docker.io" {
		keys = append(keys, "https://index.docker.io/v1/", "index.docker.io")
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var cfg struct {
			Auths map[string]struct {
				Auth string `json:"auth"`
			} `json:"auths"`
		}
		if json.Unmarshal(b, &cfg) != nil {
			continue
		}
		for _, k := range keys {
			if a, ok := cfg.Auths[k]; ok && a.Auth != "" {
				if dec, err := base64.StdEncoding.DecodeString(a.Auth); err == nil {
					return string(dec)
				}
			}
		}
	}
	return ""
}

var manifestAccept = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.docker.distribution.manifest.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
}, ", ")

// parseChallenge liest „Bearer realm="…",service="…",scope="…"“.
func parseChallenge(h string) (scheme string, params map[string]string) {
	scheme, rest, _ := strings.Cut(strings.TrimSpace(h), " ")
	params = map[string]string{}
	for _, part := range strings.Split(rest, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			params[strings.ToLower(k)] = strings.Trim(v, `"`)
		}
	}
	return strings.ToLower(scheme), params
}

// remoteDigest fragt den Manifest-Digest eines Tags ab (base z. B. https://registry-1.docker.io).
func remoteDigest(ctx context.Context, client *http.Client, base, repo, tag, creds string) (string, error) {
	u := fmt.Sprintf("%s/v2/%s/manifests/%s", strings.TrimRight(base, "/"), repo, url.PathEscape(tag))
	do := func(method, auth string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", manifestAccept)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		return client.Do(req)
	}
	resp, err := do(http.MethodHead, "")
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	auth := ""
	if resp.StatusCode == http.StatusUnauthorized {
		scheme, p := parseChallenge(resp.Header.Get("Www-Authenticate"))
		switch scheme {
		case "bearer":
			tok, err := registryToken(ctx, client, p, creds)
			if err != nil {
				return "", err
			}
			auth = "Bearer " + tok
		case "basic":
			if creds == "" {
				return "", errors.New("Registry verlangt Anmeldung (docker login)")
			}
			auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(creds))
		default:
			return "", fmt.Errorf("unbekannte Anmeldung %q", scheme)
		}
		if resp, err = do(http.MethodHead, auth); err != nil {
			return "", err
		}
		resp.Body.Close()
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return "", errors.New("nicht in der Registry oder privat (docker login)")
	case http.StatusNotFound:
		return "", errors.New("Tag in der Registry nicht gefunden")
	default:
		return "", fmt.Errorf("Registry: HTTP %d", resp.StatusCode)
	}
	if d := resp.Header.Get("Docker-Content-Digest"); d != "" {
		return d, nil
	}
	// Manche Registries liefern den Digest nur bei GET: dann selbst berechnen.
	resp, err = do(http.MethodGet, auth)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if d := resp.Header.Get("Docker-Content-Digest"); d != "" {
		return d, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func registryToken(ctx context.Context, client *http.Client, p map[string]string, creds string) (string, error) {
	realm := p["realm"]
	if realm == "" {
		return "", errors.New("Registry ohne Token-Adresse")
	}
	q := url.Values{}
	if p["service"] != "" {
		q.Set("service", p["service"])
	}
	if p["scope"] != "" {
		q.Set("scope", p["scope"])
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realm+"?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	if creds != "" {
		user, pass, _ := strings.Cut(creds, ":")
		req.SetBasicAuth(user, pass)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Token: HTTP %d", resp.StatusCode)
	}
	var t struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&t); err != nil {
		return "", err
	}
	if t.Token == "" {
		t.Token = t.AccessToken
	}
	if t.Token == "" {
		return "", errors.New("Registry lieferte kein Token")
	}
	return t.Token, nil
}

// imageUpdateState ist das Ergebnis der letzten Prüfung je Image-Angabe.
type imageUpdateState struct {
	Status  string
	Error   string
	Checked time.Time
}

var (
	imageUpdMu sync.Mutex
	imageUpd   = map[string]imageUpdateState{} // normalisierte Angabe (registry/repo:tag) → Stand
)

func (r imageRef) key() string { return r.Registry + "/" + r.Repo + ":" + r.Tag }

// localDigests liest die RepoDigests eines lokalen Images.
func localDigests(ctx context.Context, ref string) []string {
	var list []string
	_ = json.Unmarshal([]byte(dockerRun(ctx, "image", "inspect", "--format", "{{json .RepoDigests}}", ref)), &list)
	var out []string
	for _, d := range list {
		if _, dg, ok := strings.Cut(d, "@"); ok {
			out = append(out, dg)
		}
	}
	return out
}

// CheckImageUpdates prüft die Images aller Container gegen ihre Registry (höchstens maxAge
// alte Ergebnisse werden wiederverwendet). Liefert die Zahl der geprüften Images.
func CheckImageUpdates(ctx context.Context, maxAge time.Duration) int {
	if !DockerAvailable() {
		return 0
	}
	client := &http.Client{Timeout: 20 * time.Second}
	seen := map[string]bool{}
	checked := 0
	for _, c := range DockerContainers(ctx) {
		ref, ok := parseImageRef(c.Image)
		if !ok || seen[ref.key()] {
			continue
		}
		seen[ref.key()] = true
		imageUpdMu.Lock()
		prev, had := imageUpd[ref.key()]
		imageUpdMu.Unlock()
		if had && time.Since(prev.Checked) < maxAge {
			continue
		}
		st := imageUpdateState{Status: ImageUpdateUnknown, Checked: time.Now()}
		local := localDigests(ctx, c.Image)
		if len(local) == 0 {
			st.Error = "lokal gebaut oder ohne Registry-Digest"
		} else {
			cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			remote, err := remoteDigest(cctx, client, "https://"+registryHost(ref.Registry), ref.Repo, ref.Tag, dockerCreds(ref.Registry))
			cancel()
			switch {
			case err != nil:
				st.Error = err.Error()
			case containsStr(local, remote):
				st.Status = ImageUpdateCurrent
			default:
				st.Status = ImageUpdateAvailable
			}
		}
		imageUpdMu.Lock()
		imageUpd[ref.key()] = st
		imageUpdMu.Unlock()
		checked++
		if checked >= 200 {
			break
		}
	}
	return checked
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// applyImageUpdates trägt den letzten Prüfstand in die Image-Liste ein.
func applyImageUpdates(images []shared.DockerImage) {
	imageUpdMu.Lock()
	defer imageUpdMu.Unlock()
	if len(imageUpd) == 0 {
		return
	}
	for i := range images {
		ref, ok := parseImageRef(images[i].Repository + ":" + images[i].Tag)
		if !ok {
			continue
		}
		if st, ok := imageUpd[ref.key()]; ok {
			images[i].Update = st.Status
			images[i].UpdateError = st.Error
			images[i].UpdateChecked = st.Checked.UTC().Format(time.RFC3339)
		}
	}
}

// ImageUpdatesAvailable liefert die Images (repo:tag, Docker Hub ohne Präfix) mit
// verfügbarem Update und die Zahl überhaupt geprüfter Images – für den Docker-Check.
func ImageUpdatesAvailable() (available []string, checked int) {
	imageUpdMu.Lock()
	defer imageUpdMu.Unlock()
	for k, st := range imageUpd {
		checked++
		if st.Status == ImageUpdateAvailable {
			available = append(available, strings.TrimPrefix(strings.TrimPrefix(k, "docker.io/"), "library/"))
		}
	}
	sort.Strings(available)
	return available, checked
}
