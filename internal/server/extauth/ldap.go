package extauth

import (
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	"github.com/boonkerz/roster/internal/server/model"
)

const ldapTimeout = 10 * time.Second

// LDAPDefaults füllt leere Felder mit Werten für Active Directory.
func LDAPDefaults(c model.LDAPConfig) model.LDAPConfig {
	if strings.TrimSpace(c.UserFilter) == "" {
		c.UserFilter = "(&(objectClass=user)(sAMAccountName={username}))"
	}
	if strings.TrimSpace(c.UsernameAttr) == "" {
		c.UsernameAttr = "sAMAccountName"
	}
	if strings.TrimSpace(c.EmailAttr) == "" {
		c.EmailAttr = "mail"
	}
	if strings.TrimSpace(c.GroupAttr) == "" {
		c.GroupAttr = "memberOf"
	}
	return c
}

// ValidateLDAP prüft die Konfiguration auf offensichtliche Fehler.
func ValidateLDAP(c model.LDAPConfig) error {
	u := strings.ToLower(strings.TrimSpace(c.URL))
	if !strings.HasPrefix(u, "ldap://") && !strings.HasPrefix(u, "ldaps://") {
		return errors.New("LDAP-URL muss mit ldap:// oder ldaps:// beginnen")
	}
	if strings.TrimSpace(c.BaseDN) == "" {
		return errors.New("Basis-DN fehlt")
	}
	if !strings.Contains(LDAPDefaults(c).UserFilter, "{username}") {
		return errors.New("der Benutzerfilter braucht den Platzhalter {username}")
	}
	return nil
}

// dialLDAP verbindet (mit TLS bzw. StartTLS) und bindet das Dienstkonto.
func dialLDAP(c model.LDAPConfig) (*ldap.Conn, error) {
	host := ""
	if i := strings.Index(c.URL, "://"); i >= 0 {
		host = c.URL[i+3:]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	tlsCfg := &tls.Config{ServerName: host, InsecureSkipVerify: c.SkipVerify, MinVersion: tls.VersionTLS12} //nolint:gosec // nur auf ausdrücklichen Wunsch
	conn, err := ldap.DialURL(c.URL, ldap.DialWithDialer(&net.Dialer{Timeout: ldapTimeout}), ldap.DialWithTLSConfig(tlsCfg))
	if err != nil {
		return nil, fmt.Errorf("verbindung zum verzeichnis: %w", err)
	}
	conn.SetTimeout(ldapTimeout)
	if c.StartTLS && strings.HasPrefix(strings.ToLower(c.URL), "ldap://") {
		if err := conn.StartTLS(tlsCfg); err != nil {
			conn.Close()
			return nil, fmt.Errorf("starttls: %w", err)
		}
	}
	if c.BindDN != "" {
		if err := conn.Bind(c.BindDN, c.BindPassword); err != nil {
			conn.Close()
			return nil, fmt.Errorf("anmeldung des dienstkontos: %w", err)
		}
	}
	return conn, nil
}

// LDAPAuthenticate sucht das Konto und prüft das Passwort per Bind. Fehler, die nicht
// ErrInvalidCredentials sind, betreffen Verbindung oder Konfiguration.
func LDAPAuthenticate(c model.LDAPConfig, username, password string) (*Identity, error) {
	c = LDAPDefaults(c)
	username = strings.TrimSpace(username)
	// Leeres Passwort wäre ein „unauthenticated bind“, den manche Server als Erfolg
	// melden – nie zulassen.
	if username == "" || password == "" {
		return nil, ErrInvalidCredentials
	}
	conn, err := dialLDAP(c)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	entry, err := findUser(conn, c, username)
	if err != nil {
		return nil, err
	}
	if err := conn.Bind(entry.DN, password); err != nil {
		var le *ldap.Error
		if errors.As(err, &le) && le.ResultCode == ldap.LDAPResultInvalidCredentials {
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("anmeldung am verzeichnis: %w", err)
	}
	return identityFrom(c, entry, username), nil
}

// LDAPTest prüft Verbindung und Dienstkonto; mit username zusätzlich, ob das Konto
// gefunden wird (ohne Passwort), und liefert dessen Identität.
func LDAPTest(c model.LDAPConfig, username string) (*Identity, error) {
	c = LDAPDefaults(c)
	conn, err := dialLDAP(c)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if strings.TrimSpace(username) == "" {
		return nil, nil
	}
	entry, err := findUser(conn, c, strings.TrimSpace(username))
	if err != nil {
		return nil, err
	}
	return identityFrom(c, entry, username), nil
}

func findUser(conn *ldap.Conn, c model.LDAPConfig, username string) (*ldap.Entry, error) {
	filter := strings.ReplaceAll(c.UserFilter, "{username}", ldap.EscapeFilter(username))
	req := ldap.NewSearchRequest(c.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, int(ldapTimeout/time.Second), false,
		filter, []string{c.UsernameAttr, c.EmailAttr, c.GroupAttr, "objectGUID", "entryUUID"}, nil)
	res, err := conn.Search(req)
	if err != nil {
		var le *ldap.Error
		if errors.As(err, &le) && le.ResultCode == ldap.LDAPResultSizeLimitExceeded {
			return nil, ErrInvalidCredentials // mehrdeutig
		}
		return nil, fmt.Errorf("suche im verzeichnis: %w", err)
	}
	if len(res.Entries) != 1 {
		return nil, ErrInvalidCredentials
	}
	return res.Entries[0], nil
}

func identityFrom(c model.LDAPConfig, e *ldap.Entry, typed string) *Identity {
	id := &Identity{
		Username: e.GetAttributeValue(c.UsernameAttr),
		Email:    e.GetAttributeValue(c.EmailAttr),
		Groups:   e.GetAttributeValues(c.GroupAttr),
	}
	if id.Username == "" {
		id.Username = typed
	}
	switch {
	case len(e.GetRawAttributeValue("objectGUID")) > 0:
		id.ExternalID = "guid:" + hex.EncodeToString(e.GetRawAttributeValue("objectGUID"))
	case e.GetAttributeValue("entryUUID") != "":
		id.ExternalID = "uuid:" + e.GetAttributeValue("entryUUID")
	default:
		id.ExternalID = "dn:" + strings.ToLower(e.DN)
	}
	return id
}
