package main

import (
	"hash/fnv"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

// Erweitertes Hardware-Inventar (Agent ab 0.49) für die Demo: aus dem Gerätetyp und einem
// festen Hash des Schlüssels abgeleitet, damit die Werte von Check-in zu Check-in gleich bleiben.

func seedOf(key string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return h.Sum32()
}

func bp(b bool) *bool { return &b }
func ip(i int) *int   { return &i }

// applyDemoHardware ergänzt das Inventar eines simulierten Geräts.
func applyDemoHardware(d *device, inv *shared.Inventory) {
	s := seedOf(d.Key)
	server := strings.Contains(strings.ToLower(d.Edition+d.OS), "server") || d.Platform == "linux" || d.Platform == "freebsd"
	if prefix := d.IP[:strings.LastIndex(d.IP, ".")+1]; prefix != "" {
		inv.DNSServers = []string{prefix + "1"}
		if d.Platform == "windows" && d.Client != "" && strings.HasPrefix(d.IP, "10.10.") {
			inv.DNSServers = []string{"10.10.0.10", "10.10.0.11"} // AD-DNS der Zentrale
		}
	}
	for i := range inv.Interfaces {
		inv.Interfaces[i].SpeedMbps = map[bool]int{true: 10000, false: 1000}[server && d.Platform != "windows"]
	}
	if d.Platform == "darwin" {
		for i := range inv.Disks {
			inv.Disks[i].Encryption = "FileVault"
		}
		inv.Hardware = &shared.HardwareInfo{BoardVendor: "Apple", BootMode: "UEFI",
			MemoryModules: []shared.MemoryModule{{Slot: "onboard", Manufacturer: "Micron", Type: "LPDDR5", SizeBytes: uint64(d.MemGiB) << 30}}}
		return
	}
	if d.Platform == "freebsd" {
		return
	}

	// Mainboard/Firmware/TPM
	hw := &shared.HardwareInfo{BoardVendor: d.Vendor, BootMode: "UEFI", TPMPresent: bp(true), TPMVersion: "2.0", TPMEnabled: bp(true)}
	hw.BoardProduct = map[bool]string{true: "0" + strings.ToUpper(d.Key[len(d.Key)-3:]) + "W", false: d.Model}[d.Vendor == "Dell Inc."]
	hw.BIOSVendor = d.Vendor
	hw.BIOSVersion = []string{"1.19.0", "2.8.1", "1.38.0", "M1KKT4CA"}[s%4]
	hw.BIOSDate = []string{"2024-11-05", "2025-03-18", "2025-06-10", "2023-09-27"}[s%4]
	hw.SecureBoot = bp(d.Platform == "windows" || s%3 == 0)
	if d.Platform == "windows" {
		// Neuere Builds haben das 2023er-Zertifikat schon über Windows Update erhalten.
		hw.SecureBootCA2023 = bp(strings.Contains(d.OSBuild, "24H2") || strings.Contains(d.OSBuild, "26100") || s%4 == 1)
	}
	if server && d.Platform == "linux" && s%2 == 0 {
		hw.TPMPresent, hw.TPMVersion, hw.TPMEnabled = bp(false), "", nil
	}
	if strings.Contains(d.Vendor, "QEMU") || strings.Contains(strings.ToLower(d.Model), "virtual") {
		hw.BoardVendor, hw.BoardProduct, hw.BIOSVendor, hw.BIOSVersion = "", "", "SeaBIOS", "rel-1.16.3"
		hw.BootMode, hw.SecureBoot, hw.SecureBootCA2023, hw.TPMPresent, hw.TPMVersion, hw.TPMEnabled = "Legacy", nil, nil, bp(false), "", nil
	}

	// Speicherbänke: Server 4 Riegel, Arbeitsplätze 2 (bei 8 GB einer).
	n, slots, typ, speed := 2, 2, "DDR4", 3200
	if strings.Contains(d.CPU, "13th") || strings.Contains(d.CPU, "14th") || strings.Contains(d.CPU, "Ultra") {
		typ, speed = "DDR5", 5600
	}
	switch {
	case server:
		n, slots = 4, 8
	case d.MemGiB <= 8:
		n = 1
	case d.MemGiB >= 64:
		n, slots = 4, 4
	}
	maker := []struct{ m, p string }{{"Samsung", "M425R2GA3BB0-CWMOD"}, {"SK Hynix", "HMA81GS6DJR8N-XN"}, {"Kingston", "KF3200C16D4/16GX"}, {"Micron", "MTA18ASF4G72PDZ-3G2"}}[s%4]
	for i := 0; i < n; i++ {
		hw.MemoryModules = append(hw.MemoryModules, shared.MemoryModule{
			Slot: []string{"DIMM_A1", "DIMM_B1", "DIMM_A2", "DIMM_B2"}[i%4], Bank: "BANK " + string(rune('0'+i)),
			Manufacturer: maker.m, PartNumber: maker.p, Type: typ, SizeBytes: uint64(d.MemGiB/n) << 30, SpeedMHz: speed,
		})
	}
	hw.MemorySlots = slots
	if hw.BIOSVendor == "SeaBIOS" {
		hw.MemoryModules = []shared.MemoryModule{{Slot: "DIMM 0", Manufacturer: "QEMU", SizeBytes: uint64(d.MemGiB) << 30}}
		hw.MemorySlots = 1
	}
	inv.Hardware = hw

	// Verschlüsselung: Windows-Arbeitsplätze mit BitLocker, einer ist pausiert; Server ohne.
	for i := range inv.Disks {
		switch {
		case d.Platform == "windows" && !server && s%5 == 3:
			inv.Disks[i].Encryption = "BitLocker (pausiert)"
		case d.Platform == "windows" && !server:
			inv.Disks[i].Encryption = "BitLocker"
		default:
			inv.Disks[i].Encryption = "none"
		}
	}

	// Laufwerke mit SMART-Werten.
	phys := append([]shared.PhysicalDisk(nil), inv.PhysicalDisks...)
	if len(phys) == 0 && len(inv.Disks) > 0 && hw.BIOSVendor != "SeaBIOS" {
		models := []string{"Samsung SSD 870 EVO 500GB", "SAMSUNG MZVL2512HCJQ", "SK hynix PC801 NVMe 512GB", "Crucial CT500MX500SSD1"}
		if server {
			models = []string{"Micron 5300 PRO 960GB", "WDC WD40EFRX-68N32N0", "INTEL SSDSC2KB960G8", "Samsung SSD 870 EVO 500GB"}
		}
		phys = []shared.PhysicalDisk{{Model: models[s%4], SizeBytes: inv.Disks[0].SizeBytes}}
	}
	for i := range phys {
		p := &phys[i]
		low := strings.ToLower(p.Model)
		switch {
		case strings.Contains(low, "wd40") || strings.Contains(low, "st4000"):
			p.MediaType = "HDD"
		case strings.Contains(low, "980") || strings.Contains(low, "kbg") || strings.Contains(low, "mzvl") || strings.Contains(low, "nvme"):
			p.MediaType = "NVMe"
		default:
			p.MediaType = "SSD"
		}
		p.Device = map[string]string{"windows": "PhysicalDisk" + string(rune('0'+i)), "linux": []string{"sda", "nvme0n1"}[map[bool]int{true: 1, false: 0}[p.MediaType == "NVMe"]]}[d.Platform]
		p.Serial = strings.ToUpper(d.Key[:2]) + "2" + string(rune('A'+s%26)) + "0" + strings.ToUpper(d.Key[len(d.Key)-3:]) + "K"
		p.Health = "OK"
		p.TempC = ip(31 + int(s%14))
		p.PowerOnHours = ip(900 + int(s%26000))
		if p.MediaType != "HDD" {
			p.WearPct = ip(int(s % 23))
		}
	}
	// Ein älterer Server mit angeschlagener Platte, damit die Warnung in der Demo sichtbar ist.
	if len(phys) > 0 && s%7 == 2 {
		phys[0].Health, phys[0].PowerOnHours = "Warnung", ip(41873)
		if phys[0].WearPct != nil {
			phys[0].WearPct = ip(91)
		}
	}
	inv.PhysicalDisks = phys

	if d.Platform == "windows" {
		up := true
		inv.Antivirus = &shared.AntivirusInfo{Product: "Windows Defender", Enabled: true, RealTime: true, SignatureAge: 0, Version: "4.18.24090.11",
			Products: []shared.AntivirusProduct{{Name: "Windows Defender", Enabled: true, UpToDate: true}}}
		if s%4 == 2 {
			inv.Antivirus = &shared.AntivirusInfo{Product: "ESET Endpoint Security", Enabled: true, RealTime: true, SignatureAge: -1, UpToDate: &up,
				Products: []shared.AntivirusProduct{{Name: "ESET Endpoint Security", Enabled: true, UpToDate: true}, {Name: "Windows Defender", Enabled: false, UpToDate: true}}}
		}
	}
}
