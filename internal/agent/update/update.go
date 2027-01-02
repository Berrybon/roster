// Package update implementiert das Selbst-Update des Agents: das passende Binary
// wird vom Inventory-Server geladen, ersetzt das laufende Binary und der Agent
// startet neu.
package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/minio/selfupdate"

	"github.com/boonkerz/roster/internal/agent/transport"
	"github.com/boonkerz/roster/internal/shared/agentsig"
)

// PublicKey ist der eingebaute Schlüssel für signierte Updates (Base64, per -ldflags
// "-X .../update.PublicKey=…" in signierten Builds gesetzt). Leer = unsignierter Build:
// Updates werden wie bisher ohne Signaturprüfung übernommen.
var PublicKey string

// CurrentVersion ist die laufende Agent-Version (für die Rückstufungs-Sperre).
var CurrentVersion string

// SetPublicKey überschreibt den eingebauten Schlüssel (agent.yaml: update_public_key).
func SetPublicKey(k string) {
	if k != "" {
		PublicKey = k
	}
}

// maxAgentSize begrenzt den Download, der zur Prüfung im Speicher liegt.
const maxAgentSize = 256 << 20

// Platform liefert den Plattform-Schlüssel ("<os>-<arch>") für den Download.
func Platform() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}

// ShouldUpdate entscheidet, ob auf latest aktualisiert werden soll. Dev-Builds und
// leere/gleiche Versionen werden übersprungen, um Update-Schleifen zu vermeiden.
func ShouldUpdate(current, latest string) bool {
	if latest == "" || latest == "dev" || current == "dev" {
		return false
	}
	return latest != current
}

// Apply lädt das Binary für die eigene Plattform, ersetzt das laufende Binary und
// startet den Agent neu. Auf Unix kehrt die Funktion bei Erfolg nicht zurück (re-exec).
func Apply(ctx context.Context, client *transport.Client) error {
	exe, err := Install(ctx, client)
	if err != nil {
		return err
	}
	return restart(exe)
}

// Restart startet den Agent mit dem unter exe installierten Binary neu (Unix: re-exec,
// kehrt bei Erfolg nicht zurück; Windows: Dienst-Neustart wird angestoßen).
func Restart(exe string) error { return restart(exe) }

// Install lädt das Binary für die eigene Plattform und ersetzt das laufende Binary,
// ohne neu zu starten. Liefert den Pfad für Restart.
func Install(ctx context.Context, client *transport.Client) (string, error) {
	// Pfad VOR dem Ersetzen erfassen: danach liefert os.Executable() auf Linux den
	// Pfad mit "(deleted)"-Suffix, weil selfupdate das alte Inode ersetzt.
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("eigenen pfad ermitteln: %w", err)
	}

	rc, sig, err := client.DownloadAgentSigned(ctx, Platform())
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer rc.Close()

	var src io.Reader = rc
	if PublicKey != "" {
		// Signierter Build: komplett laden, prüfen, erst dann ersetzen.
		bin, err := io.ReadAll(io.LimitReader(rc, maxAgentSize+1))
		if err != nil {
			return "", fmt.Errorf("download: %w", err)
		}
		if len(bin) > maxAgentSize {
			return "", fmt.Errorf("download zu groß")
		}
		if err := verify(Platform(), CurrentVersion, bin, sig); err != nil {
			return "", fmt.Errorf("%w: %w", ErrRejected, err)
		}
		src = bytes.NewReader(bin)
	}

	if err := selfupdate.Apply(src, selfupdate.Options{}); err != nil {
		if rerr := selfupdate.RollbackError(err); rerr != nil {
			return "", fmt.Errorf("update fehlgeschlagen, rollback ebenfalls fehlgeschlagen: %w", rerr)
		}
		return "", fmt.Errorf("update anwenden: %w", err)
	}
	return exe, nil
}

// ErrRejected kennzeichnet ein Update, das die Signaturprüfung ablehnt – ein erneuter
// Versuch mit derselben Version ist zwecklos.
var ErrRejected = errors.New("update abgelehnt")

// verify prüft Signatur und Richtung eines Updates gegen PublicKey.
func verify(platform, current string, bin []byte, sig transport.AgentSignature) error {
	if sig.Signature == "" {
		return fmt.Errorf("update ist nicht signiert – abgelehnt (dieser Agent nimmt nur signierte Updates an)")
	}
	if err := agentsig.Verify(PublicKey, platform, sig.Version, bin, sig.Signature); err != nil {
		return fmt.Errorf("signaturprüfung fehlgeschlagen: %w", err)
	}
	if current != "" && current != "dev" && !agentsig.Newer(sig.Version, current) {
		return agentsig.ErrDowngrade(current, sig.Version)
	}
	return nil
}
