package pve

import (
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

func TestEvalBackupsChangeThreshold(t *testing.T) {
	now := time.Now()
	at := now.Add(-2 * time.Hour)
	yes := true
	pct, small := 60.0, 3.0
	guests := []shared.ProxmoxGuest{
		{VMID: 100, Name: "db", Status: "running", BackupAt: &at, BackupTaskStatus: "ok", BackupJob: &yes, BackupChangedPct: &pct},
		{VMID: 101, Name: "web", Status: "running", BackupAt: &at, BackupTaskStatus: "ok", BackupJob: &yes, BackupChangedPct: &small},
	}
	r := DefaultBackupRules()
	if st, _, _ := EvalBackups(r, guests, now); st != "passing" {
		t.Fatalf("ohne Schwelle: %s", st)
	}
	r.MaxChangePct = 30
	st, v, out := EvalBackups(r, guests, now)
	if st != "failing" || v != 1 || !strings.Contains(out, "100 db") || strings.Contains(out, "101") {
		t.Fatalf("mit Schwelle: %s %v %s", st, v, out)
	}
}
