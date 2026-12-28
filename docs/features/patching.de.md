# Patch-Verwaltung & Software

## Patch-Verwaltung

Nach verfügbaren OS-Updates suchen, sie **freigeben** und installieren – mit wählbarer Strategie
unter Linux (`apt upgrade` vs. `dist-upgrade`) und optionalem Neustart danach.

![Patches eines Geräts](../screenshots/patches.png){ .shadow }

## Flotten-Patchsicht & Sicherheits-Updates

![Flotten-Patchsicht mit Sicherheits-Updates](../screenshots/patches-fleet.png){ .shadow }

Die Seite **Patches** listet ausstehende Updates der ganzen Flotte nach Gerät gruppiert –
**Sicherheits-Updates** zuerst. Der Agent ordnet sie je Paketmanager zu: apt-Suiten mit
`-security`, dnf-Security-Advisories (`dnf updateinfo --security`), Windows-Update-Kategorien
*Security Updates* / *Critical Updates* bzw. ein MSRC-Schweregrad sowie macOS-Updates mit
*Security* im Namen. Jede Zeile zeigt installierte und neue Version sowie die Quelle (Suite,
Repo, KB).

Nach Firma, Standort, „nur Sicherheit“ oder „nur genehmigte“ filtern, Zeilen oder ganze Geräte
markieren und **genehmigen**, **Genehmigung aufheben** oder **installieren** (genehmigte /
Sicherheit / genehmigte Sicherheit / alle, mit apt-Strategie). Derselbe Umfang steht in der
Sammelaktion und in der Leiste der Geräteliste („Sicherheits-Updates“) zur Verfügung. Kopfkacheln
zeigen Geräte mit Sicherheits-Updates, den Anteil geprüfter Geräte ohne solche und nie geprüfte
Geräte.

!!! tip "Ubuntu Phased Updates"
    Ubuntu rollt Updates aus `-updates` stufenweise aus. Bis die Ausrollquote erreicht ist, stellt
    apt solche Pakete zurück – auch bei `dist-upgrade` („deferred due to phasing“). Der Agent
    erkennt das per `apt-get -s dist-upgrade` und markiert die Pakete mit dem Badge
    **zurückgestellt (Phasing)**. Die Option **Phased Updates sofort installieren** (am Gerät,
    in der Sammelaktion und auf der Patches-Seite) setzt
    `APT::Get::Always-Include-Phased-Updates=true` und nimmt sie mit. Sicherheits-Updates aus
    `-security` sind nie phasiert.

## Programme anderer Hersteller (Windows)

Chrome, Firefox, 7-Zip, Acrobat Reader & Co. kommen unter Windows nicht über Windows Update.
Der Agent fragt deshalb bei jeder Update-Suche zusätzlich **winget** und – falls installiert –
**Chocolatey** nach veralteten Programmen. Unter Linux erledigt das der Paketmanager; solche
Updates stehen dort unter „Ausstehend“.

![Programm-Updates über die Flotte](../screenshots/patches-apps.png){ .shadow }

- **Patches → Programme** zeigt jedes veraltete Programm mit Paket-ID, neuer Version und
  Geräteanzahl (im eigenen Daten-Scope). Aufklappen listet die Geräte; **Update installieren** gilt für
  ein Gerät, **Überall aktualisieren** für alle Geräte im eigenen Bereich.
- Im Gerät steht unter **Patches** die Liste **Programme** mit „Update installieren“ je Programm und
  „Alle aktualisieren“.
- **Automatisch aktualisieren** (Recht „Einstellungen“): einmal täglich zur gewählten Uhrzeit
  reiht der Server die Updates ein. **Nur diese Programme** (leer = alle) und **Ausnahmen**
  nehmen Paket-IDs oder Namen, `*` als Platzhalter (z. B. `Mozilla.Firefox*`, `*Java*`);
  Ausnahmen gehen vor. Ist die Uhrzeit beim Einschalten heute schon vorbei, startet die
  Automatik erst morgen. Offline-Geräte holen die Updates innerhalb von 72 Stunden nach.

Der Agent ruft dafür `winget upgrade --id … --exact --silent` bzw. `choco upgrade … -y` auf; das
Ergebnis steht in der Befehlsliste des Geräts. Einschränkungen: Der Agent läuft als SYSTEM und
sieht deshalb nur **systemweit** installierte Programme, keine pro Benutzer installierten.
Gepinnte Chocolatey-Pakete und Programme, die winget nur gezielt aktualisiert, werden ausgelassen.

