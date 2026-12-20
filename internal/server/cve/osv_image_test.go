package cve

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestImageEcosystem(t *testing.T) {
	cases := [][4]string{
		{"alpine", "3.20.3", "apk", "Alpine:v3.20"},
		{"debian", "12", "dpkg", "Debian:12"},
		{"ubuntu", "24.04", "dpkg", "Ubuntu:24.04"},
		{"rocky", "9.4", "rpm", "Rocky Linux:9"},
		{"", "", "apk", "Alpine"},
		{"", "", "dpkg", "Debian"},
		{"fedora", "40", "rpm", ""},
	}
	for _, c := range cases {
		if got := ImageEcosystem(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%v: %q", c, got)
		}
	}
}

func TestFixedAndUrgencyPerRelease(t *testing.T) {
	var d osvDetail
	js := `{"affected":[
	 {"package":{"ecosystem":"Debian:12","name":"curl"},"ranges":[{"events":[{"introduced":"0"}]}],"ecosystem_specific":{"urgency":"not yet assigned"}},
	 {"package":{"ecosystem":"Debian:13","name":"curl"},"ranges":[{"events":[{"introduced":"0"}]}],"ecosystem_specific":{"urgency":"unimportant"}},
	 {"package":{"ecosystem":"Debian:14","name":"curl"},"ranges":[{"events":[{"introduced":"0"},{"fixed":"8.21.0~rc2-1"}]}]},
	 {"package":{"ecosystem":"Alpine:v3.20","name":"openssh"},"ranges":[{"events":[{"introduced":"0"},{"fixed":"9.7_p1-r4"}]}]}]}`
	if err := json.Unmarshal([]byte(js), &d); err != nil {
		t.Fatal(err)
	}
	if f := d.fixedFor("curl", "Debian:13"); f != "" {
		t.Fatalf("Debian 13 hat keinen Fix, bekam %q", f)
	}
	if f := d.fixedFor("curl", "Debian:14"); f != "8.21.0~rc2-1" {
		t.Fatal(f)
	}
	if f := d.fixedFor("curl", "Debian"); f != "8.21.0~rc2-1" { // unversioniert: erster Treffer (Host-Scans)
		t.Fatal(f)
	}
	if f := d.fixedFor("openssh", "Alpine:v3.21"); f != "9.7_p1-r4" { // kein Eintrag für das Release: erster Treffer
		t.Fatal(f)
	}
	if u := d.urgencyFor("curl", "Debian:13"); u != "LOW" {
		t.Fatal(u)
	}
	if u := d.urgencyFor("curl", "Debian:12"); u != "" {
		t.Fatal(u)
	}
	if urgencyLevel("low**") != "LOW" || urgencyLevel("high*") != "HIGH" || urgencyLevel("end-of-life") != "" {
		t.Fatal("urgencyLevel")
	}
}

func TestHostEcosystem(t *testing.T) {
	cases := [][3]string{
		{"debian", "13.2", "Debian:13"},
		{"debian", "12", "Debian:12"},
		{"debian", "trixie/sid", "Debian"},
		{"ubuntu", "24.04", "Ubuntu:24.04:LTS"},
		{"ubuntu", "24.10", "Ubuntu:24.10"},
		{"ubuntu", "22.04", "Ubuntu:22.04:LTS"},
		{"ubuntu", "", ""}, // geändert: vorher "Ubuntu" (dieselbe Falle wie bei Mint)
		{"linuxmint", "22.3", "Ubuntu:24.04:LTS"},
		{"linuxmint", "21.1", "Ubuntu:22.04:LTS"},
		{"linuxmint", "7", "Debian:13"}, // LMDE 7 „Gigi“ — verifiziert per Wegwerf-VM
		{"rocky", "9.4", "Rocky Linux:9"},
		{"rhel", "9", ""},
		{"windows", "10", ""},
	}
	for _, c := range cases {
		if got := Ecosystem(c[0], c[1]); got != c[2] {
			t.Errorf("%v: %q", c, got)
		}
	}
	if !ecoMatch("Ubuntu:24.04:LTS", "Ubuntu:24.04") || ecoMatch("Debian:12", "Debian:1") || !ecoMatch("Debian:13", "Debian:13") {
		t.Error("ecoMatch")
	}
}

func TestEcosystemForDevice(t *testing.T) {
	type tc struct {
		os, osVersion, osID, osIDLike, osBaseCodename string
		want                                          string
	}
	for _, c := range []tc{
		{os: "linuxmint", osVersion: "22.3", want: "Ubuntu:24.04:LTS"}, // Legacy-Pfad, kein osID
		{osID: "linuxmint", osVersion: "22.3", want: "Ubuntu:24.04:LTS"},
		// Pop!_OS: osID unbekannt, aber ID_LIKE=ubuntu + Basis-Codename "noble".
		{osID: "pop", osIDLike: "ubuntu debian", osBaseCodename: "noble", want: "Ubuntu:24.04:LTS"},
		// Raspbian: ID_LIKE=debian + Basis-Codename "bookworm".
		{osID: "raspbian", osIDLike: "debian", osBaseCodename: "bookworm", want: "Debian:12"},
		// Bekanntes Ökosystem über osID gewinnt immer gegen ID_LIKE/Basis-Codename.
		{os: "debian", osVersion: "12", osID: "raspbian", osIDLike: "debian", osBaseCodename: "trixie", want: "Debian:12"},
		// Kein ID_LIKE-Hinweis auf Ubuntu/Debian → weiterhin kein Ökosystem.
		{osID: "fedora", osVersion: "41", want: ""},
		{osID: "arch", osIDLike: "", osBaseCodename: "", want: ""},
	} {
		if got := EcosystemForDevice(c.os, c.osVersion, c.osID, c.osIDLike, c.osBaseCodename); got != c.want {
			t.Errorf("%+v: got %q, want %q", c, got, c.want)
		}
	}
}

func TestBaseCodenameEcosystem(t *testing.T) {
	cases := [][2]string{
		{"noble", "Ubuntu:24.04:LTS"},
		{"jammy", "Ubuntu:22.04:LTS"},
		{"oracular", "Ubuntu:24.10"},
		{"trixie", "Debian:13"},
		{"bookworm", "Debian:12"},
		{"unknown-codename", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := baseCodenameEcosystem(c[0]); got != c[1] {
			t.Errorf("%q: got %q, want %q", c[0], got, c[1])
		}
	}
}

// failTransport lässt jeden Request fehlschlagen: Scan mit leerem Ökosystem darf keine
// HTTP-Anfrage auslösen.
type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Fatal("Scan mit leerem Ökosystem hat eine HTTP-Anfrage ausgelöst")
	return nil, nil
}

func TestScanEmptyEcosystemNoRequest(t *testing.T) {
	client := &http.Client{Transport: failTransport{t: t}}
	vulns, err := Scan(context.Background(), client, []SW{{Name: "curl", Version: "8.0.0"}}, "")
	if err != nil || vulns != nil {
		t.Errorf("Scan mit leerem Ökosystem: vulns=%v err=%v, erwartet nil/nil", vulns, err)
	}
}
