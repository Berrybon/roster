package update

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/boonkerz/roster/internal/agent/transport"
	"github.com/boonkerz/roster/internal/shared/agentsig"
)

func TestVerify(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old := PublicKey
	defer func() { PublicKey = old }()
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	bin := []byte("neuer agent")
	good := transport.AgentSignature{Version: "0.49.0", Signature: agentsig.Sign(priv, "linux-amd64", "0.49.0", bin)}

	if err := verify("linux-amd64", "0.48.2", bin, good); err != nil {
		t.Fatalf("gültiges Update abgelehnt: %v", err)
	}
	if err := verify("linux-amd64", "0.48.2", bin, transport.AgentSignature{}); err == nil || !strings.Contains(err.Error(), "nicht signiert") {
		t.Fatalf("unsigniertes Update: %v", err)
	}
	if err := verify("linux-amd64", "0.48.2", []byte("fremd"), good); err == nil {
		t.Fatal("fremdes Binary akzeptiert")
	}
	if err := verify("linux-amd64", "0.50.0", bin, good); err == nil || !strings.Contains(err.Error(), "rückstufung") {
		t.Fatalf("Rückstufung: %v", err)
	}
	// Version im Header gefälscht: Signatur passt nicht mehr.
	forged := good
	forged.Version = "9.9.9"
	if err := verify("linux-amd64", "0.48.2", bin, forged); err == nil {
		t.Fatal("gefälschte Version akzeptiert")
	}
}
