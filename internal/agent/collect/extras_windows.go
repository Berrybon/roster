//go:build windows

package collect

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

func osExtras(ctx context.Context) ([]shared.SoftwarePackage, []shared.Printer, []string) {
	return winSoftware(ctx), winPrinters(ctx), winUsers(ctx)
}

// psJSON führt ein PowerShell-Skript aus und parst dessen JSON-Ausgabe.
// ConvertTo-Json liefert bei einem Element ein Objekt, sonst ein Array – beides wird behandelt.
func psJSON[T any](ctx context.Context, script string) []T {
	out, err := psOutput(ctx, script)
	if err != nil {
		return nil
	}
	s := bytes.TrimSpace(out)
	if len(s) == 0 {
		return nil
	}
	var arr []T
	if err := json.Unmarshal(s, &arr); err == nil {
		return arr
	}
	var one T
	if err := json.Unmarshal(s, &one); err == nil {
		return []T{one}
	}
	return nil
}

// winSoftware liest die installierten Programme so, wie Windows sie unter
// „Installierte Apps“ zeigt: Uninstall-Einträge der Maschine (64/32 Bit), die
// pro Benutzer installierten (HKEY_USERS, nur geladene Profile) und Store-/MSIX-
// Apps (z. B. PowerShell 7 aus dem Store). Frameworks, System- und Ressourcen-
// pakete fallen weg. Doppelte Namen fasst der Server zusammen (store.dedupeSoftware).
func winSoftware(ctx context.Context) []shared.SoftwarePackage {
	const script = `$r=New-Object System.Collections.ArrayList; ` +
		`$p=@('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',` +
		`'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',` +
		`'Registry::HKEY_USERS\*\Software\Microsoft\Windows\CurrentVersion\Uninstall\*',` +
		`'Registry::HKEY_USERS\*\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'); ` +
		`Get-ItemProperty $p -ErrorAction SilentlyContinue | Where-Object {$_.DisplayName} | ForEach-Object { ` +
		`[void]$r.Add(@{Name=[string]$_.DisplayName;Version=[string]$_.DisplayVersion;Publisher=[string]$_.Publisher}) }; ` +
		`try { Get-AppxPackage -AllUsers -ErrorAction Stop | Where-Object { -not $_.IsFramework -and -not $_.IsResourcePackage -and ` +
		`[string]$_.SignatureKind -ne 'System' -and -not $_.NonRemovable } | ForEach-Object { ` +
		`$n=$_.Name; try { $m=[xml](Get-Content -LiteralPath (Join-Path $_.InstallLocation 'AppxManifest.xml') -ErrorAction Stop); ` +
		`$d=[string]$m.Package.Properties.DisplayName; if ($d -and $d -notlike 'ms-resource:*') { $n=$d } } catch {}; ` +
		`$pub=[string]$_.Publisher; if ($pub -match 'CN=([^,]+)') { $pub=$matches[1].Trim('"') }; ` +
		`[void]$r.Add(@{Name=$n;Version=[string]$_.Version;Publisher=$pub}) } } catch {}; ` +
		`ConvertTo-Json -InputObject @($r) -Compress`
	type app struct{ Name, Version, Publisher string }
	var out []shared.SoftwarePackage
	for _, a := range psJSON[app](ctx, script) {
		if n := strings.TrimSpace(a.Name); n != "" {
			out = append(out, shared.SoftwarePackage{Name: n, Version: strings.TrimSpace(a.Version), Publisher: strings.TrimSpace(a.Publisher)})
		}
	}
	return out
}

func winPrinters(ctx context.Context) []shared.Printer {
	const script = `Get-CimInstance Win32_Printer | Select-Object Name,` +
		`@{n='Driver';e={$_.DriverName}},@{n='Port';e={$_.PortName}},Default | ConvertTo-Json -Compress`
	type printer struct {
		Name    string
		Driver  string
		Port    string
		Default bool
	}
	var out []shared.Printer
	for _, p := range psJSON[printer](ctx, script) {
		out = append(out, shared.Printer{Name: p.Name, Driver: p.Driver, Port: p.Port, Default: p.Default})
	}
	return out
}

func winUsers(ctx context.Context) []string {
	out, err := psOutput(ctx, "(Get-CimInstance Win32_ComputerSystem).UserName")
	if err != nil {
		return nil
	}
	if u := strings.TrimSpace(string(out)); u != "" {
		return []string{u}
	}
	return nil
}
