# Proxmox VE

Installiere den Roster-Agent auf einem **Proxmox-VE-Host**, und das Gerät bekommt einen Tab
**Proxmox**: alle VMs und Container des Clusters, ihre Ressourcen, **Starten / Herunterfahren
/ Neustart / Stoppen** und der **Backup-Stand** jedes Gasts – dazu ein Check-Typ, der rot
wird, wenn Backups fehlen, veraltet oder fehlgeschlagen sind.

![Proxmox-Tab](../screenshots/proxmox.png){ .shadow }

## So funktioniert es

Der Agent erkennt PVE am Vorhandensein von `pvesh`, der lokalen API-CLI jedes Nodes. Er
läuft als root, deshalb ist **kein API-Token nötig**, und der Roster-Server spricht nie
direkt mit der Proxmox-API – alles läuft über den normalen Checkin- und Befehlskanal des
Agents. `pvesh` arbeitet clusterweit: **ein Agent auf einem Node reicht** für den ganzen
Cluster.

| Was | Quelle |
| ---- | ------ |
| Gäste (VMs + Container, Status, CPU/RAM/Platte, Uptime) | `/cluster/resources?type=vm` – frisch bei jedem Checkin |
| Letztes Backup je Gast (Zeit, Größe, Speicher, Anzahl) | Inhalt jedes Speichers mit `backup`-Content (lokal, NFS, **PBS** …) |
| Ergebnis des letzten Backup-Laufs je Gast | vzdump-Tasks; Job-Läufe werden aus ihrem Task-Log geparst (`Finished` / `failed - …`) |
| Gast in keinem Backup-Job | `/cluster/backup-info/not-backed-up` (PVE ≥ 7.1) |
| Änderung je Backup (PBS-inkrementell) | Task-Log: `reused … (95%)` bei VMs, `had to backup … of …` bei Containern; „reused“ statt „dirty“, damit ein Stop/Start keine Fehlalarme auslöst |
| Backup-fähige Speicher (Name, Node, shared) | `/cluster/resources?type=storage`, alles mit `backup`-Content – das füllt das Ziel-Dropdown im Backup-Formular |

Die Gästeliste wird bei jedem Checkin geholt, damit der Status direkt nach einer Aktion
stimmt. Backup-Informationen ändern sich selten und werden **10 Minuten** zwischengespeichert;
geparste Task-Logs ändern sich nie und werden je Task gemerkt.

!!! note "Bestehende Proxmox-API-Integration"
    Die API-Token-Integration unter *Einstellungen → Proxmox* (Gast-Neustart als
    Check-Remediation) funktioniert unabhängig davon weiter. Die agentbasierte Ansicht
    braucht überhaupt keine Konfiguration.

## Nur-Lese-Betrieb mit API-Token (ohne root)

Statt über `pvesh` als root kann der Agent die **lokale Proxmox-API mit einem Token** abfragen.
Er braucht dann kein root; ein Token mit der Rolle **PVEAuditor** genügt:

```bash
pveum user add roster@pve
pveum user token add roster@pve monitor --privsep 0
pveum acl modify / --users roster@pve --roles PVEAuditor
```

In der `agent.yaml`:

```yaml
proxmox_api:
  url: https://localhost:8006        # Vorgabe
  token_id: roster@pve!monitor
  token_secret: 00000000-0000-0000-0000-000000000000
  verify_tls: false                  # PVE ist meist selbstsigniert
```

Gäste, Backup-Stand, Backup-Check und Änderungsmenge funktionieren wie oben. Einen Unterschied gibt es: PVE zeigt Backup-Archive erst mit Schreibrechten (`Datastore.AllocateSpace` + `VM.Backup`). Mit dem Nur-Lese-Token gilt deshalb der letzte erfolgreiche vzdump-Lauf als Backup, samt Zielspeicher aus seinem Protokoll; Anzahl und Größe der Archive fehlen dann. 

**Starten/Stoppen, Backups anstoßen und Aufräumen** laufen in diesem Modus ebenfalls über die
API. Was erlaubt ist, entscheiden allein die Rechte des Tokens: Mit PVEAuditor lehnt Proxmox
ab (Roster zeigt dann „der Token darf das nicht“). Soll der Agent steuern, bekommt der Token
zusätzlich Rechte, z. B.:

