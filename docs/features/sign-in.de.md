# Anmeldung über Verzeichnis & SSO

Neben lokalen Konten kann sich dein Team mit seinem Firmenkonto anmelden:

- **Verzeichnisdienst (LDAP / Active Directory):** Name und Passwort im normalen
  Anmeldeformular, Roster prüft sie gegen das Verzeichnis.
- **Single Sign-on (OpenID Connect):** ein zusätzlicher Knopf „Anmelden mit …“ für Entra ID
  (Azure AD), Google, Keycloak, Authentik und andere OIDC-Anbieter.

Eingerichtet wird beides unter **Einstellungen → Benutzer & Rollen → Anmeldung
(Verzeichnis & SSO)**. Bind-Passwort und Client-Secret liegen verschlüsselt in der Datenbank.

!!! tip "Notzugang behalten"
    Lokale Konten funktionieren weiter. Behalte mindestens einen lokalen Admin, damit du auch
    dann hineinkommst, wenn Verzeichnis oder Anbieter ausfallen.

## Konten und Rollen

Externe Konten werden beim **ersten Anmelden automatisch angelegt** und danach über ihre
unveränderliche Kennung wiedererkannt (AD `objectGUID`, LDAP `entryUUID`, OIDC
Aussteller + `sub`). Ändert sich Name oder E-Mail im Verzeichnis, übernimmt Roster das bei der
nächsten Anmeldung.

Die Rolle kommt aus den **Gruppen**:

| Einstellung | Wirkung |
|---|---|
| Gruppen für Admin / Techniker / Viewer | Eine Gruppe pro Zeile. Passen mehrere, gilt die höchste Rolle. |
| Ohne passende Gruppe | Rolle für Konten ohne passende Gruppe – oder **Zugang verweigern**. |

Sind Gruppen eingetragen, wird die Rolle **bei jeder Anmeldung neu bestimmt** – wer aus der
Admin-Gruppe entfernt wird, verliert die Admin-Rolle beim nächsten Anmelden. Sind keine
Gruppen eingetragen, bekommen neue Konten die Standardrolle und du verwaltest die Rolle danach
selbst in der Benutzerliste. Eigene Rollen und Datenbereiche setzt du wie bei lokalen Konten.

Ein externes Konto übernimmt **nie** ein bestehendes Konto mit demselben Namen; die Anmeldung
wird dann abgelehnt.

Ein gelöschtes externes Konto wird bei der nächsten Anmeldung neu angelegt. Um jemanden
auszusperren, nimm ihn aus der Gruppe (bei „Zugang verweigern“) oder sperre ihn im
Verzeichnis bzw. beim Anbieter.

## Verzeichnisdienst (LDAP / Active Directory)

| Feld | Beispiel |
|---|---|
| Server-URL | `ldaps://dc.example.local:636` |
| Basis-DN | `DC=example,DC=local` |
| Dienstkonto (Bind-DN) | `CN=roster,OU=Dienste,DC=example,DC=local` (leer = anonyme Suche) |
| Benutzerfilter | `(&(objectClass=user)(sAMAccountName={username}))` |
| Attribute | `sAMAccountName`, `mail`, `memberOf` (für OpenLDAP z. B. `uid`, `mail`, `memberOf`) |

![Einstellungen für Verzeichnis und SSO](../screenshots/external-auth.png){ .shadow }

Active Directory nimmt Passwörter nur verschlüsselt an: Nutze `ldaps://` oder `ldap://` mit
**StartTLS**. „Zertifikat nicht prüfen“ ist nur für Tests gedacht.

Gruppen trägst du als vollständigen DN oder nur mit ihrem Namen ein (`Roster-Admins` passt auf
`CN=Roster-Admins,OU=Gruppen,DC=example,DC=local`). **Verschachtelte** AD-Gruppen werden nicht
aufgelöst – das Konto muss direkt Mitglied sein.

Mit **Verbindung testen** prüfst du Verbindung und Dienstkonto. Gibst du ein Testkonto an,
zeigt Roster dessen Gruppen und die Rolle, die es bekäme – ohne dessen Passwort.

So entscheidet die Anmeldung:

1. Gibt es ein **lokales** Konto mit dem Namen, prüft Roster nur das lokale Passwort.
2. Sonst fragt Roster das Verzeichnis. Ist es nicht erreichbar, erscheint eine Meldung, und
   der Fehler steht im Audit-Log.

Die Anmeldesperre nach Fehlversuchen und die Roster-2FA gelten wie bei lokalen Konten.

## Single Sign-on (OpenID Connect)

1. Lege beim Anbieter eine Anwendung (Client) vom Typ „Web“ an.
2. Trage als **Redirect-URI** die Adresse ein, die Roster unter „Redirect-URL“ anzeigt –
   normalerweise `https://<dein-roster>/api/v1/auth/oidc/callback`. Sie stammt aus
   `external_url`; stimmt sie nicht, trage sie im Feld selbst ein.
3. Übernimm **Issuer-URL**, **Client-ID** und **Client-Secret** in Roster.
4. Sorge dafür, dass der Anbieter Gruppen liefert (Claim `groups`), wenn du Rollen aus Gruppen
   willst.

| Anbieter | Issuer-URL | Hinweise |
|---|---|---|
| Entra ID | `https://login.microsoftonline.com/<Tenant-ID>/v2.0` | Gruppen-Claim in der App-Registrierung aktivieren; er liefert Gruppen-**IDs**. |
| Keycloak | `https://<host>/realms/<realm>` | Mapper „Group Membership“ (ohne vollen Pfad) für den Claim `groups`. |
| Authentik | `https://<host>/application/o/<slug>/` | Liefert `groups` standardmäßig. |
| Google | `https://accounts.google.com` | Liefert keine Gruppen – nutze die Standardrolle. |

Roster nutzt den Authorization-Code-Ablauf mit PKCE und prüft Signatur, Aussteller,
Empfänger, Ablauf und Nonce des ID-Tokens. Fehlen Name oder Gruppen im ID-Token, fragt
Roster zusätzlich den UserInfo-Endpunkt.

**Zwei-Faktor:** Standardmäßig verlangt Roster auch von SSO-Konten die eigene 2FA. Erzwingt
dein Anbieter schon MFA, setze „Keine Roster-2FA für SSO-Konten“.
