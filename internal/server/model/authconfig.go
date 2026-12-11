package model

import "strings"

// AuthConfig ist die Konfiguration der externen Anmeldung (Verzeichnisdienst und
// OIDC/SSO). Sie liegt verschlüsselt in auth_config; Geheimnisse (BindPassword,
// ClientSecret) gibt die API nie zurück.
type AuthConfig struct {
	LDAP LDAPConfig `json:"ldap"`
	OIDC OIDCConfig `json:"oidc"`
}

// LDAPConfig beschreibt die Anmeldung gegen LDAP bzw. Active Directory: Suche des
// Kontos mit einem Dienstkonto, danach Bind mit dem Passwort des Benutzers.
type LDAPConfig struct {
	Enabled      bool   `json:"enabled"`
	URL          string `json:"url"`         // ldaps://dc.example.com:636 oder ldap://…
	StartTLS     bool   `json:"start_tls"`   // bei ldap:// auf TLS hochstufen
	SkipVerify   bool   `json:"skip_verify"` // Zertifikat nicht prüfen (nur Test)
	BindDN       string `json:"bind_dn"`     // Dienstkonto für die Suche (leer = anonym)
	BindPassword string `json:"bind_password,omitempty"`
	BaseDN       string `json:"base_dn"`
	// UserFilter mit Platzhalter {username}, z. B. (sAMAccountName={username}).
	UserFilter   string      `json:"user_filter"`
	UsernameAttr string      `json:"username_attr"` // Anzeige-/Anmeldename, z. B. sAMAccountName
	EmailAttr    string      `json:"email_attr"`
	GroupAttr    string      `json:"group_attr"` // z. B. memberOf
	Roles        RoleMapping `json:"roles"`
}

// OIDCConfig beschreibt die Anmeldung über einen OpenID-Connect-Anbieter
// (Entra ID, Google, Keycloak, Authentik …) mit Authorization Code + PKCE.
type OIDCConfig struct {
	Enabled       bool        `json:"enabled"`
	Name          string      `json:"name"` // Beschriftung des Anmeldeknopfs
	Issuer        string      `json:"issuer"`
	ClientID      string      `json:"client_id"`
	ClientSecret  string      `json:"client_secret,omitempty"`
	RedirectURL   string      `json:"redirect_url"` // leer = external_url + Callback-Pfad
	Scopes        string      `json:"scopes"`       // zusätzlich zu openid, durch Leerzeichen getrennt
	UsernameClaim string      `json:"username_claim"`
	EmailClaim    string      `json:"email_claim"`
	GroupsClaim   string      `json:"groups_claim"`
	Roles         RoleMapping `json:"roles"`
	// Skip2FA: Roster verlangt für SSO-Konten keinen eigenen zweiten Faktor (die MFA
	// erledigt der Anbieter).
	Skip2FA bool `json:"skip_2fa"`
}

// RoleMapping ordnet Gruppen Rollen zu. Sind Gruppen eingetragen, bestimmen sie die
// Rolle bei jeder Anmeldung; Default gilt, wenn keine passt ("" = Zugang verweigert).
// Ohne eingetragene Gruppen bekommen neue Konten Default, bestehende behalten ihre Rolle.
type RoleMapping struct {
	Admin      []string `json:"admin"`
	Technician []string `json:"technician"`
	Viewer     []string `json:"viewer"`
	Default    string   `json:"default"`
}

// Configured meldet, ob überhaupt Gruppen zugeordnet sind.
func (m RoleMapping) Configured() bool {
	return len(m.Admin)+len(m.Technician)+len(m.Viewer) > 0
}

// Match liefert die höchste Rolle, deren Gruppen der Benutzer angehört. Eine Gruppe
// passt, wenn sie gleich dem Gruppenwert ist (ohne Groß-/Kleinschreibung) oder – bei
// LDAP-DNs – gleich dessen erstem CN (Admins können „Roster-Admins“ statt des ganzen
// DN eintragen).
func (m RoleMapping) Match(groups []string) (Role, bool) {
	has := func(want []string) bool {
		for _, w := range want {
			w = strings.TrimSpace(w)
			if w == "" {
				continue
			}
			for _, g := range groups {
				if strings.EqualFold(g, w) || strings.EqualFold(firstCN(g), w) {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has(m.Admin):
		return RoleAdmin, true
	case has(m.Technician):
		return RoleTech, true
	case has(m.Viewer):
		return RoleViewer, true
	}
	return "", false
}

// firstCN liefert den Wert des ersten RDN, wenn er CN=… ist ("" sonst).
func firstCN(dn string) string {
	first, _, _ := strings.Cut(dn, ",")
	k, v, ok := strings.Cut(first, "=")
	if !ok || !strings.EqualFold(strings.TrimSpace(k), "cn") {
		return ""
	}
	return strings.TrimSpace(v)
}

// ValidRole meldet, ob r eine eingebaute Rolle ist.
func ValidRole(r Role) bool { return r == RoleAdmin || r == RoleTech || r == RoleViewer }