## Patch-Verlauf

![Patch-Verlauf über die Flotte](../screenshots/patches-history.png){ .shadow }

Der Agent liest installierte, aktualisierte und entfernte Pakete aus den Paketmanager-Logs
(`/var/log/apt/history.log` inkl. rotierter Dateien, `dnf.rpm.log`, `yum.log`, `pacman.log`), der
Windows-Update-Historie und `softwareupdate --history` unter macOS – bei jedem Update-Check und
direkt nach jeder Installation. Der Tab **Verlauf** zeigt eine Flotten-Zeitleiste (Filter nach
Zeitraum, Aktion, Firma); jedes Gerät hat seinen 90-Tage-Verlauf im Patches-Tab. Einträge bleiben
ein Jahr erhalten, der Health-Bericht zählt die in den letzten 7 Tagen installierten Patches.

## Pakete & Repositories

![Paketversionen über die Flotte](../screenshots/patches-packages.png){ .shadow }

Der Tab **Pakete** fasst die installierte Software aller Geräte nach Paket und Version zusammen –
so sieht man Versionsstreuung oder eine verwundbare Version, die noch irgendwo läuft. Aufklappen
zeigt die Geräte je Version.

Zu jedem Paket lässt sich mit ✎ eine **Notiz für alle Geräte** hinterlegen, etwa „nicht updaten“,
„Support-Ende“ oder „neue Version vorhanden“. „Nur mit Notiz“ filtert die Liste darauf, **⬇ CSV**
exportiert sie mit Versionen, Anzahl Geräte und Notiz. Notizen für alle Geräte dürfen nur Benutzer
ohne Bereichs-Einschränkung setzen. In der Softwareliste eines Geräts erscheint die Notiz mit 🌐,
dort kommt bei Bedarf eine eigene Notiz nur für dieses Gerät dazu.

Der Tab **Repositories** listet alle Paketquellen, die die Agenten melden: apt (`sources.list`,
`sources.list.d`, deb822-`.sources`), dnf/yum- und zypper-`.repo`-Dateien, `pacman.conf`, apk,
winget-Quellen und Homebrew-Taps. Quellen, deren Host nicht zur Distribution gehört, sind als
**Fremd-Repo** markiert; Filter zeigen deaktivierte Quellen und solche ohne Signaturprüfung. Je
Gerät zeigt der Patches-Tab außerdem den **Status automatischer Updates** (unattended-upgrades,
dnf-automatic, Windows Update, macOS) und den **laufenden vs. installierten Kernel** – ein neuerer
installierter Kernel heißt Neustart fällig, was auch der Reboot-Check jetzt erkennt (ebenso
`needs-restarting` auf RHEL-Systemen).

## OS-Lebenszyklus (Support-Ende)

![OS-Lebenszyklus mit Support-Ende](../screenshots/patches-eol.png){ .shadow }

