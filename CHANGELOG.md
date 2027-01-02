# Changelog

All notable changes to Roster are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/). German version: [CHANGELOG.de.md](https://github.com/boonkerz/roster/blob/master/CHANGELOG.de.md).

## [Unreleased]

## [0.49.0] - 2027-01-02

### Added
- Inventory (agent 0.49, collected hourly): mainboard, BIOS, boot mode UEFI/Legacy, Secure Boot including a check for the new *UEFI CA 2023* certificate, TPM; memory modules (slot, size, type, speed, manufacturer, part number); drives with type, serial and SMART (health, temperature, power-on hours, wear); encryption per volume (BitLocker, LUKS, FileVault); link speed of network adapters and DNS servers. Antivirus is now reported regularly too and shows under *Security* without a live query.
- Devices: start history in the *History* tab – when a device started, whether it was a restart or it was off for longer (last report before, duration). Derived from the reported uptime, no agent update needed.
- Vulnerabilities: split on the device into “Fixable – update available” and “No update available yet” (collapsed), so the actionable findings come first.
- Proxmox Backup Server: monitoring without an agent (Settings → Proxmox Backup Server, read-only token) – datastore usage including “full around”, garbage collection, verify, sync and prune jobs, and failed verifications of individual snapshots, with thresholds and alerts to the unassigned channels.
- Proxmox: backup monitoring without any agent – the server queries hosts from Settings → Proxmox itself via the API (read-only token, role PVEAuditor) every 10 minutes, shows guests and backup status there and notifies the unassigned channels on changes. Guests can also be started, stopped, shut down and rebooted there if the token is allowed to.
- Proxmox: read-only mode without root – the agent queries the local Proxmox API with a token (role PVEAuditor) instead of `pvesh` (`proxmox_api` in `agent.yaml`). Start/stop, backups and pruning then also go through the API – allowed is whatever the token may do (PVEAuditor: read only, PVEVMUser + PVEDatastoreUser: control too).
- Proxmox: change per backup (PBS incremental, from the task log, “reused” instead of “dirty”) in the guest list; the backup check can fail above a threshold (`max. change (%)`), e.g. as a ransomware indicator.
- Signed agent updates: official builds sign every agent binary (Ed25519, over platform, version and hash). Signed agents only accept correctly signed, newer versions – a compromised server can no longer push a foreign agent. Key can be pinned in `agent.yaml` (`update_public_key`); `make agent-signing-key` for self-builders.
- Agent: individual features can be disabled locally in `agent.yaml` under `permissions` (terminal, remote_desktop, files, scripts, software, services, guest_power, reboot, active_response, agent_update). Not set = allowed, `false` = disabled; the server cannot lift it. The device page shows “Features locally disabled”.

### Fixed
- Rootkit check: interfaces that are bridge ports (Docker `veth*`, Proxmox `fwpr*`/`tap*`, libvirt `vnet*`) no longer count as suspicious in promiscuous mode – the kernel sets that itself. OpenSCAP working directories (`/tmp/oscap.*`) no longer count as executables in a temp directory.
- Windows: antivirus detection also recognizes third-party products (ESET, Sophos, Bitdefender …) via Windows Security Center; if one is active it counts instead of Defender. All registered scanners are listed.
- Devices: with an active search, clients and sites in the tree show the number of matches (like “All devices”); the selected client/site is shown in full in the heading; larger expand arrows.
- Proxmox: the guest list of the agentless monitoring now evaluates by the configured rules (max. age, require backup job, stopped guests, excluded VMIDs) – before, it showed “1 without current backup” while the summary said “Backups OK”.

## [0.48.2] - 2027-01-01

### Changed
- Deleting a to-do now asks for confirmation first (#53).

## [0.48.1] - 2026-12-31

### Added
- New **To-dos** page in the sidebar: all to-dos across all devices, filterable by status, client, site and text, with a jump to the device and a pointer to the dashboard widget (#53).

## [0.48.0] - 2026-12-31

### Added
- Terminal: optionally confirm again before opening one (2FA code, otherwise password), valid for a configurable time – *Settings → Security & audit → Terminal access*. Off by default (#53).
- Remote desktop: new consent mode “unattended with notice” – connects without asking, but the logged-in user sees a message that remote support is active (and when it ends). Windows, requires this agent version (#53).

### Changed
- Agent auto-updates are spread over 30 minutes after a server update instead of all agents updating at their next check-in; this avoids the timeouts right after a release. Configurable via `ROSTER_AGENT_UPDATE_SPREAD` (`0` = immediately). Also applies to agents already deployed.

## [0.47.0] - 2026-12-31

### Added
- Device overview: a read-only “Custom fields” block shows the filled-in fields, with a shortcut to edit them (#53).
- Device list: saved filters can be picked right next to the “Filter” button; deleting a saved filter asks for confirmation; switching client/site/tag closes the previously selected device (#53).

### Fixed
- Disk space check and live metrics now include ZFS filesystems (e.g. Proxmox with ZFS root); previously only pseudo filesystems like `/etc/pve` were checked (#54, thanks @Berrybon).
- apt: packages on hold (`apt-mark hold`) no longer count as pending updates and no longer keep update threshold checks failing (#55, thanks @Berrybon).

## [0.46.1] - 2026-12-31

### Added
- Offline/online notifications can be turned off: globally (Settings → Notifications), per channel and via policy for a client, site or device – e.g. for laptops that are switched off in the evening. The device page can override last.

### Fixed
- Checkbox chips (e.g. in settings) show the checkbox next to the label again instead of above it.

## [0.46.0] - 2026-12-30

### Added
- Remote control with multiple monitors: the agent reports the real screens with resolution; the web viewer lists them (plus "All monitors") and switches during the session without reconnecting. The native viewer cycles through them with the new "Monitor" button. On Linux/X11 single monitors can now be selected.
- Vulnerabilities, bulk actions, tags, network scan, settings and "My account" are now pages instead of dialogs (with their own address, e.g. `/settings/notify`).
- Agent connection failover: under Settings → General you can add further server addresses and fallback DNS servers. If the agent (0.46.0+) cannot resolve the server name it asks the fallback DNS servers; if the main address is unreachable it uses the next address. Agents keep the entries locally; the certificate is still verified against the main name.

### Fixed
- Browser remote control: moving the mouse produced areas with swapped colours (blue/orange). The agent now honours the pixel format requested by the web viewer.
- Remote control on Linux/Wayland: the monitor selection was off by one ("Primary" showed the second screen with two displays).
- Sidebar: the collapse arrows sit at the top and no longer cover "+ New client".

## [0.45.0] - 2026-12-29

### Added
- New navigation: left sidebar instead of the top bar, grouped into Monitor, Automate, Tools and Administration, collapsible to icons. On the devices page, clients/sites and tags sit next to it as their own collapsible "Device categories" bar. The browser remembers both states; on phones the menu opens as a drawer.
- Device list: the "IP address" column shows the address of the interface holding the default route (agent 0.45.0+) instead of the alphabetically first one, with the other addresses (e.g. SAN, second NIC) below, excluding Docker/container bridges. The device's interface list marks the default route; CSV export includes all addresses.
- Device list: columns can be reordered freely under "☷ Columns" (drag or ↑/↓); newly enabled columns are appended. The order is saved in the user account.
- Windows: network printers connected via GPO/Active Directory (per-user printer connections of signed-in users) now appear in the printer list.

### Fixed
- Browser remote control: "Ctrl+Alt+Del" now triggers a real Secure Attention Sequence on Windows, so signing in to Windows Server 2019/2022 works. Previously the sequence only arrived as ordinary key presses.

## [0.44.0] - 2026-12-28

### Added
- Software notes: a free-text note per program for all devices (Patches → Packages, with a "with note only" filter) and per device (software list), e.g. "do not update" or "end of support". Both lists can be exported as CSV (#47).

### Fixed
- Windows software inventory now also lists Store/MSIX apps (e.g. PowerShell 7 from the Microsoft Store) and programs installed per user; both can also be uninstalled. After an agent update, the first check-in sets a new software baseline instead of logging every newly detected app as "installed" (#45).

## [0.43.0] - 2026-12-28

### Added

- **Uninstall software** from Roster: an "Uninstall" button in a device's software list and the bulk action "Uninstall software" (by exact program name, e.g. for old versions with known vulnerabilities on many PCs). Windows removes MSI products with `msiexec /x … /qn` and other programs with their registered silent uninstall command, falling back to winget; it never starts an interactive uninstaller. Linux uses the package manager (apt/dnf/pacman/apk, without purge). Requires the permission to operate devices and a confirmation; the result appears under "Run" (#45).

### Fixed

- Linux updates: the full upgrade (`apt-get dist-upgrade`) failed on Debian 13 and Proxmox VE 9 with "--with-new-pkgs is not understood in combination with the other options"; that option is now only passed to `apt-get upgrade` (#45).
- Overview: the "Online" and "Offline" tiles opened the full device list; they now show only online or offline devices. All overview tiles open the list for all devices instead of the site selected last, matching the counts on the tiles (#45).
- Windows updates: updates that are already installed and only wait for the reboot no longer show as pending; Windows Update keeps listing them as "not installed" until the restart. The device shows "Reboot pending" instead (#45).

## [0.42.2] - 2026-12-26

### Fixed

- Windows agent log: `C:\ProgramData\Roster\agent.log` stayed empty on every Windows service since 0.18.12. The agent wrote to stderr first, which a service doesn't have, and the combined writer stopped there; it now writes only to the file (#42).
- "Install winget" on Windows Server: administrators could not run winget from the console ("access denied") because the package folder only allows the system; the task now grants administrators read and execute there, as the community script winget-install does. If the installation fails while a reboot is pending, the output says so, and an empty error from Repair-WinGetPackageManager now shows the full error record (#36).
- Device → Run: long script output (e.g. from "Install winget") was cut off after 160 characters with no way to see the rest; a click on the output now shows it in full (#36).

## [0.42.1] - 2026-12-26

### Fixed

- "Install winget" on Windows Server now adds the winget folder to the system PATH (and removes entries of older App Installer versions), because Windows Server creates no app execution alias and "winget" was unknown in the console although it was installed. Running the task again on an already installed server applies this too (#36).
- Compliance: "Remote Registry disabled" is not applicable on servers running the DFS Namespace service, which cannot start without Remote Registry (#44).
- Agent self-update: downloading the new agent binary no longer aborts after 30 seconds. When many agents updated at once after a server upgrade, the download over a slow line hit that limit and the device showed "Agent update failed" until a later check-in succeeded; the download now has up to 15 minutes (#42).

## [0.42.0] - 2026-12-24

### Fixed

- **"Install winget" failed on Windows Server 2019** ("The App Installer is not registered"): if `Repair-WinGetPackageManager` fails, the task now provisions App Installer with its dependencies and license straight from the official microsoft/winget-cli release for all users, and installs the Visual C++ runtime if it is missing. Thanks to Mega2945 (#36).
- **Compliance: "Built-in Administrator disabled/renamed" failed on domain controllers**: a domain controller has no local accounts, so the check picked up the domain Administrator account, which cannot be renamed locally. On domain controllers the rule now reports "not applicable". Thanks to Mega2945 (#43).

### Added

- **Domain controllers (Active Directory, Windows and Samba)**: the agent detects domain controllers and reports domain, AD site, FSMO roles, global catalog and read-only DCs. Shown in the device overview, as the *AD role* column and as the *Domain controller* filter (also for smart groups). New check type *Active Directory* with the modes replication healthy, AD backup recent, time in sync (PDC/Kerberos) and AD services running. On Windows it reads the values through the ActiveDirectory PowerShell module, so it does not depend on the system language. Suggested by Mega2945 (#43).

## [0.41.0] - 2026-12-23

### Fixed

- **Compliance: Windows Firewall rules ignored GPO settings**: "Windows Firewall on for all profiles" and "Firewall logs dropped packets" read only the local firewall store, so settings enforced by Group Policy were reported as failed. The agent now reads the effective state (`-PolicyStore ActiveStore`). Thanks to Mega2945 (#35).

### Changed

- **Responsive navigation**: on narrow screens (below 1380 px: phones, tablets and narrow windows) the top bar collapses into a menu button; navigation, account, sign-out, language and theme open as a list below it and close again after choosing a page. Headers, search and tab bars wrap or scroll instead of pushing the page sideways. Between 1380 and 1560 px the top bar is slightly more compact; wider screens are unchanged. First step towards a fully responsive interface.
- **Responsive device page**: on narrow screens the client/tag tree collapses behind a "Clients & tags" button, the list and detail view stack vertically, and below 640 px the device list becomes cards with a label per value. Other wide tables scroll sideways inside their frame; key/value lists, grids and the detail panel use a single column. Desktop layout unchanged.
- **Responsive dialogs and forms**: below 640 px dialogs (settings, tags, bulk actions, vulnerabilities, network scan, …) open full screen with a larger close button; the settings navigation becomes one horizontally scrollable bar; inline forms stack, fields with fixed minimum widths may shrink, and inputs use 16 px text so iOS does not zoom on focus. Desktop layout unchanged.
- **Responsive terminal, remote control and flow editor**: the terminal gets a key bar (Esc, Tab, Ctrl, Ctrl+C, arrows) on touch devices and narrow screens and a height that follows the viewport; the remote-control toolbar wraps; in the flow editor the building blocks form a scrollable strip and the minimap is hidden on phones. Desktop layout unchanged.

### Added

- **"Agent connected" in the token window**: after generating the install script ("Add computer") or a token (Settings), the window shows which agents have enrolled with this token, updated every few seconds – no need to leave the window to check that the installation worked. Thanks to Mega2945 (#33).
- **Update agent now, with the reason when an update fails**: the device header has an "Update agent" button whenever the agent is older than the server, and bulk actions offer "Update agent" for many devices – it works even with `disable_auto_update`. If a self-update fails (automatic or on request), the agent reports why (e.g. no write access, download failed); the device shows "⚠ Agent update failed" with the reason, and the command result has the details. Works with agents from this version on. Thanks to Mega2945 (#42).

## [0.40.0] - 2026-12-22

### Fixed

- **Language flipped on login**: submitting username and password with Enter also triggered the language button on the login page, so the interface switched language. In addition, the language is now stored per user and applied after signing in, also in another browser or under another address. Switching the language on the login page wins over the stored one. Thanks to Mega2945 (#33).
- **Device list kept its scroll position when switching client/site**: after scrolling down in one site and picking another, the list stayed at the same height. It now starts at the top. Thanks to Mega2945 (#33).
- **Windows: the agent flagged itself as a suspicious process**: `net localgroup Administrators` (admin inventory) and other processes the Roster agent starts itself showed up as "Suspicious process". Processes whose parent is the running agent (full path) are no longer reported. Thanks to Mega2945 (#33).

### Added

- **Install winget from Roster**: when the "As package" search finds no winget on a Windows device, "Install winget now" installs it right away; for many devices there is the bulk action "Install winget (Windows)". The fixed script (Windows Server 2019/2022, Windows 10 1809+) uses the PowerShell module Microsoft.WinGet.Client and leaves devices that already have winget unchanged. Thanks to Mega2945 (#33).
- **Status while installing**: while updates, software packages, program updates (winget/choco) or Docker images are being installed on a device, the device header shows "⏳ Installation running" (or "queued" until the agent picks it up) and the Patches tab shows what is running, with the latest progress lines. The panel refreshes every 5 s meanwhile. Thanks to Mega2945 (#33).
- **Software list shows existing packages**: entries already registered as a deployable package show "✓ Package: <name>" instead of the "As package" button – matched by name, package ID or a display name starting with the package name ("7-Zip 24.08 (x64)" → "7-Zip"). Thanks to Mega2945 (#33).
- **Allowed processes and scripts**: in Settings → Security, text fragments (e.g. a script path) can be listed one per line. "Suspicious process" and "Suspicious PowerShell script" events containing one of them are no longer reported – for wanted scripts that run regularly. Checked on the server, so it works without an agent update. Thanks to Mega2945 (#33).
- **Pending reboot visible per device**: the agent reports a pending reboot with every check-in (Windows: Windows Update, component servicing and pending file renames; Linux: reboot-required, needs-restarting or a newer kernel). It shows as a badge in the device header, as the new device-list column "Reboot pending" (shown by default) and as a filter condition – no reboot check needed any more. Takes effect with the new agent. Thanks to Mega2945 (#33).

## [0.39.0] - 2026-12-20

### Added

- **Filter devices by tag**: the left sidebar of the devices page lists the tags (smart tags too) with device counts; a click filters the list, sub-tags included. The filter builder also gets a “tag has / does not have” condition.
- **Dashboard: number of bars configurable**: for bar tiles (e.g. attack sources by country), “Number of entries” sets how many values are shown; the rest is grouped as “Other”.
- **Rootkit scan: exclusion list** (#32, Berrybon): glob patterns per policy, e.g. `fwln*`/`tap*`, so Proxmox bridges in promiscuous mode no longer show up as findings on every scan.
- **CVE matching: “fixable” count** (#30, Berrybon): the API additionally reports, per device and in the overview, how many matches have a fixed version.
- **iOS app prepared for the App Store**: store texts (DE/EN), the app's privacy policy on the docs site (roster-rmm.dev/privacy), automatic screenshots in the simulator and an “iOS App Store” workflow that uploads build, texts and screenshots and submits for review. The app shows its real version number under “More”.
- **Public demo with simulated devices**: server demo mode (`ROSTER_DEMO=true`) with a notice banner and the credentials on the sign-in page. Everything that reaches out from the server or locks other visitors out is blocked. Plus the simulator `cmd/demo-sim`: 12 made-up devices over the real agent protocol, with checks, updates, Docker, Proxmox, terminal and files, without ever executing anything. Setup and daily reset in `deploy/demo`. Live at demo.roster-rmm.dev.

### Fixed

- **Dashboard: recent status changes use the tile height**: the list now fills the space the row provides instead of hanging at the bottom of a tall tile with a fixed height. It shows up to 50 changes.
- **More accurate CVE matching** (#26/#30, Berrybon): Linux Mint, LMDE and other Ubuntu/Debian derivatives are mapped to their base release via `/etc/os-release`, Ubuntu LTS and Rocky/Alma with their release version. Devices without a known ecosystem (e.g. unversioned Ubuntu, RHEL) are no longer matched against every OSV ecosystem; old false matches there disappear on the next scan. CVSS v4 ratings are fully computed.
- **Patching** (#25, Berrybon): no more partial upgrades of single packages on Arch (only `pacman -Syu`), apt now installs new kernels in safe mode too, and on Windows “install all” no longer installs drivers, feature upgrades and optional updates – explicitly selected ones still are.
- **Proxmox backup times with a time zone offset**: if an agent reported a guest's backup time in a zone other than UTC, it could no longer be read and the device list failed with “internal error”. The server now stores these times in UTC.
- **Buttons without effect (delete, reboot, install updates, create or delete clients/sites …)**: confirmations went through the browser's `confirm`/`prompt`/`alert` dialogs. Once “Prevent this page from creating additional dialogs” was ticked, the browser silently answered them with “Cancel” and the button seemed to do nothing. All confirmations, inputs and notices now appear as Roster's own dialog (Enter = OK, Escape = Cancel).

## [0.38.0] - 2026-12-14

### Added

- **REST API documented**: new docs page “REST API” (roster-rmm.dev/api) covering API-token authentication, permissions, error format, the main endpoints and examples. Thanks to chstoltz (#24).
- **Install Chocolatey if needed**: new option in the “Install software” bulk action (only for packages with a Chocolatey ID). If Chocolatey is missing on a Windows device and winget cannot handle the package, the agent first installs the Chocolatey client using the official script. Off by default. Thanks to Mega2945 (#20).
- **“Create and install …”** in the “As package” dialog: saves the package and opens the bulk action with it right away to install it on selected devices (#20).

### Fixed

- **Docker: image update not shown on the container**: containers with a fully qualified image such as `docker.io/library/postgres:18` or `docker.io/apache/tika:latest` were not matched to their image (`postgres:18`). The update then only showed in the image list, not on the container, in Patches → Docker, in “Update all” and in the `image_updates` check. Image references are now compared in a normalized form (registry, `library/`, missing tag, digest). Automation patterns like `postgres*` also match the long form. Thanks to Mega2945 (#20).

## [0.37.1] - 2026-12-13

### Fixed

- **Favicon not shown**: the SVG file contained `--` inside comments, which XML forbids, so Firefox and other strict browsers rejected it. Thanks to Berrybon (#23).

## [0.37.0] - 2026-12-12

### Added

- **Docker: apply image updates**: in the Docker tab, "⬆ Update image" updates a container with a reported update, "Update all with updates" all of them. Patching → Docker lists the affected containers across the fleet with selection, "Update all" and a daily automation (allow list and exclusions). The agent recreates Compose containers with `docker compose pull` + `up -d` for the affected services; standalone containers only get the new image. Thanks to Mega2945 (#20).

- **Bulk action for individual devices**: the target "Individual devices" offers search and multi-select. In the device list, "Script / software …" opens the bulk action with the selected devices, e.g. to update an application on just two PCs. Thanks to Mega2945 (#20).

### Fixed

- **Package from software list: missing winget**: on Windows Server, which does not ship winget, the lookup only said "no ID found". The dialog now says winget is missing, shows the PowerShell command to install it and falls back to Chocolatey (including the community repository). Software distribution also names the missing winget instead of "no matching package manager". Thanks to Mega2945 (#20).

- **Settings: scrolling**: switching the area now jumps back to the top instead of keeping the previous area's position. The mouse wheel next to the settings window no longer scrolls the page behind it. Thanks to Mega2945 (#20).

## [0.36.1] - 2026-12-12

### Added

- **Favicon**: the browser tab now shows the Roster ▣ symbol. Thanks to Berrybon (#21).

### Fixed

- **Rootkit scan: false alarms in LXC containers**: shebang scripts from "Run script" no longer land executable in `/tmp` but in the agent's state directory, so they are no longer reported as "executable file in temp directory". Standard device files such as `/dev/null` or `/dev/tty1`, which LXC provides as regular files, are only treated as harmless inside containers; on real hosts they remain a finding. Thanks to Berrybon (#22).

## [0.36.0] - 2026-12-10

### Added

- **Docker: detect image updates**: the agent checks daily whether the registry has a newer build for the containers' images (Docker Hub, ghcr.io, quay.io, own registries; credentials from `docker login`). The Docker tab shows "Update available" on image and container, the tab count turns orange; new Docker check mode *No image updates in the registry* (warning). Thanks to Mega2945 (#20).

- **Create a package from the software list**: "📦 As package" in a device's software list creates a distributable package – on Windows the agent looks up the winget or Chocolatey ID, on Linux/macOS the package name is used. Thanks to Mega2945 (#20).

- **To-dos on devices**: on a device's summary you can note tasks with a note and optional due date, tick them off and reopen them; the list is shared by the team and shows who created or completed what. The new "To-dos" dashboard tile lists open entries (overdue in red), and the device list has a "To-dos" column.

### Fixed

- **Software distribution silently upgraded existing packages**: "Install" let winget (and apt) bring an already installed package to the latest version – with the Proxmox driver package this removed the network driver. Install now leaves existing packages unchanged; updating is its own **Update** action (with a note on driver packages). winget and Chocolatey are found even outside the service's PATH, and pacman/apk IDs now reach the agent. Thanks to Mega2945 (#20).

- **False "administrator accounts changed" incident on German Windows servers**: the agent read `net localgroup` in the OEM code page, so groups with umlauts (e.g. "Domänen-Admins") showed up as removed and re-added after the baseline was saved. The output is now decoded properly, and old baselines don't cause another false alarm. Thanks to Mega2945 (#20).

- **Vulnerabilities on Debian/Ubuntu servers over-counted**: servers were matched against "Debian"/"Ubuntu" without a release – a package counted as vulnerable as soon as any release was affected, and "fixed in" came from another release (e.g. `~deb12` on Debian 13). Now matched per release (`Debian:13`, `Ubuntu:24.04`) as already done for container images; counts correct themselves with the next scan. Thanks to Mega2945 (#20).

## [0.35.0] - 2026-12-10

### Added

- **Assigned policies on the device**: the device overview shows under "Site" which policies apply and where from (direct, via site or client), linking to the policy; the device list has a matching "Policies" column.

- **Flows: ".env file" block and generators**: create a `.env` or set individual keys, only-if-missing (for secrets that stay the same on later runs) or remove them – comments and order stay, values are quoted compose-safe, new files `0600`, backup/diff/rollback. New placeholders in every block: `{{random:32}}`, `{{random_hex:64}}`, `{{random_base64:32}}`, `{{uuid}}`, `{{sha256:…}}`, `{{sha1:…}}`, `{{md5:…}}`, `{{base64:…}}`, `{{bcrypt:…}}`, `{{htpasswd:user:password}}`; secrets appear as `••••` in the preview.

- **Keep third-party applications up to date (Windows)**: the agent reports outdated applications via winget and Chocolatey (Chrome, Firefox, 7-Zip …). New view Patches → Applications with update per device or everywhere, a list on the device under Patches, and a daily automation with an allow list and exclusions (`*` wildcard).

- **Commands expire and can be retried**: commands that are not picked up become "not delivered" after a deadline and never run (reboot/control 1 h, queries 15 min, scripts/updates/installs 72 h); without a result after delivery they become "no response". Previously such commands stayed "waiting"/"running" forever, and a reboot could fire days later. Scripts, updates, installs, reboot and scans can be queued again with "Run again" in the command list.

### Security

- Flow runs (view, test, rollout, cancel, resume, delete) and backup runs now check the user's data scope; rollout devices outside the user's scope are hidden. Previously only the random run ID protected them.

## [0.34.0] - 2026-12-08

### Added

- Sign-in with company accounts: **LDAP / Active Directory** in the normal sign-in form and **single sign-on via OpenID Connect** (Entra ID, Google, Keycloak, Authentik …) with its own button. Accounts are created at first sign-in, roles come from directory/provider groups (re-evaluated at every sign-in, optionally "deny access" without a matching group), local accounts are never taken over. Configured under Settings → Users & roles; bind password and client secret are stored encrypted. SSO accounts can optionally skip Roster's own 2FA when the provider enforces MFA.

- **Backup & restore of Roster itself**: daily automatic backup with retention, on-demand backup and direct download under Settings → General; `roster-server backup` / `restore` on the command line. The format is database-neutral, so a SQLite backup can be restored into PostgreSQL (migration path, `restore -to`). Backups run while the service keeps working; restore checks that the secret key matches.

- **Device lifecycle & warranty**: maintain asset tag, purchase date, warranty end, supplier and order number (device → Inventory → Lifecycle & fields) or take them from a CSV import with preview (matched by serial number or hostname). The server alerts on an approaching and an expired warranty through the alert channels; plus a dashboard tile, a device-list filter and columns, and search by asset tag.

- **Prometheus endpoint** `/api/v1/metrics` for Grafana & co.: device status, last contact, failing checks/tasks, pending (security) updates, reboot required, vulnerabilities, incidents, compliance, OS end of life and warranty per device; accessed with an API token and its data scope – tokens can now also be created and revoked in the web UI (Settings → Security & audit).

- **Proxmox: ZFS pull replication counts as backup** (Miyagi / `bashclub-zsync`): guests with the ZFS property `bashclub:zsync` and a fresh zsync snapshot count as backed up (“ZFS-replicated”) instead of “no backup” in the Proxmox tab, the taskbar app and the “Proxmox backups” check (#19, thanks @Berrybon).

- **License overview**: purchased software licenses against actual installations (Patches → Licenses) – search patterns with exclusions and live preview, per-device counting within the user's data scope, device list per license, alerts on over-licensing and expiry, metrics in the Prometheus endpoint.

### Changed

- PostgreSQL: widening the number and time columns at startup now rewrites each table once instead of once per column – noticeably faster on large databases.

### Fixed

- Settings: checkboxes with a label (e.g. "Verify TLS" for Proxmox) were shown above their text instead of next to it.

### Security

- Frontend: react-router updated to 7.18.7 (Dependabot alerts #2, #3, #18, #19). Of these, only the ReDoS in route matching was relevant to Roster – a crafted link could freeze the browser tab; the open-redirect and SSR advisories concern features Roster does not use (`redirect()`, data router, server-side rendering).

## [0.33.2] - 2026-12-07

### Fixed

- **PostgreSQL (Discussion #16):** Enrolling a device could fail with `invalid byte sequence for encoding "UTF8": 0x00` – agents sometimes report strings containing a NUL byte (e.g. Windows registry values), which PostgreSQL does not accept in text columns. NUL bytes are now removed from all string parameters on PostgreSQL. `TIMESTAMP` columns become `TIMESTAMPTZ` on start, so times written in the server's local time zone are no longer shifted by hours (existing values are read as UTC). API tests can now run against PostgreSQL as well (`ROSTER_TEST_POSTGRES_URL`).

## [0.33.1] - 2026-12-05

### Fixed

- **PostgreSQL (Discussion #16):** A fresh installation with PostgreSQL stopped at migration `0034_unmanaged_devices.sql` (boolean default written as `1`). Several queries also compared boolean columns with `0`/`1`, grouped history buckets in a way PostgreSQL rejects, and `INTEGER`/`REAL` columns were only 32 bits wide there – memory and disk sizes above 2 GB could not be stored. On PostgreSQL the server now widens these columns to `BIGINT`/`DOUBLE PRECISION` on start; existing PostgreSQL databases are repaired as well. The store tests can now also run against PostgreSQL (`ROSTER_TEST_POSTGRES_URL`).

### Security

- Dependencies updated: go-chi/chi 5.4.0 (#17) and seven frontend packages including vite 6.4.6, postcss 8.5.34 and react-router 6.30.6 (#18); this clears the known vulnerabilities in the frontend build tools. Roster was not affected by the chi advisory (client IP middleware), since it determines the client IP itself via `trusted_proxies`.

## [0.33.0] - 2026-12-05

### Added

- The UI shows the server version next to "Roster" and, when GitHub has a newer release, an "Update" badge linking to it. The server asks GitHub at most every 6 hours; turn it off with `update_check: false` / `ROSTER_UPDATE_CHECK=false`. Only visible after sign-in.

### Security
- **Session and token revocation (#7):** Changing your password ends all your other sessions and revokes all your API tokens; the same happens on `server reset-password`, `server disable-2fa` and the admin's 2FA reset.
- **API tokens (#6):** Tokens now always expire (default 90 days, at most one year). Creating one needs a fresh login (under 10 minutes old) or the password – a stolen session cookie can no longer be turned into permanent access, and a token cannot create further tokens. The tray app and iOS app are unaffected (they create their token right after login); tray tokens now expire after 90 days and ask for a new login.
- **Hardening (#14):** The server container now runs as the unprivileged user `roster` (uid 10001); on start the entrypoint takes over `/var/lib/roster`, so existing volumes keep working (`ROSTER_RUN_AS_ROOT=true` keeps root). Base images updated to Alpine 3.23 and Node 24 LTS. New Proxmox hosts verify the TLS certificate by default (untick for self-signed certificates). The HTTP server closes idle connections after 2 minutes and limits headers to 64 KiB. Releases carry `SHA256SUMS`, and GitHub Actions are pinned to commit SHAs. On OPNsense the agent signs its local pkg repository with its own key and keeps it readable by root only. Flow export no longer returns database errors to the client.
- **Agent: no shell or option injection from package and user names (#14):** Package updates on Linux no longer run through `sh -c`; package names, package IDs, macOS update labels and user names for Active Response are checked and may not start with `-` (would be read as an option). Windows update titles are passed to PowerShell base64-encoded, since PowerShell also ends a quoted string at typographic quotes.
- **Sign-in hardening (#14):** An account lock is no longer extended by further failed attempts, and the strict limit (10 attempts) now counts per user *and* source IP – a wider per-account limit across all IPs (50) remains. Before, anyone on the network could keep an admin locked out indefinitely. A TOTP code is accepted only once (no reuse within its validity window). New users need a password of at least 8 characters. If a custom role cannot be loaded, the user gets no permissions instead of falling back to the built-in role's.
- **Secrets encrypted at rest (#8):** TOTP secrets, BitLocker recovery keys, Proxmox token secrets and alert channel configurations (SMTP passwords, tokens) are now stored encrypted with AES-256-GCM. The key lives outside the database: `secret.key` next to the SQLite file (created on first start, in Docker inside the data volume), or `secret_key_file` / `ROSTER_SECRET_KEY_FILE` / `ROSTER_SECRET_KEY`. Existing values are encrypted on the first start after the update. **Back up the key separately** – without it these secrets are lost; with a non-matching key the server refuses to start instead of locking out every 2FA account. Old plain values may still exist in earlier database backups.
- **Server-side request forgery (#12):** Users without the admin role can no longer point alert channels (webhook, ntfy, SMTP) at internal addresses – private, loopback, link-local, CGNAT – unless the network is released in the new setting `internal_targets` / `ROSTER_INTERNAL_TARGETS`; channels an admin set up keep working and stay editable. Link-local targets (including cloud metadata `169.254.169.254`) and multicast are always refused when connecting, even if a host name later resolves differently. Creating and deleting Proxmox hosts is admin-only, and Proxmox errors no longer echo the response body. The external port test only connects to public IPs (or released networks) – the IP comes from the agent.
- **Audit log (#5):** Entries now store the **device** (shown with hostname) and a detail line taken from a fixed list of request fields – e.g. the script with its name, the target path, service or process – never passwords, tokens or configuration; the path keeps its query string (e.g. the upload target) minus secret parameters. Opening and closing a terminal (with shell, user and duration) and starting remote control are audited, and every queued command records the user who triggered it (`created_by`). The audit API pages (`before`, `limit` up to 1000) and filters (`user`, `device`, `q`); the settings page has search fields and "Load older".
- **Native viewer file token (#4):** The file token from `/remote/start` is now bound to the credential that started remote control (session cookie or API token): logging out, revoking the token, changing the password, deleting or demoting the user ends it immediately. It also has a hard limit of 12 hours regardless of use. Browse, download, upload, create folder and delete over the viewer's HTTP endpoints are now written to the audit log under the starting user.
- **Data scope (#3):** Routes that take a device, site, client, network asset or command ID from the body or query now check the user's data scope: running/pruning backups, network scan and SNMP query, site assets (list, adopt, note, delete), custom field values, command results (`/commands/{id}`; BitLocker results must belong to the device in the path), policy assignments and maintenance windows (create and delete). **Bulk actions** on a site, client, group or "all" previously reached the whole fleet for scoped users – they are now limited to devices in scope. Network scans and SNMP queries run **by the server itself** are admin-only (part of #12).
- **Scripts in policies (#3):** Scheduling a library script through a policy (task, script check, remediation, backup script or follow-up action, active response) or a Proxmox remediation now also requires the "operate devices" permission – the policies permission alone could run any script on any device before.
- **Enrollment tokens (#2):** Tokens now always expire (default 24 hours, at most one year; "0 = never" is gone) and the use limit is enforced atomically, so parallel enrollments can no longer exceed it. After enrolling, the agent removes the enrollment token from `agent.yaml` and restricts config, state (agent token) and log to root – on Windows to SYSTEM and Administrators via ACL; under `C:\ProgramData` every local user could read them before, including the agent token. Existing installations are fixed on the next agent start. The install scripts (one-liner, setup assistant, GPO script) create the config with these permissions from the start.
- **Alert channels (#10):** If the SMTP host/port or the ntfy server of a channel changes, the stored password/token is no longer reused – it must be entered again. Previously a settings user could redirect the password to their own server with "Test".
- **Mail header injection (#11):** Hostnames reported by agents are stripped of control characters on enrollment and check-in, and all mail header values are cleaned of CR/LF.
- **Client IP behind a proxy (#13):** `X-Forwarded-*` is only honoured from trusted proxies (new setting `trusted_proxies` / `ROSTER_TRUSTED_PROXIES`, default loopback and private networks), and the client IP is the rightmost entry not added by a trusted proxy – the left part is client-controlled. The production compose file takes the proxy address from `ROSTER_TRUSTED_PROXIES` in `.env` and the HTTP binding from `ROSTER_HTTP_BIND` (e.g. `127.0.0.1:80` when the proxy runs on the same host).
- **Secrets in the log (#9):** The database URL is logged with the password masked; a generated first admin password only appears once in the startup output (stderr), no longer in the structured log.
- Added `SECURITY.md` and enabled private vulnerability reporting on GitHub.

### Fixed

- Login: the 2FA code field now has `id`/`name`, so password managers such as Bitwarden and 1Password recognise it (#15, thanks @Berrybon).

## [0.32.0] - 2026-11-27

### Added
- **Staged flow rollout:** When rolling out, choose how many devices run the flow concurrently (all, 1 = one after another, 3, 5, 10) – so that, say, 50 servers do not pull images from your own registry at once. Waiting devices start as soon as a device reports its result (offline devices free their slot after 30 minutes). The **Stop on failure** option halts the rollout after a failure or rollback ("Continue anyway" lifts the halt), **Cancel waiting** drops the devices not yet started. The rollout continues server-side even with the browser closed.

## [0.31.4] - 2026-11-23

### Fixed
- **Block maintenance filled the write-ahead log:** Every updated row costs ~20 KB in the WAL (row plus four indexes); with 2.3 million stale rows the disk would have filled up because SQLite never resets the log under constant load. Maintenance now works in rounds of 25,000 rows and truncates the WAL after each round.

## [0.31.3] - 2026-11-23

### Fixed
- **Block maintenance (0.31.2) stalled check-ins:** The first maintenance run did not use the new index – SQLite picked the status index and read all 2.4 million "active" rows (2 GB) per batch, so each write lock lasted ~45 s and check-ins failed with "database is locked". The index is now forced and batches are smaller (5,000 instead of 20,000 rows).
- **Write-ahead log grew without bound:** Under constant load (always a reader active) SQLite never reset the WAL – 2.8 GB on the live system, every page lookup walked the whole log. The server now truncates the WAL every 10 minutes and after each maintenance run.

## [0.31.2] - 2026-11-23

### Fixed
- **Slow dashboard and security overview (8–13 s), slow check-ins:** the `ip_blocks` table had grown to 2.6 million rows (2 GB with indexes). Expired fleet blocks were never marked as expired, so they stayed "active" for 14 days before cleanup, and every overview read 30 days of blocks. Now: expired blocks are marked hourly and deleted after 2 days (in batches, without blocking check-ins), overviews read 7 days, and the security overview and dashboard figures are precomputed in the background so the UI never waits.

### Added
- Settings → Security monitoring: **separate block duration for listed IPs** (default 7 days). A short duration re-blocks the same known attack sources on every device daily – at 24 hours that was ~180,000 entries and commands per day on a 65-device fleet.

## [0.31.1] - 2026-11-13

### Fixed
- **False "attack pattern" from mail clients:** setting up mailboxes makes Outlook, Apple Mail and Thunderbird request `/autodiscover/autodiscover.xml`, `/.well-known/autoconfig/…` etc. dozens of times; on a web server without Autodiscover every 404 counted as a suspicious request, and the customer's IP got blocked fleet-wide. Such client probes (Autodiscover/Autoconfig, `/.well-known/…`, `sitemap.xml`, `wpad.dat`, `browserconfig.xml` …) no longer count (agent update needed per device).

### Changed
- Attack-pattern incidents now require **path diversity**: at least 5 distinct paths (new setting "… of which distinct paths") among the suspicious requests – a scanner tries many paths, a misbehaving client repeats the same ones. Works server-side immediately, also for older agents.
- Security → Blocks: searching for an IP also finds network blocks (`…/24`) containing it; new field **Release IP everywhere** sends the release to all monitored devices even without a list entry and points out containing network blocks.

## [0.31.0] - 2026-11-12

### Security
- **Brute-force protection:** 10 failed sign-ins (password or 2FA code) block the source IP and the account for 15 minutes; invalid enrollment tokens are limited the same way. Unknown user names now take as long as wrong passwords (no user enumeration by timing), and at most four argon2 password checks run concurrently – before, a flood of sign-in attempts could drive the server out of memory (64 MB each).
- **Cross-site protection:** changing requests with a cookie session are rejected when they come from a foreign origin (`Sec-Fetch-Site`/`Origin`); terminal and remote-desktop WebSockets accept only the server's own origin instead of any (`OriginPatterns: *`). Native clients are unaffected (token auth).
- **Security headers** on all responses (`X-Frame-Options: DENY`, `frame-ancestors 'none'`, `nosniff`, `Referrer-Policy`, HSTS behind TLS) – the web UI can no longer be embedded for clickjacking.
- **File transfers bound to devices:** an agent may only upload the file of its own pending read command (before, any enrolled agent could store arbitrary data under any key and fill the server's disk); pending uploads can only be fetched by the target device, and served files by the matching device. Uploads without `Content-Length` are refused (`411`) so the free-space check cannot be bypassed.
- `X-Forwarded-For` is only trusted with `ROSTER_BEHIND_PROXY=true` (audit log, sign-in limits, install-script URL).

## [0.30.2] - 2026-11-11

### Added
- Settings → Downloads shows the **version of every viewer and tray package** (and flags packages older than the server). The line underneath now says "Server version" – before, it showed only the server's version, which is why outdated packages went unnoticed.

## [0.30.1] - 2026-11-11

### Changed
- Audit log: folder and multi-selection transfers in the viewer's file manager are logged as **one summary entry** (what, where to, number of files, size, folders, resumed files) instead of one entry per file – a large folder no longer pushes everything else out of the audit view. Single files are still logged individually.

## [0.30.0] - 2026-11-11

### Changed
- **Web file browser and drag & drop onto the remote screen** use the direct file channel too (agent 0.29.0+): the server passes uploads and downloads straight to the agent – no temporary file, no queued command per file; folder listings appear immediately instead of after several seconds, downloads run as normal browser downloads. Older agents keep the previous way automatically.

### Security
- File actions over the direct channel are **audited**: every upload, download, delete and new folder from the native viewer's file manager or the web file browser is logged with user, path and size (before, only "remote control started" appeared).

## [0.29.0] - 2026-11-11

### Added
- Viewer file manager (F9): **multi-select** (Space/Insert, Ctrl+click, Shift+click, Ctrl+A) – copy or delete several files and folders at once. If files already exist on the target, it asks once: **overwrite**, **skip if same size** or **skip all**. Footer shows files, bytes, speed and remaining time with a progress bar; Esc aborts.
- **Resume:** files are written as `*.roster-part` and renamed when complete; F5 again continues aborted files, short connection drops are resumed automatically.

### Changed
- Viewer file manager is **much faster**: a direct file channel through the tunnel (one connection for all files, streamed, no stop-over on the server) replaces one queued command per file – locally 300 small files in 0.1 s instead of ~6 s per file, 1 GB in about a second. Needs agent 0.29.0; older agents keep the old way.

## [0.28.0] - 2026-11-11

### Added
- Native viewer and tray app show their version: the viewer in the window title ("· Viewer 0.28.0"), the tray in the footer; both say "Update … available" when the server is newer (the tray in red). `--version` prints it.

### Fixed
- **Settings → Downloads served outdated viewer and tray packages** (from September/October): a server built with `make server` didn't rebuild them. `make server` now embeds viewer and tray (Linux x86-64/ARM64, Windows) in the server's own version – so file transfers over 32 MB and progress now also reach the native viewer.

## [0.27.0] - 2026-11-11

### Changed
- File transfer (file browser, drag & drop onto the remote desktop, native viewer's file manager): **up to 4 GB instead of 32 MB**. Files are streamed – the server keeps them as a temporary file next to its database instead of in RAM (checks free disk space first) and deletes them right after pick-up; the agent writes into a temporary file and renames it only when complete, so an aborted transfer never leaves a half file; transfers run in the background so the agent keeps checking in. The web UI shows upload percentage and the device-side progress; waiting no longer gives up after one minute while the agent reports progress. Large uploads to agents older than 0.27.0 are refused with a clear message (they could only take 32 MB).

## [0.26.0] - 2026-11-10

### Added
- Remote desktop on Linux: **clipboard sync** in both directions – X11 via the CLIPBOARD selection, Wayland via the data-control protocol (labwc/Raspberry Pi OS, Sway, Wayfire, niri, Hyprland).

## [0.25.0] - 2026-11-10

### Added
- Remote desktop on **Linux**: real screen, mouse and keyboard instead of the colour-gradient test image – Wayland with wlroots (labwc on Raspberry Pi OS, Wayfire, Sway, niri, Hyprland) via `wlr-screencopy` and virtual pointer/keyboard, and X11 via the X server with XTEST. The agent finds the logged-in user's session on its own; nothing to install. GNOME/KDE on Wayland and other systems show a clear notice instead of the test image; without a session the viewer waits for a login.

## [0.24.1] - 2026-11-09

### Fixed
- Flows: deleting runs/flows and starting test runs/rollouts no longer rely on the browser's confirm dialog – browsers silently answer "Cancel" once "prevent additional dialogs" was ticked, so the delete button seemed to do nothing (unless DevTools were open). The button now asks itself ("Sure? Click again").

### Added
- Flow editor: save feedback – "✓ Saved at …" after saving and "● Unsaved changes" while editing.

## [0.24.0] - 2026-11-09

### Fixed
- Flows: the *Roll back* block with "restart services" now brings up the **whole Compose project** – previously only the services found by *Find files* (e.g. php-fpm) went back, while web/cron kept running on the new image.

### Added
- Flows: five new blocks – **Filesystem** (`mkdir`/`chmod`/`chown`/`file`, idempotent, rollback removes newly created directories/files and restores permissions/owner), **Command in container** (`docker exec` in a Compose service, e.g. cache clear/migrations), **Back up database** (MySQL/MariaDB, MongoDB, PostgreSQL dump with credentials from the container environment, gzip, keeps the newest N, kept on rollback), **Clean up Docker** (dangling or unused images, preview lists them) and **Notify** (sent by the server via the alert channels, also during maintenance windows). Every block gets an optional **"Only run if …"** condition (empty value = skip, `!` = only if empty). *Check* can test whether a **path exists**. The preview remembers paths a previous line would create. Template *Compose: raise version if older* extended: optional DB backup, volume directory with bind volume, post-update command, cleanup, success/failure messages.

## [0.23.3] - 2026-11-09

### Fixed
- Flows, *Find files* (Compose image): the image **name is enough** (`php-fpm-prod` finds `registry…/docker/php-fpm-prod`), `*` works as a wildcard. Previously only the full repository matched. Version comparison ignores **variant suffixes** like `_tp` (`2.4.0_tp` counts as 2.4.0 – previously not comparable, so such hosts were skipped as "not affected"). New placeholder `{{value.suffix}}`; the template *Compose: raise version if older* keeps the suffix (`2.4.0_tp` → `2.5.0_tp`).

## [0.23.2] - 2026-11-09

### Changed
- Flows, *Edit YAML*: a short-form value (`{driver: local, driver_opts: {…}}`, `[a, b]`) is written as an indented block when the key is created – a named volume with driver options now fits on one `ensure` line. `{}`/`[]` stay as they are.

## [0.23.1] - 2026-11-09

### Added
- Flows: **try out YAML edits** – *Try it out …* on the *Edit YAML* block opens a three-column window (input YAML + parameter values | operations, applied to the block | live preview as diff or result, with a message per operation). The server computes it with the same code as the agent (`POST /flows/yaml-preview`); nothing is saved or executed. YAML logic and diff moved to shared packages (`internal/shared/yamledit`, `textdiff`).

## [0.23.0] - 2026-11-09

### Added
- Flows: new blocks **Read value** (YAML/JSON path or `.env` key, extract image tag/repository → `{{steps.ID.value}}`) and **Edit YAML** (`set`/`append`/`ensure`/`delete` with brace expansion `{web,php-fpm,cron}` and `{{value.repo}}`; edits are applied at the exact position, so comments, quotes and indentation stay; result re-parsed before writing, backup/diff/preview, idempotent). *Check* compares **versions** (`version_lt` … `version_eq`) and can **end the flow without error** when not met ("otherwise do nothing"). Template **Compose: raise version if older** (read php-fpm tag, < 2.5.0 → raise web/php-fpm/cron, add mount + volume, pull, up, check, roll back on failure). JSON Schema extended (format version stays 1).

## [0.22.0] - 2026-11-09

### Added
- Flows: **exchange format `roster-flow` (version 1)** – export a flow as `<name>.roster-flow.json` (list and editor) and import it on another server (upload or paste, *Check* validates without changes; same-name flows stay untouched, the import becomes "Name (Import)"). Library scripts are embedded on export. Published **JSON Schema** `https://roster-rmm.dev/schemas/roster-flow-1.schema.json` for editor validation/completion. API `GET /flows/{id}/export`, `POST /flows/import` (`?dry_run=1`).

## [0.21.6] - 2026-11-07

### Added
- Container security: number of **fixable** findings per image (Docker tab and *Security → Containers*), filter "fixable only", header badge "with fixable critical/high", sort order fixable critical/high first. Debian's own urgency (unimportant/low/medium/high) replaces the generic CVSS level where set.

### Fixed
- Container security: "Fixed in" is taken only from the image's own release (e.g. Debian 13). Previously it could show a version from another release (Debian 14 `8.21.0~rc2-1` for curl in trixie), suggesting a new image would fix it. Unfixed findings now show "no fix yet". Container scans no longer reuse fix data from host scans. Migration 0079 re-matches all images once.

## [0.21.5] - 2026-11-07

### Fixed
- Container security: image scans and their vulnerabilities are removed on every check-in as soon as no container (running or stopped) uses the image anymore – e.g. the old `jrcs/letsencrypt-nginx-proxy-companion` after switching, which still exists locally until `docker image prune`. Previously they stayed under *Security → Containers* until the image itself was deleted; hosts without any containers/images now drop all scans and database inventories too.

## [0.21.4] - 2026-11-07

### Fixed
- Flows: opening a stored run from the run history now shows that run's parameters and preview server instead of the flow's defaults.

## [0.21.3] - 2026-11-07

### Changed
- Flows: *Find files* never matches the flow's own backups (`*.roster-bak-*`, `*.roster-tmp`) – previously a pattern like `dir/*` picked them up on a second run. *Replace text* without any match now **ends the flow without error** (status "not affected": device already switched), so pull/up/restart are skipped; option "Continue even if nothing was replaced" keeps the old behaviour.

## [0.21.2] - 2026-11-07

### Added
- Flows: **copy** a flow (list and editor, "Name (copy)"; in the editor the current, unsaved state is copied) and **delete single runs** from the run history. Route `POST /flows/{id}/copy`, `DELETE /flow-runs/{id}`.

## [0.21.1] - 2026-11-07

### Fixed
- Flows: the *Docker Compose* block now also works after *Find files* in path mode – compose files among the matches (docker-compose*.yml, compose*.yaml) become the project (name from the labels of running containers in that directory, otherwise the directory name). Previously the preview failed with "no Compose project known".

## [0.21.0] - 2026-11-07

### Added
- **Flows (flow designer).** New page *Flows*: blocks (find files, replace text, Docker Compose, command/script, query API, check, roll back, wait) connected on a canvas (React Flow) via ok/error outputs, with parameters and placeholders (`{{param.X}}`, `{{steps.ID.value|out|json.path}}`, device fields). The agent runs the graph natively (command `run_flow`) – dry-run preview with unified diffs on one server, test run on that server, then rollout to company/site/tag/all or the affected devices. Per-file backups, automatic rollback when an error output is not connected, run history. Templates: *Replace image in Compose* (also from *Security → Containers*: "Replace image …"), *Replace value in file and restart services*, *Query API and write value*. Migration 0078.

## [0.20.2] - 2026-11-06

### Added
- **OPNsense: agent survives firmware upgrades.** On startup the agent registers itself as OPNsense plugin `os-roster-agent`: local package built with the firewall's own `pkg` (ABI `FreeBSD:*:amd64`, fallback host ABI), local repository `/var/lib/roster/pkg` (+ `/usr/local/etc/pkg/repos/roster.conf`), entry in `config.xml` via `register.php`, service enabled via `/etc/rc.conf.d/rosteragent`. Re-run after every agent self-update. If files are missing after an upgrade, reinstall under System → Firmware → Plugins. Installer also writes `/etc/rc.conf.d/rosteragent`.

## [0.20.1] - 2026-11-06

### Added
- **Security → Containers:** fleet overview of all container images (grouped across devices, critical/high and SSH/FTP/Telnet filters, expandable devices and findings) and the database inventory of all database containers, with a link to database deviations. Route `GET /security/containers`.

## [0.20.0] - 2026-11-06

### Added
- **Container security.** The agent reads os-release and the package list of every image of a running container once a day via `docker exec` (apk/dpkg/rpm); the server matches them against OSV.dev with the versioned ecosystem (Alpine 3.x, Debian 12, Ubuntu 24.04, Rocky/Alma). Results per image in the Docker tab (base OS, packages, critical/high counts, detected services such as sshd/ftpd, "not checkable" for distroless images), full list in the Vulnerabilities tab and the fleet vulnerability view ("Container images"). Button "Rescan images", command `scan_images`. Migration 0077.
- **Database deviation (`db_change`).** In MongoDB, MySQL/MariaDB and PostgreSQL containers the agent lists databases and collection/table counts per check-in (credentials from the container environment, never transmitted). The server compares with the previous check-in and raises the incident "Database deviation": new database = warning; deleted or emptied database, ransom-style names (README/WARNING/RECOVER/…) or "data gone + note database" = critical. MITRE T1485/T1486, Active Response trigger (run script). Docker tab shows the inventory per container.
- **Docker checks:** modes "Databases in container" (expected list, optional container filter) and "No image older than N days" (uses the new image creation timestamp).

### Fixed
- CVE scan: "Fixed in" now takes the version of the queried ecosystem/release (Ubuntu/Debian records list one entry per release; previously the first entry, often of an older release, was shown).

## [0.19.1] - 2026-11-05

### Added
- Ubuntu **phased updates**: the agent asks `apt-get -s dist-upgrade` which upgrades apt defers due to phasing and marks them in the update list (badge "deferred (phasing)"). The install actions on the device, in the bulk action and on the Patches page get the option **Install phased updates now** (`APT::Get::Always-Include-Phased-Updates=true`). Without it, apt skips those packages – which looked like "dist-upgrade did not install everything". Migration 0076.

## [0.19.0] - 2026-11-03

### Added
- File integrity **who-data**: with the policy switch "Identify who changed files" the agent maintains auditd watch rules on Linux (`-w <path> -p wa -k roster_fim`, read via `ausearch --checkpoint`) and on Windows sets success SACLs on the monitored paths and reads events 4663/4660. Changes then carry user and process in the event list (column "Who") and in notifications. Migration 0075 also adds the policy switches for system-state monitoring and the rootkit check.

### Added
- Compliance catalog grown from 48 to 106 rules towards CIS Level 1: Linux (SSH idle/grace/empty passwords/rhosts/sessions/log level, pam_pwquality and pam_faillock, password ageing and umask, cron permissions and cron.allow, log file permissions, sticky bit, /tmp and /dev/shm mount options, home directory permissions, sysctl rp_filter/log_martians/redirects/source route/ICMP broadcasts/kptr_restrict, persistent journald, unused filesystem modules) and Windows Server (password history/age, lockout duration, anonymous enumeration, SMB signing, NTLMv2 only, RDP idle timeout, screen lock, firewall logging, Remote Registry, Print Spooler, WinRM basic/unencrypted, NetBIOS, Defender cloud/PUA, UAC secure desktop, SEHOP, DEP, PowerShell script block logging, audit policies for logon/account management/process creation/policy change, event log sizes, cached logons, autologon) – PowerShell-3-safe (`net accounts`, WMI, `auditpol` by GUID, `bcdedit`). Every rule carries **framework references** (CIS, PCI DSS, ISO 27001) shown as badges with a framework filter on the device, fleet and policy views, plus English descriptions and remediations.

### Added
- **Rootkit and malware check** (policy switch): once a day the Linux agent looks for hidden processes (answer to `kill(pid,0)` but missing in `/proc`), a non-empty `/etc/ld.so.preload`, hidden kernel modules, interfaces in promiscuous mode, executables/setuid files/ELF binaries in `/tmp`, `/var/tmp`, `/dev/shm`, regular files in `/dev` and known rootkit paths (Reptile, Diamorphine, Jynx, BEURK). Findings become the critical incident **Rootkit indicator**. Files created or modified according to file integrity monitoring are scanned with ClamAV (`clamdscan`/`clamscan`, Linux) or Defender (`MpCmdRun`, Windows) if present → critical incident **Malware**. Button "Rootkit check now" on the device's file-integrity tab.

### Added
- **System-state monitoring** (policy switch): every hour the agent compares listening ports, kernel modules, cron entries, UID-0 and administrator accounts, enabled systemd units/timers (Linux), auto-start services and scheduled tasks (Windows, via `net localgroup`/WMI/`schtasks`, Server-2012-safe) and launchd jobs (macOS) with its baseline. Each change becomes the incident **System change** (critical for a new UID-0 or administrator account), listed as "+ new, - gone".

### Added
- File integrity monitoring covers the **Windows registry**: rule paths like `HKLM\SOFTWARE\…`, `HKU\*\…` (all loaded user profiles; `HKCU` maps to that) or `HKCR\…`. Keys count like directories, values like files (hash over type and data), new or removed sub-keys are reported (e.g. a new service). The policy gets a button with 18 registry defaults: Run/RunOnce (machine, WOW6432Node, per user), Winlogon, Image File Execution Options, AppInit_DLLs, Services, LSA, Session Manager, Browser Helper Objects, scheduled-task cache, UAC policies, Terminal Server, Defender exclusions.

### Added
- Log sources: new formats **HAProxy** (HTTP log), **Traefik** (JSON or common log), **MySQL/MariaDB** error log (access denied, host not allowed) and **firewall drops** (iptables/nft/ufw kernel log, Windows `pfirewall.log`), plus `apache_access` as an alias of the combined log. New source types **systemd journal** (target `kernel` or a SYSLOG_IDENTIFIER – nft/iptables logs on hosts without rsyslog) and **Docker events** (`exec` in a container, start/stop/die). Templates for all of them in the policy.
- New incidents **Port scan** (≥ N distinct target ports from one IP within the brute-force window, default 10, Settings → Security monitoring; auto-blocked like brute force) and **Command in container** (`docker exec`).

### Added
- Windows login monitoring now also reads the **System** log (7045 service installed) and **PowerShell/Operational** (4104 script block) besides Security, with a cursor per log, and evaluates 4698/4702 (scheduled task created/changed), 1102 (audit log cleared) and 4688 (process creation – only suspicious patterns: certutil/bitsadmin downloads, encoded or hidden PowerShell, mimikatz/procdump/psexec, vssadmin delete shadows, wevtutil cl, schtasks /create, net user, Office spawning shells, …). New incident kinds **Persistence** (warning), **Audit log cleared** (critical) and **Suspicious process** (warning). Prerequisites: audit policy "Process Creation" with command line, "Other Object Access", Script Block Logging (missing logs are skipped).

### Added
- **Threat intelligence**: the server fetches five public block lists daily (Spamhaus DROP, blocklist.de, Feodo Tracker, CINS Army, Tor exit nodes; cached in the database, feeds selectable). Source IPs of incidents, login events and blocks are flagged with the list name, and both lists can be filtered to listed IPs. A listed IP raises the incident **Known attack source** on its first failed login, suspicious request or firewall drop and is blocked fleet-wide right away – regardless of thresholds and of the general fleet-block switch (Settings → Security monitoring; never-block list and private addresses stay exempt). New tab Security → **Threat intelligence** with feed status, refresh and IP lookup; migration 0074.

### Added
- Security → Incidents: every incident carries its **MITRE ATT&CK** techniques (e.g. T1110 Brute Force, T1070.001 Clear Windows Event Logs) as links into the ATT&CK matrix, and the incident list can be filtered by technique. The catalog of incident kinds (`GET /security/kinds`) is now the single source for server, policies and UI.
- Settings → Security monitoring: **severity per incident kind** can override the default (Info suppresses the notification, the automatic response still runs).

## [0.18.19] - 2026-11-03

### Changed
- Agent: results of `block_ip`/`unblock_ip` are reported with the next regular check-in only (no extra check-in at all). The one-per-minute coalescing from 0.18.18 still fired once a minute per device because every device receives a block command about every 30 s under fleet blocking.

## [0.18.18] - 2026-11-03

### Changed
- Agent: results of `block_ip`/`unblock_ip` commands are reported in a coalesced check-in at most once per minute instead of immediately after each command. With fleet blocking every device received a block command every minute or so and checked in every 30 s (six times the regular rate). Interactive commands still report immediately.

## [0.18.17] - 2026-11-03

### Fixed
- Device list (polled every 15 s by dashboard and device page) was expensive per device: the "latest result per task" subquery ran quadratically over the device's task results, and the open-incident count read rows instead of an index. Migration 0073 adds `task_results(device_id, task_id, ran_at)` and `security_incidents(device_id, status)`.

### Added
- Regression test for the Windows agent: fails when the embedded EXE would no longer start on Windows Server 2012 (PE minimum version above 6.1 or static imports of Windows-10-only APIs).

## [0.18.16] - 2026-11-03

### Fixed
- Dashboard took seconds to open and pushed the CPU up: the security summary and the country widgets joined the big event/block tables with the device table, and once SQLite had planner statistics it walked them per device (11 s for the blocked-IP count, 1.5–2.3 s per login query). These queries now read only covering time indexes without a join (new index `auth_events(ts, kind, source_ip, device_id)`, migration 0072) and filter by device in Go.
- SQLite used a single connection, so every UI request waited behind every check-in write and vice versa. The server now uses a small pool (WAL readers run in parallel; transactions start with `BEGIN IMMEDIATE`, busy timeout 15 s, `synchronous=NORMAL`).
- Finished `block_ip` commands are deleted after two days regardless of the result retention – with fleet blocking they were 155 MB of bulk rows.

### Added
- Requests slower than 5 s are logged with path, status and duration (long-polls excluded).
- `ROSTER_PPROF_ADDR` (e.g. `127.0.0.1:6060`) enables Go's pprof endpoints for diagnosis.

## [0.18.15] - 2026-11-03

### Fixed
- Fleet blocking woke every device immediately for each copied block, so with thousands of incidents a day the whole fleet checked in every ~20 s (12× the regular rate, ~1,500 check-ins per 10 minutes) and each check-in scanned the device's thousands of block rows for expired commands. Copies now arrive with the next regular check-in, and the expiry check walks the device's few pending commands instead (plus index `ip_blocks(status, device_id)`, migration 0071).

## [0.18.14] - 2026-11-03

### Fixed
- Dashboard slow: every widget recomputed all current metrics on each poll (all devices, check states, countries of blocked IPs and attack sources – two passes over the block table with 380,000 rows). The metrics are now cached for 30 s per visibility scope, the blocked-IP count uses the time index instead of scanning the whole table (2.6 s → 0.3 s), and SQLite's planner statistics are refreshed (`PRAGMA optimize`) with each cleanup run.

## [0.18.13] - 2026-11-03

### Fixed
- Server CPU at 100 % of a core and check-ins still timing out: every command result looked up its incident with a full scan of `security_incidents` (several times a second with fleet blocking), and the dashboard scanned the whole `ip_blocks` table every 15 s for the blocked-IP counts. Migration 0070 adds indexes on `security_incidents(response_command_id)` and `ip_blocks(created_at, ip, device_id)`; the security summary is cached for 60 s.

## [0.18.12] - 2026-11-03

### Fixed
- Agent: a hanging ad-hoc command no longer freezes the check-in loop (the device then showed as offline although the remote viewer still worked). Synchronous commands are limited to 10 minutes, and **Scan updates** runs in the background with a 30-minute cap – the Windows Update search on an old Windows Server 2012 without current servicing-stack updates can take hours.
- Server: block commands a device could only pick up after the block had already expired (device offline at the time) are discarded at check-in instead of being executed one by one.

### Added
- Windows agent service writes its log to `C:\ProgramData\Roster\agent.log` (rotated at 5 MB), since the Service Control Manager discards stderr.

## [0.18.11] - 2026-11-02

### Fixed
- Active Response no longer stalls agent check-ins: with fleet blocking on, every brute-force incident queued the block on ~65 devices one transaction at a time, inside the check-in request, with two unindexed look-ups per device. At several thousand incidents a day check-ins ran into the 30 s timeout (`context deadline exceeded` while saving check results, policies and commands). Responses now run in a serial background worker, the fleet block is a single transaction, and `ip_blocks` gets an index on the address (migration 0069).

### Changed
- Retention of the bulk security tables: raw login/log events are kept 30 days (was 90), finished IP blocks 14 days (was 90). Incidents still stay one year. With web scanners the raw events exceed 100,000 rows a day, and fleet blocking stores one block row per device and address.

## [0.18.10] - 2026-11-02

### Fixed
- Windows agent on **Server 2012/2012 R2, Windows 7/8.1**: the EXE was rejected as "not a valid Win32 application" because the Go linker stamps Windows 10 as the minimum OS version into the PE header. The build now lowers it to 6.1 (`tools/pepatch`, also for tray, viewer and the Windows server binary); the runtime itself only needs Windows 7 APIs. Verified under Wine reporting Windows 6.2.9200.
- Windows install snippet: forces TLS 1.2 and uses `-UseBasicParsing`, so it works with PowerShell 3/4 on older servers (no Internet Explorer engine, TLS 1.0 default).

## [0.18.9] - 2026-11-02

### Added
- Log sources: **SQL injection** in path or query counts as a suspicious request – `union select`, `' or 1=1`, `sleep(`, `benchmark(`, `waitfor delay`, `information_schema`, `load_file(`, `into outfile`, `extractvalue(`, `admin'--` and more; the URL-decoded form is checked too (`%27%20or%201%3d1`, `union/**/select`). POST bodies are not in access logs and stay invisible; that needs a WAF (ModSecurity denials are recognised in the web error log) or an application log as a custom-pattern log source.

### Changed
- Housekeeping: finished IP blocks (released, expired, failed) are deleted after 90 days; the table grew without bound before (fleet blocking creates one row per device and incident).

## [0.18.8] - 2026-11-01

### Added
- Security → Incidents: **filter by country** of the source IP (select with flag, “Unknown” for addresses without a mapping); clicking a country in the *Attack sources by country* tile sets the filter. API: `GET /security/incidents?country=DE` (`?` = unknown).

## [0.18.7] - 2026-11-01

### Changed
- Device → Security: separate **Incidents** tab (security incidents, active IP blocks, open-incident counter); **Logins** now shows only the monitoring card and login events – split like the fleet page.
- Device → Logins: column is now “Events since agent start” (with explanation), as the counter only counts new lines while “Test” reads retroactively.

## [0.18.6] - 2026-11-01

### Changed
- Dashboard: country metrics show up to 40 countries as bars, sorted descending (instead of 12 + “Other”); the remainder is labelled “Other (n countries)”.

## [0.18.5] - 2026-11-01

### Fixed
- **Automatic blocking no longer blocks private/internal addresses** (10/8, 172.16/12, 192.168/16, 100.64/10, fd00::/7, link-local). Background: a log source behind a reverse proxy only saw the proxy's Docker-internal address; the “attack pattern” incident blocked it fleet-wide in DOCKER-USER and cut the proxy off from the backends. The incident is still recorded, the response reads *skipped: private address*. Settings → Security monitoring has an opt-in; manual blocks remain possible.

### Added
- Security → Blocks: **search** (IP/network, device, reason, creator) and **status filter** (active/queued, expired, released, failed) – server-side, up to 1,000 rows; the **everywhere** button releases an IP on all devices with one click (`POST /security/unblock-ip`).

## [0.18.4] - 2026-11-01

### Fixed
- Log sources: lines from **nginx-proxy** (forego prefix with colour codes) were not unwrapped cleanly, so the bare-IP detection did not apply. ANSI codes are now stripped. New attack patterns: command/code injection in path or query (`cmd=`, `=curl`, `${jndi`, `<script`, `/etc/passwd`, `/proc/self` …), hidden files (`/.git`, `/.terraform`, `/.env`), credential/config files (`server.key`, `credentials`, `.tfvars`, `.toml`, `.properties`, `.pem` …), a reverse proxy's **503** without a matching backend host counts like 404, and failed requests to the **IP address instead of the domain name** (default host `_`) count as scanner activity. On a real nginx-proxy log (5,000 lines) detection rises from 1,820 to 2,709 hits.

## [0.18.3] - 2026-11-01

### Added
- Policies → Security → log sources: **Test** – the agent of a device of your choice reads the last lines of the source (even before saving) and shows files/containers found, hits and a sample of recognised events; if no container matches, the names of the running containers.
- Device → Logins: card **Monitoring on this device** – effective login monitoring, file integrity, compliance and log sources with the read status reported by the agent (policy, targets found, events since agent start, last hit, error) and a test per source. The agent reports the status with every check-in.
- **Countries of source IPs**: embedded IP-to-country database (ip-location-db, public domain, no external service). Flags on incidents, login events and blocks, a *Country* column on blocks, tiles *Attack sources by country (24 h)* and *Blocked IPs by country (30 days)* on the Security page, and the dashboard metrics **Blocked IPs by country** and **Attack sources by country** (bar/donut/history; new users get the country chart by default). `make geoip` refreshes the database.

## [0.18.2] - 2026-11-01

### Added
- Policies → Notifications: **Report security incidents** – one checkbox per incident kind (brute force, login after brute force, attack pattern, new source IP, account change, lockout, file change) and the option *do not report when the source IP was blocked automatically*. Incidents are always recorded; this only controls the alert channels (push, e-mail …). Messages now include the reaction taken.
- Security log sources: format **Mail** (Postfix SASL, Dovecot, Exim) and Apache support in the web error log format; the templates are generic now (web server as file or Docker container, SSH/SFTP container, FTP, mail, custom pattern).

### Fixed
- Policies: the log-source form overflowed the card; the layout is rebuilt.

## [0.18.1] - 2026-11-01

### Changed
- Policies: the policy editor is split into tabs – **Checks, Tasks, Backups, Notifications, Security, Assignments** – with the number of entries per tab, instead of one long page. README and landing page now describe fleet patch management and security monitoring incl. log sources and automatic blocking.

## [0.18.0] - 2026-11-01

### Added
- Security: **automatic blocking without policy rules** – Settings → Security monitoring can block the source IP of every brute force, login after brute force and attack pattern on the reporting device (duration from one hour to permanent). Optional **fleet blocking** blocks the address on every device whose policy monitors logins or reads log sources, and **subnet blocking** blocks the whole IPv4 /24 once several suspicious IPs from the same network showed up within 24 hours.
- Security: **log sources** per policy – the agent reads additional logs every minute: files (globs) or the output of Docker containers (name or pattern). Formats: nginx access log (401 → failed login; scanner paths, malformed requests → suspicious request), nginx error log, sshd output of SSH/SFTP containers (e.g. atmoz/sftp), FTP servers (vsftpd, proftpd, pure-ftpd) and custom regular expressions. Templates for nginx-proxy and SFTP containers.
- Security: new incident **attack pattern** (N suspicious requests from one IP within the window, default 20) with the same responses as brute force, and a second brute-force rule for **distributed slow attacks**: N attempts with unknown user names within 24 hours (default 5) regardless of the per-window threshold.
- Security: **bulk blocking** in the Incidents tab – select many incidents, block all their source IPs with one click (duration, fleet option) and acknowledge them in the same step. Manual blocks accept networks in CIDR notation and can target all monitored devices.

### Changed
- Agent: IP blocks are now also enforced in the nftables **forward** hook (and `FORWARD`/`DOCKER-USER` with iptables), so blocked addresses can no longer reach Docker containers with published ports; networks are stored in interval sets. Agents older than this version only block in the input hook.

## [0.17.3] - 2026-11-01

### Added
- Security: manual IP blocks in the **Blocks** tab (device, IP, duration, reason) and a duration choice at incidents – one hour, 24 hours, 7 days, 30 days or **permanent**.

### Fixed
- Security: blocking an IP that is already blocked no longer creates a duplicate entry – the existing block is renewed with the new duration (also makes a temporary block permanent).
- Vulnerabilities: the **severity** column was empty for almost all findings. OSV details were only fetched for the first 300 entries per scan and CVSS vectors were not evaluated. The scanner now derives the level from distribution priorities (Ubuntu/Debian), computes CVSS v2/v3 base scores, inherits the level from linked CVEs (e.g. USN notices), reuses details already stored, fetches up to 1000 new ones in parallel and uses the long description when the summary is missing.

## [0.17.2] - 2026-11-01

### Fixed
- Agent: fixed a **check-in storm** – checks with frequency "every check-in" always produced fresh results and immediately triggered the next check-in, so agents checked in roughly every second instead of at the configured interval. An immediate check-in is now only requested when a check status changed or a task ran, at most once every 30 seconds.

## [0.17.1] - 2026-11-01

### Fixed
- Policies: the policy editor crashed ("Cannot read properties of null") when the compliance rule catalog was loaded – rules without a profile restriction were delivered as `null`; the server now sends empty lists and the editor tolerates missing fields.

## [0.17.0] - 2026-11-01

### Added
- Patches: new **Patches** page with all pending updates across the fleet – security updates
  first, filters (client, site, security only, approved only, search), multi-select with
  approve/revoke and install (approved / security / approved security / all, apt strategy).
  Summary tiles (devices with security updates, share without security updates, never scanned).
- Patches: the agent now reports **security updates** separately (apt `-security` suites, dnf
  security advisories, Windows Update categories/MSRC severity, macOS “Security”) plus new and
  installed version and source. Device list column and filter "Security updates", smart-group
  field `security_updates_count`, dashboard tile and statistics key `security_patches`.
- Patches: "Install security updates" per device, in the device list bulk bar and in bulk
  actions (scope: all / approved / security only, apt strategy).
- Patches: **patch history** – the agent reads what was installed, upgraded or removed from
  the package manager logs (apt `history.log` incl. rotated files, `dnf.rpm.log`, `yum.log`,
  `pacman.log`), the Windows Update history and `softwareupdate --history` (macOS). Fleet
  timeline on the Patches page ("History" tab with period/action/client filters), 90-day
  history per device in the Patches tab, kept for one year; the health report gains a
  column "Installed (7 days)".
- Patches: **package and repository inventory** – "Packages" tab (installed software across
  the fleet grouped by package and version with distribution bars and the devices per
  version) and "Repositories" tab (apt incl. deb822, dnf/yum, zypper, pacman, apk, winget,
  brew; filters for third-party repos, disabled sources and sources without signature
  check). Per device: package sources in the Patches tab, **automatic-update status**
  (unattended-upgrades, dnf-automatic, Windows Update, macOS), **running vs. installed
  kernel** (reboot hint; the reboot check now also uses `needs-restarting` and the kernel
  comparison) and OS details (codename, Windows build/edition, macOS build). New device
  list columns, filters and smart-group fields (`auto_updates`, `os_codename`,
  `os_edition`, `kernel_pending`).
- Patches: **OS lifecycle (EOL)** – the server matches each device's OS version (Ubuntu,
  Debian, RHEL family, Fedora, Alpine, openSUSE/SLES, Amazon/Oracle Linux, FreeBSD, macOS,
  Windows client incl. Enterprise/LTSC cycles, Windows Server) and Proxmox VE against
  endoflife.date (fetched daily, cached server-side). "Lifecycle" tab on the Patches page,
  "End of support" badge on device, list column, filter and smart-group field `eol_status`,
  dashboard tile, alert when the end of support is approaching (lead time configurable,
  default 90 days) or reached. Settings → Notifications: lead time, alert switch and
  "Re-evaluate now". Rolling-release systems are skipped.
- Security: **file integrity monitoring (FIM)** – policies get a "Security monitoring"
  section with monitored paths (file, directory or glob; recursive; exclusion globs;
  platform; alert on/off; "Insert default paths" for /etc, /usr/local/bin, ~/.ssh, cron,
  Windows hosts/Tasks/Startup, macOS LaunchDaemons) and a scan interval. The agent keeps a
  baseline (SHA-256, permissions, owner, mtime) in its state directory and reports created,
  modified, deleted and permission/owner changes; alerts are bundled per check-in. New
  "Security" page with the fleet-wide "File integrity" tab (filters, acknowledge), device
  tab "File integrity" (re-scan, reset baseline) in the new "Security" tab group, open-change
  counter on the device.
- Security: **login monitoring and incidents** – with "Monitor logins" enabled in a policy the
  agent reads SSH/console logins, sudo/su and account changes incrementally from journald or
  `/var/log/auth.log`/`secure`, the Windows Security log (4624/4625/4740/4720/4726/4728/4732 …)
  and the macOS unified log. The server derives **incidents**: brute force per source IP
  (threshold and window configurable), successful login after brute force (critical), first
  login from a new source IP (after a learning phase), account/group changes (admin groups as
  warning) and lockouts – each alerted through the usual channels. Security page tabs
  "Incidents" (acknowledge/resolve, filters, top source IPs) and "Logins", device tab
  "Logins", open-incident counter in the navigation, device list and dashboard. New settings
  area "Security monitoring" (thresholds, learning phase, never-block list, cooldown).
- Security: **compliance / baseline checks** – a CIS-style rule catalog (Linux: SSH settings,
  /etc/shadow and /etc/passwd permissions, empty passwords, extra UID 0, sudo NOPASSWD, password
  aging, firewall, auditd, NTP, SELinux/AppArmor, ASLR, IP forwarding, ICMP redirects, SYN
  cookies, world-writable /etc, telnet/rsh, core dumps; Windows: UAC, SMBv1, RDP NLA/off,
  guest and built-in admin, firewall profiles, Defender, BitLocker, AutoPlay, LLMNR, password
  policy, lockout, PowerShell 2.0, WDigest, LSA PPL; macOS: FileVault, firewall, stealth mode,
  Gatekeeper, SIP, screen-saver password, guest, remote login; all: automatic updates, reboot
  pending). Enabled per policy with profile (server/workstation), interval and per-rule
  selection; the agent evaluates them and reports a score. Device tab "Compliance" (findings,
  recommendations, re-check), fleet view by device and by rule on the Security page, device
  list column, filter and smart-group field `compliance_score`, dashboard tile, and the new
  check type **Compliance score** (minimum score, optional fail on any high-severity rule)
  for alerting and remediation.
- Security: **active response** – policies can react to incidents automatically: block the
  source IP for N minutes or permanently (Linux nftables with set timeouts, iptables fallback;
  Windows Firewall rule; macOS pf table `roster_block`), lock the local account (never
  root/Administrator) or run a library script with `ROSTER_TRIGGER`, `ROSTER_SOURCE_IP`,
  `ROSTER_USER`, `ROSTER_DEVICE` in the environment. Never-block list and cooldown in
  Settings → Security monitoring, loopback and the server address are always protected.
  Every reaction is audited and shown at the incident with its result; file-integrity alerts
  now also create a `fim_change` incident so they can trigger scripts. Security page tab
  "Blocks" (status, expiry, release), manual "Block IP" / "Lock account" buttons on
  incidents, active blocks in the device "Logins" tab. New agent commands `block_ip`,
  `unblock_ip`, `lock_user`, `unlock_user`, `list_blocks`.
- Policies: **Notifications** section – software-change alerts can be switched on/off per policy
  (device > site > company precedence), filtered by change type (installed/removed/updated) and
  by ignore patterns (e.g. `Microsoft Edge*`). The device setting is now three-way
  (*As policy / Notify / Don't notify*) and shows the effective value and its source.
- Checks: history chart per check on the device (value + status strip, 1 h–30 d),
  `check_samples` kept for 10 days.
- Dashboard: configurable charts (metrics, check status, field values) with hourly statistics
  history; device status and recent transitions as tiles; tile width and drag-and-drop.
- Device list: filter on custom fields (set/not set, type-aware comparison); selectable columns
  including custom fields, stored in the user account; export selected devices as CSV with a
  column picker.
- Taskbar app: restart button, SSH key for SFTP, light theme, settings; search also matches
  custom fields.
- Docs: bilingual website (EN/DE) with landing page and new screenshots on roster-rmm.dev.
- Changelog (this file) and automatic GitHub release notes.

### Changed
- API: `PUT /settings/general` now changes only the fields that are sent (timezone, EOL
  lead time, EOL alerts).
- API: `POST /bulk/install-updates` accepts `approved`, `security_only` and `apt_mode`;
  `POST /devices/{id}/install-updates` accepts `security_only`. Update items carry `version`,
  `current_version`, `source`, `security` and `kind`.
- Check alerts with auto-remediation are only sent when the remediation did not help.
- Device list: bulk action bar confirms inline instead of using a browser dialog.
- Web UI: `no-cache` for index.html and `immutable` for hashed assets.
- Dashboard charts fill the tile width and are centered.

### Removed
- Per-device checkbox "Do not notify on software changes" (replaced by the three-way setting;
  muted devices are migrated to *Don't notify*). API: `PUT /devices/{id}/mute-software`
  replaced by `PUT/GET /devices/{id}/software-alerts`.

## [0.16.2] - 2026-09-29

### Added
- Proxmox backups: retention "keep the last N" and cleanup of full storages.
- Taskbar app: detail panel with custom fields, crisp text rendering; available as a download
  in the settings.
- Device list: filter by failing check and handle the selection with a bulk action.
- Viewer and taskbar app: `--install` sets everything up in one step.

## [0.16.1] - 2026-09-22

### Fixed
- Backup check: a successful run counts even when the target device is asleep.

## [0.16.0] - 2026-09-18

### Added
- Central time zone for backup and agent schedules.
- Backup target storage per guest.

## [0.15.0] - 2026-09-18

### Added
- Backups section in policies (server-side scheduling, start condition, follow-up action on
  another device).
- Viewer downloads in the settings.

## [0.14.0] - 2026-09-13

### Added
- Taskbar app (tray + window with check/task status, terminal, viewer, SFTP).
- Proxmox guests via the agent on the PVE host (start/stop, backup status).
- Temperature sensors with history and `temperature` check.

[Unreleased]: https://github.com/boonkerz/roster/compare/v0.49.0...HEAD
[0.49.0]: https://github.com/boonkerz/roster/compare/v0.48.2...v0.49.0
[0.48.2]: https://github.com/boonkerz/roster/compare/v0.48.1...v0.48.2
[0.48.1]: https://github.com/boonkerz/roster/compare/v0.48.0...v0.48.1
[0.48.0]: https://github.com/boonkerz/roster/compare/v0.47.0...v0.48.0
[0.47.0]: https://github.com/boonkerz/roster/compare/v0.46.1...v0.47.0
[0.46.1]: https://github.com/boonkerz/roster/compare/v0.46.0...v0.46.1
[0.46.0]: https://github.com/boonkerz/roster/compare/v0.45.0...v0.46.0
[0.45.0]: https://github.com/boonkerz/roster/compare/v0.44.0...v0.45.0
[0.44.0]: https://github.com/boonkerz/roster/compare/v0.43.0...v0.44.0
[0.43.0]: https://github.com/boonkerz/roster/compare/v0.42.2...v0.43.0
[0.42.2]: https://github.com/boonkerz/roster/compare/v0.42.1...v0.42.2
[0.42.1]: https://github.com/boonkerz/roster/compare/v0.42.0...v0.42.1
[0.42.0]: https://github.com/boonkerz/roster/compare/v0.41.0...v0.42.0
[0.41.0]: https://github.com/boonkerz/roster/compare/v0.40.0...v0.41.0
[0.40.0]: https://github.com/boonkerz/roster/compare/v0.39.0...v0.40.0
[0.39.0]: https://github.com/boonkerz/roster/compare/v0.38.0...v0.39.0
[0.38.0]: https://github.com/boonkerz/roster/compare/v0.37.1...v0.38.0
[0.37.1]: https://github.com/boonkerz/roster/compare/v0.37.0...v0.37.1
[0.37.0]: https://github.com/boonkerz/roster/compare/v0.36.1...v0.37.0
[0.36.1]: https://github.com/boonkerz/roster/compare/v0.36.0...v0.36.1
[0.36.0]: https://github.com/boonkerz/roster/compare/v0.35.0...v0.36.0
[0.35.0]: https://github.com/boonkerz/roster/compare/v0.34.0...v0.35.0
[0.34.0]: https://github.com/boonkerz/roster/compare/v0.33.2...v0.34.0
[0.33.2]: https://github.com/boonkerz/roster/compare/v0.33.1...v0.33.2
[0.33.1]: https://github.com/boonkerz/roster/compare/v0.33.0...v0.33.1
[0.33.0]: https://github.com/boonkerz/roster/compare/v0.32.0...v0.33.0
[0.32.0]: https://github.com/boonkerz/roster/compare/v0.31.4...v0.32.0
[0.31.4]: https://github.com/boonkerz/roster/compare/v0.31.3...v0.31.4
[0.31.3]: https://github.com/boonkerz/roster/compare/v0.31.2...v0.31.3
[0.31.2]: https://github.com/boonkerz/roster/compare/v0.31.1...v0.31.2
[0.31.1]: https://github.com/boonkerz/roster/compare/v0.31.0...v0.31.1
[0.31.0]: https://github.com/boonkerz/roster/compare/v0.30.2...v0.31.0
[0.30.2]: https://github.com/boonkerz/roster/compare/v0.30.1...v0.30.2
[0.30.1]: https://github.com/boonkerz/roster/compare/v0.30.0...v0.30.1
[0.30.0]: https://github.com/boonkerz/roster/compare/v0.29.0...v0.30.0
[0.29.0]: https://github.com/boonkerz/roster/compare/v0.28.0...v0.29.0
[0.28.0]: https://github.com/boonkerz/roster/compare/v0.27.0...v0.28.0
[0.27.0]: https://github.com/boonkerz/roster/compare/v0.26.0...v0.27.0
[0.26.0]: https://github.com/boonkerz/roster/compare/v0.25.0...v0.26.0
[0.25.0]: https://github.com/boonkerz/roster/compare/v0.24.1...v0.25.0
[0.24.1]: https://github.com/boonkerz/roster/compare/v0.24.0...v0.24.1
[0.24.0]: https://github.com/boonkerz/roster/compare/v0.23.3...v0.24.0
[0.23.3]: https://github.com/boonkerz/roster/compare/v0.23.2...v0.23.3
[0.23.2]: https://github.com/boonkerz/roster/compare/v0.23.1...v0.23.2
[0.23.1]: https://github.com/boonkerz/roster/compare/v0.23.0...v0.23.1
[0.23.0]: https://github.com/boonkerz/roster/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/boonkerz/roster/compare/v0.21.6...v0.22.0
[0.21.6]: https://github.com/boonkerz/roster/compare/v0.21.5...v0.21.6
[0.21.5]: https://github.com/boonkerz/roster/compare/v0.21.4...v0.21.5
[0.21.4]: https://github.com/boonkerz/roster/compare/v0.21.3...v0.21.4
[0.21.3]: https://github.com/boonkerz/roster/compare/v0.21.2...v0.21.3
[0.21.2]: https://github.com/boonkerz/roster/compare/v0.21.1...v0.21.2
[0.21.1]: https://github.com/boonkerz/roster/compare/v0.21.0...v0.21.1
[0.21.0]: https://github.com/boonkerz/roster/compare/v0.20.2...v0.21.0
[0.20.2]: https://github.com/boonkerz/roster/compare/v0.20.1...v0.20.2
[0.20.1]: https://github.com/boonkerz/roster/compare/v0.20.0...v0.20.1
[0.20.0]: https://github.com/boonkerz/roster/compare/v0.19.1...v0.20.0
[0.19.1]: https://github.com/boonkerz/roster/compare/v0.19.0...v0.19.1
[0.19.0]: https://github.com/boonkerz/roster/compare/v0.18.19...v0.19.0
[0.18.19]: https://github.com/boonkerz/roster/compare/v0.18.18...v0.18.19
[0.18.18]: https://github.com/boonkerz/roster/compare/v0.18.17...v0.18.18
[0.18.17]: https://github.com/boonkerz/roster/compare/v0.18.16...v0.18.17
[0.18.16]: https://github.com/boonkerz/roster/compare/v0.18.15...v0.18.16
[0.18.15]: https://github.com/boonkerz/roster/compare/v0.18.14...v0.18.15
[0.18.14]: https://github.com/boonkerz/roster/compare/v0.18.13...v0.18.14
[0.18.13]: https://github.com/boonkerz/roster/compare/v0.18.12...v0.18.13
[0.18.12]: https://github.com/boonkerz/roster/compare/v0.18.11...v0.18.12
[0.18.11]: https://github.com/boonkerz/roster/compare/v0.18.10...v0.18.11
[0.18.10]: https://github.com/boonkerz/roster/compare/v0.18.9...v0.18.10
[0.18.9]: https://github.com/boonkerz/roster/compare/v0.18.8...v0.18.9
[0.18.8]: https://github.com/boonkerz/roster/compare/v0.18.7...v0.18.8
[0.18.7]: https://github.com/boonkerz/roster/compare/v0.18.6...v0.18.7
[0.18.6]: https://github.com/boonkerz/roster/compare/v0.18.5...v0.18.6
[0.18.5]: https://github.com/boonkerz/roster/compare/v0.18.4...v0.18.5
[0.18.4]: https://github.com/boonkerz/roster/compare/v0.18.3...v0.18.4
[0.18.3]: https://github.com/boonkerz/roster/compare/v0.18.2...v0.18.3
[0.18.2]: https://github.com/boonkerz/roster/compare/v0.18.1...v0.18.2
[0.18.1]: https://github.com/boonkerz/roster/compare/v0.18.0...v0.18.1
[0.18.0]: https://github.com/boonkerz/roster/compare/v0.17.3...v0.18.0
[0.17.3]: https://github.com/boonkerz/roster/compare/v0.17.2...v0.17.3
[0.17.2]: https://github.com/boonkerz/roster/compare/v0.17.1...v0.17.2
[0.17.1]: https://github.com/boonkerz/roster/compare/v0.17.0...v0.17.1
[0.17.0]: https://github.com/boonkerz/roster/compare/v0.16.2...v0.17.0
[0.16.2]: https://github.com/boonkerz/roster/compare/v0.16.1...v0.16.2
[0.16.1]: https://github.com/boonkerz/roster/compare/v0.16.0...v0.16.1
[0.16.0]: https://github.com/boonkerz/roster/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/boonkerz/roster/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/boonkerz/roster/releases/tag/v0.14.0
