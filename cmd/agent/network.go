package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/boonkerz/roster/internal/agent/response"
	"github.com/boonkerz/roster/internal/agent/transport"
	"github.com/boonkerz/roster/internal/shared"
)

// Zentral eingestellte Ersatzadressen/-DNS werden lokal gemerkt: Fällt die Hauptadresse
// aus, muss der Agent sie schon kennen – sonst käme er nie zum nächsten Checkin.
const networkFile = "network.json"

func loadNetwork(dir string) (shared.AgentNetwork, bool) {
	var n shared.AgentNetwork
	b, err := os.ReadFile(filepath.Join(dir, networkFile))
	if err != nil || json.Unmarshal(b, &n) != nil {
		return n, false
	}
	return n, true
}

// applyNetwork übernimmt die Einstellung in den Transport und schützt die Ersatzadressen
// vor Sperren der Active Response. persist: bei Änderung auf Platte schreiben.
func (p *program) applyNetwork(client *transport.Client, n shared.AgentNetwork, persist bool) {
	p.mu.Lock()
	same := p.network != nil && slices.Equal(p.network.FallbackAddrs, n.FallbackAddrs) && slices.Equal(p.network.FallbackDNS, n.FallbackDNS)
	if !same {
		cp := n
		p.network = &cp
	}
	p.mu.Unlock()
	if same {
		return
	}
	client.SetNetwork(n.FallbackAddrs, n.FallbackDNS)
	go response.ProtectHosts(n.FallbackAddrs)
	if len(n.FallbackAddrs) > 0 || len(n.FallbackDNS) > 0 {
		p.log.Info("ersatzadressen gesetzt", "adressen", n.FallbackAddrs, "dns", n.FallbackDNS)
	}
	if persist && p.stateDir != "" {
		if b, err := json.Marshal(n); err == nil {
			tmp := filepath.Join(p.stateDir, networkFile+".tmp")
			if os.WriteFile(tmp, b, 0o600) == nil {
				_ = os.Rename(tmp, filepath.Join(p.stateDir, networkFile))
			}
		}
	}
}
