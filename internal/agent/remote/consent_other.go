//go:build !windows

package remote

import "log/slog"

// confirmRemote: auf Nicht-Windows-Plattformen (derzeit view-only) keine Nachfrage.
func confirmRemote(_ *slog.Logger) bool { return true }

// notifyRemote: auf Nicht-Windows-Plattformen gibt es (noch) keinen Hinweis am Gerät.
func notifyRemote(log *slog.Logger, msg string) {
	log.Info("fernwartung (ohne hinweis am gerät)", "msg", msg)
}
