//go:build windows

package collect

import (
	"context"
	"encoding/json"
	"strings"
)

// AVStatusJSON liest alle im Windows-Sicherheitscenter eingetragenen Virenscanner
// (root/SecurityCenter2, nur auf Client-Windows vorhanden) und den Defender-Status via
// Get-MpComputerStatus. Ist ein Fremdprodukt aktiv, zählt dieses.
func AVStatusJSON(ctx context.Context) string {
	av, err := avStatus(ctx)
	if err != nil {
		return jsonOrError(nil, err)
	}
	return jsonOrError(av, nil)
}

// avStatus fragt Sicherheitscenter und Defender in einem PowerShell-Aufruf ab.
func avStatus(ctx context.Context) (*AVStatus, error) {
	out, err := psOutput(ctx, `$sc = @(); try { $sc = @(Get-CimInstance -Namespace root/SecurityCenter2 -ClassName AntiVirusProduct -ErrorAction Stop | ForEach-Object { [PSCustomObject]@{ n = "$($_.displayName)"; s = [int]$_.productState } }) } catch {}
$mp = $null; try { $m = Get-MpComputerStatus -ErrorAction Stop; $mp = [PSCustomObject]@{ en = [bool]$m.AntivirusEnabled; rt = [bool]$m.RealTimeProtectionEnabled; age = [int]$m.AntivirusSignatureAge; ver = "$($m.AMProductVersion)" } } catch {}
[PSCustomObject]@{ sc = $sc; mp = $mp } | ConvertTo-Json -Compress -Depth 4`)
	if err != nil {
		return nil, err
	}
	var r struct {
		SC json.RawMessage `json:"sc"`
		MP *struct {
			En  bool   `json:"en"`
			Rt  bool   `json:"rt"`
			Age int    `json:"age"`
			Ver string `json:"ver"`
		} `json:"mp"`
	}
	if json.Unmarshal(out, &r) != nil {
		return nil, errUnparsable
	}
	// PowerShell 3–5 macht aus einem Ein-Element-Array ein Objekt.
	type scRow struct {
		N string `json:"n"`
		S int    `json:"s"`
	}
	var rows []scRow
	if t := strings.TrimSpace(string(r.SC)); strings.HasPrefix(t, "[") {
		_ = json.Unmarshal(r.SC, &rows)
	} else if strings.HasPrefix(t, "{") {
		var one scRow
		if json.Unmarshal(r.SC, &one) == nil {
			rows = []scRow{one}
		}
	}
	var products []AVProduct
	for _, row := range rows {
		en, up := decodeAVState(row.S)
		products = append(products, AVProduct{Name: row.N, Enabled: en, UpToDate: up})
	}
	var def *AVStatus
	if r.MP != nil {
		def = &AVStatus{Product: "Windows Defender", Enabled: r.MP.En, RealTime: r.MP.Rt, SignatureAge: r.MP.Age, Version: r.MP.Ver}
	}
	if def == nil && len(products) == 0 {
		return nil, errUnparsable
	}
	av := pickAV(products, def)
	return &av, nil
}

// BitLockerJSON liest je Volume Schutzstatus + Wiederherstellungsschlüssel.
func BitLockerJSON(ctx context.Context) string {
	script := `Get-BitLockerVolume | ForEach-Object {
  $rp = ($_.KeyProtector | Where-Object { $_.KeyProtectorType -eq 'RecoveryPassword' } | Select-Object -First 1)
  [PSCustomObject]@{ mp="$($_.MountPoint)"; prot="$($_.ProtectionStatus)"; pct=[int]$_.EncryptionPercentage; key="$($rp.RecoveryPassword)"; rid="$($rp.KeyProtectorId)" }
} | ConvertTo-Json -Compress`
	out, err := psOutput(ctx, script)
	if err != nil {
		return jsonOrError(nil, err)
	}
	type row struct {
		Mp   string `json:"mp"`
		Prot string `json:"prot"`
		Pct  int    `json:"pct"`
		Key  string `json:"key"`
		Rid  string `json:"rid"`
	}
	var rows []row
	trimmed := strings.TrimSpace(string(out))
	if strings.HasPrefix(trimmed, "[") {
		_ = json.Unmarshal(out, &rows)
	} else if trimmed != "" {
		var one row
		if json.Unmarshal(out, &one) == nil {
			rows = []row{one}
		}
	}
	vols := make([]BitLockerVolume, 0, len(rows))
	for _, r := range rows {
		prot := "Unknown"
		switch r.Prot {
		case "On", "1":
			prot = "On"
		case "Off", "0":
			prot = "Off"
		}
		vols = append(vols, BitLockerVolume{MountPoint: r.Mp, Protection: prot, Percent: r.Pct, RecoveryKey: r.Key, RecoveryID: r.Rid})
	}
	return jsonOrError(map[string]any{"volumes": vols}, nil)
}

// SmartJSON liest die Datenträgergesundheit via Get-PhysicalDisk.
func SmartJSON(ctx context.Context) string {
	out, err := psOutput(ctx, `Get-PhysicalDisk | Select-Object @{N='n';E={"$($_.DeviceId)"}},@{N='m';E={"$($_.FriendlyName)"}},@{N='h';E={"$($_.HealthStatus)"}} | ConvertTo-Json -Compress`)
	if err != nil {
		return jsonOrError(nil, err)
	}
	type row struct{ N, M, H string }
	var rows []row
	trimmed := strings.TrimSpace(string(out))
	if strings.HasPrefix(trimmed, "[") {
		_ = json.Unmarshal(out, &rows)
	} else if trimmed != "" {
		var one row
		if json.Unmarshal(out, &one) == nil {
			rows = []row{one}
		}
	}
	disks := make([]SmartDisk, 0, len(rows))
	for _, r := range rows {
		h := "Unbekannt"
		switch r.H {
		case "Healthy":
			h = "OK"
		case "Warning":
			h = "Warnung"
		case "Unhealthy":
			h = "Fehler"
		}
		disks = append(disks, SmartDisk{Name: r.N, Model: r.M, Health: h, Detail: r.H})
	}
	return jsonOrError(map[string]any{"disks": disks}, nil)
}

// EventLogJSON liest die letzten Ereignisse eines Windows-Logs (System|Application).
func EventLogJSON(ctx context.Context, logName string, count int) string {
	if logName != "System" && logName != "Application" && logName != "Security" {
		logName = "System"
	}
	if count <= 0 || count > 200 {
		count = 100
	}
	script := `Get-WinEvent -LogName ` + logName + ` -MaxEvents ` + itoa(count) +
		` | Select-Object @{N='t';E={$_.TimeCreated.ToString('o')}},@{N='id';E={$_.Id}},@{N='lvl';E={"$($_.LevelDisplayName)"}},@{N='src';E={"$($_.ProviderName)"}},@{N='msg';E={"$($_.Message)".Substring(0,[Math]::Min(300,"$($_.Message)".Length))}} | ConvertTo-Json -Compress`
	out, err := psOutput(ctx, script)
	if err != nil {
		return jsonOrError(nil, err)
	}
	return wrapEvents(out)
}
