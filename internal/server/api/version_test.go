package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		latest, cur string
		want        bool
	}{
		{"v0.33.0", "0.32.0", true},
		{"v0.32.1", "0.32.0", true},
		{"v1.0.0", "0.99.9", true},
		{"v0.32.0", "0.32.0", false},
		{"v0.31.9", "0.32.0", false},
		{"v0.32.0", "dev", false},
		{"v0.10.0", "0.9.6", true}, // numerisch, nicht lexikalisch
	} {
		if got := newerVersion(c.latest, c.cur); got != c.want {
			t.Errorf("newerVersion(%q,%q)=%v", c.latest, c.cur, got)
		}
	}
}

func TestReleaseCheckerCaches(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://example/r"}`))
	}))
	defer srv.Close()
	c := newReleaseChecker()
	c.url = srv.URL
	for i := 0; i < 3; i++ {
		if info := c.latest(context.Background()); !info.ok || info.tag != "v9.9.9" {
			t.Fatalf("info: %+v", info)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("github %d× gefragt, erwartet 1×", calls.Load())
	}
}
