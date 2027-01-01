# Fernsteuerung & Terminal

Roster bringt **eingebaute Fernsteuerung und ein interaktives Terminal** mit – keine
VNC-Software von Dritten, kein zweiter Daemon. Alles läuft über denselben **On-demand-Tunnel**:
der Agent parkt einen leichtgewichtigen Long-Poll, und eine Sitzung wird erst aufgebaut, wenn du
eine startest.

![Fernsteuerung](../screenshots/remote-control.png){ .shadow }

## Fernsteuerung

Der Agent *ist* der VNC-Server (ein eingebauter RFB-Server), es gibt also nichts zusätzlich zu
installieren. Bildschirm, Maus und Tastatur werden durch den Tunnel weitergereicht. Funktionen:

- Abdeckung von **Anmeldebildschirm / UAC / Sperrbildschirm** unter Windows (der Capture-Helper
  folgt dem Eingabe-Desktop).
- **Zwischenablage-Sync**, **Monitorauswahl**, **Dateiübertragung per Drag-&-Drop** auf den
  entfernten Desktop.
- **Live-Auflösungswechsel** (RFB `DesktopSize`) – die Auflösung ändern ohne schwarzen Bildschirm,
  plus ein **Gasttreiber-Installer** per Klick für VMs (Proxmox / VirtIO / SPICE), bei denen die
  Auflösung ausgegraut ist.

### Linux (Wayland und X11)

Unter Linux sucht der Agent die grafische Sitzung des angemeldeten Nutzers selbst – er läuft als
Dienst und kennt dessen Anzeige nicht, liest sie also aus den Prozessen des Nutzers. Es muss
nichts nachinstalliert werden (kein wayvnc, kein x11vnc).

| Desktop | Bild | Maus / Tastatur |
|---|---|---|
| **Wayland mit wlroots** – labwc (Standard auf Raspberry Pi OS), Wayfire, Sway, niri, Hyprland | `wlr-screencopy` (mit Mauszeiger) | virtueller Zeiger/virtuelle Tastatur des Compositors |
| **X11** – Xorg, z.B. Raspberry Pi OS „X11“, XFCE, MATE, Cinnamon | X-Server direkt (Zeiger über XFixes) | XTEST |
| GNOME / KDE unter Wayland | noch nicht unterstützt – der Viewer zeigt einen Hinweis | – |

Ist niemand angemeldet, zeigt der Viewer „Keine grafische Sitzung“ und wechselt von selbst auf den
Desktop, sobald sich jemand anmeldet. Zeichen, die das X11-Tastaturlayout nicht kennt, legt der
Agent kurzzeitig auf eine freie Taste. Bei mehreren Bildschirmen lässt sich unter X11 jeder
Monitor einzeln oder der ganze Desktop wählen (über RandR), unter Wayland jeder Ausgang einzeln.

**Mehrere Monitore:** Der Agent (ab 0.46.0) meldet beim Verbinden die echten Bildschirme mit
Auflösung. Die Auswahl im Web-Viewer zeigt dann genau diese Monitore plus „Alle Monitore“ (Windows
und X11) und wechselt **während der Sitzung**, ohne neu zu verbinden. Im nativen Viewer schaltet
der Knopf „Monitor“ reihum durch die Bildschirme. Ältere Agents bekommen die bisherige feste
Auswahl und wechseln mit einem kurzen Neuverbinden.

**Zwischenablage:** Text wird in beide Richtungen abgeglichen – unter X11 über die übliche
Zwischenablage (Strg+C/Strg+V), unter Wayland über das Data-Control-Protokoll des Compositors
(labwc, Sway, Wayfire, niri, Hyprland bieten es an). Was du aus dem Browser einfügst, gehört der
Zwischenablage des Geräts nur, solange die Fernsteuerung offen ist – danach verschwindet
es wie bei jedem geschlossenen Programm. Wie bei VNC üblich werden nur Zeichen aus
Latin-1 übertragen (Umlaute ja, z. B. „€“ oder Emojis nicht).

### Zwei Wege zum Verbinden

=== "Browser (noVNC)"

    Klicke auf **Fernsteuerung öffnen** und es läuft direkt in deinem Browser. Unter Windows/Chromium
    aktiviert der Vollbildmodus die Keyboard Lock API, damit Systemtasten das Gerät erreichen.

=== "Nativer Viewer (empfohlen unter Linux/Wayland)"

    Ein mitgelieferter `roster-viewer` (SDL3, **cgo-frei**, Downloads für Linux/Windows/macOS ohne
    Toolchain) fängt **alle** Tasten per `keyboard-shortcuts-inhibit` ab – einschließlich Win+T,
    Win+Ziffern und Alt+Tab, die der Browser unter Wayland nicht abgreifen kann. Er hat eine
    schwebende Toolbar im AnyDesk-Stil mit **echtem Strg+Alt+Entf** (SendSAS), Sperren der lokalen
    Eingabe, Bildschirmnachricht und einer Qualitätsauswahl. Starte ihn mit einem Klick über einen
    `roster://`-Link oder füge den Startcode in seinen Verbindungsdialog ein. Pakete für jede
    Plattform, die der Server mitführt, sind unter **Einstellungen → Downloads** gelistet
    (Linux x86-64/ARM64, Windows; der macOS-Build hängt am GitHub-Release). Der Fenstertitel
    zeigt die Version des Viewers („· Viewer 0.28.0“; auch `roster-viewer --version`); ist der
    Server neuer, steht dort „Update … verfügbar“.

