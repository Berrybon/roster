# Inventar

Jeder Agent meldet bei jedem Checkin ein vollständiges Hardware-/Software-Inventar – kein
manuelles Scannen nötig.

![Gerätedetails](../screenshots/device-detail.png){ .shadow }

## Was erfasst wird

- **Hardware**: Hersteller, Modell, Seriennummer, CPU (Modell + Kerne), Arbeitsspeicher,
  Datenträger.
- **Mainboard und Firmware** (Agent ab 0.49, stündlich): Mainboard, BIOS-Version und -Datum,
  Startmodus (UEFI/Legacy), Secure Boot, ob das neue Secure-Boot-Zertifikat *UEFI CA 2023* schon
  eingespielt ist (die Zertifikate von 2011 laufen 2026 aus) und TPM mit Version.
- **Speicherbänke**: jeder bestückte Riegel mit Steckplatz, Größe, Typ (DDR4/DDR5 …), Takt,
  Hersteller und Modell, dazu die Zahl der Steckplätze. Unter Linux liest der Agent dafür die
  SMBIOS-Tabelle selbst aus – kein dmidecode nötig.
- **Laufwerke** (Tab *Speicher*): Typ (SSD/HDD/NVMe), Seriennummer und SMART-Werte – Zustand,
  Temperatur, Betriebsstunden, verbrauchte Lebensdauer. Windows liest die
  Storage-Zuverlässigkeitszähler, Linux braucht `smartctl` (Paket smartmontools).
  Je Volume Dateisystem, Belegung und Verschlüsselung (BitLocker, LUKS auch unter LVM, FileVault).
- **Virenschutz** (Windows): aktives Produkt – auch Fremdprodukte über das
  Windows-Sicherheitscenter –, Echtzeitschutz und Signaturstand, stündlich gemeldet; unter
  *Sicherheit* ohne Live-Abfrage sichtbar.
- **Betriebssystem**: Name, Version, angemeldete Benutzer, Uptime. Im Tab *Verlauf* steht der
  Start-Verlauf: wann das Gerät gestartet wurde, ob es ein Neustart war oder wie lange es aus war.
- **Netzwerk**: Schnittstellen mit IP- und MAC-Adressen, Link-Geschwindigkeit und DNS-Server;
  öffentliche IP.
- **Software**: installierte Anwendungen mit Versionen (unter Windows inklusive Store-Apps und
  pro Benutzer installierter Programme); Drucker. Programme lassen sich
  direkt aus der Liste still deinstallieren („Deinstallieren“) oder mit der Sammelaktion
  „Software deinstallieren“ auf vielen Geräten zugleich (Windows: msiexec, der hinterlegte
  stille Deinstallationsbefehl, Remove-AppxPackage für Store-Apps oder winget; Linux: der Paketmanager).
  Zu jedem Programm gibt es eine Notiz für dieses Gerät (✎), dazu die Notiz für alle Geräte aus
  *Patches → Pakete*; **⬇ CSV** exportiert die (gefilterte) Liste samt Notizen.
- **Lauschende/offene Ports**: Der Agent meldet lauschende Sockets (Angriffsfläche), dazu
  eine Prüfung der externen Erreichbarkeit und ein Check-Typ für eine Port-Whitelist.
- **Temperaturen**: jeder Sensor, den das System bereitstellt (CPU-Package/-Kerne, Chipsatz,
  NVMe, GPU, Mainboard), mit den Warn- und Kritisch-Schwellen des Chips selbst – angezeigt
  auf der Geräteübersicht mit einem Status pro Sensor. Mehrere SSDs werden nach ihrem
  Kernel-Gerät benannt (`nvme0 Composite`, `nvme1 Composite`), wie in Proxmox; AMD-CPUs, die
  keine Grenzwerte melden, nutzen AMDs Tjmax von 95 °C (Warnung ab 85 °C).
