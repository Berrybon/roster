# Alarme & Berichte

## Alarme

Modulare Benachrichtigungskanäle – **E-Mail, Webhook, Pushover, Telegram, ntfy** – eingegrenzt auf
Firma/Standort/Gerät mit einem Schwere-Filter. Roster sendet, wenn ein Check neu fehlschlägt, und
erneut bei **Erholung**, und respektiert **Wartungsfenster**, damit geplante Arbeiten niemanden
alarmieren. Checks mit [Selbstheilung](checks-tasks.md#selbstheilung) bleiben still, bis die
Remediation gelaufen ist – nur ein Fehler, der sie überlebt, wird gemeldet.

### Software-Änderungsalarme

Roster kann melden, wenn sich die installierte Software eines Geräts ändert. Der globale
Schalter unter *Einstellungen → Alarme* ist der **Standard**; der Bereich
**Benachrichtigungen** einer Richtlinie kann ihn mit *Ja* oder *Nein* überstimmen und bei
*Ja* eingrenzen, was gemeldet wird:

- **Änderungsarten** – installiert, entfernt, aktualisiert (beliebig kombinierbar).
- **Ignorierte Programme** – ein Glob-Muster je Zeile, ohne Rücksicht auf Groß-/Kleinschreibung
  gegen den Programmnamen geprüft (z. B. `Microsoft Edge*`, `lib*`).

Bei mehreren Richtlinien gewinnt die am **Gerät** zugewiesene vor der am **Standort** vor
der an der **Firma**; eine Richtlinie auf *Standard* bleibt transparent. Die Einstellung am
Gerät selbst (*Wie Richtlinie / Melden / Nicht melden* auf der Geräteseite) hat das letzte
Wort über den Schalter, die Filter kommen weiterhin aus der gewinnenden Richtlinie.

### Offline/Online-Meldungen

Geht ein verwaltetes Gerät offline, meldet Roster das einmal (kritisch) und ebenso einmal die
Rückkehr (Warnung). Abschalten lässt sich das auf drei Ebenen:

- **Global** – *Offline/Online-Meldungen senden* unter *Einstellungen → Benachrichtigungen*
  (Standard: an).
- **Je Kanal** – *Offline/Online-Meldungen über diesen Kanal* im Kanal-Formular, z. B. per
  E-Mail ja, per Push nein.
- **Je Client, Standort oder Gerät** – *Offline/Online melden* im Bereich
  **Benachrichtigungen** einer Richtlinie (*Standard / Ja / Nein*), etwa *Nein* für Notebooks,
  die abends ausgeschaltet werden. Vorrang wie oben: Gerät vor Standort vor Client; auf der
  Geräteseite kann *Offline/Online* zuletzt überschreiben.

Wird ein Gerät still offline (abgeschaltet), kommt auch keine Meldung, wenn es zurückkehrt.

![Benachrichtigungseinstellungen](../screenshots/alerting.png){ .shadow }

## Berichte

Geplante **Gesundheitsberichte**, die die Flotte zusammenfassen, zugestellt nach einem
cron-ähnlichen Zeitplan.

## Audit-Protokoll

Jede verändernde Aktion wird in einem **Audit-Protokoll** festgehalten (wer, was, wann, von wo),
für Admins verfügbar unter **Einstellungen → Sicherheit & Protokoll**.
