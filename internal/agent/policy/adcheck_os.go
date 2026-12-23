package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Betriebssystem-Teil des AD-Checks: Windows über das PowerShell-Modul ActiveDirectory (JSON,
// sprachunabhängig – repadmin/dcdiag geben lokalisierten Text aus), Samba über samba-tool.

func adPS(ctx context.Context, script string) ([]byte, error) {
	const prefix = "[Console]::OutputEncoding=(New-Object System.Text.UTF8Encoding $false); $ErrorActionPreference='Stop'; Import-Module ActiveDirectory; "
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", prefix+script)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	out = bytes.TrimSpace(bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF}))
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.IndexByte(msg, '\n'); i > 0 {
			msg = strings.TrimSpace(msg[:i])
		}
		if msg == "" {
			msg = err.Error()
		}
		return out, errors.New(msg)
	}
	return out, nil
}

func adReplication(ctx context.Context) ([]adLink, error) {
	if runtime.GOOS != "windows" {
		out, err := exec.CommandContext(ctx, "samba-tool", "drs", "showrepl", "--json").Output()
		if err != nil {
			return nil, errors.New("samba-tool drs showrepl --json: " + err.Error() + " (Samba ≥ 4.9 nötig)")
		}
		return parseSambaShowrepl(out)
	}
	out, err := adPS(ctx, `ConvertTo-Json -Compress -InputObject @(Get-ADReplicationPartnerMetadata -Target $env:COMPUTERNAME -Partition * | ForEach-Object { `+
		`@{partner=[string]$_.Partner; partition=[string]$_.Partition; result=[int]$_.LastReplicationResult; failures=[int]$_.ConsecutiveReplicationFailures; `+
		`success=$(if ($_.LastReplicationSuccess) { $_.LastReplicationSuccess.ToUniversalTime().ToString('o') } else { '' })} })`)
	if err != nil {
		return nil, err
	}
	return parseWinReplication(out)
}

func parseWinReplication(out []byte) ([]adLink, error) {
	var rows []struct {
		Partner   string `json:"partner"`
		Partition string `json:"partition"`
		Result    int    `json:"result"`
		Failures  int    `json:"failures"`
		Success   string `json:"success"`
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, errors.New("Antwort nicht lesbar")
	}
	links := make([]adLink, 0, len(rows))
	for _, r := range rows {
		l := adLink{Partner: r.Partner, Partition: r.Partition, Result: r.Result, Failures: r.Failures}
		if t, err := time.Parse(time.RFC3339Nano, r.Success); err == nil {
			l.Success = t
		}
		links = append(links, l)
	}
	return links, nil
}

// parseSambaShowrepl wertet „samba-tool drs showrepl --json“ aus (eingehende Verbindungen).
func parseSambaShowrepl(out []byte) ([]adLink, error) {
	var r struct {
		RepsFrom []map[string]any `json:"repsFrom"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, errors.New("Antwort nicht lesbar")
	}
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	links := make([]adLink, 0, len(r.RepsFrom))
	for _, m := range r.RepsFrom {
		if del, _ := m["is deleted"].(bool); del {
			continue
		}
		partner := str(m, "DSA")
		if partner == "" {
			partner = str(m, "NTDS DN")
		}
		fails, _ := m["consecutive failures"].(float64)
		l := adLink{Partner: partner, Partition: str(m, "NC dn"), Failures: int(fails)}
		if msg := str(m, "last attempt message"); l.Failures > 0 && msg != "" && !strings.Contains(msg, "successful") {
			l.Message = msg
		}
		links = append(links, l)
	}
	return links, nil
}

func adLastBackup(ctx context.Context) (at time.Time, never bool, err error) {
	if runtime.GOOS != "windows" {
		return time.Time{}, false, errors.New("bei Samba nicht ermittelbar – Sicherung z. B. mit „samba-tool domain backup“ als Backup-Task einrichten")
	}
	out, err := adPS(ctx, `$m = Get-ADReplicationAttributeMetadata -Object (Get-ADDomain).DistinguishedName -Server $env:COMPUTERNAME -Properties dSASignature; `+
		`if ($m -and $m.LastOriginatingChangeTime -and $m.Version -gt 1) { $m.LastOriginatingChangeTime.ToUniversalTime().ToString('o') } else { 'never' }`)
	if err != nil {
		return time.Time{}, false, errors.New("Sicherungsstand nicht lesbar: " + err.Error())
	}
	s := strings.TrimSpace(string(out))
	if s == "never" {
		return time.Time{}, true, nil
	}
	t, perr := time.Parse(time.RFC3339Nano, s)
	if perr != nil {
		return time.Time{}, false, errors.New("Sicherungsstand nicht lesbar: " + s)
	}
	return t, false, nil
}

func adTime(ctx context.Context) (adTimeInfo, error) {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("timedatectl"); err != nil {
			return adTimeInfo{}, errors.New("timedatectl nicht vorhanden")
		}
		out, err := exec.CommandContext(ctx, "timedatectl", "show", "-p", "NTPSynchronized", "--value").Output()
		if err != nil {
			return adTimeInfo{}, err
		}
		synced := strings.TrimSpace(string(out)) == "yes"
		return adTimeInfo{Synced: &synced}, nil
	}
	out, err := adPS(ctx, `$pdc = [string](Get-ADDomain).PDCEmulator; $self = [string][System.Net.Dns]::GetHostEntry($env:COMPUTERNAME).HostName; `+
		`$p = Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Services\W32Time\Parameters'; $off = ''; `+
		`if ($pdc -ne $self -and $pdc.Split('.')[0] -ne $env:COMPUTERNAME) { $off = [string](w32tm /stripchart /computer:$pdc /samples:1 /dataonly | Select-Object -Last 1) }; `+
		`@{pdc=$pdc; self=$self; type=[string]$p.Type; ntp=[string]$p.NtpServer; offset=$off} | ConvertTo-Json -Compress`)
	if err != nil {
		return adTimeInfo{}, err
	}
	return parseWinTime(out)
}

