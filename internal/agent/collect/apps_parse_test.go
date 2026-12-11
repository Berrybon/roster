package collect

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseWingetUpgradeEN(t *testing.T) {
	out := "\r   - \r   \\ \r" +
		"Name                              Id                         Version       Available     Source\r\n" +
		"------------------------------------------------------------------------------------------------\r\n" +
		"Google Chrome                     Google.Chrome              120.0.6099.71 131.0.6778.86 winget\r\n" +
		"Mozilla Firefox (x64 de)          Mozilla.Firefox.de         121.0         133.0         winget\r\n" +
		"7-Zip 22.01 (x64)                 7zip.7zip                  22.01         24.08         winget\r\n" +
		"3 upgrades available.\r\n" +
		"\r\n" +
		"The following packages have an upgrade available, but require explicit targeting for upgrade:\r\n" +
		"Name      Id            Version Available Source\r\n" +
		"-----------------------------------------------\r\n" +
		"Zoom      Zoom.Zoom     5.0     6.0       winget\r\n"
	got := parseWingetUpgrade(out)
	if len(got) != 3 {
		t.Fatalf("%d Einträge: %+v", len(got), got)
	}
	if got[0].ID != "Google.Chrome" || got[0].Version != "120.0.6099.71" || got[0].Available != "131.0.6778.86" || got[0].Name != "Google Chrome" {
		t.Errorf("chrome: %+v", got[0])
	}
	if got[1].Name != "Mozilla Firefox (x64 de)" || got[1].ID != "Mozilla.Firefox.de" {
		t.Errorf("firefox: %+v", got[1])
	}
}

func TestParseWingetUpgradeDE(t *testing.T) {
	row := func(a, b, c, d, e string) string { return fmt.Sprintf("%-25s%-20s%-9s%-10s%s\n", a, b, c, d, e) }
	out := row("Name", "ID", "Version", "Verfügbar", "Quelle") +
		strings.Repeat("-", 70) + "\n" +
		row("Notepad++ (64-bit x64)", "Notepad++.Notepad++", "8.5.8", "8.7.4", "winget") +
		row("Adobe Acrobat Reader DC…", "Adobe.Acrobat.Rea…", "23.006", "24.004", "winget") +
		"2 Aktualisierungen verfügbar.\n"
	got := parseWingetUpgrade(out)
	// Die zweite Zeile hat eine gekürzte ID (…) – die lässt sich nicht gezielt
	// aktualisieren und wird ausgelassen.
	if len(got) != 1 || got[0].ID != "Notepad++.Notepad++" || got[0].Available != "8.7.4" || got[0].Name != "Notepad++ (64-bit x64)" {
		t.Fatalf("%+v", got)
	}
}

func TestParseWingetUpgradeNone(t *testing.T) {
	if got := parseWingetUpgrade("No installed package found matching input criteria.\n"); got != nil {
		t.Fatalf("%+v", got)
	}
}

func TestParseChocoOutdated(t *testing.T) {
	out := "Chocolatey v2.2.2\ngooglechrome|120.0|131.0|false\nvlc|3.0.18|3.0.21|true\n--config|1|2|false\n"
	got := parseChocoOutdated(out)
	if len(got) != 1 || got[0].ID != "googlechrome" || got[0].Available != "131.0" {
		t.Fatalf("%+v", got)
	}
}

func TestParseWingetList(t *testing.T) {
	out := "\r  - \r  \\ \rName                       ID                         Version   Quelle\n" +
		"--------------------------------------------------------------------------\n" +
		"Mozilla Firefox (x64 de)   Mozilla.Firefox.de         133.0     winget\n" +
		"QEMU Guest Agent           ARP\\Machine\\X64\\{12AB}       108.0\n" +
		"Sehr langer Programmname   Vendor.VeryLongPackageIde…  1.0\n"
	got := parseWingetList(out)
	if len(got) != 1 || got[0].ID != "Mozilla.Firefox.de" || got[0].Name != "Mozilla Firefox (x64 de)" || got[0].Version != "133.0" {
		t.Fatalf("%+v", got)
	}
	ch := parseChocoList("Chocolatey v2.3.0\nvirtio-drivers|0.1.262\n7zip|24.8.0\n2 packages installed.\n")
	if len(ch) != 2 || ch[0].ID != "virtio-drivers" || ch[1].Version != "24.8.0" {
		t.Fatalf("choco %+v", ch)
	}
}
