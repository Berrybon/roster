package api

import "testing"

func TestDemoBlocked(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{"POST", "/api/v1/auth/me/password", true},
		{"POST", "/api/v1/auth/2fa/setup", true},
		{"POST", "/api/v1/users", true},
		{"PUT", "/api/v1/users/abc", true},
		{"GET", "/api/v1/users", true},
		{"GET", "/api/v1/enrollment-tokens", true},
		{"POST", "/api/v1/settings/alert-channels/x/test", true},
		{"POST", "/api/v1/devices/abc/remote/start", true},
		{"POST", "/api/v1/devices/abc/write-file", true},
		{"GET", "/api/v1/roles", false},
		{"POST", "/api/v1/auth/login", false},
		{"POST", "/api/v1/auth/api-tokens", false},
		{"POST", "/api/v1/devices/abc/reboot", false},
		{"POST", "/api/v1/scripts", false},
		{"GET", "/api/v1/settings/alert-channels", false},
		{"POST", "/api/v1/agent/checkin", false},
	}
	for _, c := range cases {
		if got := demoBlocked(c.method, c.path); got != c.want {
			t.Errorf("%s %s: got %v, want %v", c.method, c.path, got, c.want)
		}
	}
}
