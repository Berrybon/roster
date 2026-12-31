//go:build windows

package collect

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os/exec"
	"strings"
)

// uninstallScript sucht das Programm in den Uninstall-Schlüsseln (64/32 Bit, pro Benutzer) per
// exaktem Anzeigenamen (und Version, falls angegeben) und deinstalliert es still:
// MSI-Produkte über msiexec /x, sonst über QuietUninstallString. Hat ein Eintrag keinen
// stillen Befehl, versucht es winget; Store-/MSIX-Apps entfernt es per Remove-AppxPackage.
// Den normalen UninstallString startet es nie – der
// öffnet meist einen Assistenten, der im Dienstkontext unsichtbar hängen bliebe.
const uninstallScript = `$ProgressPreference='SilentlyContinue'
$a = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%ARGS%')) | ConvertFrom-Json
$roots = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall', 'Registry::HKEY_USERS\*\Software\Microsoft\Windows\CurrentVersion\Uninstall', 'Registry::HKEY_USERS\*\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall'
$hits = @(Get-ChildItem $roots -ErrorAction SilentlyContinue | ForEach-Object {
  $p = Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue
  if ($p -and $p.DisplayName -eq $a.name -and (-not $a.version -or "$($p.DisplayVersion)" -eq $a.version)) {
    [pscustomobject]@{ Key = $_.PSChildName; P = $p }
  }
})
if ($hits.Count -eq 0) {
  # Store-/MSIX-App? Anzeigename steht im Manifest, sonst gilt der Paketname.
  $apps = @()
  try {
    $apps = @(Get-AppxPackage -AllUsers -ErrorAction Stop | Where-Object { -not $_.IsFramework } | ForEach-Object {
      $n = $_.Name
      try { $m = [xml](Get-Content -LiteralPath (Join-Path $_.InstallLocation 'AppxManifest.xml') -ErrorAction Stop); $d = [string]$m.Package.Properties.DisplayName; if ($d -and $d -notlike 'ms-resource:*') { $n = $d } } catch {}
      if (($n -eq $a.name -or $_.Name -eq $a.name) -and (-not $a.version -or "$($_.Version)" -eq $a.version)) { $_ }
    })
  } catch {}
  if ($apps.Count -gt 0) {
    $af = 0
    foreach ($x in $apps) {
      Write-Output "Remove-AppxPackage $($x.PackageFullName) -AllUsers"
      try { Remove-AppxPackage -Package $x.PackageFullName -AllUsers -ErrorAction Stop; Write-Output "Entfernt: $($a.name) $($x.Version)" }
      catch { Write-Output "Fehler: $($_.Exception.Message)"; $af = 1 }
    }
    exit $af
  }
  Write-Output "Nicht installiert (kein Eintrag mit dem Namen '$($a.name)')."; exit 3
}
$fail = 0
foreach ($h in $hits) {
  $p = $h.P
  $code = $null
  if ($h.Key -match '^\{[0-9A-Fa-f-]{36}\}$' -and ($p.WindowsInstaller -eq 1 -or "$($p.UninstallString)" -match '(?i)msiexec')) {
    Write-Output "msiexec /x $($h.Key) /qn /norestart"
    $code = (Start-Process msiexec.exe -ArgumentList "/x $($h.Key) /qn /norestart" -Wait -PassThru -WindowStyle Hidden).ExitCode
  } elseif ($p.QuietUninstallString) {
    Write-Output "Starte: $($p.QuietUninstallString)"
    $code = (Start-Process cmd.exe -ArgumentList ('/s /c "' + $p.QuietUninstallString + '"') -Wait -PassThru -WindowStyle Hidden).ExitCode
  } elseif ($a.winget) {
    Write-Output "winget uninstall --name '$($a.name)' --exact --silent"
    & $a.winget uninstall --name $a.name --exact --silent --accept-source-agreements --disable-interactivity 2>&1 | Select-Object -Last 15 | ForEach-Object { Write-Output $_ }
    $code = $LASTEXITCODE
  } else {
    Write-Output "Kein stiller Deinstallationsbefehl hinterlegt und winget nicht verfuegbar: $($a.name) $($p.DisplayVersion)"
    $fail = 4; continue
  }
  switch ($code) {
    0 { Write-Output "Entfernt: $($a.name) $($p.DisplayVersion)" }
    3010 { Write-Output "Entfernt: $($a.name) $($p.DisplayVersion) - Neustart erforderlich" }
    1641 { Write-Output "Entfernt: $($a.name) $($p.DisplayVersion) - Neustart wurde eingeleitet" }
    1605 { Write-Output "War bereits nicht mehr installiert: $($a.name)" }
    default { Write-Output "Fehlgeschlagen (Exit-Code $code): $($a.name) $($p.DisplayVersion)"; $fail = 1 }
  }
}
exit $fail`

// UninstallSoftware deinstalliert ein Programm aus der Softwareliste still.
func UninstallSoftware(ctx context.Context, name, version string) (int, string) {
	if name == "" || len(name) > 300 {
		return 2, "Programmname fehlt oder ist zu lang"
	}
	args, _ := json.Marshal(map[string]string{"name": name, "version": version, "winget": wingetExe()})
	script := strings.Replace(uninstallScript, "%ARGS%", base64.StdEncoding.EncodeToString(args), 1)
	out, err := psOutput(ctx, script)
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), capOutput(string(out))
		}
		return 1, capOutput(string(out) + err.Error())
	}
	return 0, capOutput(string(out))
}
