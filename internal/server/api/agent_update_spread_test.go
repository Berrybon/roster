package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/config"
)

func TestOfferedAgentVersion(t *testing.T) {
	start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	s := &Server{version: "1.1.0", startedAt: start, cfg: config.Config{AgentUpdateSpread: 30 * time.Minute}}

	// Vor dem Slot: eigene Version, danach: neue Version.
	id := "dev-a"
	slot := updateSlot(id, 30*time.Minute)
	if got := s.offeredAgentVersion(id, "1.0.0", start.Add(slot-time.Second)); slot > time.Second && got != "1.0.0" {
		t.Errorf("vor dem Slot: %q", got)
	}
	if got := s.offeredAgentVersion(id, "1.0.0", start.Add(slot)); got != "1.1.0" {
		t.Errorf("ab dem Slot: %q", got)
	}
	// Nach Ablauf des Zeitraums bekommen alle die neue Version.
	for i := 0; i < 50; i++ {
		if got := s.offeredAgentVersion(fmt.Sprint("d", i), "1.0.0", start.Add(30*time.Minute)); got != "1.1.0" {
			t.Fatalf("nach Zeitraum: %q", got)
		}
	}
	// Unbekannte Version und abgeschaltete Staffelung: sofort.
	if got := s.offeredAgentVersion(id, "", start); got != "1.1.0" {
		t.Errorf("leere Version: %q", got)
	}
	s.cfg.AgentUpdateSpread = 0
	if got := s.offeredAgentVersion(id, "1.0.0", start); got != "1.1.0" {
		t.Errorf("spread=0: %q", got)
	}
	// Verteilung: zum Start ist nur ein kleiner Teil dran.
	s.cfg.AgentUpdateSpread = 30 * time.Minute
	early := 0
	for i := 0; i < 1000; i++ {
		if s.offeredAgentVersion(fmt.Sprint("dev-", i), "1.0.0", start.Add(3*time.Minute)) == "1.1.0" {
			early++
		}
	}
	if early < 50 || early > 150 {
		t.Errorf("nach 3 von 30 Minuten sollten ~10%% dran sein, sind %d/1000", early)
	}
}
