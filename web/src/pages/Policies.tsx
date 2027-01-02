import { useSearchParams } from "react-router-dom";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { useI18n, gt } from "../i18n";
import { BackupSection } from "../components/BackupSection";
import { NotificationSection } from "../components/NotificationSection";
import { SecuritySection } from "../components/SecuritySection";
import type { Policy, PolicyCheck, PolicyTask, Script, ClientTree, Device, GeneralSettings, ProxmoxHost, ProxmoxGuest } from "../types";
import { ask, askText } from "../dialogs";

const WD = ["So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"];

// Bereiche des Richtlinien-Editors als Tabs (mit Anzahl der Einträge).
type PTab = "checks" | "tasks" | "backups" | "notifications" | "security" | "assignments";
const PTABS: { key: PTab; label: string }[] = [
  { key: "checks", label: "Checks" },
  { key: "tasks", label: "Tasks" },
  { key: "backups", label: "Backups" },
  { key: "notifications", label: "Benachrichtigungen" },
  { key: "security", label: "Sicherheit" },
  { key: "assignments", label: "Zuweisungen" },
];
function weekdayLabel(s: string): string {
  return s.split(",").map((x) => gt(WD[+x.trim()] ?? x)).join(",");
}

// taskScheduleLabel beschreibt den Zeitplan eines Tasks (Häufigkeit oder Legacy).
function taskScheduleLabel(t: PolicyTask): string {
  if (t.frequency) {
    let s = gt(FREQ_LABEL[t.frequency] ?? t.frequency);
    if (t.frequency === "daily" || t.frequency === "weekly") {
      if (t.daily_time) s += ` ${t.daily_time}`;
      if (t.frequency === "weekly" && t.weekdays) s += ` (${weekdayLabel(t.weekdays)})`;
    }
    return s;
  }
  return t.schedule_type === "daily"
    ? gt("täglich {time}", { time: t.daily_time }) + (t.weekdays ? ` (${weekdayLabel(t.weekdays)})` : "")
    : gt("alle {n} Min.", { n: t.interval_minutes });
}

const CHECK_TYPES: Record<string, string> = {
  disk: "Speicherplatz (frei % <)",
  memory: "RAM-Auslastung (% >)",
  cpu: "CPU-Last (% >)",
  updates: "Ausstehende Updates (> N)",
  script: "Skript-Check (Exit-Code)",
  ping: "Ping (Erreichbarkeit)",
  tcp: "TCP-Port erreichbar",
  http: "HTTP-Status",
  ports: "Offene Ports (Whitelist)",
  docker: "Docker (Container/Zustand)",
  smart: "SMART (Datenträger-Gesundheit)",
  av: "Virenschutz aktiv",
  bitlocker: "BitLocker verschlüsselt",
  cert: "Zertifikat-Ablauf (TLS)",
  service: "Dienst läuft",
  process: "Prozess läuft",
  uptime: "Uptime (Neustart überfällig)",
  reboot: "Neustart ausstehend",
  zfs: "ZFS-Pool (Health/Kapazität)",
  ad: "Active Directory (Domänencontroller)",
  proxmox_backup: "Proxmox-Backups (aktuell?)",
  temperature: "Temperatur (°C)",
  fan: "Lüfter (Stillstand/Drehzahl)",
  compliance: "Compliance-Score (Baseline)",
};

// AD-Modi: Label je Modus; Parameter je Modus (Konfigschlüssel, Label, Standard, Tooltip).
const AD_MODES: Record<string, string> = {
  replication: "Replikation fehlerfrei",
  backup: "AD-Sicherung aktuell",
  time: "Zeit synchron (PDC/Kerberos)",
  services: "AD-Dienste laufen",
};
const AD_PARAMS: Record<string, { key: string; label: string; def: string; tip: string }> = {
  replication: { key: "max_age_hours", label: "max. Std.", def: "24", tip: "Failing, wenn die letzte erfolgreiche Replikation mit einem Partner älter ist (nur Windows)." },
  backup: { key: "max_days", label: "max. Tage", def: "7", tip: "Failing, wenn die letzte Systemstatus-Sicherung des AD älter ist (nur Windows)." },
  time: { key: "max_offset_s", label: "max. Sek.", def: "60", tip: "Failing, wenn die Uhr eines DCs mehr als so viele Sekunden vom PDC-Emulator abweicht. Kerberos bricht ab 300 s." },
};

const ZFS_MODES: Record<string, string> = {
  health: "Health (ONLINE)",
  capacity: "Kapazität (% <)",
};
const isNetCheck = (t: string) => t === "ping" || t === "tcp" || t === "http";
// Docker-Modi: Label je Modus (für Formular + Zusammenfassung).
const DOCKER_MODES: Record<string, string> = {
  running: "Laufende Container (>= min)",
  stopped: "Gestoppte Container (<= max)",
  container: "Bestimmter Container läuft",
  unhealthy: "Keine unhealthy Container",
  databases: "Datenbanken im Container (Erwartungsliste)",
  image_age: "Kein Image älter als N Tage",
  image_updates: "Keine Image-Updates in der Registry",
};

// Häufigkeits-Presets für Checks und Tasks.
const FREQ: [string, string][] = [
  ["1m", "1 Minute"], ["5m", "5 Minuten"], ["15m", "15 Minuten"], ["30m", "30 Minuten"],
  ["1h", "1 Stunde"], ["2h", "2 Stunden"], ["6h", "6 Stunden"], ["12h", "12 Stunden"],
  ["daily", "Täglich"], ["weekly", "Wöchentlich"], ["monthly", "Monatlich"], ["yearly", "Jährlich"],
];
const FREQ_LABEL: Record<string, string> = Object.fromEntries(FREQ);
const isCalendar = (f: string) => f === "daily" || f === "weekly" || f === "monthly" || f === "yearly";

