//go:build !linux && !windows && !darwin

package collect

import "context"

// Auf FreeBSD/OPNsense u. a.: nur die DNS-Server aus resolv.conf.
func collectHWReport(_ context.Context) *hwReport {
	return &hwReport{DNS: resolvConfDNS()}
}