- **Lüfter**: Drehzahl (U/min), PWM-Tastgrad und Alarm-Flag jedes Lüfters unter Linux
  (hwmon). Anschlüsse ohne angeschlossenen Lüfter werden ausgelassen; ein Lüfter, der sich
  zuvor gedreht hat und stoppt, wird als *steht* gemeldet.
- **Proxmox VE**: auf einem PVE-Host alle VMs/Container mit Ressourcen und Backup-Status –
  siehe [Proxmox VE](proxmox.md).

## Live-Auslastung & Verlauf

Hole bei Bedarf einen Live-Snapshot von CPU (pro Kern), RAM, Datenträger und Netzwerk – und
blättere durch gespeicherte **Zeitreihen** mit Diagrammen über 24 h / 7 d / 30 d. Geräte mit
Sensoren bekommen ein zweites Diagramm für die **heißeste CPU-Temperatur** (eigene °C-Achse,
Hover zeigt Wert und Zeitpunkt).

!!! note "Woher die Temperaturen kommen"
    Linux liest `/sys/class/hwmon` (inklusive der Schwellwerte jedes Chips), FreeBSD
    `sysctl`, macOS den SMC und Windows die WMI-Thermalzonen – die viele Windows-Boards leer
    lassen. Virtuelle Maschinen haben normalerweise gar keine Sensoren; der Abschnitt bleibt
    dann einfach ausgeblendet.

    Lüfter und Mainboard-Temperaturen brauchen unter Linux den Treiber für den
    Monitoring-Chip des Boards (z. B. `nct6775`, `it87`) – CPU- und NVMe-Sensoren
    funktionieren sofort, Board-Chips oft erst nach `modprobe nct6775` (oder einmaligem
    `sensors-detect`). Server mit BMC stellen Lüfter häufig nur über IPMI bereit. Viele
    Mini-PCs haben überhaupt keinen vom OS auslesbaren Lüfter – der Embedded Controller
    regelt ihn selbstständig; Roster zeigt dann keine Lüfter.

![Live-Auslastung](../screenshots/live-utilization.png){ .shadow }

## Plattformübergreifende Agents

Agents laufen als Dienst unter **Windows, Linux und macOS** und **aktualisieren sich selbst**
vom Server. Sie arbeiten im Pull-Modell – nur ausgehende Verbindungen, kein eingehender Port
auf dem Client.

## Benutzerdefinierte Felder

Hänge **benutzerdefinierte Felder** im TRMM-Stil an eine Firma, einen Standort oder ein Gerät
und befülle sie über JSON-Collector-Tasks und Twig-ähnliche Platzhalter (z. B.
`{{ agent.domains | first }}`).

![Benutzerdefinierte Felder an einem Gerät](../screenshots/fields.png){ .shadow }

## Lebenszyklus & Garantie

Je Gerät lassen sich unter **Inventar → Lebenszyklus & Felder** Inventarnummer, Kaufdatum,
Garantieende, Lieferant, Bestell-/Rechnungsnummer und eine Vertragsnotiz pflegen
(Rollen mit „Geräte bedienen“). Inventarnummer und Garantie erscheinen auch in der
Hardware-Übersicht, als wählbare Spalten der Geräteliste und in der Suche.

**Garantie-Alarm:** Der Server prüft das Garantieende täglich und meldet über die
Alarmkanäle, wenn es innerhalb der Vorwarnzeit liegt (Warnung) und wenn es erreicht ist
(kritisch) – je Status einmal. Wird die Garantie verlängert, beginnt die Überwachung neu.
Vorwarnzeit (Standard 30 Tage) und Schalter unter **Einstellungen → Benachrichtigungen →
Garantie**. Auf der Übersicht zeigt die Kachel „Garantie“ betroffene Geräte, sobald es welche gibt.

