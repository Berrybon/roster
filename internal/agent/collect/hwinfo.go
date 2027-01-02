package collect

import (
	"bufio"
	"context"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

// Erweitertes Hardware-Inventar (ab 0.49): Mainboard/Firmware/TPM/Speicherbänke,
// Verschlüsselung je Volume, SMART-Werte der Laufwerke, Geschwindigkeit der
// Netzwerkkarten, DNS-Server und Virenschutz. Die Abfrage ist teurer (Windows:
// PowerShell/CIM, Linux: smartctl je Laufwerk) und ändert sich selten – daher
// stündlich, dazwischen aus dem Zwischenspeicher.

const hwReportTTL = time.Hour

// hwReport ist das Ergebnis der plattformspezifischen Erfassung.
type hwReport struct {
	Hardware   *shared.HardwareInfo
	DNS        []string
	AV         *shared.AntivirusInfo
	Encryption map[string]string     // Mountpoint/Laufwerk (C:\) -> Art
	Phys       []shared.PhysicalDisk // nil = Liste aus hwExtras behalten
	Speed      map[string]int        // Schnittstellenname oder MAC (klein) -> Mbit/s
}

var hwCache struct {
	sync.Mutex
	at time.Time
	r  *hwReport
}

// hardwareReport liefert den (höchstens eine Stunde alten) Bericht.
func hardwareReport(ctx context.Context) *hwReport {
	hwCache.Lock()
	defer hwCache.Unlock()
	if hwCache.r != nil && time.Since(hwCache.at) < hwReportTTL {
		return hwCache.r
	}
	r := collectHWReport(ctx)
	if r == nil {
		r = &hwReport{}
	}
	hwCache.r, hwCache.at = r, time.Now()
	return r
}

// applyHWReport trägt den Bericht ins Inventar ein.
func applyHWReport(inv *shared.Inventory, r *hwReport) {
	if r == nil {
		return
	}
	inv.Hardware, inv.DNSServers, inv.Antivirus = r.Hardware, r.DNS, r.AV
	if r.Phys != nil {
		inv.PhysicalDisks = r.Phys
	}
	for i := range inv.Disks {
		if e, ok := r.Encryption[inv.Disks[i].Name]; ok {
			inv.Disks[i].Encryption = e
		}
	}
	for i := range inv.Interfaces {
		ifc := &inv.Interfaces[i]
		if v, ok := r.Speed[ifc.Name]; ok {
			ifc.SpeedMbps = v
		} else if v, ok := r.Speed[strings.ToLower(ifc.MAC)]; ok {
			ifc.SpeedMbps = v
		}
	}
}

// resolvConfDNS liest die Nameserver aus einer resolv.conf. Steht dort nur der lokale
// Stub von systemd-resolved (127.0.0.53), gelten die echten Server aus
// /run/systemd/resolve/resolv.conf.
func resolvConfDNS() []string {
	out := parseResolvConf("/etc/resolv.conf")
	if len(out) == 1 && strings.HasPrefix(out[0], "127.0.0.5") {
		if real := parseResolvConf("/run/systemd/resolve/resolv.conf"); len(real) > 0 {
			return real
		}
	}
	return out
}

func parseResolvConf(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) >= 2 && fs[0] == "nameserver" && !contains(out, fs[1]) {
			out = append(out, fs[1])
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func boolPtr(b bool) *bool { return &b }
func intPtr(i int) *int    { return &i }
