package api

import "testing"

func TestNormalizeFallback(t *testing.T) {
	addr := map[string]string{
		"10.0.0.5":                     "10.0.0.5",
		"10.0.0.5:8443":                "10.0.0.5:8443",
		"https://backup.example.com":   "backup.example.com",
		"https://b.example.com:9443/x": "b.example.com:9443",
		"fd00::1":                      "[fd00::1]",
		"[fd00::1]:443":                "[fd00::1]:443",
	}
	for in, want := range addr {
		if got, ok := normalizeFallbackAddr(in); !ok || got != want {
			t.Errorf("addr %q: %q %v, want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"ftp://x", "a b", "host:99999", "-x.", "https://"} {
		if _, ok := normalizeFallbackAddr(bad); ok {
			t.Errorf("addr %q sollte ungültig sein", bad)
		}
	}
	dns := map[string]string{"1.1.1.1": "1.1.1.1:53", "9.9.9.9:5353": "9.9.9.9:5353", "2606:4700::1111": "[2606:4700::1111]:53"}
	for in, want := range dns {
		if got, ok := normalizeDNSServer(in); !ok || got != want {
			t.Errorf("dns %q: %q %v, want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"dns.google", "1.1.1.1:0"} {
		if _, ok := normalizeDNSServer(bad); ok {
			t.Errorf("dns %q sollte ungültig sein", bad)
		}
	}
	if _, err := cleanList([]string{"1.1.1.1", " 1.1.1.1 ", ""}, normalizeDNSServer); err != "" {
		t.Fatal(err)
	}
}
