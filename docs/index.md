---
title: Roster
hide:
  - navigation
  - toc
---

<div class="rs-hero" markdown>

<div class="rs-hero-text" markdown>

# Your fleet, one binary. { .rs-title }

**Roster** is a self-hosted, TacticalRMM-style **inventory & remote-management**
platform for Windows, Linux and macOS, with fleet-wide patch management and security
monitoring built in. One Go server with the web UI and all agents embedded, a lightweight
agent per machine, nothing else to install.

[Get started](getting-started.md){ .md-button .md-button--primary }
[Live demo](https://demo.roster-rmm.dev){ .md-button }
[iPhone app](https://apps.apple.com/app/roster-rmm/id6798240244){ .md-button }
[GitHub](https://github.com/boonkerz/roster){ .md-button }
[Changelog](changelog.md){ .md-button }

```bash
curl -LO https://github.com/boonkerz/roster/releases/latest/download/roster-server-linux-amd64
chmod +x roster-server-linux-amd64 && ./roster-server-linux-amd64 run
```

<p class="rs-hero-note">MIT-licensed · SQLite out of the box, PostgreSQL optional · UI in English and German</p>

</div>

<div class="rs-hero-shot" markdown>
![Roster dashboard](screenshots/dashboard.png){ .shadow }
</div>

</div>

<div class="rs-pillars" markdown>

- :material-cube-outline: **One binary, self-hosted.** No external services, no second daemon. Put it behind your reverse proxy or let it serve TLS itself.
- :material-monitor-cellphone: **Cross-platform agents** for Windows, Linux, macOS and FreeBSD, with auto-update on every new server release – on OPNsense as an upgrade-proof plugin.
- :material-remote-desktop: **Real remote control built in.** Browser or native viewer, interactive terminal and file browser over one on-demand tunnel.
- :material-shield-account: **Fine-grained access.** Custom roles plus per-user company and site scope, two-factor login, audit log.

</div>

## Everything an RMM needs { .rs-center }

<section class="rs-feature" markdown>
<div class="rs-feature-shot" markdown>
![Device list with custom columns and filter](screenshots/devices-filter.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Inventory that answers questions
Hardware, OS, network, disks, software, printers, temperatures, Docker containers:
collected automatically and kept current on every check-in. Add your own fields, pick
the columns you need and build filters on any of them, saved per user. Asset tags,
warranty end with reminders and a license overview against installed software.
Keep to-dos per device with a note and due date, so nothing gets forgotten.
[Inventory](features/inventory.md){ .rs-more }
</div>
</section>

<section class="rs-feature rs-reverse" markdown>
<div class="rs-feature-shot" markdown>
![Check history dialog](screenshots/check-history.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Checks, tasks and self-healing
Disk, memory, CPU, updates, ping, TCP, HTTP, open ports, services, certificates,
temperatures and your own scripts. Every result is kept as history, a click opens the
chart. Failing checks can run a remediation script before anyone is alerted.
[Checks & tasks](features/checks-tasks.md){ .rs-more }
</div>
</section>

<section class="rs-feature" markdown>
<div class="rs-feature-shot" markdown>
![Interactive terminal in the browser](screenshots/terminal.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Remote desktop, terminal and files
Take over a screen in the browser or in the native viewer, with live resolution switch
and a real Ctrl+Alt+Del – on Windows and Linux (X11 and Wayland/wlroots, e.g. a Raspberry Pi).
Open an interactive shell or browse the file system over the
same tunnel. No third-party VNC software, nothing exposed on the device.
[Remote desktop & terminal](features/remote.md){ .rs-more }
</div>
</section>

<section class="rs-feature rs-reverse" markdown>
<div class="rs-feature-shot" markdown>
![Dashboard with configurable charts](screenshots/dashboard-dark.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### A dashboard you configure
Donuts, bars and history lines over any metric, check status or custom field value.
Drag tiles into place, pick their width, and watch hourly snapshots build up a year of
history. Open to-dos of all devices get their own tile. Light and dark theme included, plus a
Prometheus endpoint for Grafana and a documented [REST API](api.md) for your own tools.
[Dashboard](features/dashboard.md){ .rs-more }
</div>
</section>

<section class="rs-feature" markdown>
<div class="rs-feature-shot" markdown>
![Roles and data scope](screenshots/data-scope.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Roles and data scope
Build custom roles from individual permissions and limit any user to specific companies
or sites. Sign-in via LDAP/Active Directory or single sign-on (OIDC), two-factor
authentication, API tokens and an audit log are built in.
[Roles & permissions](features/permissions.md){ .rs-more }
</div>
</section>

<section class="rs-feature rs-reverse" markdown>
<div class="rs-feature-shot" markdown>
![Policies with checks and tasks](screenshots/policy-detail.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Policies, patching and software
Assign checks, tasks and backups to companies, sites or single devices. The Patches page
shows every pending update across the fleet, security updates first: approve and install
in bulk, follow the patch history, compare package versions and repositories, and see
which operating systems are about to run out of support. Phased updates held back by Ubuntu
are marked and can be installed right away on request. On Windows, Roster also keeps Chrome,
Firefox & co. current via winget and Chocolatey – daily and automatic, with an allow list and
exclusions. Create packages straight from a device's software list.
[Patching & software](features/patching.md){ .rs-more }
</div>
</section>

<section class="rs-feature" markdown>
<div class="rs-feature-shot" markdown>
![Security incidents](screenshots/security-incidents.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Security monitoring
File integrity monitoring with a baseline per device, login monitoring that turns
brute force, logins after brute force, new source IPs and account changes into
incidents, CIS-style compliance checks with a score per device, and active response
that blocks an IP or locks an account automatically. Read nginx, SFTP and FTP container
logs as well (with a test button and a read status per device), block attackers
fleet-wide or by subnet without clicking, and the block holds for Docker containers too.
Source IPs show their country from an embedded database: flags, a country filter on
incidents and dashboard charts of blocked IPs and attack sources by country.
[Security monitoring](features/security-monitoring.md){ .rs-more }
</div>
</section>

<section class="rs-feature rs-reverse" markdown>
<div class="rs-feature-shot" markdown>
![Threat intelligence feeds](screenshots/security-threat.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Threat intelligence & deep host monitoring
Five public block lists (Spamhaus DROP, blocklist.de, Feodo Tracker, CINS Army, Tor exit
nodes) are fetched daily: listed attackers are flagged everywhere and blocked fleet-wide on
their first event. Windows reports service installs, scheduled tasks, cleared audit logs,
suspicious processes and PowerShell script blocks; the registry, who changed a file
(auditd/SACL), the system state (ports, modules, cron, admin accounts, autostarts) and
rootkit indicators are monitored too, with ClamAV or Defender scanning changed files.
HAProxy, Traefik, MySQL, firewall drops, the journal and Docker events feed port-scan and
container-exec detection. 106 CIS-style compliance rules carry framework references, and
every incident shows its MITRE ATT&CK techniques.
[Security monitoring](features/security-monitoring.md#threat-intelligence){ .rs-more }
</div>
</section>

<section class="rs-feature" markdown>
<div class="rs-feature-shot" markdown>
![Container security: images with vulnerabilities and services](screenshots/security-containers.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Container security
The agent reads the packages of every running container image and matches them against
OSV.dev with the right distro release – no Docker Scout, Trivy or registry login. Identical
images on many hosts show up as one row, services such as sshd inside an image are flagged.
MongoDB, MySQL and PostgreSQL containers report their database inventory: new, deleted or
emptied databases become an incident – the database ransom pattern. The agent also checks
daily whether the registry has a newer build of an image.
[Container security](features/security-monitoring.md#container-security){ .rs-more }
</div>
</section>

<section class="rs-feature rs-reverse" markdown>
<div class="rs-feature-shot" markdown>
![Flow designer](screenshots/flows-editor.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Flows instead of script hacks
Swap an image in fifty Compose files, change a port, write a version from an API or raise
services only when their version is older: drag blocks, connect them with lines, done. Compose
files are edited precisely, comments and formatting stay, a `.env` with freshly generated
passwords and hashes is created once and stays stable, and flows can be shared between servers
as JSON. The wizard first shows a preview with diffs on one server, then runs
a test there and finally rolls out to the other devices. Every changed file gets a backup, and a
failure rolls back automatically.
[Flows](features/flows.md){ .rs-more }
</div>
</section>

<section class="rs-feature" markdown>
<div class="rs-feature-shot" markdown>
![Network scan](screenshots/network-scan.png){ .shadow }
</div>
<div class="rs-feature-text" markdown>
### Network discovery and more
Scan a CIDR range, read printer details via SNMP, adopt unmanaged hosts. Proxmox VE
hosts report their guests and backup state (ZFS replication included), scheduled backups run with start
conditions and follow-up actions, and a taskbar app keeps the fleet one click away.
[Network & discovery](features/network.md){ .rs-more } · [Proxmox VE](features/proxmox.md){ .rs-more } · [Taskbar app](features/tray-app.md){ .rs-more }
</div>
</section>

<div class="rs-cta" markdown>

## Ready in a couple of minutes { .rs-center }

Download the server binary, run it, enroll the first agent with the generated one-liner.
The **[Getting started](getting-started.md)** guide walks you through build, run,
enrollment and organizing your fleet.

[Get started](getting-started.md){ .md-button .md-button--primary }
[Configuration](configuration.md){ .md-button }

</div>
