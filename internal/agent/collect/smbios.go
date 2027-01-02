package collect

import (
	"encoding/binary"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

// parseSMBIOSMemory liest die bestückten Speicherriegel (SMBIOS Typ 17) und die Zahl
// der Steckplätze aus einer rohen SMBIOS-Tabelle (Linux: /sys/firmware/dmi/tables/DMI).
// So braucht es kein dmidecode.
func parseSMBIOSMemory(tbl []byte) (mods []shared.MemoryModule, slots int) {
	for off := 0; off+4 <= len(tbl); {
		typ, ln := tbl[off], int(tbl[off+1])
		if ln < 4 || off+ln > len(tbl) {
			break
		}
		// Zeichenketten hinter dem formatierten Teil, beendet durch zwei Nullbytes.
		strStart := off + ln
		end := strStart
		for end+1 < len(tbl) && !(tbl[end] == 0 && tbl[end+1] == 0) {
			end++
		}
		var strs []string
		if end > strStart {
			strs = strings.Split(string(tbl[strStart:end]), "\x00")
		}
		str := func(idx byte) string {
			if idx == 0 || int(idx) > len(strs) {
				return ""
			}
			return cleanSMBIOS(strs[idx-1])
		}
		f := tbl[off : off+ln]
		if typ == 127 { // Tabellenende
			break
		}
		if typ == 17 && ln >= 0x15 {
			slots++
			size := uint64(0)
			if raw := binary.LittleEndian.Uint16(f[0x0C:]); raw != 0 && raw != 0xFFFF {
				switch {
				case raw == 0x7FFF && ln >= 0x20:
					size = uint64(binary.LittleEndian.Uint32(f[0x1C:])&0x7FFFFFFF) << 20
				case raw&0x8000 != 0:
					size = uint64(raw&0x7FFF) << 10
				default:
					size = uint64(raw) << 20
				}
			}
			if size > 0 {
				m := shared.MemoryModule{Slot: str(f[0x10]), Bank: str(f[0x11]), Type: smbiosMemType(f[0x12]), SizeBytes: size}
				if ln >= 0x17 {
					m.SpeedMHz = int(binary.LittleEndian.Uint16(f[0x15:]))
				}
				if ln >= 0x22 {
					if c := int(binary.LittleEndian.Uint16(f[0x20:])); c > 0 && c != 0xFFFF {
						m.SpeedMHz = c // konfigurierte Geschwindigkeit ist die tatsächliche
					}
				}
				if ln >= 0x1B {
					m.Manufacturer, m.PartNumber = str(f[0x17]), str(f[0x1A])
				}
				mods = append(mods, m)
			}
		}
		off = end + 2
	}
	return mods, slots
}

func smbiosMemType(b byte) string {
	switch b {
	case 0x12:
		return "DDR"
	case 0x13:
		return "DDR2"
	case 0x18:
		return "DDR3"
	case 0x1A:
		return "DDR4"
	case 0x1B:
		return "LPDDR"
	case 0x1C:
		return "LPDDR2"
	case 0x1D:
		return "LPDDR3"
	case 0x1E:
		return "LPDDR4"
	case 0x22:
		return "DDR5"
	case 0x23:
		return "LPDDR5"
	}
	return ""
}

// cleanSMBIOS leert Platzhalter, die Hersteller statt echter Werte eintragen.
func cleanSMBIOS(s string) string {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "unknown", "not specified", "to be filled by o.e.m.", "none", "undefined", "0000", "00000000", "manufacturer00", "partnum0":
		return ""
	}
	return s
}

// isoDate macht aus dem SMBIOS-Datum MM/DD/YYYY ein JJJJ-MM-TT.
func isoDate(s string) string {
	if len(s) == 10 && s[2] == '/' && s[5] == '/' {
		return s[6:] + "-" + s[0:2] + "-" + s[3:5]
	}
	return s
}
