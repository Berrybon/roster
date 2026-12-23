package api

import (
	"testing"

	"github.com/boonkerz/roster/internal/shared"
)

func TestProcessAllowed(t *testing.T) {
	allow := []string{`C:\Scripts\Check.ps1`, "  "}
	ev := func(kind, detail string) shared.AuthEvent { return shared.AuthEvent{Kind: kind, Detail: detail} }
	cases := []struct {
		e    shared.AuthEvent
		want bool
	}{
		{ev("suspicious_process", `verdächtige Argumente (bypass): C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe -ep bypass -file c:\scripts\check.ps1`), true},
		{ev("powershell_suspicious", `iex: C:\scripts\CHECK.ps1`), true},
		{ev("suspicious_process", `verdächtige Argumente (-enc): powershell.exe -enc SQBFAFgA`), false},
		{ev("failed_login", `C:\Scripts\Check.ps1`), false}, // andere Arten nie
	}
	for _, c := range cases {
		if got := processAllowed(c.e, allow); got != c.want {
			t.Errorf("%s %q: got %v, want %v", c.e.Kind, c.e.Detail, got, c.want)
		}
	}
}