func parseWinTime(out []byte) (adTimeInfo, error) {
	var r struct {
		PDC, Self, Type, NTP, Offset string
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return adTimeInfo{}, errors.New("Antwort nicht lesbar")
	}
	short := func(h string) string { return strings.ToLower(strings.SplitN(h, ".", 2)[0]) }
	ti := adTimeInfo{PDC: r.PDC, Type: r.Type, NTPServer: r.NTP}
	ti.IsPDC = strings.EqualFold(r.PDC, r.Self) || short(r.PDC) == short(r.Self)
	if !ti.IsPDC {
		if off, ok := parseStripchart(r.Offset); ok {
			ti.Offset, ti.HasOffset = off, true
		} else {
			ti.OffsetErr = strings.TrimSpace(r.Offset)
		}
	}
	return ti, nil
}

// winADServices: NTDS, Netlogon, KDC und W32Time müssen laufen; die übrigen nur, wenn sie
// automatisch starten (DNS ist optional, DFSR bzw. das alte NtFrs je nach SYSVOL-Replikation).
var winADServices = []struct {
	name     string
	required bool
}{{"NTDS", true}, {"Netlogon", true}, {"Kdc", true}, {"W32Time", true}, {"DNS", false}, {"DFSR", false}, {"NtFrs", false}, {"ADWS", false}}

func adServices(ctx context.Context) ([]adService, error) {
	if runtime.GOOS != "windows" {
		return sambaServices(ctx), nil
	}
	names := make([]string, len(winADServices))
	for i, s := range winADServices {
		names[i] = "Name='" + s.name + "'"
	}
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
		`Get-WmiObject Win32_Service -Filter "`+strings.Join(names, " OR ")+`" | ForEach-Object { "$($_.Name)|$($_.State)|$($_.StartMode)" }`)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parseWinServices(string(out)), nil
}

func parseWinServices(out string) []adService {
	found := map[string][2]string{}
	for _, line := range strings.Split(out, "\n") {
		p := strings.Split(strings.TrimSpace(line), "|")
		if len(p) == 3 {
			found[strings.ToLower(p[0])] = [2]string{p[1], p[2]}
		}
	}
	var svcs []adService
	for _, s := range winADServices {
		f, ok := found[strings.ToLower(s.name)]
		if !ok {
			if s.required {
				svcs = append(svcs, adService{Name: s.name, Required: true})
			}
			continue
		}
		svcs = append(svcs, adService{Name: s.name, State: f[0], Start: f[1], Required: s.required})
	}
	return svcs
}

func sambaServices(ctx context.Context) []adService {
	if runtime.GOOS == "freebsd" {
		err := exec.CommandContext(ctx, "service", "samba_server", "status").Run()
		return []adService{{Name: "samba_server", State: map[bool]string{true: "active", false: "inactive"}[err == nil], Required: true}}
	}
	for _, unit := range []string{"samba-ad-dc", "samba"} {
		out, _ := exec.CommandContext(ctx, "systemctl", "is-active", unit).Output()
		if st := strings.TrimSpace(string(out)); st == "active" {
			return []adService{{Name: unit, State: st, Required: true}}
		}
	}
	return []adService{{Name: "samba-ad-dc", State: "inactive", Required: true}}
}
