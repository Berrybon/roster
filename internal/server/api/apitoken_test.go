package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// TestRequireUserAcceptsBearerAPIToken prüft, dass requireUser neben dem Session-
// Cookie auch ein gültiges User-API-Token akzeptiert und ungültige/fehlende Tokens
// mit 401 abweist – die Grundlage für den Zugriff der nativen App.
func TestRequireUserAcceptsBearerAPIToken(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("store öffnen: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	ctx := context.Background()
	u := &model.User{ID: store.NewID(), Username: "dave", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: "x"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	plain := auth.GenerateToken()
	if err := st.CreateUserAPIToken(ctx, &model.UserAPIToken{ID: store.NewID(), UserID: u.ID, Label: "app"}, auth.HashToken(plain)); err != nil {
		t.Fatalf("CreateUserAPIToken: %v", err)
	}

	s := &Server{store: st, cfg: config.Config{}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	var gotUser string
	h := s.requireUser(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if uu := userFrom(r.Context()); uu != nil {
			gotUser = uu.Username
		}
		w.WriteHeader(http.StatusOK)
	}))

	// Gültiges Bearer-Token → 200 + Benutzer im Kontext.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	req.Header.Set("Authorization", "Bearer "+plain)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotUser != "dave" {
		t.Fatalf("gültiges Token: code=%d user=%q", rec.Code, gotUser)
	}

	// Ungültiges Token → 401.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	req.Header.Set("Authorization", "Bearer nichtgueltig")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("ungültiges Token: code=%d, erwartet 401", rec.Code)
	}

	// Ohne jegliche Anmeldung → 401.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("ohne Auth: code=%d, erwartet 401", rec.Code)
	}
}

// TestAPITokenCreateAndRevoke: Token nur mit frischer Session oder Passwort, immer mit
// Ablauf; Passwortänderung beendet andere Sessions und alle Tokens.
func TestAPITokenCreateAndRevoke(t *testing.T) {
	st, err := store.Open("sqlite://" + filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	hash, _ := auth.HashPassword("geheim123")
	u := &model.User{ID: store.NewID(), Username: "erin", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: hash}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		limiter: newAttemptLimiter(10, time.Minute, time.Minute), pwSem: make(chan struct{}, 1)}
	call := func(h http.HandlerFunc, body, cookie, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/x", strings.NewReader(body))
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		}
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		s.requireUser(h).ServeHTTP(rec, r)
		return rec
	}

	sess := auth.GenerateToken()
	if err := st.CreateSession(ctx, auth.HashToken(sess), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	rec := call(s.handleCreateAPIToken, `{"label":"app"}`, sess, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("frische Session: %d %s", rec.Code, rec.Body)
	}
	var tok model.UserAPIToken
	_ = json.Unmarshal(rec.Body.Bytes(), &tok)
	if tok.ExpiresAt == nil || time.Until(*tok.ExpiresAt) < 89*24*time.Hour || time.Until(*tok.ExpiresAt) > 91*24*time.Hour {
		t.Fatalf("ablauf: %v", tok.ExpiresAt)
	}
	// Mit dem Token allein kein weiteres Token – nur mit Passwort.
	if rec := call(s.handleCreateAPIToken, `{"label":"x"}`, "", tok.Token); rec.Code != http.StatusForbidden {
		t.Fatalf("token ohne passwort: %d", rec.Code)
	}
	if rec := call(s.handleCreateAPIToken, `{"label":"x","password":"falsch"}`, "", tok.Token); rec.Code != http.StatusForbidden {
		t.Fatalf("falsches passwort: %d", rec.Code)
	}
	if rec := call(s.handleCreateAPIToken, `{"label":"x","password":"geheim123","expires_in_hours":999999}`, "", tok.Token); rec.Code != http.StatusCreated {
		t.Fatalf("mit passwort: %d", rec.Code)
	} else {
		var t2 model.UserAPIToken
		_ = json.Unmarshal(rec.Body.Bytes(), &t2)
		if time.Until(*t2.ExpiresAt) > 366*24*time.Hour {
			t.Fatal("ablauf nicht gedeckelt")
		}
	}

	// Zweite Session (anderes Gerät), dann Passwortwechsel über die erste.
	other := auth.GenerateToken()
	_ = st.CreateSession(ctx, auth.HashToken(other), u.ID, time.Now().Add(time.Hour))
	if rec := call(s.handleChangePassword, `{"current_password":"geheim123","new_password":"neuesgeheim"}`, sess, ""); rec.Code != http.StatusOK {
		t.Fatalf("passwortwechsel: %d %s", rec.Code, rec.Body)
	}
	if _, err := st.UserBySession(ctx, auth.HashToken(sess)); err != nil {
		t.Fatal("eigene session beendet:", err)
	}
	if _, err := st.UserBySession(ctx, auth.HashToken(other)); err == nil {
		t.Fatal("andere session lebt noch")
	}
	if _, err := st.UserByAPIToken(ctx, auth.HashToken(tok.Token)); err == nil {
		t.Fatal("api-token lebt noch")
	}
}
