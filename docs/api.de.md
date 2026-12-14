# REST-API

Alles, was die Weboberfläche anzeigt und auslöst, läuft über die JSON-API unter
`https://<dein-server>/api/v1`. Externe Tools – Skripte, Ticketsystem, CMDB, Grafana,
Home Assistant – nutzen dieselbe API mit einem **API-Token**.

!!! note "Stabilität"
    Die hier beschriebenen Endpunkte sind die empfohlenen für Integrationen und bleiben
    stabil; neue Felder können jederzeit dazukommen, also unbekannte Felder ignorieren.
    Die übrigen Endpunkte gehören zur Weboberfläche und können sich mit einem Release ändern.

## Anmeldung mit API-Token

1. **Einstellungen → Sicherheit & Protokoll → API-Tokens → Neues Token**. Zum Anlegen fragt
   Roster das Passwort ab, wenn die Anmeldung länger als 10 Minuten zurückliegt.
2. Das Token wird **einmal** angezeigt – sicher ablegen. Roster speichert nur einen Hash.
3. Bei jeder Anfrage mitsenden:

```bash
curl -H "Authorization: Bearer $ROSTER_TOKEN" https://roster.example.com/api/v1/devices
```

- Ein Token gilt **90 Tage** (wählbar, höchstens 1 Jahr) und lässt sich jederzeit widerrufen.
  Passwortwechsel, Passwort-Reset und 2FA-Reset widerrufen alle Tokens des Benutzers.
- Das Token handelt **als sein Benutzer**: dieselben Rechte (Rolle bzw. eigene Rolle) und
  dieselbe Firmen-/Standort-Einschränkung. Für Integrationen empfiehlt sich ein eigener
  Benutzer mit eigener Rolle, die nur das Nötige darf – z. B. nur *Geräte* (lesend).
- Aktionen über das Token stehen im Audit-Protokoll unter diesem Benutzer.

## Rechte

| Recht | Erlaubt |
|---|---|
| `page.dashboard` | Übersicht und Kennzahlen (`/dashboard`, `/dashboard/stats`) |
| `page.devices` | Geräte, Inventar, Checks, Updates, Schwachstellen, Sicherheit lesen; `/metrics` |
| `devices.operate` | Aktionen auslösen: Skripte, Update-Scan/-Installation, Neustart, To-dos, Sammelaktionen |
| `page.scripts` | Skript-Bibliothek und Abläufe bearbeiten |
| `page.policies` | Richtlinien, Checks, Tasks, Wartungsfenster |
| `page.settings` | Einstellungen, Kunden/Standorte, Benutzer, Audit-Protokoll |

Fehlt ein Recht, antwortet die API mit `403`. Geräte außerhalb der Einschränkung des
Benutzers erscheinen in Listen nicht; direkt abgefragt liefern sie `403` oder `404`.

## Antworten und Fehler

- Alle Antworten sind JSON (`Content-Type: application/json`), Zeiten in UTC nach RFC 3339.
- Anfragen mit Body senden `Content-Type: application/json`. Unbekannte Felder werden
  abgewiesen (`400`), Bodys über 1 MB ebenfalls.
- Fehler haben immer die Form `{"error": "…"}`:

| Status | Bedeutung |
|---|---|
| `400` | Anfrage ungültig (Feld fehlt, falscher Wert, unbekanntes Feld) |
| `401` | Kein oder ungültiges/abgelaufenes Token |
| `403` | Recht fehlt oder Gerät außerhalb der Einschränkung |
| `404` | Nicht gefunden |
| `409` | Konflikt, z. B. ein Backup-Lauf läuft schon |

## Geräte

| Methode | Pfad | Inhalt |
|---|---|---|
| GET | `/devices` | Alle Geräte (im Scope). `?q=` sucht in Hostname, Betriebssystem, Hersteller/Modell/Seriennummer, IP/MAC, installierter Software, eigenen Feldern und Inventarnummer |
| GET | `/devices/{id}` | Ein Gerät mit vollem Inventar: Hardware, Software, Datenträger, Netzwerk, Checks, Tasks, Docker, Proxmox … |
| GET | `/devices/{id}/history` | Inventar-Änderungen (Software, Hardware) |
| GET | `/devices/{id}/events` | Ereignisse: online/offline, Check-Wechsel, Befehle |
| GET | `/devices/{id}/metrics-history` | CPU-, RAM- und Datenträger-Verlauf |
| GET | `/devices/{id}/lifecycle` | Inventarnummer, Kaufdatum, Garantie |
| GET | `/clients` | Kunden mit ihren Standorten |
| GET | `/groups` | Gerätegruppen (Tags) |
| GET | `/custom-fields`, `/custom-field-values` | Benutzerdefinierte Felder und ihre Werte |

