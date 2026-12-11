package extauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/boonkerz/roster/internal/server/model"
)

const oidcTimeout = 15 * time.Second

// OIDCDefaults füllt leere Felder.
func OIDCDefaults(c model.OIDCConfig) model.OIDCConfig {
	if strings.TrimSpace(c.Name) == "" {
		c.Name = "SSO"
	}
	if strings.TrimSpace(c.Scopes) == "" {
		c.Scopes = "profile email"
	}
	if strings.TrimSpace(c.UsernameClaim) == "" {
		c.UsernameClaim = "preferred_username"
	}
	if strings.TrimSpace(c.EmailClaim) == "" {
		c.EmailClaim = "email"
	}
	if strings.TrimSpace(c.GroupsClaim) == "" {
		c.GroupsClaim = "groups"
	}
	return c
}

// ValidateOIDC prüft die Konfiguration auf offensichtliche Fehler.
func ValidateOIDC(c model.OIDCConfig) error {
	if !strings.HasPrefix(c.Issuer, "https://") && !strings.HasPrefix(c.Issuer, "http://") {
		return errors.New("Issuer-URL muss mit https:// beginnen")
	}
	if strings.TrimSpace(c.ClientID) == "" {
		return errors.New("Client-ID fehlt")
	}
	if c.RedirectURL != "" && !strings.HasPrefix(c.RedirectURL, "https://") && !strings.HasPrefix(c.RedirectURL, "http://") {
		return errors.New("Redirect-URL muss eine vollständige URL sein")
	}
	return nil
}

// OIDC hält den (per Discovery geladenen) Anbieter; er wird neu geladen, wenn sich
// der Issuer ändert oder das letzte Laden fehlgeschlagen ist.
type OIDC struct {
	mu       sync.Mutex
	issuer   string
	provider *oidc.Provider
	client   *http.Client
}

// NewOIDC erzeugt den Zwischenspeicher.
func NewOIDC() *OIDC { return &OIDC{client: &http.Client{Timeout: oidcTimeout}} }

func (o *OIDC) ctx(parent context.Context) context.Context {
	return oidc.ClientContext(parent, o.client)
}

func (o *OIDC) providerFor(issuer string) (*oidc.Provider, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil && o.issuer == issuer {
		return o.provider, nil
	}
	// Der Kontext lebt im Provider weiter (Abruf der Signaturschlüssel) – daher ohne
	// Abbruch, die Zeitgrenze setzt der HTTP-Client.
	p, err := oidc.NewProvider(o.ctx(context.Background()), issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc-discovery: %w", err)
	}
	o.issuer, o.provider = issuer, p
	return p, nil
}

func oauthConfig(p *oidc.Provider, c model.OIDCConfig, redirect string) *oauth2.Config {
	scopes := []string{oidc.ScopeOpenID}
	for _, s := range strings.Fields(c.Scopes) {
		if s != oidc.ScopeOpenID {
			scopes = append(scopes, s)
		}
	}
	return &oauth2.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, Endpoint: p.Endpoint(), RedirectURL: redirect, Scopes: scopes}
}

// AuthCodeURL liefert die Adresse, zu der der Browser für die Anmeldung geht.
func (o *OIDC) AuthCodeURL(c model.OIDCConfig, redirect, state, nonce, verifier string) (string, error) {
	p, err := o.providerFor(c.Issuer)
	if err != nil {
		return "", err
	}
	return oauthConfig(p, c, redirect).AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// Exchange löst den Code ein, prüft das ID-Token (Signatur, Aussteller, Empfänger,
// Ablauf, Nonce) und liefert die Identität.
func (o *OIDC) Exchange(parent context.Context, c model.OIDCConfig, redirect, code, nonce, verifier string) (*Identity, error) {
	c = OIDCDefaults(c)
	p, err := o.providerFor(c.Issuer)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(o.ctx(parent), oidcTimeout)
	defer cancel()
	tok, err := oauthConfig(p, c, redirect).Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("code einlösen: %w", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return nil, errors.New("anbieter lieferte kein id_token")
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: c.ClientID}).Verify(ctx, raw)
	if err != nil {
		return nil, fmt.Errorf("id_token ungültig: %w", err)
	}
	if idt.Nonce != nonce {
		return nil, errors.New("id_token: nonce passt nicht")
	}
	claims := map[string]any{}
	if err := idt.Claims(&claims); err != nil {
		return nil, fmt.Errorf("id_token: %w", err)
	}
	// Manche Anbieter liefern Name/Gruppen nur über den UserInfo-Endpunkt.
	if _, ok := claims[c.GroupsClaim]; !ok || claims[c.UsernameClaim] == nil {
		if ui, err := p.UserInfo(ctx, oauth2.StaticTokenSource(tok)); err == nil && ui.Subject == idt.Subject {
			extra := map[string]any{}
			if ui.Claims(&extra) == nil {
				for k, v := range extra {
					if _, have := claims[k]; !have {
						claims[k] = v
					}
				}
			}
		}
	}
	id := &Identity{
		ExternalID: idt.Issuer + "|" + idt.Subject,
		Username:   claimString(claims, c.UsernameClaim),
		Email:      claimString(claims, c.EmailClaim),
		Groups:     claimStrings(claims, c.GroupsClaim),
	}
	if id.Username == "" {
		id.Username = id.Email
	}
	if id.Username == "" {
		id.Username = idt.Subject
	}
	return id, nil
}

func claimString(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}

func claimStrings(m map[string]any, k string) []string {
	switch v := m[k].(type) {
	case string:
		return strings.Fields(v)
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
