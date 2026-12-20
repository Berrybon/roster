package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/shared"
)

// Backup-Zeiten mit fester Zone (wie nach JSON-Decode von „+01:00“) müssen wieder lesbar sein.
func TestProxmoxGuestTimesWithOffset(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open("sqlite://" + filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.CreateDevice(ctx, &model.Device{ID: "d1", Hostname: "pve"}, "h"); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 20, 1, 18, 0, 0, time.FixedZone("", 3600))
	info := &shared.ProxmoxInfo{Version: "8", Guests: []shared.ProxmoxGuest{{VMID: 100, Name: "web01", BackupAt: &at, BackupTaskAt: &at}}}
	if err := s.ReplaceProxmox(ctx, "d1", info); err != nil {
		t.Fatal(err)
	}
	gs, err := s.ProxmoxGuestsFor(ctx, "d1")
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 1 || gs[0].BackupAt == nil || !gs[0].BackupAt.Equal(at) {
		t.Fatalf("got %+v", gs)
	}
}
