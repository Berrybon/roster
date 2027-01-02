//go:build darwin

package collect

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

func collectHWReport(ctx context.Context) *hwReport {
	r := &hwReport{DNS: resolvConfDNS()}
	// FileVault verschlüsselt das Systemvolume (und mit APFS das Datenvolume darunter).
	if out := run(ctx, "fdesetup", "status"); strings.Contains(out, "FileVault is On") {
		r.Encryption = map[string]string{"/": "FileVault", "/System/Volumes/Data": "FileVault"}
	} else if strings.Contains(out, "FileVault is Off") {
		r.Encryption = map[string]string{"/": "none", "/System/Volumes/Data": "none"}
	}
	var sp struct {
		Mem []struct {
			Items []struct {
				Name  string `json:"_name"`
				Size  string `json:"dimm_size"`
				Type  string `json:"dimm_type"`
				Speed string `json:"dimm_speed"`
				Manuf string `json:"dimm_manufacturer"`
				Part  string `json:"dimm_part_number"`
			} `json:"_items"`
			// Apple Silicon: ein Eintrag für den ganzen (verlöteten) Speicher.
			Size  string `json:"SPMemoryDataType"`
			Type  string `json:"dimm_type"`
			Manuf string `json:"dimm_manufacturer"`
		} `json:"SPMemoryDataType"`
	}
	if json.Unmarshal([]byte(run(ctx, "system_profiler", "-json", "SPMemoryDataType")), &sp) == nil && len(sp.Mem) > 0 {
		h := &shared.HardwareInfo{BoardVendor: "Apple", BootMode: "UEFI"}
		for _, m := range sp.Mem {
			for _, it := range m.Items {
				h.MemorySlots++
				if sz := macSize(it.Size); sz > 0 {
					spd, _ := strconv.Atoi(strings.Fields(it.Speed + " 0")[0])
					h.MemoryModules = append(h.MemoryModules, shared.MemoryModule{Slot: it.Name, Manufacturer: cleanSMBIOS(it.Manuf), PartNumber: cleanSMBIOS(it.Part), Type: it.Type, SizeBytes: sz, SpeedMHz: spd})
				}
			}
			if len(m.Items) == 0 {
				if sz := macSize(m.Size); sz > 0 {
					h.MemoryModules = append(h.MemoryModules, shared.MemoryModule{Slot: "onboard", Manufacturer: cleanSMBIOS(m.Manuf), Type: m.Type, SizeBytes: sz})
				}
			}
		}
		r.Hardware = h
	}
	return r
}

// macSize wandelt „16 GB“ / „8192 MB“ in Bytes.
func macSize(s string) uint64 {
	f := strings.Fields(s)
	if len(f) != 2 {
		return 0
	}
	n, err := strconv.ParseUint(f[0], 10, 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(f[1]) {
	case "GB":
		return n << 30
	case "MB":
		return n << 20
	case "TB":
		return n << 40
	}
	return 0
}
