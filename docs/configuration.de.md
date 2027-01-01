# Konfiguration

Die Konfiguration kommt aus einer YAML-Datei (`--config`) oder aus Umgebungsvariablen (Env
schlägt Datei, Datei schlägt Defaults). Die wichtigsten Einstellungen:

| Env | Bedeutung |
| --- | --- |
| `ROSTER_ADDR` | Listen-Adresse (z. B. `:8443` oder `:80`) |
| `ROSTER_DB` | `sqlite://./inventory.db` oder `postgres://user:pw@host/db` |
| `ROSTER_BEHIND_PROXY` | `true`, wenn ein TLS-terminierender Reverse-Proxy davor steht |
| `ROSTER_SECURE_COOKIE` | `true`, um das Session-Cookie als Secure zu markieren (HTTPS) |
| `ROSTER_EXTERNAL_URL` | Öffentliche URL, wird in generierten Installationsbefehlen verwendet |
| `ROSTER_REQUIRE_2FA` | TOTP für alle Benutzer erzwingen (Standard `true`) |
| `ROSTER_RESULT_RETENTION_DAYS` | Aufbewahrung der Historie (Standard `30`; `0` = unbegrenzt) |
| `ROSTER_CHECK_HISTORY_DAYS` | Aufbewahrung des Check-Verlaufs (ein Messwert pro Checkin) (Standard `10`; `0` = unbegrenzt) |
| `ROSTER_TLS_CERT` / `ROSTER_TLS_KEY` | TLS direkt ausliefern (statt über einen Proxy) |
| `ROSTER_TRUSTED_PROXIES` | Proxy-Adressen (CIDR/IP), deren `X-Forwarded-*`-Header geglaubt werden (Standard: Loopback + private Netze) |
| `ROSTER_INTERNAL_TARGETS` | Interne Netze, die Nicht-Admins als Ziel von Alarmkanälen nutzen und die der Außen-Test erreichen darf |
| `ROSTER_AGENT_UPDATE_SPREAD` | Nach einem Server-Update holen sich die Agents die neue Version nicht alle beim nächsten Checkin, sondern verteilt über diesen Zeitraum (je Gerät fester Zeitpunkt), damit die Datenbank nicht überlastet wird. `0` = sofort (Standard `30m`) |
| `ROSTER_UPDATE_CHECK` | Neuestes Release bei GitHub abfragen (höchstens alle 6 h) und in der Oberfläche neben der Version „Update“ anzeigen (Standard `true`) |
| `ROSTER_BACKUP_DIR` | Ordner für die automatischen Sicherungen von Roster (Standard: `backups` neben der SQLite-Datei; bei PostgreSQL ohne Angabe nur Download) |
| `ROSTER_SECRET_KEY_FILE` / `ROSTER_SECRET_KEY` | Schlüssel für gespeicherte Geheimnisse (Standard: `secret.key` neben der SQLite-Datei, beim ersten Start erzeugt) – **mit sichern** |

!!! info "Alte Env-Namen"
    Ältere `PCINV_*`-Variablen (aus der Zeit vor der Umbenennung in Roster) werden weiterhin
    akzeptiert und auf ihre `ROSTER_*`-Gegenstücke abgebildet – bestehende Installationen
    laufen also weiter.

## Datenbank

Standardmäßig SQLite – kein Setup, eine Datei. Für größere Flotten oder HA zeigst du mit
`ROSTER_DB` auf **PostgreSQL**; Schema und Migrationen sind für beide portabel.

## Sicherung & Wiederherstellung

Unter **Einstellungen → Allgemein → Sicherung von Roster** sicherst du die komplette
Datenbank – täglich automatisch (mit Aufbewahrung der letzten *n* Sicherungen), auf Knopfdruck
oder als direkten Download. Der Dienst läuft dabei weiter. Vor jeder Sicherung prüft Roster den
freien Platz im Ablageordner.

Auf der Kommandozeile:

```bash
roster-server backup /pfad/roster.roster.gz          # Dienst darf laufen
roster-server restore /pfad/roster.roster.gz         # Dienst vorher stoppen
roster-server restore -replace /pfad/roster.roster.gz  # vorhandene Daten ersetzen
```

Das Format ist datenbankneutral: Eine Sicherung aus SQLite lässt sich in PostgreSQL
einspielen und umgekehrt. So ziehst du von SQLite nach PostgreSQL um:

```bash
roster-server backup umzug.roster.gz
roster-server restore -to "postgres://roster:pw@db/roster" umzug.roster.gz
# danach ROSTER_DB auf PostgreSQL umstellen und secret_key_file auf die bisherige secret.key
```

Eine Sicherung aus einer älteren Roster-Version wird auf ihrem Schema eingespielt und danach
migriert. Eine Sicherung aus einer neueren Version lehnt der Server ab – erst aktualisieren.

!!! warning "Schlüssel getrennt aufbewahren"
    Die Sicherung enthält 2FA-, BitLocker- und Zugangsgeheimnisse nur verschlüsselt. Ohne die
    `secret.key` (bzw. `ROSTER_SECRET_KEY`) der gesicherten Installation sind sie nach einer
    Wiederherstellung unlesbar. `restore` prüft am Ende, ob der Schlüssel passt.

## Hinter einem Reverse-Proxy

Terminiere TLS an deinem Proxy und setze `ROSTER_BEHIND_PROXY=true` sowie
`ROSTER_SECURE_COOKIE=true`. Leite **WebSocket-Upgrades** weiter und verwende großzügige
Timeouts (≥ 60 s) für den Long-Poll `/agent/wait` sowie die Terminal-/Fernsteuerungs-Endpunkte.

## Agent-Verbindung: Ersatzadressen und Ersatz-DNS

Unter *Einstellungen → Allgemein → Agent-Verbindung (Ausfallsicherheit)* lassen sich
weitere Adressen des Servers (IP, Hostname oder URL, optional mit Port) und
Ersatz-DNS-Server eintragen. Die Agents (ab 0.46.0) bekommen die Liste beim Checkin
und merken sie sich lokal (`network.json` im Zustandsverzeichnis), damit sie auch
während eines Ausfalls greift:

1. Zuerst die Hauptadresse aus `server_url` über den DNS des Systems.
2. Kann der System-DNS den Namen nicht auflösen, wird er über die Ersatz-DNS-Server
   aufgelöst.
3. Ist die Hauptadresse nicht erreichbar, folgen die weiteren Adressen der Reihe nach.
   Eine funktionierende Ersatzadresse wird 5 Minuten lang zuerst genommen, danach
   versucht der Agent wieder die Hauptadresse.

Das TLS-Zertifikat wird bei IP-Adressen gegen den Hauptnamen geprüft, bei
Ersatz-Hostnamen gegen diesen Namen. Eine Ersatzadresse muss also denselben
Roster-Server mit einem passenden Zertifikat erreichen, z. B. die interne IP des
Reverse-Proxys. Die Adressen sind zudem vor Sperren der Active Response geschützt.

## Hinweise für die Produktion

- Setze in Produktion **kein** festes Seed-Enrollment-Token – lege Tokens in der UI an.
- Lass 2FA aktiviert (`ROSTER_REQUIRE_2FA=true`).

## Konto-Wiederherstellung (CLI)

Falls du dich ausgesperrt hast, bietet das Binary Offline-Befehle zur Wiederherstellung:

```bash
roster-server list-users
roster-server reset-password <user> [new-password]
roster-server disable-2fa <user>
```
