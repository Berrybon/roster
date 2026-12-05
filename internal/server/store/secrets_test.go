package store_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/secretbox"
	"github.com/boonkerz/roster/internal/server/store"
)

// TestSecretsEncrypted (#8): Altbestand im Klartext wird beim Start verschlüsselt, alle
// Lesewege liefern weiter den Klartext, und ein falscher Schlüssel stoppt den Start.
func TestSecretsEncrypted(t *testing.T) {
	t.Cleanup(func() { store.SetSecretBox(nil) })
	dbPath := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()

	// Altbestand ohne Schlüssel (wie vor dem Update).
	store.SetSecretBox(nil)
	u := &model.User{ID: store.NewID(), Username: "ada", Role: model.RoleAdmin, AuthSource: model.AuthLocal, PasswordHash: "x"}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.CreateUser(ctx, u))
	must(st.SetUserTOTP(ctx, u.ID, "JBSWY3DPEHPK3PXP", true))
	must(st.CreateDevice(ctx, &model.Device{ID: "d1", Hostname: "h"}, auth.HashToken("x")))
	must(st.SaveBitLockerKey(ctx, "d1", "C:", "rid", "111111-222222", time.Now()))
	must(st.CreateProxmoxHost(ctx, &model.ProxmoxHost{ID: "p1", Name: "pve", BaseURL: "https://pve", TokenID: "root@pam!r", TokenSecret: "uuid-geheim"}))
	must(st.SaveAlertChannel(ctx, model.AlertChannel{ID: "c1", Type: "email", Name: "m", Config: map[string]string{"host": "smtp", "pass": "smtp-geheim"}}))

	key := make([]byte, 32)
	key[0] = 7
	b, _ := secretbox.New(key)
	store.SetSecretBox(b)
	n, err := st.EncryptExistingSecrets(ctx)
	if err != nil || n != 4 {
		t.Fatalf("verschlüsselt: %d %v", n, err)
	}
	if n, _ := st.EncryptExistingSecrets(ctx); n != 0 {
		t.Fatalf("zweiter lauf: %d", n)
	}

	// Lesewege liefern Klartext.
	got, err := st.GetUserByID(ctx, u.ID)
	if err != nil || got.TOTPSecret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("totp: %q %v", got.TOTPSecret, err)
	}
	if k, _ := st.BitLockerKey(ctx, "d1", "C:"); k != "111111-222222" {
		t.Fatalf("bitlocker: %q", k)
	}
	if h, _ := st.GetProxmoxHost(ctx, "p1"); h.TokenSecret != "uuid-geheim" {
		t.Fatalf("proxmox: %q", h.TokenSecret)
	}
	if ch, _ := st.AlertChannel(ctx, "c1"); ch.Config["pass"] != "smtp-geheim" {
		t.Fatalf("kanal: %v", ch.Config)
	}
	// Neue Werte werden direkt verschlüsselt gespeichert.
	must(st.SetUserTOTP(ctx, u.ID, "NEUESSECRET", true))

	// In der Datei steht kein Geheimnis mehr im Klartext.
	_ = st.Close()
	raw := readFile(t, dbPath)
	for _, secret := range []string{"JBSWY3DPEHPK3PXP", "NEUESSECRET", "111111-222222", "uuid-geheim", "smtp-geheim"} {
		if strings.Contains(raw, secret) {
			t.Errorf("%s steht im Klartext in der Datenbank", secret)
		}
	}

	// Falscher Schlüssel: Start verweigert.
	st2, err := store.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st2.Close() })
	wrong, _ := secretbox.New(make([]byte, 32))
	store.SetSecretBox(wrong)
	if _, err := st2.EncryptExistingSecrets(ctx); err == nil {
		t.Fatal("falscher schlüssel akzeptiert")
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	var all []byte
	for _, suffix := range []string{"", "-wal"} {
		b, _ := os.ReadFile(p + suffix)
		all = append(all, b...)
	}
	return string(all)
}
