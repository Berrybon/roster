package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

// fakeIdP ist ein minimaler OIDC-Anbieter: Discovery, JWKS und Token-Endpunkt. Die
// Claims des nächsten ID-Tokens setzt der Test über next.
type fakeIdP struct {
	srv   *httptest.Server
	key   *rsa.PrivateKey
	nonce string // aus der Autorisierungs-URL
	next  map[string]any
	codes int
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/authorize", "token_endpoint": f.srv.URL + "/token",
			"jwks_uri": f.srv.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("code") != "good-code" || r.Form.Get("code_verifier") == "" {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		f.codes++
		claims := map[string]any{"iss": f.srv.URL, "aud": "roster", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": f.nonce}
		for k, v := range f.next {
			claims[k] = v
		}
		sig, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k1"}}, nil)
		payload, _ := json.Marshal(claims)
		obj, _ := sig.Sign(payload)
		raw, _ := obj.CompactSerialize()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": raw})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func newAuthTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := config.Config{Require2FA: true, ExternalURL: "https://roster.test", OfflineAfter: time.Hour}
	s := New(st, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "test")
	return s, st
}

// ssoLogin spielt Start → (Anbieter) → Rücksprung durch und liefert die Weiterleitung
// des Rücksprungs sowie die gesetzten Cookies.
func ssoLogin(t *testing.T, s *Server, idp *fakeIdP, code string, tamperState bool) (string, []*http.Cookie) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/start", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	if !strings.HasPrefix(loc.String(), idp.srv.URL+"/authorize") {
		t.Fatalf("start leitet nicht zum Anbieter: %s", loc)
	}
	q := loc.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("redirect_uri") != "https://roster.test/api/v1/auth/oidc/callback" {
		t.Fatalf("autorisierungs-url unvollständig: %s", loc)
	}
	idp.nonce = q.Get("nonce")
	state := q.Get("state")
	if tamperState {
		state = "fremd"
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback?code="+code+"&state="+url.QueryEscape(state), nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	rec2 := httptest.NewRecorder()
	s.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusFound {
		t.Fatalf("callback: %d %s", rec2.Code, rec2.Body)
	}
	return rec2.Header().Get("Location"), rec2.Result().Cookies()
}

func sessionFrom(cookies []*http.Cookie) *http.Cookie {
	for _, c := range cookies {
		if c.Name == sessionCookie && c.Value != "" {
			return c
		}
	}
	return nil
}

func TestOIDCLogin(t *testing.T) {
	s, st := newAuthTestServer(t)
	ctx := context.Background()
	idp := newFakeIdP(t)
	// Ein lokaler Admin existiert (Notzugang) und ein lokaler „alice“.
	for _, u := range []*model.User{
		{ID: store.NewID(), Username: "root", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: "x"},
		{ID: store.NewID(), Username: "alice", Role: model.RoleViewer, AuthSource: model.AuthLocal, PasswordHash: "x"},
	} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	cfg := model.AuthConfig{OIDC: model.OIDCConfig{Enabled: true, Name: "Test-IdP", Issuer: idp.srv.URL, ClientID: "roster", ClientSecret: "geheim",
		Roles: model.RoleMapping{Admin: []string{"roster-admins"}, Technician: []string{"roster-techs"}, Default: ""}}}
	if err := st.SaveAuthConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}

	// Öffentliche Anbieterliste nennt den Knopf, aber kein Geheimnis.
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/providers", nil))
	if !strings.Contains(rec.Body.String(), "Test-IdP") || strings.Contains(rec.Body.String(), "geheim") {
		t.Fatalf("providers: %s", rec.Body)
	}

	// 1) Erste Anmeldung: Konto wird mit der Rolle aus der Gruppe angelegt.
	idp.next = map[string]any{"sub": "u-1", "preferred_username": "bob", "email": "bob@example.com", "groups": []string{"roster-techs"}}
	loc, cookies := ssoLogin(t, s, idp, "good-code", false)
	if loc != "/" || sessionFrom(cookies) == nil {
		t.Fatalf("anmeldung: location=%q, session=%v", loc, sessionFrom(cookies))
	}
	bob, err := st.GetUserByUsername(ctx, "bob")
	if err != nil || bob.Role != model.RoleTech || bob.AuthSource != model.AuthOIDC || bob.Email != "bob@example.com" {
		t.Fatalf("konto: %+v %v", bob, err)
	}
	// Die Session ist gültig; ohne 2FA-Ausnahme verlangt Roster weiterhin 2FA.
	me := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	me.AddCookie(sessionFrom(cookies))
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, me)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"require_2fa":true`) {
		t.Fatalf("me: %d %s", rec.Code, rec.Body)
	}

	// 2) Gruppenwechsel und Umbenennung beim Anbieter wirken bei der nächsten Anmeldung
	//    (dasselbe Konto über sub, kein neues).
	idp.next = map[string]any{"sub": "u-1", "preferred_username": "bobby", "groups": []string{"roster-admins"}}
	if loc, _ = ssoLogin(t, s, idp, "good-code", false); loc != "/" {
		t.Fatalf("zweite anmeldung: %q", loc)
	}
	if u, err := st.GetUserByID(ctx, bob.ID); err != nil || u.Role != model.RoleAdmin || u.Username != "bobby" {
		t.Fatalf("abgleich: %+v %v", u, err)
	}

	// 3) Keine freigegebene Gruppe, Default leer → kein Zugang, keine Session.
	idp.next = map[string]any{"sub": "u-2", "preferred_username": "carol", "groups": []string{"sales"}}
	loc, cookies = ssoLogin(t, s, idp, "good-code", false)
	if !strings.HasPrefix(loc, "/login#sso_error=") || sessionFrom(cookies) != nil {
		t.Fatalf("ohne gruppe: %q", loc)
	}
	if _, err := st.GetUserByUsername(ctx, "carol"); err == nil {
		t.Fatal("konto ohne gruppe wurde angelegt")
	}

	// 4) Name eines lokalen Kontos: wird nie übernommen.
	idp.next = map[string]any{"sub": "u-3", "preferred_username": "alice", "groups": []string{"roster-admins"}}
	loc, cookies = ssoLogin(t, s, idp, "good-code", false)
	if !strings.HasPrefix(loc, "/login#sso_error=") || sessionFrom(cookies) != nil {
		t.Fatalf("übernahme lokales konto: %q", loc)
	}
	if u, _ := st.GetUserByUsername(ctx, "alice"); u.AuthSource != model.AuthLocal || u.Role != model.RoleViewer {
		t.Fatalf("lokales konto verändert: %+v", u)
	}

	// 5) Fremder state bzw. falscher Code → abgewiesen.
	before := idp.codes
	if loc, cookies = ssoLogin(t, s, idp, "good-code", true); !strings.HasPrefix(loc, "/login#sso_error=") || sessionFrom(cookies) != nil {
		t.Fatalf("fremder state: %q", loc)
	}
	if idp.codes != before {
		t.Fatal("code trotz fremdem state eingelöst")
	}
	if loc, cookies = ssoLogin(t, s, idp, "bad-code", false); !strings.HasPrefix(loc, "/login#sso_error=") || sessionFrom(cookies) != nil {
		t.Fatalf("falscher code: %q", loc)
	}

	// 6) Mit 2FA-Ausnahme braucht das SSO-Konto keine Roster-2FA.
	cfg.OIDC.Skip2FA = true
	s.authCfg.Store(&cfg)
	idp.next = map[string]any{"sub": "u-1", "preferred_username": "bobby", "groups": []string{"roster-admins"}}
	_, cookies = ssoLogin(t, s, idp, "good-code", false)
	me = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	me.AddCookie(sessionFrom(cookies))
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, me)
	if rec.Code != http.StatusOK {
		t.Fatalf("dashboard mit sso ohne 2fa: %d %s", rec.Code, rec.Body)
	}
}

// TestLDAPLoginFallbacks: lokale Konten melden sich auch bei eingeschaltetem (hier
// unerreichbarem) Verzeichnis lokal an; unbekannte Namen gehen ans Verzeichnis.
func TestLDAPLoginFallbacks(t *testing.T) {
	s, st := newAuthTestServer(t)
	ctx := context.Background()
	hash, _ := auth.HashPassword("lokal-pass-1")
	if err := st.CreateUser(ctx, &model.User{ID: store.NewID(), Username: "root", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: hash}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveAuthConfig(ctx, model.AuthConfig{LDAP: model.LDAPConfig{Enabled: true, URL: "ldap://127.0.0.1:1", BaseDN: "dc=x"}}); err != nil {
		t.Fatal(err)
	}
	login := func(user, pw string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"username": user, "password": pw})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body)))
		return rec
	}
	if rec := login("root", "lokal-pass-1"); rec.Code != http.StatusOK {
		t.Fatalf("lokaler admin: %d %s", rec.Code, rec.Body)
	}
	if rec := login("root", "falsch"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("lokaler admin, falsches passwort: %d", rec.Code)
	}
	if rec := login("jemand", "pw"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unbekannt bei toter ldap-verbindung: %d %s", rec.Code, rec.Body)
	}
	if rec := login("jemand", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("leeres passwort: %d", rec.Code)
	}
}

func TestRoleMappingMatch(t *testing.T) {
	m := model.RoleMapping{Admin: []string{"Roster-Admins"}, Viewer: []string{"cn=alle,dc=x"}}
	cases := []struct {
		groups []string
		want   model.Role
		ok     bool
	}{
		{[]string{"CN=roster-admins,OU=Gruppen,DC=example,DC=local"}, model.RoleAdmin, true},
		{[]string{"CN=Alle,DC=X", "CN=Roster-Admins,DC=x"}, model.RoleAdmin, true},
		{[]string{"cn=alle,dc=x"}, model.RoleViewer, true},
		{[]string{"CN=Roster-Admins-Alt,DC=x", "roster"}, "", false},
		{nil, "", false},
	}
	for _, c := range cases {
		if got, ok := m.Match(c.groups); got != c.want || ok != c.ok {
			t.Errorf("Match(%v) = %q,%v; want %q,%v", c.groups, got, ok, c.want, c.ok)
		}
	}
}
