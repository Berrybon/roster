//go:build linux || freebsd

package collect

import (
	"context"
	"os/exec"

	"github.com/boonkerz/roster/internal/shared"
)

func isDomainControllerOS() bool { return sambaIsADDC(sambaConf()) }

func domainControllerOS(ctx context.Context) *shared.DCInfo {
	if !isDomainControllerOS() {
		return nil
	}
	dc := &shared.DCInfo{Kind: "samba"}
	if _, err := exec.LookPath("samba-tool"); err != nil {
		dc.Error = "samba-tool nicht gefunden"
		return dc
	}
	ctx, cancel := context.WithTimeout(ctx, adTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "samba-tool", "domain", "info", "127.0.0.1").Output()
	if err != nil {
		dc.Error = "samba-tool domain info: " + err.Error()
		return dc
	}
	netbios := parseSambaDomainInfo(string(out), dc)
	if out, err := exec.CommandContext(ctx, "samba-tool", "fsmo", "show").Output(); err == nil {
		dc.Roles = parseSambaFSMO(string(out), netbios)
	}
	dc.GlobalCatalog = true // Samba-DCs sind immer globale Kataloge
	return dc
}
