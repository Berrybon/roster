package remote

import "testing"

func TestCADDetector(t *testing.T) {
	var c cadDetector
	seq := []struct {
		down bool
		ks   uint32
		want bool
	}{
		{true, 0xffff, false}, // Entf allein
		{false, 0xffff, false},
		{true, 0xffe3, false}, // Strg
		{true, 0xffff, false}, // Strg+Entf
		{false, 0xffff, false},
		{true, 0xffe9, false},  // Alt
		{true, 0xffff, true},   // Strg+Alt+Entf → SAS
		{false, 0xffff, false}, // Loslassen keine zweite SAS
		{false, 0xffe9, false},
		{true, 0xffff, false}, // nur noch Strg
		{false, 0xffff, false},
		{false, 0xffe3, false},
		{false, 0xffe3, false}, // doppeltes Loslassen bleibt bei 0
		{true, 0xffea, false},  // AltGr/Alt R + Strg R + KP_Delete
		{true, 0xffe4, false},
		{true, 0xff9f, true},
	}
	for i, s := range seq {
		if got := c.key(s.down, s.ks); got != s.want {
			t.Fatalf("Schritt %d: got %v want %v", i, got, s.want)
		}
	}
}
