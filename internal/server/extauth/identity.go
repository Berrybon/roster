// Package extauth meldet Benutzer bei externen Quellen an: LDAP/Active Directory
// (Suche + Bind) und OpenID Connect (Authorization Code mit PKCE). Es liefert nur
// die Identität; Konten anlegen und Rollen setzen macht die API.
package extauth

import "errors"

// Identity ist ein extern bestätigter Benutzer.
type Identity struct {
	ExternalID string   // unveränderliche Kennung (objectGUID, entryUUID, DN bzw. issuer|sub)
	Username   string   // Anmeldename
	Email      string   //
	Groups     []string // Gruppen (DNs bei LDAP, Claim-Werte bei OIDC)
}

// ErrInvalidCredentials: Konto unbekannt, mehrdeutig oder Passwort falsch.
var ErrInvalidCredentials = errors.New("ungültige anmeldedaten")
