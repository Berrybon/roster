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
$w = Find-Winget
if ($w) { Write-Output "winget ist bereits installiert: $($w.FullName)"; exit 0 }
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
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
  Write-Output "Fehler: $($_.Exception.Message)"
  exit 1
}
$w = Find-Winget
if (-not $w) { Write-Output "Installation abgeschlossen, winget.exe aber nicht gefunden."; exit 1 }
Write-Output "winget installiert: $($w.FullName)"
& $w.FullName --version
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
