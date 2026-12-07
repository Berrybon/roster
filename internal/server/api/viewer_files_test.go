package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

func TestFileCapHubResolveAndScope(t *testing.T) {
	h := &fileCapHub{caps: map[string]fileCap{}}
	h.add("tok-a", "dev-1")

	// Gültiges Token → Gerät.
	if dev, ok := h.resolve("tok-a"); !ok || dev != "dev-1" {
		t.Fatalf("resolve(tok-a) = %q,%v; want dev-1,true", dev, ok)
	}
	// Unbekanntes/leeres Token → abgelehnt.
	if _, ok := h.resolve("tok-x"); ok {
		t.Error("unbekanntes Token wurde akzeptiert")
	}
	if _, ok := h.resolve(""); ok {
		t.Error("leeres Token wurde akzeptiert")
	}
}

func TestFileCapHubExpiry(t *testing.T) {
	h := &fileCapHub{caps: map[string]fileCap{}}
	// Bereits abgelaufen.
	h.caps["old"] = fileCap{deviceID: "dev-1", expiry: time.Now().Add(-time.Second)}
	if _, ok := h.resolve("old"); ok {
		t.Error("abgelaufenes Token wurde akzeptiert")
	}
	// Gültig: resolve verlängert die Frist (sliding).
	h.caps["live"] = fileCap{deviceID: "dev-2", expiry: time.Now().Add(time.Second)}
	if _, ok := h.resolve("live"); !ok {
		t.Fatal("gültiges Token abgelehnt")
	}
	if got := h.caps["live"].expiry; time.Until(got) < 10*time.Minute {
		t.Errorf("resolve hat die Frist nicht verlängert: %v", got)
	}
}

// TestViewerFileTokenBoundToCredential (#4): das Datei-Token gilt nur, solange der
// ausstellende Zugang gilt und der Nutzer Admin ist; Aktionen landen im Audit-Log.
func TestViewerFileTokenBoundToCredential(t *testing.T) {
	st, err := store.Open(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	admin := &model.User{ID: store.NewID(), Username: "ada", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: "x"}
	if err := st.CreateUser(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateDevice(ctx, &model.Device{ID: "dev-1", Hostname: "h"}, auth.HashToken("a")); err != nil {
		t.Fatal(err)
	}
	sess := auth.GenerateToken()
	if err := st.CreateSession(ctx, auth.HashToken(sess), admin.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil)), term: newTermHub(),
		fileCaps: &fileCapHub{caps: map[string]fileCap{}}}
	s.fileCaps.put("vt", fileCap{deviceID: "dev-1", user: "ada", userID: admin.ID, credKind: "session", credHash: auth.HashToken(sess)})

	browse := func() int {
		r := httptest.NewRequest("POST", "/api/v1/devices/dev-1/viewer-files/browse", strings.NewReader(`{"path":"/etc"}`))
		r.Header.Set("Authorization", "Bearer vt")
		rc := chi.NewRouteContext()
		rc.URLParams.Add("id", "dev-1")
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
		rec := httptest.NewRecorder()
		s.handleViewerBrowse(rec, r)
		return rec.Code
	}
	if code := browse(); code != http.StatusCreated {
		t.Fatalf("gültig: %d", code)
	}
	items, _ := st.ListAudit(ctx, 10)
	if len(items) != 1 || items[0].Username != "ada" || items[0].Action != "Dateien aufgelistet (Viewer): /etc" {
		t.Fatalf("audit: %+v", items)
	}

	// Herabgestuft → Token tot (und bleibt es).
	if err := st.UpdateUserRole(ctx, admin.ID, model.RoleTech, ""); err != nil {
		t.Fatal(err)
	}
	if code := browse(); code != http.StatusUnauthorized {
		t.Fatalf("nach herabstufen: %d", code)
	}
	_ = st.UpdateUserRole(ctx, admin.ID, model.RoleAdmin, "")
	if code := browse(); code != http.StatusUnauthorized {
		t.Fatalf("widerrufenes token wieder gültig: %d", code)
	}

	// Abmelden beendet das Token.
	s.fileCaps.put("vt", fileCap{deviceID: "dev-1", user: "ada", userID: admin.ID, credKind: "session", credHash: auth.HashToken(sess)})
	if code := browse(); code != http.StatusCreated {
		t.Fatalf("neu ausgestellt: %d", code)
	}
	_ = st.DeleteSession(ctx, auth.HashToken(sess))
	if code := browse(); code != http.StatusUnauthorized {
		t.Fatalf("nach abmelden: %d", code)
	}

	// Feste Obergrenze trotz gleitender Frist.
	h := &fileCapHub{caps: map[string]fileCap{}}
	h.caps["alt"] = fileCap{deviceID: "d", created: time.Now().Add(-fileCapMaxAge - time.Minute), expiry: time.Now().Add(time.Minute)}
	if _, ok := h.resolve("alt"); ok {
		t.Fatal("token über der höchstdauer akzeptiert")
	}
}
