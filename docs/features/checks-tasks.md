# Checks & tasks

Policies bundle **checks** (monitoring), **tasks** (scheduled automation),
[backups](backups.md) and [notification settings](alerting.md#software-change-alerts) and are
assigned to a company, site or device with inheritance (device → site → company). Which policies apply to a device and where from is shown in the
device overview under *Site*; the device list has a matching *Policies* column.

![Policies](../screenshots/policy-detail.png){ .shadow }

## Checks

Each check has its own frequency, severity, output comparison and platform targeting:

![Checks of a device](../screenshots/checks.png){ .shadow }

- **Thresholds**: `disk`, `memory`, `cpu`, pending `updates`.
- **Script**: run a shell/PowerShell script and evaluate its result.
- **Network**: native `ping`, `tcp` port, `http` status.
- **Open ports**: alert when a device exposes a public port not on an allow-list.
- **Temperature**: warning/failing when a sensor gets too hot — by default at the limits
  the chip reports itself (critical at `crit`, warning at `max` or 10 °C below `crit`),
  optionally with your own °C thresholds and a sensor filter such as `cpu` or `nvme`.
- **Fans**: failing when a fan stops, its chip raises an alarm or it runs below a minimum
  speed (the chip's own or yours), optionally filtered to e.g. the CPU fan.
- **Proxmox backups**: every guest on a PVE host has a recent, successful backup and sits
  in a backup job — see [Proxmox VE](proxmox.md).
- **Active Directory**: for domain controllers (Windows and Samba AD). Modes:
    - *Replication healthy*: no errors with any replication partner, last successful replication
      at most *max. hours* old (default 24; the age only on Windows).
    - *AD backup recent*: the last system state backup is at most *max. days* old (default 7,
      Windows only — on Samba, schedule `samba-tool domain backup` as a task instead).
    - *Time in sync*: the PDC emulator has an external NTP source, the other DCs are off from it by at
      most *max. sec.* (default 60; Kerberos breaks at 5 minutes). On Samba: the system clock is
      NTP-synchronised.
    - *AD services running*: NTDS, Netlogon, KDC and W32Time (plus DNS, DFSR/NtFrs and ADWS when set to
      start automatically); on Samba the `samba-ad-dc` service.

    On Windows the agent reads these values through the *ActiveDirectory* PowerShell module, so it
    works regardless of the system language. On devices that are not a domain controller the check
    reports "unknown". Roster detects domain controllers on its own: the device overview shows domain,
    AD site and FSMO roles, and the device list has the *AD role* column and the *Domain controller* filter.

Failing checks surface as a health badge in the device list and drive **alerting** and
**self-healing**.

### Check history

Click a check's name on the device page to open its history: the measured value
(disk %, ping ms, temperature °C, HTTP status, script number, …) as a line, with the
status per time window as a colored strip below it. Ranges from 1 hour to 30 days;
the raw resolution is the agent's check-in interval (every check-in adds one point),
longer ranges are averaged per window and show the worst status in it. Samples are
kept for 10 days by default (`ROSTER_CHECK_HISTORY_DAYS`).

![Check history](../screenshots/check-history.png){ .shadow }

## Tasks

Scheduled scripts with a frequency (interval / daily / weekly / …), keeping the last run
per task plus a full run history. You can also **re-run** any check or task on demand with
the ↻ button.

![Tasks of a device](../screenshots/tasks.png){ .shadow }

### Time zone

A task set to *daily 02:00* runs at 02:00 **in the time zone configured under Settings →
General**. The server sends that zone down with the policy and the agent schedules in it —
otherwise every machine would use its own clock and the same schedule would mean a
different moment on each of them (a Raspberry Pi on `Europe/London`, a container on UTC, a
workstation on local time).

Leave the setting empty to keep the old behaviour: each device uses its own system time.
Agents older than 0.16.0 ignore the zone and always use their own clock. Changing the
setting shifts existing fixed-time schedules once — that is the point, but worth knowing
before you switch it on. Backups use the same zone; see [Backups](backups.md).

!!! tip "Tasks or backups?"
    Tasks are scheduled by the agent and run on the device itself. Scheduled **backups**
    live in their own section of a policy — they are scheduled by the server and can wait
    for another device and trigger a follow-up action on one. See [Backups](backups.md).

## Self-healing

Automatic remediation: run a script or restart a service **when a check fails** — so common
problems fix themselves before anyone gets paged.

Literally: a check with a remediation does **not** alert when it fails. The alert is
**deferred** until the remediation has had its chance:

- the remediation script has finished (or 5 minutes have passed after a Proxmox reboot)
  **and** the check has reported again — still failing → one alert, marked
  *Auto-Remediation hat nicht geholfen*;
- the check is passing again → nothing at all, not even a *recovered* message, because the
  failure was never announced.

A remediation that is skipped because of the 30-minute cool-down (flapping check) alerts
immediately as before. If the script never finishes, the alert goes out after two hours
regardless.

Prefer to hear about every failure, even the ones that heal themselves? Switch off
**With auto-remediation, alert only if it did not help** under *Settings → Notifications* —
then a failing check alerts immediately and the remediation runs alongside, as it did
before 0.16.3.

## Scripts

A reusable **script library** (shell / PowerShell, with platform targeting) powers script
checks, tasks, self-healing and ad-hoc "run script" actions.

![Script library](../screenshots/scripts.png){ .shadow }

!!! warning "Script checks/tasks are remote code"
    Anything that runs scripts on endpoints is powerful. Grant the `Scripts` and
    `Operate devices` permissions deliberately — see
    **[Roles & permissions](permissions.md)**.

## Commands to devices: expiry and retry

Ad-hoc actions ("run script", install updates, reboot, file browser …) are sent to the agent
as commands. So nothing "waits" forever or runs unexpectedly days later, deadlines apply:

| Command | Delivered within | Result within |
| ------- | ---------------- | ------------- |
| Scripts, updates, software installs, flows, scans, security responses | 72 hours | 6 h (scripts) or 24 h |
| Reboot, services, processes, Docker/Proxmox control, Wake-on-LAN | 1 hour | 1 hour |
| Queries from the UI (files, services, live values …) | 15 minutes | 1 hour |

A command that is not picked up in time becomes **"not delivered"** and never runs — a reboot
for a laptop that was offline for a week will not suddenly fire the next time it starts. If no
result arrives after delivery, it becomes **"no response"**; a result that still comes in later
replaces that status. Flow runs and IP blocks treat both as a failure.

Scripts, update scan and install, software installs, reboot and the security scans can be
queued again from the device's command list with **"Run again"** (permission "Operate devices").