### Dateimanager im nativen Viewer (F9)

**F9** öffnet über dem Bildschirm einen Zwei-Fenster-Dateimanager – links dein Rechner, rechts
das Gerät. Seit 0.29.0 nutzt er einen **direkten Datei-Kanal durch den Tunnel**: eine
Verbindung für alle Dateien, gestreamt ohne Zwischenstation auf dem Server (lokal gemessen:
300 kleine Dateien in 0,1 s, 1 GB in etwa einer Sekunde – vorher war jede Datei ein Befehl in
der Warteschlange und brauchte mehrere Sekunden).

| Taste / Maus | Aktion |
|---|---|
| `Leertaste` / `Einfg` | Eintrag markieren und weiter |
| `Strg`+Klick / `Umschalt`+Klick | einzeln / Bereich markieren |
| `Strg`+`A` | alle markieren (nochmal: keine) |
| `F5` | Markierte (bzw. den aktuellen Eintrag) auf die andere Seite kopieren – Dateien und ganze Ordner |
| `F7` / `F8` | neuer Ordner / löschen (Markierte) |
| `Esc` | laufende Übertragung abbrechen, sonst schließen |

- **Fortschritt** in der Fußzeile: Dateien, Datenmenge, Geschwindigkeit und Restzeit, mit Balken.
- **Vorhandene Dateien:** Gibt es Dateien am Ziel schon, fragt der Viewer einmal für die ganze
  Übertragung: **überschreiben**, **überspringen, wenn gleich groß** (sonst überschreiben) oder
  **alle überspringen**.
- **Fortsetzen:** Dateien in Übertragung heißen `<name>.roster-part` und werden erst nach
  vollständigem Empfang umbenannt. Nach einem Abbruch oder Verbindungsverlust setzt ein
  erneutes `F5` Teildateien dort fort, wo sie stehen geblieben sind; kurze Verbindungsabbrüche
  werden automatisch wiederaufgenommen (bis zu dreimal).
- Agents vor 0.29.0 nutzen weiter den alten, langsamen Weg (ein Befehl je Datei).
- Jedes Hoch- und Herunterladen, Löschen und Ordner-Anlegen landet mit Nutzer und Pfad im
  **Audit-Log** – der Server reicht die Daten durch und liest die Anfragen mit. Ordner und
  Mehrfachauswahlen ergeben **einen zusammengefassten Eintrag** statt einem je Datei, z. B.
  „Hochgeladen (Viewer): projekt/ → /srv/www – 300 Datei(en), 1.2 GB, 4 Ordner, 1 fortgesetzt“.

## Remote-Terminal

Eine interaktive Shell über einen On-demand-WebSocket, mit ausklinkbarem Fenster. Unter Windows
kannst du als SYSTEM oder als angemeldeter Benutzer arbeiten.

![Remote-Terminal](../screenshots/terminal.png){ .shadow }

### Erneute Bestätigung vor dem Terminal

Ein Terminal läuft als SYSTEM bzw. root. Unter *Einstellungen → Sicherheit & Protokoll →
Terminal-Zugriff* lässt sich einschalten, dass man sich vor dem Öffnen **erneut ausweisen** muss:
mit dem **2FA-Code** (oder einem Backup-Code), wenn 2FA eingerichtet ist, sonst mit dem
**Passwort** (lokal oder LDAP). Die Bestätigung gilt für die eigene Anmeldung (Sitzung bzw.
API-Token) und eine einstellbare Zeit (Standard 15 Minuten). OIDC-Benutzer ohne 2FA müssen dafür
erst 2FA einrichten. Erfolgreiche und fehlgeschlagene Bestätigungen stehen im Audit-Log, nach zu
vielen Fehlversuchen wird kurz gesperrt. Die Einstellung ist standardmäßig aus; die Apps (iOS,
Taskleisten-App) fragen die Bestätigung noch nicht ab und können bei eingeschalteter Einstellung
kein Terminal öffnen.

## Zustimmung (beaufsichtigt vs. unbeaufsichtigt)

Remote-Sitzungen können eine **Zustimmung am Gerät** verlangen (eine Abfrage, die der Benutzer
bestätigen muss) oder **unbeaufsichtigt** laufen – konfigurierbar pro Firma/Standort/Gerät, sodass
Benutzer-PCs nachfragen können, während Server unbeaufsichtigt verbunden werden.

Dazwischen liegt **unbeaufsichtigt mit Hinweis**: Die Verbindung steht sofort, der angemeldete
Benutzer bekommt aber eine Meldung „Ein Techniker (Name) ist jetzt per Fernwartung mit diesem
Computer verbunden.“ und beim Trennen „Die Fernwartung wurde beendet.“. Praktisch, wenn meist
niemand vor dem PC sitzt, man aber nicht jedes Mal umschalten will. Der Hinweis erscheint unter
Windows und braucht einen Agent ab 0.48.0; ältere Agents verbinden in diesem Modus ohne Hinweis.

## Sicherheit

- Der VNC-Server bindet nur an `127.0.0.1` und läuft **nur während einer Sitzung** – niemals im
  LAN exponiert.
- Der Zugriff unterliegt demselben RBAC wie der Rest der App (Berechtigung `Geräte bedienen`)
  und wird protokolliert.
