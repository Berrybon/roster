# REST API

Everything the web UI shows and triggers goes through the JSON API at
`https://<your-server>/api/v1`. External tools – scripts, ticketing, CMDB, Grafana,
Home Assistant – use the same API with an **API token**.

!!! note "Stability"
    The endpoints described here are the recommended ones for integrations and stay stable;
    new fields may be added at any time, so ignore fields you don't know. The remaining
    endpoints belong to the web UI and may change with a release.

## Authentication with an API token

1. **Settings → Security & audit → API tokens → New token**. If you signed in more than
   10 minutes ago, Roster asks for your password first.
2. The token is shown **once** – store it safely. Roster only keeps a hash.
3. Send it with every request:

```bash
curl -H "Authorization: Bearer $ROSTER_TOKEN" https://roster.example.com/api/v1/devices
```

- A token is valid for **90 days** (selectable, at most 1 year) and can be revoked any time.
  Changing or resetting the password and resetting 2FA revoke all of the user's tokens.
- The token acts **as its user**: same permissions (role or custom role) and the same
  company/site restriction. For integrations, create a dedicated user with a custom role that
  only allows what is needed – e.g. only *Devices* (read-only).
- Actions taken with the token show up in the audit log under that user.

## Permissions

| Permission | Allows |
|---|---|
| `page.dashboard` | Dashboard and statistics (`/dashboard`, `/dashboard/stats`) |
| `page.devices` | Read devices, inventory, checks, updates, vulnerabilities, security; `/metrics` |
| `devices.operate` | Trigger actions: scripts, update scan/install, reboot, to-dos, bulk actions |
| `page.scripts` | Edit the script library and flows |
| `page.policies` | Policies, checks, tasks, maintenance windows |
| `page.settings` | Settings, companies/sites, users, audit log |

Without the permission the API answers `403`. Devices outside the user's restriction do not
appear in lists; queried directly they return `403` or `404`.

## Responses and errors

- All responses are JSON (`Content-Type: application/json`), times in UTC as RFC 3339.
- Requests with a body send `Content-Type: application/json`. Unknown fields are rejected
  (`400`), as are bodies over 1 MB.
- Errors always look like `{"error": "…"}`:

| Status | Meaning |
|---|---|
| `400` | Invalid request (missing field, wrong value, unknown field) |
| `401` | No token, or token invalid/expired |
| `403` | Permission missing or device outside the restriction |
| `404` | Not found |
| `409` | Conflict, e.g. a backup run is already running |

## Devices

| Method | Path | Content |
|---|---|---|
| GET | `/devices` | All devices (in scope). `?q=` searches hostname, OS, vendor/model/serial, IP/MAC, installed software, custom fields and asset tag |
| GET | `/devices/{id}` | One device with full inventory: hardware, software, disks, network, checks, tasks, Docker, Proxmox … |
| GET | `/devices/{id}/history` | Inventory changes (software, hardware) |
| GET | `/devices/{id}/events` | Events: online/offline, check changes, commands |
| GET | `/devices/{id}/metrics-history` | CPU, memory and disk history |
| GET | `/devices/{id}/lifecycle` | Asset tag, purchase date, warranty |
| GET | `/clients` | Companies with their sites |
| GET | `/groups` | Device groups (tags) |
| GET | `/custom-fields`, `/custom-field-values` | Custom fields and their values |

Key fields of a device:

```json
{
  "id": "6f1c…",
  "hostname": "web-01",
  "status": "online",
  "os": "Debian GNU/Linux 13 (trixie)",
  "vendor": "Dell Inc.", "model": "PowerEdge R650", "serial": "ABC1234",
  "client_name": "ACME Corp", "site_name": "Office",
  "agent_version": "0.37.2",
  "last_seen": "2026-12-14T09:12:03Z",
  "checks_total": 12, "checks_failing": 1,
  "updates_count": 4, "security_updates_count": 1,
  "vuln_count": 3,
  "warranty_end": "2027-03-31", "warranty_status": "expiring",
  "policies": [{"id": "…", "name": "Baseline", "via": "client"}]
}
```

`status` is `online`, `offline` or `unmanaged`. Fields without a value are omitted.

## Patches, vulnerabilities, software

| Method | Path | Content |
|---|---|---|
| GET | `/patches/summary` | Summary of pending updates |
| GET | `/patches/pending` | All pending updates across the fleet |
| GET | `/patches/history` | Installed updates (history) |
| GET | `/app-updates` | Outdated applications (winget/Chocolatey) per application |
| GET | `/docker-updates` | Containers whose image has a newer build in the registry |
| GET | `/vulnerabilities` | Known vulnerabilities (CVE) across all devices |
| GET | `/devices/{id}/vulnerabilities` | Vulnerabilities of one device |
| GET | `/container-vulnerabilities` | Vulnerabilities in container images |
| GET | `/eol` | End of support for operating systems and software |
| GET | `/packages` | Installed packages across the fleet |
| GET | `/licenses` | Licenses with usage |
| GET | `/todos` | Open to-dos on devices |

## Security

| Method | Path | Content |
|---|---|---|
| GET | `/security/summary` | Figures: incidents, file changes, blocks |
| GET | `/security/incidents` | Security incidents |
| GET | `/security/auth-events` | Sign-ins, sign-outs, failed attempts |
| GET | `/security/fim` | File integrity: changes |
| GET | `/compliance` | Compliance score per device |

## Triggering actions

Actions need `devices.operate`. They are queued as a **command** for the agent; the response
contains the command ID, and `GET /commands/{id}` returns the result.

| Method | Path | Body |
|---|---|---|
| POST | `/devices/{id}/run` | `{"script_id": "…"}` – run a script from the library |
| POST | `/devices/{id}/scan-updates` | – search for updates |
| POST | `/devices/{id}/install-updates` | empty = all, `{"approved": true}` = approved only, `{"security_only": true}` = security updates only |
| POST | `/devices/{id}/reboot` | – reboot |
| POST | `/devices/{id}/todos` | `{"note": "…", "due_date": "2026-12-20"}` – add a to-do |
| POST | `/bulk/run-script` | `{"target_type": "site", "target_id": "…", "script_id": "…"}` |
| POST | `/bulk/install-package` | `{"target_type": "devices", "device_ids": ["…"], "package_id": "…"}` |

`target_type` for bulk actions: `device`, `devices` (with `device_ids`), `site`, `client`,
`group` or `all`.

```bash
# Run a script and wait for the result
cid=$(curl -s -X POST -H "Authorization: Bearer $ROSTER_TOKEN" -H "Content-Type: application/json" \
  -d '{"script_id":"'"$SCRIPT"'"}' https://roster.example.com/api/v1/devices/$DEVICE/run | jq -r .command_id)
until [ "$(curl -s -H "Authorization: Bearer $ROSTER_TOKEN" \
  https://roster.example.com/api/v1/commands/$cid | jq -r .status)" = done ]; do sleep 5; done
curl -s -H "Authorization: Bearer $ROSTER_TOKEN" https://roster.example.com/api/v1/commands/$cid | jq -r .output
```

A command's `status` is `pending` (waiting for the agent), `sent`, `done` (with `exit_code`
and `output`), `expired` (the device did not pick it up in time) or `timeout`.

## Prometheus

`GET /metrics` returns metrics in Prometheus format – see
[Prometheus & Grafana](features/dashboard.md#prometheus-grafana).
