package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// failover baut Verbindungen zum Server auf und weicht bei Ausfall aus:
//  1. Hauptadresse über den System-DNS,
//  2. kann der System-DNS den Namen nicht auflösen: über die Ersatz-DNS-Server,
//  3. danach die weiteren Adressen (je wieder mit DNS-Ausweichen).
//
// Das Zertifikat wird bei der Hauptadresse und bei IP-Ersatzadressen gegen den
// Hauptnamen geprüft, bei Ersatz-Hostnamen gegen diesen Namen. Der HTTP-Host-Header
// bleibt der Hauptname.
type failover struct {
	primaryHost, primaryPort string
	tlsCfg                   *tls.Config
	dialTimeout              time.Duration

	mu    sync.RWMutex
	addrs []endpoint // Ersatzadressen
	dns   []string   // "ip:port"
	// sticky: zuletzt funktionierende Ersatzadresse; solange die Hauptadresse
	// kürzlich gescheitert ist, wird sie zuerst versucht.
	sticky      int // -1 = keine
	primaryFail time.Time
}

type endpoint struct{ host, port, sni string }

// retryPrimaryAfter: so lange nach einem Fehlschlag der Hauptadresse geht es direkt
// über die zuletzt funktionierende Ersatzadresse.
const retryPrimaryAfter = 5 * time.Minute

func newFailover(host, port string, tlsCfg *tls.Config) *failover {
	return &failover{primaryHost: host, primaryPort: port, tlsCfg: tlsCfg, dialTimeout: 10 * time.Second, sticky: -1}
}

// set übernimmt neue Ersatzadressen ("host", "host:port") und DNS-Server ("ip[:port]").
func (f *failover) set(addrs, dns []string) {
	var eps []endpoint
	for _, a := range addrs {
		host, port := strings.TrimSpace(a), f.primaryPort
		if h, p, err := net.SplitHostPort(host); err == nil {
			host, port = h, p
		}
		host = strings.Trim(host, "[]")
		if host == "" {
			continue
		}
		sni := host
		if net.ParseIP(host) != nil {
			sni = f.primaryHost
		}
		eps = append(eps, endpoint{host: host, port: port, sni: sni})
	}
	var ns []string
	for _, d := range dns {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(d); err != nil {
			d = net.JoinHostPort(strings.Trim(d, "[]"), "53")
		}
		ns = append(ns, d)
	}
	f.mu.Lock()
	f.addrs, f.dns, f.sticky = eps, ns, -1
	f.mu.Unlock()
}

// candidates liefert die Reihenfolge der Versuche (Index -1 = Hauptadresse).
func (f *failover) candidates() ([]int, []endpoint, []string) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	order := []int{-1}
	for i := range f.addrs {
		order = append(order, i)
	}
	if f.sticky >= 0 && f.sticky < len(f.addrs) && time.Since(f.primaryFail) < retryPrimaryAfter {
		order = append([]int{f.sticky}, without(order, f.sticky)...)
	}
	return order, f.addrs, f.dns
}

func without(xs []int, v int) []int {
	var out []int
	for _, x := range xs {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func (f *failover) result(idx int, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case idx == -1 && err == nil:
		f.sticky = -1
	case idx == -1:
		f.primaryFail = time.Now()
	case err == nil:
		f.sticky = idx
	}
}

// isPrimary meldet, ob addr (host:port aus der Anfrage) die Hauptadresse ist.
func (f *failover) isPrimary(addr string) bool {
	h, p, err := net.SplitHostPort(addr)
	return err == nil && strings.EqualFold(h, f.primaryHost) && p == f.primaryPort
}

// DialContext für http:// (ohne TLS).
func (f *failover) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if !f.isPrimary(addr) {
		return f.dialHost(ctx, network, addr, nil)
	}
	return f.each(ctx, func(ep endpoint, dns []string) (net.Conn, error) {
		return f.dialHost(ctx, network, net.JoinHostPort(ep.host, ep.port), dns)
	})
}

// DialTLSContext für https://: TCP über die Kandidaten, dann TLS-Handshake mit passendem SNI.
func (f *failover) DialTLSContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if !f.isPrimary(addr) {
		h, _, _ := net.SplitHostPort(addr)
		return f.handshake(ctx, network, addr, h, nil)
	}
	return f.each(ctx, func(ep endpoint, dns []string) (net.Conn, error) {
		return f.handshake(ctx, network, net.JoinHostPort(ep.host, ep.port), ep.sni, dns)
	})
}

func (f *failover) each(ctx context.Context, try func(endpoint, []string) (net.Conn, error)) (net.Conn, error) {
	order, addrs, dns := f.candidates()
	var errs []error
	for _, i := range order {
		ep := endpoint{host: f.primaryHost, port: f.primaryPort, sni: f.primaryHost}
		if i >= 0 {
			ep = addrs[i]
		}
		c, err := try(ep, dns)
		f.result(i, err)
		if err == nil {
			return c, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", net.JoinHostPort(ep.host, ep.port), err))
		if ctx.Err() != nil {
			break
		}
	}
	if len(errs) == 1 {
		return nil, errors.Unwrap(errs[0])
	}
	return nil, errors.Join(errs...)
}

func (f *failover) handshake(ctx context.Context, network, addr, sni string, dns []string) (net.Conn, error) {
	raw, err := f.dialHost(ctx, network, addr, dns)
	if err != nil {
		return nil, err
	}
	cfg := f.tlsCfg.Clone()
	cfg.ServerName = sni
	cfg.NextProtos = []string{"http/1.1"}
	tc := tls.Client(raw, cfg)
	hctx, cancel := context.WithTimeout(ctx, f.dialTimeout)
	defer cancel()
	if err := tc.HandshakeContext(hctx); err != nil {
		raw.Close()
		return nil, err
	}
	return tc, nil
}

// dialHost verbindet über den System-DNS; scheitert die Namensauflösung und sind
// Ersatz-DNS-Server gesetzt, wird der Name dort aufgelöst und jede Adresse versucht.
func (f *failover) dialHost(ctx context.Context, network, addr string, dns []string) (net.Conn, error) {
	d := &net.Dialer{Timeout: f.dialTimeout, KeepAlive: 30 * time.Second}
	c, err := d.DialContext(ctx, network, addr)
	if err == nil || len(dns) == 0 {
		return c, err
	}
	var dnsErr *net.DNSError
	if !errors.As(err, &dnsErr) {
		return nil, err
	}
	host, port, _ := net.SplitHostPort(addr)
	ips, lerr := lookupVia(ctx, host, dns, f.dialTimeout)
	if lerr != nil {
		return nil, fmt.Errorf("%w (Ersatz-DNS: %v)", err, lerr)
	}
	var last error
	for _, ip := range ips {
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip, port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, last
}

// lookupVia löst host über die angegebenen Nameserver auf (der Reihe nach).
func lookupVia(ctx context.Context, host string, servers []string, timeout time.Duration) ([]string, error) {
	var last error
	for _, srv := range servers {
		srv := srv
		r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: timeout}
			return d.DialContext(ctx, network, srv)
		}}
		lctx, cancel := context.WithTimeout(ctx, timeout)
		ips, err := r.LookupHost(lctx, host)
		cancel()
		if err == nil && len(ips) > 0 {
			return ips, nil
		}
		last = err
	}
	if last == nil {
		last = errors.New("keine Adresse")
	}
	return nil, last
}
