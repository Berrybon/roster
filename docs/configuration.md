# Configuration

Configuration comes from a YAML file (`--config`) or environment variables (env wins over
file wins over defaults). The most common settings:

| Env | Meaning |
| --- | --- |
| `ROSTER_ADDR` | Listen address (e.g. `:8443` or `:80`) |
| `ROSTER_DB` | `sqlite://./inventory.db` or `postgres://user:pw@host/db` |
| `ROSTER_BEHIND_PROXY` | `true` when behind a TLS-terminating reverse proxy |
| `ROSTER_SECURE_COOKIE` | `true` to mark the session cookie Secure (HTTPS) |
| `ROSTER_EXTERNAL_URL` | Public URL, used in generated install commands |
| `ROSTER_REQUIRE_2FA` | Enforce TOTP for all users (default `true`) |
| `ROSTER_RESULT_RETENTION_DAYS` | History retention (default `30`; `0` = keep forever) |
| `ROSTER_CHECK_HISTORY_DAYS` | Check history (one sample per check-in) retention (default `10`; `0` = keep forever) |
| `ROSTER_TLS_CERT` / `ROSTER_TLS_KEY` | Serve TLS directly (instead of a proxy) |
| `ROSTER_TRUSTED_PROXIES` | Proxy addresses (CIDR/IP) whose `X-Forwarded-*` headers are trusted (default: loopback + private networks) |
| `ROSTER_INTERNAL_TARGETS` | Internal networks non-admins may use as alert channel targets and the external port test may reach |
| `ROSTER_AGENT_UPDATE_SPREAD` | After a server update, agents don't all fetch the new version at their next check-in but spread over this period (a fixed point in time per device), so the database isn't overloaded. `0` = immediately (default `30m`) |
| `ROSTER_UPDATE_CHECK` | Ask GitHub for the latest release (at most every 6 h) and show "Update" next to the version in the UI (default `true`) |
| `ROSTER_BACKUP_DIR` | Folder for Roster's own automatic backups (default: `backups` next to the SQLite file; with PostgreSQL only download unless set) |
| `ROSTER_SECRET_KEY_FILE` / `ROSTER_SECRET_KEY` | Key for encrypting stored secrets (default: `secret.key` next to the SQLite file, created on first start) – **back it up** |

!!! info "Legacy env names"
    Older `PCINV_*` variables (from before the rename to Roster) are still accepted and
    mapped to their `ROSTER_*` equivalents, so existing installs keep working.

## Database

SQLite by default — zero setup, one file. For larger fleets or HA, point `ROSTER_DB` at
**PostgreSQL**; the schema and migrations are portable across both.

## Backup & restore

Under **Settings → General → Roster backup** you back up the complete database – automatically
every day (keeping the last *n* backups), on demand or as a direct download. The service keeps
running meanwhile. Before each backup Roster checks the free space in the backup folder.

On the command line:

```bash
roster-server backup /path/roster.roster.gz            # service may keep running
roster-server restore /path/roster.roster.gz           # stop the service first
roster-server restore -replace /path/roster.roster.gz  # replace existing data
```

The format is database-neutral: a backup from SQLite can be restored into PostgreSQL and vice
versa. To move from SQLite to PostgreSQL:

```bash
roster-server backup move.roster.gz
roster-server restore -to "postgres://roster:pw@db/roster" move.roster.gz
# then point ROSTER_DB to PostgreSQL and secret_key_file to the existing secret.key
```

A backup from an older Roster version is restored at its schema and migrated afterwards. A
backup from a newer version is rejected – update the server first.

!!! warning "Keep the key separately"
    The backup contains 2FA, BitLocker and access secrets only in encrypted form. Without the
    `secret.key` (or `ROSTER_SECRET_KEY`) of the backed-up installation they are unreadable
    after a restore. `restore` checks at the end whether the key matches.

## Behind a reverse proxy

Terminate TLS at your proxy and set `ROSTER_BEHIND_PROXY=true` and
`ROSTER_SECURE_COOKIE=true`. Forward **WebSocket upgrades** and use generous timeouts
(≥ 60 s) for the `/agent/wait` long-poll and the terminal/remote endpoints.

## Agent connection: fallback addresses and DNS

Under *Settings → General → Agent connection (failover)* you can add further addresses
of the server (IP, hostname or URL, optionally with port) and fallback DNS servers.
Agents (0.46.0+) receive the list at check-in and keep it locally (`network.json` in the
state directory) so it still applies during an outage:

1. First the main address from `server_url` via the system DNS.
2. If the system DNS cannot resolve the name, it is resolved via the fallback DNS
   servers.
3. If the main address is unreachable, the additional addresses are tried in order.
   A working fallback is used first for 5 minutes, then the agent tries the main
   address again.

For IP addresses the TLS certificate is checked against the main name, for fallback
hostnames against that name. A fallback must therefore reach the same Roster server with
a matching certificate, e.g. the internal IP of the reverse proxy. These addresses are
also protected from Active Response blocks.

## Production notes

- **Do not** set a fixed seed enrollment token in production — create tokens in the UI.
- Keep 2FA enabled (`ROSTER_REQUIRE_2FA=true`).

## Account recovery (CLI)

If you get locked out, the binary has offline recovery commands:

```bash
roster-server list-users
roster-server reset-password <user> [new-password]
roster-server disable-2fa <user>
```
