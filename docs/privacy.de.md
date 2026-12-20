# Datenschutzerklärung – Roster-iOS-App

*Stand: 20. Dezember 2026*

Die Roster-iOS-App („Roster RMM“) ist ein Client für einen **Roster-Server, den du bzw.
deine Organisation selbst betreibt**. Der Entwickler der App betreibt dafür keinen Server
und erhält keine Daten aus der App.

## Was die App verarbeitet

- **Server-Adresse, Benutzername und Passwort**, die du zur Anmeldung eingibst. Das
  Passwort wird nur zur Anmeldung an die eingegebene Server-Adresse gesendet und nicht
  gespeichert.
- Ein **API-Token**, das dein Server nach der Anmeldung ausstellt. Es liegt in der
  **Schlüsselbund** (Keychain) von iOS auf deinem Gerät und wird nur an deinen Server
  gesendet.
- **Daten, die dein Server anzeigt**, z. B. Gerätenamen, Status, Checks und
  Terminal-Ausgaben. Die App zeigt sie an, speichert sie nicht dauerhaft und gibt sie nicht
  weiter.
- **Face ID / Touch ID** (optional, für die App-Sperre) übernimmt iOS vollständig. Die App
  erfährt nur, ob das Entsperren geklappt hat, und erhält keine biometrischen Daten.

## Was die App nicht tut

- Keine Analyse-, Absturzbericht- oder Werbe-SDKs
- Kein Tracking, keine Werbe-ID
- Keine Übermittlung an den Entwickler oder an Dritte. Die App spricht ausschließlich mit
  der Server-Adresse, die du eingibst.

## Verantwortung für die Server-Daten

Für die Daten auf dem Roster-Server, an dem du dich anmeldest, ist dessen Betreiber
verantwortlich (meist dein eigenes Unternehmen). Der [Roster-Server](https://github.com/boonkerz/roster)
selbst ist selbst gehostete Open-Source-Software.

## Daten löschen

Abmelden in der App (**Mehr → Abmelden**) entfernt das Token aus dem Schlüsselbund. Wer
die App löscht, entfernt damit alle lokal gespeicherten Daten. Zusätzlich kann der
Administrator deines Servers API-Tokens dort widerrufen.

## Kontakt

Thomas Peterson. Fragen zu dieser Erklärung:
[GitHub-Issues](https://github.com/boonkerz/roster/issues).
