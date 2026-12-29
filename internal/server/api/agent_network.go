package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

// Schlüssel in app_settings: JSON von shared.AgentNetwork.
const settingAgentNetwork = "agent_network"

const maxFallbackEntries = 8

// agentNetwork liefert die zentral eingestellten Ausfall-Adressen/Ersatz-DNS (gecacht,
// weil es bei jedem Checkin mitgeht). Nie nil – leere Listen heißen „keine“, damit ein
// Agent gelöschte Einträge auch wieder vergisst.
func (s *Server) agentNetwork(ctx context.Context) *shared.AgentNetwork {
	s.netMu.RLock()
	c := s.netCache
	s.netMu.RUnlock()
	if c != nil {
		return c
	}
	n := &shared.AgentNetwork{FallbackAddrs: []string{}, FallbackDNS: []string{}}
	if raw, err := s.store.GetSetting(ctx, settingAgentNetwork); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), n)
		if n.FallbackAddrs == nil {
			n.FallbackAddrs = []string{}
		}
		if n.FallbackDNS == nil {
			n.FallbackDNS = []string{}
		}
	} else if err != nil {
		return n // DB-Fehler: diesmal leer, nicht cachen
	}
	s.netMu.Lock()
	s.netCache = n
	s.netMu.Unlock()
	return n
}

func (s *Server) handleGetAgentNetwork(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, s.agentNetwork(r.Context()))
}

func (s *Server) handleSetAgentNetwork(w http.ResponseWriter, r *http.Request) {
	var req shared.AgentNetwork
	if !s.decodeJSON(w, r, &req) {
		return
	}
	addrs, err := cleanList(req.FallbackAddrs, normalizeFallbackAddr)
	if err != "" {
		s.writeErr(w, http.StatusBadRequest, err)
		return
	}
	dns, err := cleanList(req.FallbackDNS, normalizeDNSServer)
	if err != "" {
		s.writeErr(w, http.StatusBadRequest, err)
		return
	}
	n := &shared.AgentNetwork{FallbackAddrs: addrs, FallbackDNS: dns}
	b, _ := json.Marshal(n)
	if e := s.store.SetSetting(r.Context(), settingAgentNetwork, string(b)); e != nil {
		s.mapStoreErr(w, e)
		return
	}
	s.netMu.Lock()
	s.netCache = n
	s.netMu.Unlock()
	s.log.Info("agent-netzwerk gesetzt", "adressen", len(addrs), "dns", len(dns))
	s.writeJSON(w, http.StatusOK, n)
}

// cleanList trimmt, prüft und entdoppelt Einträge (höchstens maxFallbackEntries).
func cleanList(in []string, norm func(string) (string, bool)) ([]string, string) {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		n, ok := norm(v)
		if !ok {
			return nil, "ungültiger Eintrag: " + v
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) > maxFallbackEntries {
		return nil, "höchstens " + strconv.Itoa(maxFallbackEntries) + " Einträge"
	}
	return out, ""
}

// normalizeFallbackAddr akzeptiert "host", "host:port" oder eine http(s)-URL und liefert
// "host" bzw. "host:port" (ohne Port nimmt der Agent den Port der Hauptadresse).
func normalizeFallbackAddr(v string) (string, bool) {
	if strings.Contains(v, "://") {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
			return "", false
		}
		v = u.Host
	}
	host, port := v, ""
	if h, p, err := net.SplitHostPort(v); err == nil {
		host, port = h, p
	}
	host = strings.Trim(host, "[]")
	if !validHost(host) {
		return "", false
	}
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", false
		}
		return net.JoinHostPort(host, port), true
	}
	if strings.Contains(host, ":") { // IPv6 ohne Port
		return "[" + host + "]", true
	}
	return host, true
}

// normalizeDNSServer akzeptiert eine IP oder "ip:port" und liefert "ip:port" (Port 53).
func normalizeDNSServer(v string) (string, bool) {
	host, port := strings.Trim(v, "[]"), "53"
	if h, p, err := net.SplitHostPort(v); err == nil {
		host, port = h, p
	}
	if net.ParseIP(host) == nil {
		return "", false
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", false
	}
	return net.JoinHostPort(host, port), true
}

func validHost(h string) bool {
	if net.ParseIP(h) != nil {
		return true
	}
	if h == "" || len(h) > 253 {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if l == "" || len(l) > 63 {
			return false
		}
		for _, c := range l {
			if !(c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				return false
			}
		}
	}
	return true
}
