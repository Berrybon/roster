package extauth

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/boonkerz/roster/internal/server/model"
)

// TestLDAPAgainstAD läuft gegen den Samba-AD-DC aus docker/compose.yml (Dienst
// samba-addc), z. B.:
//
//	docker compose -f docker/compose.yml up -d samba-addc
//	docker exec <container> samba-tool group add Roster-Admins
//	docker exec <container> samba-tool group addmembers Roster-Admins tester
//	ROSTER_TEST_LDAP_URL=ldaps://127.0.0.1:1636 go test ./internal/server/extauth
func TestLDAPAgainstAD(t *testing.T) {
	u := os.Getenv("ROSTER_TEST_LDAP_URL")
	if u == "" {
		t.Skip("ROSTER_TEST_LDAP_URL nicht gesetzt")
	}
	c := model.LDAPConfig{
		Enabled: true, URL: u, SkipVerify: true, // Samba erzeugt ein selbstsigniertes Zertifikat
		StartTLS: strings.HasPrefix(u, "ldap://"),
		BindDN:   "CN=Administrator,CN=Users,DC=example,DC=local", BindPassword: "Passw0rd!",
		BaseDN: "DC=example,DC=local",
		Roles:  model.RoleMapping{Admin: []string{"Roster-Admins"}, Default: "viewer"},
	}
	if err := ValidateLDAP(c); err != nil {
		t.Fatal(err)
	}

	id, err := LDAPAuthenticate(c, "TESTER", "Test1234")
	if err != nil {
		t.Fatalf("anmeldung tester: %v", err)
	}
	if id.Username != "tester" || !strings.HasPrefix(id.ExternalID, "guid:") {
		t.Fatalf("identität: %+v", id)
	}
	if r, ok := c.Roles.Match(id.Groups); !ok || r != model.RoleAdmin {
		t.Fatalf("rolle aus %v: %q %v", id.Groups, r, ok)
	}

	if _, err := LDAPAuthenticate(c, "tester", "falsch"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("falsches passwort: %v", err)
	}
	if _, err := LDAPAuthenticate(c, "gibtsnicht", "x"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unbekannt: %v", err)
	}
	if _, err := LDAPAuthenticate(c, "tester", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("leeres passwort: %v", err)
	}
	// Filter-Injection: * darf nicht als Platzhalter wirken.
	if _, err := LDAPAuthenticate(c, "test*", "Test1234"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("injection: %v", err)
	}

	v, err := LDAPTest(c, "viewer")
	if err != nil || v.Username != "viewer" {
		t.Fatalf("test-suche: %+v %v", v, err)
	}
	if _, ok := c.Roles.Match(v.Groups); ok {
		t.Fatalf("viewer sollte keiner Gruppe zugeordnet sein: %v", v.Groups)
	}

	bad := c
	bad.BindPassword = "falsch"
	if _, err := LDAPTest(bad, ""); err == nil || errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("falsches dienstkonto-passwort sollte als verbindungsfehler gelten: %v", err)
	}
}
