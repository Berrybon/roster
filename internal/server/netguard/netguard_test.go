package netguard

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestInternalAndAllow(t *testing.T) {
	for ip, want := range map[string]bool{
		"10.1.2.3": true, "192.168.0.1": true, "127.0.0.1": true, "169.254.169.254": true,
		"100.64.1.1": true, "::1": true, "fd00::1": true, "::ffff:10.0.0.1": true,
		"8.8.8.8": false, "2001:4860:4860::8888": false,
	} {
		if got := Internal(netip.MustParseAddr(ip)); got != want {
			t.Errorf("Internal(%s) = %v", ip, got)
		}
	}
	if !AlwaysBlocked(netip.MustParseAddr("169.254.169.254")) || AlwaysBlocked(netip.MustParseAddr("10.0.0.1")) {
		t.Error("AlwaysBlocked")
	}
	allow, err := ParseList([]string{"192.168.10.0/24", "10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := CheckHost(ctx, "192.168.10.7", allow); err != nil {
		t.Error(err)
	}
	if err := CheckHost(ctx, "192.168.11.7", allow); !errors.Is(err, ErrInternal) {
		t.Error("nicht freigegebenes internes ziel akzeptiert")
	}
	if err := CheckHost(ctx, "8.8.8.8", nil); err != nil {
		t.Error(err)
	}
	if _, err := ParseList([]string{"kaputt"}); err == nil {
		t.Error("ungültiger eintrag akzeptiert")
	}
}
