package collect

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/boonkerz/roster/internal/shared"
)

func TestParseSMBIOSQEMU(t *testing.T) {
	tbl, err := os.ReadFile("testdata/dmi-qemu.bin")
	if err != nil {
		t.Fatal(err)
	}
	mods, slots := parseSMBIOSMemory(tbl)
	if slots != 1 || len(mods) != 1 || mods[0].SizeBytes != 4<<30 || mods[0].Slot != "DIMM 0" || mods[0].Manufacturer != "QEMU" || mods[0].PartNumber != "" {
		t.Fatalf("slots=%d %+v", slots, mods)
	}
}

// smbios17 baut einen Typ-17-Eintrag (SMBIOS 3.x, 0x28 Bytes) samt Zeichenketten.
func smbios17(sizeMB uint16, ext uint32, typ byte, speed, conf uint16, strs ...string) []byte {
	f := make([]byte, 0x28)
	f[0], f[1] = 17, 0x28
	binary.LittleEndian.PutUint16(f[0x0C:], sizeMB)
	f[0x10], f[0x11], f[0x12] = 1, 2, typ
	binary.LittleEndian.PutUint16(f[0x15:], speed)
	f[0x17], f[0x1A] = 3, 4
	binary.LittleEndian.PutUint32(f[0x1C:], ext)
	binary.LittleEndian.PutUint16(f[0x20:], conf)
	for _, s := range strs {
		f = append(f, []byte(s)...)
		f = append(f, 0)
	}
	if len(strs) == 0 {
		f = append(f, 0)
	}
	return append(f, 0)
}

func TestParseSMBIOSSynthetic(t *testing.T) {
	var tbl []byte
	tbl = append(tbl, smbios17(0x7FFF, 32768, 0x22, 4800, 4400, "DIMM_A1", "BANK 0", "Kingston", "KF548C38-32")...)
	tbl = append(tbl, smbios17(0, 0, 0x02, 0, 0)...) // leerer Steckplatz
	tbl = append(tbl, smbios17(8192, 0, 0x1A, 3200, 0, "DIMM_B1", "BANK 1", "Unknown", "M378A1K43")...)
	tbl = append(tbl, 127, 4, 0, 0, 0, 0)
	mods, slots := parseSMBIOSMemory(tbl)
	if slots != 3 || len(mods) != 2 {
		t.Fatalf("slots=%d %+v", slots, mods)
	}
	a, b := mods[0], mods[1]
	if a.SizeBytes != 32<<30 || a.Type != "DDR5" || a.SpeedMHz != 4400 || a.Slot != "DIMM_A1" || a.Bank != "BANK 0" || a.Manufacturer != "Kingston" || a.PartNumber != "KF548C38-32" {
		t.Fatalf("a=%+v", a)
	}
	if b.SizeBytes != 8<<30 || b.Type != "DDR4" || b.SpeedMHz != 3200 || b.Manufacturer != "" {
		t.Fatalf("b=%+v", b)
	}
}

func TestApplySmartctl(t *testing.T) {
	d := shared.PhysicalDisk{Device: "nvme0n1", MediaType: "NVMe"}
	applySmartctl(&d, []byte(`{"model_name":"Samsung SSD 980 PRO 1TB","serial_number":"S5GX","smart_status":{"passed":true},"temperature":{"current":41},"power_on_time":{"hours":12034},"nvme_smart_health_information_log":{"percentage_used":3}}`))
	if d.Model != "Samsung SSD 980 PRO 1TB" || d.Serial != "S5GX" || d.Health != "OK" || *d.TempC != 41 || *d.PowerOnHours != 12034 || *d.WearPct != 3 {
		t.Fatalf("%+v", d)
	}
	s := shared.PhysicalDisk{Device: "sda"}
	applySmartctl(&s, []byte(`{"smart_status":{"passed":true},"rotation_rate":0,"ata_smart_attributes":{"table":[{"id":9,"value":99},{"id":177,"value":8}]}}`))
	if s.MediaType != "SSD" || s.WearPct == nil || *s.WearPct != 92 || s.Health != "Warnung" {
		t.Fatalf("%+v", s)
	}
	h := shared.PhysicalDisk{Device: "sdb"}
	applySmartctl(&h, []byte(`{"smart_status":{"passed":false},"rotation_rate":7200}`))
	if h.MediaType != "HDD" || h.Health != "Fehler" || h.WearPct != nil {
		t.Fatalf("%+v", h)
	}
	applySmartctl(&h, []byte(`kein json`)) // darf nichts kaputt machen
}

