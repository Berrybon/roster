// Package netguard prüft Ziele ausgehender Verbindungen des Servers. Der Server steht
// meist im internen Netz; ohne Prüfung könnten Nutzer mit Einstellungsrechten oder ein
// manipulierter Agent ihn interne Dienste ansprechen lassen (SSRF).
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"syscall"
)

// cgnat (100.64.0.0/10) gilt ebenfalls als intern.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Internal: kein öffentlich routbares Ziel (privat, Loopback, link-local, CGNAT, ULA,
// unspezifiziert, Multicast).
func Internal(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() || cgnat.Contains(a)
}

// AlwaysBlocked: Ziele, die eine Benachrichtigung nie legitim braucht – link-local
// (darunter Cloud-Metadaten 169.254.169.254), unspezifiziert, Multicast.
func AlwaysBlocked(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsInterfaceLocalMulticast() ||
		a.IsMulticast() || a.IsUnspecified()
}

// List ist eine Positivliste interner Netze (CIDR oder einzelne IPs).
type List []netip.Prefix

// ParseList liest CIDR-/IP-Einträge; ungültige Einträge liefern einen Fehler.
func ParseList(items []string) (List, error) {
	var out List
	for _, v := range items {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if p, err := netip.ParsePrefix(v); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(v)
		if err != nil {
			return nil, fmt.Errorf("ungültiger eintrag %q", v)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

// Contains: die Adresse liegt in einem der Netze.
func (l List) Contains(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range l {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ErrInternal meldet ein internes Ziel, das nicht freigegeben ist.
var ErrInternal = errors.New("internes ziel nicht freigegeben")

// Resolve löst einen Host (Name oder IP) auf.
func Resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if a, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{a.Unmap()}, nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for i := range ips {
		ips[i] = ips[i].Unmap()
	}
	return ips, nil
}

// CheckHost: alle Adressen des Hosts sind öffentlich oder stehen in allow. Nicht
// auflösbare Hosts gelten als ok (der Versand scheitert dann ohnehin).
func CheckHost(ctx context.Context, host string, allow List) error {
	addrs, err := Resolve(ctx, host)
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if Internal(a) && !allow.Contains(a) {
			return fmt.Errorf("%w: %s (%s)", ErrInternal, host, a)
		}
	}
	return nil
}

// SafeControl ist ein net.Dialer.Control, das AlwaysBlocked-Ziele beim tatsächlichen
// Verbindungsaufbau abweist – auch wenn ein Name später anders auflöst (DNS-Rebinding).
func SafeControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if AlwaysBlocked(a) {
		return fmt.Errorf("ziel %s gesperrt (link-local/multicast)", a)
	}
	return nil
}
