# Sicherheit

Roster ist dafür gebaut, sicher im Internet erreichbar zu sein.

## Transport

- **TLS** für den gesamten Server – mit eigenem Zertifikat (der Agent kann die CA pinnen) –
  oder ein TLS-terminierender Reverse-Proxy.
- Agents arbeiten im **Pull-Modell**: Sie öffnen ausschließlich **ausgehende** Verbindungen.
  Auf den Client-Rechnern gibt es **keinen eingehenden Port**.

## Enrollment & Agent-Identität

- Ein Admin stellt ein **kurzlebiges Enrollment-Token** aus. Beim ersten Start tauscht der
  Agent es gegen ein eindeutiges **Agent-Token pro Gerät**.
- Enrollment-Tokens laufen immer ab (Standard 24 Stunden, höchstens ein Jahr) und lassen sich
  auf eine Anzahl Nutzungen begrenzen; die Zählung ist atomar.
- Nach dem Enrollment **entfernt der Agent das Enrollment-Token aus seiner Konfiguration** und
  beschränkt Konfiguration, State (Agent-Token) und Log auf root bzw. unter Windows auf SYSTEM
  und Administratoren.
- Tokens werden **gehasht** gespeichert (SHA-256); ein Agent-Token lässt sich pro Gerät
  widerrufen.
- Geheimnisse, die der Server im Klartext braucht (TOTP-Secrets, BitLocker-Wiederherstellungs-
  schlüssel, Proxmox-Token-Secrets, Zugangsdaten von Alarmkanälen), liegen **verschlüsselt**
  (AES-256-GCM) in der Datenbank. Der Schlüssel liegt außerhalb (`secret.key` neben der
  SQLite-Datei oder `ROSTER_SECRET_KEY[_FILE]`) und gehört separat gesichert – ohne ihn sind
  diese Geheimnisse verloren; mit einem unpassenden Schlüssel startet der Server nicht.

## Konten

- **Zwei-Faktor-Authentifizierung** (TOTP, standardmäßig verpflichtend) mit Backup-Codes und
  Admin-Reset.
- Passwörter werden mit **argon2id** gehasht; Session-Cookies sind HttpOnly, `SameSite=Lax`
  und in Produktion `Secure`.
- **Schutz gegen Passwort-Raten:** Nach 10 Fehlversuchen (Passwort oder 2FA-Code) sind
  Quell-IP und Konto 15 Minuten gesperrt (`429`); dasselbe gilt für ungültige
  Enrollment-Tokens. Unbekannte Nutzernamen dauern genauso lange wie falsche Passwörter, und
  höchstens vier Passwortprüfungen laufen gleichzeitig – eine Flut von Anmeldeversuchen kann
  den Speicher des Servers nicht erschöpfen. `X-Forwarded-For` zählt nur mit
  `ROSTER_BEHIND_PROXY=true`.

## Browser-Härtung

- **CSRF:** Ändernde Anfragen mit Cookie-Sitzung müssen von der eigenen Herkunft des Servers
  kommen (Prüfung von `Sec-Fetch-Site`/`Origin` zusätzlich zu `SameSite=Lax`). WebSockets für
  Terminal und Fernsteuerung akzeptieren nur die eigene Herkunft (und `ROSTER_EXTERNAL_URL`);
  native Clients weisen sich stattdessen mit Sitzungs-Tokens aus.
- Sicherheits-Header auf jeder Antwort: `X-Frame-Options: DENY` / `frame-ancestors 'none'`
  (kein Clickjacking), `nosniff`, `Referrer-Policy`, HSTS hinter TLS.

## Autorisierung

- **Rollenbasierte Zugriffskontrolle** mit eigenen Rollen und **Datenbereich pro Benutzer** –
  serverseitig durchgesetzt, nicht nur in der UI. Siehe
  **[Rollen & Berechtigungen](features/permissions.md)**.
- Die Verwaltung von Benutzern, Rollen und Enrollment-Tokens ist echten Admins vorbehalten;
  du kannst dich nicht selbst aussperren (keine Selbst-Degradierung, kein Löschen des letzten
  Admins).

## Audit

- Ein **Audit-Log** protokolliert jede ändernde Aktion (wer, was, wann, Quell-IP) samt **Gerät**
  und Details wie dem Skript (mit Namen) oder dem Zielpfad – nie Passwörter, Tokens oder
  Konfigurationen. Terminal-Sitzungen (Öffnen/Ende mit Dauer), Fernsteuerung und
  Dateiübertragungen sind enthalten; jeder eingereihte Befehl speichert den auslösenden Nutzer.
  Das Log lässt sich nach Nutzer, Gerät oder Text filtern und bis zur Aufbewahrungsgrenze
  zurückblättern.
