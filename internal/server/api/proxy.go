package api

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/boonkerz/roster/internal/server/netguard"
)

// defaultTrustedProxies gilt, wenn trusted_proxies leer ist: Loopback und private
// Netze – ein Proxy auf demselben Host oder per Docker-Bridge/LAN. Wer den Port auch
// aus dem LAN erreichbar macht, sollte trusted_proxies auf die Proxy-Adresse eingrenzen.
var defaultTrustedProxies = []string{
	"127.0.0.0/8", "::1/128",
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7", "fe80::/10",
}

// proxyNets liefert die geparsten vertrauten Proxy-Netze (einmalig berechnet).
func (s *Server) proxyNets() []netip.Prefix {
	s.proxyOnce.Do(func() {
		list := s.cfg.TrustedProxies
		if len(list) == 0 {
			list = defaultTrustedProxies
		}
		for _, v := range list {
			v = strings.TrimSpace(v)
			if p, err := netip.ParsePrefix(v); err == nil {
				s.proxyPrefixes = append(s.proxyPrefixes, p.Masked())
			} else if a, err := netip.ParseAddr(v); err == nil {
				a = a.Unmap()
				s.proxyPrefixes = append(s.proxyPrefixes, netip.PrefixFrom(a, a.BitLen()))
			} else if s.log != nil {
				s.log.Warn("trusted_proxies: eintrag ignoriert", "wert", v)
			}
		}
	})
	return s.proxyPrefixes
}

func (s *Server) isTrustedProxy(ip string) bool {
	a, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range s.proxyNets() {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func remoteHost(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// fromTrustedProxy: nur dann dürfen X-Forwarded-*-Header ausgewertet werden –
// BehindProxy ist gesetzt und die Verbindung kommt von einem vertrauten Proxy.
func (s *Server) fromTrustedProxy(r *http.Request) bool {
	return s.cfg.BehindProxy && s.isTrustedProxy(remoteHost(r))
}

// clientIP ermittelt die Client-IP. Hinter einem vertrauten Reverse-Proxy zählt der
// rechteste X-Forwarded-For-Eintrag, der selbst kein vertrauter Proxy ist: der linke
// Teil der Liste kommt vom Client und ist frei fälschbar, nur die rechts vom Proxy
// angehängten Einträge stimmen. So lassen sich Audit-Log und IP-Sperren nicht täuschen.
func (s *Server) clientIP(r *http.Request) string {
	remote := remoteHost(r)
	if !s.fromTrustedProxy(r) {
		return remote
	}
	var hops []string
	for _, h := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(h, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		h := strings.TrimSpace(hops[i])
		if _, err := netip.ParseAddr(h); err != nil {
			break // unlesbarer Eintrag: nicht weiter nach links vertrauen
		}
		if !s.isTrustedProxy(h) {
			return h
		}
		remote = h
	}
	return remote
}

// internalTargets liefert die freigegebenen internen Netze (internal_targets).
func (s *Server) internalTargets() netguard.List {
	s.internalOnce.Do(func() {
		l, err := netguard.ParseList(s.cfg.InternalTargets)
		if err != nil && s.log != nil {
			s.log.Warn("internal_targets ungültig – ignoriert", "err", err)
		}
		s.internalList = l
	})
	return s.internalList
}
