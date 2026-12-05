package response

import "testing"

func TestValidUserName(t *testing.T) {
	for _, ok := range []string{"alice", "bob.smith", "svc_backup", "user-1", "DOMAIN.user"} {
		if !validUserName(ok) {
			t.Errorf("%q abgelehnt", ok)
		}
	}
	for _, bad := range []string{"", "-L", "--help", "a b", "a'b", "a’; calc; ‘", "a$b", "a;b"} {
		if validUserName(bad) {
			t.Errorf("%q angenommen", bad)
		}
	}
}
