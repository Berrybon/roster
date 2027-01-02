// agentsign erzeugt den Signaturschlüssel für Agent-Updates und signiert Agent-Binaries.
//
//	agentsign -genkey DATEI          neuen Schlüssel erzeugen (Datei 0600), öffentlichen Schlüssel ausgeben
//	agentsign -key DATEI -pub        öffentlichen Schlüssel ausgeben
//	agentsign -key DATEI -version V -platform P BINARY   BINARY.sig schreiben
//
// Statt -key DATEI kann der private Schlüssel in ROSTER_AGENT_SIGNING_KEY stehen (CI).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"os"

	"github.com/boonkerz/roster/internal/shared/agentsig"
)

func main() {
	genkey := flag.String("genkey", "", "neuen privaten Schlüssel in diese Datei schreiben")
	keyFile := flag.String("key", "", "Datei mit dem privaten Schlüssel (Base64-Seed)")
	pubOnly := flag.Bool("pub", false, "öffentlichen Schlüssel ausgeben")
	version := flag.String("version", "", "Agent-Version")
	platform := flag.String("platform", "", "Plattform, z. B. linux-amd64")
	flag.Parse()

	if *genkey != "" {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		check(err)
		if _, err := os.Stat(*genkey); err == nil {
			fail("datei existiert bereits: " + *genkey)
		}
		check(os.WriteFile(*genkey, []byte(base64.StdEncoding.EncodeToString(priv.Seed())+"\n"), 0o600))
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return
	}

	raw := os.Getenv("ROSTER_AGENT_SIGNING_KEY")
	if *keyFile != "" {
		b, err := os.ReadFile(*keyFile)
		check(err)
		raw = string(b)
	}
	if raw == "" {
		fail("kein schlüssel: -key DATEI oder ROSTER_AGENT_SIGNING_KEY")
	}
	priv, err := agentsig.ParsePrivateKey(raw)
	check(err)
	if *pubOnly {
		fmt.Println(base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey)))
		return
	}
	if *version == "" || *platform == "" || flag.NArg() != 1 {
		fail("aufruf: agentsign -key DATEI -version V -platform P BINARY")
	}
	bin, err := os.ReadFile(flag.Arg(0))
	check(err)
	// Zeile 1: Version, Zeile 2: Signatur – der Server reicht beides unverändert weiter.
	check(os.WriteFile(flag.Arg(0)+".sig", []byte(*version+"\n"+agentsig.Sign(priv, *platform, *version, bin)+"\n"), 0o644))
}

func check(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "agentsign:", msg)
	os.Exit(1)
}