export function Policies() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const invalidate = () => qc.invalidateQueries({ queryKey: ["policies"] });

  const { data: policies } = useQuery({ queryKey: ["policies"], queryFn: () => api.get<Policy[]>("/policies") });
  const { data: scripts } = useQuery({ queryKey: ["scripts"], queryFn: () => api.get<Script[]>("/scripts") });
  const { data: tree } = useQuery({ queryKey: ["clients"], queryFn: () => api.get<ClientTree>("/clients") });
  const { data: devices } = useQuery({ queryKey: ["devices"], queryFn: () => api.get<Device[]>("/devices") });

  const [params] = useSearchParams();
  const [selected, setSelected] = useState<string | null>(params.get("id")); // ?id= öffnet eine Richtlinie direkt (Links vom Gerät)
  const policy = policies?.find((p) => p.id === selected) ?? null;

  const createPolicy = useMutation({
    mutationFn: (name: string) => api.post<Policy>("/policies", { name, description: "" }),
    onSuccess: (p) => { invalidate(); setSelected(p.id); },
  });

  // Editor-Ansicht für die gewählte Richtlinie.
  if (policy) {
    return (
      <div className="page wide">
        <header className="page-head">
          <div className="inline-form">
            <button className="btn ghost sm" onClick={() => setSelected(null)}>← {t("Zurück")}</button>
            <h1 style={{ margin: 0 }}>{policy.name}</h1>
          </div>
        </header>
        <PolicyEditor
          key={policy.id}
          policy={policy}
          scripts={scripts ?? []}
          tree={tree}
          devices={devices ?? []}
          onChange={invalidate}
          onDeleted={() => { invalidate(); setSelected(null); }}
        />
      </div>
    );
  }

  // Listenansicht.
  return (
    <div className="page wide">
      <header className="page-head">
        <div>
          <h1>{t("Richtlinien")}</h1>
          <p className="muted">{t("Profile mit Checks, Tasks, Backups, Benachrichtigungen und Sicherheitsüberwachung – zuweisbar an Client, Standort oder Gerät (mit Vererbung).")}</p>
        </div>
        <button className="btn primary" onClick={async () => { const n = await askText(t("Name der Richtlinie?")); if (n) createPolicy.mutate(n); }}>+ {t("Neu anlegen")}</button>
      </header>

      <section className="card">
        <table className="table">
          <thead><tr><th>{t("Name")}</th><th>{t("Checks")}</th><th>{t("Tasks")}</th><th>{t("Zuweisungen")}</th><th></th></tr></thead>
          <tbody>
            {(policies ?? []).map((p) => (
              <tr key={p.id}>
                <td className="link-strong">{p.name}</td>
                <td>{p.checks?.length ?? 0}</td>
                <td>{p.tasks?.length ?? 0}</td>
                <td className="muted">{p.assignments?.length ?? 0}</td>
                <td><button className="btn ghost sm" onClick={() => setSelected(p.id)}>{t("Bearbeiten")}</button></td>
              </tr>
            ))}
            {(policies ?? []).length === 0 && <tr><td colSpan={5} className="empty">{t("Noch keine Richtlinien.")}</td></tr>}
          </tbody>
        </table>
      </section>
    </div>
  );
}


