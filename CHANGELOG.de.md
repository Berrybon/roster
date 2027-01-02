# Changelog

Alle nennenswerten Änderungen an Roster stehen hier. Das Format folgt
[Keep a Changelog](https://keepachangelog.com/de/1.1.0/), die Versionen
[Semantic Versioning](https://semver.org/lang/de/). Englische Fassung: [CHANGELOG.md](https://github.com/boonkerz/roster/blob/master/CHANGELOG.md).

## [Unreleased]

## [0.49.0] - 2027-01-02

### Hinzugefügt
- Inventar (Agent 0.49, stündlich erfasst): Mainboard, BIOS, Startmodus UEFI/Legacy, Secure Boot samt Prüfung auf das neue Zertifikat *UEFI CA 2023*, TPM; Speicherbänke (Steckplatz, Größe, Typ, Takt, Hersteller, Modell); Laufwerke mit Typ, Seriennummer und SMART (Zustand, Temperatur, Betriebsstunden, Abnutzung); Verschlüsselung je Volume (BitLocker, LUKS, FileVault); Link-Geschwindigkeit der Netzwerkkarten und DNS-Server. Der Virenschutz wird jetzt ebenfalls regelmäßig gemeldet und steht unter *Sicherheit* ohne Live-Abfrage da.
- Geräte: Start-Verlauf im Tab *Verlauf* – wann ein Gerät gestartet wurde, ob es ein Neustart war oder es länger aus war (letzte Meldung davor, Dauer). Abgeleitet aus der gemeldeten Laufzeit, kein Agent-Update nötig.
- Schwachstellen: Am Gerät getrennt in „Behebbar – Update verfügbar“ und „Noch kein Update verfügbar“ (eingeklappt), damit die handlungsrelevanten Treffer oben stehen.
- Proxmox Backup Server: Überwachung ohne Agent (Einstellungen → Proxmox Backup Server, Nur-Lese-Token) – Datastore-Füllstand samt „voll etwa“, Garbage Collection, Verify-, Sync- und Prune-Jobs sowie fehlgeschlagene Verifikationen einzelner Snapshots, mit Schwellen und Meldung an die Kanäle ohne Zuordnung.
- Proxmox: Backup-Überwachung ganz ohne Agent – der Server fragt Hosts aus Einstellungen → Proxmox alle 10 Minuten selbst über die API ab (Nur-Lese-Token, Rolle PVEAuditor), zeigt Gäste und Backup-Stand dort an und meldet Wechsel an die Kanäle ohne Zuordnung. Gäste lassen sich dort auch starten, stoppen, herunterfahren und neu starten, wenn der Token es darf.
- Proxmox: Nur-Lese-Betrieb ohne root – der Agent fragt die lokale Proxmox-API mit einem Token (Rolle PVEAuditor) ab statt über `pvesh` (`proxmox_api` in der `agent.yaml`). Starten/Stoppen, Backups und Aufräumen laufen dann ebenfalls über die API – erlaubt ist, was der Token darf (PVEAuditor: nur lesen, PVEVMUser + PVEDatastoreUser: auch steuern).
- Proxmox: Änderungsmenge je Backup (PBS-inkrementell, aus dem Task-Log, „reused“ statt „dirty“) in der Gästeliste; der Backup-Check kann ab einer Schwelle rot werden (`max. Änderung (%)`), z. B. als Ransomware-Hinweis.
- Signierte Agent-Updates: Offizielle Builds signieren jedes Agent-Binary (Ed25519, über Plattform, Version und Prüfsumme). Signierte Agents übernehmen nur passend signierte, neuere Versionen – ein kompromittierter Server kann keinen fremden Agenten mehr unterschieben. Schlüssel lokal festlegbar in der `agent.yaml` (`update_public_key`); `make agent-signing-key` für Selbstbauer.
- Agent: Einzelne Funktionen lassen sich lokal in der `agent.yaml` unter `permissions` sperren (terminal, remote_desktop, files, scripts, software, services, guest_power, reboot, active_response, agent_update). Nicht gesetzt = erlaubt, `false` = gesperrt; der Server kann das nicht aufheben. Am Gerät steht „Funktionen lokal gesperrt“.

### Behoben
- Rootkit-Prüfung: Schnittstellen, die als Port an einer Bridge hängen (Docker `veth*`, Proxmox `fwpr*`/`tap*`, libvirt `vnet*`), gelten nicht mehr als verdächtig im Promiscuous-Modus – der Kernel schaltet sie selbst so. Die Arbeitsverzeichnisse von OpenSCAP (`/tmp/oscap.*`) zählen nicht mehr als ausführbare Dateien im Temp-Verzeichnis.
- Windows: Der Virenschutz erkennt auch Fremdprodukte (ESET, Sophos, Bitdefender …) über das Windows-Sicherheitscenter; ist eins aktiv, zählt es statt Defender. Alle eingetragenen Scanner werden aufgelistet.
- Geräte: Bei aktiver Suche zeigen Clients und Standorte im Baum die Trefferzahl (wie „Alle Geräte“); der gewählte Client/Standort steht in voller Länge in der Überschrift; größere Aufklapp-Pfeile.
- Proxmox: Die Gästeliste der Überwachung ohne Agent wertet nach den eingestellten Regeln (max. Alter, Backup-Job verlangen, gestoppte, ausgenommene VMIDs) – vorher stand dort „1 ohne aktuelles Backup“, obwohl die Zusammenfassung „Backups OK“ meldete.

## [0.48.2] - 2027-01-01

### Geändert
- Löschen eines To-dos fragt jetzt vorher nach (#53).

## [0.48.1] - 2026-12-31

### Neu
- Neue Seite **To-dos** in der Seitenleiste: alle To-dos über alle Geräte, filterbar nach Status, Client, Standort und Text, mit Sprung zum Gerät und Hinweis auf das Dashboard-Widget (#53).

## [0.48.0] - 2026-12-31

### Neu
- Terminal: optional erneute Bestätigung vor dem Öffnen (2FA-Code, sonst Passwort), gültig für eine einstellbare Zeit – *Einstellungen → Sicherheit & Protokoll → Terminal-Zugriff*. Standardmäßig aus (#53).
- Fernsteuerung: neuer Zustimmungs-Modus „unbeaufsichtigt mit Hinweis“ – verbindet ohne Rückfrage, der angemeldete Benutzer sieht aber eine Meldung, dass die Fernwartung aktiv ist (und wann sie endet). Windows, Agent ab dieser Version (#53).

### Geändert
- Agent-Auto-Updates werden nach einem Server-Update über 30 Minuten verteilt statt alle beim nächsten Checkin gleichzeitig; das vermeidet die Zeitüberschreitungen direkt nach einem Release. Einstellbar über `ROSTER_AGENT_UPDATE_SPREAD` (`0` = sofort). Wirkt auch für bereits verteilte Agents.

## [0.47.0] - 2026-12-31

### Neu
- Geräteübersicht: Block „Benutzerdefinierte Felder“ zeigt die gefüllten Felder nur lesend an, mit Sprung zum Bearbeiten (#53).
- Geräteliste: Gespeicherte Filter lassen sich direkt neben dem „Filter“-Knopf auswählen; Löschen eines gespeicherten Filters fragt nach; beim Wechsel von Client/Standort/Tag wird das zuvor gewählte Gerät geschlossen (#53).

### Behoben
- Speicherplatz-Check und Live-Metriken erfassen jetzt ZFS-Dateisysteme (z. B. Proxmox mit ZFS-Root); bisher wurden nur Pseudo-Dateisysteme wie `/etc/pve` geprüft (#54, danke @Berrybon).
- apt: Gehaltene Pakete (`apt-mark hold`) zählen nicht mehr als offene Updates und lösen Update-Schwellen-Checks nicht mehr dauerhaft aus (#55, danke @Berrybon).

## [0.46.1] - 2026-12-31

### Neu
- Offline/Online-Meldungen lassen sich abschalten: global (Einstellungen → Benachrichtigungen), je Kanal und per Richtlinie für Client, Standort oder Gerät – z. B. für Notebooks, die abends ausgeschaltet werden. Auf der Geräteseite kann man zuletzt überschreiben.

### Behoben
- Haken-Schalter (z. B. in den Einstellungen) zeigen den Haken wieder neben dem Text statt darüber.

## [0.46.0] - 2026-12-30

### Neu
- Fernsteuerung mit mehreren Monitoren: Der Agent meldet die echten Bildschirme samt Auflösung; der Web-Viewer zeigt sie in der Auswahl (plus „Alle Monitore“) und wechselt während der Sitzung ohne Neuverbinden. Der native Viewer schaltet über den neuen Knopf „Monitor“ reihum. Unter Linux/X11 lassen sich jetzt einzelne Monitore wählen.
- Schwachstellen, Sammelaktion, Tags, Netzwerk-Scan, Einstellungen und „Mein Konto“ sind jetzt eigene Seiten statt Fenster (mit eigener Adresse, z. B. `/settings/notify`).
- Agent-Verbindung mit Ausfallsicherheit: Unter Einstellungen → Allgemein lassen sich weitere Server-Adressen und Ersatz-DNS-Server hinterlegen. Kann der Agent (ab 0.46.0) den Server-Namen nicht auflösen, fragt er die Ersatz-DNS-Server; ist die Hauptadresse nicht erreichbar, nimmt er die nächste Adresse. Die Agents merken sich die Einträge lokal, das Zertifikat wird weiter gegen den Hauptnamen geprüft.

### Behoben
- Fernsteuerung im Browser: Beim Bewegen der Maus erschienen Bereiche mit vertauschten Farben (Blau/Orange). Der Agent übernimmt jetzt das vom Web-Viewer gewünschte Pixelformat.
- Fernsteuerung unter Linux/Wayland: Die Monitor-Auswahl war um eins verschoben („Primär“ zeigte bei zwei Bildschirmen den zweiten).
- Seitenleiste: Die Einklapp-Pfeile sitzen oben und verdecken nicht mehr „+ Neuer Client“.

## [0.45.0] - 2026-12-29

### Neu
- Neue Navigation: Seitenleiste links statt Kopfleiste, gruppiert in Überwachen, Automatisieren, Werkzeuge und Verwaltung, auf Symbole einklappbar. Auf der Geräteseite stehen Clients/Standorte und Tags als eigene, ebenfalls einklappbare Leiste „Gerätekategorien“ daneben. Beide Zustände merkt sich der Browser; auf dem Handy öffnet sich das Menü als Schublade.
- Geräteliste: Die Spalte „IP-Adresse“ zeigt die Adresse der Schnittstelle mit der Standardroute (Agent ab 0.45.0) statt der alphabetisch ersten – darunter die weiteren Adressen (z. B. SAN, zweite Netzwerkkarte), ohne Docker-/Container-Brücken. In der Schnittstellenliste des Geräts ist die Standardroute markiert; der CSV-Export enthält alle Adressen.
- Geräteliste: Die Spalten lassen sich unter „☷ Spalten“ frei anordnen (ziehen oder ↑/↓); neu eingeschaltete Spalten kommen ans Ende. Die Reihenfolge wird im Benutzerkonto gespeichert.
- Windows: Per GPO/Active Directory verbundene Netzwerkdrucker (Druckerverbindungen der angemeldeten Benutzer) erscheinen in der Druckerliste.

### Behoben
- Fernsteuerung im Browser: „Strg+Alt+Entf“ löst auf Windows jetzt eine echte Secure Attention Sequence aus, sodass die Anmeldung an Windows Server 2019/2022 funktioniert. Bisher kam die Tastenfolge nur als normale Tastendrücke an.

## [0.44.0] - 2026-12-28

### Neu
- Software-Notizen: Freitext-Notiz je Programm für alle Geräte (Patches → Pakete, mit Filter „Nur mit Notiz“) und je Gerät (Softwareliste), z. B. „nicht updaten“ oder „Support-Ende“. Beide Listen lassen sich als CSV exportieren (#47).

### Behoben
- Windows-Softwareinventar zeigt jetzt auch Store-/MSIX-Apps (z. B. PowerShell 7 aus dem Microsoft Store) und pro Benutzer installierte Programme; beide lassen sich auch deinstallieren. Nach einem Agent-Update gilt der erste Checkin als neue Software-Baseline, statt jede neu erkannte App als „installiert“ zu protokollieren (#45).

## [0.43.0] - 2026-12-28

### Neu

- **Software deinstallieren** aus Roster: Knopf „Deinstallieren“ in der Softwareliste eines Geräts und Sammelaktion „Software deinstallieren“ (per exaktem Programmnamen, z. B. für alte Versionen mit Sicherheitslücken auf vielen PCs). Unter Windows werden MSI-Produkte per `msiexec /x … /qn` entfernt, andere Programme über ihren hinterlegten stillen Deinstallationsbefehl, sonst über winget; ein interaktiver Deinstallations-Assistent wird nie gestartet. Unter Linux über den Paketmanager (apt/dnf/pacman/apk, ohne Purge). Braucht das Recht, Geräte zu bedienen, und eine Bestätigung; das Ergebnis steht unter „Ausführen“ (#45).

### Behoben

- Linux-Updates: Die vollständige Aktualisierung (`apt-get dist-upgrade`) scheiterte auf Debian 13 und Proxmox VE 9 mit „--with-new-pkgs kann in Kombination mit den anderen Optionen nicht interpretiert werden“; die Option geht jetzt nur noch an `apt-get upgrade` (#45).
- Übersicht: Die Kacheln „Online“ und „Offline“ öffneten die komplette Geräteliste; jetzt zeigen sie nur die Geräte, die online bzw. offline sind. Alle Kacheln der Übersicht öffnen die Liste für alle Geräte statt für den zuletzt gewählten Standort – passend zu den Zahlen auf den Kacheln (#45).
- Windows-Updates: Bereits installierte Updates, die nur noch auf den Neustart warten, gelten nicht mehr als ausstehend; Windows Update führt sie bis zum Neustart weiter als „nicht installiert“. Das Gerät zeigt stattdessen „Neustart ausstehend“ (#45).

## [0.42.2] - 2026-12-26

### Behoben

- Windows-Agent-Protokoll: `C:\ProgramData\Roster\agent.log` blieb seit 0.18.12 auf jedem Windows-Dienst leer. Der Agent schrieb zuerst nach stderr, das ein Dienst nicht hat, und der kombinierte Schreiber brach dort ab; jetzt schreibt er nur in die Datei (#42).
- „winget installieren“ auf Windows Server: Administratoren konnten winget in der Konsole nicht starten („Zugriff verweigert“), weil der Paketordner nur dem System gehört; der Task gibt Administratoren dort Lesen und Ausführen, wie das Community-Skript winget-install. Scheitert die Installation bei ausstehendem Neustart, steht das in der Ausgabe, und ein leerer Fehler von Repair-WinGetPackageManager zeigt jetzt den vollständigen Fehlerdatensatz (#36).
- Gerät → Ausführen: Lange Skript-Ausgaben (z. B. von „winget installieren“) wurden nach 160 Zeichen abgeschnitten, ohne dass man den Rest sehen konnte; ein Klick auf die Ausgabe zeigt sie jetzt vollständig (#36).

## [0.42.1] - 2026-12-26

### Behoben

- „winget installieren“ trägt auf Windows Server den winget-Ordner in den System-PATH ein (und entfernt Einträge älterer App-Installer-Versionen): Windows Server legt keinen App-Ausführungsalias an, „winget“ war in der Konsole unbekannt, obwohl es installiert war. Ein erneuter Lauf auf einem bereits eingerichteten Server holt das nach (#36).
- Compliance: „Remoteregistrierung deaktiviert“ ist auf Servern mit aktivem DFS-Namespace-Dienst nicht anwendbar – der Dienst startet ohne RemoteRegistry nicht (#44).
- Agent-Selbst-Update: Der Download des neuen Agent-Binarys bricht nicht mehr nach 30 Sekunden ab. Luden nach einem Server-Update viele Agents gleichzeitig über eine schmale Leitung, lief der Download in dieses Limit, und das Gerät zeigte „Agent-Update fehlgeschlagen“, bis ein späterer Check-in klappte; jetzt hat der Download bis zu 15 Minuten Zeit (#42).

## [0.42.0] - 2026-12-24

### Behoben

- **„winget installieren“ schlug auf Windows Server 2019 fehl** („The App Installer is not registered“): Scheitert `Repair-WinGetPackageManager`, stellt der Task den App Installer samt Abhängigkeiten und Lizenz jetzt direkt aus dem offiziellen Release von microsoft/winget-cli für alle Benutzer bereit und installiert bei Bedarf die Visual-C++-Laufzeit. Danke an Mega2945 (#36).
- **Compliance: „Eingebauter Administrator aus/umbenannt“ schlug auf Domänencontrollern fehl**: Ein Domänencontroller hat keine lokalen Konten, die Prüfung erwischte daher das Domänen-Administratorkonto, das sich nicht lokal umbenennen lässt. Auf Domänencontrollern meldet die Regel jetzt „nicht anwendbar“. Danke an Mega2945 (#43).

### Neu

- **Domänencontroller (Active Directory, Windows und Samba)**: Der Agent erkennt Domänencontroller und meldet Domäne, AD-Standort, FSMO-Rollen, globalen Katalog und schreibgeschützte DCs. Angezeigt in der Geräteübersicht, als Spalte *AD-Rolle* und als Filter *Domänencontroller* (auch für Smart Groups). Neuer Check-Typ *Active Directory* mit den Modi Replikation fehlerfrei, AD-Sicherung aktuell, Zeit synchron (PDC/Kerberos) und AD-Dienste laufen. Unter Windows liest er die Werte über das PowerShell-Modul ActiveDirectory und hängt deshalb nicht von der Systemsprache ab. Angeregt von Mega2945 (#43).

## [0.41.0] - 2026-12-23

### Behoben

- **Compliance: Windows-Firewall-Regeln ignorierten GPO-Einstellungen**: „Windows-Firewall in allen Profilen an“ und „Firewall protokolliert verworfene Pakete“ lasen nur den lokalen Firewall-Speicher, per Gruppenrichtlinie erzwungene Werte galten daher als fehlgeschlagen. Der Agent liest jetzt den wirksamen Zustand (`-PolicyStore ActiveStore`). Danke an Mega2945 (#35).

### Geändert

- **Responsive Navigation**: Auf schmalen Bildschirmen (unter 1380 px: Smartphone, Tablet und schmale Fenster) klappt die Kopfzeile zu einem Menü-Knopf zusammen; Navigation, Konto, Abmelden, Sprache und Design öffnen sich als Liste darunter und schließen nach der Seitenwahl wieder. Seitenköpfe, Suche und Reiter umbrechen oder scrollen, statt die Seite seitlich zu verschieben. Zwischen 1380 und 1560 px ist die Kopfzeile etwas kompakter, breitere Bildschirme bleiben unverändert. Erster Schritt zu einer durchgehend responsiven Oberfläche.
- **Responsive Geräte-Seite**: Auf schmalen Bildschirmen klappt der Firmen-/Tag-Baum hinter den Knopf „Firmen & Tags“, Liste und Detailansicht stehen untereinander, und unter 640 px wird die Geräteliste zu Karten mit Beschriftung je Wert. Weitere breite Tabellen scrollen seitlich im Rahmen; Schlüssel/Wert-Listen, Raster und das Detail-Panel nutzen eine Spalte. Desktop-Layout unverändert.
- **Responsive Dialoge und Formulare**: Unter 640 px öffnen Dialoge (Einstellungen, Tags, Sammelaktion, Schwachstellen, Netzwerk-Scan, …) im Vollbild mit größerem Schließen-Knopf; die Einstellungs-Navigation wird zu einer waagerecht scrollbaren Leiste; Inline-Formulare stapeln sich, Felder mit fester Mindestbreite dürfen schrumpfen, und Eingabefelder nutzen 16 px Schrift, damit iOS beim Fokussieren nicht zoomt. Desktop-Layout unverändert.
- **Responsive Terminal, Fernsteuerung und Ablauf-Editor**: Das Terminal bekommt auf Touch-Geräten und schmalen Bildschirmen eine Tastenleiste (Esc, Tab, Strg, Strg+C, Pfeile) und eine Höhe, die dem Fenster folgt; die Bedienleiste der Fernsteuerung bricht um; im Ablauf-Editor bilden die Bausteine eine scrollbare Leiste, die Minimap entfällt auf dem Handy. Desktop-Layout unverändert.

### Neu

- **„Agent verbunden“ im Token-Fenster**: Nach dem Erzeugen des Installationsskripts („Computer hinzufügen“) oder eines Tokens (Einstellungen) zeigt das Fenster, welche Agents sich mit diesem Token registriert haben, alle paar Sekunden aktualisiert – man muss das Fenster nicht mehr verlassen, um zu prüfen, ob die Installation geklappt hat. Danke an Mega2945 (#33).
- **Agent jetzt aktualisieren, mit Grund bei Fehlschlag**: Der Gerätekopf hat den Knopf „Agent aktualisieren“, sobald der Agent älter als der Server ist, und die Sammelaktion bietet „Agent aktualisieren“ für viele Geräte – auch bei `disable_auto_update`. Schlägt ein Selbst-Update fehl (automatisch oder angefordert), meldet der Agent den Grund (z. B. kein Schreibrecht, Download fehlgeschlagen); das Gerät zeigt „⚠ Agent-Update fehlgeschlagen“ mit dem Grund, das Befehlsergebnis die Einzelheiten. Wirkt mit Agents ab dieser Version. Danke an Mega2945 (#42).

## [0.40.0] - 2026-12-22

### Behoben

- **Sprache sprang bei der Anmeldung um**: Wer Benutzername und Passwort mit Enter abschickte, löste damit auch den Sprachknopf der Login-Seite aus – die Oberfläche wechselte die Sprache. Außerdem wird die Sprache jetzt beim Benutzer gespeichert und nach dem Anmelden übernommen, auch in einem anderen Browser oder unter anderer Adresse. Wer auf der Login-Seite umschaltet, behält diese Wahl. Danke an Mega2945 (#33).
- **Geräteliste behielt beim Wechsel von Client/Standort die Scrollposition**: Wer in einem Standort nach unten gescrollt hatte und einen anderen wählte, landete an derselben Stelle. Die Liste beginnt jetzt oben. Danke an Mega2945 (#33).
- **Windows: Agent meldete sich selbst als verdächtigen Prozess**: `net localgroup Administrators` (Admin-Inventur) und andere Prozesse, die der Roster-Agent selbst startet, erschienen als „Verdächtiger Prozess“. Prozesse, deren Elternprozess der laufende Agent ist (voller Pfad), werden nicht mehr gemeldet. Danke an Mega2945 (#33).

### Neu

- **winget aus Roster installieren**: Findet die Suche bei „Als Paket“ auf einem Windows-Gerät kein winget, installiert „winget jetzt installieren“ es direkt; für viele Geräte gibt es die Sammelaktion „winget installieren (Windows)“. Das fest hinterlegte Skript (Windows Server 2019/2022, Windows 10 ab 1809) nutzt das PowerShell-Modul Microsoft.WinGet.Client und lässt Geräte mit winget unverändert. Danke an Mega2945 (#33).
- **Statusmeldung während der Installation**: Solange auf einem Gerät Updates, Software-Pakete, Programm-Updates (winget/choco) oder Docker-Images installiert werden, zeigt der Gerätekopf „⏳ Installation läuft“ (bzw. „eingereiht“, bis der Agent sie abholt) und der Patches-Reiter, was gerade läuft, mit den letzten Fortschrittszeilen. Das Panel aktualisiert sich währenddessen alle 5 s. Danke an Mega2945 (#33).
- **Softwareliste zeigt vorhandene Pakete**: Einträge, die schon als verteilbares Paket eingetragen sind, zeigen „✓ Paket: <Name>“ statt des Knopfs „Als Paket“ – erkannt über den Namen, die Paketkennung oder einen Anzeigenamen, der mit dem Paketnamen beginnt („7-Zip 24.08 (x64)“ → „7-Zip“). Danke an Mega2945 (#33).
- **Erlaubte Prozesse und Skripte**: Unter Einstellungen → Sicherheit lassen sich Textstücke (z. B. ein Skriptpfad) je Zeile eintragen. Meldungen „Verdächtiger Prozess“ und „Verdächtiges PowerShell-Skript“, die eines davon enthalten, entfallen – für gewollte Skripte, die regelmäßig laufen. Geprüft wird auf dem Server, es wirkt also ohne Agent-Update. Danke an Mega2945 (#33).
- **Ausstehender Neustart am Gerät sichtbar**: Der Agent meldet bei jedem Check-in, ob ein Neustart aussteht (Windows: Windows Update, Komponentenwartung und umbenannte Dateien; Linux: reboot-required, needs-restarting oder neuerer Kernel). Das zeigt ein Hinweis im Gerätekopf, die neue Spalte „Neustart ausstehend“ der Geräteliste (standardmäßig sichtbar) und eine Filterbedingung – ganz ohne eigenen Neustart-Check. Wirkt mit dem neuen Agent. Danke an Mega2945 (#33).

## [0.39.0] - 2026-12-20

### Neu

- **Geräte nach Tags filtern**: Die linke Leiste der Geräteseite listet die Tags (auch Smart-Tags) mit Geräteanzahl; ein Klick filtert die Liste, Unter-Tags zählen mit. Im Filter gibt es dazu die Bedingung „Tag hat / hat nicht“.
- **Dashboard: Anzahl der Balken einstellbar**: Bei Balken-Kacheln (z. B. Angriffsquellen nach Land) legt „Anzahl Einträge“ fest, wie viele Werte erscheinen; der Rest wird als „Andere“ zusammengefasst.
- **Rootkit-Scan: Ausnahmeliste** (#32, Berrybon): Glob-Muster je Richtlinie, z. B. `fwln*`/`tap*`, damit Proxmox-Bridges im Promiscuous-Modus nicht bei jedem Scan als Fund auftauchen.
- **CVE-Abgleich: Kennzahl „behebbar“** (#30, Berrybon): Die API liefert je Gerät und in der Übersicht zusätzlich, wie viele Treffer eine behobene Version haben.
- **iOS-App für den App Store vorbereitet**: Store-Texte (DE/EN), Datenschutzerklärung der App auf der Doku-Seite (roster-rmm.dev/de/privacy), automatische Screenshots im Simulator und ein Workflow „iOS App Store“, der Build, Texte und Screenshots hochlädt und zur Prüfung einreicht. Die App zeigt in „Mehr“ ihre echte Versionsnummer.
- **Öffentliche Demo mit simulierten Geräten**: Demo-Modus des Servers (`ROSTER_DEMO=true`) mit Hinweis-Banner und Zugangsdaten auf der Login-Seite. Gesperrt ist alles, was vom Server nach außen geht oder andere Besucher aussperrt. Dazu der Simulator `cmd/demo-sim`: 12 erfundene Geräte über das echte Agent-Protokoll, mit Checks, Updates, Docker, Proxmox, Terminal und Dateien, ohne je etwas auszuführen. Einrichtung und täglicher Reset unter `deploy/demo`. Live unter demo.roster-rmm.dev.

### Behoben

- **Dashboard: Letzte Status-Wechsel nutzen die Kachelhöhe**: Die Liste füllt jetzt den Platz, den die Zeile hergibt, statt mit fester Höhe unten in einer hohen Kachel zu hängen. Sie zeigt bis zu 50 Wechsel.
- **CVE-Abgleich genauer** (#26/#30, Berrybon): Linux Mint, LMDE und andere Ubuntu-/Debian-Derivate werden über `/etc/os-release` ihrem Basis-Release zugeordnet, Ubuntu-LTS und Rocky/Alma mit Release-Version. Geräte ohne bekanntes Ökosystem (z. B. unversioniertes Ubuntu, RHEL) werden nicht mehr gegen alle OSV-Ökosysteme abgeglichen; alte Fehltreffer dort verschwinden beim nächsten Scan. CVSS-v4-Bewertungen werden voll berechnet.
- **Patching** (#25, Berrybon): Auf Arch kein Teil-Upgrade einzelner Pakete mehr (nur `pacman -Syu`), bei apt kommen neue Kernel auch im sicheren Modus mit, und unter Windows installiert „alle installieren“ keine Treiber, Feature-Upgrades und optionalen Updates mehr – ausdrücklich ausgewählte schon.
- **Proxmox-Backupzeiten mit Zeitzonen-Versatz**: Meldete ein Agent die Backup-Zeit eines Gasts nicht in UTC, war sie danach nicht mehr lesbar und die Geräteliste brach mit „interner Fehler“ ab. Der Server legt diese Zeiten jetzt in UTC ab.
- **Knöpfe ohne Wirkung (Löschen, Neustart, Updates installieren, Clients/Standorte anlegen oder löschen …)**: Rückfragen liefen über die Browser-Dialoge `confirm`/`prompt`/`alert`. Hat man im Browser einmal „Weitere Dialoge verhindern“ angehakt, beantwortet er sie stumm mit „Abbrechen“, und der Knopf tat scheinbar nichts. Alle Rückfragen, Eingaben und Hinweise erscheinen jetzt als eigener Dialog in Roster (Enter = OK, Escape = Abbrechen).

## [0.38.0] - 2026-12-14

### Neu

- **REST-API dokumentiert**: Neue Doku-Seite „REST-API“ (roster-rmm.dev/de/api) mit Anmeldung per API-Token, Rechten, Fehlerformat, den wichtigsten Endpunkten und Beispielen. Danke an chstoltz (#24).
- **Chocolatey bei Bedarf installieren**: Neue Option in der Sammelaktion „Software installieren“ (nur bei Paketen mit Chocolatey-Kennung). Fehlt Chocolatey auf einem Windows-Gerät und kann winget das Paket nicht übernehmen, installiert der Agent zuerst den Chocolatey-Client über das offizielle Skript. Standardmäßig aus. Danke an Mega2945 (#20).
- **„Anlegen und installieren …“** im Dialog „Als Paket“: speichert das Paket und öffnet gleich die Sammelaktion damit, um es auf ausgewählten Geräten zu installieren (#20).

### Behoben

- **Docker: Image-Update am Container nicht angezeigt**: Container mit voller Image-Angabe wie `docker.io/library/postgres:18` oder `docker.io/apache/tika:latest` wurden ihrem Image (`postgres:18`) nicht zugeordnet. Das Update stand dann nur in der Image-Liste, nicht am Container, in Patches → Docker, bei „Alle mit Update aktualisieren“ und im Check `image_updates`. Image-Angaben werden jetzt einheitlich verglichen (Registry, `library/`, fehlender Tag, Digest). Muster der Automatik wie `postgres*` treffen auch die lange Schreibweise. Danke an Mega2945 (#20).

## [0.37.1] - 2026-12-13

### Behoben

- **Favicon wird nicht angezeigt**: Die SVG-Datei enthielt `--` in Kommentaren, was in XML verboten ist; Firefox und andere strenge Browser verwarfen sie deshalb. Danke an Berrybon (#23).

## [0.37.0] - 2026-12-12

### Hinzugefügt

- **Docker: Image-Updates einspielen**: Im Docker-Tab aktualisiert „⬆ Image aktualisieren“ einen Container mit gemeldetem Update, „Alle mit Update aktualisieren“ alle. Unter Patches → Docker stehen die betroffenen Container der ganzen Flotte mit Auswahl, „Alle aktualisieren“ und einer täglichen Automatik (Freigabeliste und Ausnahmen). Compose-Container erstellt der Agent mit `docker compose pull` + `up -d` für die betroffenen Dienste neu, einzeln gestartete bekommen nur das neue Image. Danke an Mega2945 (#20).

- **Sammelaktion für einzelne Geräte**: Als Ziel gibt es jetzt „Einzelne Geräte“ mit Suche und Mehrfachauswahl. In der Geräteliste öffnet „Skript / Software …“ die Sammelaktion direkt mit den markierten Geräten, etwa um ein Programm nur auf zwei PCs zu aktualisieren. Danke an Mega2945 (#20).

### Behoben

- **Paket aus der Softwareliste: fehlendes winget**: Auf Windows Server, das winget nicht mitbringt, meldete die Suche nur „keine Kennung gefunden“. Jetzt sagt der Dialog, dass winget fehlt, zeigt den PowerShell-Befehl zum Nachinstallieren und sucht ersatzweise bei Chocolatey (auch im Community-Repository). Auch die Softwareverteilung nennt fehlendes winget statt „kein passender Paketmanager“. Danke an Mega2945 (#20).

- **Einstellungen: Scrollen**: Beim Wechsel des Bereichs springt die Ansicht wieder an den Anfang, statt an der Stelle des vorigen Bereichs zu bleiben. Das Mausrad neben dem Einstellungsfenster scrollt nicht mehr die Seite dahinter. Danke an Mega2945 (#20).

## [0.36.1] - 2026-12-12

### Hinzugefügt

- **Favicon**: Der Browser-Tab zeigt jetzt das ▣-Symbol von Roster. Danke an Berrybon (#21).

### Behoben

- **Rootkit-Scan: Fehlalarme in LXC-Containern**: Shebang-Skripte aus „Skript ausführen“ landen nicht mehr ausführbar in `/tmp`, sondern im Zustandsverzeichnis des Agents, und wurden so nicht mehr als „ausführbare Datei in Temp-Verzeichnis“ gemeldet. Standard-Gerätedateien wie `/dev/null` oder `/dev/tty1`, die LXC als reguläre Dateien bereitstellt, gelten nur noch in Containern als unauffällig; auf echten Hosts bleiben sie ein Fund. Danke an Berrybon (#22).

## [0.36.0] - 2026-12-10

### Hinzugefügt

- **Docker: Image-Updates erkennen**: Der Agent prüft täglich, ob die Registry für die Images der Container einen neueren Stand hat (Docker Hub, ghcr.io, quay.io, eigene Registries; Anmeldung aus `docker login`). Der Docker-Tab zeigt „Update verfügbar“ an Image und Container, der Reiter zählt orange; neuer Docker-Check-Modus *Keine Image-Updates in der Registry* (Warnung). Danke an Mega2945 (#20).

- **Paket aus der Softwareliste übernehmen**: In der Softwareliste eines Geräts legt „📦 Als Paket“ ein verteilbares Paket an – unter Windows sucht der Agent die winget- bzw. Chocolatey-Kennung, unter Linux/macOS wird der Paketname übernommen. Danke an Mega2945 (#20).

- **To-dos an Geräten**: Im Gerät lassen sich auf der Übersicht Aufgaben mit Notiz und optionaler Fälligkeit merken, abhaken und wieder öffnen; die Liste ist gemeinsam fürs Team und zeigt, wer was angelegt bzw. erledigt hat. Offene Einträge zeigt die neue Übersichts-Kachel „To-dos“ (überfällige rot), die Geräteliste hat die Spalte „To-dos“.

### Behoben

- **Softwareverteilung aktualisierte vorhandene Pakete ungefragt**: „Installieren“ ließ winget (und apt) ein schon installiertes Paket auf die neueste Version heben – beim Proxmox-Treiberpaket fiel dabei der Netzwerktreiber weg. Installieren lässt vorhandene Pakete jetzt unverändert; zum Aktualisieren gibt es die eigene Aktion **Aktualisieren** (mit Hinweis für Treiberpakete). winget und Chocolatey werden auch gefunden, wenn sie nicht im PATH des Dienstes liegen, und pacman-/apk-Kennungen kommen beim Agent an. Danke an Mega2945 (#20).

- **Falscher Sicherheitsvorfall „Administratorkonten geändert“ auf deutschen Windows-Servern**: Der Agent las `net localgroup` im OEM-Zeichensatz; Gruppen mit Umlaut (z. B. „Domänen-Admins“) erschienen dadurch nach dem Speichern des Vergleichsstands als entfernt und neu hinzugefügt. Die Ausgabe wird jetzt richtig dekodiert, und alte Vergleichsstände lösen keinen weiteren Fehlalarm aus. Danke an Mega2945 (#20).

- **Schwachstellen auf Debian/Ubuntu-Servern zu hoch gezählt**: Server wurden gegen „Debian“ bzw. „Ubuntu“ ohne Release abgeglichen – ein Paket galt dann als verwundbar, sobald irgendein Release betroffen war, und „Behoben in“ stammte aus einem fremden Release (z. B. `~deb12` auf Debian 13). Jetzt mit Release (`Debian:13`, `Ubuntu:24.04`) wie schon bei Container-Images; die Zahlen korrigieren sich mit dem nächsten Scan. Danke an Mega2945 (#20).

## [0.35.0] - 2026-12-10

### Hinzugefügt

- **Zugewiesene Richtlinien am Gerät**: Die Geräteübersicht zeigt unter „Standort“, welche Richtlinien wirken und woher (direkt, über Standort oder Kunde), mit Link zur Richtlinie; in der Geräteliste gibt es dafür die Spalte „Richtlinien“.

- **Abläufe: Baustein „.env-Datei“ und Generatoren**: `.env` anlegen oder einzelne Schlüssel setzen, nur-wenn-fehlt (für Geheimnisse, die bei weiteren Läufen bleiben) oder entfernen – Kommentare und Reihenfolge bleiben, Werte werden compose-sicher gequotet, neue Dateien `0600`, Backup/Diff/Rückrollen. Neue Platzhalter in allen Bausteinen: `{{random:32}}`, `{{random_hex:64}}`, `{{random_base64:32}}`, `{{uuid}}`, `{{sha256:…}}`, `{{sha1:…}}`, `{{md5:…}}`, `{{base64:…}}`, `{{bcrypt:…}}`, `{{htpasswd:benutzer:passwort}}`; Geheimnisse erscheinen in der Vorschau als `••••`.

- **Programme anderer Hersteller aktuell halten (Windows)**: Der Agent meldet über winget und Chocolatey veraltete Programme (Chrome, Firefox, 7-Zip …). Neue Ansicht Patches → Programme mit Aktualisieren je Gerät oder überall, Liste im Gerät unter Patches, und eine tägliche Automatik mit Freigabeliste und Ausnahmen (Platzhalter `*`).

- **Befehle verfallen und lassen sich wiederholen**: Nicht abgeholte Befehle werden nach einer Frist „nicht zugestellt“ und nie mehr ausgeführt (Neustart/Steuerung 1 h, Abfragen 15 min, Skripte/Updates/Installationen 72 h); ohne Ergebnis nach der Zustellung „keine Rückmeldung“. Bisher standen solche Befehle für immer auf „wartet“/„läuft“, und ein Neustart konnte Tage später ausgelöst werden. Skripte, Updates, Installationen, Neustart und Scans lassen sich in der Befehlsliste „Erneut ausführen“.

### Sicherheit

- Ablauf-Läufe (Ansehen, Testlauf, Rollout, Abbrechen, Fortsetzen, Löschen) und Backup-Läufe prüfen jetzt den Daten-Scope des Benutzers; Rollout-Geräte außerhalb des eigenen Bereichs werden ausgeblendet. Bisher schützte nur die zufällige Lauf-ID.

## [0.34.0] - 2026-12-08

### Hinzugefügt

- Anmeldung mit Firmenkonten: **LDAP / Active Directory** über das normale Anmeldeformular und **Single Sign-on per OpenID Connect** (Entra ID, Google, Keycloak, Authentik …) mit eigenem Knopf. Konten entstehen beim ersten Anmelden, die Rolle kommt aus den Gruppen im Verzeichnis bzw. beim Anbieter (bei jeder Anmeldung neu bestimmt, ohne passende Gruppe wahlweise „Zugang verweigern“), lokale Konten werden nie übernommen. Einzurichten unter Einstellungen → Benutzer & Rollen; Bind-Passwort und Client-Secret liegen verschlüsselt. SSO-Konten können auf die Roster-2FA verzichten, wenn der Anbieter MFA erzwingt.

- **Sicherung und Wiederherstellung von Roster selbst**: tägliche automatische Sicherung mit Aufbewahrung, Sicherung auf Knopfdruck und direkter Download unter Einstellungen → Allgemein; `roster-server backup` / `restore` auf der Kommandozeile. Das Format ist datenbankneutral – eine SQLite-Sicherung lässt sich in PostgreSQL einspielen (Umzugsweg, `restore -to`). Gesichert wird bei laufendem Dienst; die Wiederherstellung prüft, ob der Schlüssel passt.

- **Lebenszyklus & Garantie je Gerät**: Inventarnummer, Kaufdatum, Garantieende, Lieferant und Bestellnummer pflegen (Gerät → Inventar → Lebenszyklus & Felder) oder per CSV-Import mit Vorschau übernehmen (Zuordnung über Seriennummer oder Hostname). Der Server meldet nahendes und abgelaufenes Garantieende über die Alarmkanäle; dazu Kachel auf der Übersicht, Filter und Spalten in der Geräteliste, Suche nach Inventarnummer.

- **Prometheus-Endpunkt** `/api/v1/metrics` für Grafana & Co.: Gerätestatus, letzter Kontakt, fehlschlagende Checks/Tasks, ausstehende (Sicherheits-)Updates, Neustart nötig, Schwachstellen, Vorfälle, Compliance, Support-Ende und Garantie je Gerät; Zugang per API-Token mit dessen Daten-Scope – Tokens lassen sich jetzt auch in der Weboberfläche anlegen und widerrufen (Einstellungen → Sicherheit & Protokoll).

- **Proxmox: ZFS-Pull-Replikation als Backup-Nachweis** (Miyagi / `bashclub-zsync`): Gäste mit der ZFS-Eigenschaft `bashclub:zsync` und frischem zsync-Snapshot gelten im Proxmox-Tab, in der Taskleisten-App und im Check „Proxmox-Backups“ als gesichert („ZFS-repliziert“) statt „kein Backup“ (#19, danke @Berrybon).

- **Lizenzübersicht**: gekaufte Software-Lizenzen gegen die tatsächlichen Installationen (Patches → Lizenzen) – Suchmuster mit Ausschlüssen und Live-Vorschau, Zählung je Gerät im eigenen Daten-Scope, Geräteliste je Lizenz, Alarm bei Über-Lizenzierung und Ablauf, Kennzahlen im Prometheus-Endpunkt.

### Geändert

- PostgreSQL: Das Erweitern der Zahlen- und Zeitspalten beim Start schreibt jede Tabelle nur noch einmal statt einmal pro Spalte neu – merklich schneller bei großen Datenbanken.

### Behoben

- Einstellungen: Checkboxen mit Beschriftung (z. B. „TLS prüfen“ bei Proxmox) standen über ihrem Text statt daneben.

### Sicherheit

- Frontend: react-router auf 7.18.7 aktualisiert (Dependabot-Meldungen #2, #3, #18, #19). Davon betraf Roster nur der ReDoS beim Routen-Abgleich – ein präparierter Link konnte den Browser-Tab einfrieren; die Open-Redirect- und SSR-Meldungen betreffen Funktionen, die Roster nicht nutzt (`redirect()`, Data-Router, serverseitiges Rendern).

## [0.33.2] - 2026-12-07

### Behoben

- **PostgreSQL (Discussion #16):** Das Einbinden eines Geräts konnte mit `ungültige Byte-Sequenz für Kodierung »UTF8«: 0x00` scheitern – Agenten melden teils Zeichenketten mit Null-Byte (z. B. Windows-Registry-Werte), die PostgreSQL in Textspalten nicht annimmt. Null-Bytes werden unter PostgreSQL jetzt aus allen String-Parametern entfernt. `TIMESTAMP`-Spalten werden beim Start zu `TIMESTAMPTZ`, damit in lokaler Zeitzone geschriebene Zeiten nicht mehr um Stunden verschoben sind (vorhandene Werte gelten als UTC). Die API-Tests lassen sich jetzt ebenfalls gegen PostgreSQL ausführen (`ROSTER_TEST_POSTGRES_URL`).

## [0.33.1] - 2026-12-05

### Behoben

- **PostgreSQL (Discussion #16):** Eine Neuinstallation mit PostgreSQL brach bei der Migration `0034_unmanaged_devices.sql` ab (Boolean-Vorgabe als `1` geschrieben). Außerdem verglichen mehrere Abfragen Boolean-Spalten mit `0`/`1`, fassten Verlaufs-Zeitfenster auf eine Weise zusammen, die PostgreSQL ablehnt, und `INTEGER`/`REAL`-Spalten waren dort nur 32 Bit breit – RAM- und Plattengrößen über 2 GB ließen sich nicht speichern. Unter PostgreSQL erweitert der Server diese Spalten beim Start auf `BIGINT`/`DOUBLE PRECISION`; bestehende PostgreSQL-Datenbanken werden dabei mit repariert. Die Store-Tests lassen sich jetzt auch gegen PostgreSQL ausführen (`ROSTER_TEST_POSTGRES_URL`).

### Sicherheit

- Abhängigkeiten aktualisiert: go-chi/chi 5.4.0 (#17) und sieben Frontend-Pakete, darunter vite 6.4.6, postcss 8.5.34 und react-router 6.30.6 (#18); damit sind die bekannten Lücken in den Frontend-Build-Werkzeugen behoben. Die chi-Sicherheitsmeldung (Middleware für die Client-IP) betraf Roster nicht, weil es die Client-IP selbst über `trusted_proxies` bestimmt.

## [0.33.0] - 2026-12-05

### Hinzugefügt

- Die Oberfläche zeigt neben „Roster“ die Server-Version und, wenn auf GitHub ein neueres Release liegt, einen „Update“-Hinweis mit Link dorthin. Der Server fragt GitHub höchstens alle 6 Stunden; abschalten mit `update_check: false` / `ROSTER_UPDATE_CHECK=false`. Erst nach der Anmeldung sichtbar.

### Sicherheit
- **Sitzungen und Tokens widerrufen (#7):** Eine Passwortänderung beendet alle anderen Sitzungen und widerruft alle API-Tokens des Kontos; ebenso `server reset-password`, `server disable-2fa` und der 2FA-Reset durch einen Admin.
- **API-Tokens (#6):** Tokens laufen jetzt immer ab (Standard 90 Tage, höchstens ein Jahr). Anlegen nur mit frischer Anmeldung (jünger als 10 Minuten) oder mit Passwort – ein geklautes Session-Cookie wird so nicht mehr zum Dauerzugang, und ein Token kann keine weiteren Tokens erzeugen. Taskleisten-App und iOS-App funktionieren unverändert (sie legen ihr Token direkt nach dem Login an); Tokens der Taskleisten-App laufen nun nach 90 Tagen ab und fragen dann neu nach der Anmeldung.
- **Härtung (#14):** Der Server-Container läuft jetzt als unprivilegierter Nutzer `roster` (uid 10001); der Entrypoint übernimmt beim Start `/var/lib/roster`, bestehende Volumes laufen also weiter (`ROSTER_RUN_AS_ROOT=true` behält root). Basis-Images auf Alpine 3.23 und Node 24 LTS aktualisiert. Neue Proxmox-Hosts prüfen das TLS-Zertifikat standardmäßig (bei selbstsignierten Zertifikaten abwählen). Der HTTP-Server schließt Verbindungen nach 2 Minuten Leerlauf und begrenzt Header auf 64 KiB. Releases enthalten `SHA256SUMS`, GitHub Actions sind auf Commit-SHAs festgelegt. Unter OPNsense signiert der Agent sein lokales pkg-Repo mit eigenem Schlüssel und hält es nur für root zugänglich. Der Flow-Export gibt keine Datenbankfehler mehr an den Client.
- **Agent: keine Shell- oder Options-Einschleusung über Paket- und Benutzernamen (#14):** Paket-Updates unter Linux laufen nicht mehr über `sh -c`; Paketnamen, Paket-IDs, macOS-Update-Bezeichnungen und Benutzernamen für Aktive Reaktionen werden geprüft und dürfen nicht mit `-` beginnen (würden als Option gelesen). Windows-Update-Titel gehen base64-kodiert an PowerShell, weil PowerShell eine Zeichenkette auch an typografischen Anführungszeichen beendet.
- **Anmeldung gehärtet (#14):** Eine Kontosperre wird durch weitere Fehlversuche nicht mehr verlängert, und die enge Grenze (10 Versuche) zählt jetzt je Nutzer *und* Quell-IP – eine weitere kontoweite Grenze über alle IPs (50) bleibt. Bisher konnte jeder im Netz einen Admin dauerhaft ausgesperrt halten. Ein TOTP-Code wird nur einmal angenommen (keine Wiederverwendung innerhalb seiner Gültigkeit). Neue Benutzer brauchen ein Passwort mit mindestens 8 Zeichen. Lässt sich eine benutzerdefinierte Rolle nicht laden, hat der Nutzer keine Rechte statt der Rechte der eingebauten Rolle.
- **Geheimnisse verschlüsselt gespeichert (#8):** TOTP-Secrets, BitLocker-Wiederherstellungsschlüssel, Proxmox-Token-Secrets und die Konfiguration von Alarmkanälen (SMTP-Passwörter, Tokens) liegen jetzt AES-256-GCM-verschlüsselt in der Datenbank. Der Schlüssel liegt außerhalb: `secret.key` neben der SQLite-Datei (beim ersten Start erzeugt, unter Docker im Daten-Volume) oder `secret_key_file` / `ROSTER_SECRET_KEY_FILE` / `ROSTER_SECRET_KEY`. Vorhandene Werte werden beim ersten Start nach dem Update verschlüsselt. **Schlüssel separat sichern** – ohne ihn sind diese Geheimnisse verloren; mit einem unpassenden Schlüssel startet der Server nicht, statt alle 2FA-Konten auszusperren. In älteren Datenbank-Backups können die Werte noch im Klartext stehen.
- **Server-seitige Anfragefälschung (#12):** Nutzer ohne Admin-Rolle können Alarmkanäle (Webhook, ntfy, SMTP) nicht mehr auf interne Adressen richten – privat, Loopback, link-local, CGNAT –, außer das Netz ist in der neuen Einstellung `internal_targets` / `ROSTER_INTERNAL_TARGETS` freigegeben; vom Admin angelegte Kanäle funktionieren weiter und bleiben bearbeitbar. Link-local-Ziele (auch Cloud-Metadaten `169.254.169.254`) und Multicast werden beim Verbindungsaufbau immer abgewiesen, auch wenn ein Hostname später anders auflöst. Proxmox-Hosts anlegen und löschen dürfen nur Admins, und Proxmox-Fehler geben keinen Antwortinhalt mehr wieder. Der Außen-Erreichbarkeitstest verbindet sich nur mit öffentlichen IPs (oder freigegebenen Netzen) – die IP meldet der Agent.
- **Audit-Log (#5):** Einträge speichern jetzt das **Gerät** (mit Hostnamen angezeigt) und eine Detailzeile aus einer festen Liste von Anfragefeldern – etwa das Skript samt Namen, den Zielpfad, Dienst oder Prozess –, nie Passwörter, Tokens oder Konfigurationen; der Pfad behält seine Query (z. B. das Upload-Ziel) ohne geheime Parameter. Öffnen und Schließen eines Terminals (mit Shell, Benutzer und Dauer) und der Start der Fernsteuerung werden protokolliert, und jeder eingereihte Befehl speichert den auslösenden Nutzer (`created_by`). Die Audit-API blättert (`before`, `limit` bis 1000) und filtert (`user`, `device`, `q`); die Einstellungsseite hat Suchfelder und „Ältere laden“.
- **Datei-Token des nativen Viewers (#4):** Das Datei-Token aus `/remote/start` ist jetzt an den Zugang gebunden, mit dem die Fernsteuerung gestartet wurde (Session-Cookie oder API-Token): Abmelden, Widerruf, Passwortwechsel, Löschen oder Herabstufen des Nutzers beenden es sofort. Unabhängig von der Nutzung gilt es höchstens 12 Stunden. Auflisten, Herunter-/Hochladen, Ordner anlegen und Löschen über die HTTP-Endpunkte des Viewers stehen jetzt im Audit-Log, unter dem startenden Nutzer.
- **Daten-Bereich (#3):** Routen, die eine Geräte-, Standort-, Kunden-, Asset- oder Befehls-ID aus Body oder Query nehmen, prüfen jetzt den Bereich des Nutzers: Backup ausführen/aufräumen, Netzwerk-Scan und SNMP-Abfrage, Assets eines Standorts (Liste, Übernehmen, Notiz, Löschen), Werte benutzerdefinierter Felder, Befehlsergebnisse (`/commands/{id}`; BitLocker-Ergebnisse müssen zum Gerät im Pfad gehören), Richtlinien-Zuweisungen und Wartungsfenster (Anlegen und Löschen). **Sammelaktionen** auf Standort, Kunde, Gruppe oder „alle“ erreichten bei eingeschränkten Nutzern bisher die ganze Flotte – jetzt nur Geräte im Bereich. Netzwerk-Scans und SNMP-Abfragen **durch den Server selbst** sind nur noch Admins erlaubt (Teil von #12).
- **Skripte in Richtlinien (#3):** Wer über eine Richtlinie ein Bibliotheksskript einplant (Aufgabe, Skript-Check, Behebung, Backup-Skript oder Folgeaktion, Aktive Reaktion) oder eine Proxmox-Behebung, braucht jetzt zusätzlich das Recht „Geräte bedienen“ – bisher konnte man allein mit dem Richtlinien-Recht beliebige Skripte auf beliebigen Geräten ausführen.
- **Enrollment-Tokens (#2):** Tokens laufen jetzt immer ab (Standard 24 Stunden, höchstens ein Jahr; „0 = nie“ entfällt), und die Nutzungsgrenze wird atomar geprüft – parallele Enrollments können sie nicht mehr überschreiten. Nach dem Enrollment entfernt der Agent das Enrollment-Token aus der `agent.yaml` und beschränkt Konfiguration, State (Agent-Token) und Log auf root – unter Windows per ACL auf SYSTEM und Administratoren; unter `C:\ProgramData` konnte bisher jeder lokale Benutzer sie lesen, auch das Agent-Token. Bestehende Installationen werden beim nächsten Agent-Start nachgezogen. Die Installationsskripte (One-Liner, Setup-Assistent, GPO-Skript) legen die Konfiguration gleich mit diesen Rechten an.
- **Alarmkanäle (#10):** Ändern sich SMTP-Host/-Port oder der ntfy-Server eines Kanals, wird das gespeicherte Passwort/Token nicht mehr übernommen, sondern muss neu eingegeben werden. Bisher konnte ein Nutzer mit Einstellungsrechten das Passwort per „Test“ an seinen eigenen Server umleiten.
- **Mail-Header-Injection (#11):** Von Agents gemeldete Hostnamen werden bei Anmeldung und Check-in von Steuerzeichen befreit, alle Mail-Header-Werte von CR/LF.
- **Client-IP hinter Proxy (#13):** `X-Forwarded-*` zählt nur noch von vertrauten Proxys (neue Einstellung `trusted_proxies` / `ROSTER_TRUSTED_PROXIES`, Standard Loopback und private Netze), und als Client-IP gilt der rechteste Eintrag, den kein vertrauter Proxy angehängt hat – der linke Teil kommt vom Client. Der Produktions-Compose übernimmt die Proxy-Adresse aus `ROSTER_TRUSTED_PROXIES` in der `.env` und die HTTP-Bindung aus `ROSTER_HTTP_BIND` (z. B. `127.0.0.1:80`, wenn der Proxy auf demselben Host läuft).
- **Geheimnisse im Log (#9):** Die Datenbank-URL wird mit maskiertem Passwort geloggt; ein erzeugtes Erst-Admin-Passwort steht nur noch einmal in der Startausgabe (stderr), nicht mehr im strukturierten Log.
- `SECURITY.md` ergänzt und vertrauliche Sicherheitsmeldungen auf GitHub eingeschaltet.

### Behoben

- Anmeldung: Das 2FA-Code-Feld hat jetzt `id`/`name`, damit Passwort-Manager wie Bitwarden und 1Password es erkennen (#15, danke @Berrybon).

## [0.32.0] - 2026-11-27

### Hinzugefügt
- **Gestufter Rollout von Abläufen:** Beim Ausrollen lässt sich wählen, wie viele Geräte den Ablauf gleichzeitig ausführen (alle, 1 = nacheinander, 3, 5, 10) – etwa damit nicht 50 Server auf einmal Images von der eigenen Registry ziehen. Wartende Geräte rücken nach, sobald ein Gerät sein Ergebnis meldet (Offline-Geräte geben ihren Platz nach 30 Minuten frei). Option **Bei Fehler anhalten** stoppt den Rollout nach einem Fehler oder Rollback („Trotzdem fortsetzen“ hebt den Halt auf), **Wartende abbrechen** streicht die noch nicht gestarteten Geräte. Der Rollout läuft serverseitig weiter, auch bei geschlossenem Browser.

## [0.31.4] - 2026-11-23

### Behoben
- **Sperren-Pflege füllte das Write-Ahead-Log:** Jede nachgetragene Zeile kostet im WAL ~20 KB (Zeile plus vier Indizes); bei 2,3 Millionen Altlasten wäre die Platte vollgelaufen, weil SQLite das Log unter Dauerlast nie zurücksetzt. Der Pflegelauf arbeitet jetzt in Runden zu 25.000 Zeilen und kürzt das WAL nach jeder Runde.

## [0.31.3] - 2026-11-23

### Behoben
- **Sperren-Pflege (0.31.2) blockierte Checkins:** Der erste Pflegelauf nutzte den neuen Index nicht – SQLite wählte den Status-Index und las je Häppchen alle 2,4 Millionen „wirksamen“ Zeilen (2 GB), wodurch jede Schreibsperre ~45 s hielt und Checkins mit „database is locked“ scheiterten. Der Index wird jetzt erzwungen, die Häppchen sind kleiner (5.000 statt 20.000 Zeilen).
- **Write-Ahead-Log wuchs unbegrenzt:** Unter Dauerlast (immer ein Leser aktiv) setzte SQLite das WAL nie zurück – live 2,8 GB, jede Seitensuche lief durch das ganze Log. Der Server kürzt das WAL jetzt alle 10 Minuten und nach jedem Pflegelauf.

## [0.31.2] - 2026-11-23

### Behoben
- **Langsames Dashboard und Sicherheitsübersicht (8–13 s), langsame Checkins:** Die Tabelle `ip_blocks` war auf 2,6 Millionen Zeilen gewachsen (2 GB mit Indizes). Abgelaufene Flottensperren wurden nie als abgelaufen markiert, galten 14 Tage als „wirksam“ und jede Übersicht las 30 Tage Sperren. Jetzt: Abgelaufene Sperren werden stündlich nachgetragen und nach 2 Tagen gelöscht (häppchenweise, ohne Checkins zu blockieren), Übersichten lesen 7 Tage, und Sicherheitsübersicht sowie Dashboard-Kennzahlen werden im Hintergrund vorberechnet, sodass die Oberfläche nie wartet.

### Hinzugefügt
- Einstellungen → Sicherheitsüberwachung: **eigene Sperrdauer für gelistete IPs** (Standard 7 Tage). Eine kurze Dauer sperrt dieselben bekannten Angriffsquellen täglich neu auf jedem Gerät – bei 24 Stunden waren das rund 180.000 Einträge und Befehle am Tag auf 65 Geräten.

## [0.31.1] - 2026-11-13

### Behoben
- **Fehlalarm „Angriffsmuster“ durch Mail-Clients:** Beim Einrichten von Postfächern fragen Outlook, Apple Mail und Thunderbird dutzendfach `/autodiscover/autodiscover.xml`, `/.well-known/autoconfig/…` usw. ab; auf einem Webserver ohne Autodiscover zählte jeder 404 als verdächtige Anfrage, und die Kunden-IP wurde flottenweit gesperrt. Solche Client-Sonden (Autodiscover/Autoconfig, `/.well-known/…`, `sitemap.xml`, `wpad.dat`, `browserconfig.xml` …) zählen nicht mehr (Agent-Update je Gerät nötig).

### Geändert
- Der Vorfall „Angriffsmuster“ verlangt jetzt **Pfad-Vielfalt**: mindestens 5 verschiedene Pfade (neue Einstellung „… davon verschiedene Pfade“) unter den verdächtigen Anfragen – ein Scanner probiert viele Pfade, ein hakender Client wiederholt dieselben. Wirkt serverseitig sofort, auch für ältere Agents.
- Sicherheit → Sperren: Die Suche nach einer IP findet auch Netzsperren (`…/24`), die sie enthalten; neues Feld **IP überall freigeben** schickt die Freigabe an alle überwachten Geräte, auch ohne Eintrag in der Liste, und weist auf enthaltende Netzsperren hin.

## [0.31.0] - 2026-11-12

### Sicherheit
- **Schutz gegen Passwort-Raten:** 10 Fehlversuche (Passwort oder 2FA-Code) sperren Quell-IP und Konto für 15 Minuten; ungültige Enrollment-Tokens werden genauso begrenzt. Unbekannte Nutzernamen dauern jetzt so lange wie falsche Passwörter (keine Nutzer-Erkennung über die Antwortzeit), und höchstens vier argon2-Passwortprüfungen laufen gleichzeitig – vorher konnte eine Flut von Anmeldeversuchen den Server in den Speichermangel treiben (je 64 MB).
- **Schutz vor fremden Seiten:** Ändernde Anfragen mit Cookie-Sitzung werden abgewiesen, wenn sie von fremder Herkunft kommen (`Sec-Fetch-Site`/`Origin`); die WebSockets für Terminal und Fernsteuerung akzeptieren nur noch die eigene Herkunft statt jeder (`OriginPatterns: *`). Native Clients sind nicht betroffen (Token-Anmeldung).
- **Sicherheits-Header** auf allen Antworten (`X-Frame-Options: DENY`, `frame-ancestors 'none'`, `nosniff`, `Referrer-Policy`, HSTS hinter TLS) – die Weboberfläche lässt sich nicht mehr für Clickjacking einbetten.
- **Dateiübertragungen an Geräte gebunden:** Ein Agent darf nur die Datei seines eigenen offenen Lesebefehls hochladen (bisher konnte jeder angemeldete Agent beliebige Daten unter beliebigem Schlüssel ablegen und die Platte des Servers füllen); wartende Uploads holt nur das Zielgerät ab, bereitgestellte Dateien nur das passende Gerät. Uploads ohne `Content-Length` werden abgelehnt (`411`), damit die Platzprüfung nicht umgangen werden kann.
- `X-Forwarded-For` zählt nur noch mit `ROSTER_BEHIND_PROXY=true` (Audit-Log, Anmeldesperren, Install-Skript-URL).

## [0.30.2] - 2026-11-11

### Hinzugefügt
- Einstellungen → Downloads zeigt die **Version jedes Viewer- und Tray-Pakets** (und markiert Pakete, die älter als der Server sind). Die Zeile darunter heißt jetzt „Server-Version“ – bisher stand dort nur die Version des Servers, deshalb fielen veraltete Pakete nicht auf.

## [0.30.1] - 2026-11-11

### Geändert
- Audit-Log: Ordner- und Mehrfachübertragungen im Dateimanager des Viewers erscheinen als **ein zusammengefasster Eintrag** (was, wohin, Anzahl Dateien, Datenmenge, Ordner, fortgesetzte Dateien) statt einem je Datei – ein großer Ordner verdrängt nicht mehr alles andere aus der Audit-Ansicht. Einzelne Dateien werden weiter einzeln protokolliert.

## [0.30.0] - 2026-11-11

### Geändert
- **Web-Dateibrowser und Drag & Drop auf den Fernsteuerungs-Bildschirm** nutzen ebenfalls den direkten Datei-Kanal (Agent ab 0.29.0): Der Server reicht Uploads und Downloads direkt zum Agent durch – ohne Zwischendatei und ohne einen Befehl je Datei; Ordnerlisten erscheinen sofort statt nach einigen Sekunden, Downloads laufen als normale Browser-Downloads. Ältere Agents nutzen automatisch den bisherigen Weg.

### Sicherheit
- Dateiaktionen über den direkten Kanal werden **protokolliert**: jedes Hoch- und Herunterladen, Löschen und Ordner-Anlegen aus dem Dateimanager des nativen Viewers oder dem Web-Dateibrowser steht mit Nutzer, Pfad und Größe im Audit-Log (bisher nur „Fernsteuerung gestartet“).

## [0.29.0] - 2026-11-11

### Hinzugefügt
- Dateimanager im Viewer (F9): **Mehrfachauswahl** (Leertaste/Einfg, Strg+Klick, Umschalt+Klick, Strg+A) – mehrere Dateien und Ordner auf einmal kopieren oder löschen. Gibt es Dateien am Ziel schon, fragt er einmal: **überschreiben**, **überspringen, wenn gleich groß** oder **alle überspringen**. Die Fußzeile zeigt Dateien, Datenmenge, Geschwindigkeit und Restzeit mit Balken; Esc bricht ab.
- **Fortsetzen:** Dateien werden als `*.roster-part` geschrieben und erst vollständig umbenannt; erneutes F5 setzt abgebrochene Dateien fort, kurze Verbindungsabbrüche werden automatisch wiederaufgenommen.

### Geändert
- Dateimanager im Viewer ist **deutlich schneller**: ein direkter Datei-Kanal durch den Tunnel (eine Verbindung für alle Dateien, gestreamt, ohne Zwischenstation auf dem Server) ersetzt einen Befehl in der Warteschlange je Datei – lokal 300 kleine Dateien in 0,1 s statt rund 6 s pro Datei, 1 GB in etwa einer Sekunde. Braucht Agent 0.29.0; ältere Agents nutzen weiter den alten Weg.

## [0.28.0] - 2026-11-11

### Hinzugefügt
- Nativer Viewer und Taskleisten-App zeigen ihre Version: der Viewer im Fenstertitel („· Viewer 0.28.0“), die Tray-App in der Fußzeile; beide melden „Update … verfügbar“, wenn der Server neuer ist (die Tray-App in Rot). `--version` gibt sie aus.

### Behoben
- **Einstellungen → Downloads lieferte veraltete Viewer- und Tray-Pakete aus** (Stand September/Oktober): ein mit `make server` gebauter Server baute sie nicht neu. `make server` bettet Viewer und Tray (Linux x86-64/ARM64, Windows) jetzt in der Version des Servers ein – damit kommen Dateiübertragungen über 32 MB und die Fortschrittsanzeige auch im nativen Viewer an.

## [0.27.0] - 2026-11-11

### Geändert
- Dateiübertragung (Dateibrowser, Drag & Drop auf den Fernsteuerungs-Bildschirm, Dateimanager des nativen Viewers): **bis 4 GB statt 32 MB**. Dateien werden gestreamt – der Server hält sie als Zwischendatei neben der Datenbank statt im Arbeitsspeicher (prüft vorher den freien Platz) und löscht sie direkt nach der Abholung; der Agent schreibt in eine Zwischendatei und benennt sie erst nach vollständigem Empfang um, ein Abbruch hinterlässt also nie eine halbe Datei; die Übertragung läuft im Hintergrund, der Agent meldet sich weiter. Die Weboberfläche zeigt den Upload in Prozent und den Fortschritt auf dem Gerät; das Warten bricht nicht mehr nach einer Minute ab, solange der Agent Fortschritt meldet. Große Uploads an Agents vor 0.27.0 werden mit klarem Hinweis abgelehnt (die konnten nur 32 MB).

## [0.26.0] - 2026-11-10

### Hinzugefügt
- Fernsteuerung unter Linux: **Zwischenablage-Abgleich** in beide Richtungen – X11 über die CLIPBOARD-Auswahl, Wayland über das Data-Control-Protokoll (labwc/Raspberry Pi OS, Sway, Wayfire, niri, Hyprland).

## [0.25.0] - 2026-11-10

### Hinzugefügt
- Fernsteuerung unter **Linux**: echter Bildschirm, Maus und Tastatur statt des Farbverlauf-Testbilds – Wayland mit wlroots (labwc auf Raspberry Pi OS, Wayfire, Sway, niri, Hyprland) über `wlr-screencopy` und virtuellen Zeiger/virtuelle Tastatur sowie X11 über den X-Server mit XTEST. Der Agent findet die Sitzung des angemeldeten Nutzers selbst, nichts nachzuinstallieren. GNOME/KDE unter Wayland und andere Systeme zeigen einen klaren Hinweis statt des Testbilds; ohne Sitzung wartet der Viewer auf eine Anmeldung.

## [0.24.1] - 2026-11-09

### Behoben
- Abläufe: Läufe/Abläufe löschen sowie Testlauf und Rollout starten nutzen nicht mehr die Rückfrage des Browsers – nach „Weitere Dialoge verhindern“ beantworten Browser sie stumm mit „Abbrechen“, der Löschen-Knopf schien wirkungslos (außer mit offener Konsole). Der Knopf fragt jetzt selbst („Sicher? Nochmal klicken“).

### Neu
- Ablauf-Editor: Rückmeldung beim Speichern – „✓ Gespeichert um …“ nach dem Speichern und „● Ungespeicherte Änderungen“ beim Bearbeiten.

## [0.24.0] - 2026-11-09

### Behoben
- Abläufe: Der Baustein *Zurückrollen* mit „Dienste neu starten“ fährt jetzt das **ganze Compose-Projekt** hoch – bisher gingen nur die von *Dateien finden* gefundenen Dienste (z. B. php-fpm) zurück, web/cron liefen mit dem neuen Image weiter.

### Neu
- Abläufe: fünf neue Bausteine – **Dateisystem** (`mkdir`/`chmod`/`chown`/`file`, idempotent, Zurückrollen entfernt neu angelegte Verzeichnisse/Dateien und stellt Rechte/Besitzer wieder her), **Befehl im Container** (`docker exec` in einem Compose-Dienst, z. B. Cache leeren/Migrationen), **Datenbank sichern** (Dump aus MySQL/MariaDB, MongoDB, PostgreSQL mit Zugangsdaten aus der Container-Umgebung, gzip, behält die neuesten N, bleibt beim Zurückrollen erhalten), **Docker aufräumen** (namenlose oder ungenutzte Images, Vorschau listet sie) und **Benachrichtigen** (vom Server über die Alarm-Kanäle verschickt, auch im Wartungsfenster). Jeder Baustein bekommt die optionale Bedingung **„Nur ausführen, wenn …“** (leerer Wert = überspringen, `!` = nur wenn leer). *Prüfen* kann testen, ob ein **Pfad existiert**. Die Vorschau merkt sich, was frühere Zeilen anlegen würden. Vorlage *Compose: Version anheben, wenn älter* erweitert: optionale DB-Sicherung, Volume-Verzeichnis mit Bind-Volume, Befehl nach dem Update, Aufräumen, Erfolgs-/Fehlermeldung.

## [0.23.3] - 2026-11-09

### Behoben
- Abläufe, *Dateien finden* (Compose-Image): Der **Image-Name genügt** (`php-fpm-prod` findet `registry…/docker/php-fpm-prod`), `*` wirkt als Platzhalter. Bisher passte nur das vollständige Repository. Der Versionsvergleich ignoriert **Anhängsel** wie `_tp` (`2.4.0_tp` gilt als 2.4.0 – bisher nicht vergleichbar, solche Server wurden als „nicht betroffen“ übersprungen). Neuer Platzhalter `{{value.suffix}}`; die Vorlage *Compose: Version anheben, wenn älter* behält das Anhängsel (`2.4.0_tp` → `2.5.0_tp`).

## [0.23.2] - 2026-11-09

### Geändert
- Abläufe, *YAML ändern*: Ein Wert in Kurzform (`{driver: local, driver_opts: {…}}`, `[a, b]`) wird beim Anlegen als eingerückter Block geschrieben – ein benanntes Volume mit Treiber-Optionen passt jetzt in eine `ensure`-Zeile. `{}`/`[]` bleiben, wie sie sind.

## [0.23.1] - 2026-11-09

### Neu
- Abläufe: **YAML-Änderungen ausprobieren** – *Ausprobieren …* am Baustein *YAML ändern* öffnet ein Fenster mit drei Spalten (Eingabe-YAML + Parameterwerte | Operationen, direkt im Baustein | Live-Vorschau als Diff oder Ergebnis, mit Meldung je Operation). Gerechnet wird serverseitig mit demselben Code wie im Agent (`POST /flows/yaml-preview`); nichts wird gespeichert oder ausgeführt. YAML-Logik und Diff liegen jetzt in gemeinsamen Paketen (`internal/shared/yamledit`, `textdiff`).

## [0.23.0] - 2026-11-09

### Neu
- Abläufe: neue Bausteine **Wert lesen** (YAML/JSON-Pfad oder `.env`-Schlüssel, Image-Tag/-Repository herauslösen → `{{steps.ID.value}}`) und **YAML ändern** (`set`/`append`/`ensure`/`delete` mit Klammer-Erweiterung `{web,php-fpm,cron}` und `{{value.repo}}`; Änderungen positionsgenau, Kommentare, Anführungszeichen und Einrückung bleiben; Ergebnis wird vor dem Schreiben geprüft, Backup/Diff/Vorschau, idempotent). *Prüfen* vergleicht **Versionen** (`version_lt` … `version_eq`) und kann bei Nichterfüllung den **Ablauf ohne Fehler beenden** („sonst nichts tun“). Vorlage **Compose: Version anheben, wenn älter** (php-fpm-Tag lesen, < 2.5.0 → web/php-fpm/cron anheben, Mount + Volume eintragen, pull, up, prüfen, bei Fehler zurück). JSON-Schema erweitert (Formatversion bleibt 1).

## [0.22.0] - 2026-11-09

### Neu
- Abläufe: **Austauschformat `roster-flow` (Version 1)** – Ablauf als `<name>.roster-flow.json` exportieren (Liste und Editor) und auf einem anderen Server importieren (Upload oder Einfügen, *Prüfen* validiert ohne Änderung; gleichnamige Abläufe bleiben unberührt, der Import heißt „Name (Import)“). Bibliotheks-Skripte werden beim Export eingebettet. Veröffentlichtes **JSON-Schema** `https://roster-rmm.dev/schemas/roster-flow-1.schema.json` für Prüfung/Vervollständigung im Editor. API `GET /flows/{id}/export`, `POST /flows/import` (`?dry_run=1`).

## [0.21.6] - 2026-11-07

### Neu
- Container-Sicherheit: Zahl der **behebbaren** Treffer je Image (Docker-Tab und *Sicherheit → Container*), Filter „nur behebbare“, Kopf-Badge „mit behebbaren kritisch/hoch“, Sortierung behebbare kritisch/hoch zuerst. Wo Debian eine eigene Dringlichkeit vergibt (unimportant/low/medium/high), ersetzt sie die allgemeine CVSS-Stufe.

### Behoben
- Container-Sicherheit: „Behoben in“ kommt nur noch aus dem Release des Images (z. B. Debian 13). Bisher stand dort teils eine Version aus einem anderen Release (Debian 14 `8.21.0~rc2-1` bei curl in trixie) – als ließe sich das mit einem neuen Image beheben. Offene Treffer zeigen jetzt „noch kein Fix“. Container-Scans übernehmen keine Fix-Angaben mehr aus Host-Scans. Migration 0079 gleicht alle Images einmal neu ab.

## [0.21.5] - 2026-11-07

### Behoben
- Container-Sicherheit: Image-Scans und ihre Schwachstellen verschwinden bei jedem Checkin, sobald kein Container (laufend oder gestoppt) das Image mehr nutzt – z. B. das alte `jrcs/letsencrypt-nginx-proxy-companion` nach der Umstellung, das lokal bis zu `docker image prune` liegen bleibt. Bisher blieben sie unter *Sicherheit → Container* stehen, bis das Image selbst gelöscht war; Hosts ohne Container/Images verlieren jetzt auch alle Scans und Datenbank-Bestände.

## [0.21.4] - 2026-11-07

### Behoben
- Abläufe: Beim Öffnen eines gespeicherten Laufs aus dem Verlauf zeigt der Assistent jetzt die Parameter und den Vorschau-Server dieses Laufs statt der Standardwerte des Ablaufs.

## [0.21.3] - 2026-11-07

### Geändert
- Abläufe: *Dateien finden* trifft nie die eigenen Backups (`*.roster-bak-*`, `*.roster-tmp`) – bisher erfasste ein Muster wie `verzeichnis/*` sie beim zweiten Lauf. *Text ersetzen* ohne Treffer **beendet den Ablauf jetzt ohne Fehler** (Status „nicht betroffen“: Gerät schon umgestellt), pull/up/Neustart entfallen; die Option „Weitermachen, auch wenn nichts ersetzt wurde“ behält das alte Verhalten.

## [0.21.2] - 2026-11-07

### Neu
- Abläufe: Ablauf **kopieren** (Liste und Editor, „Name (Kopie)“; im Editor wird der aktuelle, auch ungespeicherte Stand kopiert) und **einzelne Läufe löschen** im Lauf-Verlauf. Route `POST /flows/{id}/copy`, `DELETE /flow-runs/{id}`.

## [0.21.1] - 2026-11-07

### Behoben
- Abläufe: Der Baustein *Docker Compose* funktioniert jetzt auch nach *Dateien finden* im Pfad-Modus – Compose-Dateien unter den Treffern (docker-compose*.yml, compose*.yaml) werden zum Projekt (Name aus den Labels laufender Container im Verzeichnis, sonst der Ordnername). Bisher brach die Vorschau mit „kein Compose-Projekt bekannt“ ab.

## [0.21.0] - 2026-11-07

### Neu
- **Abläufe (Flow-Designer).** Neue Seite *Abläufe*: Bausteine (Dateien finden, Text ersetzen, Docker Compose, Befehl/Skript, API abfragen, Prüfen, Zurückrollen, Warten) auf einer Zeichenfläche (React Flow) über die Ausgänge ok/Fehler verbinden, mit Parametern und Platzhaltern (`{{param.X}}`, `{{steps.ID.value|out|json.pfad}}`, Gerätefelder). Der Agent führt den Graphen nativ aus (Befehl `run_flow`) – Vorschau als Trockenlauf mit Diffs auf einem Server, Testlauf auf diesem Server, danach Rollout auf Firma/Standort/Tag/alle oder die betroffenen Geräte. Backup je Datei, automatisches Zurückrollen bei unverbundenem Fehler-Ausgang, Lauf-Verlauf. Vorlagen: *Image in Compose ersetzen* (auch aus *Sicherheit → Container*: „Image ersetzen …“), *Wert in Datei ersetzen und Dienste neu starten*, *API abfragen und Wert eintragen*. Migration 0078.

## [0.20.2] - 2026-11-06

### Neu
- **OPNsense: Agent übersteht Firmware-Upgrades.** Der Agent registriert sich beim Start als OPNsense-Plugin `os-roster-agent`: lokales Paket, gebaut mit dem `pkg` der Firewall (ABI `FreeBSD:*:amd64`, sonst Host-ABI), lokales Repo `/var/lib/roster/pkg` (+ `/usr/local/etc/pkg/repos/roster.conf`), Eintrag in der `config.xml` per `register.php`, Dienst über `/etc/rc.conf.d/rosteragent`. Läuft nach jedem Selbst-Update erneut. Fehlen nach einem Upgrade Dateien, unter System → Firmware → Plugins neu installieren. Das Installationsskript schreibt zusätzlich `/etc/rc.conf.d/rosteragent`.

## [0.20.1] - 2026-11-06

### Neu
- **Sicherheit → Container:** Flottenübersicht aller Container-Images (über Geräte gebündelt, Filter kritisch/hoch und SSH/FTP/Telnet, aufklappbar mit Geräten und Treffern) und Datenbank-Bestand aller DB-Container mit Link zu den Datenbank-Abweichungen. Route `GET /security/containers`.

## [0.20.0] - 2026-11-06

### Neu
- **Container-Sicherheit.** Der Agent liest je Image eines laufenden Containers einmal täglich per `docker exec` os-release und Paketliste (apk/dpkg/rpm); der Server gleicht sie mit dem versionierten Ökosystem (Alpine 3.x, Debian 12, Ubuntu 24.04, Rocky/Alma) gegen OSV.dev ab. Ergebnis je Image im Docker-Tab (Basis-OS, Pakete, kritisch/hoch, erkannte Dienste wie sshd/ftpd, „nicht prüfbar“ bei distroless), vollständige Liste im Tab Schwachstellen und in der Flotten-Schwachstellenansicht („Container-Images“). Button „Images neu scannen“, Befehl `scan_images`. Migration 0077.
- **Datenbank-Abweichung (`db_change`).** In MongoDB-, MySQL/MariaDB- und PostgreSQL-Containern listet der Agent je Checkin Datenbanken samt Collection-/Tabellenzahl (Zugangsdaten aus der Container-Umgebung, werden nie übertragen). Der Server vergleicht mit dem vorigen Checkin und meldet den Vorfall „Datenbank-Abweichung“: neue Datenbank = Warnung; gelöschte oder geleerte Datenbank, Erpresser-Namen (README/WARNING/RECOVER/…) oder „Daten weg + Hinweis-Datenbank“ = kritisch. MITRE T1485/T1486, Active-Response-Auslöser (Skript). Docker-Tab zeigt den Bestand je Container.
- **Docker-Checks:** Modi „Datenbanken im Container“ (Erwartungsliste, optional Container-Filter) und „Kein Image älter als N Tage“ (nutzt den neuen Image-Erstellzeitpunkt).

### Behoben
- CVE-Scan: „Behoben in“ nimmt jetzt die Version des abgefragten Ökosystems/Releases (Ubuntu/Debian-Datensätze führen je Release einen Eintrag; bisher stand oft die Version eines älteren Releases da).

## [0.19.1] - 2026-11-05

### Neu
- Ubuntu **Phased Updates**: Der Agent fragt per `apt-get -s dist-upgrade` ab, welche Updates apt wegen Phasing zurückstellt, und markiert sie in der Update-Liste (Badge „zurückgestellt (Phasing)“). Die Installationsaktionen am Gerät, in der Sammelaktion und auf der Patches-Seite bekommen die Option **Phased Updates sofort installieren** (`APT::Get::Always-Include-Phased-Updates=true`). Ohne sie überspringt apt diese Pakete – das sah aus, als würde dist-upgrade nicht alles installieren. Migration 0076.

## [0.19.0] - 2026-11-03

### Neu
- Datei-Integrität **Who-Data**: Mit dem Richtlinienschalter „Verursacher von Dateiänderungen ermitteln“ pflegt der Agent unter Linux auditd-Watch-Regeln (`-w <Pfad> -p wa -k roster_fim`, gelesen per `ausearch --checkpoint`) und setzt unter Windows Erfolgs-SACLs auf die überwachten Pfade und liest die Ereignisse 4663/4660. Änderungen tragen dann Benutzer und Prozess in der Ereignisliste (Spalte „Wer“) und in Benachrichtigungen. Migration 0075 ergänzt auch die Richtlinienschalter für Systemzustand und Rootkit-Prüfung.

### Neu
- Compliance-Katalog von 48 auf 106 Regeln in Richtung CIS Level 1 ausgebaut: Linux (SSH-Leerlauf/Grace/leere Passwörter/rhosts/Sessions/LogLevel, pam_pwquality und pam_faillock, Passwortalterung und umask, Cron-Rechte und cron.allow, Logdatei-Rechte, Sticky-Bit, Mount-Optionen von /tmp und /dev/shm, Home-Rechte, sysctl rp_filter/log_martians/Redirects/Source-Route/ICMP-Broadcasts/kptr_restrict, persistentes journald, unnötige Dateisystemmodule) und Windows Server (Kennwortchronik/-alter, Sperrdauer, anonyme Aufzählung, SMB-Signierung, nur NTLMv2, RDP-Leerlauf, Bildschirmsperre, Firewall-Protokoll, Remoteregistrierung, Druckwarteschlange, WinRM Basic/unverschlüsselt, NetBIOS, Defender Cloud/PUA, UAC sicherer Desktop, SEHOP, DEP, PowerShell-Skriptblock-Protokollierung, Überwachungsrichtlinien für Anmeldung/Kontenverwaltung/Prozesserstellung/Richtlinienänderung, Protokollgrößen, zwischengespeicherte Anmeldungen, Autologon) – PowerShell-3-tauglich (`net accounts`, WMI, `auditpol` per GUID, `bcdedit`). Jede Regel trägt **Framework-Referenzen** (CIS, PCI DSS, ISO 27001) als Badges mit Rahmenwerk-Filter in Geräte-, Flotten- und Richtlinienansicht, dazu englische Beschreibungen und Empfehlungen.

### Neu
- **Rootkit- und Malware-Prüfung** (Richtlinienschalter): Einmal täglich sucht der Linux-Agent nach versteckten Prozessen (antworten auf `kill(pid,0)`, fehlen aber in `/proc`), einem gefüllten `/etc/ld.so.preload`, versteckten Kernelmodulen, Schnittstellen im Promiscuous-Modus, ausführbaren/setuid-/ELF-Dateien in `/tmp`, `/var/tmp`, `/dev/shm`, regulären Dateien in `/dev` und bekannten Rootkit-Pfaden (Reptile, Diamorphine, Jynx, BEURK). Befunde werden zum kritischen Vorfall **Rootkit-Hinweis**. Laut Datei-Integritätsprüfung neue oder geänderte Dateien werden mit ClamAV (`clamdscan`/`clamscan`, Linux) bzw. Defender (`MpCmdRun`, Windows) geprüft, falls vorhanden → kritischer Vorfall **Malware**. Knopf „Rootkit-Prüfung jetzt“ im Geräte-Tab Datei-Integrität.

### Neu
- **Systemzustand überwachen** (Richtlinienschalter): Der Agent vergleicht stündlich lauschende Ports, Kernelmodule, Cron-Einträge, UID-0- und Administratorkonten, aktivierte systemd-Units/Timer (Linux), Autostart-Dienste und geplante Aufgaben (Windows, über `net localgroup`/WMI/`schtasks`, Server-2012-tauglich) sowie launchd-Jobs (macOS) mit seiner Baseline. Jede Änderung wird zum Vorfall **Systemänderung** (kritisch bei neuem UID-0- oder Administratorkonto), aufgelistet als „+ neu, - weg“.

### Neu
- Datei-Integritätsprüfung umfasst die **Windows-Registry**: Regelpfade wie `HKLM\SOFTWARE\…`, `HKU\*\…` (alle geladenen Benutzerprofile; `HKCU` wird darauf abgebildet) oder `HKCR\…`. Schlüssel zählen wie Verzeichnisse, Werte wie Dateien (Hash über Typ und Daten), neue oder entfernte Unterschlüssel werden gemeldet (z. B. ein neuer Dienst). Die Richtlinie bekommt einen Knopf mit 18 Registry-Standardpfaden: Run/RunOnce (Maschine, WOW6432Node, je Benutzer), Winlogon, Image File Execution Options, AppInit_DLLs, Dienste, LSA, Session Manager, Browser Helper Objects, Aufgaben-Cache, UAC-Richtlinien, Terminal Server, Defender-Ausnahmen.

### Neu
- Log-Quellen: neue Formate **HAProxy** (HTTP-Log), **Traefik** (JSON oder Common Log), **MySQL/MariaDB**-Fehlerprotokoll (Access denied, Host not allowed) und **Firewall-Drops** (iptables/nft/ufw-Kernel-Log, Windows `pfirewall.log`), dazu `apache_access` als Alias des Combined Log. Neue Quelltypen **systemd-Journal** (Ziel `kernel` oder eine SYSLOG_IDENTIFIER-Kennung – nft-/iptables-Protokolle auf Hosts ohne rsyslog) und **Docker-Ereignisse** (`exec` im Container, Start/Stop/Die). Vorlagen für alle in der Richtlinie.
- Neue Vorfälle **Portscan** (≥ N verschiedene Zielports einer IP im Brute-Force-Fenster, Standard 10, Einstellungen → Sicherheitsüberwachung; automatische Sperre wie bei Brute-Force) und **Befehl im Container** (`docker exec`).

### Neu
- Windows-Anmeldeüberwachung liest neben dem Sicherheitsprotokoll jetzt auch **System** (7045 Dienst installiert) und **PowerShell/Operational** (4104 Skriptblock), mit eigenem Cursor je Protokoll, und wertet 4698/4702 (geplante Aufgabe angelegt/geändert), 1102 (Sicherheitsprotokoll gelöscht) und 4688 (Prozessstart – nur verdächtige Muster: certutil-/bitsadmin-Downloads, kodiertes oder verstecktes PowerShell, mimikatz/procdump/psexec, vssadmin delete shadows, wevtutil cl, schtasks /create, net user, Office startet Shell, …) aus. Neue Vorfallsarten **Persistenz** (Warnung), **Protokoll gelöscht** (kritisch) und **Verdächtiger Prozess** (Warnung). Voraussetzungen: Überwachungsrichtlinie „Prozesserstellung“ mit Befehlszeile, „Andere Objektzugriffsereignisse“, Skriptblock-Protokollierung (fehlende Protokolle werden übersprungen).

### Neu
- **Bedrohungsdaten**: Der Server lädt täglich fünf öffentliche Blocklisten (Spamhaus DROP, blocklist.de, Feodo Tracker, CINS Army, Tor-Exit-Nodes; in der Datenbank zwischengespeichert, Feeds einzeln wählbar). Quell-IPs von Vorfällen, Anmeldungen und Sperren werden mit dem Listennamen markiert, beide Listen lassen sich auf gelistete IPs filtern. Eine gelistete IP erzeugt beim ersten Fehlversuch, Scan-Treffer oder Firewall-Drop den Vorfall **Bekannte Angriffsquelle** und wird sofort flottenweit gesperrt – unabhängig von Schwellwerten und vom allgemeinen Flottensperren-Schalter (Einstellungen → Sicherheitsüberwachung; Nie-sperren-Liste und private Adressen bleiben ausgenommen). Neuer Tab Sicherheit → **Bedrohungsdaten** mit Feed-Status, Aktualisieren und IP-Nachschlagen; Migration 0074.

### Neu
- Sicherheit → Vorfälle: Jeder Vorfall trägt seine **MITRE-ATT&CK-Techniken** (z. B. T1110 Brute Force, T1070.001 Clear Windows Event Logs) als Links in die ATT&CK-Matrix, die Liste lässt sich nach Technik filtern. Der Katalog der Vorfallsarten (`GET /security/kinds`) ist jetzt die eine Quelle für Server, Richtlinien und Oberfläche.
- Einstellungen → Sicherheitsüberwachung: **Schweregrad je Vorfallsart** überschreibt den Standard (Info unterdrückt die Benachrichtigung, die automatische Reaktion läuft trotzdem).

## [0.18.19] - 2026-11-03

### Geändert
- Agent: Ergebnisse von `block_ip`/`unblock_ip` werden nur noch mit dem nächsten regulären Checkin gemeldet (kein zusätzlicher Checkin mehr). Die Minuten-Bündelung aus 0.18.18 feuerte trotzdem jede Minute je Gerät, weil mit Flottensperre etwa alle 30 s ein Sperrbefehl ankommt.

## [0.18.18] - 2026-11-03

### Geändert
- Agent: Ergebnisse von `block_ip`/`unblock_ip` werden gebündelt gemeldet, höchstens ein Checkin je Minute statt sofort nach jedem Befehl. Mit Flottensperre bekam jedes Gerät etwa jede Minute einen Sperrbefehl und checkte alle 30 s ein (das Sechsfache der regulären Rate). Interaktive Befehle melden weiter sofort.

## [0.18.17] - 2026-11-03

### Behoben
- Geräteliste (alle 15 s von Dashboard und Geräteseite geladen) war je Gerät teuer: Die Unterabfrage „letztes Ergebnis je Task“ lief quadratisch über die Task-Ergebnisse des Geräts, die Zählung offener Vorfälle las Zeilen statt eines Index. Migration 0073 ergänzt `task_results(device_id, task_id, ran_at)` und `security_incidents(device_id, status)`.

### Neu
- Regressionstest für den Windows-Agent: schlägt fehl, wenn die eingebettete EXE nicht mehr auf Windows Server 2012 starten würde (PE-Mindestversion über 6.1 oder statische Importe von Windows-10-APIs).

## [0.18.16] - 2026-11-03

### Behoben
- Dashboard brauchte Sekunden und trieb die CPU hoch: Sicherheitsübersicht und Länder-Widgets verknüpften die großen Ereignis-/Sperrtabellen mit der Gerätetabelle, und sobald SQLite Planer-Statistiken hatte, ging es je Gerät durch (11 s für die Zählung gesperrter IPs, 1,5–2,3 s je Anmelde-Abfrage). Diese Abfragen lesen jetzt nur noch abdeckende Zeitindizes ohne Join (neuer Index `auth_events(ts, kind, source_ip, device_id)`, Migration 0072) und filtern die Geräte in Go.
- SQLite lief über eine einzige Verbindung, jede Oberflächen-Anfrage wartete hinter jedem Checkin-Schreibzugriff und umgekehrt. Der Server nutzt jetzt einen kleinen Pool (WAL-Leser laufen parallel; Transaktionen starten mit `BEGIN IMMEDIATE`, Busy-Timeout 15 s, `synchronous=NORMAL`).
- Erledigte `block_ip`-Befehle werden nach zwei Tagen gelöscht, unabhängig von der Ergebnis-Aufbewahrung – mit Flottensperre waren das 155 MB Massenzeilen.

### Neu
- Anfragen über 5 s werden mit Pfad, Status und Dauer protokolliert (Long-Polls ausgenommen).
- `ROSTER_PPROF_ADDR` (z. B. `127.0.0.1:6060`) schaltet die pprof-Endpunkte von Go zur Diagnose frei.

## [0.18.15] - 2026-11-03

### Behoben
- Die Flottensperre weckte für jede kopierte Sperre sofort alle Geräte, sodass bei tausenden Vorfällen am Tag die ganze Flotte etwa alle 20 s eincheckte (das Zwölffache, ~1.500 Checkins je 10 Minuten) und jeder Checkin die tausenden Sperrzeilen des Geräts nach verfallenen Befehlen durchsuchte. Die Kopien kommen jetzt mit dem nächsten regulären Checkin an, und die Verfallsprüfung geht über die wenigen offenen Befehle des Geräts (dazu Index `ip_blocks(status, device_id)`, Migration 0071).

## [0.18.14] - 2026-11-03

### Behoben
- Dashboard langsam: Jedes Widget berechnete bei jedem Abruf alle aktuellen Kennzahlen neu (alle Geräte, Check-Status, Länder gesperrter IPs und Angriffsquellen – zwei Durchläufe über die Sperrtabelle mit 380.000 Zeilen). Die Kennzahlen werden jetzt 30 s je Sichtbarkeitsbereich zwischengespeichert, die Zählung gesperrter IPs nutzt den Zeitstempel-Index statt die ganze Tabelle zu lesen (2,6 s → 0,3 s), und die Planer-Statistik von SQLite wird mit jedem Aufräumlauf aufgefrischt (`PRAGMA optimize`).

## [0.18.13] - 2026-11-03

### Behoben
- Server-CPU bei 100 % eines Kerns und weiterhin Checkin-Timeouts: Jede Befehlsrückmeldung suchte ihren Vorfall mit einem vollen Durchlauf von `security_incidents` (mit Flottensperre mehrmals pro Sekunde), und das Dashboard las alle 15 s die komplette `ip_blocks`-Tabelle für die Zählung gesperrter IPs. Migration 0070 ergänzt Indizes auf `security_incidents(response_command_id)` und `ip_blocks(created_at, ip, device_id)`; die Sicherheitsübersicht wird 60 s zwischengespeichert.

## [0.18.12] - 2026-11-03

### Behoben
- Agent: Ein hängender Ad-hoc-Befehl blockiert die Checkin-Schleife nicht mehr (das Gerät galt dann als offline, obwohl der Viewer noch ging). Synchrone Befehle sind auf 10 Minuten begrenzt, **Updates suchen** läuft im Hintergrund mit 30-Minuten-Obergrenze – die Windows-Update-Suche auf einem alten Windows Server 2012 ohne aktuelle Wartungsstack-Updates kann Stunden dauern.
- Server: Sperrbefehle, die ein Gerät erst nach Ablauf der Sperre abholen könnte (Gerät war offline), werden beim Checkin verworfen statt einzeln abgearbeitet.

### Neu
- Windows-Agent-Dienst schreibt sein Protokoll nach `C:\ProgramData\Roster\agent.log` (Rotation bei 5 MB), weil der Service Control Manager stderr verwirft.

## [0.18.11] - 2026-11-02

### Behoben
- Active Response bremst die Agent-Checkins nicht mehr aus: Bei eingeschalteter Flottensperre wurde jede Brute-Force-Sperre auf ~65 Geräten einzeln je Transaktion eingereiht, mitten im Checkin, mit zwei Suchen ohne Index je Gerät. Bei mehreren tausend Vorfällen am Tag liefen die Checkins in den 30-s-Timeout (`context deadline exceeded` beim Speichern von Check-Ergebnissen, Richtlinie und Befehlen). Reaktionen laufen jetzt in einem seriellen Hintergrund-Worker, die Flottensperre ist eine einzige Transaktion, und `ip_blocks` bekommt einen Index auf die Adresse (Migration 0069).

### Geändert
- Aufbewahrung der Massen-Tabellen der Sicherheitsüberwachung: rohe Anmelde-/Log-Ereignisse 30 Tage (vorher 90), beendete IP-Sperren 14 Tage (vorher 90). Vorfälle bleiben weiter ein Jahr. Mit Web-Scannern kommen über 100.000 rohe Ereignisse am Tag zusammen, und die Flottensperre legt je Adresse einen Sperreintrag pro Gerät an.

## [0.18.10] - 2026-11-02

### Behoben
- Windows-Agent auf **Server 2012/2012 R2, Windows 7/8.1**: Die EXE wurde als „keine gültige Win32-Anwendung“ abgelehnt, weil der Go-Linker Windows 10 als Mindestversion in den PE-Kopf schreibt. Der Build senkt den Wert jetzt auf 6.1 (`tools/pepatch`, auch für Tray, Viewer und das Windows-Server-Binary); die Laufzeit selbst braucht nur Windows-7-APIs. Unter Wine mit gemeldetem Windows 6.2.9200 geprüft.
- Windows-Installationsbefehl: erzwingt TLS 1.2 und nutzt `-UseBasicParsing`, damit er mit PowerShell 3/4 auf älteren Servern funktioniert (keine Internet-Explorer-Engine, TLS 1.0 als Standard).

## [0.18.9] - 2026-11-02

### Neu
- Log-Quellen: **SQL-Injektion** in Pfad oder Query zählt als verdächtige Anfrage – `union select`, `' or 1=1`, `sleep(`, `benchmark(`, `waitfor delay`, `information_schema`, `load_file(`, `into outfile`, `extractvalue(`, `admin'--` u. a.; geprüft wird zusätzlich die URL-dekodierte Form (`%27%20or%201%3d1`, `union/**/select`). POST-Bodies stehen nicht im Zugriffsprotokoll und bleiben unsichtbar; dafür braucht es eine WAF (ModSecurity-Meldungen werden im Web-Fehlerprotokoll erkannt) oder ein eigenes Anwendungsprotokoll als Log-Quelle „eigenes Muster“.

### Geändert
- Aufräumen: beendete IP-Sperren (aufgehoben, abgelaufen, fehlgeschlagen) werden nach 90 Tagen gelöscht; bisher wuchs die Tabelle unbegrenzt (Flotten-Sperre erzeugt je Vorfall einen Eintrag pro Gerät).

## [0.18.8] - 2026-11-01

### Neu
- Sicherheit → Vorfälle: **Filter nach Land** der Quell-IP (Auswahl mit Flagge, „Unbekannt“ für Adressen ohne Zuordnung); Klick auf ein Land in der Kachel *Angriffsquellen nach Land* setzt den Filter. API: `GET /security/incidents?country=DE` (`?` = unbekannt).

## [0.18.7] - 2026-11-01

### Geändert
- Gerät → Sicherheit: eigener Tab **Vorfälle** (Sicherheitsvorfälle, aktive IP-Sperren, Zähler offener Vorfälle); **Anmeldungen** zeigt nur noch die Überwachungskarte und die Anmeldeereignisse – wie auf der Flotten-Seite getrennt.
- Gerät → Anmeldungen: Spalte heißt jetzt „Ereignisse seit Agent-Start“ (mit Erklärung), da der Zähler nur neue Zeilen zählt, „Testen“ aber rückwirkend liest.

## [0.18.6] - 2026-11-01

### Geändert
- Dashboard: Länder-Kennzahlen zeigen als Balken bis zu 40 Länder absteigend sortiert (statt 12 + „Andere“); der Rest heißt „Andere (n Länder)“.

## [0.18.5] - 2026-11-01

### Behoben
- **Automatische Sperre sperrt keine privaten/internen Adressen mehr** (10/8, 172.16/12, 192.168/16, 100.64/10, fd00::/7, Link-Local). Hintergrund: Eine Log-Quelle hinter einem Reverse-Proxy sah nur die Docker-interne Adresse des Proxys; der Vorfall „Angriffsmuster“ sperrte sie flottenweit in DOCKER-USER und trennte den Proxy von den Backends. Der Vorfall wird weiter angelegt, die Reaktion steht auf *skipped: private address*. Wer es wirklich will, schaltet es unter Einstellungen → Sicherheitsüberwachung ein; manuelle Sperren bleiben möglich.

### Neu
- Sicherheit → Sperren: **Suche** (IP/Netz, Gerät, Grund, Ersteller) und **Status-Filter** (wirksam/eingereiht, abgelaufen, aufgehoben, fehlgeschlagen) – serverseitig, bis 1.000 Zeilen; Knopf **überall** hebt eine IP mit einem Klick auf allen Geräten auf (`POST /security/unblock-ip`).

## [0.18.4] - 2026-11-01

### Behoben
- Log-Quellen: Protokollzeilen von **nginx-proxy** (forego-Präfix mit Farbcodes) wurden nicht sauber ausgepackt; dadurch griff die Erkennung von Anfragen an die nackte Server-IP nicht. Jetzt werden ANSI-Codes entfernt. Dazu neue Angriffsmuster: Befehls-/Code-Injection in Pfad oder Query (`cmd=`, `=curl`, `${jndi`, `<script`, `/etc/passwd`, `/proc/self` …), versteckte Dateien (`/.git`, `/.terraform`, `/.env`), Zugangsdaten-/Konfigurationsdateien (`server.key`, `credentials`, `.tfvars`, `.toml`, `.properties`, `.pem` …), **503** eines Reverse-Proxys ohne passenden Backend-Host zählt wie 404, und fehlgeschlagene Anfragen an die **IP-Adresse statt des Domainnamens** (Default-Host `_`) gelten als Scanner. An einem echten nginx-proxy-Protokoll (5.000 Zeilen) steigt die Erkennung von 1.820 auf 2.709 Treffer.

## [0.18.3] - 2026-11-01

### Neu
- Richtlinien → Sicherheit → Log-Quellen: **Testen** – der Agent eines wählbaren Geräts liest die letzten Zeilen der Quelle (auch vor dem Speichern) und zeigt gefundene Dateien/Container, Treffer und eine Stichprobe der erkannten Ereignisse; passt kein Container, die Namen der laufenden Container.
- Gerät → Anmeldungen: Karte **Überwachung auf diesem Gerät** – wirksame Anmeldungs-Überwachung, Datei-Integrität, Compliance und Log-Quellen mit dem vom Agent gemeldeten Lesestatus (Richtlinie, gefundene Ziele, Ereignisse seit Agent-Start, letzter Treffer, Fehler) und Testen je Quelle. Der Agent meldet den Status mit jedem Checkin.
- **Länder der Quell-IPs**: eingebettete IP-zu-Land-Datenbank (ip-location-db, Public Domain, kein externer Dienst). Flaggen an Vorfällen, Anmeldeereignissen und Sperren, Spalte *Land* bei den Sperren, Kacheln *Angriffsquellen nach Land (24 h)* und *Gesperrte IPs nach Land (30 Tage)* auf der Seite Sicherheit, und die Dashboard-Kennzahlen **Gesperrte IPs nach Land** und **Angriffsquellen nach Land** (Balken/Ring/Verlauf; neue Nutzer bekommen das Länder-Diagramm standardmäßig). `make geoip` erneuert die Datenbank.

## [0.18.2] - 2026-11-01

### Neu
- Richtlinien → Benachrichtigungen: **Sicherheitsvorfälle melden** – eine Checkbox je Vorfallsart (Brute-Force, Anmeldung nach Brute-Force, Angriffsmuster, neue Quell-IP, Kontoänderung, Kontosperre, Datei-Änderung) und die Option *nicht melden, wenn die Quell-IP automatisch gesperrt wurde*. Vorfälle werden immer gespeichert; das steuert nur die Alarmkanäle (Push, E-Mail …). Die Meldungen enthalten jetzt die ausgeführte Reaktion.
- Sicherheits-Log-Quellen: Format **Mail** (Postfix SASL, Dovecot, Exim) und Apache-Unterstützung im Web-Fehlerprotokoll; die Vorlagen sind jetzt allgemein (Webserver als Datei oder Docker-Container, SSH-/SFTP-Container, FTP, Mail, eigenes Muster).

### Behoben
- Richtlinien: das Formular für Log-Quellen lief aus dem Rahmen; Layout neu aufgebaut.

## [0.18.1] - 2026-11-01

### Geändert
- Richtlinien: der Richtlinien-Editor ist in Tabs gegliedert – **Checks, Tasks, Backups, Benachrichtigungen, Sicherheit, Zuweisungen** – mit Anzahl der Einträge je Tab, statt einer langen Seite. README und Landing-Page beschreiben jetzt das Flotten-Patch-Management und die Sicherheitsüberwachung inkl. Log-Quellen und automatischer Sperre.

## [0.18.0] - 2026-11-01

### Neu
- Sicherheit: **automatische Sperre ohne Richtlinien-Regel** – Einstellungen → Sicherheitsüberwachung kann die Quell-IP jedes Brute-Force-, Anmeldung-nach-Brute-Force- und Angriffsmuster-Vorfalls auf dem meldenden Gerät sperren (Dauer von einer Stunde bis dauerhaft). Optional sperrt die **Flotten-Sperre** die Adresse auf allen Geräten, deren Richtlinie Anmeldungen überwacht oder Log-Quellen liest, und die **Netzbereichs-Sperre** das ganze IPv4-/24, sobald binnen 24 Stunden mehrere auffällige IPs aus demselben Netz kamen.
- Sicherheit: **Log-Quellen** je Richtlinie – der Agent liest jede Minute zusätzliche Protokolle: Dateien (Glob) oder die Ausgabe von Docker-Containern (Name oder Muster). Formate: nginx-Zugriffsprotokoll (401 → Fehlversuch; Scanner-Pfade, kaputte Anfragen → verdächtige Anfrage), nginx-Fehlerprotokoll, sshd-Ausgabe von SSH-/SFTP-Containern (z. B. atmoz/sftp), FTP-Server (vsftpd, proftpd, pure-ftpd) und eigene reguläre Ausdrücke. Vorlagen für nginx-proxy- und SFTP-Container.
- Sicherheit: neuer Vorfall **Angriffsmuster** (N verdächtige Anfragen von einer IP im Zeitfenster, Standard 20) mit denselben Reaktionen wie Brute-Force, und eine zweite Brute-Force-Regel für **verteilte, langsame Angriffe**: N Versuche mit unbekannten Benutzernamen in 24 Stunden (Standard 5) unabhängig vom Schwellwert je Zeitfenster.
- Sicherheit: **Mehrfach-Sperren** im Tab Vorfälle – viele Vorfälle auswählen, alle Quell-IPs mit einem Klick sperren (Dauer, Flotten-Option) und dabei bestätigen. Manuelle Sperren akzeptieren Netze in CIDR-Schreibweise und können alle überwachten Geräte treffen.

### Geändert
- Agent: IP-Sperren greifen jetzt auch im nftables-**forward**-Hook (bzw. `FORWARD`/`DOCKER-USER` bei iptables), damit gesperrte Adressen keine Docker-Container mit veröffentlichten Ports mehr erreichen; Netze liegen in Interval-Sets. Ältere Agents sperren weiterhin nur im input-Hook.

## [0.17.3] - 2026-11-01

### Neu
- Sicherheit: manuelles IP-Sperren im Tab **Sperren** (Gerät, IP, Dauer, Grund) und Dauer-Auswahl am Vorfall – eine Stunde, 24 Stunden, 7 Tage, 30 Tage oder **dauerhaft**.

### Behoben
- Sicherheit: Eine bereits gesperrte IP erzeugt beim erneuten Sperren keinen doppelten Eintrag mehr – die bestehende Sperre wird mit der neuen Dauer erneuert (so wird auch eine befristete Sperre dauerhaft).
- Schwachstellen: Die Spalte **Stufe** war bei fast allen Funden leer. OSV-Details wurden nur für die ersten 300 Einträge je Scan geladen und CVSS-Vektoren nicht ausgewertet. Der Scanner leitet die Stufe jetzt aus Distributions-Prioritäten (Ubuntu/Debian) ab, rechnet CVSS-v2/v3-Basiswerte, erbt die Stufe verknüpfter CVEs (z. B. USN-Notizen), nutzt bereits gespeicherte Details wieder, lädt bis zu 1000 neue parallel und nimmt die Langbeschreibung, wenn die Zusammenfassung fehlt.

## [0.17.2] - 2026-11-01

### Behoben
- Agent: **Checkin-Sturm** behoben – Checks mit Häufigkeit „jeder Checkin“ lieferten immer frische Ergebnisse und stießen damit sofort den nächsten Checkin an, sodass Agents etwa jede Sekunde statt im eingestellten Intervall eincheckten. Ein Sofort-Checkin wird jetzt nur noch bei geändertem Check-Status oder nach einem Task-Lauf angefordert, höchstens alle 30 Sekunden.

## [0.17.1] - 2026-11-01

### Behoben
- Richtlinien: Der Richtlinien-Editor stürzte beim Laden des Compliance-Regelkatalogs ab („Cannot read properties of null“) – Regeln ohne Profil-Einschränkung kamen als `null`; der Server liefert jetzt leere Listen, der Editor verträgt fehlende Felder.

## [0.17.0] - 2026-11-01

### Neu
- Patches: neue Seite **Patches** mit allen ausstehenden Updates der Flotte – Sicherheits-Updates
  zuerst, Filter (Firma, Standort, nur Sicherheit, nur genehmigte, Suche), Mehrfachauswahl mit
  Genehmigen/Aufheben und Installieren (genehmigte / Sicherheit / genehmigte Sicherheit / alle,
  apt-Strategie). Kopfkacheln (Geräte mit Sicherheits-Updates, Anteil ohne Sicherheits-Updates,
  nie geprüft).
- Patches: der Agent meldet **Sicherheits-Updates** getrennt (apt `-security`-Suiten, dnf-Security-
  Advisories, Windows-Update-Kategorien/MSRC-Schweregrad, macOS „Security“) sowie neue und
  installierte Version und Quelle. Spalte und Filter „Sicherheits-Updates“ in der Geräteliste,
  Smart-Group-Feld `security_updates_count`, Übersichts-Kachel und Statistik-Kennzahl `security_patches`.
- Patches: „Sicherheits-Updates installieren“ je Gerät, in der Sammelleiste der Geräteliste und in
  der Sammelaktion (Umfang: alle / genehmigte / nur Sicherheit, apt-Strategie).
- Patches: **Patch-Verlauf** – der Agent liest installierte, aktualisierte und entfernte Pakete aus
  den Paketmanager-Logs (apt `history.log` inkl. rotierter Dateien, `dnf.rpm.log`, `yum.log`,
  `pacman.log`), der Windows-Update-Historie und `softwareupdate --history` (macOS). Flotten-
  Zeitleiste auf der Patches-Seite (Tab „Verlauf“ mit Zeitraum/Aktion/Firma-Filter), 90-Tage-Verlauf
  je Gerät im Patches-Tab, Aufbewahrung ein Jahr; der Health-Bericht bekommt die Spalte
  „Installiert (7 Tage)“.
- Patches: **Paket- und Repository-Inventar** – Tab „Pakete“ (installierte Software der Flotte
  nach Paket und Version mit Verteilungsbalken und den Geräten je Version) und Tab „Repositories“
  (apt inkl. deb822, dnf/yum, zypper, pacman, apk, winget, brew; Filter auf Fremd-Repos,
  deaktivierte Quellen und Quellen ohne Signaturprüfung). Je Gerät: Paketquellen im Patches-Tab,
  **Status automatischer Updates** (unattended-upgrades, dnf-automatic, Windows Update, macOS),
  **laufender vs. installierter Kernel** (Neustart-Hinweis; der Reboot-Check nutzt jetzt auch
  `needs-restarting` und den Kernelvergleich) sowie OS-Details (Codename, Windows-Build/Edition,
  macOS-Build). Neue Spalten, Filter und Smart-Group-Felder (`auto_updates`, `os_codename`,
  `os_edition`, `kernel_pending`).
- Patches: **OS-Lebenszyklus (EOL)** – der Server gleicht die OS-Version jedes Geräts (Ubuntu,
  Debian, RHEL-Familie, Fedora, Alpine, openSUSE/SLES, Amazon/Oracle Linux, FreeBSD, macOS,
  Windows-Client inkl. Enterprise-/LTSC-Zyklen, Windows Server) und Proxmox VE mit endoflife.date
  ab (täglich abgerufen, serverseitig gecacht). Tab „Lebenszyklus“ auf der Patches-Seite, Badge
  „Support-Ende“ am Gerät, Listen-Spalte, Filter und Smart-Group-Feld `eol_status`, Übersichts-
  Kachel, Alarm bei nahendem (Vorwarnzeit einstellbar, Standard 90 Tage) oder erreichtem
  Support-Ende. Einstellungen → Benachrichtigungen: Vorwarnzeit, Alarm-Schalter und „Jetzt neu
  bewerten“. Rolling-Release-Systeme werden übersprungen.
- Sicherheit: **Datei-Integritätsüberwachung (FIM)** – Richtlinien bekommen den Bereich
  „Sicherheitsüberwachung“ mit überwachten Pfaden (Datei, Verzeichnis oder Glob; rekursiv;
  Ausschluss-Globs; Plattform; Alarm an/aus; „Standardpfade einfügen“ für /etc, /usr/local/bin,
  ~/.ssh, cron, Windows hosts/Tasks/Autostart, macOS LaunchDaemons) und einem Prüfabstand. Der
  Agent hält eine Baseline (SHA-256, Rechte, Besitzer, Änderungszeit) in seinem Zustandsverzeichnis
  und meldet neue, geänderte, gelöschte Dateien sowie Rechte-/Besitzerwechsel; Alarme werden je
  Checkin gebündelt. Neue Seite „Sicherheit“ mit dem flottenweiten Tab „Datei-Integrität“ (Filter,
  Bestätigen), Geräte-Tab „Datei-Integrität“ (neu prüfen, Baseline neu setzen) in der neuen
  Tab-Gruppe „Sicherheit“, Zähler offener Änderungen am Gerät.
- Sicherheit: **Anmeldungs-Überwachung und Vorfälle** – ist „Anmeldungen überwachen“ in einer
  Richtlinie aktiv, liest der Agent SSH-/Konsolen-Anmeldungen, sudo/su und Kontoänderungen
  inkrementell aus journald bzw. `/var/log/auth.log`/`secure`, dem Windows-Sicherheitsprotokoll
  (4624/4625/4740/4720/4726/4728/4732 …) und dem macOS Unified Log. Der Server leitet **Vorfälle**
  ab: Brute-Force je Quell-IP (Schwellwert und Zeitfenster einstellbar), erfolgreiche Anmeldung nach
  Brute-Force (kritisch), erste Anmeldung von neuer Quell-IP (nach Lernphase), Konto-/Gruppen-
  änderungen (Admin-Gruppen als Warnung) und Sperrungen – jeweils über die üblichen Kanäle
  gemeldet. Sicherheitsseite mit Tabs „Vorfälle“ (bestätigen/erledigen, Filter, häufigste
  Quell-IPs) und „Anmeldungen“, Geräte-Tab „Anmeldungen“, Zähler offener Vorfälle in Navigation,
  Geräteliste und Übersicht. Neuer Einstellungsbereich „Sicherheitsüberwachung“ (Schwellwerte,
  Lernphase, Nie-sperren-Liste, Cooldown).
- Sicherheit: **Compliance-/Baseline-Prüfung** – CIS-artiger Regelkatalog (Linux: SSH-Einstellungen,
  Rechte von /etc/shadow und /etc/passwd, leere Passwörter, weitere UID 0, sudo NOPASSWD, Passwort-
  alter, Firewall, auditd, NTP, SELinux/AppArmor, ASLR, IP-Forwarding, ICMP-Redirects, SYN-Cookies,
  weltweit beschreibbares /etc, telnet/rsh, Core-Dumps; Windows: UAC, SMBv1, RDP-NLA/aus, Gast- und
  Administratorkonto, Firewall-Profile, Defender, BitLocker, AutoPlay, LLMNR, Kennwortrichtlinie,
  Kontosperre, PowerShell 2.0, WDigest, LSA-PPL; macOS: FileVault, Firewall, Tarnmodus, Gatekeeper,
  SIP, Bildschirmschoner-Passwort, Gast, Remote Login; alle: automatische Updates, ausstehender
  Neustart). Je Richtlinie aktivierbar mit Profil (Server/Arbeitsplatz), Intervall und Regelauswahl;
  der Agent wertet aus und meldet einen Score. Geräte-Tab „Compliance“ (Befunde, Empfehlungen, neu
  prüfen), Flottenansicht nach Gerät und nach Regel auf der Sicherheitsseite, Listen-Spalte, Filter
  und Smart-Group-Feld `compliance_score`, Übersichts-Kachel sowie der neue Check-Typ
  **Compliance-Score** (Mindest-Score, optional Fehler bei jeder Regel mit Schwere „hoch“) für
  Alarme und Remediation.
- Sicherheit: **Active Response** – Richtlinien reagieren automatisch auf Vorfälle: Quell-IP für
  N Minuten oder dauerhaft sperren (Linux nftables mit Set-Timeouts, iptables-Fallback; Windows-
  Firewall-Regel; macOS pf-Tabelle `roster_block`), lokales Konto sperren (nie root/Administrator)
  oder ein Bibliotheks-Skript mit `ROSTER_TRIGGER`, `ROSTER_SOURCE_IP`, `ROSTER_USER`,
  `ROSTER_DEVICE` in der Umgebung ausführen. Nie-sperren-Liste und Cooldown unter Einstellungen →
  Sicherheitsüberwachung; Loopback und die Server-Adresse sind immer geschützt. Jede Reaktion wird
  auditiert und mit Ergebnis am Vorfall angezeigt; Datei-Integritäts-Alarme erzeugen jetzt auch einen
  Vorfall `fim_change`, damit sie Skripte auslösen können. Sicherheitsseite mit Tab „Sperren“ (Status,
  Ablauf, Aufheben), manuelle Knöpfe „IP sperren“ / „Konto sperren“ am Vorfall, aktive Sperren im
  Geräte-Tab „Anmeldungen“. Neue Agent-Kommandos `block_ip`, `unblock_ip`, `lock_user`,
  `unlock_user`, `list_blocks`.
- Richtlinien: Bereich **Benachrichtigungen** – Software-Änderungsalarme lassen sich je Richtlinie
  ein-/ausschalten (Vorrang Gerät > Standort > Firma), nach Änderungsart (installiert/entfernt/
  aktualisiert) und über Ignorier-Muster (z. B. `Microsoft Edge*`) filtern. Die Einstellung am Gerät
  ist jetzt dreistufig (*Wie Richtlinie / Melden / Nicht melden*) und zeigt den wirksamen Wert samt Quelle.
- Checks: Verlaufsdiagramm je Check am Gerät (Messwert + Statusstreifen, 1 h–30 d),
  `check_samples` mit 10 Tagen Aufbewahrung.
- Übersicht: konfigurierbare Diagramme (Kennzahlen, Check-Status, Feldwerte) mit stündlicher
  Statistik-Historie; Geräte-Status und Status-Wechsel als Kacheln; Kachelbreite und Drag-and-drop.
- Geräteliste: Filter auf benutzerdefinierte Felder (gesetzt/nicht gesetzt, typgerechter Vergleich);
  wählbare Spalten inkl. benutzerdefinierter Felder, gespeichert im Benutzerkonto; markierte Geräte
  als CSV exportieren mit Spaltenauswahl.
- Taskleisten-App: Neustart-Knopf, SSH-Schlüssel für SFTP, helles Thema, Einstellungen; Suche trifft
  auch benutzerdefinierte Felder.
- Doku: zweisprachige Website (DE/EN) mit Landing-Page und neuen Screenshots auf roster-rmm.dev.
- Changelog (diese Datei) und automatische GitHub-Release-Notizen.

### Geändert
- API: `PUT /settings/general` ändert nur noch die gesendeten Felder (Zeitzone, EOL-Vorwarnzeit,
  EOL-Alarme).
- API: `POST /bulk/install-updates` versteht `approved`, `security_only` und `apt_mode`;
  `POST /devices/{id}/install-updates` versteht `security_only`. Update-Einträge tragen `version`,
  `current_version`, `source`, `security` und `kind`.
- Check-Alarme bei Auto-Remediation werden erst gemeldet, wenn die Remediation nicht geholfen hat.
- Geräteliste: Sammelleiste bestätigt inline statt per Browser-Dialog.
- Web-UI: `no-cache` für index.html und `immutable` für gehashte Assets.
- Übersicht: Diagramme füllen die Kachelbreite und sitzen mittig.

### Entfernt
- Checkbox „Software-Änderungen nicht melden“ am Gerät (ersetzt durch die dreistufige Einstellung;
  stummgeschaltete Geräte werden zu *Nicht melden* migriert). API: `PUT /devices/{id}/mute-software`
  ersetzt durch `PUT/GET /devices/{id}/software-alerts`.

## [0.16.2] - 2026-09-29

### Neu
- Proxmox-Backups: Aufbewahrung „behalte die letzten N“ und Aufräumen voller Speicher.
- Taskleisten-App: Detail-Panel mit Custom Fields, scharfer Text; als Download in den Einstellungen.
- Geräteliste: nach fehlerhaftem Check filtern und Auswahl per Sammelaktion behandeln.
- Viewer und Taskleisten-App: `--install` richtet alles in einem Schritt ein.

## [0.16.1] - 2026-09-22

### Behoben
- Backup-Check: erfolgreicher Lauf zählt, auch wenn das Zielgerät schläft.

## [0.16.0] - 2026-09-18

### Neu
- Zentrale Zeitzone für Backup- und Agent-Zeitpläne.
- Backup-Zielspeicher je Gast.

## [0.15.0] - 2026-09-18

### Neu
- Backup-Bereich in den Richtlinien (serverseitig geplant, Startbedingung, Folgeaktion auf
  anderem Gerät).
- Viewer-Downloads in den Einstellungen.

## [0.14.0] - 2026-09-13

### Neu
- Taskleisten-App (Tray + Fenster mit Check-/Task-Status, Terminal, Viewer, SFTP).
- Proxmox-Gäste über den Agent auf dem PVE-Host (Start/Stop, Backup-Status).
- Temperatursensoren mit Verlauf und Check `temperature`.

[Unreleased]: https://github.com/boonkerz/roster/compare/v0.49.0...HEAD
[0.49.0]: https://github.com/boonkerz/roster/compare/v0.48.2...v0.49.0
[0.48.2]: https://github.com/boonkerz/roster/compare/v0.48.1...v0.48.2
[0.48.1]: https://github.com/boonkerz/roster/compare/v0.48.0...v0.48.1
[0.48.0]: https://github.com/boonkerz/roster/compare/v0.47.0...v0.48.0
[0.47.0]: https://github.com/boonkerz/roster/compare/v0.46.1...v0.47.0
[0.46.1]: https://github.com/boonkerz/roster/compare/v0.46.0...v0.46.1
[0.46.0]: https://github.com/boonkerz/roster/compare/v0.45.0...v0.46.0
[0.45.0]: https://github.com/boonkerz/roster/compare/v0.44.0...v0.45.0
[0.44.0]: https://github.com/boonkerz/roster/compare/v0.43.0...v0.44.0
[0.43.0]: https://github.com/boonkerz/roster/compare/v0.42.2...v0.43.0
[0.42.2]: https://github.com/boonkerz/roster/compare/v0.42.1...v0.42.2
[0.42.1]: https://github.com/boonkerz/roster/compare/v0.42.0...v0.42.1
[0.42.0]: https://github.com/boonkerz/roster/compare/v0.41.0...v0.42.0
[0.41.0]: https://github.com/boonkerz/roster/compare/v0.40.0...v0.41.0
[0.40.0]: https://github.com/boonkerz/roster/compare/v0.39.0...v0.40.0
[0.39.0]: https://github.com/boonkerz/roster/compare/v0.38.0...v0.39.0
[0.38.0]: https://github.com/boonkerz/roster/compare/v0.37.1...v0.38.0
[0.37.1]: https://github.com/boonkerz/roster/compare/v0.37.0...v0.37.1
[0.37.0]: https://github.com/boonkerz/roster/compare/v0.36.1...v0.37.0
[0.36.1]: https://github.com/boonkerz/roster/compare/v0.36.0...v0.36.1
[0.36.0]: https://github.com/boonkerz/roster/compare/v0.35.0...v0.36.0
[0.35.0]: https://github.com/boonkerz/roster/compare/v0.34.0...v0.35.0
[0.34.0]: https://github.com/boonkerz/roster/compare/v0.33.2...v0.34.0
[0.33.2]: https://github.com/boonkerz/roster/compare/v0.33.1...v0.33.2
[0.33.1]: https://github.com/boonkerz/roster/compare/v0.33.0...v0.33.1
[0.33.0]: https://github.com/boonkerz/roster/compare/v0.32.0...v0.33.0
[0.32.0]: https://github.com/boonkerz/roster/compare/v0.31.4...v0.32.0
[0.31.4]: https://github.com/boonkerz/roster/compare/v0.31.3...v0.31.4
[0.31.3]: https://github.com/boonkerz/roster/compare/v0.31.2...v0.31.3
[0.31.2]: https://github.com/boonkerz/roster/compare/v0.31.1...v0.31.2
[0.31.1]: https://github.com/boonkerz/roster/compare/v0.31.0...v0.31.1
[0.31.0]: https://github.com/boonkerz/roster/compare/v0.30.2...v0.31.0
[0.30.2]: https://github.com/boonkerz/roster/compare/v0.30.1...v0.30.2
[0.30.1]: https://github.com/boonkerz/roster/compare/v0.30.0...v0.30.1
[0.30.0]: https://github.com/boonkerz/roster/compare/v0.29.0...v0.30.0
[0.29.0]: https://github.com/boonkerz/roster/compare/v0.28.0...v0.29.0
[0.28.0]: https://github.com/boonkerz/roster/compare/v0.27.0...v0.28.0
[0.27.0]: https://github.com/boonkerz/roster/compare/v0.26.0...v0.27.0
[0.26.0]: https://github.com/boonkerz/roster/compare/v0.25.0...v0.26.0
[0.25.0]: https://github.com/boonkerz/roster/compare/v0.24.1...v0.25.0
[0.24.1]: https://github.com/boonkerz/roster/compare/v0.24.0...v0.24.1
[0.24.0]: https://github.com/boonkerz/roster/compare/v0.23.3...v0.24.0
[0.23.3]: https://github.com/boonkerz/roster/compare/v0.23.2...v0.23.3
[0.23.2]: https://github.com/boonkerz/roster/compare/v0.23.1...v0.23.2
[0.23.1]: https://github.com/boonkerz/roster/compare/v0.23.0...v0.23.1
[0.23.0]: https://github.com/boonkerz/roster/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/boonkerz/roster/compare/v0.21.6...v0.22.0
[0.21.6]: https://github.com/boonkerz/roster/compare/v0.21.5...v0.21.6
[0.21.5]: https://github.com/boonkerz/roster/compare/v0.21.4...v0.21.5
[0.21.4]: https://github.com/boonkerz/roster/compare/v0.21.3...v0.21.4
[0.21.3]: https://github.com/boonkerz/roster/compare/v0.21.2...v0.21.3
[0.21.2]: https://github.com/boonkerz/roster/compare/v0.21.1...v0.21.2
[0.21.1]: https://github.com/boonkerz/roster/compare/v0.21.0...v0.21.1
[0.21.0]: https://github.com/boonkerz/roster/compare/v0.20.2...v0.21.0
[0.20.2]: https://github.com/boonkerz/roster/compare/v0.20.1...v0.20.2
[0.20.1]: https://github.com/boonkerz/roster/compare/v0.20.0...v0.20.1
[0.20.0]: https://github.com/boonkerz/roster/compare/v0.19.1...v0.20.0
[0.19.1]: https://github.com/boonkerz/roster/compare/v0.19.0...v0.19.1
[0.19.0]: https://github.com/boonkerz/roster/compare/v0.18.19...v0.19.0
[0.18.19]: https://github.com/boonkerz/roster/compare/v0.18.18...v0.18.19
[0.18.18]: https://github.com/boonkerz/roster/compare/v0.18.17...v0.18.18
[0.18.17]: https://github.com/boonkerz/roster/compare/v0.18.16...v0.18.17
[0.18.16]: https://github.com/boonkerz/roster/compare/v0.18.15...v0.18.16
[0.18.15]: https://github.com/boonkerz/roster/compare/v0.18.14...v0.18.15
[0.18.14]: https://github.com/boonkerz/roster/compare/v0.18.13...v0.18.14
[0.18.13]: https://github.com/boonkerz/roster/compare/v0.18.12...v0.18.13
[0.18.12]: https://github.com/boonkerz/roster/compare/v0.18.11...v0.18.12
[0.18.11]: https://github.com/boonkerz/roster/compare/v0.18.10...v0.18.11
[0.18.10]: https://github.com/boonkerz/roster/compare/v0.18.9...v0.18.10
[0.18.9]: https://github.com/boonkerz/roster/compare/v0.18.8...v0.18.9
[0.18.8]: https://github.com/boonkerz/roster/compare/v0.18.7...v0.18.8
[0.18.7]: https://github.com/boonkerz/roster/compare/v0.18.6...v0.18.7
[0.18.6]: https://github.com/boonkerz/roster/compare/v0.18.5...v0.18.6
[0.18.5]: https://github.com/boonkerz/roster/compare/v0.18.4...v0.18.5
[0.18.4]: https://github.com/boonkerz/roster/compare/v0.18.3...v0.18.4
[0.18.3]: https://github.com/boonkerz/roster/compare/v0.18.2...v0.18.3
[0.18.2]: https://github.com/boonkerz/roster/compare/v0.18.1...v0.18.2
[0.18.1]: https://github.com/boonkerz/roster/compare/v0.18.0...v0.18.1
[0.18.0]: https://github.com/boonkerz/roster/compare/v0.17.3...v0.18.0
[0.17.3]: https://github.com/boonkerz/roster/compare/v0.17.2...v0.17.3
[0.17.2]: https://github.com/boonkerz/roster/compare/v0.17.1...v0.17.2
[0.17.1]: https://github.com/boonkerz/roster/compare/v0.17.0...v0.17.1
[0.17.0]: https://github.com/boonkerz/roster/compare/v0.16.2...v0.17.0
[0.16.2]: https://github.com/boonkerz/roster/compare/v0.16.1...v0.16.2
[0.16.1]: https://github.com/boonkerz/roster/compare/v0.16.0...v0.16.1
[0.16.0]: https://github.com/boonkerz/roster/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/boonkerz/roster/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/boonkerz/roster/releases/tag/v0.14.0
