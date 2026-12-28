package remote

import "runtime"

// sasOnKeys: Nur Windows kennt die Secure Attention Sequence; anderswo gehen
// Strg+Alt+Entf normal als Tasten durch.
var sasOnKeys = runtime.GOOS == "windows"

// cadDetector erkennt Strg+Alt+Entf in einem Strom von RFB-KeyEvents.
type cadDetector struct {
	ctrl, alt int // Anzahl gedrückter linker/rechter Tasten
}

// key verarbeitet ein KeyEvent und meldet true, wenn Entf bei gehaltenem
// Strg+Alt gedrückt wurde: Dann ist die SAS auszulösen und die Taste zu schlucken.
func (c *cadDetector) key(down bool, ks uint32) bool {
	switch ks {
	case 0xffe3, 0xffe4: // Control L/R
		c.ctrl = count(c.ctrl, down)
	case 0xffe9, 0xffea: // Alt L/R
		c.alt = count(c.alt, down)
	case 0xffff, 0xff9f: // Delete / KP_Delete
		return down && c.ctrl > 0 && c.alt > 0
	}
	return false
}

func count(n int, down bool) int {
	if down {
		return min(n+1, 2)
	}
	return max(n-1, 0)
}