function PolicyEditor({
  policy, scripts, tree, devices, onChange, onDeleted,
}: {
  policy: Policy; scripts: Script[]; tree?: ClientTree; devices: Device[];
  onChange: () => void; onDeleted: () => void;
}) {
  const { t } = useI18n();
  const delPolicy = useMutation({ mutationFn: () => api.del(`/policies/${policy.id}`), onSuccess: onDeleted });
  // Zeitzone nur zum Beschriften der Uhrzeit-Felder (leer = Systemzeit des Geräts).
  const { data: general } = useQuery<GeneralSettings>({
    queryKey: ["settings", "general"],
    queryFn: () => api.get("/settings/general"),
    staleTime: 5 * 60 * 1000,
  });
  const tz = general?.timezone ?? "";
  const [tab, setTab] = useState<PTab>("checks");
  const sec = policy.security;
  const counts: Record<PTab, number> = {
    checks: (policy.checks ?? []).length,
    tasks: (policy.tasks ?? []).length,
    backups: (policy.backups ?? []).length,
    notifications: 0,
    security: (policy.fim_rules ?? []).length + (policy.responses ?? []).length + (policy.log_sources ?? []).length + (sec?.auth_monitor ? 1 : 0) + (sec?.compliance_enabled ? 1 : 0),
    assignments: (policy.assignments ?? []).length,
  };

  // Check anlegen
  const [cName, setCName] = useState("");
  const [cType, setCType] = useState("disk");
  const [cThreshold, setCThreshold] = useState(15);
  const [cMinScore, setCMinScore] = useState("80");
  const [cFailOnHigh, setCFailOnHigh] = useState(false);
  const [cScript, setCScript] = useState("");
  const [cSeverity, setCSeverity] = useState<"warning" | "critical">("critical");
  const [cFreq, setCFreq] = useState("");
  const [cOp, setCOp] = useState("");      // Ausgabe-Vergleich (nur Skript-Check)
  const [cWarn, setCWarn] = useState("");
  const [cCrit, setCCrit] = useState("");
  const [cHost, setCHost] = useState("");   // Netzwerk-Checks: Host
  const [cPort, setCPort] = useState("");   // TCP-Check: Port
  const [cUrl, setCUrl] = useState("");     // HTTP-Check: URL
  const [cExpected, setCExpected] = useState(""); // HTTP: erwarteter Status
  const [cContains, setCContains] = useState(""); // HTTP: Seiteninhalt muss diesen Text enthalten
  const [cRemediation, setCRemediation] = useState(""); // Self-Healing: Skript bei Fehler
  const [cAllowed, setCAllowed] = useState(""); // Ports-Check: erlaubte Ports (Whitelist)
  const [cProxHost, setCProxHost] = useState("");   // Proxmox-Remediation: Host
  const [cProxGuest, setCProxGuest] = useState(""); // Proxmox-Remediation: "type:vmid"
  const [cDMode, setCDMode] = useState("running");  // Docker-Check: Modus
  const [cDMin, setCDMin] = useState("1");           // Docker running: min
  const [cDMax, setCDMax] = useState("0");           // Docker stopped: max
  const [cDName, setCDName] = useState("");          // Docker container: Name
  const [cDExpect, setCDExpect] = useState("");      // Docker databases: erwartete Datenbanken
  const [cDMaxDays, setCDMaxDays] = useState("365"); // Docker image_age: max. Alter
  const [cAvAge, setCAvAge] = useState("7");         // Virenschutz: max. Signatur-Alter (Tage)
  const [cCertDays, setCCertDays] = useState("14");  // Zertifikat: min. Rest-Tage
  const [cSvcName, setCSvcName] = useState("");       // Dienst-/Prozess-Name
  const [cUpDays, setCUpDays] = useState("30");       // Uptime: max. Tage
  const [cZfsMode, setCZfsMode] = useState("health"); // ZFS: Modus (health|capacity)
  const [cAdMode, setCAdMode] = useState("replication"); // AD: Modus
  const [cAdParam, setCAdParam] = useState("24");          // AD: Schwelle des Modus
  const [cZfsPool, setCZfsPool] = useState("");       // ZFS: nur dieser Pool (optional)
  const [cZfsMax, setCZfsMax] = useState("80");       // ZFS capacity: max. Belegung %
  const [cPbAge, setCPbAge] = useState("26");         // Proxmox-Backup: max. Alter (h)
  const [cPbVmids, setCPbVmids] = useState("");       // Proxmox-Backup: nur diese VMIDs
  const [cPbExclude, setCPbExclude] = useState("");   // Proxmox-Backup: diese VMIDs auslassen
  const [cPbChange, setCPbChange] = useState("");     // Proxmox-Backup: max. Änderung (%), leer = aus
  const [cPbStopped, setCPbStopped] = useState(true);  // Proxmox-Backup: gestoppte Gäste mitprüfen
  const [cPbJob, setCPbJob] = useState(true);          // Proxmox-Backup: Backup-Job verlangen
  const [cTempSensor, setCTempSensor] = useState("");  // Temperatur: nur Sensoren mit diesem Namensteil
  const [cTempWarn, setCTempWarn] = useState("");      // Temperatur: Warnung ab °C (leer = Chip-Grenze)
  const [cTempCrit, setCTempCrit] = useState("");      // Temperatur: kritisch ab °C (leer = Chip-Grenze)
  const [cFanSensor, setCFanSensor] = useState("");    // Lüfter: nur Lüfter mit diesem Namensteil
  const [cFanMin, setCFanMin] = useState("");          // Lüfter: Mindestdrehzahl (leer = nur Stillstand/Alarm)
  const [editId, setEditId] = useState<string | null>(null); // Check bearbeiten (null = neu)
  const { data: proxHosts } = useQuery({ queryKey: ["proxmox-hosts"], queryFn: () => api.get<ProxmoxHost[]>("/proxmox/hosts") });
  const { data: proxGuests } = useQuery({
    queryKey: ["proxmox-guests", cProxHost],
    queryFn: () => api.get<ProxmoxGuest[]>(`/proxmox/hosts/${cProxHost}/guests`),
    enabled: !!cProxHost, retry: false,
  });
  const addCheck = useMutation({
    mutationFn: () => {
      let config: Record<string, number | string | boolean> = { threshold: cThreshold };
      if (cType === "script") {
        config = {};
        if (cOp) {
          config.operator = cOp;
          if (cWarn !== "") config.warn = Number(cWarn);
          if (cCrit !== "") config.crit = Number(cCrit);
        }
      } else if (cType === "ports") {
        config = { allowed: cAllowed.trim() };
      } else if (cType === "docker") {
        config = { mode: cDMode };
        if (cDMode === "running") config.min = Number(cDMin || 1);
        else if (cDMode === "stopped") config.max = Number(cDMax || 0);
        else if (cDMode === "container") config.name = cDName.trim();
        else if (cDMode === "databases") { config.expect = cDExpect.trim(); if (cDName.trim()) config.container = cDName.trim(); }
        else if (cDMode === "image_age") config.max_days = Number(cDMaxDays || 365);
      } else if (cType === "compliance") {
        config = { min_score: Number(cMinScore) || 80, fail_on_high: cFailOnHigh };
      } else if (cType === "smart" || cType === "bitlocker" || cType === "reboot") {
        config = {};
      } else if (cType === "av") {
        config = {};
        if (cAvAge !== "") config.max_signature_age = Number(cAvAge);
      } else if (cType === "cert") {
        config = { host: cHost.trim() };
        if (cPort !== "") config.port = Number(cPort);
        if (cCertDays !== "") config.min_days = Number(cCertDays);
      } else if (cType === "service" || cType === "process") {
        config = { name: cSvcName.trim() };
      } else if (cType === "uptime") {
        config = {};
        if (cUpDays !== "") config.max_days = Number(cUpDays);
      } else if (cType === "fan") {
        config = {};
        if (cFanSensor.trim() !== "") config.sensor = cFanSensor.trim();
        if (cFanMin !== "") config.min_rpm = Number(cFanMin);
      } else if (cType === "temperature") {
        config = {};
        if (cTempSensor.trim() !== "") config.sensor = cTempSensor.trim();
        if (cTempWarn !== "") config.warn = Number(cTempWarn);
        if (cTempCrit !== "") config.crit = Number(cTempCrit);
      } else if (cType === "proxmox_backup") {
        config = { max_age_hours: Number(cPbAge || 26), include_stopped: cPbStopped, require_job: cPbJob };
        if (cPbVmids.trim() !== "") config.vmids = cPbVmids.trim();
        if (cPbExclude.trim() !== "") config.exclude_vmids = cPbExclude.trim();
        if (Number(cPbChange) > 0) config.max_change_pct = Number(cPbChange);
      } else if (cType === "ad") {
        config = { mode: cAdMode };
        const ap = AD_PARAMS[cAdMode];
        if (ap && cAdParam !== "") config[ap.key] = Number(cAdParam);
      } else if (cType === "zfs") {
        config = { mode: cZfsMode };
        if (cZfsPool.trim() !== "") config.pool = cZfsPool.trim();
        if (cZfsMode === "capacity" && cZfsMax !== "") config.max = Number(cZfsMax);
      } else if (isNetCheck(cType)) {
        config = {};
        if (cType === "http") {
          config.url = cUrl.trim();
          if (cExpected !== "") config.expected_status = Number(cExpected);
          if (cContains.trim() !== "") config.contains = cContains.trim();
        } else {
          config.host = cHost.trim();
          if (cType === "tcp") config.port = Number(cPort);
        }
        // optionale Latenz-Schwellen (ms): warn -> Warnung, crit -> Fehler
        if (cWarn !== "") config.warn = Number(cWarn);
        if (cCrit !== "") config.crit = Number(cCrit);
      }
      // Bei aktivem Ausgabe-Vergleich definieren die Schwellen den Schweregrad
      // (Fehler-Schwelle = kritisch), daher fix "critical".
      const severity = cType === "script" && cOp ? "critical" : cSeverity;
      let remediation_proxmox = null;
      if (cProxHost && cProxGuest) {
        const g = (proxGuests ?? []).find((x) => `${x.type}:${x.vmid}` === cProxGuest);
        if (g) remediation_proxmox = { host_id: cProxHost, node: g.node, type: g.type, vmid: g.vmid };
      }
      const body = {
        name: cName, type: cType, severity, frequency: cFreq, config,
        script_id: cType === "script" ? cScript || null : null,
        remediation_script_id: cRemediation || null,
        remediation_proxmox,
      };
      return editId ? api.put(`/checks/${editId}`, body) : api.post(`/policies/${policy.id}/checks`, body);
    },
    onSuccess: () => { onChange(); resetCheckForm(); },
  });
  const delCheck = useMutation({ mutationFn: (id: string) => api.del(`/checks/${id}`), onSuccess: () => { if (editId) resetCheckForm(); onChange(); } });

  // resetCheckForm setzt das Formular komplett zurück (auch aus dem Bearbeiten-Modus).
  function resetCheckForm() {
    setEditId(null); setCName(""); setCType("disk"); setCThreshold(15); setCScript("");
    setCSeverity("critical"); setCFreq(""); setCOp(""); setCWarn(""); setCCrit("");
    setCHost(""); setCPort(""); setCUrl(""); setCExpected(""); setCContains("");
    setCRemediation(""); setCAllowed(""); setCProxHost(""); setCProxGuest("");
    setCDMode("running"); setCDMin("1"); setCDMax("0"); setCDName(""); setCAvAge("7");
    setCCertDays("14"); setCSvcName(""); setCUpDays("30");
    setCMinScore("80"); setCFailOnHigh(false);
    setCZfsMode("health"); setCZfsPool(""); setCZfsMax("80");
    setCAdMode("replication"); setCAdParam("24");
  }

  // startEditCheck lädt einen bestehenden Check zum Bearbeiten ins Formular.
  function startEditCheck(c: PolicyCheck) {
    const cfg = c.config ?? {};
    const str = (v: unknown) => (v === undefined || v === null ? "" : String(v));
    setEditId(c.id);
    setCName(c.name);
    setCType(c.type);
    setCThreshold(Number(cfg.threshold ?? 15));
    setCScript(c.script_id ?? "");
    setCSeverity(c.severity === "warning" ? "warning" : "critical");
    setCFreq(c.frequency ?? "");
    setCOp(str(cfg.operator));
    setCWarn(str(cfg.warn));
    setCCrit(str(cfg.crit));
    setCHost(str(cfg.host));
    setCPort(str(cfg.port));
    setCUrl(str(cfg.url));
    setCExpected(str(cfg.expected_status));
    setCContains(str(cfg.contains));
    setCAllowed(str(cfg.allowed));
    setCRemediation(c.remediation_script_id ?? "");
    setCProxHost(c.remediation_proxmox?.host_id ?? "");
    setCProxGuest(c.remediation_proxmox ? `${c.remediation_proxmox.type}:${c.remediation_proxmox.vmid}` : "");
    setCDMode(str(cfg.mode) || "running");
    setCDMin(cfg.min !== undefined ? String(cfg.min) : "1");
    setCDMax(cfg.max !== undefined ? String(cfg.max) : "0");
    setCDName(str(cfg.name));
    setCAvAge(cfg.max_signature_age !== undefined ? String(cfg.max_signature_age) : "7");
    setCCertDays(cfg.min_days !== undefined ? String(cfg.min_days) : "14");
    setCSvcName(str(cfg.name));
    setCUpDays(cfg.max_days !== undefined ? String(cfg.max_days) : "30");
    setCMinScore(cfg.min_score !== undefined ? String(cfg.min_score) : "80"); setCFailOnHigh(!!cfg.fail_on_high);
    setCZfsMode(str(cfg.mode) || "health");
    { const m = c.type === "ad" ? (str(cfg.mode) || "replication") : "replication"; const ap = AD_PARAMS[m];
      setCAdMode(m); setCAdParam(ap ? (cfg[ap.key] !== undefined ? String(cfg[ap.key]) : ap.def) : ""); }
    setCZfsPool(str(cfg.pool));
    setCZfsMax(cfg.max !== undefined ? String(cfg.max) : "80");
    setCPbAge(cfg.max_age_hours !== undefined ? String(cfg.max_age_hours) : "26");
    setCPbVmids(str(cfg.vmids));
    setCPbExclude(str(cfg.exclude_vmids));
    setCPbChange(cfg.max_change_pct !== undefined ? String(cfg.max_change_pct) : "");
    setCPbStopped(cfg.include_stopped !== false);
    setCPbJob(cfg.require_job !== false);
    setCFanSensor(c.type === "fan" ? str(cfg.sensor) : "");
    setCFanMin(c.type === "fan" ? str(cfg.min_rpm) : "");
    setCTempSensor(c.type === "temperature" ? str(cfg.sensor) : "");
    setCTempWarn(c.type === "temperature" ? str(cfg.warn) : "");
    setCTempCrit(c.type === "temperature" ? str(cfg.crit) : "");
  }

  // Task anlegen
  const [tName, setTName] = useState("");
  const [tScript, setTScript] = useState("");
  const [tFreq, setTFreq] = useState("1h");
  const [tDaily, setTDaily] = useState("02:00");
  const [tWeekdays, setTWeekdays] = useState("");
  const [tCollect, setTCollect] = useState(false);
  const addTask = useMutation({
    mutationFn: () =>
      api.post(`/policies/${policy.id}/tasks`, {
        name: tName, script_id: tScript, frequency: tFreq,
        daily_time: tDaily, weekdays: tWeekdays, schedule_type: "", interval_minutes: 0,
        collect_fields: tCollect,
      }),
    onSuccess: () => { onChange(); setTName(""); setTCollect(false); },
  });
  const delTask = useMutation({ mutationFn: (id: string) => api.del(`/tasks/${id}`), onSuccess: onChange });

  // Zuweisung
  const [aType, setAType] = useState<"client" | "site" | "device">("client");
  const [aTarget, setATarget] = useState("");
  const addAssign = useMutation({
    mutationFn: () => api.post(`/policies/${policy.id}/assignments`, { target_type: aType, target_id: aTarget }),
    onSuccess: () => { onChange(); setATarget(""); },
  });
  const delAssign = useMutation({ mutationFn: (id: string) => api.del(`/assignments/${id}`), onSuccess: onChange });

  const scriptName = (sid?: string) => scripts.find((s) => s.id === sid)?.name ?? "—";
  const targets =
    aType === "client" ? (tree?.clients ?? []).map((c) => ({ id: c.id, name: c.name }))
    : aType === "site" ? (tree?.clients ?? []).flatMap((c) => (c.sites ?? []).map((s) => ({ id: s.id, name: `${c.name} › ${s.name}` })))
    : devices.map((d) => ({ id: d.id, name: d.hostname }));
  const targetName = (t: { target_type: string; target_id: string }) =>
    (t.target_type === "client" ? (tree?.clients ?? []).find((c) => c.id === t.target_id)?.name
      : t.target_type === "site" ? (tree?.clients ?? []).flatMap((c) => c.sites ?? []).find((s) => s.id === t.target_id)?.name
      : devices.find((d) => d.id === t.target_id)?.hostname) ?? t.target_id;

  return (
    <>
      <div className="card">
        <div className="page-head" style={{ marginBottom: 0 }}>
          <h2 style={{ margin: 0 }}>{policy.name}</h2>
          <button className="btn danger sm" onClick={async () => await ask(t("Richtlinie löschen?")) && delPolicy.mutate()}>{t("Löschen")}</button>
        </div>
        <div className="tabs" style={{ marginTop: 10, marginBottom: 0 }}>
          {PTABS.map((tb) => (
            <button key={tb.key} className={`tab ${tab === tb.key ? "tab-on" : ""}`} onClick={() => setTab(tb.key)}>
              {t(tb.label)}{counts[tb.key] > 0 && <span className="tab-count">{counts[tb.key]}</span>}
            </button>
          ))}
        </div>
      </div>

      {tab === "checks" && <section className="card">
        <h2>Checks</h2>
        {(policy.checks ?? []).map((c) => (
          <div key={c.id} className={`list-row ${editId === c.id ? "active" : ""}`}>
            <span className="link-strong" style={{ cursor: "pointer" }} title={t("Zum Bearbeiten anklicken")}
              onClick={() => startEditCheck(c)}>{c.name || t(CHECK_TYPES[c.type])}</span>
            <span className="muted small">
              {c.type === "script" ? `Skript: ${scriptName(c.script_id)}`
                : c.type === "http" ? `HTTP: ${c.config?.url ?? ""}${c.config?.expected_status ? ` (=${c.config.expected_status})` : ""}${c.config?.contains ? ` ⊃ "${c.config.contains}"` : ""}`
                : c.type === "tcp" ? `TCP: ${c.config?.host ?? ""}:${c.config?.port ?? ""}`
                : c.type === "ping" ? `Ping: ${c.config?.host ?? ""}`
                : c.type === "ports" ? `${t("Erlaubt")}: ${c.config?.allowed ?? "—"}`
                : c.type === "docker" ? `Docker: ${t(DOCKER_MODES[String(c.config?.mode ?? "running")] ?? "")}${c.config?.name ? ` (${c.config.name})` : c.config?.min !== undefined ? ` (min ${c.config.min})` : c.config?.max !== undefined ? ` (max ${c.config.max})` : ""}`
                : c.type === "smart" || c.type === "bitlocker" || c.type === "reboot" ? t(CHECK_TYPES[c.type])
                : c.type === "av" ? `${t(CHECK_TYPES[c.type])}${c.config?.max_signature_age ? ` (≤${c.config.max_signature_age}d)` : ""}`
                : c.type === "cert" ? `Zertifikat: ${c.config?.host ?? ""}${c.config?.port ? `:${c.config.port}` : ""}${c.config?.min_days ? ` (≥${c.config.min_days}d)` : ""}`
                : c.type === "service" || c.type === "process" ? `${t(CHECK_TYPES[c.type])}: ${c.config?.name ?? "—"}`
                : c.type === "uptime" ? `Uptime ≤ ${c.config?.max_days ?? 30}d`
                : c.type === "compliance" ? `${t("Compliance-Score")} ≥ ${c.config?.min_score ?? 80} %${c.config?.fail_on_high ? ` · ${t("hohe Regeln")}` : ""}`
                : c.type === "fan" ? `${t("Lüfter")}${c.config?.sensor ? ` (${c.config.sensor})` : ""}${c.config?.min_rpm !== undefined ? ` ≥ ${c.config.min_rpm} ${t("U/min")}` : ` · ${t("Stillstand/Alarm")}`}`
                : c.type === "temperature" ? `${t("Temperatur")}${c.config?.sensor ? ` (${c.config.sensor})` : ""}${c.config?.warn !== undefined || c.config?.crit !== undefined
                    ? `${c.config?.warn !== undefined ? ` ⚠ ≥ ${c.config.warn} °C` : ""}${c.config?.crit !== undefined ? ` ✖ ≥ ${c.config.crit} °C` : ""}`
                    : ` · ${t("Chip-Grenzen")}`}`
                : c.type === "proxmox_backup" ? `${t("Proxmox-Backups")} ≤ ${c.config?.max_age_hours ?? 26} h${c.config?.vmids ? ` (${c.config.vmids})` : ""}${c.config?.exclude_vmids ? ` ${t("ohne")} ${c.config.exclude_vmids}` : ""}`
                : c.type === "ad" ? `AD: ${t(AD_MODES[String(c.config?.mode ?? "replication")] ?? "")}${AD_PARAMS[String(c.config?.mode ?? "replication")] && c.config?.[AD_PARAMS[String(c.config?.mode ?? "replication")].key] !== undefined ? ` ≤ ${c.config[AD_PARAMS[String(c.config?.mode ?? "replication")].key]}` : ""}`
                : c.type === "zfs" ? `ZFS: ${t(ZFS_MODES[String(c.config?.mode ?? "health")] ?? "")}${c.config?.pool ? ` (${c.config.pool})` : ""}${c.config?.mode === "capacity" ? ` ≤${c.config?.max ?? 80}%` : ""}`
                : `${t(CHECK_TYPES[c.type])} ${c.config?.threshold ?? ""}`}
              {" · "}{c.severity === "warning" ? t("Warnung") : t("Kritisch")}
              {" · "}{c.frequency ? t(FREQ_LABEL[c.frequency] ?? c.frequency) : t("jeden Checkin")}
              {c.remediation_script_id && <> {" · "}<span title={t("Bei Fehler automatisch ausführen")}>🔧 {scriptName(c.remediation_script_id)}</span></>}
              {c.remediation_proxmox && <> {" · "}<span title={t("Bei Fehler Proxmox-Gast rebooten")}>⟳ {c.remediation_proxmox.type}/{c.remediation_proxmox.vmid}</span></>}
            </span>
            <button className="btn ghost sm" onClick={() => delCheck.mutate(c.id)}>×</button>
          </div>
        ))}
        <form className="inline-form" style={{ marginTop: 10 }} onSubmit={(e) => { e.preventDefault(); addCheck.mutate(); }}>
          <input placeholder={t("Check-Name")} value={cName} onChange={(e) => setCName(e.target.value)} />
          <select value={cType} onChange={(e) => setCType(e.target.value)}>
            {Object.entries(CHECK_TYPES).map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}
          </select>
          {cType === "script" ? (
            <>
              <select value={cScript} onChange={(e) => setCScript(e.target.value)}>
                <option value="">{t("— Skript wählen —")}</option>
                {scripts.map((s) => <option key={s.id} value={s.id}>{s.name} ({s.shell})</option>)}
              </select>
              <select value={cOp} onChange={(e) => setCOp(e.target.value)} title={t("Ausgabe-Vergleich (optional)")}>
                <option value="">{t("Nur Exit-Code")}</option>
                {["<", "<=", ">", ">=", "==", "!="].map((o) => <option key={o} value={o}>{t("Ausgabe")} {o}</option>)}
              </select>
              {cOp && (
                <>
                  <label className="num">{t("Warnung")}<input type="number" value={cWarn} onChange={(e) => setCWarn(e.target.value)} /></label>
                  <label className="num">{t("Fehler")}<input type="number" value={cCrit} onChange={(e) => setCCrit(e.target.value)} /></label>
                </>
              )}
            </>
          ) : cType === "ports" ? (
            <input placeholder={t("Erlaubte Ports, z.B. 22,80,443")} value={cAllowed}
              onChange={(e) => setCAllowed(e.target.value)} style={{ minWidth: 200 }}
              title={t("Öffentlich erreichbare Ports, die nicht in dieser Liste stehen, lösen den Check aus.")} />
          ) : cType === "docker" ? (
            <>
              <select value={cDMode} onChange={(e) => setCDMode(e.target.value)} title={t("Was soll geprüft werden?")}>
                {Object.entries(DOCKER_MODES).map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}
              </select>
              {cDMode === "running" && <label className="num" title={t("Failing, wenn weniger als so viele Container laufen.")}>{t("min")}<input type="number" value={cDMin} onChange={(e) => setCDMin(e.target.value)} /></label>}
              {cDMode === "stopped" && <label className="num" title={t("Failing, wenn mehr als so viele Container gestoppt sind.")}>{t("max")}<input type="number" value={cDMax} onChange={(e) => setCDMax(e.target.value)} /></label>}
              {cDMode === "container" && <input placeholder={t("Container-Name (Teilstring)")} value={cDName} onChange={(e) => setCDName(e.target.value)} style={{ minWidth: 160 }} />}
              {cDMode === "databases" && <>
                <input placeholder={t("Erwartete Datenbanken (kommagetrennt, leer = nur Abfragbarkeit)")} value={cDExpect} onChange={(e) => setCDExpect(e.target.value)} style={{ minWidth: 260 }}
                  title={t("Failing, wenn eine andere Datenbank existiert oder eine erwartete fehlt. Abweichungen zwischen Checkins meldet der Server ohnehin als Vorfall.")} />
                <input placeholder={t("Container-Name (Teilstring, optional)")} value={cDName} onChange={(e) => setCDName(e.target.value)} style={{ minWidth: 160 }} />
              </>}
              {cDMode === "image_age" && <label className="num" title={t("Failing, wenn ein laufender Container ein Image nutzt, das älter als so viele Tage ist.")}>{t("max. Tage")}<input type="number" value={cDMaxDays} onChange={(e) => setCDMaxDays(e.target.value)} /></label>}
            </>
          ) : cType === "av" ? (
            <label className="num" title={t("Failing, wenn die Virensignaturen älter als so viele Tage sind.")}>{t("Signatur max. Tage")}<input type="number" value={cAvAge} onChange={(e) => setCAvAge(e.target.value)} /></label>
          ) : cType === "smart" ? (
            <span className="muted small">{t("Failing, wenn ein Datenträger SMART-Warnung/-Fehler meldet.")}</span>
          ) : cType === "bitlocker" ? (
            <span className="muted small">{t("Failing, wenn ein Volume unverschlüsselt ist.")}</span>
          ) : cType === "cert" ? (
            <>
              <input placeholder={t("Host (z.B. example.com)")} value={cHost} onChange={(e) => setCHost(e.target.value)} style={{ minWidth: 180 }} />
              <label className="num">Port<input type="number" placeholder="443" value={cPort} onChange={(e) => setCPort(e.target.value)} /></label>
              <label className="num" title={t("Failing, wenn das Zertifikat in weniger als so vielen Tagen abläuft.")}>{t("min. Tage")}<input type="number" value={cCertDays} onChange={(e) => setCCertDays(e.target.value)} /></label>
            </>
          ) : cType === "service" || cType === "process" ? (
            <input placeholder={cType === "service" ? t("Dienst-Name (Teilstring)") : t("Prozess-Name (Teilstring)")} value={cSvcName} onChange={(e) => setCSvcName(e.target.value)} style={{ minWidth: 180 }} />
          ) : cType === "compliance" ? (
            <>
              <label className="num">{t("Mindest-Score (%)")}<input type="number" min={0} max={100} value={cMinScore} onChange={(e) => setCMinScore(e.target.value)} /></label>
              <label className="chip"><input type="checkbox" checked={cFailOnHigh} onChange={(e) => setCFailOnHigh(e.target.checked)} /> {t("auch bei fehlgeschlagener Regel mit Schwere „hoch“")}</label>
            </>
          ) : cType === "uptime" ? (
            <label className="num" title={t("Failing, wenn die Uptime länger als so viele Tage ist (Neustart überfällig).")}>{t("max. Tage")}<input type="number" value={cUpDays} onChange={(e) => setCUpDays(e.target.value)} /></label>
          ) : cType === "ad" ? (
            <>
              <select value={cAdMode} onChange={(e) => { setCAdMode(e.target.value); setCAdParam(AD_PARAMS[e.target.value]?.def ?? ""); }} title={t("Was soll geprüft werden?")}>
                {Object.entries(AD_MODES).map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}
              </select>
              {AD_PARAMS[cAdMode] && <label className="num" title={t(AD_PARAMS[cAdMode].tip)}>{t(AD_PARAMS[cAdMode].label)}<input type="number" min={1} value={cAdParam} onChange={(e) => setCAdParam(e.target.value)} /></label>}
              <span className="muted small">{t("Windows-DCs und Samba-AD; auf anderen Geräten „unbekannt“.")}</span>
            </>
          ) : cType === "zfs" ? (
            <>
              <select value={cZfsMode} onChange={(e) => setCZfsMode(e.target.value)} title={t("Was soll geprüft werden?")}>
                {Object.entries(ZFS_MODES).map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}
              </select>
              <input placeholder={t("Pool-Name (optional, leer = alle)")} value={cZfsPool} onChange={(e) => setCZfsPool(e.target.value)} style={{ minWidth: 160 }} />
              {cZfsMode === "capacity" && <label className="num" title={t("Failing, wenn die Belegung eines Pools diesen Prozentwert überschreitet.")}>{t("max %")}<input type="number" value={cZfsMax} onChange={(e) => setCZfsMax(e.target.value)} /></label>}
            </>
          ) : cType === "fan" ? (
            <>
              <input placeholder={t("Lüfter enthält (z. B. cpu – leer = alle)")} value={cFanSensor}
                onChange={(e) => setCFanSensor(e.target.value)} style={{ minWidth: 200 }} />
              <label className="num" title={t("Failing unter dieser Drehzahl. Leer = nur bei Stillstand, Alarm oder unter dem Minimum des Chips.")}>
                {t("min. U/min")}<input type="number" min={0} value={cFanMin} onChange={(e) => setCFanMin(e.target.value)} />
              </label>
            </>
          ) : cType === "temperature" ? (
            <>
              <input placeholder={t("Sensor enthält (z. B. cpu, nvme – leer = alle)")} value={cTempSensor}
                onChange={(e) => setCTempSensor(e.target.value)} style={{ minWidth: 220 }} />
              <label className="num" title={t("Warnung ab dieser Temperatur. Leer = Warnschwelle, die der Chip meldet.")}>
                {t("Warnung °C")}<input type="number" placeholder={t("Chip")} value={cTempWarn} onChange={(e) => setCTempWarn(e.target.value)} />
              </label>
              <label className="num" title={t("Failing ab dieser Temperatur. Leer = kritische Schwelle, die der Chip meldet.")}>
                {t("kritisch °C")}<input type="number" placeholder={t("Chip")} value={cTempCrit} onChange={(e) => setCTempCrit(e.target.value)} />
              </label>
            </>
          ) : cType === "proxmox_backup" ? (
            <>
              <label className="num" title={t("Failing, wenn das letzte Backup eines Gasts älter ist, der letzte Lauf fehlschlug oder es gar keins gibt.")}>
                {t("max. Alter (h)")}<input type="number" min={1} value={cPbAge} onChange={(e) => setCPbAge(e.target.value)} />
              </label>
              <input placeholder={t("Nur VMIDs (leer = alle)")} value={cPbVmids} onChange={(e) => setCPbVmids(e.target.value)} style={{ minWidth: 150 }} />
              <input placeholder={t("VMIDs ausnehmen")} value={cPbExclude} onChange={(e) => setCPbExclude(e.target.value)} style={{ minWidth: 130 }} />
              <label className="num" title={t("Failing, wenn sich das letzte Backup eines Gasts stärker geändert hat (nur bei inkrementellen Backups auf einen Proxmox Backup Server bekannt). Plötzlich viel Änderung kann z. B. auf Verschlüsselung durch Ransomware hindeuten. Leer = aus.")}>
                {t("max. Änderung (%)")}<input type="number" min={1} max={100} value={cPbChange} placeholder="—" onChange={(e) => setCPbChange(e.target.value)} />
              </label>
              <label className="chip" title={t("Auch ausgeschaltete Gäste müssen ein aktuelles Backup haben.")}>
                <input type="checkbox" checked={cPbStopped} onChange={(e) => setCPbStopped(e.target.checked)} /> {t("gestoppte mitprüfen")}
              </label>
              <label className="chip" title={t("Failing, wenn ein Gast in keinem Backup-Job von Proxmox steckt.")}>
                <input type="checkbox" checked={cPbJob} onChange={(e) => setCPbJob(e.target.checked)} /> {t("Backup-Job verlangen")}
              </label>
              <span className="muted small">{t("Abschalten, wenn die Sicherung über den Backup-Bereich von Roster läuft statt über Proxmox-Jobs.")}</span>
            </>
          ) : cType === "reboot" ? (
            <span className="muted small">{t("Failing, wenn ein Neustart aussteht.")}</span>
          ) : isNetCheck(cType) ? (
            <>
              {cType === "http" ? (
                <>
                  <input placeholder={t("URL (z.B. example.com)")} value={cUrl} onChange={(e) => setCUrl(e.target.value)} style={{ minWidth: 180 }} />
                  <label className="num">{t("Status")}<input type="number" placeholder="2xx" value={cExpected} onChange={(e) => setCExpected(e.target.value)} /></label>
                  <input placeholder={t("Enthält Text (optional)")} value={cContains} onChange={(e) => setCContains(e.target.value)} style={{ minWidth: 160 }}
                    title={t("Der Check schlägt fehl, wenn der Seiteninhalt diesen Text nicht enthält.")} />
                </>
              ) : (
                <>
                  <input placeholder={t("Host / IP")} value={cHost} onChange={(e) => setCHost(e.target.value)} />
                  {cType === "tcp" && <label className="num">{t("Port")}<input type="number" value={cPort} onChange={(e) => setCPort(e.target.value)} /></label>}
                </>
              )}
              <label className="num" title={t("Warnung ab Antwortzeit (ms), optional")}>{t("Warn ms")}<input type="number" value={cWarn} onChange={(e) => setCWarn(e.target.value)} /></label>
              <label className="num" title={t("Fehler ab Antwortzeit (ms), optional")}>{t("Fehler ms")}<input type="number" value={cCrit} onChange={(e) => setCCrit(e.target.value)} /></label>
            </>
          ) : (
            <label className="num">{t("Schwelle")}<input type="number" value={cThreshold} onChange={(e) => setCThreshold(+e.target.value)} /></label>
          )}
          {!(cType === "script" && cOp) && (
            <select value={cSeverity} onChange={(e) => setCSeverity(e.target.value as "warning" | "critical")}>
              <option value="critical">{t("Kritisch")}</option>
              <option value="warning">{t("Warnung")}</option>
            </select>
          )}
          <select value={cFreq} onChange={(e) => setCFreq(e.target.value)} title={t("Häufigkeit")}>
            <option value="">{t("Jeden Checkin")}</option>
            {FREQ.map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}
          </select>
          <select value={cRemediation} onChange={(e) => setCRemediation(e.target.value)} title={t("Remediation: Skript bei Fehler automatisch ausführen")}>
            <option value="">{t("— keine Remediation —")}</option>
            {scripts.map((s) => <option key={s.id} value={s.id}>🔧 {s.name}</option>)}
          </select>
          {(proxHosts ?? []).length > 0 && (
            <>
              <select value={cProxHost} onChange={(e) => { setCProxHost(e.target.value); setCProxGuest(""); }} title={t("Proxmox-Remediation: Gast bei Fehler rebooten")}>
                <option value="">{t("— kein Proxmox-Reboot —")}</option>
                {(proxHosts ?? []).map((h) => <option key={h.id} value={h.id}>⟳ {h.name || h.base_url}</option>)}
              </select>
              {cProxHost && (
                <select value={cProxGuest} onChange={(e) => setCProxGuest(e.target.value)} title={t("Zu rebootender Gast")}>
                  <option value="">{t("— Gast wählen —")}</option>
                  {(proxGuests ?? []).map((g) => <option key={`${g.type}:${g.vmid}`} value={`${g.type}:${g.vmid}`}>{g.vmid} {g.name} ({g.node})</option>)}
                </select>
              )}
            </>
          )}
          <button className="btn primary" type="submit">{editId ? t("Speichern") : "+ " + t("Check")}</button>
          {editId && <button className="btn ghost" type="button" onClick={resetCheckForm}>{t("Abbrechen")}</button>}
        </form>
      </section>}

      {tab === "backups" && <BackupSection policy={policy} scripts={scripts} devices={devices} />}

      {tab === "notifications" && <NotificationSection policy={policy} />}

      {tab === "security" && <SecuritySection policy={policy} devices={devices} />}

      {tab === "tasks" && <section className="card">
        <h2>{t("Tasks (geplante Skripte)")}</h2>
        {(policy.tasks ?? []).map((t) => (
          <div key={t.id} className="list-row">
            <span className="link-strong">{t.name}</span>
            <span className="muted small">
              Skript: {scriptName(t.script_id)} · {taskScheduleLabel(t)}
            </span>
            <button className="btn ghost sm" onClick={() => delTask.mutate(t.id)}>×</button>
          </div>
        ))}
        <form className="inline-form" style={{ marginTop: 10 }} onSubmit={(e) => { e.preventDefault(); if (tScript) addTask.mutate(); }}>
          <input placeholder={t("Task-Name")} value={tName} onChange={(e) => setTName(e.target.value)} />
          <select value={tScript} onChange={(e) => setTScript(e.target.value)}>
            <option value="">{t("— Skript wählen —")}</option>
            {scripts.map((s) => <option key={s.id} value={s.id}>{s.name} ({s.shell})</option>)}
          </select>
          <select value={tFreq} onChange={(e) => setTFreq(e.target.value)} title="Häufigkeit">
            {FREQ.map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}
          </select>
          {isCalendar(tFreq) && (
            <>
              <label className="num">{t("Uhrzeit")}<input type="time" value={tDaily} onChange={(e) => setTDaily(e.target.value)} /></label>
              {/* Ohne zentrale Zeitzone rechnet jeder Agent in seiner eigenen Systemzeit. */}
              <span className="muted small" title={t("Einzustellen unter Einstellungen → Allgemein → Zeitzone.")}>
                {tz ? `(${tz})` : t("(Systemzeit des Geräts)")}
              </span>
            </>
          )}
          {tFreq === "weekly" && (
            <input style={{ width: 130 }} placeholder={t("Wochentage 1,3,5")} value={tWeekdays} onChange={(e) => setTWeekdays(e.target.value)} />
          )}
          <label className="chip" title={t("JSON-Ausgabe in benutzerdefinierte Felder übernehmen")}>
            <input type="checkbox" checked={tCollect} onChange={(e) => setTCollect(e.target.checked)} /> Felder aus JSON
          </label>
          <button className="btn primary" type="submit">+ {t("Task")}</button>
        </form>
      </section>}

      {tab === "assignments" && <section className="card">
        <h2>{t("Zuweisungen")}</h2>
        {(policy.assignments ?? []).map((a) => (
          <div key={a.id} className="list-row">
            <span className="badge badge-unknown">{a.target_type}</span>
            <span className="link-strong">{targetName(a)}</span>
            <button className="btn ghost sm" onClick={() => delAssign.mutate(a.id)}>×</button>
          </div>
        ))}
        <form className="inline-form" style={{ marginTop: 10 }} onSubmit={(e) => { e.preventDefault(); if (aTarget) addAssign.mutate(); }}>
          <select value={aType} onChange={(e) => { setAType(e.target.value as "client" | "site" | "device"); setATarget(""); }}>
            <option value="client">{t("Client")}</option>
            <option value="site">{t("Standort")}</option>
            <option value="device">{t("Gerät")}</option>
          </select>
          <select value={aTarget} onChange={(e) => setATarget(e.target.value)}>
            <option value="">{t("— Ziel wählen —")}</option>
            {targets.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </select>
          <button className="btn primary" type="submit">+ {t("Zuweisen")}</button>
        </form>
      </section>}
    </>
  );
}
