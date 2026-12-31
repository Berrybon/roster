# Patching & software

## Patch management

Scan for available OS updates, **approve** them, and install — with a selectable strategy
on Linux (`apt upgrade` vs `dist-upgrade`) and an optional reboot afterwards.

![Patches of a device](../screenshots/patches.png){ .shadow }

## Fleet patch view & security updates

![Fleet patch view with security updates](../screenshots/patches-fleet.png){ .shadow }

The **Patches** page lists pending updates across the whole fleet, grouped by device, with
**security updates** first. The agent classifies them per package manager: apt suites that
contain `-security`, dnf security advisories (`dnf updateinfo --security`), Windows Update
categories *Security Updates* / *Critical Updates* or an MSRC severity, and macOS updates
labelled *Security*. Each row shows the installed and the new version and the source
(suite, repo, KB).

Filter by company, site, "security only" or "approved only", tick rows or whole devices and
**approve**, **revoke** or **install** them (approved / security / approved security / all,
with the apt strategy). The same scope selector is available in bulk actions and the device
list bar ("Security updates"). Summary tiles show devices with security updates, the share
of scanned devices without any, and devices never scanned.

!!! tip "Ubuntu phased updates"
    Ubuntu rolls out `-updates` packages in phases. Until the rollout quota is reached, apt defers
    them – even with `dist-upgrade` ("deferred due to phasing"). The agent detects this via
    `apt-get -s dist-upgrade` and marks those packages with the badge **deferred (phasing)**. The
    option **Install phased updates now** (on the device, in the bulk action and on the Patches
    page) sets `APT::Get::Always-Include-Phased-Updates=true` and includes them. Security updates
    from `-security` are never phased.

## Third-party applications (Windows)

Chrome, Firefox, 7-Zip, Acrobat Reader and the like are not updated by Windows Update. On
every update scan the agent therefore also asks **winget** and — if installed — **Chocolatey**
for outdated applications. On Linux the package manager covers this; those updates appear under
"Pending".

![Application updates across the fleet](../screenshots/patches-apps.png){ .shadow }

- **Patches → Applications** lists every outdated application with package ID, new version and
  device count (within your data scope). Expanding a row lists the devices; **Install update** applies to
  one device, **Update everywhere** to every device in your scope.
- On a device, **Patches** shows the **Applications** list with "Install update" per application and
  "Update all".
- **Update automatically** (permission "Settings"): once a day at the chosen time the server
  queues the updates. **Only these applications** (empty = all) and **Exclusions** take package
  IDs or names with `*` as a wildcard (e.g. `Mozilla.Firefox*`, `*Java*`); exclusions win. If the
  time has already passed when you switch it on, the first run is tomorrow. Offline devices pick
  the updates up within 72 hours.

The agent runs `winget upgrade --id … --exact --silent` or `choco upgrade … -y`; the result shows
up in the device's command list. Limitations: the agent runs as SYSTEM and therefore only sees
**system-wide** installs, not per-user ones. Pinned Chocolatey packages and applications winget
only upgrades when explicitly targeted are skipped.

## Patch history

![Patch history across the fleet](../screenshots/patches-history.png){ .shadow }

The agent reads what was installed, upgraded or removed from the package manager logs
(`/var/log/apt/history.log` incl. rotated files, `dnf.rpm.log`, `yum.log`, `pacman.log`), the
Windows Update history and `softwareupdate --history` on macOS – with every update check
and right after each installation. The **History** tab shows a fleet-wide timeline (period,
action, company filters); each device has its 90-day history in the Patches tab. Entries are
kept for one year and the health report counts patches installed in the last 7 days.

## Packages & repositories

![Package versions across the fleet](../screenshots/patches-packages.png){ .shadow }

The **Packages** tab aggregates installed software across all devices by package and
version – useful to spot version spread or a vulnerable version that is still around.
Expand a package to see the devices per version.

Use ✎ to attach a **note for all devices** to any package, such as "do not update", "end of
support" or "new version available". "With note only" filters the list, and **⬇ CSV** exports it
with versions, device counts and notes. Only users without a scope restriction can set notes for
all devices. A device's software list shows the note with 🌐 and can add a note for that device
only.

The **Repositories** tab lists every package source the agents report: apt
(`sources.list`, `sources.list.d`, deb822 `.sources`), dnf/yum and zypper `.repo` files,
`pacman.conf`, apk, winget sources and Homebrew taps. Sources whose host does not belong to
the distribution are flagged as **third-party**; filters show disabled sources and sources
without signature checking. Per device the Patches tab also shows the **automatic-update
status** (unattended-upgrades, dnf-automatic, Windows Update, macOS) and the **running vs.
installed kernel** – a newer installed kernel means a reboot is due, which the reboot check
now also detects (as does `needs-restarting` on RHEL-family systems).

## OS lifecycle (end of support)

![OS lifecycle with end-of-support dates](../screenshots/patches-eol.png){ .shadow }

The server matches each device's OS version against **[endoflife.date](https://endoflife.date)**
(fetched once a day, cached server-side): Ubuntu, Debian, the RHEL family, Fedora, Alpine,
openSUSE/SLES, Amazon and Oracle Linux, FreeBSD, macOS, Windows client (including
Enterprise/LTSC cycles) and Windows Server, plus Proxmox VE on PVE hosts. Rolling-release
systems are skipped. The **Lifecycle** tab, an "End of support" badge on the device, a list
column, filter and smart-group field `eol_status` and a dashboard tile show the status;
when the end of support is approaching (lead time configurable, default 90 days) or reached,
an alert is sent once. Settings → Notifications holds the lead time, the alert switch and
"Re-evaluate now". Note: this is the only outbound call besides OSV.dev; both can be
blocked at the firewall if you do not want them.

