#!/bin/sh
# Startet den Server als unprivilegierter Nutzer „roster“. Als root gestartet (Standard)
# wird zuerst das Datenverzeichnis übernommen – Volumes älterer Versionen gehören root.
# ROSTER_RUN_AS_ROOT=true behält root (z. B. wenn Zertifikate in ein Host-Verzeichnis
# geschrieben werden, das roster nicht gehört).
set -e
if [ "$(id -u)" = "0" ] && [ "${ROSTER_RUN_AS_ROOT:-false}" != "true" ]; then
	chown -R roster:roster /var/lib/roster
	exec su-exec roster:roster server "$@"
fi
exec server "$@"
