package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// wingetInstallScript installiert winget (App Installer) auf Windows-Geräten, die es nicht
// mitbringen – vor allem Windows Server 2019/2022. Fest im Server hinterlegt, damit
// „winget installieren“ ohne eigenes Skript geht. Die erste Zeile ist das Präfix, an dem
// der Agent eigene Skripte erkennt (kein Fund „Verdächtiges PowerShell-Skript“).
const wingetInstallScript = `$ProgressPreference='SilentlyContinue'
$ErrorActionPreference = 'Stop'
$build = [Environment]::OSVersion.Version.Build
if ($build -lt 17763) {
  Write-Output "winget braucht Windows 10 1809 / Windows Server 2019 oder neuer (Build 17763) - dieses System hat Build $build."
  exit 2
}
function Find-Winget {
  Get-ChildItem "$env:ProgramFiles\WindowsApps\Microsoft.DesktopAppInstaller_*_x64__8wekyb3d8bbwe\winget.exe" -ErrorAction SilentlyContinue |
    Sort-Object FullName | Select-Object -Last 1
}
# Windows Server legt keinen App-Ausfuehrungsalias an: "winget" ist in der Konsole unbekannt,
# obwohl winget.exe installiert ist (Discussion #36). Wie winget-install den Paketordner in den
# System-PATH eintragen und veraltete Eintraege frueherer App-Installer-Versionen entfernen.
function Set-WingetPath($exe) {
  $pt = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\ProductOptions' -ErrorAction SilentlyContinue).ProductType
  if ($pt -eq 'WinNT') { return }
  $dir = Split-Path $exe
  $old = [Environment]::GetEnvironmentVariable('Path', 'Machine')
  $parts = @($old -split ';' | Where-Object { $_ -and $_ -notlike '*\WindowsApps\Microsoft.DesktopAppInstaller_*' })
  $new = (@($parts) + $dir) -join ';'
  # Den Paketordner duerfen Administratoren sonst nicht ausfuehren ("Zugriff verweigert" beim
  # Aufruf von winget in der Konsole). Wie winget-install den Besitz an die Administratoren
  # geben (takeown /A, ohne /R: dessen /D-Antwort ist sprachabhaengig) und Lesen/Ausfuehren
  # fuer S-1-5-32-544 vererben (SID, sprachunabhaengig).
  & takeown.exe /F $dir /A 2>&1 | Out-Null
  & icacls.exe $dir /grant '*S-1-5-32-544:(OI)(CI)RX' /T /C /Q 2>&1 | Out-Null
  if ($new -ne $old) {
    try {
      [Environment]::SetEnvironmentVariable('Path', $new, 'Machine')
      Write-Output "winget in den System-PATH eingetragen: $dir (neue Konsole oeffnen)"
    } catch { Write-Output "System-PATH nicht geaendert: $($_.Exception.Message)" }
  }
}
$w = Find-Winget
if ($w) { Write-Output "winget ist bereits installiert: $($w.FullName)"; Set-WingetPath $w.FullName; exit 0 }
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$primaryErr = $null
try {
  if (-not (Get-PackageProvider -ListAvailable -Name NuGet -ErrorAction SilentlyContinue)) {
    Write-Output "Installiere NuGet-Paketanbieter ..."
    Install-PackageProvider -Name NuGet -MinimumVersion 2.8.5.201 -Force | Out-Null
  }
  Write-Output "Installiere PowerShell-Modul Microsoft.WinGet.Client ..."
  Install-Module Microsoft.WinGet.Client -Force -Scope AllUsers -Repository PSGallery -AllowClobber
  Import-Module Microsoft.WinGet.Client
  Write-Output "Installiere winget (App Installer) fuer alle Benutzer ..."
  Repair-WinGetPackageManager -AllUsers -Latest -Force | Out-Null
} catch {
  $primaryErr = $_.Exception.Message
  if (-not $primaryErr) { $primaryErr = ($_ | Out-String).Trim() }
}
function Test-RebootPending {
  (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending') -or
  (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired')
}
# Rueckfall (v. a. Windows Server 2019, dort meldet Repair-WinGetPackageManager "The App Installer
# is not registered"): App Installer samt Abhaengigkeiten und Lizenz direkt aus dem offiziellen
# Release von microsoft/winget-cli fuer alle Benutzer bereitstellen (Discussion #36).
if (-not (Find-Winget)) {
  if ($primaryErr) { Write-Output "Repair-WinGetPackageManager fehlgeschlagen: $primaryErr" }
  Write-Output "Rueckfall: stelle App Installer aus dem winget-cli-Release bereit ..."
  try {
    $tmp = Join-Path $env:TEMP ("roster-winget-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $rel = Invoke-RestMethod -UseBasicParsing -Uri 'https://api.github.com/repos/microsoft/winget-cli/releases/latest' -Headers @{ 'User-Agent' = 'roster-agent' }
    function Get-Asset($pattern) {
      $a = $rel.assets | Where-Object { $_.name -like $pattern } | Select-Object -First 1
      if (-not $a) { throw "Release $($rel.tag_name): Datei $pattern fehlt" }
      $dst = Join-Path $tmp $a.name
      Invoke-WebRequest -UseBasicParsing -Uri $a.browser_download_url -OutFile $dst
      $dst
    }
    Write-Output "Lade winget $($rel.tag_name) ..."
    $bundle = Get-Asset 'Microsoft.DesktopAppInstaller_8wekyb3d8bbwe.msixbundle'
    $lic = Get-Asset '*License1.xml'
    $depZip = Get-Asset 'DesktopAppInstaller_Dependencies.zip'
    Expand-Archive -Path $depZip -DestinationPath (Join-Path $tmp 'deps') -Force
    $deps = @(Get-ChildItem (Join-Path $tmp 'deps') -Recurse -Include *.appx, *.msix | Where-Object { $_.FullName -match '\\x64\\' } | ForEach-Object { $_.FullName })
    # winget.exe braucht im Dienstkontext die Visual-C++-Laufzeit, die Windows Server nicht mitbringt.
    $vc = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\VisualStudio\14.0\VC\Runtimes\x64' -ErrorAction SilentlyContinue
    if (-not $vc -or $vc.Installed -ne 1) {
      Write-Output "Installiere Visual C++ Redistributable (x64) ..."
      $vcExe = Join-Path $tmp 'vc_redist.x64.exe'
      Invoke-WebRequest -UseBasicParsing -Uri 'https://aka.ms/vs/17/release/vc_redist.x64.exe' -OutFile $vcExe
      Start-Process -FilePath $vcExe -ArgumentList '/install', '/quiet', '/norestart' -Wait
    }
    Write-Output "Stelle App Installer fuer alle Benutzer bereit ($($deps.Count) Abhaengigkeiten) ..."
    Add-AppxProvisionedPackage -Online -PackagePath $bundle -DependencyPackagePath $deps -LicensePath $lic | Out-Null
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
  } catch {
    Write-Output "Fehler: $($_.Exception.Message)"
    if (Test-RebootPending) { Write-Output "Auf dem System steht ein Neustart aus - App-Pakete lassen sich dann oft nicht bereitstellen. Bitte neu starten und den Task erneut ausfuehren." }
    exit 1
  }
}
$w = Find-Winget
if (-not $w) {
  Write-Output "Installation abgeschlossen, winget.exe aber nicht gefunden."
  if (Test-RebootPending) { Write-Output "Auf dem System steht ein Neustart aus - bitte neu starten und den Task erneut ausfuehren." }
  exit 1
}
Write-Output "winget installiert: $($w.FullName)"
& $w.FullName --version
Set-WingetPath $w.FullName
exit 0
`

func wingetPayload() map[string]any {
	return map[string]any{"shell": "powershell", "script": wingetInstallScript, "platforms": []string{"windows"}}
}

// handleInstallWinget reiht die winget-Installation für ein Gerät ein.
func (s *Server) handleInstallWinget(w http.ResponseWriter, r *http.Request) {
	id, err := s.queueCommand(r.Context(), chi.URLParam(r, "id"), "run_script", "winget installieren", wingetPayload())
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id, "status": "eingereiht"})
}

// handleBulkInstallWinget reiht die winget-Installation für alle Geräte eines Ziels ein;
// Nicht-Windows-Geräte überspringen den Befehl (platforms).
func (s *Server) handleBulkInstallWinget(w http.ResponseWriter, r *http.Request) {
	var req bulkRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	ids, ok := s.resolveBulkDevices(w, r, req)
	if !ok {
		return
	}
	queued := 0
	for _, dev := range ids {
		if _, err := s.queueCommand(r.Context(), dev, "run_script", "winget installieren", wingetPayload()); err == nil {
			queued++
		}
	}
	s.writeJSON(w, http.StatusCreated, map[string]int{"queued": queued})
}
