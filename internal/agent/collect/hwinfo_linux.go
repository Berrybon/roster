//go:build linux

package collect

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

const (
	efiGlobal = "8be4df61-93ca-11d2-aa0d-00e098032b8c"
	efiImgSec = "d719b2cb-3d3a-4596-a3bc-dad00e67656f"
)

func collectHWReport(ctx context.Context) *hwReport {
	r := &hwReport{DNS: resolvConfDNS(), Speed: linuxNICSpeeds(), Encryption: linuxEncryption()}
	r.Hardware = linuxHardware()
	r.Phys = linuxPhysicalDetails(ctx)
	return r
}

func dmi(name string) string {
	return cleanSMBIOS(readSysfs("/sys/class/dmi/id/" + name))
}

func linuxHardware() *shared.HardwareInfo {
	h := &shared.HardwareInfo{
		BoardVendor: dmi("board_vendor"), BoardProduct: dmi("board_name"), BoardVersion: dmi("board_version"),
		BIOSVendor: dmi("bios_vendor"), BIOSVersion: dmi("bios_version"), BIOSDate: isoDate(dmi("bios_date")),
	}
	if _, err := os.Stat("/sys/firmware/efi"); err == nil {
		h.BootMode = "UEFI"
		if b, err := os.ReadFile("/sys/firmware/efi/efivars/SecureBoot-" + efiGlobal); err == nil && len(b) >= 5 {
			h.SecureBoot = boolPtr(b[4] == 1)
		}
		// Die Secure-Boot-Datenbank (db) enthält die erlaubten Zertifikate im DER-Format;
		// der Name des Zertifikats steht darin im Klartext.
		if b, err := os.ReadFile("/sys/firmware/efi/efivars/db-" + efiImgSec); err == nil && len(b) > 4 {
			h.SecureBootCA2023 = boolPtr(bytes.Contains(b, []byte("UEFI CA 2023")))
		}
	} else if _, err := os.Stat("/sys/class/dmi/id"); err == nil {
		h.BootMode = "Legacy"
	}
	if _, err := os.Stat("/sys/class/tpm/tpm0"); err == nil {
		h.TPMPresent = boolPtr(true)
		switch strings.TrimSpace(readSysfs("/sys/class/tpm/tpm0/tpm_version_major")) {
		case "2":
			h.TPMVersion = "2.0"
		case "1":
			h.TPMVersion = "1.2"
		}
		if v := strings.TrimSpace(readSysfs("/sys/class/tpm/tpm0/device/enabled")); v != "" {
			h.TPMEnabled = boolPtr(v == "1")
		} else if h.TPMVersion == "2.0" {
			h.TPMEnabled = boolPtr(true) // TPM 2.0 ist sichtbar nur, wenn aktiv
		}
	} else if h.BootMode != "" {
		h.TPMPresent = boolPtr(false)
	}
	// Rohe SMBIOS-Tabelle (nur root): Speicherriegel ohne dmidecode.
	if tbl, err := os.ReadFile("/sys/firmware/dmi/tables/DMI"); err == nil {
		h.MemoryModules, h.MemorySlots = parseSMBIOSMemory(tbl)
	}
	if h.BoardProduct == "" && h.BIOSVersion == "" && h.BootMode == "" && len(h.MemoryModules) == 0 {
		return nil
	}
	return h
}

// linuxNICSpeeds liest die Link-Geschwindigkeit je Schnittstelle (Mbit/s).
func linuxNICSpeeds() map[string]int {
	entries, err := os.ReadDir("/sys/class/net")
	if err != nil {
		return nil
	}
	out := map[string]int{}
	for _, e := range entries {
		v, err := strconv.Atoi(strings.TrimSpace(readSysfs("/sys/class/net/" + e.Name() + "/speed")))
		if err == nil && v > 0 && v < 10_000_000 {
			out[e.Name()] = v
		}
	}
	return out
}

// linuxEncryption ordnet jedem Mountpoint „LUKS“ zu, wenn sein Blockgerät (auch über
// LVM) auf einem dm-crypt-Gerät liegt, sonst „none“.
func linuxEncryption() map[string]string {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 3 || !strings.HasPrefix(fs[0], "/dev/") {
			continue
		}
		mp := strings.ReplaceAll(fs[1], `\040`, " ")
		if _, seen := out[mp]; seen {
			continue
		}
		dev, err := filepath.EvalSymlinks(fs[0])
		if err != nil {
			continue
		}
		if blockCrypted(filepath.Base(dev), 0) {
			out[mp] = "LUKS"
		} else {
			out[mp] = "none"
		}
	}
	return out
}

// blockCrypted prüft ein Blockgerät und rekursiv die darunterliegenden (slaves).
func blockCrypted(name string, depth int) bool {
	if depth > 6 {
		return false
	}
	if strings.HasPrefix(strings.TrimSpace(readSysfs("/sys/class/block/"+name+"/dm/uuid")), "CRYPT-") {
		return true
	}
	slaves, _ := os.ReadDir("/sys/class/block/" + name + "/slaves")
	for _, s := range slaves {
		if blockCrypted(s.Name(), depth+1) {
			return true
		}
	}
	return false
}

// linuxPhysicalDetails ergänzt die Laufwerke aus /sys/block um Typ, Seriennummer und –
// wenn smartctl installiert ist – Gesundheit, Temperatur, Betriebsstunden, Abnutzung.
func linuxPhysicalDetails(ctx context.Context) []shared.PhysicalDisk {
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return nil
	}
	smart := have("smartctl")
	var out []shared.PhysicalDisk
	for _, e := range entries {
		name := e.Name()
		if hasAnyPrefix(name, "loop", "ram", "dm-", "sr", "zram", "md", "fd", "nbd", "zd") {
			continue
		}
		sectors, _ := strconv.ParseUint(strings.TrimSpace(readSysfs("/sys/block/"+name+"/size")), 10, 64)
		if sectors == 0 {
			continue
		}
		d := shared.PhysicalDisk{Device: name, SizeBytes: sectors * 512, Model: strings.TrimSpace(readSysfs("/sys/block/" + name + "/device/model"))}
		d.Serial = strings.TrimSpace(readSysfs("/sys/block/" + name + "/device/serial"))
		switch {
		case strings.HasPrefix(name, "nvme"):
			d.MediaType = "NVMe"
		case strings.TrimSpace(readSysfs("/sys/block/"+name+"/queue/rotational")) == "1":
			d.MediaType = "HDD"
		case strings.TrimSpace(readSysfs("/sys/block/"+name+"/queue/rotational")) == "0":
			d.MediaType = "SSD"
		}
		if smart && !strings.HasPrefix(name, "vd") && !strings.HasPrefix(name, "xvd") {
			applySmartctl(&d, []byte(run(ctx, "smartctl", "-a", "-j", "/dev/"+name)))
		}
		if d.Model == "" {
			d.Model = name
		}
		out = append(out, d)
	}
	return out
}
