package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// monInfo ist ein Bildschirm des Geräts, wie der Agent ihn im Desktopnamen meldet.
type monInfo struct {
	W       int  `json:"w"`
	H       int  `json:"h"`
	Primary bool `json:"primary"`
}

// parseMonitors liest „Roster {"monitors":[…],"current":n}“. ok=false bei älteren Agents.
func parseMonitors(name string) ([]monInfo, int, bool) {
	i := strings.IndexByte(name, '{')
	if i < 0 {
		return nil, 0, false
	}
	var v struct {
		Monitors []monInfo `json:"monitors"`
		Current  int       `json:"current"`
	}
	if json.Unmarshal([]byte(name[i:]), &v) != nil || len(v.Monitors) == 0 {
		return nil, 0, false
	}
	return v.Monitors, v.Current, true
}

// allowAll: „Alle Monitore“ nur mit mehreren Monitoren bekannter Größe (nicht Wayland).
func allowAll(m []monInfo) bool {
	if len(m) < 2 {
		return false
	}
	for _, x := range m {
		if x.W <= 0 {
			return false
		}
	}
	return true
}

// nextMonitor schaltet reihum: 1, 2, …, N, dann „alle“ (0), falls möglich.
func nextMonitor(m []monInfo, cur int) (int, bool) {
	if len(m) < 2 {
		return cur, false
	}
	switch {
	case cur == 0:
		return 1, true
	case cur < len(m):
		return cur + 1, true
	case allowAll(m):
		return 0, true
	default:
		return 1, true
	}
}

func monitorLabel(m []monInfo, cur int) string {
	switch {
	case len(m) == 0:
		return "Monitor: –"
	case cur == 0:
		return "Monitor: alle"
	default:
		return fmt.Sprintf("Monitor: %d/%d", cur, len(m))
	}
}
