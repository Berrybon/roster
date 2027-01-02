package collect

import "testing"

func TestDecodeAVState(t *testing.T) {
	for state, want := range map[int][2]bool{
		0x061100: {true, true},   // aktiv, aktuell
		0x061110: {true, false},  // aktiv, veraltet
		0x060100: {false, true},  // aus
		0x041000: {true, true},   // Drittanbieter, aktiv
		0x051000: {true, true},
		0x040000: {false, true},
	} {
		en, up := decodeAVState(state)
		if en != want[0] || up != want[1] {
			t.Errorf("%#x: %v %v", state, en, up)
		}
	}
}

func TestPickAV(t *testing.T) {
	def := &AVStatus{Product: "Windows Defender", Enabled: false, SignatureAge: 3}
	// Fremdprodukt aktiv: es zählt, Defender ist dann abgeschaltet.
	got := pickAV([]AVProduct{{Name: "Windows Defender"}, {Name: "ESET Security", Enabled: true, UpToDate: true}}, def)
	if got.Product != "ESET Security" || !got.Enabled || got.SignatureAge != -1 || got.UpToDate == nil || !*got.UpToDate || len(got.Products) != 2 {
		t.Fatalf("fremd: %+v", got)
	}
	// Nur Defender aktiv: Defender-Daten.
	def.Enabled = true
	got = pickAV([]AVProduct{{Name: "Windows Defender", Enabled: true, UpToDate: true}}, def)
	if got.Product != "Windows Defender" || got.SignatureAge != 3 || len(got.Products) != 1 {
		t.Fatalf("defender: %+v", got)
	}
	// Server ohne Sicherheitscenter: nur Defender.
	if got = pickAV(nil, def); got.Product != "Windows Defender" {
		t.Fatalf("server: %+v", got)
	}
}