**CSV-Import:** Unter **Einstellungen → Geräte-Verwaltung → Lebenszyklus importieren**
lässt sich eine CSV hochladen, etwa aus der Warenwirtschaft oder dem Garantie-Export des
Herstellers. Die Zuordnung läuft über die Seriennummer, sonst den Hostnamen; erkannt
werden deutsche und englische Spaltennamen (`Seriennummer`/`Serial`, `Inventarnummer`/
`Asset Tag`, `Kaufdatum`/`Purchase Date`, `Garantie bis`/`Warranty End`, `Lieferant`/
`Supplier`, `Bestellnummer`/`Order Number`, `Notiz`/`Notes`), Trennzeichen Komma, Semikolon
oder Tab und Daten als `2026-12-31`, `31.12.2026` oder `12/31/2026`. Zuerst zeigt eine
Vorschau, was sich ändert; leere Zellen ändern nichts.

```csv
Seriennummer;Inventarnummer;Kaufdatum;Garantie bis;Lieferant
5CG1234XYZ;INV-0816;10.01.2023;31.12.2026;Bechtle
```

## To-dos an Geräten

Gibt es an einem Gerät noch etwas zu tun, merkst du es dir in der Geräteübersicht ganz oben
unter **To-dos** mit **+ To-do**: eine Notiz (mehrzeilig, Strg+Enter speichert) und optional
ein Fälligkeitsdatum. Die Liste ist gemeinsam für alle mit Zugriff auf das Gerät und zeigt,
wer einen Eintrag angelegt und wer ihn abgehakt hat; erledigte lassen sich einblenden und
wieder öffnen. Der Reiter *Übersicht* zeigt die Zahl offener Einträge, die Geräteliste hat
dafür die Spalte **To-dos**, und auf der [Übersicht](dashboard.md) sammelt die Kachel
**To-dos** (über *+ Diagramm*) alle offenen Einträge – überfällige rot. Anlegen und abhaken
dürfen Rollen, die Geräte bedienen; reine Leserollen sehen die Liste.

Alle To-dos über alle Geräte zeigt die Seite **To-dos** in der Seitenleiste (unter *Werkzeuge*):
offen, erledigt oder alle, filterbar nach Client, Standort und Text, mit Fälligkeit und
Client › Standort je Eintrag. Ein Klick auf den Gerätenamen springt zum Gerät; abhaken,
bearbeiten und löschen geht direkt in der Liste.

![Offene To-dos auf der Übersicht](../screenshots/dashboard-todos.png){ .shadow }

## Spalten der Liste wählen

Der Button **Spalten** über der Geräteliste öffnet eine Auswahl: Hake die eingebauten Spalten
an oder ab (Firma, Standort, Richtlinien, To-dos, Hersteller, Modell, Seriennummer, öffentliche IP, MAC, …
zusätzlich zu den Standardspalten) und ergänze **je eine Spalte pro benutzerdefiniertem
Feld** – ein Feld, das ein Check etwa mit einer Docker-Image-Version befüllt, erscheint direkt
in der Liste und aktualisiert sich mit ihr. Link-Felder werden als Links dargestellt, Listen
kommagetrennt, Checkboxen als ja/nein.

![Geräteliste mit eigenen Spalten und dem Filter-Editor](../screenshots/devices-filter.png){ .shadow }

Der **Filter-Editor** (Button **Filter**) kennt dieselben benutzerdefinierten Felder: Wähle
eines als Feld der Bedingung und vergleiche es wie jede eingebaute Spalte – *enthält*, *=*,
*≠* für Text und Listen, *>*/*<* für Zahlen, ja/nein für Checkboxen, die definierten Optionen
für Auswahlfelder. Zwei zusätzliche Operatoren, **gesetzt** und **nicht gesetzt**, erfassen
Geräte, bei denen ein Collector-Task das Feld (noch) nicht geschrieben hat. So listet
*docker_version ≠ 1.27.2* jeden Host, der noch ein altes Image fährt, und du kannst diesen
Filter wie jeden anderen speichern.

Die Spaltenauswahl, deine **gespeicherten Filter** und die Spaltenauswahl des CSV-Exports
werden in deinem **Benutzerkonto** auf dem Server gespeichert, nicht im Browser – sie folgen
dir also, wenn du dich woanders anmeldest. Werte, die ältere Versionen im Browser abgelegt
haben, werden beim ersten Öffnen der Liste migriert.
