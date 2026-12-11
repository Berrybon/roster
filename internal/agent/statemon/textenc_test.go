package statemon

import (
	"testing"
	"time"
)

func TestDecodeCodepage(t *testing.T) {
	raw := []byte("PC\\Dom\x84nen-Admins") // CP850: 0x84 = ä
	if got := decodeCodepage(raw, 850); got != "PC\\Domänen-Admins" {
		t.Fatalf("cp850: %q", got)
	}
	if got := decodeCodepage([]byte("schon UTF-8: ä"), 850); got != "schon UTF-8: ä" {
		t.Fatalf("utf8: %q", got)
	}
}

// Ein alter Vergleichsstand mit rohen bzw. ersetzten Umlauten darf keine Änderung melden.
func TestDiffIgnoresMangledUmlauts(t *testing.T) {
	now := time.Now()
	cur := Snapshot{"admins": {"PC\\Administrator", "PC\\Domänen-Admins"}}
	for _, old := range []string{"PC\\Dom�nen-Admins", "PC\\Dom\x84nen-Admins"} {
		prev := Snapshot{"admins": {"PC\\Administrator", old}}
		if ev := Diff(prev, cur, now); len(ev) != 0 {
			t.Fatalf("%q: Fehlalarm %+v", old, ev)
		}
	}
	prev := Snapshot{"admins": {"PC\\Administrator"}}
	if ev := Diff(prev, cur, now); len(ev) != 1 || ev[0].Detail != "+ PC\\Domänen-Admins" {
		t.Fatalf("echte Änderung: %+v", ev)
	}
}
