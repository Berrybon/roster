# Dashboard

The overview page shows the fleet at a glance: device counts, failing checks and tasks,
pending patches and vulnerabilities. Everything below those tiles is a **widget grid you
configure yourself** — it starts with a device-status donut and the latest check status
changes, both of which you can remove, resize or re-add like any other widget.

## Custom charts

Click **+ Chart** and pick a source, a chart type and (for history) a time range:

![Dashboard with custom charts](../screenshots/dashboard.png){ .shadow }

| Source | What it counts |
|---|---|
| **Metric** | the dashboard numbers — devices total/online/offline, failing checks and tasks, pending patches, vulnerabilities — or the device-status split; plus **Blocked IPs by country (30 days)** and **Attack sources by country (7 days)** from [security monitoring](security-monitoring.md) |
| **Check** | one policy check across all devices: how many are passing, warning, failing |
| **Field** | one custom device field: how many devices carry each value — e.g. the Docker image versions a collector task writes, see [Inventory → Custom fields](inventory.md#custom-fields). List fields count every entry |
| **Status changes** | the list of the latest check status transitions (no chart type to pick) |
| **To-dos** | the open [device to-dos](inventory.md#to-dos-on-devices), due first, overdue in red; tick them off right in the tile |

Chart types:

- **Bars** — the current distribution, one bar per value (up to 12, the rest folded into
  *Other*). Best for many values such as versions.
- **Donut** — the current shares, up to 7 segments plus *Other*. Best for a handful of
  categories such as a check's status.
- **History** — a line per value over 24 hours up to a year, from **hourly snapshots** the
  server takes of every metric, check status and field value. The first snapshot exists
  about a minute after the server starts, then one at every full hour; snapshots are kept
  for a year.

Hover a bar, segment or point for exact numbers. Charts refresh every minute, and the
status colours (green/orange/red) are reserved for check and device status; other series
use a fixed, colour-blind-safe order.

Each widget has a **width** — a quarter, half, three quarters or the full row of a
four-column grid (two columns on narrower screens, one on phones). **Drag** a widget by
its handle onto another one to reorder; the pencil edits source, chart, width and title,
the cross removes it.

Your widgets are stored in your **user account**, like the device-list columns and saved
filters, so they follow you to any browser.

Users with a restricted data scope (see [Roles & permissions](permissions.md)) see counts
for their sites only — snapshots are taken per site and summed within the user's scope.

## Prometheus & Grafana

At `/api/v1/metrics` Roster exposes the fleet state in Prometheus format: devices per
status, online state and last contact per device, failing checks and tasks, pending
(security) updates, required reboots, vulnerabilities, open incidents and file changes,
compliance score, and OS end of life and warranty.

Access is via an **API token** (Settings → Security & audit → API tokens, valid for at
most one year – renew in time). The
endpoint sees only what the token's user may see – for the whole fleet use a token of an
admin or of a user without a site restriction; only the "Devices" permission is needed.

```yaml
scrape_configs:
  - job_name: roster
    scheme: https
    metrics_path: /api/v1/metrics
    scrape_interval: 60s
    authorization:
      credentials: "<API token>"
    static_configs:
      - targets: ["roster.example.com"]
```

Per-device metrics carry only `device_id` and `hostname`; client, site, OS, serial number
and asset tag are in `roster_device_info` and can be joined in:

```promql
# Offline devices per site
sum by (site) ((1 - roster_device_up) * on(device_id) group_left(site) roster_device_info)

# Devices with security updates
roster_device_updates_pending{kind="security"} > 0
```

A 60-second scrape interval is enough – values change with the agents' reports.
