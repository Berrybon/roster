package policy

import (
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

func TestADReplication(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	c := shared.CheckSpec{ID: "r", Config: map[string]any{"max_age_hours": 24.0}}
	links, err := parseWinReplication([]byte(`[{"partner":"CN=NTDS Settings,CN=DC2,CN=Servers,CN=HH,CN=Sites,CN=Configuration,DC=corp,DC=local","partition":"DC=corp,DC=local","result":0,"failures":0,"success":"2026-12-23T11:50:00.0000000Z"}]`))
	if err != nil || len(links) != 1 {
		t.Fatalf("%v %v", links, err)
	}
	if r := evalADReplication(c, links, now); r.Status != "passing" || !strings.Contains(r.Output, "DC2") {
		t.Errorf("ok: %+v", r)
	}
	links[0].Success = now.Add(-30 * time.Hour)
	if r := evalADReplication(c, links, now); r.Status != "failing" {
		t.Errorf("zu alt: %+v", r)
	}
	links[0].Result, links[0].Failures = 1722, 3
	if r := evalADReplication(c, links, now); r.Status != "failing" || !strings.Contains(r.Output, "1722") {
		t.Errorf("Fehler: %+v", r)
	}
	if r := evalADReplication(c, nil, now); r.Status != "passing" {
		t.Errorf("einziger DC: %+v", r)
	}
	samba, err := parseSambaShowrepl([]byte(`{"repsFrom":[{"NC dn":"DC=samdom,DC=example,DC=com","DSA":"Default-First-Site-Name\\DC2","consecutive failures":2,"last attempt message":"WERR_BADFILE"},{"NC dn":"CN=Configuration,DC=samdom","DSA":"Default-First-Site-Name\\DC2","consecutive failures":0,"last attempt message":"was successful"}],"repsTo":[]}`))
	if err != nil || len(samba) != 2 {
		t.Fatalf("%v %v", samba, err)
	}
	if r := evalADReplication(c, samba, now); r.Status != "failing" || !strings.Contains(r.Output, "DC2 / DC=samdom") || !strings.Contains(r.Output, "WERR_BADFILE") {
		t.Errorf("samba: %+v", r)
	}
}

func TestADBackupTimeServices(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	c := shared.CheckSpec{ID: "b"}
	if r := evalADBackup(c, now.Add(-3*24*time.Hour), false, now); r.Status != "passing" {
		t.Errorf("frisch: %+v", r)
	}
	if r := evalADBackup(c, now.Add(-10*24*time.Hour), false, now); r.Status != "failing" {
		t.Errorf("alt: %+v", r)
	}
	if r := evalADBackup(c, time.Time{}, true, now); r.Status != "failing" {
		t.Errorf("nie: %+v", r)
	}

	ti, err := parseWinTime([]byte(`{"pdc":"DC1.corp.local","self":"dc2.corp.local","type":"NT5DS","ntp":"","offset":"12:00:01, -00.4521000s"}`))
	if err != nil || ti.IsPDC || !ti.HasOffset || ti.Offset > -0.45 {
		t.Fatalf("%+v %v", ti, err)
	}
	if r := evalADTime(c, ti); r.Status != "passing" {
		t.Errorf("klein: %+v", r)
	}
	ti.Offset = 400
	if r := evalADTime(c, ti); r.Status != "failing" {
		t.Errorf("groß: %+v", r)
	}
	pdc, _ := parseWinTime([]byte(`{"pdc":"DC1.corp.local","self":"DC1.corp.local","type":"NT5DS","ntp":"time.windows.com,0x8","offset":""}`))
	if r := evalADTime(c, pdc); !pdc.IsPDC || r.Status != "failing" {
		t.Errorf("PDC ohne NTP: %+v %+v", pdc, r)
	}
	pdc.Type = "NTP"
	if r := evalADTime(c, pdc); r.Status != "passing" {
		t.Errorf("PDC mit NTP: %+v", r)
	}
	bad, _ := parseWinTime([]byte(`{"pdc":"DC1.corp.local","self":"dc2.corp.local","type":"NT5DS","offset":"Fehler: 0x800705B4"}`))
	if r := evalADTime(c, bad); r.Status != "unknown" {
		t.Errorf("nicht messbar: %+v", r)
	}

	svcs := parseWinServices("NTDS|Running|Auto\r\nNetlogon|Running|Auto\r\nKdc|Running|Auto\r\nW32Time|Running|Auto\r\nDNS|Stopped|Auto\r\nNtFrs|Stopped|Disabled\r\n")
	r := evalADServices(c, svcs)
	if r.Status != "failing" || !strings.Contains(r.Output, "DNS") || strings.Contains(r.Output, "NtFrs") {
		t.Errorf("DNS gestoppt: %+v", r)
	}
	svcs = parseWinServices("NTDS|Running|Auto\nNetlogon|Running|Auto\nW32Time|Running|Auto\n")
	if r := evalADServices(c, svcs); r.Status != "failing" || !strings.Contains(r.Output, "Kdc (fehlt)") {
		t.Errorf("Kdc fehlt: %+v", r)
	}
}
