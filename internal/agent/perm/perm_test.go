package perm

import "testing"

func TestUnsetMeansAllowed(t *testing.T) {
	Set(map[string]bool{Terminal: false, Scripts: true})
	if Allowed(Terminal) {
		t.Fatal("terminal: false muss sperren")
	}
	if !Allowed(Scripts) || !Allowed(Reboot) {
		t.Fatal("true und nicht gesetzt müssen erlauben")
	}
	Deny(Files)
	if got := Disabled(); len(got) != 2 || got[0] != Files || got[1] != Terminal {
		t.Fatalf("Disabled = %v", got)
	}
	if ForCommand("run_flow") != Scripts || ForCommand("list_services") != "" {
		t.Fatal("ForCommand-Zuordnung falsch")
	}
	Set(nil)
	if !Allowed(Terminal) {
		t.Fatal("nach Set(nil) alles erlaubt")
	}
}
