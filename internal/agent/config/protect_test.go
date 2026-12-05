package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStripEnrollmentToken(t *testing.T) {
	p := filepath.Join(t.TempDir(), "agent.yaml")
	in := "# Kommentar\r\nserver_url: \"https://x\"\r\nenrollment_token: \"abc\"\r\n  enrollment_token : 'def'\ninterval: \"5m\"\nenrollment_token: last"
	if err := os.WriteFile(p, []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := StripEnrollmentToken(p)
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	got, _ := os.ReadFile(p)
	if want := "# Kommentar\r\nserver_url: \"https://x\"\r\ninterval: \"5m\"\n"; string(got) != want {
		t.Fatalf("%q", got)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
			t.Fatalf("rechte %v", st.Mode().Perm())
		}
	}
	if changed, _ := StripEnrollmentToken(p); changed {
		t.Fatal("zweiter lauf änderte etwas")
	}
	cfg, err := Load(p)
	if err != nil || cfg.ServerURL != "https://x" || cfg.EnrollmentToken != "" {
		t.Fatal(cfg, err)
	}
}
