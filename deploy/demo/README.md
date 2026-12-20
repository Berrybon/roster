# Öffentliche Demo-Instanz

Roster mit simulierten Geräten, z. B. für https://demo.roster-rmm.dev und die App-Store-Prüfung.

- **Server** im Demo-Modus (`ROSTER_DEMO=true`, siehe `internal/server/api/demo.go`): Die Login-Seite zeigt
  die Zugangsdaten an, ein Banner weist auf die Demo hin. Gesperrt ist alles, was vom Server nach außen geht
  (Alarmkanäle, Proxmox-API, LDAP/OIDC, Außen-Scan), andere Besucher aussperrt (Passwort, 2FA, Benutzer,
  Rollen, Anmeldeeinstellungen) oder echte Geräte hereinholt (Enrollment-Tokens). Das Demo-Konto lässt sich
  nicht durch Fehlversuche sperren, die Grenze je IP bleibt.
- **Simulator** `cmd/demo-sim`: 12 erfundene Geräte (Windows, Linux, macOS, Proxmox, OPNsense) über das echte
  Agent-Protokoll, mit Tagesgang bei der Last, roten Checks, Updates, Docker, Proxmox-Gästen und
  Anmelde-Fehlversuchen. Befehle, Skripte, Terminal und Dateien liefern vorbereitete Antworten. Es wird nie
  etwas ausgeführt. Beim ersten Start legt er Kunden, Standorte, Tags, Skripte und Richtlinien an.
- **Reset** täglich um 4 Uhr: frische Datenbank, der Simulator legt alles neu an.

## Einrichten (Debian/Ubuntu, neben einer bestehenden Instanz)

```sh
make server demo-sim
scp bin/server   host:/usr/local/bin/roster-demo-server   # eigenes Binary: Demo unabhängig von Live aktualisieren
scp bin/demo-sim host:/usr/local/bin/roster-demo-sim
scp deploy/demo/*.service deploy/demo/*.timer host:/etc/systemd/system/
scp deploy/demo/roster-demo.env.example host:/etc/roster-demo.env   # Token setzen, chmod 600
ssh host 'install -d -o pcinventory -g pcinventory -m 700 /var/lib/roster-demo &&
          systemctl daemon-reload &&
          systemctl enable --now roster-demo roster-demo-sim roster-demo-reset.timer'
```

Davor ein TLS-Proxy, z. B. Caddy:

```
demo.roster-rmm.dev {
    reverse_proxy <host>:8081
}
```

Von Hand zurücksetzen: `systemctl start roster-demo-reset`.
