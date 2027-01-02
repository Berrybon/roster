package collect

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

// Auswertung der PowerShell-Ausgabe von hwScript (hwinfo_windows.go). Ohne Build-Tag,
// damit die Tests auch unter Linux laufen.

// list nimmt ein JSON-Array oder – wie PowerShell 3–5 es bei einem Element liefert – ein
// einzelnes Objekt bzw. einen einzelnen Wert.
type list[T any] []T

func (l *list[T]) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if b[0] == '[' {
		var arr []T
		if err := json.Unmarshal(b, &arr); err != nil {
			return err
		}
		*l = arr
		return nil
	}
	var one T
	if err := json.Unmarshal(b, &one); err != nil {
		return err
	}
	*l = []T{one}
	return nil
}

type winHW struct {
	BV, BP, BVer, BiosV, BiosVer, BiosD, FW string
	SB, CA23, TPM, TPMe                     *bool
	TPMv                                    string
	Mem                                     list[struct {
		S, B, M, P     string
		C              float64
		SP, SP2, T, T2 int
	}]
	Slots int
	DNS   list[string]
	NIC   list[struct {
		MAC string
		SP  float64
	}]
	BL list[struct {
		D  string
		P  int
		CS *int
	}]
	PD list[struct {
		ID, M, SN, MT, BT, H string
		SZ                   float64
		T, POH, W            *float64
	}]
}

// winReport wertet die Rohdaten aus (ohne PowerShell, damit testbar).
func winReport(w winHW, r *hwReport) *hwReport {
	h := &shared.HardwareInfo{
		BoardVendor: cleanSMBIOS(w.BV), BoardProduct: cleanSMBIOS(w.BP), BoardVersion: cleanSMBIOS(w.BVer),
		BIOSVendor: cleanSMBIOS(w.BiosV), BIOSVersion: cleanSMBIOS(w.BiosVer), BIOSDate: w.BiosD,
		SecureBoot: w.SB, SecureBootCA2023: w.CA23, TPMPresent: w.TPM, TPMVersion: w.TPMv, TPMEnabled: w.TPMe,
		MemorySlots: w.Slots,
	}
	switch strings.ToLower(w.FW) {
	case "uefi":
		h.BootMode = "UEFI"
	case "legacy":
		h.BootMode = "Legacy"
		h.SecureBoot, h.SecureBootCA2023 = nil, nil
	}
	for _, m := range w.Mem {
		if m.C <= 0 {
			continue
		}
		mod := shared.MemoryModule{Slot: m.S, Bank: cleanSMBIOS(m.B), Manufacturer: cleanSMBIOS(m.M), PartNumber: cleanSMBIOS(m.P), SizeBytes: uint64(m.C), SpeedMHz: m.SP}
		if mod.SpeedMHz == 0 {
			mod.SpeedMHz = m.SP2
		}
		if mod.Type = smbiosMemType(byte(m.T)); mod.Type == "" {
			mod.Type = smbiosMemType(byte(m.T2))
		}
		h.MemoryModules = append(h.MemoryModules, mod)
	}
	r.Hardware = h
	r.DNS = w.DNS
	r.Speed = map[string]int{}
	for _, n := range w.NIC {
		// Win32_NetworkAdapter.Speed in bit/s; 2^63-1 heißt „unbekannt“.
		if n.SP > 0 && n.SP < 1e15 {
			r.Speed[strings.ToLower(strings.ReplaceAll(n.MAC, "-", ":"))] = int(n.SP / 1e6)
		}
	}
	if len(w.BL) > 0 {
		r.Encryption = map[string]string{}
		for _, v := range w.BL {
			if v.D == "" {
				continue
			}
			switch {
			case v.P == 1:
				r.Encryption[v.D] = "BitLocker"
			case v.CS != nil && *v.CS > 0:
				r.Encryption[v.D] = "BitLocker (pausiert)" // verschlüsselt, Schutz ausgesetzt
			default:
				r.Encryption[v.D] = "none"
			}
		}
	}
	if len(w.PD) > 0 {
		for _, p := range w.PD {
			d := shared.PhysicalDisk{Device: "PhysicalDisk" + p.ID, Model: strings.TrimSpace(p.M), Serial: p.SN, SizeBytes: uint64(p.SZ)}
			switch {
			case strings.EqualFold(p.BT, "NVMe"):
				d.MediaType = "NVMe"
			case p.MT == "SSD" || p.MT == "4":
				d.MediaType = "SSD"
			case p.MT == "HDD" || p.MT == "3":
				d.MediaType = "HDD"
			}
			switch p.H {
			case "Healthy", "0":
				d.Health = "OK"
			case "Warning", "1":
				d.Health = "Warnung"
			case "Unhealthy", "2":
				d.Health = "Fehler"
			}
			if p.T != nil && *p.T > 0 && *p.T < 150 {
				d.TempC = intPtr(int(*p.T))
			}
			if p.POH != nil && *p.POH > 0 {
				d.PowerOnHours = intPtr(int(*p.POH))
			}
			if p.W != nil && (d.MediaType == "SSD" || d.MediaType == "NVMe") {
				d.WearPct = intPtr(int(*p.W))
			}
			r.Phys = append(r.Phys, d)
		}
	}
	return r
}