func TestWinReport(t *testing.T) {
	// So liefert PowerShell 5 ein System mit je einem Riegel/Adapter/Laufwerk: einzelne
	// Objekte statt Arrays.
	raw := `{"bv":"ASUSTeK COMPUTER INC.","bp":"PRIME B550M-A","bver":"Rev X.0x","biosv":"American Megatrends Inc.","biosver":"3607","biosd":"2024-03-11","fw":"UEFI","sb":true,"ca23":false,"tpm":true,"tpmv":"2.0","tpme":true,
	"mem":{"s":"DIMM_A1","b":"BANK 0","m":"Kingston","p":"KF3200C16D4/16GX ","c":17179869184,"sp":3200,"sp2":3200,"t":26,"t2":0},"slots":4,
	"dns":"192.168.1.1","nic":{"mac":"00:1A:2B:3C:4D:5E","sp":1000000000},
	"bl":[{"d":"C:","p":1,"cs":1},{"d":"D:","p":0,"cs":0},{"d":"E:","p":0,"cs":1}],
	"pd":{"id":"0","m":"Samsung SSD 970 EVO","sn":"S46","sz":500107862016,"mt":"SSD","bt":"NVMe","h":"Healthy","t":38,"poh":5012,"w":2}}`
	var w winHW
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatal(err)
	}
	r := winReport(w, &hwReport{})
	h := r.Hardware
	if h.BoardProduct != "PRIME B550M-A" || h.BIOSVersion != "3607" || h.BootMode != "UEFI" || !*h.SecureBoot || *h.SecureBootCA2023 || h.TPMVersion != "2.0" || h.MemorySlots != 4 {
		t.Fatalf("%+v", h)
	}
	if len(h.MemoryModules) != 1 || h.MemoryModules[0].Type != "DDR4" || h.MemoryModules[0].PartNumber != "KF3200C16D4/16GX" || h.MemoryModules[0].SizeBytes != 16<<30 {
		t.Fatalf("%+v", h.MemoryModules)
	}
	if len(r.DNS) != 1 || r.Speed["00:1a:2b:3c:4d:5e"] != 1000 {
		t.Fatalf("dns=%v speed=%v", r.DNS, r.Speed)
	}
	if r.Encryption["C:"] != "BitLocker" || r.Encryption["D:"] != "none" || r.Encryption["E:"] != "BitLocker (pausiert)" {
		t.Fatalf("%v", r.Encryption)
	}
	if len(r.Phys) != 1 || r.Phys[0].MediaType != "NVMe" || r.Phys[0].Health != "OK" || *r.Phys[0].TempC != 38 || *r.Phys[0].WearPct != 2 {
		t.Fatalf("%+v", r.Phys)
	}
	// Legacy-BIOS: Secure-Boot-Angaben gelten nicht.
	w2 := winHW{FW: "Legacy", SB: boolPtr(false)}
	if r2 := winReport(w2, &hwReport{}); r2.Hardware.SecureBoot != nil || r2.Hardware.BootMode != "Legacy" {
		t.Fatalf("%+v", r2.Hardware)
	}
}

func TestApplyHWReport(t *testing.T) {
	inv := shared.Inventory{
		Disks:         []shared.Disk{{Name: "/"}, {Name: "/data"}},
		Interfaces:    []shared.Interface{{Name: "eth0", MAC: "AA:BB:CC:00:11:22"}, {Name: "wlan0", MAC: "aa:bb:cc:00:11:33"}},
		PhysicalDisks: []shared.PhysicalDisk{{Model: "alt"}},
	}
	applyHWReport(&inv, &hwReport{Encryption: map[string]string{"/": "LUKS"}, Speed: map[string]int{"wlan0": 866, "aa:bb:cc:00:11:22": 1000}, DNS: []string{"1.1.1.1"}})
	if inv.Disks[0].Encryption != "LUKS" || inv.Disks[1].Encryption != "" || inv.Interfaces[0].SpeedMbps != 1000 || inv.Interfaces[1].SpeedMbps != 866 || inv.PhysicalDisks[0].Model != "alt" || inv.DNSServers[0] != "1.1.1.1" {
		t.Fatalf("%+v", inv)
	}
}

func TestParseResolvConf(t *testing.T) {
	p := filepath.Join(t.TempDir(), "resolv.conf")
	_ = os.WriteFile(p, []byte("# kommentar\nnameserver 10.0.0.1\nsearch lan\nnameserver 10.0.0.2\nnameserver 10.0.0.1\n"), 0o644)
	if got := parseResolvConf(p); len(got) != 2 || got[0] != "10.0.0.1" || got[1] != "10.0.0.2" {
		t.Fatalf("%v", got)
	}
}
