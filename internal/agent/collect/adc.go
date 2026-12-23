package collect

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

// Active-Directory-Domänencontroller-Erkennung (Windows und Samba). Stündlich gecacht – die
// Rolle ändert sich praktisch nie, und Get-ADDomainController bzw. samba-tool brauchen Sekunden.

var dcCache ttlCache[*shared.DCInfo]

// DomainController liefert die DC-Rolle des Geräts (nil = kein Domänencontroller).
func DomainController(ctx context.Context) *shared.DCInfo {
	return dcCache.get(sysInfoTTL, func() *shared.DCInfo { return domainControllerOS(ctx) })
}

// IsDomainController meldet schnell (ohne AD-Abfragen), ob das Gerät ein DC ist.
func IsDomainController() bool { return isDomainControllerOS() }

// fsmoNames bildet die Rollennamen von samba-tool auf die Windows-Namen ab.
var fsmoNames = map[string]string{
	"SchemaMasterRole":         "SchemaMaster",
	"DomainNamingMasterRole":   "DomainNamingMaster",
	"PdcEmulationMasterRole":   "PDCEmulator",
	"RidAllocationMasterRole":  "RIDMaster",
	"InfrastructureMasterRole": "InfrastructureMaster",
}

// sambaConfPaths sind die üblichen Orte der smb.conf (Distribution bzw. Quellinstallation).
var sambaConfPaths = []string{"/etc/samba/smb.conf", "/usr/local/samba/etc/smb.conf", "/usr/local/etc/smb4.conf"}

// sambaIsADDC prüft, ob eine smb.conf einen AD-Domänencontroller beschreibt.
func sambaIsADDC(conf string) bool {
	sc := bufio.NewScanner(strings.NewReader(conf))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(strings.Join(strings.Fields(k), " "), "server role") {
			continue
		}
		v = strings.ToLower(strings.TrimSpace(v))
		return strings.Contains(v, "active directory") || v == "dc"
	}
	return false
}

// sambaConf liefert den Inhalt der ersten vorhandenen smb.conf.
func sambaConf() string {
	for _, p := range sambaConfPaths {
		if b, err := os.ReadFile(p); err == nil {
			return string(b)
		}
	}
	return ""
}

// parseSambaDomainInfo wertet „samba-tool domain info“ aus.
func parseSambaDomainInfo(out string, dc *shared.DCInfo) (netbios string) {
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "forest":
			dc.Forest = v
		case "domain":
			dc.Domain = v
		case "server site":
			dc.Site = v
		case "dc netbios name":
			netbios = v
		}
	}
	return netbios
}

// parseSambaFSMO liefert die FSMO-Rollen, deren Inhaber dieser DC ist („samba-tool fsmo show“).
func parseSambaFSMO(out, netbios string) []string {
	var roles []string
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, " owner:")
		if !ok {
			continue
		}
		name, known := fsmoNames[strings.TrimSpace(k)]
		if !known {
			continue
		}
		// CN=NTDS Settings,CN=<DC>,CN=Servers,…
		parts := strings.Split(strings.TrimSpace(v), ",")
		if len(parts) > 1 && strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(parts[1]), "CN="), netbios) {
			roles = append(roles, name)
		}
	}
	return roles
}

// parseWinDCJSON wertet die JSON-Ausgabe des Windows-Erkennungsskripts aus.
func parseWinDCJSON(out []byte) *shared.DCInfo {
	var r struct {
		Domain string          `json:"domain"`
		Forest string          `json:"forest"`
		Site   string          `json:"site"`
		Roles  json.RawMessage `json:"roles"`
		GC     bool            `json:"gc"`
		RO     bool            `json:"ro"`
		Error  string          `json:"error"`
	}
	dc := &shared.DCInfo{Kind: "windows"}
	if err := json.Unmarshal(out, &r); err != nil {
		dc.Error = "Antwort nicht lesbar"
		return dc
	}
	dc.Domain, dc.Forest, dc.Site, dc.GlobalCatalog, dc.ReadOnly, dc.Error = r.Domain, r.Forest, r.Site, r.GC, r.RO, r.Error
	// PowerShell 3 macht aus einem Ein-Element-Array einen Skalar.
	var roles []string
	if json.Unmarshal(r.Roles, &roles) != nil {
		var one string
		if json.Unmarshal(r.Roles, &one) == nil && one != "" {
			roles = []string{one}
		}
	}
	dc.Roles = roles
	return dc
}

// adTimeout begrenzt die AD-Abfragen.
const adTimeout = 45 * time.Second