- Fernsitzungen werden auditiert und können eine **Zustimmung am Gerät** erfordern.

## Fernsitzungen

- Dateiübertragungen sind an ihr Gerät gebunden: Ein Agent kann nur die Datei seines eigenen
  offenen Lesebefehls hochladen, und nur das Zielgerät kann einen wartenden Upload abholen.

- Der eingebaute VNC-Server bindet nur an `127.0.0.1` und läuft **nur für die Dauer einer
  Sitzung** – nie im LAN erreichbar.

## Lokale Sperren am Agenten

Einzelne Funktionen lassen sich **auf dem Gerät selbst** in der `agent.yaml` sperren. Der Agent
prüft das selbst; der Server kann die Datei nicht ändern und eine Sperre nicht aufheben. So ist
z. B. auf einem Proxmox-Host ein reiner Überwachungsbetrieb möglich.

Regel: nicht gesetzt oder `true` = erlaubt (bestehende Installationen laufen unverändert),
`false` = gesperrt.

```yaml
permissions:
  terminal: false         # Remote-Terminal
  remote_desktop: false   # Fernsteuerung
  files: false            # Dateien lesen/schreiben/löschen
  scripts: false          # Skripte, Tasks, Skript-Checks, Abläufe
  software: false         # Updates, Pakete, Apps installieren/entfernen
  services: false         # Dienste, Prozesse, Container steuern
  guest_power: false      # Proxmox-Gäste starten/stoppen, Backups anstoßen
  reboot: false           # Gerät neu starten
  active_response: false  # IPs/Benutzer sperren
  agent_update: false     # Agent-Update (automatisch und auf Anforderung)
```

Inventar, Checks (außer Skript-Checks), Update-Suche und Backup-Status laufen weiter. Ein
gesperrter Befehl wird mit Exit-Code 126 und einem Hinweis beantwortet; am Gerät zeigt die
Oberfläche „Funktionen lokal gesperrt“. Ein unbekannter Schlüssel unter `permissions` ist ein
Konfigurationsfehler – ein Tippfehler soll nicht stillschweigend „erlaubt“ bedeuten.
`disable_remote: true` sperrt wie bisher Terminal, Fernsteuerung und Dateien zusammen.

## Signierte Agent-Updates

Offizielle Builds signieren jedes Agent-Binary mit einem Ed25519-Schlüssel. Der öffentliche
Schlüssel ist im Agent eingebaut; ein solcher Agent übernimmt ein Update nur, wenn

- die Signatur zu Binary, Plattform und Version passt und
- die Version **neuer** ist als die laufende (keine Rückstufung auf eine ältere, signierte Version).

Ein kompromittierter Server kann so keinen fremden Agenten unterschieben, der z. B. die
[lokalen Sperren](#lokale-sperren-am-agenten) ignoriert. Abgelehnte Updates erscheinen am Gerät
als „Agent-Update fehlgeschlagen“.

Optional lässt sich der Schlüssel in der `agent.yaml` lokal festlegen (`update_public_key`).

**Selbst gebaut:** Ohne Schlüssel baut `make server` unsignierte Agents, die Updates wie bisher
ohne Prüfung übernehmen. Eigener Schlüssel: `make agent-signing-key` (legt
`~/.config/roster/agent-signing.key` an), danach signiert `make server` automatisch. Schlüssel
sicher aufbewahren – ohne ihn nehmen die eigenen Agents keine Updates mehr an.

## Sicherheitsüberwachung der Hosts

Der Server lädt einmal täglich per HTTPS fünf öffentliche IP-Blocklisten (Spamhaus DROP, blocklist.de, Feodo Tracker, CINS Army, Tor-Exit-Nodes), wenn Bedrohungsdaten aktiv sind (Standard). Es werden keine Daten über Ihre Geräte gesendet; unter Einstellungen → Sicherheitsüberwachung lässt sich der Abruf abschalten.

Datei-Integritätsüberwachung, Anmeldungs-Überwachung mit Brute-Force-Erkennung, Compliance-Prüfung
und Active Response sind unter **[Sicherheitsüberwachung](features/security-monitoring.md)**
beschrieben.