Der Server gleicht die OS-Version jedes Geräts mit **[endoflife.date](https://endoflife.date)** ab
(einmal täglich abgerufen, serverseitig gecacht): Ubuntu, Debian, RHEL-Familie, Fedora, Alpine,
openSUSE/SLES, Amazon und Oracle Linux, FreeBSD, macOS, Windows-Client (inkl. Enterprise-/LTSC-
Zyklen) und Windows Server, dazu Proxmox VE auf PVE-Hosts. Rolling-Release-Systeme werden
übersprungen. Der Tab **Lebenszyklus**, ein Badge „Support-Ende“ am Gerät, Listen-Spalte, Filter
und Smart-Group-Feld `eol_status` sowie eine Übersichts-Kachel zeigen den Stand; naht das Support-
Ende (Vorwarnzeit einstellbar, Standard 90 Tage) oder ist es erreicht, gibt es einmalig einen
Alarm. Vorwarnzeit, Alarm-Schalter und „Jetzt neu bewerten“ stehen unter Einstellungen →
Benachrichtigungen. Hinweis: Das ist neben OSV.dev der einzige ausgehende Abruf; beide lassen sich
an der Firewall unterbinden, wenn unerwünscht.

## Lizenzen

Unter **Patches → Lizenzen** stehen gekaufte Software-Lizenzen den tatsächlichen
Installationen gegenüber. Je Lizenz gibt man ein Suchmuster für den Software-Namen an
(ohne Groß-/Kleinschreibung, `*` als Platzhalter, ohne `*` = „enthält“, mehrere Muster
mit Komma) und optional Ausschlüsse – etwa `Microsoft 365*, Microsoft Office Professional*`
außer `Viewer, Proofing, Language Pack`. Beim Eingeben zeigt eine Vorschau, welche
Programme auf wie vielen Geräten getroffen werden.

![Lizenzübersicht](../screenshots/licenses.png){ .shadow }

Gezählt wird **je Gerät** mit mindestens einem passenden Programm. Die Übersicht zeigt
„installiert / gekauft“ mit Auslastungsbalken, Ablaufdatum, Lieferant und – aufgeklappt –
die Geräte mit Version und letztem Kontakt. Benutzer mit Standort-Einschränkung sehen nur
ihre Geräte; anlegen und ändern dürfen Rollen mit dem Recht „Einstellungen“.

Der Server prüft die Lizenzen täglich und meldet **Über-Lizenzierung** (mehr Geräte als
Lizenzen) und **Ablauf** (innerhalb der Vorwarnzeit der Garantie bzw. abgelaufen) einmal an
die globalen Alarmkanäle (Kanäle ohne Zuordnung). `roster_license_seats` und
`roster_license_installed` stehen auch im [Prometheus-Endpunkt](dashboard.md#prometheus-grafana).

## Softwareverteilung

Pflege einen Katalog verteilbarer Pakete (winget / choco / apt / dnf / pacman / apk / brew) und
rolle eines davon in einer Aktion auf ein **Gerät, eine Firma, einen Standort oder ein Tag** aus
(*Sammelaktion → Software installieren / aktualisieren*):

- **Installieren** bringt das Paket nur auf Geräte, die es noch nicht haben. Ein vorhandenes
  Paket bleibt unverändert – auch wenn es eine neuere Version gibt.
- **Aktualisieren** hebt vorhandene Installationen auf die neueste Version. Vorsicht bei
  Treiberpaketen wie den Proxmox-Gasttreibern (virtio-win): Deren Installationsprogramm kann
  den Netzwerktreiber entfernen, bevor der neue läuft. Erst an einem Gerät testen.
- **Chocolatey bei Bedarf installieren** (nur bei Paketen mit Chocolatey-Kennung): Fehlt
  Chocolatey auf einem Windows-Gerät und kann winget das Paket nicht übernehmen, installiert der
  Agent zuerst den Chocolatey-Client – über das offizielle Skript von chocolatey.org, als SYSTEM.
  Standardmäßig aus; ohne die Option meldet der Agent nur, dass Chocolatey fehlt.

**Paket aus der Softwareliste übernehmen:** Im Gerät unter *Software* legt **📦 Als Paket** aus
einem installierten Programm direkt ein Katalogpaket an. Unter Windows sucht der Agent dazu die
winget-Kennung (unter den installierten Paketen, sonst im winget-Katalog) und passende
Chocolatey-Pakete; du wählst den Treffer und speicherst. Unter Linux/macOS ist der Name in der
Softwareliste schon die Paketkennung und wird für den Paketmanager der Distribution eingetragen.
**Anlegen und installieren …** speichert das Paket und öffnet gleich die Sammelaktion damit –
du wählst nur noch die Geräte.

!!! note "Windows Server ohne winget"
    Windows Server bringt winget nicht mit. Der Dialog sagt das dann und sucht nur bei
    Chocolatey (installierte Pakete, sonst im Community-Repository). Nachinstallieren lässt sich
    winget z. B. per PowerShell als Administrator:
    `Install-Module Microsoft.WinGet.Client -Force; Repair-WinGetPackageManager -AllUsers`.

## Sammelaktionen

Ein Skript ausführen, einen Update-Scan/-Install anstoßen oder Software installieren – **über eine
ganze Firma, einen Standort oder ein Tag** auf einmal – oder gezielt auf **einzelnen Geräten**
(Ziel *Einzelne Geräte* mit Suche und Mehrfachauswahl). In der Geräteliste öffnet
*Skript / Software …* in der Leiste der markierten Geräte die Sammelaktion direkt mit dieser
Auswahl.

![Sammelaktion](../screenshots/bulk-action.png){ .shadow }

### Auf einer handverlesenen Auswahl

Die Geräteliste hat eine **Checkbox pro Zeile** (Kopfzeilen-Checkbox = alles, was gerade angezeigt
wird). Sobald etwas angehakt ist, bietet eine Leiste **Neustart**, **Updates prüfen** und **Updates
durchführen** für genau diese Geräte an. Kombiniert mit den Filtern wird eine typische Routinearbeit
zu drei Klicks:

1. Dropdown **Fehlerhafter Check…** (oder eine Bedingung *Check → fehlerhaft* im Filter-Builder,
   oder `?filter=check:<id>` in der URL) → nur Geräte, bei denen z. B. **Neustart ausstehend** fehlschlägt.
2. Kopfzeilen-Checkbox → alle ausgewählt.
3. **Neustart** → bestätigen → auf jedem Gerät eingereiht; Offline-Geräte holen es sich beim nächsten Checkin.

Nur verwaltete, nicht widerrufene Geräte lassen sich anhaken, und der Server prüft die Auswahl
erneut gegen deinen Datenbereich.

Dieselbe Leiste hat einen Button **Export (CSV)**. In einem Dialog wählst du die Spalten –
Hostname, Status, Firma, Standort, OS, Hersteller/Modell/Seriennummer, CPU, RAM, IPs, MACs,
angemeldete Benutzer, Agent-Version, Anzahl Updates/Checks/Tasks/CVEs, zuletzt gesehen – plus
**eine Spalte pro benutzerdefiniertem Feld**, das auf mindestens einem der angehakten Geräte
gesetzt ist (Listen mit Kommas verbunden, Checkboxen als ja/nein). Deine Spaltenauswahl wird im
Browser gemerkt. Die Datei ist eine semikolon-getrennte UTF-8-CSV, die Excel direkt öffnet.

## Tags & Smart Groups

Freie **Tags** plus **regelbasierte Smart Groups** – dynamische Mitgliedschaft über Ausdrücke wie
`OS contains windows AND updates > 0`.

## Dateien, Dienste & Prozesse

Von der Detailseite eines Geräts kannst du sein Dateisystem durchsuchen und Dateien übertragen
(bis 4 GB, siehe unten), **Dienste** auflisten und starten/stoppen/neu starten, **Prozesse** beenden und einen
TreeSize-ähnlichen Live-**Speicher-Explorer** mit Kreisdiagramm ausführen.

!!! note "Große Dateien"
    Ab Agent 0.29.0 spricht der Dateibrowser **direkt durch den Tunnel** mit dem Agent: Der
    Server reicht Uploads und Downloads nur durch – ohne Zwischendatei, ohne einen Befehl je
    Datei, den Fortschritt eines Downloads zeigt der Browser selbst. Jeder Up- und Download
    landet mit Pfad und Größe im **Audit-Log** (auch die aus dem Dateimanager des nativen
    Viewers).

    Für ältere Agents gilt der bisherige Weg, gestreamt: Der Server hält die Datei nur als Zwischendatei neben seiner
    Datenbank (`file-transfers/`, gelöscht direkt nach der Abholung bzw. nach 30 Minuten) und
    braucht dafür entsprechend freien Plattenplatz plus 1 GB Reserve – keinen Arbeitsspeicher. Der
    Agent schreibt zuerst in eine Zwischendatei im Zielordner und benennt sie erst nach
    vollständigem Empfang um, ein Abbruch hinterlässt also nie eine halbe Datei. Agents vor 0.27.0
    nehmen höchstens 32 MB an. Hinter einem Reverse-Proxy große Anfragen erlauben (nginx:
    `client_max_body_size 4g;`).

![Dienste und Prozesse](../screenshots/services.png){ .shadow }

![Dateibrowser](../screenshots/files.png){ .shadow }

## Sicherheits-Collectors

Antivirus-/Defender-Status, **BitLocker** (mit Hinterlegung des Wiederherstellungsschlüssels),
**SMART**-Festplattenzustand und ein Viewer für Windows-Ereignisprotokoll / journald.

![Sicherheitsübersicht eines Geräts](../screenshots/security.png){ .shadow }
