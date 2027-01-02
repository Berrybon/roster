# Proxmox VE

Install the Roster agent on a **Proxmox VE host** and the device gets a **Proxmox** tab:
all VMs and containers of the cluster, their resources, **start / shut down / reboot /
stop**, and the **backup state** of every guest — plus a check type that turns red when
backups are missing, outdated or failed.

![Proxmox tab](../screenshots/proxmox.png){ .shadow }

## How it works

The agent detects PVE by the presence of `pvesh`, the local API CLI of every node. It runs
as root, so **no API token is needed** and the Roster server never talks to the Proxmox API
directly — everything travels through the agent's normal check-in and command channel.
`pvesh` works cluster-wide: **one agent on one node is enough** for the whole cluster.

| What | Source |
| ---- | ------ |
| Guests (VMs + containers, status, CPU/RAM/disk, uptime) | `/cluster/resources?type=vm` — fresh on every check-in |
| Latest backup per guest (time, size, storage, count) | content of every storage with `backup` content (local, NFS, **PBS** …) |
| Result of the last backup run per guest | vzdump tasks; job runs are parsed from their task log (`Finished` / `failed - …`) |
| Guest not in any backup job | `/cluster/backup-info/not-backed-up` (PVE ≥ 7.1) |
| Change per backup (PBS incremental) | task log: `reused … (95%)` for VMs, `had to backup … of …` for containers; “reused” instead of “dirty”, so a stop/start does not cause false alarms |
| Backup-capable storages (name, node, shared) | `/cluster/resources?type=storage`, everything with `backup` content — this fills the target dropdown in the backup form |

The guest list is fetched on every check-in so the status is right straight after an
action. Backup information changes rarely and is cached for **10 minutes**; parsed task
logs never change and are remembered per task.

!!! note "Existing Proxmox API integration"
    The API-token integration under *Settings → Proxmox* (guest reboot as check
    remediation) keeps working independently. The agent-based view needs no configuration
    at all.

## Read-only mode with an API token (no root)

Instead of `pvesh` as root, the agent can query the **local Proxmox API with a token**. It then
does not need root; a token with the **PVEAuditor** role is enough:

```bash
pveum user add roster@pve
pveum user token add roster@pve monitor --privsep 0
pveum acl modify / --users roster@pve --roles PVEAuditor
```

In `agent.yaml`:

```yaml
proxmox_api:
  url: https://localhost:8006        # default
  token_id: roster@pve!monitor
  token_secret: 00000000-0000-0000-0000-000000000000
  verify_tls: false                  # PVE is usually self-signed
```

Guests, backup status, backup check and change size work as above. One difference: PVE only lists backup archives with write permissions (`Datastore.AllocateSpace` + `VM.Backup`). With the read-only token, the last successful vzdump run therefore counts as the backup, including the target storage from its log; archive count and size are not available then. 

**Start/stop, triggering backups and pruning** also go through the API in this mode. What is
allowed depends only on the token's permissions: with PVEAuditor, Proxmox refuses (Roster then
shows “the token is not allowed to do that”). If the agent should control guests, give the
token additional permissions, for example:

```bash
pveum acl modify / --users roster@pve --roles PVEVMUser          # start/stop/reboot, VM.Backup
pveum acl modify /storage --users roster@pve --roles PVEDatastoreUser   # write and prune backups
```