```bash
pveum acl modify / --users roster@pve --roles PVEVMUser          # Start/Stop/Neustart, VM.Backup
pveum acl modify /storage --users roster@pve --roles PVEDatastoreUser   # Backups schreiben und aufräumen
```

Mit diesen Rechten sieht der Token auch die Backup-Archive (Anzahl, Größe). Umgekehrt sperrt
`guest_power: false` unter `permissions` in der `agent.yaml` die Aktionen am Agent, egal welche
Rechte der Token hat. Zusammen mit den [lokalen Sperren](../security.md#lokale-sperren-am-agenten)
ist so ein reiner Überwachungsbetrieb möglich.

## Überwachung ganz ohne Agent

Soll auf dem Host gar nichts laufen, fragt der **Roster-Server selbst** die Proxmox-API ab: unter
*Einstellungen → Geräte-Verwaltung → Proxmox* den Host mit einem Token anlegen (Rolle
**PVEAuditor** genügt), bei **Gäste** die Option **Backups ohne Agent überwachen** einschalten
und die Regeln wählen (max. Alter, max. Änderung, VMIDs ausnehmen, gestoppte mitprüfen,
Backup-Job verlangen).

Der Server fragt alle **10 Minuten** ab und wertet wie der Backup-Check aus. Die Gäste samt
Backup-Stand erscheinen direkt in den Einstellungen. Wechselt der Stand auf rot, auf wieder grün
oder ist der Host nicht erreichbar, geht eine Meldung an die **Benachrichtigungskanäle ohne
Zuordnung**. Inventar, Update-Suche und Checks des Hosts selbst gibt es in diesem Modus nicht,
dafür braucht es den Agent.

## Proxmox Backup Server

Auch einen **Proxmox Backup Server** überwacht der Roster-Server ohne Agent: unter
*Einstellungen → Geräte-Verwaltung → Proxmox Backup Server* URL (Port 8007) und einen
Nur-Lese-Token eintragen. Der Server fragt alle **10 Minuten** ab und zeigt je Datastore:

| Was | Problem, wenn … (Vorgabe) |
|---|---|
| Füllstand samt PBS-Schätzung „voll etwa …“ | belegt ≥ **85 %** |
| Garbage Collection | fehlgeschlagen oder letzte älter als **8 Tage** |
| Verifikation der Snapshots | mindestens ein Snapshot **fehlgeschlagen** (auf Wunsch auch: unverifiziert) |
| Jüngster Snapshot | älter als die Schwelle (aus, bis gesetzt) |
| Verify-, Sync- und Prune-Jobs | fehlgeschlagen, nie gelaufen oder letzter Lauf älter als **48 h** |

Datastores und Jobs lassen sich ausnehmen, jede Schwelle mit 0 abschalten. Wechsel auf rot, auf
wieder grün und „nicht erreichbar“ gehen an die **Benachrichtigungskanäle ohne Zuordnung**.

Token anlegen (auf dem PBS). Wichtig: Bei PBS zählen die Rechte von **Benutzer und Token**
gemeinsam, beide brauchen sie:

```bash
proxmox-backup-manager user create roster@pbs
proxmox-backup-manager user generate-token roster@pbs monitor
for id in roster@pbs 'roster@pbs!monitor'; do
  proxmox-backup-manager acl update / Audit --auth-id "$id"
  proxmox-backup-manager acl update /datastore DatastoreAudit --auth-id "$id"
  proxmox-backup-manager acl update /remote RemoteAudit --auth-id "$id"   # nur für Sync-Jobs
done
```

## Gäste steuern

Mit dem Recht *Geräte bedienen* hat jeder Gast:

- **Starten** (gestoppte Gäste)
- **Herunterfahren** – sauberes Herunterfahren per ACPI / Container-Shutdown
- **Neustart** und **Stoppen** (hartes Ausschalten) – beide fragen nach Bestätigung

Die Aktion läuft als PVE-Task auf dem Host; Ergebnis und neuer Zustand kommen mit dem direkt
folgenden Checkin. Jede Aktion landet im Audit-Log.

Bei der **Überwachung ohne Agent** stehen dieselben Knöpfe in den Einstellungen am Host; der
Server schaltet dann selbst über die API. Der Token braucht dafür `VM.PowerMgmt` (z. B. Rolle
PVEVMUser), sonst meldet Roster „der Token darf das nicht“.

## Backups aus Roster starten

Roster kann Backups nicht nur beobachten, sondern auch **ausführen**: Der Bereich
[Backups](backups.md) einer Richtlinie plant `vzdump` für die gewählten Gäste, wartet, bis
das Backup-Ziel erreichbar ist, und kann danach ein Skript auf einem anderen Gerät ausführen.
Jeder Gast kann **seinen eigenen Ziel-Speicher** haben, sodass ein Eintrag mit einem Zeitplan
zwei verschiedene Backup-Platten versorgt; der Agent setzt dann je Node und Ziel ein eigenes
`vzdump` ab.

## Backup-Check

Füge einer Richtlinie den Check-Typ **Proxmox-Backups** hinzu und weise sie dem PVE-Host zu:

| Option | Vorgabe | Bedeutung |
| ------ | ------- | ------- |
| max. Alter (h) | 26 | das letzte Backup darf höchstens so alt sein (täglicher Job + Puffer) |
| Nur VMIDs | alle | kommagetrennte Liste der zu prüfenden Gäste |
| VMIDs ausnehmen | — | Gäste, die übersprungen werden |
| gestoppte mitprüfen | an | auch ausgeschaltete Gäste brauchen ein aktuelles Backup |
| Backup-Job verlangen | an | schlägt fehl, wenn ein Gast in keinem Backup-Job steckt |
| max. Änderung (%) | aus | schlägt fehl, wenn sich das letzte Backup eines Gasts stärker geändert hat; plötzlich viel Änderung kann auf Ransomware hindeuten |

Templates werden nie geprüft. Der Check schlägt fehl, wenn ein ausgewählter Gast **kein
Backup**, ein **veraltetes**, einen **fehlgeschlagenen letzten Lauf** oder (optional) **keinen
Backup-Job** hat, und nennt die Betroffenen in seiner Ausgabe, z. B.
`2 von 5 Gästen ohne aktuelles Backup: 102 db (letzter Lauf fehlgeschlagen: … Input/output error), 103 test-vm (kein Backup)`.
Von dort speist er wie jeder andere Check Alarmierung, das Gesundheits-Badge des Geräts und
das rote Badge in der Taskleisten-App.

## ZFS-Replikation (Miyagi / bashclub-zsync)

Gäste, die nicht per vzdump, sondern per **ZFS-Pull-Replikation** gesichert werden (z. B.
[miyagi-backup](https://github.com/bashclub/miyagi-backup) mit `bashclub-zsync`), tauchen im
Backup-System von Proxmox nicht auf. Der Agent erkennt sie deshalb zusätzlich über ZFS:

- **Markierung:** Datasets, deren Eigenschaft `bashclub:zsync` auf `all` oder `subvols` steht
  (auch geerbt). Die VMID kommt aus dem Namen der Platte (`vm-<vmid>-disk-*`,
  `subvol-<vmid>-disk-*`).
- **Stand:** der jüngste Snapshot der Form `<label>-JJJJ-MM-TT-hhmm`, den zsync selbst anlegt.
  Snapshots von `zfs-auto-snapshot` (`…_frequent-…`) zählen nicht, auch wenn das Label gleich
  beginnt.
- **Mehrere Platten:** Ein Gast ist so aktuell wie seine älteste markierte Platte; hat eine
  markierte Platte noch keinen Replikations-Snapshot, gilt er als nicht repliziert.

Im Proxmox-Tab erscheint dann **„ZFS-repliziert“** statt „kein Backup“, und der Check
**Proxmox-Backups** wertet den Stand wie ein Backup (ein fehlender Backup-Job wird dann nicht
bemängelt). Bei der Pull-Replikation legt der Backup-Server den Snapshot an – ein frischer
Snapshot zeigt, dass die Replikation gelaufen ist, nicht, dass das Ziel lesbar ist.

## In der Taskleisten-App

Proxmox-Hosts bekommen in der Taskleisten-App eine Pille **„5 Gäste“** – rot mit der Zahl der
Gäste ohne aktuelles Backup. Ein Klick darauf klappt die Gäste darunter auf, mit Backup-Badge
und Knöpfen Starten / Herunterfahren / Neustart / Stoppen (Neustart und Stoppen brauchen einen
zweiten Klick zur Bestätigung). Wer eine VMID oder einen Gastnamen ins Suchfeld tippt, sieht
passende Gäste direkt.

![Proxmox in der Taskleisten-App](../screenshots/tray-proxmox.png){ .shadow }
