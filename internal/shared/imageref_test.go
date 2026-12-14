package shared

import "testing"

func TestImageRefMatches(t *testing.T) {
	cases := []struct {
		ref, repo, tag string
		want           bool
	}{
		{"postgres:18", "postgres", "18", true},
		{"docker.io/library/postgres:18", "postgres", "18", true},
		{"docker.io/apache/tika:latest", "apache/tika", "latest", true},
		{"docker.io/apache/tika", "apache/tika", "latest", true},
		{"apache/tika", "apache/tika", "latest", true},
		{"index.docker.io/valkey/valkey:9-alpine", "valkey/valkey", "9-alpine", true},
		{"ghcr.io/paperless-ngx/paperless-ngx:latest", "ghcr.io/paperless-ngx/paperless-ngx", "latest", true},
		{"postgres:18@sha256:abc", "postgres", "18", true},
		{"registry:5000/team/app", "registry:5000/team/app", "latest", true},
		{"postgres:17", "postgres", "18", false},
		{"ghcr.io/postgres:18", "postgres", "18", false},
		{"postgres", "<none>", "<none>", false},
	}
	for _, c := range cases {
		if got := ImageRefMatches(c.ref, c.repo, c.tag); got != c.want {
			t.Errorf("ImageRefMatches(%q, %q, %q) = %v, want %v", c.ref, c.repo, c.tag, got, c.want)
		}
	}
}