## Licenses

**Patches → Licenses** sets purchased software licenses against actual installations. Each
license has a search pattern for the software name (case-insensitive, `*` as wildcard,
without `*` = "contains", several patterns separated by commas) and optional exclusions –
e.g. `Microsoft 365*, Microsoft Office Professional*` except `Viewer, Proofing, Language
Pack`. While typing, a preview shows which programs match on how many devices.

![License overview](../screenshots/licenses.png){ .shadow }

Counting is **per device** with at least one matching program. The overview shows
"installed / purchased" with a usage bar, expiry date, supplier and – expanded – the
devices with version and last contact. Users with a site restriction only see their devices;
roles with the "Settings" permission can create and edit licenses.

The server checks licenses daily and alerts on **over-licensing** (more devices than
licenses) and **expiry** (within the warranty warning period, or expired) once through the
global alert channels (channels without an assignment). `roster_license_seats` and
`roster_license_installed` are also part of the [Prometheus endpoint](dashboard.md#prometheus-grafana).

## Software distribution

Maintain a catalog of deployable packages (winget / choco / apt / dnf / pacman / apk / brew) and
roll one out to a **device, company, site or tag** in one action
(*Bulk action → Install / update software*):

- **Install** only puts the package on devices that don't have it yet. An existing package
  stays unchanged – even if a newer version is available.
- **Update** brings existing installations to the latest version. Careful with driver packages
  such as the Proxmox guest drivers (virtio-win): their installer may remove the network driver
  before the new one runs. Test on one device first.
- **Install Chocolatey if needed** (only for packages with a Chocolatey ID): if Chocolatey is
  missing on a Windows device and winget cannot handle the package, the agent first installs the
  Chocolatey client – using the official script from chocolatey.org, as SYSTEM. Off by default;
  without it the agent only reports that Chocolatey is missing.

**Create a package from the software list:** on a device's *Software* tab, **📦 As package**
turns an installed program into a catalog package. On Windows the agent looks up the winget ID
(among installed packages, otherwise in the winget catalog) and matching Chocolatey packages;
pick the match and save. On Linux/macOS the name in the software list already is the package
ID and is filled in for the distribution's package manager.
**Create and install …** saves the package and opens the bulk action with it right away – you
only pick the devices.

!!! note "Windows Server without winget"
    Windows Server does not ship winget. The dialog then says so and only searches Chocolatey
    (installed packages, otherwise the community repository). winget can be installed e.g. via
    PowerShell as administrator:
    `Install-Module Microsoft.WinGet.Client -Force; Repair-WinGetPackageManager -AllUsers`.

## Bulk actions

Run a script, trigger an update scan/install, or install software **across a whole company,
site or tag** at once – or on **individual devices** (target *Individual devices* with search and
multi-select). In the device list, *Script / software …* in the bar of the selected devices opens
the bulk action with that selection.

![Bulk action](../screenshots/bulk-action.png){ .shadow }

### On a hand-picked selection

The device list has a **checkbox per row** (header checkbox = everything currently shown).
As soon as something is ticked, a bar offers **Reboot**, **Check updates** and **Install
updates** for exactly those devices. Combine it with the filters and a typical chore
becomes three clicks:

1. **Failing check…** dropdown (or a *Check → failing* condition in the filter builder,
   or `?filter=check:<id>` in the URL) → only devices where e.g. **Reboot pending** fails.
2. Header checkbox → all of them selected.
3. **Reboot** → confirm → queued on every device; offline ones pick it up at their next check-in.

Only managed, non-revoked devices can be ticked, and the server re-checks the selection
against your data scope.

The same bar has an **Export (CSV)** button. A dialog lets you pick the columns —
hostname, status, company, site, OS, vendor/model/serial, CPU, RAM, IPs, MACs, logged-in
users, agent version, update/check/task/CVE counts, last seen — plus **one column per
custom field** that is set on at least one of the ticked devices (lists joined with
commas, checkboxes as yes/no). Your column choice is remembered in the browser. The file
is a semicolon-separated, UTF-8 CSV that Excel opens directly.

## Tags & smart groups

Free-form **tags** plus **rule-based smart groups** — dynamic membership from expressions
like `OS contains windows AND updates > 0`.

## Files, services & processes

From a device's detail page you can browse its filesystem and transfer files (up to 4 GB, see below),
list and start/stop/restart **services**, kill **processes**, and run a TreeSize-style live
**storage explorer** with a pie chart.

!!! note "Large files"
    With agent 0.29.0 or newer the file browser talks to the agent **directly through the
    tunnel**: the server passes uploads and downloads straight through – no temporary file, no
    queued command per file, the browser's own download shows the progress. Every upload and
    download is written to the **audit log** with path and size (also those from the native
    viewer's file manager).

    For older agents transfers take the previous way and are streamed: the server keeps the file only as a temporary file next to its
    database (`file-transfers/`, deleted right after pick-up or after 30 minutes) and needs that
    much free disk space plus 1 GB reserve – not RAM. The agent writes to a temporary file in the
    target folder and renames it only once complete, so an aborted transfer never leaves a half
    file. Agents older than 0.27.0 only accept up to 32 MB. Behind a reverse proxy, allow large
    request bodies (nginx: `client_max_body_size 4g;`).

![Services and processes](../screenshots/services.png){ .shadow }

![File browser](../screenshots/files.png){ .shadow }

## Security collectors

Antivirus / Defender status, **BitLocker** (with recovery-key escrow), **SMART** disk
health, and a Windows Event Log / journald viewer.

![Security overview of a device](../screenshots/security.png){ .shadow }
