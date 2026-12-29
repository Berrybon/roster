package transport

import (
	"context"
	"encoding/binary"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/shared"
)

func tlsServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"next_checkin_seconds":42,"commands":[]}`))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return srv, u.Port()
}

func checkin(t *testing.T, c *Client) (shared.CheckinResponse, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return c.Checkin(ctx, "tok", shared.CheckinRequest{})
}

// Hauptname nicht auflösbar → Ersatzadresse (IP) wird genommen.
func TestFailoverFallbackAddress(t *testing.T) {
	_, port := tlsServer(t)
	c, err := New("https://roster-primary.invalid:"+port, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkin(t, c); err == nil {
		t.Fatal("ohne Ersatzadresse sollte der Checkin scheitern")
	}
	c.SetNetwork([]string{"192.0.2.0:1", "127.0.0.1:" + port}, nil) // erste unerreichbar
	c.fo.dialTimeout = 2 * time.Second
	resp, err := checkin(t, c)
	if err != nil || resp.NextCheckinSec != 42 {
		t.Fatalf("checkin über Ersatzadresse: %v %+v", err, resp)
	}
	if c.fo.sticky != 1 {
		t.Fatalf("zuletzt funktionierende Ersatzadresse nicht gemerkt: %d", c.fo.sticky)
	}
}

// Ersatzadresse ohne Port nimmt den Port der Hauptadresse; IP-Ersatz prüft gegen den Hauptnamen.
func TestFailoverEndpoints(t *testing.T) {
	f := newFailover("roster.example.com", "8443", nil)
	f.set([]string{"10.0.0.5", "backup.example.com:9443", "[fd00::1]"}, []string{"1.1.1.1", "9.9.9.9:5353"})
	want := []endpoint{{"10.0.0.5", "8443", "roster.example.com"}, {"backup.example.com", "9443", "backup.example.com"}, {"fd00::1", "8443", "roster.example.com"}}
	for i, w := range want {
		if f.addrs[i] != w {
			t.Fatalf("endpoint %d: %+v, want %+v", i, f.addrs[i], w)
		}
	}
	if f.dns[0] != "1.1.1.1:53" || f.dns[1] != "9.9.9.9:5353" {
		t.Fatalf("dns: %v", f.dns)
	}
	// sticky: nach Fehlschlag der Hauptadresse zuerst die gemerkte Ersatzadresse
	f.result(-1, context.DeadlineExceeded)
	f.result(1, nil)
	if order, _, _ := f.candidates(); order[0] != 1 || order[1] != -1 {
		t.Fatalf("reihenfolge: %v", order)
	}
	f.primaryFail = time.Now().Add(-retryPrimaryAfter - time.Second)
	if order, _, _ := f.candidates(); order[0] != -1 {
		t.Fatalf("hauptadresse wird nicht erneut zuerst versucht: %v", order)
	}
}

// Hauptname nur über den Ersatz-DNS auflösbar.
func TestFailoverDNS(t *testing.T) {
	_, port := tlsServer(t)
	dns := fakeDNS(t, "roster-dns.invalid.", net.IPv4(127, 0, 0, 1))
	c, err := New("https://roster-dns.invalid:"+port, "", true)
	if err != nil {
		t.Fatal(err)
	}
	c.SetNetwork(nil, []string{dns})
	resp, err := checkin(t, c)
	if err != nil || resp.NextCheckinSec != 42 {
		t.Fatalf("checkin über Ersatz-DNS: %v %+v", err, resp)
	}
}

// fakeDNS beantwortet A-Anfragen für name mit ip (UDP), alles andere leer.
func fakeDNS(t *testing.T, name string, ip net.IP) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			q := buf[:n]
			if len(q) < 12 {
				continue
			}
			// Frage-Ende suchen
			i := 12
			var qname []byte
			for i < len(q) && q[i] != 0 {
				l := int(q[i])
				qname = append(qname, q[i+1:i+1+l]...)
				qname = append(qname, '.')
				i += l + 1
			}
			i++ // Null-Label
			qtype := binary.BigEndian.Uint16(q[i:])
			qend := i + 4
			resp := append([]byte{}, q[:qend]...)
			resp[2], resp[3] = 0x81, 0x80            // Antwort, rekursiv
			binary.BigEndian.PutUint16(resp[6:], 0)  // ANCOUNT
			binary.BigEndian.PutUint16(resp[8:], 0)  // NSCOUNT
			binary.BigEndian.PutUint16(resp[10:], 0) // ARCOUNT
			if string(qname) == name && qtype == 1 {
				binary.BigEndian.PutUint16(resp[6:], 1)
				resp = append(resp, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4)
				resp = append(resp, ip.To4()...)
			} else if string(qname) != name {
				resp[3] = 0x83 // NXDOMAIN
			}
			_, _ = pc.WriteTo(resp, addr)
		}
	}()
	return pc.LocalAddr().String()
}

// Mit Zertifikatsprüfung: IP-Ersatzadresse wird gegen den Hauptnamen geprüft.
func TestFailoverVerifiesPrimaryName(t *testing.T) {
	srv, port := tlsServer(t)
	pemPath := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(pemPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	// httptest-Zertifikat gilt für example.com; Hauptadresse dahin ist hier nicht erreichbar.
	c, err := New("https://example.com:"+port, pemPath, false)
	if err != nil {
		t.Fatal(err)
	}
	c.fo.dialTimeout = time.Second
	c.SetNetwork([]string{"127.0.0.1:" + port}, nil)
	if resp, err := checkin(t, c); err != nil || resp.NextCheckinSec != 42 {
		t.Fatalf("checkin mit Prüfung gegen Hauptnamen: %v", err)
	}
	// Falscher Hauptname → Prüfung muss scheitern.
	c2, _ := New("https://falsch.invalid:"+port, pemPath, false)
	c2.SetNetwork([]string{"127.0.0.1:" + port}, nil)
	if _, err := checkin(t, c2); err == nil {
		t.Fatal("Zertifikat für falschen Namen akzeptiert")
	}
}
