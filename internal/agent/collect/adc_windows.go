//go:build windows

package collect

import (
	"context"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/boonkerz/roster/internal/shared"
)

func isDomainControllerOS() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\ProductOptions`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("ProductType")
	return err == nil && strings.EqualFold(v, "LanmanNt")
}

// winDCScript fragt die DC-Rolle über das AD-Modul ab (PowerShell-3-tauglich).
const winDCScript = `$ErrorActionPreference='Stop'; try { Import-Module ActiveDirectory; $d = Get-ADDomainController -Identity $env:COMPUTERNAME; ` +
	`@{domain=[string]$d.Domain; forest=[string]$d.Forest; site=[string]$d.Site; roles=@($d.OperationMasterRoles | ForEach-Object { [string]$_ }); gc=[bool]$d.IsGlobalCatalog; ro=[bool]$d.IsReadOnly} | ConvertTo-Json -Compress } ` +
	`catch { @{domain=[string](Get-WmiObject Win32_ComputerSystem).Domain; error=[string]$_.Exception.Message} | ConvertTo-Json -Compress }`

func domainControllerOS(ctx context.Context) *shared.DCInfo {
	if !isDomainControllerOS() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, adTimeout)
	defer cancel()
	out, err := psOutput(ctx, winDCScript)
	if err != nil && len(out) == 0 {
		return &shared.DCInfo{Kind: "windows", Error: err.Error()}
	}
	return parseWinDCJSON(out)
}
