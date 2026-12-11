package store_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/secretbox"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

// TestBackupRestore: Sicherung aus SQLite, Wiederherstellung in eine frische Datenbank
// (SQLite oder – mit ROSTER_TEST_POSTGRES_URL – PostgreSQL). Geprüft werden Selbstbezug,
// Zeiten, Wahrheitswerte, Kommazahlen, verschlüsselte Geheimnisse und Ersetzen.
func TestBackupRestore(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	box, _ := secretbox.New(key)
	store.SetSecretBox(box)
	t.Cleanup(func() { store.SetSecretBox(nil) })
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	src, err := store.Open("sqlite://" + filepath.Join(t.TempDir(), "src.db"))
	must(err)
	t.Cleanup(func() { _ = src.Close() })

	login := time.Date(2026, 11, 30, 14, 15, 16, 123000000, time.UTC)
	u := &model.User{ID: "u1", Username: "anna", Email: "anna@example.com", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: "h"}
	must(src.CreateUser(ctx, u))
	must(src.SetUserTOTP(ctx, "u1", "JBSWY3DPEHPK3PXP", true))
	must(src.UpdateLastLogin(ctx, "u1", login))
	must(src.CreateGroup(ctx, &model.Group{ID: "g1", Name: "Eltern"}))
	must(src.CreateGroup(ctx, &model.Group{ID: "g2", Name: "Kind", ParentID: ptr("g1")}))
	must(src.CreateClient(ctx, &model.Client{ID: "c1", Name: "Kunde"}))
	must(src.CreateSite(ctx, &model.Site{ID: "s1", ClientID: "c1", Name: "Standort"}))
	must(src.CreateDevice(ctx, &model.Device{ID: "d1", Hostname: "pc-1"}, "tokhash"))
	must(src.SetDeviceSite(ctx, "d1", ptr("s1")))
	_, err = src.DB().ExecContext(ctx, `INSERT INTO temperatures (device_id, pos, sensor, celsius, high, critical, updated_at) VALUES ('d1', 0, 'cpu', 47.25, 80.5, 95, ?)`, login)
	must(err)
	must(src.SaveAuthConfig(ctx, model.AuthConfig{OIDC: model.OIDCConfig{Enabled: true, ClientSecret: "geheim"}}))
	must(src.SetSetting(ctx, store.SettingTimezone, "Europe/Berlin"))

	var buf bytes.Buffer
	info, err := src.Backup(ctx, &buf, "test")
	must(err)
	if info.Rows < 8 || info.SchemaVersion == 0 {
		t.Fatalf("info: %+v", info)
	}
	if strings.Contains(buf.String(), "JBSWY3DPEHPK3PXP") {
		t.Fatal("sicherung ist nicht komprimiert/enthält Klartext")
	}

	targetURL := storetest.URL(t)
	got, err := store.RestoreBackup(ctx, targetURL, bytes.NewReader(buf.Bytes()), store.RestoreOptions{})
	must(err)
	if got.Rows != info.Rows {
		t.Fatalf("zeilen: gesichert %d, eingespielt %d", info.Rows, got.Rows)
	}
	dst, err := store.Open(targetURL)
	must(err)
	t.Cleanup(func() { _ = dst.Close() })

	ru, err := dst.GetUserByUsername(ctx, "anna")
	must(err)
	if !ru.TOTPEnabled || ru.TOTPSecret != "JBSWY3DPEHPK3PXP" || ru.LastLogin == nil || !ru.LastLogin.Equal(login) || ru.Role != model.RoleAdmin {
		t.Fatalf("benutzer: %+v last=%v", ru, ru.LastLogin)
	}
	var parent string
	must(dst.DB().QueryRowContext(ctx, dst.Rebind(`SELECT parent_id FROM groups WHERE id = ?`), "g2").Scan(&parent))
	if parent != "g1" {
		t.Fatalf("selbstbezug: %q", parent)
	}
	d, err := dst.GetDevice(ctx, "d1")
	must(err)
	if d.SiteID == nil || *d.SiteID != "s1" || d.Revoked {
		t.Fatalf("gerät: %+v", d)
	}
	var c float64
	must(dst.DB().QueryRowContext(ctx, `SELECT celsius FROM temperatures`).Scan(&c))
	if c != 47.25 {
		t.Fatalf("temperatur: %v", c)
	}
	ac, err := dst.GetAuthConfig(ctx)
	must(err)
	if ac.OIDC.ClientSecret != "geheim" {
		t.Fatalf("auth-config: %+v", ac.OIDC)
	}

	// Nicht leer: ohne Replace abgelehnt, mit Replace ersetzt.
	if _, err := store.RestoreBackup(ctx, targetURL, bytes.NewReader(buf.Bytes()), store.RestoreOptions{}); err == nil || !strings.Contains(err.Error(), "enthält schon daten") {
		t.Fatalf("nicht leere ziel-db: %v", err)
	}
	must(dst.CreateUser(ctx, &model.User{ID: "u2", Username: "zusatz", Role: model.RoleViewer, AuthSource: model.AuthLocal}))
	if _, err := store.RestoreBackup(ctx, targetURL, bytes.NewReader(buf.Bytes()), store.RestoreOptions{Replace: true}); err != nil {
		t.Fatalf("ersetzen: %v", err)
	}
	if _, err := dst.GetUserByUsername(ctx, "zusatz"); err == nil {
		t.Fatal("ersetzen hat alte daten behalten")
	}

	// Rückweg: aus der (ggf. Postgres-)Zieldatenbank sichern und in SQLite einspielen.
	buf.Reset()
	_, err = dst.Backup(ctx, &buf, "test")
	must(err)
	back := "sqlite://" + filepath.Join(t.TempDir(), "back.db")
	_, err = store.RestoreBackup(ctx, back, &buf, store.RestoreOptions{})
	must(err)
	bs, err := store.Open(back)
	must(err)
	t.Cleanup(func() { _ = bs.Close() })
	if u, err := bs.GetUserByUsername(ctx, "anna"); err != nil || !u.TOTPEnabled || !u.LastLogin.Equal(login) {
		t.Fatalf("rückweg: %+v %v", u, err)
	}

	// Kein gültiges Format.
	if _, err := store.RestoreBackup(ctx, back, strings.NewReader("kaputt"), store.RestoreOptions{}); err == nil {
		t.Fatal("kaputte datei angenommen")
	}
}

func ptr(s string) *string { return &s }
