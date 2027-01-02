//go:build windows

package collect

import (
	"bytes"
	"context"
	"encoding/json"
	"time"
)

// hwScript fragt alles in einem PowerShell-Aufruf ab; jeder Teil ist einzeln abgesichert,
// damit ein fehlendes Modul (z. B. Storage auf alten Systemen) den Rest nicht verhindert.
// Kompatibel mit PowerShell 3 (Server 2012).
const hwScript = `$ErrorActionPreference='SilentlyContinue'
$r=@{}
$b=Get-CimInstance Win32_BaseBoard | Select-Object -First 1
$r.bv="$($b.Manufacturer)"; $r.bp="$($b.Product)"; $r.bver="$($b.Version)"
$bi=Get-CimInstance Win32_BIOS | Select-Object -First 1
$r.biosv="$($bi.Manufacturer)"; $r.biosver="$($bi.SMBIOSBIOSVersion)"; if($bi.ReleaseDate){ $r.biosd=$bi.ReleaseDate.ToString('yyyy-MM-dd') }
$r.fw="$env:firmware_type"
try { $r.sb=[bool](Confirm-SecureBootUEFI -ErrorAction Stop) } catch {}
try { $db=Get-SecureBootUEFI -Name db -ErrorAction Stop; $r.ca23=([System.Text.Encoding]::ASCII.GetString($db.Bytes) -match 'Windows UEFI CA 2023') } catch {}
try { $t=Get-CimInstance -Namespace root/cimv2/Security/MicrosoftTpm -ClassName Win32_Tpm -ErrorAction Stop; if($t){ $r.tpm=$true; $r.tpmv=("$($t.SpecVersion)".Split(','))[0].Trim(); $r.tpme=[bool]$t.IsEnabled_InitialValue } else { $r.tpm=$false } } catch {}
$r.mem=@(Get-CimInstance Win32_PhysicalMemory | ForEach-Object { [PSCustomObject]@{ s="$($_.DeviceLocator)"; b="$($_.BankLabel)"; m="$($_.Manufacturer)"; p="$($_.PartNumber)".Trim(); c=[double]$_.Capacity; sp=[int]$_.ConfiguredClockSpeed; sp2=[int]$_.Speed; t=[int]$_.SMBIOSMemoryType; t2=[int]$_.MemoryType } })
$r.slots=[int](Get-CimInstance Win32_PhysicalMemoryArray | Measure-Object -Property MemoryDevices -Sum).Sum
$r.dns=@(Get-CimInstance Win32_NetworkAdapterConfiguration -Filter 'IPEnabled=TRUE' | ForEach-Object { $_.DNSServerSearchOrder } | Where-Object { $_ } | Select-Object -Unique)
$r.nic=@(Get-CimInstance Win32_NetworkAdapter -Filter 'NetEnabled=TRUE' | Where-Object { $_.MACAddress } | ForEach-Object { [PSCustomObject]@{ mac="$($_.MACAddress)"; sp=[double]$_.Speed } })
try { $r.bl=@(Get-CimInstance -Namespace root/cimv2/Security/MicrosoftVolumeEncryption -ClassName Win32_EncryptableVolume -ErrorAction Stop | ForEach-Object { [PSCustomObject]@{ d="$($_.DriveLetter)"; p=[int]$_.ProtectionStatus; cs=$_.ConversionStatus } }) } catch {}
try { $r.pd=@(Get-PhysicalDisk -ErrorAction Stop | ForEach-Object { $c=$null; try { $c=($_ | Get-StorageReliabilityCounter -ErrorAction Stop) } catch {}; [PSCustomObject]@{ id="$($_.DeviceId)"; m="$($_.FriendlyName)"; sn="$($_.SerialNumber)".Trim(); sz=[double]$_.Size; mt="$($_.MediaType)"; bt="$($_.BusType)"; h="$($_.HealthStatus)"; t=$c.Temperature; poh=$c.PowerOnHours; w=$c.Wear } }) } catch {}
$r | ConvertTo-Json -Compress -Depth 4`

func collectHWReport(ctx context.Context) *hwReport {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	r := &hwReport{}
	if av, err := avStatus(ctx); err == nil {
		r.AV = av
	}
	out, err := psOutput(ctx, hwScript)
	if err != nil {
		return r
	}
	var w winHW
	if json.Unmarshal(bytes.TrimSpace(out), &w) != nil {
		return r
	}
	return winReport(w, r)
}
