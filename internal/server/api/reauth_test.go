package api

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
)

func TestReauthMethod(t *testing.T) {
	cases := []struct {
		u    model.User
		want string
	}{
		{model.User{AuthSource: model.AuthLocal}, "password"},
		{model.User{AuthSource: model.AuthLDAP}, "password"},
		{model.User{AuthSource: model.AuthOIDC}, ""},
		{model.User{AuthSource: model.AuthOIDC, TOTPEnabled: true}, "totp"},
		{model.User{AuthSource: model.AuthLocal, TOTPEnabled: true}, "totp"},
	}
	for _, c := range cases {
		if got := reauthMethod(&c.u); got != c.want {
			t.Errorf("%+v: %q, erwartet %q", c.u, got, c.want)
		}
	}
}

func TestReauthStoreAndKey(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	if credentialKey(r) != "" {
		t.Fatal("ohne Zugang kein Schlüssel")
	}
	r.Header.Set("Authorization", "Bearer abc")
	k := credentialKey(r)
	if k == "" || k[:6] != "token:" {
		t.Fatalf("Token-Schlüssel: %q", k)
	}
	var rs reauthStore
	if !rs.until(k).IsZero() {
		t.Fatal("anfangs keine Bestätigung")
	}
	rs.set("alt", time.Now().Add(-time.Minute))
	rs.set(k, time.Now().Add(time.Minute))
	if !time.Now().Before(rs.until(k)) {
		t.Fatal("Bestätigung muss gelten")
	}
	if _, ok := rs.m["alt"]; ok {
		t.Fatal("Abgelaufenes muss verworfen werden")
	}
}
