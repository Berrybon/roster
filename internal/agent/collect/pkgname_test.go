package collect

import "testing"

func TestValidPackageName(t *testing.T) {
	for _, ok := range []string{"openssl", "libc6:amd64", "g++", "Mozilla.Firefox", "python3.12", "busybox-1.36.0-r9", "@scope/x", "1:2.3~rc1"} {
		if !ValidPackageName(ok) {
			t.Errorf("%q abgelehnt", ok)
		}
	}
	for _, bad := range []string{"", "-o", "--config=/tmp/x", "a b", "a;id", "$(id)", "a`id`", "a|b", "a\nb", "x'y"} {
		if ValidPackageName(bad) {
			t.Errorf("%q angenommen", bad)
		}
	}
}