With these permissions the token also sees the backup archives (count, size). Conversely,
`guest_power: false` under `permissions` in `agent.yaml` blocks the actions on the agent,
whatever the token is allowed to do. Together with the
[local restrictions](../security.md#local-restrictions-on-the-agent) this gives a
monitoring-only setup.

## Monitoring without any agent

If nothing should run on the host at all, the **Roster server itself** queries the Proxmox API:
add the host with a token under *Settings → Device management → Proxmox* (the **PVEAuditor**
role is enough), open **Guests**, enable **Monitor backups without an agent** and choose the rules
(max. age, max. change, excluded VMIDs, include stopped guests, require a backup job).

The server queries every **10 minutes** and evaluates like the backup check. Guests and their
backup status appear right in the settings. When the status turns red, back to green, or the
host is unreachable, a notification goes to the **notification channels without an
assignment**. Inventory, update scanning and checks of the host itself are not available in this
mode; they need the agent.

## Proxmox Backup Server

The Roster server also monitors a **Proxmox Backup Server** without an agent: under
*Settings → Device management → Proxmox Backup Server*, enter the URL (port 8007) and a
read-only token. The server queries every **10 minutes** and shows per datastore:

| What | Problem when … (default) |
|---|---|
| Usage, including the PBS estimate “full around …” | used ≥ **85 %** |
| Garbage collection | failed, or last run older than **8 days** |
| Snapshot verification | at least one snapshot **failed** (optionally also: unverified) |
| Latest snapshot | older than the threshold (off until set) |
| Verify, sync and prune jobs | failed, never ran, or last run older than **48 h** |

Datastores and jobs can be excluded, and every threshold can be switched off with 0. Changes to
red, back to green and “unreachable” go to the **notification channels without assignment**.

Create the token (on the PBS). Important: on PBS the permissions of **user and token** apply
together, so both need them:

```bash
proxmox-backup-manager user create roster@pbs
proxmox-backup-manager user generate-token roster@pbs monitor
for id in roster@pbs 'roster@pbs!monitor'; do
  proxmox-backup-manager acl update / Audit --auth-id "$id"
  proxmox-backup-manager acl update /datastore DatastoreAudit --auth-id "$id"
  proxmox-backup-manager acl update /remote RemoteAudit --auth-id "$id"   # only for sync jobs
done
```

## Controlling guests

With the *Operate devices* permission, each guest has:

- **Start** (stopped guests)
- **Shut down** — clean shutdown via ACPI / container shutdown
- **Reboot** and **Stop** (hard power-off) — both ask for confirmation

The action runs as a PVE task on the host; the result and the new state arrive with the
check-in that immediately follows. Every action is written to the audit log.

With **monitoring without any agent**, the same buttons are available in the settings on the
host; the server then switches the guest itself via the API. The token needs `VM.PowerMgmt`
for this (e.g. role PVEVMUser); otherwise Roster reports “the token is not allowed to do that”.

## Starting backups from Roster

Beyond watching backups, Roster can **run** them: a policy's [Backups](backups.md) section
schedules `vzdump` for the guests you pick, waits for the backup target to be reachable,
and can run a script on another device afterwards. Each guest may have **its own target
storage**, so one entry with one schedule can feed two different backup disks; the agent
then issues one `vzdump` per node and target.

## Backup check

Add the check type **Proxmox backups** to a policy and assign it to the PVE host:

| Option | Default | Meaning |
| ------ | ------- | ------- |
| max. age (h) | 26 | latest backup may be at most this old (daily job + buffer) |
| Only VMIDs | all | comma-separated list of guests to check |
| Exclude VMIDs | — | guests to skip |
| include stopped | on | powered-off guests need a current backup too |
| require backup job | on | failing when a guest is in no backup job |
| max. change (%) | off | fails if a guest's last backup changed more than this; a sudden large change can indicate ransomware |

Templates are never checked. The check fails if any selected guest has **no backup**, an
**outdated** one, a **failed last run**, or (optionally) **no backup job**, and lists the
offenders in its output (the agent reports in German), e.g.
`2 von 5 Gästen ohne aktuelles Backup: 102 db (letzter Lauf fehlgeschlagen: … Input/output error), 103 test-vm (kein Backup)`.
From there it feeds alerting, the device health badge and the red badge in the taskbar
app like any other check.

## ZFS replication (Miyagi / bashclub-zsync)

Guests that are backed up by **ZFS pull replication** instead of vzdump (e.g.
[miyagi-backup](https://github.com/bashclub/miyagi-backup) with `bashclub-zsync`) never show
up in Proxmox's backup system. The agent therefore also detects them through ZFS:

- **Marker:** datasets whose `bashclub:zsync` property is `all` or `subvols` (inherited counts
  too). The VMID comes from the disk name (`vm-<vmid>-disk-*`, `subvol-<vmid>-disk-*`).
- **Freshness:** the newest snapshot named `<label>-YYYY-MM-DD-hhmm`, which zsync creates
  itself. `zfs-auto-snapshot` snapshots (`…_frequent-…`) do not count, even if the label
  shares their prefix.
- **Several disks:** a guest is only as current as its oldest marked disk; if a marked disk
  has no replication snapshot yet, the guest counts as not replicated.

The Proxmox tab then shows **“ZFS-replicated”** instead of “no backup”, and the
**Proxmox backups** check treats it like a backup (a missing backup job is no longer flagged).
With pull replication the backup server creates the snapshot — a fresh snapshot shows that
replication ran, not that the target is readable.

## In the taskbar app

Proxmox hosts get a **“5 guests”** pill in the taskbar app — red with the number of guests
without a current backup. Clicking it expands the guests underneath with backup badge and
Start / Shut down / Reboot / Stop buttons (Reboot and Stop need a second click to confirm).
Typing a VMID or guest name in the search box shows matching guests directly.

![Proxmox in the taskbar app](../screenshots/tray-proxmox.png){ .shadow }
