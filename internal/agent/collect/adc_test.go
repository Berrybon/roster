package collect

import (
	"reflect"
	"testing"

	"github.com/boonkerz/roster/internal/shared"
)

func TestSambaDC(t *testing.T) {
	if !sambaIsADDC("[global]\n\tnetbios name = DC1\n\tserver role = active directory domain controller\n") {
		t.Error("AD-DC nicht erkannt")
	}
	if sambaIsADDC("[global]\n  server role = standalone server\n# server role = active directory domain controller\n") || sambaIsADDC("") {
		t.Error("kein DC falsch erkannt")
	}
	info := "Forest           : samdom.example.com\nDomain           : samdom.example.com\nNetbios domain   : SAMDOM\nDC name          : dc1.samdom.example.com\nDC netbios name  : DC1\nServer site      : Default-First-Site-Name\nClient site      : Default-First-Site-Name\n"
	d := &shared.DCInfo{}
	nb := parseSambaDomainInfo(info, d)
	if nb != "DC1" || d.Domain != "samdom.example.com" || d.Site != "Default-First-Site-Name" {
		t.Errorf("%q %+v", nb, d)
	}
	fsmo := "SchemaMasterRole owner: CN=NTDS Settings,CN=DC1,CN=Servers,CN=Default-First-Site-Name,CN=Sites,CN=Configuration,DC=samdom,DC=example,DC=com\n" +
		"PdcEmulationMasterRole owner: CN=NTDS Settings,CN=DC1,CN=Servers,CN=X\n" +
		"RidAllocationMasterRole owner: CN=NTDS Settings,CN=DC2,CN=Servers,CN=X\n" +
		"DomainDnsZonesMasterRole owner: CN=NTDS Settings,CN=DC1,CN=Servers,CN=X\n"
	if got := parseSambaFSMO(fsmo, "dc1"); !reflect.DeepEqual(got, []string{"SchemaMaster", "PDCEmulator"}) {
		t.Errorf("fsmo %v", got)
	}
}

func TestWinDCJSON(t *testing.T) {
	d := parseWinDCJSON([]byte(`{"domain":"corp.local","forest":"corp.local","site":"HH","roles":"PDCEmulator","gc":true,"ro":false}`))
	if d.Domain != "corp.local" || !reflect.DeepEqual(d.Roles, []string{"PDCEmulator"}) || !d.GlobalCatalog {
		t.Errorf("%+v", d)
	}
	d = parseWinDCJSON([]byte(`{"domain":"corp.local","roles":["SchemaMaster","RIDMaster"]}`))
	if len(d.Roles) != 2 {
		t.Errorf("%+v", d)
	}
	d = parseWinDCJSON([]byte(`{"domain":"corp.local","error":"Das Modul wurde nicht geladen"}`))
	if d.Error == "" || d.Kind != "windows" {
		t.Errorf("%+v", d)
	}
}
