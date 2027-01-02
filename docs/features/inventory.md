# Inventory

Every agent reports a full hardware/software inventory on each check-in — no manual
scanning required.

![Device detail](../screenshots/device-detail.png){ .shadow }

## What's collected

- **Hardware**: vendor, model, serial, CPU (model + cores), memory, disks.
- **Mainboard and firmware** (agent 0.49+, hourly): mainboard, BIOS version and date, boot mode
  (UEFI/Legacy), Secure Boot, whether the new Secure Boot certificate *UEFI CA 2023* is already
  installed (the 2011 certificates expire in 2026) and TPM with version.
- **Memory modules**: every installed module with slot, size, type (DDR4/DDR5 …), speed,
  manufacturer and part number, plus the number of slots. On Linux the agent reads the SMBIOS
  table itself – no dmidecode needed.
- **Drives** (*Storage* tab): type (SSD/HDD/NVMe), serial and SMART values – health,
  temperature, power-on hours, wear. Windows reads the storage reliability counters, Linux
  needs `smartctl` (package smartmontools). Per volume: file system, usage and encryption
  (BitLocker, LUKS including under LVM, FileVault).
- **Antivirus** (Windows): the active product – third-party products too, via Windows Security
  Center –, real-time protection and signature state, reported hourly; visible under
  *Security* without a live query.
- **Operating system**: name, version, logged-in users, uptime. The *History* tab shows the
  start history: when the device started, whether it was a restart or how long it was off.
- **Network**: interfaces with IP and MAC addresses, link speed and DNS servers; public IP.
- **Software**: installed applications with versions (on Windows including Store apps and
  per-user installs); printers. Programs can be
  uninstalled silently from the list ("Uninstall") or on many devices at once with the
  bulk action "Uninstall software" (Windows: msiexec, the registered silent uninstall
  command, Remove-AppxPackage for Store apps or winget; Linux: the package manager).
  Each program can carry a note for this device (✎), alongside the note for all devices from
  *Patches → Packages*; **⬇ CSV** exports the (filtered) list including notes.
- **Listening/open ports**: the agent reports listening sockets (attack surface), with an
  external-reachability check and a ports-whitelist check type.
- **Temperatures**: every sensor the system exposes (CPU package/cores, chipset, NVMe,
  GPU, board) with the chip's own warning and critical thresholds — shown on the device
  overview with a status per sensor. Several SSDs are named after their kernel device
  (`nvme0 Composite`, `nvme1 Composite`) as in Proxmox; AMD CPUs, which report no limits,
  use AMD's Tjmax of 95 °C (warning from 85 °C).
- **Fans**: speed (RPM), PWM duty and alarm flag of every fan on Linux (hwmon). Headers
  with nothing connected are left out; a fan that has spun before and stops is reported
  as *stopped*.
- **Proxmox VE**: on a PVE host, all VMs/containers with resources and backup state —
  see [Proxmox VE](proxmox.md).

## Live utilization & history

On demand, pull a live snapshot of CPU (per core), RAM, disk and network — and browse
stored **time series** with 24 h / 7 d / 30 d charts. Devices with sensors get a second
chart for the **hottest CPU temperature** (own °C axis, hover for value and time).

!!! note "Where temperatures come from"
    Linux reads `/sys/class/hwmon` (including the thresholds of each chip), FreeBSD
    `sysctl`, macOS the SMC and Windows the WMI thermal zones — which many Windows boards
    leave empty. Virtual machines normally have no sensors at all; the section then simply
    stays hidden.

    Fans and board temperatures on Linux need the driver for the board's monitoring chip
    (e.g. `nct6775`, `it87`) — CPU and NVMe sensors work out of the box, board chips often
    only after `modprobe nct6775` (or running `sensors-detect` once). Servers with a BMC
    frequently expose fans only via IPMI. Many mini PCs have no OS-readable fan at all —
    the embedded controller regulates it on its own; Roster then shows no fans.

