package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Versionsanzeige in der Oberfläche: laufende Version und neuestes GitHub-Release.
// Der Server fragt GitHub höchstens alle 6 h (Fehler: 30 min Pause), abschaltbar über
// update_check / ROSTER_UPDATE_CHECK=false. Nur für angemeldete Nutzer – eine öffentlich
// sichtbare Version verriete Angreifern, welche Lücken offen sind.

const releasesURL = "https://api.github.com/repos/boonkerz/roster/releases/latest"

type releaseInfo struct {
	tag, url string
	checked  time.Time
	ok       bool
}

type releaseChecker struct {
	mu     sync.Mutex
	cur    releaseInfo
	client *http.Client
	url    string
}

func newReleaseChecker() *releaseChecker {
	return &releaseChecker{client: &http.Client{Timeout: 10 * time.Second}, url: releasesURL}
}

// latest liefert das zuletzt bekannte Release; ist es veraltet, wird synchron (kurz)
// nachgefragt – gleichzeitige Aufrufe warten auf denselben Abruf.
func (c *releaseChecker) latest(ctx context.Context) releaseInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	ttl := 6 * time.Hour
	if !c.cur.ok {
		ttl = 30 * time.Minute
	}
	if !c.cur.checked.IsZero() && time.Since(c.cur.checked) < ttl {
		return c.cur
	}
	info := releaseInfo{checked: time.Now()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err == nil {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "roster-server")
		if resp, err := c.client.Do(req); err == nil {
			var body struct {
				TagName string `json:"tag_name"`
				HTMLURL string `json:"html_url"`
			}
			if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body) == nil && body.TagName != "" {
				info.tag, info.url, info.ok = body.TagName, body.HTMLURL, true
			}
			resp.Body.Close()
		}
	}
	if !info.ok && c.cur.ok { // Abruf gescheitert: alten Stand behalten
		info.tag, info.url, info.ok = c.cur.tag, c.cur.url, true
	}
	c.cur = info
	return info
}

// parseVersion zerlegt "v1.2.3" / "1.2.3" (Suffixe wie "-rc1" ignoriert).
func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// newerVersion: latest ist echt neuer als current (beide gültig).
func newerVersion(latest, current string) bool {
	l, ok1 := parseVersion(latest)
	c, ok2 := parseVersion(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"version": s.version}
	s.demoInfo(out)
	if s.cfg.UpdateCheck && s.releases != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if info := s.releases.latest(ctx); info.ok {
			out["latest"] = strings.TrimPrefix(info.tag, "v")
			out["latest_url"] = info.url
			out["outdated"] = newerVersion(info.tag, s.version)
		}
	}
	s.writeJSON(w, http.StatusOK, out)
}
