import { Fragment, useEffect, useMemo, useState } from "react";
import { FSMO_LABELS } from "../dcInfo";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import { api } from "../api";
import type { DeviceBoot, VersionInfo, Device, Group, ClientTree, Script, CheckEvent, CheckResult, TaskResult, SoftwareEvent, DeviceSoftwareAlerts, DeviceOfflineAlerts, PatchEvent, DeployPackage, SoftwareNote } from "../types";
import { PatchHistoryTable } from "./PatchHistoryTable";
import { DeviceFim } from "./DeviceFim";
import { DeviceAuth, DeviceIncidents } from "./DeviceAuth";
import { DeviceCompliance } from "./Compliance";
import { StatusBadge, UpdatesBadge, HealthBadge, TaskHealthBadge, CheckStatusBadge, SeverityBadge, AutoUpdatesBadge, KernelBadge, EolBadge, WarrantyBadge, relTime } from "./StatusBadge";
import { DeviceTerminal } from "./DeviceTerminal";
import { DeviceRemote } from "./DeviceRemote";
import { CustomFieldsEditor, CustomFieldsSummary } from "./CustomFieldsEditor";
import { LifecycleEditor } from "./LifecycleEditor";
import { DeviceTodos } from "./DeviceTodos";
import { PackageFromSoftware } from "./PackageFromSoftware";
import { TreeSizePanel } from "./TreeSizePanel";
import { ServicesProcesses } from "./ServicesProcesses";
import { FileBrowser } from "./FileBrowser";
import { SecurityPanel } from "./SecurityPanel";
import { DrivesCard, FirmwareCard, MemoryCard } from "./HardwareDetails";
import { EventLog } from "./EventLog";
import { DockerPanel } from "./DockerPanel";
import { ProxmoxPanel, backupProblem } from "./ProxmoxPanel";
import { BackupRuns } from "./BackupRuns";
import { CopyText } from "./CopyText";
import { LiveMetrics } from "./LiveMetrics";
import { MetricsHistory } from "./MetricsHistory";
import { CheckHistoryDialog } from "./CheckHistory";
import { tempStatus } from "../temperature";
import { fanProblem } from "../types";
import { Vulnerabilities } from "./Vulnerabilities";
import { UnmanagedDevicePanel } from "./UnmanagedDevicePanel";
import { useAuth } from "../auth";
import { useI18n } from "../i18n";
import { DeviceAppUpdates } from "./AppUpdates";
import { ask, askText, notify } from "../dialogs";
import { csvCell, downloadText } from "../export";

type Tab = "summary" | "live" | "checks" | "tasks" | "backups" | "history" | "storage" | "system" | "security" | "vulns" | "fim" | "incidents" | "authlog" | "compliance" | "events" | "files" | "software" | "updates" | "network" | "docker" | "proxmox" | "run" | "terminal" | "remote" | "fields";

// fmtSize formatiert Bytes als TB/GB/MB.
function fmtSize(n: number): string {
  if (!n) return "—";
  const tb = n / 1024 ** 4, gb = n / 1024 ** 3, mb = n / 1024 ** 2;
  if (tb >= 1) return `${tb.toFixed(1)} TB`;
  if (gb >= 1) return `${gb.toFixed(0)} GB`;
  return `${mb.toFixed(0)} MB`;
}