![Live utilization](../screenshots/live-utilization.png){ .shadow }

## Cross-platform agents

Agents run as a service on **Windows, Linux and macOS** and **auto-update** from the
server. They use a pull model — only outbound connections, no inbound port on the client.

## Custom fields

Attach TRMM-style **custom fields** to a company, site or device, and populate them with
JSON collector tasks and Twig-like placeholders (e.g. `{{ agent.domains | first }}`).

![Custom fields on a device](../screenshots/fields.png){ .shadow }

## Lifecycle & warranty

Under **Inventory → Lifecycle & fields** each device can carry an asset tag, purchase date,
warranty end, supplier, order/invoice number and a contract note (roles with "operate
devices"). Asset tag and warranty also show in the hardware summary, as optional columns of
the device list and in the search.

**Warranty alert:** the server checks the warranty end daily and alerts through the alert
channels when it falls within the warning period (warning) and when it is reached
(critical) – once per state. Extending the warranty restarts the monitoring. Warning period
(default 30 days) and switch under **Settings → Notifications → Warranty**. The dashboard
shows a "Warranty" tile with the affected devices as soon as there are any.

**CSV import:** under **Settings → Device management → Import lifecycle** you can upload a
CSV, e.g. from your ERP or the vendor's warranty export. Devices are matched by serial number,
otherwise hostname; German and English column names are recognised (`Serial`, `Asset Tag`,
`Purchase Date`, `Warranty End`, `Supplier`, `Order Number`, `Notes` …), separators comma,
semicolon or tab, and dates as `2026-12-31`, `31.12.2026` or `12/31/2026`. A preview shows
what would change first; empty cells change nothing.

```csv
serial,asset tag,purchase date,warranty end,supplier
5CG1234XYZ,INV-0816,2023-01-10,2026-12-31,Bechtle
```

## To-dos on devices

If something still needs doing on a device, note it at the top of the device overview under
**To-dos** with **+ To-do**: a note (multi-line, Ctrl+Enter saves) and an optional due date.
The list is shared by everyone with access to the device and shows who created an entry and
who ticked it off; done entries can be shown and reopened. The *Summary* tab shows the number
of open entries, the device list has a **To-dos** column, and on the [dashboard](dashboard.md)
the **To-dos** tile (via *+ Chart*) collects all open entries – overdue in red. Roles that may
operate devices can add and tick entries; read-only roles see the list.

The **To-dos** page in the sidebar (under *Tools*) shows all to-dos across all devices: open,
done or all, filterable by client, site and text, with the due date and client › site for each
entry. Clicking the device name jumps to the device; ticking, editing and deleting work right in
the list.

![Open to-dos on the dashboard](../screenshots/dashboard-todos.png){ .shadow }

## Choosing the list columns

The **Columns** button above the device list opens a picker: tick or untick the built-in
columns (company, site, policies, to-dos, vendor, model, serial, public IP, MAC, … on top of the defaults)
and add **one column per custom field** — a field that a check fills with, say, a Docker
image version shows up right in the list and refreshes with it. Link fields render as
links, lists are joined with commas, checkboxes as yes/no.

![Device list with custom columns and the filter builder](../screenshots/devices-filter.png){ .shadow }

The **filter builder** (Filter button) knows the same custom fields: pick one as the
condition's field and compare it like any built-in column — *contains*, *=*, *≠* for text and
lists, *>*/*<* for numbers, yes/no for checkboxes, the defined options for selections. Two
extra operators, **set** and **not set**, catch devices where a collector task has (not yet)
written the field. So *docker_version ≠ 1.27.2* lists every host still running an old
image, and you can save that filter like any other.

The column choice, your **saved filters** and the CSV export's column selection are stored
in your **user account** on the server, not in the browser, so they follow you when you
sign in somewhere else. Values that older versions kept in the browser are migrated the
first time you open the list.
