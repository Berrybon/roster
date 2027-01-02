package pve

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// API beschreibt den Zugang zur Proxmox-HTTP-API per API-Token.
type API struct {
	BaseURL     string // z. B. https://pve1:8006 (ohne /api2/json)
	TokenID     string // USER@REALM!TOKENNAME
	TokenSecret string
	VerifyTLS   bool
}

// Normalize ergänzt Schema und Standard-Port und entfernt einen Schrägstrich am Ende.
func Normalize(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	base = strings.TrimSuffix(base, "/api2/json")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "https://" + base
	}
	if u, err := url.Parse(base); err == nil && u.Port() == "" && u.Scheme == "https" {
		u.Host += ":8006"
		base = u.String()
	}
	return base
}

// HTTPGetter liefert einen Getter, der die API per Token abfragt. Die pvesh-Argumente
// ("--type", "vm") werden zu Query-Parametern (?type=vm).
func HTTPGetter(a API) Getter {
	do := HTTPDo(a)
	return func(ctx context.Context, out any, path string, args ...string) error {
		data, err := do(ctx, http.MethodGet, path, args...)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, out)
	}
}

// Doer führt einen API-Aufruf aus und liefert den data-Teil der Antwort.
type Doer func(ctx context.Context, method, path string, args ...string) (json.RawMessage, error)

// HTTPDo liefert einen Doer für GET, POST und DELETE. Die Argumente im pvesh-Stil
// ("--vmid", "100") gehen bei GET/DELETE in die Query, bei POST in den Formular-Body.
// Ob ein schreibender Aufruf erlaubt ist, entscheiden allein die Rechte des Tokens.
func HTTPDo(a API) Doer {
	base := Normalize(a.BaseURL)
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !a.VerifyTLS}, //nolint:gosec // PVE ist meist selbstsigniert; abschaltbar
		},
	}
	auth := "PVEAPIToken=" + strings.TrimSpace(a.TokenID) + "=" + strings.TrimSpace(a.TokenSecret)
	return func(ctx context.Context, method, path string, args ...string) (json.RawMessage, error) {
		q := url.Values{}
		for i := 0; i+1 < len(args); i += 2 {
			q.Set(strings.TrimLeft(args[i], "-"), args[i+1])
		}
		u := base + "/api2/json" + path
		var body io.Reader
		if method == http.MethodPost {
			body = strings.NewReader(q.Encode())
		} else if len(q) > 0 {
			u += "?" + q.Encode()
		}
		req, err := http.NewRequestWithContext(ctx, method, u, body)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", auth)
		if body != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("pve-api %s: %w", path, err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			// Nur Status und Proxmox' eigene Meldung (Statuszeile), nie den Antwortinhalt:
			// eine falsch gesetzte URL soll keine fremden Seiten auslesbar machen.
			msg := strings.TrimSpace(resp.Status)
			switch {
			case resp.StatusCode == http.StatusUnauthorized:
				msg += " (Token ungültig?)"
			case resp.StatusCode == http.StatusForbidden && method == http.MethodGet:
				msg += " (dem Token fehlt die Berechtigung – für das Inventar genügt PVEAuditor auf /)"
			case resp.StatusCode == http.StatusForbidden:
				msg += " (der Token darf das nicht – z. B. Rolle PVEVMUser für Start/Stop, VM.Backup + Datastore.AllocateSpace für Backups)"
			}
			return nil, fmt.Errorf("pve-api %s: %s", path, msg)
		}
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, fmt.Errorf("pve-api %s: %w", path, err)
		}
		return env.Data, nil
	}
}
