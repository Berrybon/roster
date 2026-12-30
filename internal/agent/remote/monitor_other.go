//go:build !windows

package remote

// localMonitors: ohne plattformweite Ermittlung – die Liste liefert die Quelle selbst
// (X11/Wayland), sonst bleibt die Auswahl beim Standard.
func localMonitors() []monitorInfo { return nil }