Wichtige Felder eines Geräts:

```json
{
  "id": "6f1c…",
  "hostname": "web-01",
  "status": "online",
  "os": "Debian GNU/Linux 13 (trixie)",
  "vendor": "Dell Inc.", "model": "PowerEdge R650", "serial": "ABC1234",
  "client_name": "ACME Corp", "site_name": "Büro",
  "agent_version": "0.37.2",
  "last_seen": "2026-12-14T09:12:03Z",
  "checks_total": 12, "checks_failing": 1,
  "updates_count": 4, "security_updates_count": 1,
  "vuln_count": 3,
  "warranty_end": "2027-03-31", "warranty_status": "expiring",
  "policies": [{"id": "…", "name": "Baseline", "via": "client"}]
}
```

`status` ist `online`, `offline` oder `unmanaged`. Felder ohne Wert fehlen in der Antwort.

## Patches, Schwachstellen, Software

| Methode | Pfad | Inhalt |
|---|---|---|
| GET | `/patches/summary` | Zusammenfassung offener Updates |
| GET | `/patches/pending` | Alle offenen Updates der Flotte |
| GET | `/patches/history` | Installierte Updates (Verlauf) |
| GET | `/app-updates` | Veraltete Programme (winget/Chocolatey) je Programm |
| GET | `/docker-updates` | Container, für deren Image die Registry einen neueren Stand hat |
| GET | `/vulnerabilities` | Bekannte Schwachstellen (CVE) über alle Geräte |
| GET | `/devices/{id}/vulnerabilities` | Schwachstellen eines Geräts |
| GET | `/container-vulnerabilities` | Schwachstellen in Container-Images |
| GET | `/eol` | Support-Ende von Betriebssystemen und Software |
| GET | `/packages` | Installierte Pakete flottenweit |
| GET | `/licenses` | Lizenzen mit Auslastung |
| GET | `/todos` | Offene To-dos an Geräten |

## Sicherheit

| Methode | Pfad | Inhalt |
|---|---|---|
| GET | `/security/summary` | Kennzahlen: Vorfälle, Dateiänderungen, Sperren |
| GET | `/security/incidents` | Sicherheitsvorfälle |
| GET | `/security/auth-events` | An- und Abmeldungen, Fehlversuche |
| GET | `/security/fim` | Dateiintegrität: Änderungen |
| GET | `/compliance` | Compliance-Bewertung je Gerät |

## Aktionen auslösen

Aktionen brauchen `devices.operate`. Sie werden als **Befehl** für den Agent eingereiht; die
Antwort enthält die Befehls-ID, das Ergebnis liefert `GET /commands/{id}`.

| Methode | Pfad | Body |
|---|---|---|
| POST | `/devices/{id}/run` | `{"script_id": "…"}` – Skript aus der Bibliothek ausführen |
| POST | `/devices/{id}/scan-updates` | – Update-Suche |
| POST | `/devices/{id}/install-updates` | leer = alle, `{"approved": true}` = nur genehmigte, `{"security_only": true}` = nur Sicherheits-Updates |
| POST | `/devices/{id}/reboot` | – Neustart |
| POST | `/devices/{id}/todos` | `{"note": "…", "due_date": "2026-12-20"}` – To-do anlegen |
| POST | `/bulk/run-script` | `{"target_type": "site", "target_id": "…", "script_id": "…"}` |
| POST | `/bulk/install-package` | `{"target_type": "devices", "device_ids": ["…"], "package_id": "…"}` |

`target_type` bei Sammelaktionen: `device`, `devices` (mit `device_ids`), `site`, `client`,
`group` oder `all`.

```bash
# Skript ausführen und auf das Ergebnis warten
cid=$(curl -s -X POST -H "Authorization: Bearer $ROSTER_TOKEN" -H "Content-Type: application/json" \
  -d '{"script_id":"'"$SCRIPT"'"}' https://roster.example.com/api/v1/devices/$DEVICE/run | jq -r .command_id)
until [ "$(curl -s -H "Authorization: Bearer $ROSTER_TOKEN" \
  https://roster.example.com/api/v1/commands/$cid | jq -r .status)" = done ]; do sleep 5; done
curl -s -H "Authorization: Bearer $ROSTER_TOKEN" https://roster.example.com/api/v1/commands/$cid | jq -r .output
```

Ein Befehl hat den `status` `pending` (wartet auf den Agent), `sent`, `done` (mit `exit_code`
und `output`), `expired` (Gerät hat ihn nicht rechtzeitig abgeholt) oder `timeout`.

## Prometheus

`GET /metrics` liefert Kennzahlen im Prometheus-Format – siehe
[Prometheus & Grafana](features/dashboard.md#prometheus-grafana).
