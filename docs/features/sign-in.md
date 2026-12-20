# Directory & SSO sign-in

Besides local accounts, your team can sign in with their company account:

- **Directory (LDAP / Active Directory):** name and password in the normal sign-in form;
  Roster checks them against the directory.
- **Single sign-on (OpenID Connect):** an extra "Sign in with …" button for Entra ID
  (Azure AD), Google, Keycloak, Authentik and other OIDC providers.

Set both up under **Settings → Users & roles → Sign-in (directory & SSO)**. The bind password
and the client secret are stored encrypted in the database.

!!! tip "Keep emergency access"
    Local accounts keep working. Keep at least one local admin so you can still get in when
    the directory or the provider is down.

## Accounts and roles

External accounts are **created automatically at first sign-in** and recognised afterwards
by their immutable identifier (AD `objectGUID`, LDAP `entryUUID`, OIDC issuer + `sub`). If
the name or email changes in the directory, Roster picks it up at the next sign-in.

The role comes from **groups**:

| Setting | Effect |
|---|---|
| Groups for admin / technician / viewer | One group per line. If several match, the highest role wins. |
| Without matching group | Role for accounts without a matching group – or **deny access**. |

If groups are set, the role is **determined anew at every sign-in** – someone removed from
the admin group loses the admin role at the next sign-in. Without groups, new accounts get the
default role and you manage the role yourself in the user list afterwards. Custom roles and
data scopes work as for local accounts.

An external account **never** takes over an existing account with the same name; the sign-in
is rejected instead.

A deleted external account is created again at its next sign-in. To lock someone out, remove
them from the group (with "deny access") or disable them in the directory or at the provider.

## Directory (LDAP / Active Directory)

| Field | Example |
|---|---|
| Server URL | `ldaps://dc.example.local:636` |
| Base DN | `DC=example,DC=local` |
| Service account (bind DN) | `CN=roster,OU=Services,DC=example,DC=local` (empty = anonymous search) |
| User filter | `(&(objectClass=user)(sAMAccountName={username}))` |
| Attributes | `sAMAccountName`, `mail`, `memberOf` (for OpenLDAP e.g. `uid`, `mail`, `memberOf`) |

![Directory and SSO settings](../screenshots/external-auth.png){ .shadow }

Active Directory only accepts passwords over an encrypted connection: use `ldaps://` or
`ldap://` with **StartTLS**. "Don't verify certificate" is meant for testing only.

Enter groups as full DN or just by name (`Roster-Admins` matches
`CN=Roster-Admins,OU=Groups,DC=example,DC=local`). **Nested** AD groups are not resolved – the
account must be a direct member.

**Test connection** checks the connection and the service account. With a test account,
Roster shows its groups and the role it would get – without its password.

How sign-in decides:

1. If a **local** account with that name exists, Roster only checks the local password.
2. Otherwise Roster asks the directory. If it is unreachable, the user sees a message and the
   error is recorded in the audit log.

Lockout after failed attempts and Roster 2FA apply as for local accounts.

## Single sign-on (OpenID Connect)

1. Create an application (client) of type "web" at the provider.
2. Register the address Roster shows under "Redirect URL" as **redirect URI** – usually
   `https://<your-roster>/api/v1/auth/oidc/callback`. It is derived from `external_url`; if it
   is wrong, enter it in the field yourself.
3. Copy **issuer URL**, **client ID** and **client secret** into Roster.
4. Make sure the provider sends groups (claim `groups`) if you want roles from groups.

| Provider | Issuer URL | Notes |
|---|---|---|
| Entra ID | `https://login.microsoftonline.com/<tenant ID>/v2.0` | Enable the groups claim in the app registration; it sends group **IDs**. |
| Keycloak | `https://<host>/realms/<realm>` | Add a "Group Membership" mapper (without full path) for the `groups` claim. |
| Authentik | `https://<host>/application/o/<slug>/` | Sends `groups` by default. |
| Google | `https://accounts.google.com` | Sends no groups – use the default role. |

Roster uses the authorization code flow with PKCE and verifies signature, issuer, audience,
expiry and nonce of the ID token. If name or groups are missing from the ID token, Roster also
queries the UserInfo endpoint.

**Two-factor:** By default Roster also requires its own 2FA from SSO accounts. If your
provider already enforces MFA, enable "No Roster 2FA for SSO accounts".
