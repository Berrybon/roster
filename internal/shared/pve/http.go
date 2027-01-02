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
	base := Normalize(a.BaseURL)
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !a.VerifyTLS}, //nolint:gosec // PVE ist meist selbstsigniert; abschaltbar
		},
	}
	auth := "PVEAPIToken=" + strings.TrimSpace(a.TokenID) + "=" + strings.TrimSpace(a.TokenSecret)
	return func(ctx context.Context, out any, path string, args ...string) error {
		q := url.Values{}
		for i := 0; i+1 < len(args); i += 2 {
			q.Set(strings.TrimLeft(args[i], "-"), args[i+1])
		}
		u := base + "/api2/json" + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", auth)
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("pve-api %s: %w", path, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			msg := strings.TrimSpace(resp.Status)
			if resp.StatusCode == http.StatusUnauthorized {
				msg += " (Token ungültig?)"
			} else if resp.StatusCode == http.StatusForbidden {
				msg += " (Token fehlt die Berechtigung, z. B. Rolle PVEAuditor auf /)"
			}
			return fmt.Errorf("pve-api %s: %s", path, msg)
		}
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			return fmt.Errorf("pve-api %s: %w", path, err)
		}
		return json.Unmarshal(env.Data, out)
	}
}