// DevicePanel zeigt die Details eines Geräts mit Tabs – einsetzbar im unteren Panel
// der Geräteliste und als eigene Seite.
export function DevicePanel({ id, focusTab, focusKey }: { id: string; focusTab?: string; focusKey?: number }) {
  const qc = useQueryClient();
  const nav = useNavigate();
  const { user, hasPerm } = useAuth();
  const canPackages = hasPerm("page.settings");
  const [pkgFrom, setPkgFrom] = useState<{ name: string; version?: string } | null>(null);
  const { t } = useI18n();
  const isAdmin = user?.role === "admin";
  const canOperate = user?.role === "admin" || user?.role === "technician";
  const [tab, setTab] = useState<Tab>("summary");
  const { data: deployPkgs } = useQuery({
    queryKey: ["software-packages"], queryFn: () => api.get<DeployPackage[]>("/software-packages"),
    enabled: canPackages && tab === "software", staleTime: 60000,
  });
  const pkgFor = useMemo(() => packageMatcher(deployPkgs ?? []), [deployPkgs]);
  // Direktsprung in einen Tab (z.B. Klick auf Checks/Tasks in der Geräteliste).
  useEffect(() => {
    if (focusTab) setTab(focusTab as Tab);
  }, [focusKey]); // eslint-disable-line react-hooks/exhaustive-deps
  const [swFilter, setSwFilter] = useState("");
  const [runScriptId, setRunScriptId] = useState("");
  const [openCmd, setOpenCmd] = useState<string | null>(null);
  const [histCheck, setHistCheck] = useState<CheckResult | null>(null);
  const [aptMode, setAptMode] = useState<"full" | "safe">("full");
  const [phased, setPhased] = useState(false);
  const [notes, setNotes] = useState<string | null>(null); // null = noch nicht bearbeitet

  const { data: device } = useQuery({
    queryKey: ["device", id], queryFn: () => api.get<Device>(`/devices/${id}`),
    // Während eine Installation läuft, öfter nachsehen, damit Status und Ergebnis zeitnah erscheinen.
    refetchInterval: (q) => (runningInstalls(q.state.data).length > 0 ? 5000 : 15000),
  });
  const { data: groups } = useQuery({ queryKey: ["groups"], queryFn: () => api.get<Group[]>("/groups") });
  const { data: tree } = useQuery({ queryKey: ["clients"], queryFn: () => api.get<ClientTree>("/clients") });
  const { data: scripts } = useQuery({ queryKey: ["scripts"], queryFn: () => api.get<Script[]>("/scripts"), enabled: canOperate });
  const { data: events } = useQuery({
    queryKey: ["device-events", id],
    queryFn: () => api.get<CheckEvent[]>(`/devices/${id}/events`),
    enabled: tab === "history",
    refetchInterval: 15000,
  });
  const { data: taskRuns } = useQuery({
    queryKey: ["device-task-runs", id],
    queryFn: () => api.get<TaskResult[]>(`/devices/${id}/task-runs`),
    enabled: tab === "history",
    refetchInterval: 15000,
  });
  const { data: patchHistory } = useQuery({
    queryKey: ["device-patch-history", id],
    queryFn: () => api.get<PatchEvent[]>(`/devices/${id}/patch-history?days=90&limit=300`),
    enabled: tab === "updates",
    refetchInterval: 60000,
  });
  const { data: boots } = useQuery({
    queryKey: ["device-boots", id],
    queryFn: () => api.get<DeviceBoot[]>(`/devices/${id}/boots`),
    enabled: tab === "history",
    refetchInterval: 60000,
  });
  const { data: swEvents } = useQuery({
    queryKey: ["device-sw-events", id],
    queryFn: () => api.get<SoftwareEvent[]>(`/devices/${id}/software-events`),
    enabled: tab === "history",
    refetchInterval: 15000,
  });

  const invalidate = () => qc.invalidateQueries({ queryKey: ["device", id] });
  const runScript = useMutation({ mutationFn: () => api.post(`/devices/${id}/run`, { script_id: runScriptId }), onSuccess: invalidate });
  const scanUpdates = useMutation({ mutationFn: () => api.post(`/devices/${id}/scan-updates`), onSuccess: invalidate });
  const installUpdates = useMutation({ mutationFn: (v: { approved: boolean; security_only?: boolean; apt_mode?: string; phased?: boolean }) => api.post(`/devices/${id}/install-updates`, { ...v, phased }), onSuccess: invalidate });
  const approvePatch = useMutation({ mutationFn: (v: { name: string; approved: boolean }) => api.put(`/devices/${id}/patches/approve`, v), onSuccess: invalidate });
  const reboot = useMutation({ mutationFn: () => api.post(`/devices/${id}/reboot`), onSuccess: invalidate });
  const updateAgent = useMutation({ mutationFn: () => api.post(`/devices/${id}/update-agent`), onSuccess: invalidate });
  const uninstallSw = useMutation({
    mutationFn: (v: { name: string; version?: string }) => api.post(`/devices/${id}/uninstall-software`, v),
    onSuccess: () => { invalidate(); void notify(t("Deinstallation eingereiht. Das Ergebnis steht unter „Ausführen“; die Softwareliste aktualisiert sich nach dem nächsten Check-in.")); },
  });
  const { data: swNotes } = useQuery({
    queryKey: ["device-software-notes", id], queryFn: () => api.get<SoftwareNote[]>(`/devices/${id}/software-notes`),
    enabled: tab === "software", staleTime: 30000,
  });
  // Notizen je Programm: für alle Geräte (fleet) und nur für dieses Gerät (dev).
  const swNote = useMemo(() => {
    const fleet = new Map<string, SoftwareNote>(), dev = new Map<string, SoftwareNote>();
    for (const n of swNotes ?? []) (n.device_id ? dev : fleet).set(n.name, n);
    return { fleet, dev };
  }, [swNotes]);
  const swRows = useMemo(() => {
    const f = swFilter.toLowerCase();
    return (device?.software ?? []).filter((s) => s.name.toLowerCase().includes(f)
      || (swNote.dev.get(s.name)?.note ?? "").toLowerCase().includes(f)
      || (swNote.fleet.get(s.name)?.note ?? "").toLowerCase().includes(f));
  }, [device?.software, swFilter, swNote]);
  const setSwNote = useMutation({
    mutationFn: (v: { name: string; note: string }) => api.put(`/devices/${id}/software-notes`, v),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["device-software-notes", id] }),
    onError: (e: Error) => void notify(e.message),
  });
  const { data: serverVer } = useQuery({
    queryKey: ["version"], queryFn: () => api.get<VersionInfo>("/version"), staleTime: 60 * 60 * 1000,
  });
  const retryCmd = useMutation({ mutationFn: (cmdId: string) => api.post(`/commands/${cmdId}/retry`), onSuccess: invalidate });
  // Nach dem Anstoßen läuft der Check/Task erst beim (sofort geweckten) Checkin –
  // deshalb verzögert nachladen, damit das frische Ergebnis erscheint.
  const invalidateSoon = () => { invalidate(); setTimeout(invalidate, 4000); };
  const runCheck = useMutation({ mutationFn: (checkID: string) => api.post(`/devices/${id}/checks/${checkID}/run`), onSuccess: invalidateSoon });
  const runTask = useMutation({ mutationFn: (taskID: string) => api.post(`/devices/${id}/tasks/${taskID}/run`), onSuccess: invalidateSoon });
  const externalScan = useMutation({
    mutationFn: () => api.post<{ reachable: number; tested: number; public_ip: string }>(`/devices/${id}/external-scan`),
    onSuccess: invalidate,
    onError: (e) => notify((e as Error).message),
  });
  const saveNotes = useMutation({
    mutationFn: (v: string) => api.put(`/devices/${id}/notes`, { notes: v }),
    onSuccess: () => { setNotes(null); invalidate(); },
  });
  const { data: swAlerts } = useQuery({
    queryKey: ["device-software-alerts", id],
    queryFn: () => api.get<DeviceSoftwareAlerts>(`/devices/${id}/software-alerts`),
    enabled: tab === "summary",
  });
  const setSoftwareAlerts = useMutation({
    mutationFn: (mode: string) => api.put(`/devices/${id}/software-alerts`, { mode }),
    onSuccess: () => { invalidate(); qc.invalidateQueries({ queryKey: ["device-software-alerts", id] }); },
  });
  const { data: offAlerts } = useQuery({
    queryKey: ["device-offline-alerts", id],
    queryFn: () => api.get<DeviceOfflineAlerts>(`/devices/${id}/offline-alerts`),
    enabled: tab === "summary",
  });
  const setOfflineAlerts = useMutation({
    mutationFn: (mode: string) => api.put(`/devices/${id}/offline-alerts`, { mode }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["device-offline-alerts", id] }),
  });
  const wake = useMutation({
    mutationFn: () => api.post<{ mac: string; via: string[] }>(`/devices/${id}/wake`),
    onSuccess: (d) => notify(t("Aufweck-Signal (Wake-on-LAN) an {mac} gesendet.", { mac: d.mac }) + " (" + (d.via || []).join(", ") + ")"),
    onError: (e) => notify((e as Error).message),
  });
  const setGroups = useMutation({ mutationFn: (g: string[]) => api.put(`/devices/${id}/groups`, { group_ids: g }), onSuccess: invalidate });
  const setSite = useMutation({
    mutationFn: (siteID: string | null) => api.put(`/devices/${id}/site`, { site_id: siteID }),
    onSuccess: () => { invalidate(); qc.invalidateQueries({ queryKey: ["clients"] }); qc.invalidateQueries({ queryKey: ["devices"] }); },
  });
  const revoke = useMutation({ mutationFn: () => api.post(`/devices/${id}/revoke`), onSuccess: invalidate });
  const remove = useMutation({
    mutationFn: () => api.del(`/devices/${id}`),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ["devices"] }); nav("/devices"); },
  });

  if (!device) return <div className="muted" style={{ padding: 20 }}>{t("Lädt…")}</div>;
  const installs = runningInstalls(device);
  // Geräte ohne Agent (z. B. aus dem Netzwerk-Scan) bekommen ein eigenes Panel.
  if (device.managed === false) return <UnmanagedDevicePanel device={device} />;

  const memberIDs = new Set((device.groups ?? []).map((g) => g.id));
  const toggleGroup = (gid: string) => {
    const next = new Set(memberIDs);
    next.has(gid) ? next.delete(gid) : next.add(gid);
    setGroups.mutate([...next]);
  };

  // Tabs in Gruppen; jeder Tab mit Icon. run/terminal/files nur für Bediener.
  const TAB_META: Record<Tab, { label: string; icon: string }> = {
    summary: { label: "Übersicht", icon: "🖥" },
    live: { label: "Auslastung", icon: "📈" },
    checks: { label: "Checks", icon: "✓" },
    tasks: { label: "Tasks", icon: "🗓" },
    history: { label: "Verlauf", icon: "🕑" },
    storage: { label: "Speicher", icon: "💾" },
    system: { label: "Dienste/Prozesse", icon: "⚙" },
    security: { label: "Sicherheit", icon: "🛡" },
    vulns: { label: "Schwachstellen", icon: "🐞" },
    fim: { label: "Datei-Integrität", icon: "🗂" },
    incidents: { label: "Vorfälle", icon: "🚨" },
    authlog: { label: "Anmeldungen", icon: "🔑" },
    compliance: { label: "Compliance", icon: "📋" },
    events: { label: "Ereignisse", icon: "📃" },
    software: { label: "Software", icon: "📦" },
    updates: { label: "Patches", icon: "⬇" },
    network: { label: "Netzwerk", icon: "🌐" },
    docker: { label: "Docker", icon: "🐳" },
    proxmox: { label: "Proxmox", icon: "🗄" },
    backups: { label: "Backups", icon: "💾" },
    fields: { label: "Lebenszyklus & Felder", icon: "🏷" },
    files: { label: "Dateien", icon: "📁" },
    run: { label: "Ausführen", icon: "▶" },
    terminal: { label: "Terminal", icon: "❯_" },
    remote: { label: "Fernsteuern", icon: "🖱" },
  };
  // Docker-Tab nur zeigen, wenn das Gerät Docker meldet (sonst leerer Tab überall).
  const hasDocker = (device.docker_containers ?? []).length > 0 || (device.docker_images ?? []).length > 0;
  // Proxmox-Tab nur für Geräte, deren Agent auf einem PVE-Host läuft.
  const hasProxmox = !!device.proxmox_version;
  const pveGuests = (device.proxmox_guests ?? []).filter((g) => !g.template);
  const pveBad = pveGuests.filter((g) => backupProblem(g)).length;
  const tabGroups: { name: string; icon: string; tabs: Tab[] }[] = [
    { name: "Übersicht", icon: "🖥", tabs: ["summary", "live"] },
    { name: "Zustand", icon: "✓", tabs: ["checks", "tasks", "backups", "history"] },
    { name: "Inventar", icon: "📦", tabs: ["software", "updates", "storage", "network", ...(hasDocker ? ["docker" as Tab] : []), ...(hasProxmox ? ["proxmox" as Tab] : []), "fields"] },
    { name: "System", icon: "⚙", tabs: ["system", "events"] },
    { name: "Sicherheit", icon: "🛡", tabs: ["incidents", "authlog", "fim", "compliance", "vulns", "security"] },
  ];
  if (canOperate) tabGroups.push({ name: "Zugriff", icon: "❯_", tabs: ["files", "run", "terminal", "remote"] });

  const activeGroup = tabGroups.find((g) => g.tabs.includes(tab)) ?? tabGroups[0];
  const tabBadge = (k: Tab) => (
    <>
      {k === "checks" && (device.checks_total ?? 0) > 0 && <span className="tab-badge"><HealthBadge total={device.checks_total} failing={device.checks_failing} /></span>}
      {k === "tasks" && (device.tasks_total ?? 0) > 0 && <span className="tab-badge"><TaskHealthBadge total={device.tasks_total} failing={device.tasks_failing} /></span>}
      {k === "updates" && <span className="tab-badge"><UpdatesBadge count={device.updates_count} security={device.security_updates_count} /></span>}
      {k === "summary" && (device.todos_open ?? 0) > 0 && <span className="tab-count" title={t("Offene To-dos")}>{device.todos_open}</span>}
      {k === "software" && <span className="tab-count">{(device.software ?? []).length}</span>}
      {k === "fim" && (device.fim_open ?? 0) > 0 && <span className="tab-count tab-count-bad">{device.fim_open}</span>}
      {k === "incidents" && (device.incidents_open ?? 0) > 0 && <span className="tab-count tab-count-bad">{device.incidents_open}</span>}
      {k === "compliance" && device.compliance_score !== undefined && device.compliance_score !== null && <span className={`tab-count ${device.compliance_score < 80 ? "tab-count-bad" : ""}`}>{device.compliance_score}%</span>}
      {k === "vulns" && (device.vuln_count ?? 0) > 0 && <span className="tab-count tab-count-bad">{device.vuln_count}</span>}
      {k === "docker" && <span className={(device.docker_images ?? []).some((im) => im.update === "available") ? "tab-count tab-count-warn" : "tab-count"}
        title={(device.docker_images ?? []).some((im) => im.update === "available") ? t("{n} Image(s) mit Update", { n: (device.docker_images ?? []).filter((im) => im.update === "available").length }) : undefined}>{(device.docker_containers ?? []).length}</span>}
      {k === "proxmox" && (
        <span className={pveBad > 0 ? "tab-count tab-count-bad" : "tab-count"}
          title={pveBad > 0 ? t("{n} ohne aktuelles Backup", { n: pveBad }) : undefined}>{pveGuests.length}</span>
      )}
    </>
  );
  // Fehler-/Warn-Indikator an der Gruppe „Zustand" / „Inventar".
  const groupAlert = (g: { tabs: Tab[] }) =>
    (g.tabs.includes("fim") && (device.fim_open ?? 0) > 0) ||
    (g.tabs.includes("incidents") && (device.incidents_open ?? 0) > 0) ||
    (g.tabs.includes("checks") && (device.checks_failing ?? 0) > 0) ||
    (g.tabs.includes("tasks") && (device.tasks_failing ?? 0) > 0) ||
    (g.tabs.includes("updates") && (device.updates_count ?? 0) > 0);

  return (
    <div className="device-panel">
      <div className="panel-head">
        <div className="panel-title">
          <strong>{device.hostname || "(unbenannt)"}</strong>
          <StatusBadge status={device.status} />
          {installs.length > 0 && (
            <button type="button" className="badge badge-warn" style={{ border: 0, cursor: "pointer" }} onClick={() => setTab("updates")}
              title={installs.map((c) => `${c.label}: ${c.status === "sent" ? t("läuft") : t("wartet")}`).join("\n")}>
              ⏳ {installs.some((c) => c.status === "sent") ? t("Installation läuft") : t("Installation eingereiht")}{installs.length > 1 ? ` (${installs.length})` : ""}
            </button>
          )}
          {device.reboot_pending === "yes" && (
            <span className="badge badge-warn" title={t("Das Gerät meldet einen ausstehenden Neustart, z. B. nach Updates.")}>⟳ {t("Neustart ausstehend")}</span>
          )}
          {(device.agent_disabled?.length ?? 0) > 0 && (
            <span className="badge badge-unknown"
              title={t("Lokal in der agent.yaml gesperrt: {list}", { list: device.agent_disabled!.map((k) => permLabel(t, k)).join(", ") })}>
              🔒 {t("Funktionen lokal gesperrt ({n})", { n: device.agent_disabled!.length })}
            </span>
          )}
          {device.agent_update_error && (
            <span className="badge badge-offline" title={device.agent_update_error}>⚠ {t("Agent-Update fehlgeschlagen")}</span>
          )}
          <span className="muted">{device.os} {device.os_version} · Agent {device.agent_version || "—"}</span>
          {device.logged_in_users && device.logged_in_users.length > 0 && (
            <span className="muted">· {device.logged_in_users.join(", ")}</span>
          )}
          <span className="muted">· {t("zuletzt")} {relTime(device.last_seen)}</span>
        </div>
        <div className="actions">
          <button className="btn ghost sm" onClick={invalidate} title={t("Aktualisieren")}>↻</button>
          {canOperate && device.status !== "online" && (
            <button className="btn ghost sm" disabled={wake.isPending}
              onClick={() => wake.mutate()} title={t("Wake-on-LAN: Server-Broadcast + (falls vorhanden) Nachbar-Agent im Standort")}>
              {t("Aufwecken")}
            </button>
          )}
          {canOperate && (
            <button className="btn ghost sm" disabled={reboot.isPending}
              onClick={async () => await ask(t("„{host}\" jetzt neu starten?", { host: device.hostname })) && reboot.mutate()}>
              {t("Neustart")}
            </button>
          )}
          {canOperate && device.agent_version && serverVer?.version && serverVer.version !== "dev"
            && device.agent_version !== serverVer.version && (
            <button className="btn ghost sm" disabled={updateAgent.isPending}
              title={device.agent_update_error || t("Agent {from} jetzt auf {to} aktualisieren", { from: device.agent_version, to: serverVer.version })}
              onClick={async () => await ask(t("Agent auf „{host}\" jetzt auf {to} aktualisieren? Der Agent startet dabei neu.", { host: device.hostname, to: serverVer.version })) && updateAgent.mutate()}>
              {t("Agent aktualisieren")}
            </button>
          )}
          {isAdmin && !device.revoked && <button className="btn ghost sm" onClick={() => revoke.mutate()}>{t("Token widerrufen")}</button>}
          {isAdmin && <button className="btn danger sm" onClick={async () => await ask(t("Gerät wirklich löschen?")) && remove.mutate()}>{t("Löschen")}</button>}
        </div>
      </div>

      <div className="tab-groups">
        {tabGroups.map((g) => (
          <button key={g.name}
            className={`tab-group ${activeGroup.name === g.name ? "tab-group-on" : ""}`}
            onClick={() => { if (!g.tabs.includes(tab)) setTab(g.tabs[0]); }}>
            <span className="tab-icon">{g.icon}</span> {t(g.name)}
            {groupAlert(g) && activeGroup.name !== g.name && <span className="tab-group-dot" />}
          </button>
        ))}
      </div>
      <div className="tabs">
        {activeGroup.tabs.map((k) => (
          <button key={k} className={`tab ${tab === k ? "tab-on" : ""}`} onClick={() => setTab(k)}>
            <span className="tab-icon">{TAB_META[k].icon}</span> {t(TAB_META[k].label)}
            {tabBadge(k)}
          </button>
        ))}
      </div>

      <div className="panel-body">
        {tab === "summary" && (<>
          <DeviceTodos deviceId={device.id} canOperate={canOperate} />
          <div className="grid-2">
            <section className="card">
              <h2>{t("Hardware")}</h2>
              <dl className="kv">
                <dt>{t("Hersteller")}</dt><dd>{device.vendor || "—"}</dd>
                <dt>{t("Modell")}</dt><dd>{device.model || "—"}</dd>
                <dt>{t("Seriennummer")}</dt><dd className="mono">{device.serial || "—"}</dd>
                {device.asset_tag && <><dt>{t("Inventarnummer")}</dt><dd className="mono">{device.asset_tag}</dd></>}
                {device.warranty_status && <><dt>{t("Garantie")}</dt><dd><WarrantyBadge status={device.warranty_status} date={device.warranty_end} /></dd></>}
                <dt>{t("Betriebssystem")}</dt>
                <dd>
                  {device.os} {device.os_version}{device.os_edition ? ` ${device.os_edition}` : ""}
                  {(device.os_build || device.os_codename) && <span className="muted small"> · {device.os_build || device.os_codename}</span>}
                </dd>
                {device.domain_controller && (<><dt>{t("Active Directory")}</dt><dd>
                  <span className="badge badge-online">{t(device.domain_controller.read_only ? "Schreibgeschützter DC" : "Domänencontroller")}{device.domain_controller.kind === "samba" ? " (Samba)" : ""}</span>
                  {device.domain_controller.domain && <> {device.domain_controller.domain}</>}
                  {device.domain_controller.site && <span className="muted small"> · {t("Standort")} {device.domain_controller.site}</span>}
                  {device.domain_controller.global_catalog && <span className="muted small"> · {t("Globaler Katalog")}</span>}
                  {(device.domain_controller.roles?.length ?? 0) > 0 && <div className="small">{t("FSMO-Rollen")}: {device.domain_controller.roles!.map((r) => t(FSMO_LABELS[r] ?? r)).join(", ")}</div>}
                  {device.domain_controller.error && <div className="muted small" title={device.domain_controller.error}>{t("Details nicht lesbar")}: {device.domain_controller.error}</div>}
                </dd></>)}
                {device.eol_status && (<><dt>{t("Support-Ende")}</dt><dd><EolBadge status={device.eol_status} date={device.eol_date} /></dd></>)}
                {device.kernel_running && (<><dt>{t("Kernel")}</dt><dd><KernelBadge running={device.kernel_running} installed={device.kernel_installed} />{device.kernel_installed && device.kernel_installed !== device.kernel_running && <span className="muted small"> · {t("installiert")}: {device.kernel_installed}</span>}</dd></>)}
                <dt>CPU</dt>
                <dd>
                  {(device.cpu_sockets ?? 0) > 1 ? `${device.cpu_sockets}× ` : ""}{device.cpu_model || "—"}
                  {device.cpu_cores ? ` (${device.cpu_cores}C/${device.cpu_threads || device.cpu_cores}T)` : ""}
                </dd>
                <dt>{t("Arbeitsspeicher")}</dt><dd>{fmtSize(device.memory_bytes)}{device.hardware?.memory_slots ? <span className="muted small"> · {t("{used} von {slots} Steckplätzen belegt", { used: device.hardware.memory_modules?.length ?? 0, slots: device.hardware.memory_slots })}</span> : ""}</dd>
                {(device.gpus ?? []).length > 0 && (<><dt>{t("Grafik")}</dt><dd>{device.gpus!.join(", ")}</dd></>)}
                {(device.physical_disks ?? []).length > 0 && (
                  <>
                    <dt>{t("Festplatten")}</dt>
                    <dd>{device.physical_disks!.map((d, i) => <div key={i}>{d.model} ({fmtSize(d.size_bytes)}{d.media_type ? ` · ${d.media_type}` : ""}){d.health && d.health !== "OK" && <span className={`badge ${d.health === "Fehler" ? "badge-offline" : "badge-warn"}`} style={{ marginLeft: 6 }}>{d.health}</span>}</div>)}</dd>
                  </>
                )}
                <dt>{t("Öffentliche IP")}</dt><dd className="mono">{device.public_ip || "—"}</dd>
                <dt>{t("Agent-Version")}</dt><dd className="mono">{device.agent_version || "—"}</dd>
                <dt>{t("Erstmals gesehen")}</dt><dd>{new Date(device.first_seen).toLocaleString()}</dd>
              </dl>
            </section>
            <section className="card">
              <h2>{t("Standort")}</h2>
              <select style={{ width: "100%" }} value={device.site_id ?? ""} disabled={!isAdmin} onChange={(e) => setSite.mutate(e.target.value || null)}>
                <option value="">{t("— nicht zugeordnet —")}</option>
                {(tree?.clients ?? []).map((c) => (
                  <optgroup key={c.id} label={c.name}>
                    {(c.sites ?? []).map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
                  </optgroup>
                ))}
              </select>
              <h2 style={{ marginTop: 18 }}>{t("Tags")}</h2>
              {(groups ?? []).length === 0 && <p className="muted">{t("Noch keine Tags angelegt (unter „Tags“).")}</p>}
              <div className="chips">
                {(groups ?? []).map((g) => (
                  <label key={g.id} className={`chip ${memberIDs.has(g.id) ? "chip-on" : ""}`}>
                    <input type="checkbox" checked={memberIDs.has(g.id)} onChange={() => toggleGroup(g.id)} /> {g.name}
                  </label>
                ))}
              </div>
              <h2 style={{ marginTop: 18 }}>{t("Richtlinien")}</h2>
              {(device.policies ?? []).length === 0
                ? <p className="muted">{t("Keine Richtlinie zugewiesen.")}</p>
                : <div className="chips">
                    {device.policies!.map((p) => {
                      const via = p.via === "device" ? t("direkt") : p.via === "site" ? t("über Standort {name}", { name: device.site_name ?? "" }) : t("über Kunde {name}", { name: device.client_name ?? "" });
                      return hasPerm("page.policies")
                        ? <Link key={p.id} to={`/policies?id=${p.id}`} className="chip" title={via}>{p.name} <span className="muted small">· {via}</span></Link>
                        : <span key={p.id} className="chip" title={via}>{p.name} <span className="muted small">· {via}</span></span>;
                    })}
                  </div>}
              {(device.printers ?? []).length > 0 && (
                <>
                  <h2 style={{ marginTop: 18 }}>{t("Drucker")}</h2>
                  {device.printers!.map((p, i) => <div key={i} className="muted">{p.name}{p.default ? " (Standard)" : ""}</div>)}
                </>
              )}
              <h2 style={{ marginTop: 18 }}>{t("Notizen")}</h2>
              <textarea
                className="notes-input"
                placeholder={canOperate ? t("Freitext-Doku zu diesem Gerät…") : t("Keine Notizen.")}
                value={notes ?? device.notes ?? ""}
                readOnly={!canOperate}
                onChange={(e) => setNotes(e.target.value)}
              />
              {canOperate && notes !== null && notes !== (device.notes ?? "") && (
                <div className="inline-form" style={{ marginTop: 6 }}>
                  <button className="btn primary sm" disabled={saveNotes.isPending} onClick={() => saveNotes.mutate(notes)}>{t("Speichern")}</button>
                  <button className="btn ghost sm" onClick={() => setNotes(null)}>{t("Verwerfen")}</button>
                </div>
              )}

              <h2 style={{ marginTop: 18 }}>{t("Benachrichtigungen")}</h2>
              <p className="muted small" title={t("Überschreibt die Richtlinie bzw. die globale Einstellung nur für dieses Gerät (z. B. bei „flappenden“ Versionen).")}>
                {t("Software-Änderungen")}:{" "}
                <select value={device.software_alerts ?? ""} disabled={!canOperate || setSoftwareAlerts.isPending}
                  onChange={(e) => setSoftwareAlerts.mutate(e.target.value)}>
                  <option value="">
                    {t("Wie Richtlinie")}
                    {swAlerts && ` (${swAlerts.inherited ? t("wirksam: melden") : t("wirksam: nicht melden")} – ${
                      swAlerts.policy_name ? t("Richtlinie {name}", { name: swAlerts.policy_name }) : t("globale Einstellung")})`}
                  </option>
                  <option value="on">{t("Melden")}</option>
                  <option value="off">{t("Nicht melden")}</option>
                </select>
                {swAlerts && swAlerts.enabled && (swAlerts.kinds.length > 0 || swAlerts.ignore.length > 0) && (
                  <>
                    <br />
                    {t("Filter aus Richtlinie {name}", { name: swAlerts.policy_name ?? "" })}: {" "}
                    {(swAlerts.kinds.length > 0 ? swAlerts.kinds : ["added", "removed", "updated"]).map((k) => t({ added: "installiert", removed: "entfernt", updated: "aktualisiert" }[k] ?? k)).join(", ")}
                    {swAlerts.ignore.length > 0 && `; ${t("ignoriert")}: ${swAlerts.ignore.join(", ")}`}
                  </>
                )}
              </p>
              <p className="muted small" title={t("Meldung, wenn das Gerät offline geht bzw. wieder online ist – z. B. „Nicht melden“ für Notebooks.")}>
                {t("Offline/Online")}:{" "}
                <select value={offAlerts?.device ?? ""} disabled={!canOperate || setOfflineAlerts.isPending || !offAlerts}
                  onChange={(e) => setOfflineAlerts.mutate(e.target.value)}>
                  <option value="">
                    {t("Wie Richtlinie")}
                    {offAlerts && ` (${offAlerts.inherited ? t("wirksam: melden") : t("wirksam: nicht melden")} – ${
                      offAlerts.policy_name ? t("Richtlinie {name}", { name: offAlerts.policy_name }) : t("globale Einstellung")})`}
                  </option>
                  <option value="on">{t("Melden")}</option>
                  <option value="off">{t("Nicht melden")}</option>
                </select>
              </p>
            </section>
          </div>
          {(device.hardware?.memory_modules?.length ?? 0) > 0 ? (
            <div className="grid-2">
              <FirmwareCard hw={device.hardware} />
              <MemoryCard hw={device.hardware} />
            </div>
          ) : <FirmwareCard hw={device.hardware} />}
          <CustomFieldsSummary model="device" entityId={device.id} onEdit={() => setTab("fields")} />
          {(device.disks ?? []).length > 0 && (
            <section className="card">
              <h2>{t("Datenträger")}</h2>
              <div className="disks">
                {device.disks!.map((d, i) => (
                  <div key={i} className="disk-row">
                    <div className="disk-label"><strong>{d.name}</strong> <span className="muted">{d.fs_type}</span></div>
                    <div className="disk-bar"><span className={`disk-fill ${d.used_percent > 90 ? "warn" : ""}`} style={{ width: `${Math.min(100, d.used_percent)}%` }} /></div>
                    <div className="muted small">{fmtSize(d.free_bytes)} {t("frei von")} {fmtSize(d.size_bytes)}</div>
                  </div>
                ))}
              </div>
            </section>
          )}
          {(device.temperatures ?? []).length > 0 && (
            <section className="card">
              <h2>{t("Temperaturen")}</h2>
              <div className="temps">
                {device.temperatures!.map((tp) => {
                  const st = tempStatus(tp);
                  const scale = tp.critical && tp.critical > 0 ? tp.critical : 100;
                  return (
                    <div key={tp.sensor} className="temp-row" title={tp.sensor}>
                      <span className="temp-label">{tp.label}</span>
                      <span className="disk-bar"><span className={`temp-fill temp-${st}`} style={{ width: `${Math.min(100, (tp.celsius / scale) * 100)}%` }} /></span>
                      <span className="temp-value">{Math.round(tp.celsius)} °C</span>
                      <span className="temp-state">
                        {st === "critical" && <span className="badge badge-offline">{t("kritisch")}</span>}
                        {st === "warn" && <span className="badge badge-warn">{t("Warnung")}</span>}
                        {(st === "ok" || st === "unknown") && tp.critical ? <span className="muted small">{t("krit.")} {Math.round(tp.critical)} °C</span> : null}
                      </span>
                    </div>
                  );
                })}
              </div>
            </section>
          )}
          {(device.fans ?? []).length > 0 && (
            <section className="card">
              <h2>{t("Lüfter")}</h2>
              <div className="temps">
                {device.fans!.map((f) => {
                  const problem = fanProblem(f);
                  const fill = f.max ? (f.rpm / f.max) * 100 : f.percent ?? 0;
                  return (
                    <div key={f.sensor} className="temp-row" title={f.sensor}>
                      <span className="temp-label">{f.label}</span>
                      <span className="disk-bar"><span className={`temp-fill ${problem ? "temp-critical" : ""}`} style={{ width: `${Math.min(100, fill)}%` }} /></span>
                      <span className="temp-value">{f.rpm}</span>
                      <span className="temp-state">
                        {problem ? <span className="badge badge-offline">{t(problem)}</span>
                          : <span className="muted small">{t("U/min")}{f.percent !== undefined ? ` · ${f.percent} %` : ""}</span>}
                      </span>
                    </div>
                  );
                })}
              </div>
            </section>
          )}
        </>)}

        {tab === "checks" && (
          <section className="card">
            {(device.check_results ?? []).length === 0 ? (
              (device.assigned_checks ?? 0) > 0
                ? <p className="muted">Wird ausgewertet – warte auf den Agent ({device.assigned_checks} Check(s) zugewiesen).</p>
                : <p className="muted">{t("Keine Checks zugewiesen (über Richtlinien).")}</p>
            ) : (
              <table className="table">
                <thead><tr><th>{t("Status")}</th><th>{t("Check")}</th><th>{t("Ergebnis")}</th><th>{t("Geprüft")}</th>{canOperate && <th></th>}</tr></thead>
                <tbody>
                  {device.check_results!.map((c) => (
                    <tr key={c.check_id}>
                      <td><CheckStatusBadge status={c.status} /></td>
                      <td><button className="btn-link" title={t("Verlauf anzeigen")} onClick={() => setHistCheck(c)}>{c.name || c.type}</button></td>
                      <td className="muted">{c.output}</td>
                      <td className="muted">{relTime(c.updated_at)}</td>
                      {canOperate && (
                        <td className="col-action">
                          <button className="icon-btn" title={t("Jetzt neu ausführen")} disabled={runCheck.isPending}
                            onClick={() => runCheck.mutate(c.check_id)}>↻</button>
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            {histCheck && <CheckHistoryDialog deviceId={id} check={histCheck} onClose={() => setHistCheck(null)} />}
          </section>
        )}

        {tab === "tasks" && (
          <section className="card">
            <h3 className="muted small">{t("Letzter Lauf je Task")} <span className="muted" style={{ fontWeight: 400 }}>· {t("vollständige Historie unter „Verlauf“")}</span></h3>
            {(device.task_results ?? []).length === 0 ? (
              <p className="muted">{(device.assigned_tasks ?? 0) > 0
                ? `Noch keine Läufe (${device.assigned_tasks} Task(s) zugewiesen).`
                : "Keine Tasks zugewiesen (über Richtlinien)."}</p>
            ) : (
              <div className="scroll-list">
                <table className="table">
                  <thead><tr><th>{t("Status")}</th><th>{t("Task")}</th><th>{t("Ergebnis")}</th><th>{t("Gelaufen")}</th>{canOperate && <th></th>}</tr></thead>
                  <tbody>
                    {device.task_results!.map((tk) => (
                      <tr key={tk.id}>
                        <td><span className={`badge ${tk.exit_code === 0 ? "badge-online" : "badge-offline"}`}><span className="dot" /> {tk.exit_code === 0 ? "OK" : t("Fehler")}</span></td>
                        <td>{tk.name || tk.task_id}</td>
                        <td className="muted mono small">{(tk.output || "").slice(0, 160) || `Exit ${tk.exit_code}`}</td>
                        <td className="muted">{relTime(tk.ran_at)}</td>
                        {canOperate && (
                          <td className="col-action">
                            <button className="icon-btn" title={t("Jetzt neu starten")} disabled={runTask.isPending}
                              onClick={() => runTask.mutate(tk.task_id)}>↻</button>
                          </td>
                        )}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        )}

        {tab === "history" && (<>
          <section className="card">
            <h3 className="muted small">{t("Status-Wechsel (Checks)")}</h3>
            {(events ?? []).length === 0 ? (
              <p className="muted">{t("Noch keine Statuswechsel protokolliert.")}</p>
            ) : (
              <div className="scroll-list">
                <table className="table">
                  <thead><tr><th>{t("Zeitpunkt")}</th><th>{t("Check")}</th><th>{t("Wechsel")}</th><th>{t("Ergebnis")}</th><th>{t("Benachrichtigt")}</th></tr></thead>
                  <tbody>
                    {events!.map((e) => (
                      <tr key={e.id}>
                        <td className="muted" title={new Date(e.created_at).toLocaleString()}>{relTime(e.created_at)}</td>
                        <td>{e.check_name || e.check_id}</td>
                        <td style={{ whiteSpace: "nowrap" }}>
                          <CheckStatusBadge status={e.old_status} /> <span className="muted">→</span> <CheckStatusBadge status={e.new_status} />
                        </td>
                        <td className="muted mono small">{(e.output || "").slice(0, 120) || "—"}</td>
                        <td>
                          {e.notified
                            ? <span className="badge badge-online" title={e.notified_at ? new Date(e.notified_at).toLocaleString() : ""}><span className="dot" /> {e.notified_at ? relTime(e.notified_at) : "ja"}</span>
                            : <span className="muted small">—</span>}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className="card">
            <h3 className="muted small">{t("Starts und Neustarts")}</h3>
            <p className="muted small">{t("Aus der gemeldeten Laufzeit abgeleitet. „Letzte Meldung davor“ ist der letzte Check-in vor dem Start – ungefähr der Zeitpunkt des Herunterfahrens oder Ausfalls.")}</p>
            {(boots ?? []).length === 0 ? (
              <p className="muted">{t("Noch keine Starts erfasst.")}</p>
            ) : (
              <div className="scroll-list">
                <table className="table">
                  <thead><tr><th>{t("Gestartet")}</th><th>{t("Art")}</th><th>{t("Letzte Meldung davor")}</th><th>{t("Aus für")}</th></tr></thead>
                  <tbody>
                    {boots!.map((b) => {
                      const off = b.last_seen_before ? new Date(b.boot_at).getTime() - new Date(b.last_seen_before).getTime() : null;
                      // Bis 10 Minuten zwischen letzter Meldung und Start: Neustart.
                      const kind = off == null ? t("erster erfasster Start") : off <= 10 * 60_000 ? t("Neustart") : t("Aus und wieder an");
                      return (
                        <tr key={b.boot_at}>
                          <td title={relTime(b.boot_at)}>{new Date(b.boot_at).toLocaleString()}</td>
                          <td><span className={`badge ${off != null && off > 10 * 60_000 ? "badge-warn" : "badge-unknown"}`}>{kind}</span></td>
                          <td className="muted">{b.last_seen_before ? new Date(b.last_seen_before).toLocaleString() : "—"}</td>
                          <td className="muted">{off != null && off > 10 * 60_000 ? durationText(off) : "—"}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className="card">
            <h3 className="muted small">{t("Task-Läufe")}</h3>
            {(taskRuns ?? []).length === 0 ? (
              <p className="muted">{t("Noch keine Task-Läufe.")}</p>
            ) : (
              <div className="scroll-list">
                <table className="table">
                  <thead><tr><th>{t("Zeitpunkt")}</th><th>{t("Task")}</th><th>{t("Status")}</th><th>{t("Ergebnis")}</th></tr></thead>
                  <tbody>
                    {taskRuns!.map((tk) => (
                      <tr key={tk.id}>
                        <td className="muted" title={new Date(tk.ran_at).toLocaleString()}>{relTime(tk.ran_at)}</td>
                        <td>{tk.name || tk.task_id}</td>
                        <td><span className={`badge ${tk.exit_code === 0 ? "badge-online" : "badge-offline"}`}><span className="dot" /> {tk.exit_code === 0 ? "OK" : t("Fehler")}</span></td>
                        <td className="muted mono small">{(tk.output || "").slice(0, 120) || `Exit ${tk.exit_code}`}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className="card">
            <h3 className="muted small">{t("Software-Änderungen")}</h3>
            {(swEvents ?? []).length === 0 ? (
              <p className="muted">{t("Keine Software-Änderungen erfasst.")}</p>
            ) : (
              <div className="scroll-list">
                <table className="table">
                  <thead><tr><th>{t("Zeitpunkt")}</th><th>{t("Änderung")}</th><th>{t("Programm")}</th><th>{t("Version")}</th></tr></thead>
                  <tbody>
                    {swEvents!.map((e) => (
                      <tr key={e.id}>
                        <td className="muted" title={new Date(e.created_at).toLocaleString()}>{relTime(e.created_at)}</td>
                        <td>
                          {e.change === "added" && <span className="badge badge-online"><span className="dot" /> {t("installiert")}</span>}
                          {e.change === "removed" && <span className="badge badge-offline"><span className="dot" /> {t("entfernt")}</span>}
                          {e.change === "updated" && <span className="badge badge-warn"><span className="dot" /> {t("aktualisiert")}</span>}
                        </td>
                        <td>{e.name}</td>
                        <td className="muted mono small">
                          {e.change === "updated" ? `${e.old_version || "?"} → ${e.version || "?"}` : (e.version || "—")}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </>)}

        {tab === "storage" && (<>
          <DrivesCard disks={device.disks ?? []} physical={device.physical_disks ?? []} />
          <TreeSizePanel deviceId={id} disks={device.disks ?? []} />
        </>)}

        {tab === "system" && (
          <ServicesProcesses deviceId={id} isAdmin={canOperate} />
        )}

        {tab === "files" && canOperate && (
          <FileBrowser deviceId={id} agentVersion={device.agent_version} />
        )}

        {tab === "live" && (
          <>
            <LiveMetrics deviceId={id} />
            <section className="card">
              <h3 style={{ marginTop: 0 }}>{t("Verlauf")}</h3>
              <MetricsHistory deviceId={id} />
            </section>
          </>
        )}

        {tab === "vulns" && <Vulnerabilities deviceId={id} />}
        {tab === "fim" && <DeviceFim deviceId={id} canOperate={canOperate} />}
        {tab === "incidents" && <DeviceIncidents deviceId={id} canOperate={canOperate} />}
        {tab === "authlog" && <DeviceAuth deviceId={id} canOperate={canOperate} />}
        {tab === "compliance" && <DeviceCompliance deviceId={id} canOperate={canOperate} score={device.compliance_score} checkedAt={device.compliance_checked_at} />}

        {tab === "security" && (
          <SecurityPanel deviceId={id} stored={device.antivirus} />
        )}

        {tab === "events" && (
          <EventLog deviceId={id} os={device.os} />
        )}

        {pkgFrom && <PackageFromSoftware device={device} software={pkgFrom} onClose={() => setPkgFrom(null)} />}
        {tab === "software" && (
          <section className="card">
            <div className="page-head" style={{ marginBottom: 12 }}>
              <h2 style={{ margin: 0 }}>{t("Installierte Software")} ({(device.software ?? []).length})</h2>
              {(device.software ?? []).length > 0 && (
                <div className="head-actions">
                  <input className="search" placeholder={t("Software oder Notiz filtern…")} value={swFilter} onChange={(e) => setSwFilter(e.target.value)} />
                  <button className="btn ghost sm" title={t("Gefilterte Softwareliste als CSV herunterladen")} onClick={() => {
                    const head = [t("Name"), t("Version"), t("Herausgeber"), t("Notiz (dieses Gerät)"), t("Notiz (alle Geräte)")];
                    const rows = swRows.map((s) => [s.name, s.version || "", s.publisher || "", swNote.dev.get(s.name)?.note ?? "", swNote.fleet.get(s.name)?.note ?? ""]);
                    downloadText(`${device.hostname}-software.csv`, "\uFEFF" + [head, ...rows].map((r) => r.map(csvCell).join(";")).join("\r\n") + "\r\n");
                  }}>⬇ CSV</button>
                </div>
              )}
            </div>
            {(device.software ?? []).length === 0 ? (
              <p className="muted">{t("Keine Software gemeldet.")}</p>
            ) : (
              <div className="scroll-list">
                <table className="table">
                  <thead><tr><th>{t("Name")}</th><th>{t("Version")}</th><th>{t("Herausgeber")}</th><th>{t("Notiz")}</th>{(canPackages || canOperate) && <th></th>}</tr></thead>
                  <tbody>
                    {swRows.map((s, i) => {
                      const dn = swNote.dev.get(s.name), fn = swNote.fleet.get(s.name);
                      return (
                      <tr key={i}><td>{s.name}</td><td className="muted mono">{s.version || "—"}</td><td className="muted">{s.publisher || "—"}</td>
                        <td className="sw-note">
                          {canOperate && (
                            <button className="btn ghost sm" title={dn ? t("Notiz für dieses Gerät bearbeiten") : t("Notiz für dieses Gerät hinzufügen")}
                              disabled={setSwNote.isPending}
                              onClick={async () => {
                                const v = await askText(t("Notiz zu „{name}“ auf diesem Gerät (leer = löschen):", { name: s.name }), dn?.note ?? "");
                                if (v !== null && v.trim() !== (dn?.note ?? "")) setSwNote.mutate({ name: s.name, note: v });
                              }}>✎</button>
                          )}
                          {dn && <div title={t("Nur dieses Gerät · {by}", { by: dn.updated_by })}>{dn.note}</div>}
                          {fn && <div className="muted small" title={t("Gilt für alle Geräte (Patches → Pakete) · {by}", { by: fn.updated_by })}>🌐 {fn.note}</div>}
                        </td>
                        {(canPackages || canOperate) && <td style={{ whiteSpace: "nowrap", textAlign: "right" }}>{canPackages && (() => {
                          const pk = pkgFor(s.name);
                          return pk
                            ? <span className="badge badge-online" title={t("Als verteilbares Paket „{name}“ eingetragen (Einstellungen → Software-Pakete).", { name: pk.name })}>✓ {t("Paket")}: {pk.name}</span>
                            : <button className="btn ghost sm" title={t("Als verteilbares Paket anlegen")} onClick={() => setPkgFrom(s)}>📦 {t("Als Paket")}</button>;
                        })()}
                        {canOperate && !/darwin|mac ?os/i.test(device.os) && !/roster.*agent/i.test(s.name) && (
                          <button className="btn ghost sm danger" style={{ marginLeft: 6 }} disabled={uninstallSw.isPending}
                            title={t("Programm still deinstallieren")}
                            onClick={async () => await ask(t("„{name}“ {version} auf diesem Gerät still deinstallieren? Das lässt sich nicht rückgängig machen.", { name: s.name, version: s.version || "" }), { danger: true })
                              && uninstallSw.mutate({ name: s.name, version: s.version || "" })}>
                            🗑 {t("Deinstallieren")}
                          </button>
                        )}</td>}
                      </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        )}

        {tab === "updates" && (
          <section className="card">
            <div className="page-head" style={{ marginBottom: 10 }}>
              <h2 style={{ margin: 0, display: "flex", alignItems: "center", gap: 10 }}>Patches <UpdatesBadge count={device.updates_count} security={device.security_updates_count} /></h2>
              {canOperate && (
                <div className="actions">
                  <button className="btn ghost sm" onClick={() => scanUpdates.mutate()} disabled={scanUpdates.isPending}>↻ {t("Jetzt prüfen")}</button>
                  {(device.updates_count ?? 0) > 0 && (
                    <>
                      {/^linux|debian|ubuntu/i.test(device.os) && (
                        <select value={aptMode} onChange={(e) => setAptMode(e.target.value as "full" | "safe")}
                          title={t("apt-Strategie bei „Alle installieren“")}>
                          <option value="full">{t("Voll-Upgrade (dist-upgrade)")}</option>
                          <option value="safe">{t("Sicheres Upgrade (upgrade)")}</option>
                        </select>
                      )}
                      {/^linux|debian|ubuntu/i.test(device.os) && (device.available_updates ?? []).some((u) => u.phased) && (
                        <label className="chip" title={t("Ubuntu Phased Updates werden bis zur Ausrollquote zurückgestellt. Mit dieser Option installiert apt sie sofort (APT::Get::Always-Include-Phased-Updates).")}><input type="checkbox" checked={phased} onChange={(e) => setPhased(e.target.checked)} /> ⏳ {t("Phased Updates sofort installieren")}</label>
                      )}
                      <button className="btn ghost sm" disabled={installUpdates.isPending}
                        onClick={async () => await ask(t("Nur die genehmigten Patches installieren?")) && installUpdates.mutate({ approved: true, apt_mode: aptMode })}>
                        {t("Genehmigte installieren")}
                      </button>
                      {(device.security_updates_count ?? 0) > 0 && (
                        <button className="btn ghost sm" disabled={installUpdates.isPending}
                          onClick={async () => await ask(t("Nur die Sicherheits-Updates installieren?")) && installUpdates.mutate({ approved: false, security_only: true, apt_mode: aptMode })}>
                          🛡 {t("Sicherheits-Updates installieren")}
                        </button>
                      )}
                      <button className="btn primary sm" disabled={installUpdates.isPending}
                        onClick={async () => await ask(t("ALLE ausstehenden Updates installieren? Kann lange dauern und ggf. einen Neustart erfordern.")) && installUpdates.mutate({ approved: false, apt_mode: aptMode })}>
                        {t("Alle installieren")}
                      </button>
                    </>
                  )}
                </div>
              )}
            </div>
            {installs.length > 0 ? (
              <div className="install-status">
                {installs.map((c) => (
                  <div key={c.id}>
                    <span className="spinner-dot" /> <strong>{c.label}</strong>{" "}
                    <span className="muted small">
                      {c.status === "sent" ? t("läuft – gestartet {t}", { t: relTime(c.created_at) }) : t("eingereiht {t} – wartet auf den nächsten Check-in des Agents", { t: relTime(c.created_at) })}
                    </span>
                    {c.output && <pre className="mono small install-progress">{c.output.trim().split("\n").slice(-3).join("\n")}</pre>}
                  </div>
                ))}
              </div>
            ) : installUpdates.isSuccess && <p className="muted small">{t("Installation eingereiht – Ergebnis erscheint unter „Ausführen“. Der Agent meldet es nach Abschluss.")}</p>}
            <p className="muted small" style={{ display: "flex", gap: 14, flexWrap: "wrap", alignItems: "center" }}>
              <span>{t("Automatische Updates")}: <AutoUpdatesBadge status={device.auto_updates} /></span>
              {device.kernel_running && <span>{t("Kernel")}: <KernelBadge running={device.kernel_running} installed={device.kernel_installed} />{device.kernel_installed && device.kernel_installed !== device.kernel_running && <> · {t("installiert")} <span className="mono">{device.kernel_installed}</span></>}</span>}
            </p>
            {device.updates_checked_at && (
              <p className="muted small">{t("Zuletzt geprüft")} {relTime(device.updates_checked_at)}
                {(device.security_updates_count ?? 0) > 0 && <> · <span className="badge badge-offline">🛡 {t("{n} Sicherheits-Updates", { n: device.security_updates_count ?? 0 })}</span></>}
              </p>
            )}
            {(device.available_updates ?? []).length === 0 ? (
              <p className="muted">
                {device.updates_count === undefined || device.updates_count === null
                  ? t("Noch nicht geprüft – mit „Jetzt prüfen“ einen Scan starten.")
                  : t("Keine ausstehenden Patches.")}
              </p>
            ) : (
              <div className="scroll-list">
                <table className="table">
                  <thead><tr><th>{t("Genehmigt")}</th><th>{t("Schwere")}</th><th>{t("Name")}</th><th>{t("Version")}</th><th>{t("Quelle")}</th><th>{t("Mehr Info")}</th></tr></thead>
                  <tbody>
                    {device.available_updates!.map((u, i) => (
                      <tr key={i}>
                        <td>
                          <input type="checkbox" checked={u.approved} disabled={!canOperate}
                            onChange={(e) => approvePatch.mutate({ name: u.name, approved: e.target.checked })} />
                        </td>
                        <td><SeverityBadge severity={u.severity} security={u.security} phased={u.phased} /></td>
                        <td>{u.name}{u.kind === "driver" && <span className="muted small"> · {t("Treiber")}</span>}{u.kind === "definition" && <span className="muted small"> · {t("Definitionen")}</span>}</td>
                        <td className="mono small muted">{u.current_version ? <>{u.current_version} → </> : null}{u.version || (u.current_version ? "" : "—")}</td>
                        <td className="muted small">{u.source || "—"}</td>
                        <td>{u.url ? <a className="link-strong" href={u.url} target="_blank" rel="noreferrer">{t("Link")} ↗</a> : <span className="muted">—</span>}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            {(device.repos ?? []).length > 0 && (
              <details style={{ marginTop: 18 }}>
                <summary className="muted small" style={{ cursor: "pointer" }}>
                  {t("Paketquellen")} <span className="tab-count">{device.repos!.length}</span>
                  {device.repos!.some((r) => r.third_party && r.enabled) && <span className="badge badge-warn" style={{ marginLeft: 8 }}>{t("{n} Fremd-Repos", { n: device.repos!.filter((r) => r.third_party && r.enabled).length })}</span>}
                </summary>
                <div className="scroll-list" style={{ maxHeight: 260, marginTop: 8 }}>
                  <table className="table">
                    <thead><tr><th>{t("Typ")}</th><th>{t("Name")}</th><th>URL</th><th>{t("Suite")}</th><th>{t("Status")}</th></tr></thead>
                    <tbody>
                      {device.repos!.map((r, i) => (
                        <tr key={i} className="small">
                          <td className="muted">{r.type}</td>
                          <td>{r.name}{r.third_party && <span className="badge badge-warn" style={{ marginLeft: 6 }}>{t("Fremd")}</span>}</td>
                          <td className="mono muted" style={{ wordBreak: "break-all" }}>{r.url}</td>
                          <td className="muted">{r.suite || "—"}</td>
                          <td>{!r.enabled ? <span className="badge badge-unknown">{t("deaktiviert")}</span> : !r.gpg_check ? <span className="badge badge-offline">{t("ohne Signaturprüfung")}</span> : <span className="badge badge-online">{t("aktiv")}</span>}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </details>
            )}
            <DeviceAppUpdates deviceId={id} canOperate={canOperate} />
            <h3 className="muted small" style={{ marginTop: 18 }}>{t("Verlauf (90 Tage)")} <span className="tab-count">{(patchHistory ?? []).length}</span></h3>
            {patchHistory === undefined ? <p className="muted small">{t("Lädt…")}</p>
              : (patchHistory ?? []).length === 0
                ? <p className="muted small">{t("Noch kein Patch-Verlauf – der Agent liest ihn beim nächsten Update-Check aus den Paketmanager-Logs bzw. der Windows-Update-Historie.")}</p>
                : <PatchHistoryTable events={patchHistory ?? []} maxHeight={320} />}
          </section>
        )}

        {tab === "network" && (
          <section className="card">
            <table className="table">
              <thead><tr><th>{t("Name")}</th><th>{t("MAC-Adresse")}</th><th>IPv4</th><th>IPv6</th><th>{t("Geschwindigkeit")}</th></tr></thead>
              <tbody>
                {(device.interfaces ?? []).map((i, idx) => (
                  <tr key={idx}><td>{i.name}{i.primary && <div className="muted small">{t("Standardroute")}</div>}</td><td className="mono"><CopyText value={i.mac || "—"} /></td><td className="mono">{(i.ipv4 || "—").split(",").map((ip, k) => <div key={k}><CopyText value={ip.trim()} /></div>)}</td><td className="mono">{(i.ipv6 || "—").split(",").map((ip, k) => <div key={k}><CopyText value={ip.trim()} /></div>)}</td><td>{i.speed_mbps ? (i.speed_mbps >= 1000 ? `${(i.speed_mbps / 1000).toLocaleString()} Gbit/s` : `${i.speed_mbps} Mbit/s`) : "—"}</td></tr>
                ))}
                {(device.interfaces ?? []).length === 0 && <tr><td colSpan={5} className="empty">{t("Keine Schnittstellen gemeldet.")}</td></tr>}
              </tbody>
            </table>
            {(device.dns_servers ?? []).length > 0 && (
              <p className="small" style={{ marginTop: 10 }}><span className="muted">{t("DNS-Server")}:</span> <span className="mono" style={{ display: "inline-flex", gap: 14, flexWrap: "wrap" }}>{device.dns_servers!.map((d, k) => <CopyText key={k} value={d} />)}</span></p>
            )}
          </section>
        )}

        {tab === "network" && (
          <section className="card" style={{ marginTop: 12 }}>
            <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
              <h3 className="muted small" style={{ display: "flex", alignItems: "center", gap: 8, margin: 0 }}>
                {t("Lauschende Ports")}
                {(device.listen_ports ?? []).some((p) => p.public) && (
                  <span className="badge badge-offline"><span className="dot" /> {(device.listen_ports ?? []).filter((p) => p.public).length} {t("öffentlich")}</span>
                )}
              </h3>
              {canOperate && (device.listen_ports ?? []).some((p) => p.public && p.proto.startsWith("tcp")) && (
                <button className="btn ghost sm" disabled={externalScan.isPending} style={{ marginLeft: "auto" }}
                  title={t("Der Server testet die öffentliche IP von außen auf den öffentlichen TCP-Ports.")}
                  onClick={() => externalScan.mutate()}>🌍 {externalScan.isPending ? t("prüfe…") : t("Von außen prüfen")}</button>
              )}
            </div>
            <p className="muted small">{t("Vom Agent gemeldete lauschende Sockets. „Öffentlich“ = nicht nur an Loopback gebunden (vom Netz erreichbar; ob wirklich von außen, hängt von NAT/Firewall ab).")}</p>
            {(device.listen_ports ?? []).length === 0 ? (
              <p className="muted small">{t("Keine lauschenden Ports gemeldet (oder Agent noch nicht aktualisiert).")}</p>
            ) : (
              <div className="scroll-list">
                <table className="table">
                  <thead><tr><th>{t("Sichtbarkeit")}</th><th>{t("Proto")}</th><th>{t("Adresse")}</th><th>Port</th><th>{t("Prozess")}</th><th>{t("Von außen")}</th></tr></thead>
                  <tbody>
                    {device.listen_ports!.map((p, idx) => (
                      <tr key={idx}>
                        <td>{p.public
                          ? <span className="badge badge-offline"><span className="dot" /> {t("öffentlich")}</span>
                          : <span className="badge badge-online"><span className="dot" /> {t("lokal")}</span>}</td>
                        <td className="mono small">{p.proto}</td>
                        <td className="mono small">{p.address || "*"}</td>
                        <td className="mono">{p.port}</td>
                        <td className="muted small">{p.process || "—"}{p.pid ? ` (${p.pid})` : ""}</td>
                        <td className="small">{!p.public || !p.proto.startsWith("tcp") ? <span className="muted">—</span>
                          : p.ext_checked
                            ? (p.ext_reachable ? <span style={{ color: "var(--red)" }}>● {t("erreichbar")}</span> : <span style={{ color: "var(--green)" }}>● {t("blockiert")}</span>)
                            : <span className="muted">{t("ungeprüft")}</span>}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        )}

        {tab === "docker" && <DockerPanel device={device} canOperate={canOperate} />}
        {tab === "proxmox" && <ProxmoxPanel device={device} canOperate={canOperate} />}
        {tab === "backups" && <BackupRuns device={device} canOperate={canOperate} />}

        {tab === "run" && canOperate && (
          <section className="card">
            <form className="inline-form" onSubmit={(e) => { e.preventDefault(); if (runScriptId) runScript.mutate(); }}>
              <select value={runScriptId} onChange={(e) => setRunScriptId(e.target.value)}>
                <option value="">{t("— Skript wählen —")}</option>
                {(scripts ?? []).filter((s) => !s.check_only).map((s) => <option key={s.id} value={s.id}>{s.name} ({s.shell})</option>)}
              </select>
              <button className="btn primary" type="submit" disabled={runScript.isPending || !runScriptId}>Ausführen</button>
              <span className="muted small">{t("Der Agent führt es beim nächsten Checkin aus.")}</span>
            </form>
            {(device.commands ?? []).length > 0 && (
              <div className="scroll-list" style={{ marginTop: 10 }}>
                <table className="table">
                  <thead><tr><th>{t("Skript")}</th><th>{t("Status")}</th><th>Exit</th><th>{t("Zeit")}</th><th>{t("Ausgabe")}</th></tr></thead>
                  <tbody>
                    {device.commands!.map((c) => (
                      <Fragment key={c.id}>
                      <tr>
                        <td>{c.label}</td>
                        <td style={{ whiteSpace: "nowrap" }}>
                          {c.status === "done"
                            ? <span className={`badge ${c.exit_code === 0 ? "badge-online" : "badge-offline"}`}>{t("fertig")}</span>
                            : c.status === "expired" ? <span className="badge badge-warn" title={c.output}>{t("nicht zugestellt")}</span>
                            : c.status === "timeout" ? <span className="badge badge-warn" title={c.output}>{t("keine Rückmeldung")}</span>
                            : <span className="badge badge-unknown">{c.status === "sent" ? t("läuft") : t("wartet")}</span>}
                          {c.retryable && canOperate && (
                            <button className="btn ghost sm" style={{ marginLeft: 6 }} disabled={retryCmd.isPending}
                              onClick={() => retryCmd.mutate(c.id)}>{t("Erneut ausführen")}</button>
                          )}
                        </td>
                        <td>{c.status === "done" ? c.exit_code : "—"}</td>
                        <td className="muted">{relTime(c.ran_at || c.created_at)}</td>
                        <td className="mono small">
                          {(c.output || "").length > 160 || (c.output || "").includes("\n") ? (
                            <button className="btn ghost sm" style={{ textAlign: "left", whiteSpace: "normal", fontFamily: "inherit" }}
                              title={t("Vollständige Ausgabe anzeigen")} onClick={() => setOpenCmd(openCmd === c.id ? null : c.id)}>
                              {openCmd === c.id ? "▾ " : "▸ "}{(c.output || "").split("\n")[0].slice(0, 160)}
                            </button>
                          ) : c.output}
                        </td>
                      </tr>
                      {openCmd === c.id && (
                        <tr><td colSpan={5}><pre className="code-block" style={{ whiteSpace: "pre-wrap", margin: 0 }}>{c.output}</pre></td></tr>
                      )}
                      </Fragment>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        )}

        {tab === "terminal" && canOperate && (
          <DeviceTerminal id={id} os={device.os} />
        )}

        {tab === "remote" && canOperate && (
          <section className="card">
            <DeviceRemote id={id} os={device.os} />
          </section>
        )}

        {tab === "fields" && (
          <section className="card">
            <LifecycleEditor id={id} canEdit={canOperate} />
            <CustomFieldsEditor model="device" entityId={id} />
          </section>
        )}
      </div>
    </div>
  );
}

// packageMatcher ordnet Einträge der Softwareliste den verteilbaren Paketen zu: gleicher
// Name, gleiche Paketkennung (apt/dnf/pacman/… melden den Paketnamen) oder ein Anzeigename,
// der mit dem Paketnamen beginnt („7-Zip 24.08 (x64)“ → Paket „7-Zip“).
function packageMatcher(pkgs: DeployPackage[]) {
  const norm = (s: string) => s.toLowerCase().trim();
  return (name: string): DeployPackage | undefined => {
    const n = norm(name);
    if (!n) return undefined;
    return pkgs.find((p) => norm(p.name) === n)
      ?? pkgs.find((p) => [p.apt, p.dnf, p.pacman, p.apk, p.brew, p.winget, p.choco].some((id) => id && norm(id) === n))
      ?? pkgs.find((p) => { const pn = norm(p.name); return pn.length >= 3 && n.startsWith(pn) && /^[\s(\-–_.,0-9]/.test(n.slice(pn.length)); });
  };
}

// Befehle, die Software/Updates installieren; laufen sie noch (wartet/abgeholt), zeigt das
// Panel eine Statusmeldung.
const INSTALL_TYPES = new Set(["install_updates", "install_package", "update_apps", "docker_update"]);
function runningInstalls(d?: Device) {
  return (d?.commands ?? []).filter((c) => INSTALL_TYPES.has(c.type) && (c.status === "pending" || c.status === "sent"));
}

// permLabel übersetzt einen Schlüssel aus agent.yaml → permissions.
function permLabel(t: (s: string) => string, k: string): string {
  const m: Record<string, string> = {
    terminal: t("Terminal"), remote_desktop: t("Fernsteuerung"), files: t("Dateien"), scripts: t("Skripte"),
    software: t("Software installieren"), services: t("Dienste/Prozesse"), guest_power: t("Proxmox-Gäste steuern"),
    reboot: t("Neustart"), active_response: t("Active Response"), agent_update: t("Agent-Update"),
  };
  return m[k] ?? k;
}

// durationText: Dauer grob lesbar (Minuten, Stunden, Tage).
function durationText(ms: number): string {
  const m = Math.round(ms / 60_000);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  if (h < 48) return `${h} h ${m % 60} min`;
  return `${Math.floor(h / 24)} d ${h % 24} h`;
}
