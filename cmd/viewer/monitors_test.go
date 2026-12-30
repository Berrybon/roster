package main

import "testing"

func TestMonitors(t *testing.T) {
	m, cur, ok := parseMonitors(`Roster {"monitors":[{"w":1920,"h":1080,"primary":true},{"w":2560,"h":1440}],"current":1}`)
	if !ok || len(m) != 2 || cur != 1 || !m[0].Primary {
		t.Fatalf("parse: %v %d %v", m, cur, ok)
	}
	if _, _, ok := parseMonitors("Roster"); ok {
		t.Fatal("alter Agent sollte ok=false liefern")
	}
	seq := []int{}
	c := 1
	for i := 0; i < 4; i++ {
		c, _ = nextMonitor(m, c)
		seq = append(seq, c)
	}
	if seq[0] != 2 || seq[1] != 0 || seq[2] != 1 || seq[3] != 2 {
		t.Fatalf("reihenfolge: %v", seq)
	}
	wl := []monInfo{{Primary: true}, {}}
	if n, _ := nextMonitor(wl, 2); n != 1 {
		t.Fatalf("wayland ohne „alle“: %d", n)
	}
	if monitorLabel(m, 0) != "Monitor: alle" || monitorLabel(m, 2) != "Monitor: 2/2" {
		t.Fatal("label")
	}
}
