import { FormEvent, useEffect, useRef, useState } from "react";
import { ApiTokens } from "../components/ApiTokens";
import { LifecycleImport, WarrantySettings } from "../components/LifecycleEditor";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../api";
import { useI18n } from "../i18n";
import { TRIGGER_LABEL } from "../components/SecuritySection";
import { BlockDurationSelect } from "../components/IncidentActions";
import { useAuth } from "../auth";
import { ExternalAuthSettings } from "../components/ExternalAuthSettings";
import { SelfBackupSettings } from "../components/SelfBackupSettings";
import { ProxmoxPanel } from "../components/ProxmoxPanel";
import { PBSSettings } from "../components/PBSSettings";
import { relTime } from "../components/StatusBadge";
import type { AlertChannel, AlertProvider, AlertsResponse, AuditEntry, ChannelScope, ClientTree, CustomField, CustomFieldType, CustomRole, DeployPackage, Device, EnrollmentToken, GeneralSettings, MaintenanceWindow, ProxmoxGuest, ProxmoxHost, ReportSchedule, User, SecuritySettings, IncidentKindInfo, ThreatStatus } from "../types";
import { ask, notify } from "../dialogs";
import { EnrollWatcher } from "../components/EnrollWatcher";

// SettingsArea sind die Bereiche der (nach Themen gegliederten) Einstellungen.
export type SettingsArea = "general" | "users" | "notify" | "devices" | "downloads" | "security" | "secmon";

// settingsAreas definiert Reihenfolge, Label, Sichtbarkeit und Inhalt je Bereich.
function useSettingsAreas() {
  const { t } = useI18n();
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";
  const canOperate = isAdmin || user?.role === "technician";
  return [
    { key: "general" as const, label: t("Allgemein"), adminOnly: false,
      render: () => <><Timezone /><AgentNetwork />{isAdmin && <SelfBackupSettings />}</> },
    { key: "users" as const, label: t("Benutzer & Rollen"), adminOnly: true,
      render: () => <><Users /><ExternalAuthSettings /><Roles /><Tokens /></> },
    { key: "notify" as const, label: t("Benachrichtigungen"), adminOnly: false,
      render: () => <><Alerts /><EolSettings /><WarrantySettings /><Reports /></> },
    { key: "devices" as const, label: t("Geräte-Verwaltung"), adminOnly: false,
      render: () => <><Maintenance /><CustomFields />{canOperate && <LifecycleImport />}<SoftwarePackages /><Proxmox /><PBSSettings /></> },
    { key: "downloads" as const, label: t("Downloads"), adminOnly: false,
      render: () => <Downloads /> },
    { key: "secmon" as const, label: t("Sicherheitsüberwachung"), adminOnly: true,
      render: () => <SecurityMonitoring /> },
    { key: "security" as const, label: t("Sicherheit & Protokoll"), adminOnly: false,
      render: () => <><TwoFactor />{isAdmin && <TerminalReauthSettings />}<ApiTokens /><AuditLog /></> },
  ];
}

export function Settings({ initialArea, onArea }: { initialArea?: SettingsArea; onArea?: (a: SettingsArea) => void }) {
  const { t } = useI18n();
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";
  const areas = useSettingsAreas().filter((a) => isAdmin || !a.adminOnly);
  const [area, setArea] = useState<SettingsArea>(
    initialArea && areas.some((a) => a.key === initialArea) ? initialArea : (areas[0]?.key ?? "notify"),
  );
  const current = areas.find((a) => a.key === area) ?? areas[0];
  // Beim Wechsel des Bereichs an den Anfang springen (im Fenster scrollt .modal-body).
  const root = useRef<HTMLDivElement>(null);
  const choose = (key: SettingsArea) => {
    setArea(key);
    onArea?.(key);
    const scroller = root.current?.closest(".modal-body");
    if (scroller) scroller.scrollTop = 0; else window.scrollTo(0, 0);
  };

  return (
    <div ref={root} className="page settings-page">
      <header className="page-head"><h1>{t("Einstellungen")}</h1></header>
      <div className="settings-layout">
        <nav className="settings-nav">
          {areas.map((a) => (
            <button key={a.key} className={`settings-nav-item ${a.key === area ? "active" : ""}`} onClick={() => choose(a.key)}>
              {a.label}
            </button>
          ))}
        </nav>
        <div className="settings-content">{current?.render()}</div>
      </div>
    </div>
  );
}

// Timezone stellt die Zeitzone ein, in der ALLE Zeitpläne gerechnet werden: die
// serverseitig geplanten Backups und die Tasks/Checks, die der Agent selbst plant. Ohne
// sie rechnet jedes Gerät in seiner eigenen Systemzeit – „täglich 02:00" bedeutet dann
// auf jedem Rechner einen anderen Moment.
function Timezone() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const [value, setValue] = useState<string | null>(null);
  const [err, setErr] = useState("");
  const { data } = useQuery<GeneralSettings>({
    queryKey: ["settings", "general"],
    queryFn: () => api.get("/settings/general"),
  });
  const save = useMutation({
    mutationFn: (timezone: string) => api.put("/settings/general", { timezone }),
    onSuccess: () => { setValue(null); setErr(""); qc.invalidateQueries({ queryKey: ["settings", "general"] }); },
    onError: (e: Error) => setErr(e.message),
  });

  // Die Zonenliste bringt der Browser mit (Intl) – keine eigene Tabelle nötig. Die
  // TS-Lib dieses Projekts kennt supportedValuesOf noch nicht, daher der enge Cast.
  const intl = Intl as typeof Intl & { supportedValuesOf?: (key: string) => string[] };
  const zones: string[] = intl.supportedValuesOf?.("timeZone") ?? [];
  const current = value ?? data?.timezone ?? "";
  const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone;

  return (
    <section className="card">
      <h2>{t("Zeitzone")}</h2>
      <p className="muted small">
        {t("Gilt für alle Zeitpläne: Backup-Einträge (plant der Server) und Tasks/Checks mit fester Uhrzeit (plant der Agent). Ohne Einstellung rechnet jedes Gerät in seiner eigenen Systemzeit.")}
      </p>
      <div className="inline-form">
        <select value={current} onChange={(e) => setValue(e.target.value)} style={{ minWidth: 260 }}>
          <option value="">{t("— Systemzeit des jeweiligen Geräts —")}</option>
          {zones.map((z) => <option key={z} value={z}>{z}</option>)}
          {current && !zones.includes(current) && <option value={current}>{current}</option>}
        </select>
        <button className="btn primary" disabled={value === null || save.isPending} onClick={() => save.mutate(current)}>
          {t("Speichern")}
        </button>
        {value !== null && <button className="btn ghost" onClick={() => { setValue(null); setErr(""); }}>{t("Abbrechen")}</button>}
        {err && <span className="error small">{err}</span>}
      </div>
      <p className="muted small" style={{ marginTop: 8 }}>
        {t("Serverzeit jetzt")}: {data?.server_now ? new Date(data.server_now).toLocaleString() : "—"}
        {data?.effective ? ` · ${t("wirksam")}: ${data.effective}` : ""}
        {browserZone ? ` · ${t("dieser Browser")}: ${browserZone}` : ""}
      </p>
      <p className="muted small">
        {t("Achtung: Nach dem Umstellen laufen bestehende Tasks mit fester Uhrzeit zu einem anderen Zeitpunkt als bisher. Agenten älter als 0.16.0 planen weiter in ihrer eigenen Systemzeit.")}
      </p>
    </section>
  );
}

// SecurityMonitoring: Schwellwerte der Anmeldungs-Überwachung und Schranken der
// automatischen Reaktion (Never-Block, Cooldown).
const SEVERITY_WORD: Record<string, string> = { info: "Info", warning: "Warnung", critical: "kritisch" };

function SecurityMonitoring() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery<SecuritySettings>({ queryKey: ["settings", "security"], queryFn: () => api.get("/settings/security") });
  const [draft, setDraft] = useState<SecuritySettings | null>(null);
  const [err, setErr] = useState("");
  const cur: SecuritySettings = draft ?? data ?? { bf_threshold: 10, bf_window_min: 10, new_ip_alert: true, new_ip_ignore_private: false, learn_days: 7, never_block: [], response_cooldown_min: 30,
    invalid_user_max: 5, scan_threshold: 20, scan_distinct: 5, auto_block: false, auto_block_minutes: 10080, fleet_block: false, subnet_ips: 0, block_private: false, severity: {}, threat_enabled: true, threat_block: true, threat_feeds: [], threat_block_minutes: 10080, portscan_ports: 10, process_allow: [] };
  const { data: threatStatus } = useQuery<ThreatStatus>({ queryKey: ["threat-status"], queryFn: () => api.get("/security/threat") });
  const { data: kinds } = useQuery<IncidentKindInfo[]>({ queryKey: ["incident-kinds"], queryFn: () => api.get("/security/kinds"), staleTime: 600000 });
  const save = useMutation({
    mutationFn: (v: SecuritySettings) => api.put("/settings/security", v),
    onSuccess: () => { setDraft(null); setErr(""); qc.invalidateQueries({ queryKey: ["settings", "security"] }); },
    onError: (e: Error) => setErr(e.message),
  });
  const upd = (patch: Partial<SecuritySettings>) => setDraft({ ...cur, ...patch });
  return (
    <section className="card">
      <h2>{t("Sicherheitsüberwachung")}</h2>
      <p className="muted small">{t("Gilt für alle Geräte, deren Richtlinie „Anmeldungen überwachen“ aktiviert hat. Brute-Force zählt fehlgeschlagene Anmeldungen je Quell-IP im Zeitfenster; „neue Quell-IP“ meldet die erste erfolgreiche Anmeldung eines Benutzers von einer bisher unbekannten Adresse (nach der Lernphase).")}</p>
      <div className="form-col" style={{ maxWidth: 560 }}>
        <div className="inline-form">
          <label className="num">{t("Brute-Force: Fehlversuche")}<input type="number" min={2} max={1000} value={cur.bf_threshold} onChange={(e) => upd({ bf_threshold: Number(e.target.value) })} style={{ width: 80 }} /></label>
          <label className="num">{t("im Zeitfenster (Min.)")}<input type="number" min={1} max={1440} value={cur.bf_window_min} onChange={(e) => upd({ bf_window_min: Number(e.target.value) })} style={{ width: 80 }} /></label>
        </div>
        <div className="inline-form">
          <label className="num" title={t("Verteilte, langsame Angriffe: Versuche mit nicht existierenden Benutzernamen gelten unabhängig vom Zeitfenster ab dieser Zahl in 24 h als Brute-Force.")}>{t("Unbekannte Benutzer: Brute-Force ab … Versuchen in 24 h (0 = aus)")}<input type="number" min={0} max={1000} value={cur.invalid_user_max} onChange={(e) => upd({ invalid_user_max: Number(e.target.value) })} style={{ width: 80 }} /></label>
          <label className="num" title={t("Verdächtige Anfragen aus Log-Quellen (Scanner-Pfade, kaputte Anfragen) je Quell-IP im Zeitfenster bis zum Vorfall „Angriffsmuster“.")}>{t("Angriffsmuster: verdächtige Anfragen im Zeitfenster")}<input type="number" min={2} max={10000} value={cur.scan_threshold} onChange={(e) => upd({ scan_threshold: Number(e.target.value) })} style={{ width: 80 }} /></label>
          <label className="num" title={t("Erst ab so vielen verschiedenen Pfaden gilt es als Scan. Ein Scanner probiert viele Pfade; ein Mail-Client, der Autodiscover sucht, immer dieselben – der löst dann keine Sperre aus. 1 = jede Wiederholung zählt.")}>{t("… davon verschiedene Pfade (mindestens)")}<input type="number" min={1} max={100} value={cur.scan_distinct ?? 5} onChange={(e) => upd({ scan_distinct: Number(e.target.value) })} style={{ width: 80 }} /></label>
          <label className="num" title={t("Firewall-Drops (Log-Quelle „Firewall-Drops“) auf so viele verschiedene Zielports je Quell-IP im Zeitfenster gelten als Portscan.")}>{t("Portscan: verschiedene Zielports im Zeitfenster")}<input type="number" min={2} max={1000} value={cur.portscan_ports ?? 10} onChange={(e) => upd({ portscan_ports: Number(e.target.value) })} style={{ width: 80 }} /></label>
        </div>
        <h3 className="muted small" style={{ marginTop: 10 }}>{t("Automatische Sperre")}</h3>
        <p className="muted small">{t("Sperrt die Quell-IP bei Brute-Force, Anmeldung nach Brute-Force und Angriffsmuster auf jedem überwachten Gerät – ohne Regel in der Richtlinie und ohne Klick. Eine Active-Response-Regel der Richtlinie hat Vorrang. Die Sperre greift auch für Verkehr zu Docker-Containern.")}</p>
        <div className="inline-form">
          <label className="chip"><input type="checkbox" checked={cur.auto_block} onChange={(e) => upd({ auto_block: e.target.checked })} /> {t("Angreifer-IPs automatisch sperren")}</label>
          <label className="num" style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>{t("Sperrdauer")}<BlockDurationSelect value={cur.auto_block_minutes} onChange={(m) => upd({ auto_block_minutes: m })} /></label>
        </div>
        <div className="inline-form">
          <label className="chip" title={t("Eine IP, die auf einem Gerät auffällt, wird auf allen Geräten gesperrt, deren Richtlinie Anmeldungen überwacht oder Log-Quellen liest.")}><input type="checkbox" checked={cur.fleet_block} onChange={(e) => upd({ fleet_block: e.target.checked })} /> {t("auf allen überwachten Geräten sperren (Flotte)")}</label>
          <label className="chip" title={t("Standardmäßig werden private und interne Adressen (10/8, 172.16/12, 192.168/16, Docker-Netze, fd00::/7) nie automatisch gesperrt – dahinter steckt meist ein Reverse-Proxy oder das eigene LAN, und die Sperre würde den eigenen Dienst treffen.")}><input type="checkbox" checked={cur.block_private} onChange={(e) => upd({ block_private: e.target.checked })} /> {t("auch private/interne Adressen automatisch sperren (nicht empfohlen)")}</label>
          <label className="num" title={t("Kommen in 24 h mehrere auffällige IPs aus demselben /24-Netz, wird statt der einzelnen IP das ganze Netz gesperrt (nie, wenn eine Nie-sperren-Adresse darin liegt).")}>{t("ganzes /24-Netz sperren ab … auffälligen IPs (0 = aus)")}<input type="number" min={0} max={254} value={cur.subnet_ips} onChange={(e) => upd({ subnet_ips: Number(e.target.value) })} style={{ width: 80 }} /></label>
        </div>
        <div className="inline-form">
          <label className="chip"><input type="checkbox" checked={cur.new_ip_alert} onChange={(e) => upd({ new_ip_alert: e.target.checked })} /> {t("Anmeldung von neuer Quell-IP melden")}</label>
          <label className="chip"><input type="checkbox" checked={cur.new_ip_ignore_private} onChange={(e) => upd({ new_ip_ignore_private: e.target.checked })} /> {t("private Adressen dabei ignorieren")}</label>
          <label className="num">{t("Lernphase (Tage)")}<input type="number" min={0} max={365} value={cur.learn_days} onChange={(e) => upd({ learn_days: Number(e.target.value) })} style={{ width: 80 }} /></label>
        </div>
        <label className="field"><span>{t("Nie sperren (Active Response) – IPs/CIDRs, kommagetrennt, z. B. 192.168.1.0/24, 10.0.0.5")}</span>
          <input value={cur.never_block.join(", ")} onChange={(e) => upd({ never_block: e.target.value.split(",").map((x) => x.trim()).filter(Boolean) })} placeholder="192.168.0.0/16" />
        </label>
        <label className="field"><span>{t("Erlaubte Prozesse und Skripte – ein Textstück je Zeile, z. B. Skriptpfad oder Teil der Befehlszeile")}</span>
          <textarea className="notes-input" rows={3} value={(cur.process_allow ?? []).join("\n")}
            onChange={(e) => upd({ process_allow: e.target.value.split("\n") })}
            placeholder={"C:\\Scripts\\backup-check.ps1\nnet localgroup administrators"} />
          <span className="muted small">{t("„Verdächtiger Prozess“ und „Verdächtiges PowerShell-Skript“ werden nicht gemeldet, wenn die Meldung eines dieser Textstücke enthält (Groß-/Kleinschreibung egal). Gilt für alle Geräte, ab dem nächsten Ereignis.")}</span>
        </label>
        <h3 className="muted small" style={{ marginTop: 10 }}>{t("Bedrohungsdaten")}</h3>
        <p className="muted small">{t("Der Server lädt täglich öffentliche Blocklisten (Spamhaus DROP, blocklist.de, Feodo Tracker, CINS Army, Tor-Exit-Nodes). Quell-IPs daraus werden markiert und erzeugen beim ersten Fehlversuch oder Scan-Treffer den Vorfall „Bekannte Angriffsquelle“.")}</p>
        <div className="inline-form">
          <label className="chip"><input type="checkbox" checked={cur.threat_enabled} onChange={(e) => upd({ threat_enabled: e.target.checked })} /> {t("Blocklisten abgleichen")}</label>
          <label className="chip" title={t("Unabhängig von Schwellwerten und von der allgemeinen Flottensperre; Nie-sperren-Liste und private Adressen bleiben ausgenommen.")}><input type="checkbox" checked={cur.threat_block} disabled={!cur.threat_enabled} onChange={(e) => upd({ threat_block: e.target.checked })} /> {t("gelistete IPs beim ersten Ereignis auf allen überwachten Geräten sperren")}</label>
          <label className="num" style={{ display: "inline-flex", alignItems: "center", gap: 6 }} title={t("Bekannte Angriffsquellen dürfen länger gesperrt bleiben: jede erneute Sperre nach Ablauf kostet je Gerät einen Befehl und einen Eintrag – bei 24 Stunden sind das sechsstellige Zeilenzahlen am Tag.")}>{t("Sperrdauer gelisteter IPs")}<BlockDurationSelect value={cur.threat_block_minutes ?? 10080} onChange={(m) => upd({ threat_block_minutes: m })} /></label>
        </div>
        <div className="inline-form">
          {(threatStatus?.feeds ?? []).map((f) => {
            const all = (cur.threat_feeds ?? []).length === 0;
            const on = all || cur.threat_feeds.includes(f.id);
            return <label key={f.id} className="chip" title={f.url}><input type="checkbox" checked={on} disabled={!cur.threat_enabled} onChange={(e) => {
              const ids = all ? (threatStatus?.feeds ?? []).map((x) => x.id) : [...cur.threat_feeds];
              const next = e.target.checked ? [...new Set([...ids, f.id])] : ids.filter((x) => x !== f.id);
              upd({ threat_feeds: next.length === (threatStatus?.feeds ?? []).length ? [] : next });
            }} /> {f.name}</label>;
          })}
        </div>
        <h3 className="muted small" style={{ marginTop: 10 }}>{t("Schweregrad je Vorfallsart")}</h3>
        <p className="muted small">{t("Überschreibt den Standard. „Info“ unterdrückt die Benachrichtigung, die automatische Reaktion läuft trotzdem. Die MITRE-ATT&CK-Techniken erscheinen an jedem Vorfall.")}</p>
        <table className="table small">
          <thead><tr><th>{t("Vorfallsart")}</th><th>{t("Standard")}</th><th>{t("Schweregrad")}</th><th>ATT&CK</th></tr></thead>
          <tbody>
            {(kinds ?? []).map((k) => (
              <tr key={k.kind}>
                <td>{t(TRIGGER_LABEL[k.kind] ?? k.kind)}</td>
                <td className="muted">{t(SEVERITY_WORD[k.default_severity])}</td>
                <td><select value={cur.severity?.[k.kind] ?? ""} onChange={(e) => upd({ severity: { ...(cur.severity ?? {}), [k.kind]: e.target.value } })}>
                  <option value="">{t("Standard")}</option>
                  <option value="info">{t("Info")}</option>
                  <option value="warning">{t("Warnung")}</option>
                  <option value="critical">{t("kritisch")}</option>
                </select></td>
                <td className="muted mono">{k.techniques.map((m) => m.id).join(", ")}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <div className="inline-form">
          <label className="num">{t("Cooldown automatischer Reaktionen (Min.)")}<input type="number" min={0} max={10080} value={cur.response_cooldown_min} onChange={(e) => upd({ response_cooldown_min: Number(e.target.value) })} style={{ width: 80 }} /></label>
          <button className="btn primary" disabled={draft === null || save.isPending} onClick={() => save.mutate(cur)}>{t("Speichern")}</button>
          {draft !== null && <button className="btn ghost" onClick={() => { setDraft(null); setErr(""); }}>{t("Abbrechen")}</button>}
        </div>
        {err && <p className="error small">{err}</p>}
      </div>
    </section>
  );
}

// AgentNetwork: Ersatzadressen und Ersatz-DNS-Server, über die Agents den Server
// erreichen, wenn die Hauptadresse oder der DNS des Systems ausfällt.
function AgentNetwork() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery<{ fallback_addresses: string[]; fallback_dns: string[] }>({
    queryKey: ["settings", "agent-network"], queryFn: () => api.get("/settings/agent-network"),
  });
  const [addrs, setAddrs] = useState<string | null>(null);
  const [dns, setDns] = useState<string | null>(null);
  const [msg, setMsg] = useState("");
  const lines = (s: string) => s.split(/[\n,]/).map((x) => x.trim()).filter(Boolean);
  const curAddrs = addrs ?? (data?.fallback_addresses ?? []).join("\n");
  const curDns = dns ?? (data?.fallback_dns ?? []).join("\n");
  const save = useMutation({
    mutationFn: () => api.put("/settings/agent-network", { fallback_addresses: lines(curAddrs), fallback_dns: lines(curDns) }),
    onSuccess: () => { setAddrs(null); setDns(null); setMsg(t("Gespeichert – die Agents übernehmen es beim nächsten Checkin.")); qc.invalidateQueries({ queryKey: ["settings", "agent-network"] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  return (
    <section className="card">
      <h2>{t("Agent-Verbindung (Ausfallsicherheit)")}</h2>
      <p className="muted small">{t("Fällt die Hauptadresse des Servers aus oder kann der DNS des Geräts sie nicht auflösen, versucht der Agent zuerst die Ersatz-DNS-Server und dann die weiteren Adressen. Die Agents merken sich die Einträge, damit sie auch beim Ausfall greifen. Das Zertifikat wird bei IP-Adressen gegen den Hauptnamen geprüft – die Adresse muss also denselben Roster-Server mit demselben Zertifikat erreichen.")}</p>
      <div className="form-grid" style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))", gap: 14 }}>
        <label>{t("Weitere Server-Adressen")}
          <textarea rows={3} value={curAddrs} onChange={(e) => setAddrs(e.target.value)} placeholder={"192.168.1.10\nbackup.example.com:8443"} />
          <span className="muted small">{t("Eine je Zeile: IP, Hostname oder URL, optional mit Port (sonst der Port der Hauptadresse).")}</span>
        </label>
        <label>{t("Ersatz-DNS-Server")}
          <textarea rows={3} value={curDns} onChange={(e) => setDns(e.target.value)} placeholder={"192.168.1.1\n1.1.1.1"} />
          <span className="muted small">{t("Eine IP je Zeile, optional mit Port (Standard 53).")}</span>
        </label>
      </div>
      <div className="inline-form" style={{ marginTop: 10 }}>
        <button className="btn primary" disabled={(addrs === null && dns === null) || save.isPending} onClick={() => { setMsg(""); save.mutate(); }}>{t("Speichern")}</button>
        {msg && <span className="muted small">{msg}</span>}
      </div>
      <p className="muted small" style={{ marginTop: 8 }}>{t("Gilt ab Agent 0.46.0.")}</p>
    </section>
  );
}

// TerminalReauthSettings: vor dem Öffnen eines Terminals (läuft als SYSTEM/root) erneut
// mit 2FA-Code bzw. Passwort bestätigen; gilt dann einige Minuten (#53).
function TerminalReauthSettings() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery<GeneralSettings>({ queryKey: ["settings", "general"], queryFn: () => api.get("/settings/general") });
  const [mins, setMins] = useState<number | null>(null);
  const [msg, setMsg] = useState("");
  const save = useMutation({
    mutationFn: (body: { terminal_reauth?: boolean; terminal_reauth_minutes?: number }) => api.put("/settings/general", body),
    onSuccess: () => { setMins(null); setMsg(""); qc.invalidateQueries({ queryKey: ["settings", "general"] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  const current = mins ?? data?.terminal_reauth_minutes ?? 15;
  return (
    <section className="card">
      <h2>{t("Terminal-Zugriff")}</h2>
      <p className="muted small">{t("Ein Terminal läuft auf dem Gerät als SYSTEM bzw. root. Mit dieser Einstellung muss man sich vor dem Öffnen erneut ausweisen – mit dem 2FA-Code, sonst mit dem Passwort. Die Bestätigung gilt für die eigene Anmeldung und die eingestellte Zeit.")}</p>
      <div className="inline-form">
        <label className="chip" style={{ display: "inline-flex", whiteSpace: "nowrap" }}>
          <input type="checkbox" checked={data?.terminal_reauth ?? false} onChange={(e) => save.mutate({ terminal_reauth: e.target.checked })} /> {t("Vor dem Terminal erneut bestätigen")}
        </label>
        <label className="num">{t("Gültig für (Minuten)")}
          <input type="number" min={1} max={480} value={current} onChange={(e) => setMins(Number(e.target.value))} style={{ width: 90 }} />
        </label>
        <button className="btn primary" disabled={mins === null || save.isPending} onClick={() => save.mutate({ terminal_reauth_minutes: current })}>{t("Speichern")}</button>
      </div>
      {msg && <p className="muted small" style={{ marginTop: 8 }}>{msg}</p>}
    </section>
  );
}

// EolSettings: Vorwarnzeit und Alarm-Schalter für das Support-Ende (endoflife.date),
// plus sofortige Neubewertung.
function EolSettings() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery<GeneralSettings>({ queryKey: ["settings", "general"], queryFn: () => api.get("/settings/general") });
  const [days, setDays] = useState<number | null>(null);
  const [msg, setMsg] = useState("");
  const save = useMutation({
    mutationFn: (body: { eol_warn_days?: number; eol_alerts?: boolean }) => api.put("/settings/general", body),
    onSuccess: () => { setDays(null); setMsg(""); qc.invalidateQueries({ queryKey: ["settings", "general"] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  const refresh = useMutation({
    mutationFn: () => api.post<{ rated: number; failed: string[] }>("/eol/refresh"),
    onSuccess: (r) => { setMsg(t("{n} Gerät(e) bewertet.", { n: r.rated }) + (r.failed.length ? " " + t("Nicht ladbar: {p}", { p: r.failed.join(", ") }) : "")); qc.invalidateQueries({ queryKey: ["eol-fleet"] }); qc.invalidateQueries({ queryKey: ["devices"] }); qc.invalidateQueries({ queryKey: ["dashboard"] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  const current = days ?? data?.eol_warn_days ?? 90;
  return (
    <section className="card">
      <h2>{t("Support-Ende (EOL)")}</h2>
      <p className="muted small">{t("Der Server gleicht Betriebssystem-Versionen (und Proxmox VE) täglich mit endoflife.date ab und meldet, wenn das Support-Ende naht oder erreicht ist. Rolling-Release-Systeme (Arch, CachyOS …) haben kein Support-Ende.")}</p>
      <div className="inline-form">
        <label className="num">{t("Vorwarnzeit (Tage)")}
          <input type="number" min={0} max={3650} value={current} onChange={(e) => setDays(Number(e.target.value))} style={{ width: 90 }} />
        </label>
        <button className="btn primary" disabled={days === null || save.isPending} onClick={() => save.mutate({ eol_warn_days: current })}>{t("Speichern")}</button>
        <label className="chip" style={{ display: "inline-flex", whiteSpace: "nowrap" }}>
          <input type="checkbox" checked={data?.eol_alerts ?? true} onChange={(e) => save.mutate({ eol_alerts: e.target.checked })} /> {t("Alarm bei nahendem/erreichtem Support-Ende")}
        </label>
        <button className="btn ghost" disabled={refresh.isPending} onClick={() => { setMsg(""); refresh.mutate(); }}>{refresh.isPending ? t("Bewertet…") : t("Jetzt neu bewerten")}</button>
      </div>
      {msg && <p className="muted small" style={{ marginTop: 8 }}>{msg}</p>}
    </section>
  );
}

// PlatformInfo beschreibt die Plattformen für die Download-Übersicht: Bezeichnung
// und was nach dem Herunterladen zu tun ist.
type PlatformInfo = Record<string, { name: string; hint: string }>;

const VIEWER_PLATFORMS: PlatformInfo = {
  "linux-amd64": { name: "Linux (x86-64)", hint: "chmod +x roster-viewer && ./roster-viewer --install – kopiert nach ~/.local/bin und registriert den roster://-Handler. SDL3 kommt aus der Distribution." },
  "linux-arm64": { name: "Linux (ARM64)", hint: "chmod +x roster-viewer && ./roster-viewer --install – kopiert nach ~/.local/bin und registriert den roster://-Handler. SDL3 kommt aus der Distribution." },
  "windows-amd64": { name: "Windows (x86-64)", hint: "ZIP entpacken, dann roster-viewer.exe --install – kopiert .exe und SDL3.dll nach %LOCALAPPDATA%\\Programs\\Roster und registriert den roster://-Handler." },
  "darwin-arm64": { name: "macOS (Apple Silicon)", hint: "ZIP entpacken; roster-viewer und libSDL3.dylib müssen zusammen bleiben." },
};

const TRAY_PLATFORMS: PlatformInfo = {
  "linux-amd64": { name: "Linux (x86-64)", hint: "chmod +x roster-tray && ./roster-tray --install --autostart – kopiert nach ~/.local/bin, legt Menüeintrag, Symbol und Autostart an. SDL3 kommt aus der Distribution." },
  "linux-arm64": { name: "Linux (ARM64)", hint: "chmod +x roster-tray && ./roster-tray --install --autostart – kopiert nach ~/.local/bin, legt Menüeintrag, Symbol und Autostart an. SDL3 kommt aus der Distribution." },
  "windows-amd64": { name: "Windows (x86-64)", hint: "ZIP entpacken, dann roster-tray.exe --install --autostart – kopiert .exe und SDL3.dll nach %LOCALAPPDATA%\\Programs\\Roster und legt Startmenü- und Autostart-Eintrag an." },
  "darwin-arm64": { name: "macOS (Apple Silicon)", hint: "ZIP entpacken; roster-tray und libSDL3.dylib müssen zusammen bleiben." },
};

function fmtMB(bytes: number): string {
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

type DownloadList = { platforms: { platform: string; filename: string; size: number; version?: string }[]; version: string };

// DownloadTable listet die eingebetteten Pakete eines Client-Programms (Endpunkt
// /api/v1/<endpoint>) mit Download-Knopf; darunter Version und ein optionaler Hinweis.
function DownloadTable({ endpoint, info, empty, note }: { endpoint: string; info: PlatformInfo; empty: string; note?: React.ReactNode }) {
  const { t } = useI18n();
  const { data } = useQuery({
    queryKey: ["downloads", endpoint],
    queryFn: () => api.get<DownloadList>(`/${endpoint}`),
  });
  const platforms = data?.platforms ?? [];

  return (
    <>
      {platforms.length === 0 ? (
        <p className="muted small">{t(empty)}</p>
      ) : (
        <table className="table">
          <thead><tr><th>{t("Plattform")}</th><th>{t("Datei")}</th><th>{t("Version")}</th><th>{t("Größe")}</th><th></th></tr></thead>
          <tbody>
            {platforms.map((p) => (
              <tr key={p.platform}>
                <td>
                  <span className="link-strong">{t(info[p.platform]?.name ?? p.platform)}</span>
                  <div className="muted small">{t(info[p.platform]?.hint ?? "")}</div>
                </td>
                <td className="mono small">{p.filename}</td>
                <td className="small">
                  {p.version
                    ? <span className="mono">{p.version}</span>
                    : <span className="muted">{t("unbekannt")}</span>}
                  {(!p.version || (data && p.version !== data.version)) && (
                    <div className="small" style={{ color: "var(--danger, #c0392b)" }}>{t("älter als der Server ({v})", { v: data?.version ?? "?" })}</div>
                  )}
                </td>
                <td className="muted small">{fmtMB(p.size)}</td>
                <td style={{ whiteSpace: "nowrap" }}>
                  <a className="btn sm" href={`/api/v1/${endpoint}/${p.platform}`} download style={{ whiteSpace: "nowrap" }}>⭳ {t("Herunterladen")}</a>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <p className="muted small" style={{ marginTop: 8 }}>
        {t("Server-Version")}: {data?.version ?? "—"}{note ? <> · {note}</> : null}
      </p>
    </>
  );
}

// Downloads listet die Client-Programme, die dieser Server mitbringt. Viewer und
// Taskleisten-App sind im Server-Binary eingebettet; welche Plattformen es gibt,
// hängt davon ab, was beim Server-Build mitgebaut wurde.
function Downloads() {
  const { t } = useI18n();
  return (
    <>
      <section className="card">
        <h2>{t("Fernsteuerungs-Viewer")}</h2>
        <p className="muted small">
          {t("Der native Viewer (roster-viewer) zeigt die Fernsteuerung außerhalb des Browsers und erfasst auf Wayland alle Tasten (Win+T, Alt+Tab …). Er enthält keine Zugangsdaten – die Berechtigung steckt im Startcode, den der Knopf „Im Viewer öffnen“ je Sitzung erzeugt.")}
        </p>
        <DownloadTable
          endpoint="viewer"
          info={VIEWER_PLATFORMS}
          empty="Für diesen Server wurden keine Viewer-Pakete mitgebaut (Build-Schritt viewer-embed)."
          note={<>{t("--install erledigt Kopieren und Handler-Registrierung in einem Schritt; --uninstall räumt wieder auf. Nur registrieren, ohne zu kopieren:")} <code>roster-viewer --register</code></>}
        />
        <p className="muted small">
          {t("Das macOS-Paket wird nicht mit ausgeliefert (es braucht einen Mac zum Bauen) – es hängt am GitHub-Release.")}
        </p>
      </section>

      <section className="card">
        <h2>{t("Taskleisten-App")}</h2>
        <p className="muted small">
          {t("Die Taskleisten-App (roster-tray) zeigt alle Server mit Check- und Task-Status im Tray und öffnet je Gerät Terminal, Viewer und SFTP. Beim ersten Start meldet sie sich mit Benutzer, Passwort und TOTP an und legt sich ein eigenes API-Token an – Passwort und Sitzung werden nicht gespeichert.")}
        </p>
        <DownloadTable
          endpoint="tray"
          info={TRAY_PLATFORMS}
          empty="Für diesen Server wurden keine Pakete der Taskleisten-App mitgebaut (Build-Schritt tray-embed)."
          note={<>{t("--install erledigt Kopieren, Menüeintrag und Symbol in einem Schritt (--autostart dazu für den Start beim Anmelden); --uninstall räumt wieder auf. Selbsttest für SDL3, Fenster und Tray-Symbol:")} <code>roster-tray --selftest</code></>}
        />
        <p className="muted small">
          {t("Das macOS-Paket wird nicht mit ausgeliefert (es braucht einen Mac zum Bauen) – es hängt am GitHub-Release.")}
        </p>
      </section>

      <p className="muted small">
        {t("Den Agent für neue Geräte gibt es unter „Geräte → + Computer hinzufügen“ als Ein-Zeilen-Befehl je Betriebssystem.")}
      </p>
    </>
  );
}

// Proxmox verwaltet Proxmox-VE-Hosts (API-Token) und zeigt deren Gäste mit
// Reboot-Knopf. Zugangsdaten bleiben serverseitig.
function Proxmox() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data: hosts } = useQuery({ queryKey: ["proxmox-hosts"], queryFn: () => api.get<ProxmoxHost[]>("/proxmox/hosts") });
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [tokenId, setTokenId] = useState("");
  const [secret, setSecret] = useState("");
  const [verify, setVerify] = useState(true);
  const [openHost, setOpenHost] = useState<string | null>(null);
  const [err, setErr] = useState("");
  const invalidate = () => qc.invalidateQueries({ queryKey: ["proxmox-hosts"] });

  const add = useMutation({
    mutationFn: () => api.post("/proxmox/hosts", { name, base_url: url.trim(), token_id: tokenId.trim(), token_secret: secret.trim(), verify_tls: verify }),
    onSuccess: () => { setName(""); setUrl(""); setTokenId(""); setSecret(""); setVerify(true); setErr(""); invalidate(); },
    onError: (e) => setErr(e instanceof ApiError ? e.message : String(e)),
  });
  const del = useMutation({ mutationFn: (id: string) => api.del(`/proxmox/hosts/${id}`), onSuccess: invalidate });

  return (
    <section className="card">
      <h2>Proxmox</h2>
      <p className="muted small">{t("Proxmox-VE-Hosts über die API: Gäste starten/stoppen, Check-Remediation und auf Wunsch Backup-Überwachung ganz ohne Agent. API-Token unter Datacenter → Permissions → API Tokens anlegen: für die Überwachung genügt die Rolle PVEAuditor, zum Steuern braucht er zusätzlich PVEVMUser.")}</p>
      {(hosts ?? []).map((h) => (
        <div key={h.id}>
          <div className="list-row">
            <span className="link-strong">{h.name || h.base_url}</span>
            <span className="muted small">{h.base_url} · {h.token_id} · {h.verify_tls ? t("TLS geprüft") : t("TLS ungeprüft")}</span>
            {h.monitor && <MonitorBadge h={h} />}
            <button className="btn ghost sm" onClick={() => setOpenHost(openHost === h.id ? null : h.id)}>{t("Gäste")}</button>
            <button className="btn danger sm" onClick={async () => await ask(t("Host löschen?")) && del.mutate(h.id)}>×</button>
          </div>
          {openHost === h.id && (h.monitor ? <ProxmoxMonitor h={h} /> : <><ProxmoxMonitor h={h} /><ProxmoxGuests hostId={h.id} /></>)}
        </div>
      ))}
      <form className="inline-form" style={{ marginTop: 10 }} onSubmit={(e) => { e.preventDefault(); add.mutate(); }}>
        <input placeholder={t("Name")} value={name} onChange={(e) => setName(e.target.value)} />
        <input placeholder="https://pve.local:8006" value={url} onChange={(e) => setUrl(e.target.value)} style={{ minWidth: 190 }} />
        <input placeholder="user@pam!tokenname" value={tokenId} onChange={(e) => setTokenId(e.target.value)} style={{ minWidth: 170 }} />
        <input placeholder={t("Token-Secret")} value={secret} onChange={(e) => setSecret(e.target.value)} type="password" style={{ minWidth: 160 }} />
        <label className="check-inline" title={t("Nur aktivieren, wenn Proxmox ein gültiges Zertifikat hat.")}>
          <input type="checkbox" checked={verify} onChange={(e) => setVerify(e.target.checked)} /> {t("TLS prüfen")}
        </label>
        <button className="btn primary" type="submit">+ {t("Host")}</button>
      </form>
      {err && <p className="error small">{err}</p>}
    </section>
  );
}

// MonitorBadge zeigt den Stand der Überwachung ohne Agent in der Host-Zeile.
function MonitorBadge({ h }: { h: ProxmoxHost }) {
  const { t } = useI18n();
  const cls = h.monitor_status === "passing" ? "badge-online" : h.monitor_status === "failing" ? "badge-offline" : "badge-unknown";
  const label = h.monitor_status === "passing" ? t("Backups OK") : h.monitor_status === "failing" ? t("Backup-Problem")
    : h.monitor_error ? t("nicht erreichbar") : t("wird abgefragt");
  return <span className={`badge ${cls}`} title={h.monitor_error || h.monitor_output || ""}>{label}</span>;
}

// ProxmoxMonitor schaltet die Überwachung ohne Agent: der Server fragt Gäste und
// Backup-Stand alle 10 Minuten selbst über die API ab (Nur-Lese-Token genügt) und
// meldet Probleme an die globalen Benachrichtigungskanäle.
function ProxmoxMonitor({ h }: { h: ProxmoxHost }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const r = h.monitor_rules ?? { max_age_hours: 26, include_stopped: true, require_job: true };
  const [on, setOn] = useState(!!h.monitor);
  const [age, setAge] = useState(String(r.max_age_hours || 26));
  const [change, setChange] = useState(r.max_change_pct ? String(r.max_change_pct) : "");
  const [exclude, setExclude] = useState(r.exclude_vmids ?? "");
  const [stopped, setStopped] = useState(r.include_stopped);
  const [job, setJob] = useState(r.require_job);
  const [err, setErr] = useState("");
  const save = useMutation({
    mutationFn: () => api.put<ProxmoxHost>(`/proxmox/hosts/${h.id}/monitor`, {
      monitor: on,
      rules: { max_age_hours: Number(age) || 26, max_change_pct: Number(change) || 0, exclude_vmids: exclude.trim(), include_stopped: stopped, require_job: job },
    }),
    onSuccess: () => { setErr(""); qc.invalidateQueries({ queryKey: ["proxmox-hosts"] }); },
    onError: (e) => setErr(e instanceof ApiError ? e.message : String(e)),
  });
  const { user } = useAuth();
  const canOperate = user?.role === "admin" || user?.role === "technician";
  // ProxmoxPanel erwartet ein Gerät – hier mit den abgefragten Gästen; Aktionen gehen
  // über die API-Integration (der Token braucht dafür VM.PowerMgmt, z. B. PVEVMUser).
  const pseudo = { id: "", hostname: h.name, proxmox_version: h.pve_version, proxmox_guests: h.guests ?? [] } as unknown as Device;
  const control = async (g: ProxmoxGuest, action: string) => {
    await api.post(`/proxmox/hosts/${h.id}/reboot`, { node: g.node, type: g.type, vmid: g.vmid, action });
    setTimeout(() => qc.invalidateQueries({ queryKey: ["proxmox-hosts"] }), 6000);
    return t("Ausgelöst – der Stand aktualisiert sich in wenigen Sekunden.");
  };
  return (
    <div style={{ paddingLeft: 12, marginBottom: 12 }}>
      <form className="inline-form" onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
        <label className="check-inline" title={t("Der Server fragt Gäste und Backup-Stand alle 10 Minuten selbst ab – kein Agent auf dem Host nötig. Ein Token mit der Rolle PVEAuditor genügt. Probleme gehen an die Benachrichtigungskanäle ohne Zuordnung.")}>
          <input type="checkbox" checked={on} onChange={(e) => setOn(e.target.checked)} /> {t("Backups ohne Agent überwachen")}
        </label>
        {on && <>
          <label className="num">{t("max. Alter (h)")}<input type="number" min={1} value={age} onChange={(e) => setAge(e.target.value)} /></label>
          <label className="num">{t("max. Änderung (%)")}<input type="number" min={1} max={100} placeholder="—" value={change} onChange={(e) => setChange(e.target.value)} /></label>
          <input placeholder={t("VMIDs ausnehmen")} value={exclude} onChange={(e) => setExclude(e.target.value)} style={{ minWidth: 130 }} />
          <label className="chip"><input type="checkbox" checked={stopped} onChange={(e) => setStopped(e.target.checked)} /> {t("gestoppte mitprüfen")}</label>
          <label className="chip"><input type="checkbox" checked={job} onChange={(e) => setJob(e.target.checked)} /> {t("Backup-Job verlangen")}</label>
        </>}
        <button className="btn primary sm" type="submit" disabled={save.isPending}>{save.isPending ? t("fragt ab …") : t("Speichern")}</button>
      </form>
      {err && <p className="error small">{err}</p>}
      {h.monitor && (
        <>
          <p className="muted small">
            {h.monitor_at ? t("Zuletzt abgefragt {when}", { when: relTime(h.monitor_at) }) : t("Noch nicht abgefragt")}
            {h.pve_version ? ` · PVE ${h.pve_version}` : ""}
          </p>
          {h.monitor_error && <p className="error small">{h.monitor_error}</p>}
          {h.monitor_output && <p className={`small ${h.monitor_status === "failing" ? "error" : "muted"}`}>{h.monitor_output}</p>}
          {(h.guests?.length ?? 0) > 0 && <ProxmoxPanel device={pseudo} canOperate={canOperate} hideHint onControl={control}
            rules={{ maxAgeHours: r.max_age_hours, requireJob: r.require_job, includeStopped: r.include_stopped, excludeVMIDs: r.exclude_vmids }} />}
        </>
      )}
    </div>
  );
}

// ProxmoxGuests listet die Gäste eines Hosts (live abgefragt) mit Reboot-Knopf.
function ProxmoxGuests({ hostId }: { hostId: string }) {
  const { t } = useI18n();
  const { data: guests, isLoading, error } = useQuery({
    queryKey: ["proxmox-guests", hostId],
    queryFn: () => api.get<ProxmoxGuest[]>(`/proxmox/hosts/${hostId}/guests`),
    retry: false,
  });
  const reboot = useMutation({
    mutationFn: (g: ProxmoxGuest) => api.post(`/proxmox/hosts/${hostId}/reboot`, { node: g.node, type: g.type, vmid: g.vmid }),
  });
  if (isLoading) return <p className="muted small" style={{ paddingLeft: 12 }}>… {t("lädt")}</p>;
  if (error) return <p className="error small" style={{ paddingLeft: 12 }}>{error instanceof ApiError ? error.message : String(error)}</p>;
  return (
    <div style={{ paddingLeft: 12 }}>
      {(guests ?? []).map((g) => (
        <div key={`${g.type}-${g.vmid}`} className="list-row">
          <span>{g.type === "lxc" ? "📦" : "🖥"} {g.vmid} {g.name}</span>
          <span className="muted small">{g.node} · {g.status}</span>
          <button className="btn ghost sm" disabled={reboot.isPending}
            onClick={async () => await ask(t("Diesen Gast rebooten?")) && reboot.mutate(g)}>{t("Reboot")}</button>
        </div>
      ))}
      {(guests ?? []).length === 0 && <p className="muted small">{t("Keine Gäste gefunden.")}</p>}
    </div>
  );
}

// permLabel liefert die Anzeige für einen Permission-Key.
function usePermLabels() {
  const { t } = useI18n();
  return (key: string) => ({
    "page.dashboard": t("Übersicht"),
    "page.devices": t("Geräte (ansehen)"),
    "page.policies": t("Richtlinien"),
    "page.scripts": t("Skripte"),
    "page.settings": t("Einstellungen/Verwaltung"),
    "devices.operate": t("Geräte bedienen (Terminal, Fernsteuerung, Skripte …)"),
  }[key] ?? key);
}

// Roles verwaltet Custom-Rollen (wiederverwendbare Rechte-Sets).
function Roles() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const permLabel = usePermLabels();
  const [name, setName] = useState("");
  const [perms, setPerms] = useState<string[]>([]);
  const [editId, setEditId] = useState<string | null>(null);

  const { data } = useQuery({
    queryKey: ["roles"],
    queryFn: () => api.get<{ roles: CustomRole[]; permissions: string[] }>("/roles"),
  });
  const catalog = data?.permissions ?? [];
  const invalidate = () => qc.invalidateQueries({ queryKey: ["roles"] });
  const reset = () => { setName(""); setPerms([]); setEditId(null); };

  const save = useMutation({
    mutationFn: () => editId
      ? api.put(`/roles/${editId}`, { name, permissions: perms })
      : api.post("/roles", { name, permissions: perms }),
    onSuccess: () => { reset(); invalidate(); },
  });
  const del = useMutation({ mutationFn: (id: string) => api.del(`/roles/${id}`), onSuccess: invalidate });

  const toggle = (p: string) => setPerms((cur) => cur.includes(p) ? cur.filter((x) => x !== p) : [...cur, p]);
  const edit = (r: CustomRole) => { setEditId(r.id); setName(r.name); setPerms(r.permissions); };

  return (
    <section className="card">
      <h2>{t("Rollen (Rechte-Sets)")}</h2>
      <p className="muted small">{t("Eigene Rollen mit gezielten Seiten-/Funktions-Rechten. Benutzer bekommen eine Rolle zugewiesen und sehen nur das Erlaubte. Admins haben immer alle Rechte.")}</p>
      <form className="inline-form" onSubmit={(e) => { e.preventDefault(); if (name.trim()) save.mutate(); }}>
        <input placeholder={t("Rollenname")} value={name} onChange={(e) => setName(e.target.value)} />
        <div className="perm-grid">
          {catalog.map((p) => (
            <label key={p} className="perm-item">
              <input type="checkbox" checked={perms.includes(p)} onChange={() => toggle(p)} /> {permLabel(p)}
            </label>
          ))}
        </div>
        <button className="btn primary" type="submit" disabled={save.isPending}>{editId ? t("Speichern") : t("Rolle anlegen")}</button>
        {editId && <button className="btn ghost" type="button" onClick={reset}>{t("Abbrechen")}</button>}
      </form>

      <table className="table">
        <thead><tr><th>{t("Rolle")}</th><th>{t("Rechte")}</th><th>{t("Benutzer")}</th><th></th></tr></thead>
        <tbody>
          {(data?.roles ?? []).map((r) => (
            <tr key={r.id}>
              <td>{r.name}</td>
              <td className="muted small">{r.permissions.map(permLabel).join(", ") || "—"}</td>
              <td className="muted">{r.user_count}</td>
              <td>
                <button className="btn ghost sm" onClick={() => edit(r)}>{t("Bearbeiten")}</button>
                <button className="btn ghost sm" onClick={async () => await ask(t("Rolle „{name}“ löschen? Zugeordnete Benutzer fallen auf ihre Grundrolle zurück.", { name: r.name })) && del.mutate(r.id)}>{t("Löschen")}</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

// SoftwarePackages verwaltet den Katalog verteilbarer Pakete (Software-Verteilung).
function SoftwarePackages() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ["software-packages"], queryFn: () => api.get<DeployPackage[]>("/software-packages") });
  const invalidate = () => qc.invalidateQueries({ queryKey: ["software-packages"] });
  const empty: DeployPackage = { id: "", name: "", winget: "", choco: "", apt: "", dnf: "", brew: "", pacman: "", apk: "" };
  const [form, setForm] = useState<DeployPackage>(empty);

  const save = useMutation({
    mutationFn: () => form.id ? api.put(`/software-packages/${form.id}`, form) : api.post("/software-packages", form),
    onSuccess: () => { invalidate(); setForm(empty); },
  });
  const del = useMutation({ mutationFn: (id: string) => api.del(`/software-packages/${id}`), onSuccess: invalidate });
  const set = (k: keyof DeployPackage, v: string) => setForm((f) => ({ ...f, [k]: v }));

  return (
    <section className="card">
      <h2>{t("Software-Pakete")}</h2>
      <p className="muted small">{t("Verteilbare Pakete – je Paketmanager eine Kennung. Ausrollen über „Sammelaktion → Software installieren / aktualisieren“. Der Agent nutzt den auf dem Gerät verfügbaren Manager. Schneller: in der Softwareliste eines Geräts „📦 Als Paket“.")}</p>
      {(data ?? []).length > 0 && (
        <table className="table">
          <thead><tr><th>{t("Name")}</th><th>winget</th><th>choco</th><th>apt</th><th>dnf</th><th>brew</th><th>pacman</th><th>apk</th><th></th></tr></thead>
          <tbody>
            {(data ?? []).map((p) => (
              <tr key={p.id}>
                <td className="link-strong">{p.name}</td>
                <td className="muted mono small">{p.winget || "—"}</td>
                <td className="muted mono small">{p.choco || "—"}</td>
                <td className="muted mono small">{p.apt || "—"}</td>
                <td className="muted mono small">{p.dnf || "—"}</td>
                <td className="muted mono small">{p.brew || "—"}</td>
                <td className="muted mono small">{p.pacman || "—"}</td>
                <td className="muted mono small">{p.apk || "—"}</td>
                <td>
                  <button className="btn ghost sm" onClick={() => setForm(p)}>{t("Bearbeiten")}</button>
                  <button className="btn ghost sm" onClick={() => del.mutate(p.id)}>{t("Löschen")}</button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <form className="inline-form" style={{ marginTop: 10, flexWrap: "wrap" }} onSubmit={(e) => { e.preventDefault(); if (form.name) save.mutate(); }}>
        <input placeholder={t("Name")} value={form.name} onChange={(e) => set("name", e.target.value)} />
        <input placeholder="winget-ID (Mozilla.Firefox)" value={form.winget} onChange={(e) => set("winget", e.target.value)} />
        <input placeholder="choco (firefox)" value={form.choco} onChange={(e) => set("choco", e.target.value)} />
        <input placeholder="apt (firefox)" value={form.apt} onChange={(e) => set("apt", e.target.value)} />
        <input placeholder="dnf" value={form.dnf} onChange={(e) => set("dnf", e.target.value)} />
        <input placeholder="brew" value={form.brew} onChange={(e) => set("brew", e.target.value)} />
        <input placeholder="pacman" value={form.pacman} onChange={(e) => set("pacman", e.target.value)} />
        <input placeholder="apk" value={form.apk} onChange={(e) => set("apk", e.target.value)} />
        <button className="btn primary" type="submit">{form.id ? t("Speichern") : t("Anlegen")}</button>
        {form.id && <button className="btn ghost" type="button" onClick={() => setForm(empty)}>{t("Abbrechen")}</button>}
      </form>
    </section>
  );
}

// AuditLog zeigt ändernde Aktionen (wer/was/wann/auf welchem Gerät), filterbar und
// seitenweise („Ältere laden“ holt die nächsten 300 vor dem letzten Eintrag).
function AuditLog() {
  const { t } = useI18n();
  const [q, setQ] = useState("");
  const [user, setUser] = useState("");
  const [older, setOlder] = useState<AuditEntry[]>([]);
  const [more, setMore] = useState(true);
  const [loading, setLoading] = useState(false);
  const params = (before?: string) => {
    const p = new URLSearchParams({ limit: "300" });
    if (q.trim()) p.set("q", q.trim());
    if (user.trim()) p.set("user", user.trim());
    if (before) p.set("before", before);
    return p.toString();
  };
  const { data } = useQuery({
    queryKey: ["audit", q, user],
    queryFn: () => api.get<AuditEntry[]>(`/audit?${params()}`),
    refetchInterval: 20000,
  });
  useEffect(() => { setOlder([]); setMore(true); }, [q, user]);
  const rows = [...(data ?? []), ...older];
  const loadOlder = async () => {
    const last = rows[rows.length - 1];
    if (!last) return;
    setLoading(true);
    try {
      const next = await api.get<AuditEntry[]>(`/audit?${params(last.ts)}`);
      setOlder((o) => [...o, ...next]);
      if (next.length < 300) setMore(false);
    } finally {
      setLoading(false);
    }
  };
  return (
    <section className="card">
      <h2>{t("Audit-Log")}</h2>
      <p className="muted small">{t("Ändernde Aktionen, Terminal, Fernsteuerung und Dateizugriffe. Anmeldungen inkl. Fehlversuche.")}</p>
      <div className="inline-form" style={{ marginBottom: 8 }}>
        <input placeholder={t("Suche (Aktion, Gerät, Pfad, Skript)")} value={q} onChange={(e) => setQ(e.target.value)} />
        <input placeholder={t("Benutzer")} value={user} onChange={(e) => setUser(e.target.value)} />
      </div>
      {rows.length === 0 ? (
        <p className="muted">{t("Noch keine Einträge.")}</p>
      ) : (
        <div className="scroll-list" style={{ maxHeight: 480 }}>
          <table className="table">
            <thead><tr><th>{t("Zeitpunkt")}</th><th>{t("Benutzer")}</th><th>{t("Aktion")}</th><th>{t("Gerät")}</th><th>{t("Details")}</th><th>{t("Status")}</th><th>IP</th></tr></thead>
            <tbody>
              {rows.map((e) => (
                <tr key={e.id}>
                  <td className="muted small" title={new Date(e.ts).toLocaleString()}>{new Date(e.ts).toLocaleString()}</td>
                  <td>{e.username || "—"}</td>
                  <td title={e.path}>{e.action}</td>
                  <td>{e.device_id ? (e.hostname || <span className="mono small">{e.device_id.slice(0, 8)}</span>) : "—"}</td>
                  <td className="muted small" style={{ maxWidth: 360, wordBreak: "break-word" }}>{e.detail || ""}</td>
                  <td><span className={`badge ${e.status < 400 ? "badge-online" : "badge-offline"}`}>{e.status}</span></td>
                  <td className="muted mono small">{e.ip || "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {rows.length >= 300 && more && (
        <button className="btn ghost sm" style={{ marginTop: 8 }} onClick={loadOlder} disabled={loading}>{t("Ältere laden")}</button>
      )}
    </section>
  );
}

// Maintenance verwaltet Wartungsfenster (unterdrücken Alarme im Zeitraum).
function Maintenance() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data: windows } = useQuery({ queryKey: ["maintenance"], queryFn: () => api.get<MaintenanceWindow[]>("/maintenance") });
  const { data: tree } = useQuery({ queryKey: ["clients"], queryFn: () => api.get<ClientTree>("/clients") });
  const { data: devices } = useQuery({ queryKey: ["devices"], queryFn: () => api.get<Device[]>("/devices") });
  const invalidate = () => qc.invalidateQueries({ queryKey: ["maintenance"] });

  const [tType, setTType] = useState<"client" | "site" | "device">("device");
  const [target, setTarget] = useState("");
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const [note, setNote] = useState("");
  const [msg, setMsg] = useState("");

  const targets =
    tType === "client" ? (tree?.clients ?? []).map((c) => ({ id: c.id, name: c.name }))
    : tType === "site" ? (tree?.clients ?? []).flatMap((c) => (c.sites ?? []).map((s) => ({ id: s.id, name: `${c.name} › ${s.name}` })))
    : (devices ?? []).map((d) => ({ id: d.id, name: d.hostname }));

  const create = useMutation({
    mutationFn: () => api.post("/maintenance", {
      target_type: tType, target_id: target, note,
      starts_at: new Date(start).toISOString(), ends_at: new Date(end).toISOString(),
    }),
    onSuccess: () => { invalidate(); setTarget(""); setStart(""); setEnd(""); setNote(""); setMsg(""); },
    onError: (e) => setMsg(e instanceof ApiError ? e.message : t("Fehler")),
  });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/maintenance/${id}`), onSuccess: invalidate });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setMsg("");
    if (!target) { setMsg(t("Bitte ein Ziel wählen.")); return; }
    if (!start || !end) { setMsg(t("Start und Ende angeben.")); return; }
    if (new Date(end) <= new Date(start)) { setMsg(t("Ende muss nach dem Beginn liegen.")); return; }
    create.mutate();
  };

  const typeLabel = (tt: string) => tt === "client" ? t("Client") : tt === "site" ? t("Standort") : t("Gerät");
  const state = (m: MaintenanceWindow) => {
    const now = Date.now();
    if (now < new Date(m.starts_at).getTime()) return { label: "geplant", cls: "badge-unknown" };
    if (now > new Date(m.ends_at).getTime()) return { label: "beendet", cls: "badge-unknown" };
    return { label: "aktiv", cls: "badge-warn" };
  };

  return (
    <section className="card">
      <h2>{t("Wartungsfenster")}</h2>
      <p className="muted small">{t("Im Zeitraum werden für das Ziel (und darunterliegende Geräte) keine Alarme versendet. Checks laufen und der Verlauf wird weiter protokolliert.")}</p>
      {(windows ?? []).length === 0 ? (
        <p className="muted">{t("Keine Wartungsfenster.")}</p>
      ) : (
        <table className="table">
          <thead><tr><th>{t("Status")}</th><th>{t("Ziel")}</th><th>{t("Zeitraum")}</th><th>{t("Notiz")}</th><th></th></tr></thead>
          <tbody>
            {windows!.map((m) => {
              const s = state(m);
              return (
                <tr key={m.id}>
                  <td><span className={`badge ${s.cls}`}>{t(s.label)}</span></td>
                  <td>{typeLabel(m.target_type)}: {m.target_name || m.target_id}</td>
                  <td className="muted small">{new Date(m.starts_at).toLocaleString()} – {new Date(m.ends_at).toLocaleString()}</td>
                  <td className="muted small">{m.note || "—"}</td>
                  <td><button className="btn ghost sm" onClick={() => remove.mutate(m.id)}>×</button></td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
      <form className="inline-form" style={{ marginTop: 10, flexWrap: "wrap" }} onSubmit={submit}>
        <select value={tType} onChange={(e) => { setTType(e.target.value as "client" | "site" | "device"); setTarget(""); }}>
          <option value="device">{t("Gerät")}</option>
          <option value="site">{t("Standort")}</option>
          <option value="client">{t("Client")}</option>
        </select>
        <select value={target} onChange={(e) => setTarget(e.target.value)}>
          <option value="">{t("— Ziel wählen —")}</option>
          {targets.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
        </select>
        <label className="num">{t("Von")}<input type="datetime-local" value={start} onChange={(e) => setStart(e.target.value)} /></label>
        <label className="num">{t("Bis")}<input type="datetime-local" value={end} onChange={(e) => setEnd(e.target.value)} /></label>
        <input placeholder={t("Notiz (optional)")} value={note} onChange={(e) => setNote(e.target.value)} />
        <button className="btn primary" type="submit" disabled={create.isPending}>+ {t("Fenster")}</button>
      </form>
      {msg && <p className="form-err">{msg}</p>}
    </section>
  );
}

function TwoFactor() {
  const { t } = useI18n();
  const { user, reload } = useAuth();
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [msg, setMsg] = useState("");
  const regen = useMutation({
    mutationFn: () => api.post<{ recovery_codes: string[] }>("/auth/2fa/recovery", { code: code.trim() }),
    onSuccess: (d) => { setCodes(d.recovery_codes); setCode(""); setMsg(""); },
    onError: (e) => setMsg(e instanceof ApiError ? e.message : t("Fehler")),
  });
  const disable = useMutation({
    mutationFn: () => api.post("/auth/2fa/disable", { code: code.trim() }),
    onSuccess: () => reload(),
    onError: (e) => setMsg(e instanceof ApiError ? e.message : t("Fehler")),
  });

  return (
    <section className="card">
      <h2>{t("Zwei-Faktor-Authentifizierung")}</h2>
      <p className="muted">
        Status: {user?.totp_enabled ? "aktiv ✓" : "nicht eingerichtet"}
        {user?.require_2fa ? " · Pflicht" : ""}
      </p>
      {user?.totp_enabled && (
        <>
          {codes ? (
            <>
              <p className="muted small">{t("Neue Wiederherstellungscodes (alte sind ungültig) – jetzt sichern:")}</p>
              <pre className="help-code" style={{ columns: 2 }}>{codes.join("\n")}</pre>
            </>
          ) : (
            <div className="inline-form">
              <input placeholder={t("Aktueller Code")} value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" />
              <button className="btn" onClick={() => regen.mutate()} disabled={!code.trim() || regen.isPending}>{t("Neue Backup-Codes")}</button>
              <button className="btn ghost" onClick={() => disable.mutate()} disabled={!code.trim() || disable.isPending}>{t("2FA deaktivieren")}</button>
              {msg && <span className="muted small">{msg}</span>}
            </div>
          )}
        </>
      )}
    </section>
  );
}

const FIELD_TYPES: Record<CustomFieldType, string> = {
  text: "Text", number: "Zahl", checkbox: "Checkbox", select: "Einfachauswahl",
  multiselect: "Mehrfachauswahl", datetime: "Datum/Zeit", list: "Liste",
};
const FIELD_MODELS: Record<string, string> = { device: "Gerät", client: "Client", site: "Standort" };

const REPORT_FREQ: Record<string, string> = { daily: "Täglich", weekly: "Wöchentlich", monthly: "Monatlich" };

// Reports: On-demand-Health-Bericht ansehen + geplante Berichte per E-Mail.
function Reports() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data: schedules } = useQuery({ queryKey: ["report-schedules"], queryFn: () => api.get<ReportSchedule[]>("/report-schedules") });
  const { data: alerts } = useQuery({ queryKey: ["alerts"], queryFn: () => api.get<AlertsResponse>("/settings/alerts") });
  const invalidate = () => qc.invalidateQueries({ queryKey: ["report-schedules"] });

  const [title, setTitle] = useState("Health-Bericht");
  const [freq, setFreq] = useState("weekly");
  const [channel, setChannel] = useState("");
  const [msg, setMsg] = useState("");

  const create = useMutation({
    mutationFn: () => api.post("/report-schedules", { title, frequency: freq, channel_id: channel }),
    onSuccess: () => { invalidate(); setMsg(""); },
    onError: (e) => setMsg(e instanceof ApiError ? e.message : t("Fehler")),
  });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/report-schedules/${id}`), onSuccess: invalidate });

  const channels = alerts?.channels ?? [];

  return (
    <section className="card">
      <h2>{t("Berichte")}</h2>
      <p className="muted small">{t("Health-Bericht (Geräte online/offline, fehlerhafte Checks/Tasks, ausstehende Patches je Kunde). Jetzt ansehen oder regelmäßig per Kanal (i.d.R. E-Mail) versenden.")}</p>
      <div className="inline-form" style={{ marginBottom: 12 }}>
        <a className="btn ghost sm" href="/api/v1/reports/health" target="_blank" rel="noreferrer">{t("Bericht ansehen")} ↗</a>
        <span className="muted small">{t("(im Browser druckbar zu PDF)")}</span>
      </div>

      {(schedules ?? []).length === 0 ? (
        <p className="muted">{t("Keine geplanten Berichte.")}</p>
      ) : (
        <table className="table">
          <thead><tr><th>{t("Titel")}</th><th>{t("Häufigkeit")}</th><th>{t("Kanal")}</th><th>{t("Zuletzt")}</th><th></th></tr></thead>
          <tbody>
            {schedules!.map((s) => (
              <tr key={s.id}>
                <td>{s.title}</td>
                <td>{t(REPORT_FREQ[s.frequency] ?? s.frequency)}</td>
                <td className="muted">{s.channel_name || "—"}</td>
                <td className="muted small">{s.last_run ? new Date(s.last_run).toLocaleString() : "noch nicht"}</td>
                <td><button className="btn ghost sm" onClick={() => remove.mutate(s.id)}>×</button></td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <form className="inline-form" style={{ marginTop: 10, flexWrap: "wrap" }}
        onSubmit={(e) => { e.preventDefault(); if (!channel) { setMsg(t("Bitte einen Kanal wählen.")); return; } create.mutate(); }}>
        <input placeholder={t("Titel")} value={title} onChange={(e) => setTitle(e.target.value)} />
        <select value={freq} onChange={(e) => setFreq(e.target.value)}>
          {Object.entries(REPORT_FREQ).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </select>
        <select value={channel} onChange={(e) => setChannel(e.target.value)}>
          <option value="">{t("— Kanal wählen —")}</option>
          {channels.map((c) => <option key={c.id} value={c.id}>{c.name} ({c.type})</option>)}
        </select>
        <button className="btn primary" type="submit" disabled={create.isPending}>+ {t("Planen")}</button>
      </form>
      {channels.length === 0 && <p className="muted small">{t("Zuerst oben einen Alarm-Kanal (z. B. E-Mail) anlegen.")}</p>}
      {msg && <p className="form-err">{msg}</p>}
    </section>
  );
}

function CustomFields() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ["custom-fields"], queryFn: () => api.get<CustomField[]>("/custom-fields") });
  const [editId, setEditId] = useState<string | null>(null);
  const [model, setModel] = useState<"device" | "client" | "site">("device");
  const [name, setName] = useState("");
  const [type, setType] = useState<CustomFieldType>("text");
  const [options, setOptions] = useState("");
  const [def, setDef] = useState("");
  const [required, setRequired] = useState(false);
  const [managed, setManaged] = useState(false);       // list: agent-verwaltet (schreibgeschützt)
  const [link, setLink] = useState(false);             // list: als Link rendern
  const [selectable, setSelectable] = useState(false); // list: Auswahl-Checkboxen -> Begleitfeld
  const inval = () => qc.invalidateQueries({ queryKey: ["custom-fields"] });
  const reset = () => { setEditId(null); setName(""); setType("text"); setOptions(""); setDef(""); setRequired(false); setManaged(false); setLink(false); setSelectable(false); };

  const save = useMutation({
    mutationFn: () => {
      const body = { model, name, type, options: options.split(",").map((o) => o.trim()).filter(Boolean), default_value: def, required, managed, link, selectable };
      return editId ? api.put(`/custom-fields/${editId}`, body) : api.post("/custom-fields", body);
    },
    onSuccess: () => { inval(); reset(); },
  });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/custom-fields/${id}`), onSuccess: inval });

  const startEdit = (f: CustomField) => {
    setEditId(f.id); setModel(f.model); setName(f.name); setType(f.type);
    setOptions(f.options.join(", ")); setDef(f.default_value); setRequired(f.required);
    setManaged(!!f.managed); setLink(!!f.link); setSelectable(!!f.selection_field);
  };
  const needsOptions = type === "select" || type === "multiselect";
  const isList = type === "list";

  return (
    <section className="card">
      <h2>{t("Benutzerdefinierte Felder")}</h2>
      <p className="muted">{t("Eigene Felder für Geräte, Clients und Standorte – manuell oder per Collector-Task (JSON) befüllbar.")}</p>

      <table className="table">
        <thead><tr><th>{t("Ebene")}</th><th>{t("Name")}</th><th>{t("Typ")}</th><th>{t("Optionen")}</th><th>{t("Pflicht")}</th><th></th></tr></thead>
        <tbody>
          {(data ?? []).map((f) => (
            <tr key={f.id}>
              <td className="muted">{t(FIELD_MODELS[f.model] ?? f.model)}</td>
              <td className="link-strong">{f.name}</td>
              <td>{t(FIELD_TYPES[f.type] ?? f.type)}</td>
              <td className="muted small">{f.options.join(", ") || "—"}</td>
              <td>{f.required ? "ja" : "—"}</td>
              <td>
                <button className="btn ghost sm" onClick={() => startEdit(f)}>{t("Bearbeiten")}</button>
                <button className="btn ghost sm" onClick={() => remove.mutate(f.id)}>{t("Löschen")}</button>
              </td>
            </tr>
          ))}
          {(data ?? []).length === 0 && <tr><td colSpan={6} className="empty">{t("Noch keine Felder.")}</td></tr>}
        </tbody>
      </table>

      <form className="inline-form" style={{ marginTop: 10, flexWrap: "wrap" }} onSubmit={(e) => { e.preventDefault(); if (name) save.mutate(); }}>
        <select value={model} onChange={(e) => setModel(e.target.value as "device" | "client" | "site")} disabled={!!editId}>
          {Object.entries(FIELD_MODELS).map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}
        </select>
        <input placeholder={t("Feldname")} value={name} onChange={(e) => setName(e.target.value)} />
        <select value={type} onChange={(e) => setType(e.target.value as CustomFieldType)}>
          {Object.entries(FIELD_TYPES).map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}
        </select>
        {needsOptions && <input placeholder={t("Optionen (kommagetrennt)")} value={options} onChange={(e) => setOptions(e.target.value)} />}
        <input placeholder={t("Standardwert")} value={def} onChange={(e) => setDef(e.target.value)} />
        <label className="chip"><input type="checkbox" checked={required} onChange={(e) => setRequired(e.target.checked)} /> {t("Pflicht")}</label>
        {isList && (
          <>
            <label className="chip" title={t("Nur der Agent/Collector befüllt dieses Feld; Nutzer können nichts ändern.")}><input type="checkbox" checked={managed} onChange={(e) => setManaged(e.target.checked)} /> {t("Agent-verwaltet")}</label>
            <label className="chip" title={t("Einträge als klickbare Links darstellen.")}><input type="checkbox" checked={link} onChange={(e) => setLink(e.target.checked)} /> {t("Als Link")}</label>
            <label className="chip" title={t("Einträge lassen sich anhaken; die Auswahl landet im Feld „<name>_selected\".")}><input type="checkbox" checked={selectable} onChange={(e) => setSelectable(e.target.checked)} /> {t("Auswählbar")}</label>
          </>
        )}
        <button className="btn primary" type="submit" disabled={save.isPending}>{editId ? t("Speichern") : t("+ Feld")}</button>
        {editId && <button type="button" className="btn ghost" onClick={reset}>Abbrechen</button>}
      </form>
    </section>
  );
}

function Alerts() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data: alerts } = useQuery({ queryKey: ["alerts"], queryFn: () => api.get<AlertsResponse>("/settings/alerts") });
  const { data: providers } = useQuery({ queryKey: ["alert-providers"], queryFn: () => api.get<AlertProvider[]>("/settings/alert-providers") });
  const [editing, setEditing] = useState<AlertChannel | "new" | null>(null);
  const [testState, setTestState] = useState<Record<string, string>>({});
  const inval = () => qc.invalidateQueries({ queryKey: ["alerts"] });

  const setEnabled = useMutation({ mutationFn: (en: boolean) => api.put("/settings/alerts", { enabled: en, alert_software: alerts?.alert_software ?? false }), onSuccess: inval });
  const setSoftware = useMutation({ mutationFn: (on: boolean) => api.put("/settings/alerts", { enabled: alerts?.enabled ?? false, alert_software: on }), onSuccess: inval });
  const setOffline = useMutation({ mutationFn: (on: boolean) => api.put("/settings/alerts", { enabled: alerts?.enabled ?? false, alert_offline: on }), onSuccess: inval });
  const setAfterRemediation = useMutation({ mutationFn: (on: boolean) => api.put("/settings/alerts", { enabled: alerts?.enabled ?? false, alert_after_remediation: on }), onSuccess: inval });
  const toggleCh = useMutation({
    mutationFn: (ch: AlertChannel) => api.put(`/settings/alert-channels/${ch.id}`, { name: ch.name, enabled: !ch.enabled, config: ch.config }),
    onSuccess: inval,
  });
  const removeCh = useMutation({ mutationFn: (id: string) => api.del(`/settings/alert-channels/${id}`), onSuccess: inval });
  const testCh = useMutation({
    mutationFn: (id: string) => api.post(`/settings/alert-channels/${id}/test`),
    onMutate: (id) => setTestState((s) => ({ ...s, [id]: "…" })),
    onSuccess: (_d, id) => setTestState((s) => ({ ...s, [id]: "✓ gesendet" })),
    onError: (e: unknown, id) => setTestState((s) => ({ ...s, [id]: "✗ " + (e instanceof ApiError ? e.message : t("Fehler")) })),
  });

  const channels = alerts?.channels ?? [];
  const provLabel = (ty: string) => providers?.find((p) => p.type === ty)?.label ?? ty;

  return (
    <section className="card">
      <h2>{t("Alerting bei Check-Fehlern")}</h2>
      <p className="muted">{t("Benachrichtigung über beliebige Kanäle, wenn ein Check neu fehlschlägt.")}</p>
      <label className="chip" style={{ width: "fit-content", marginBottom: 8 }}>
        <input type="checkbox" checked={alerts?.enabled ?? false} onChange={(e) => setEnabled.mutate(e.target.checked)} /> {t("Alerting aktiviert")}
      </label>
      <label className="chip" style={{ width: "fit-content", marginBottom: 8 }}>
        <input type="checkbox" checked={alerts?.alert_software ?? false} disabled={!alerts?.enabled} onChange={(e) => setSoftware.mutate(e.target.checked)} /> {t("Auch bei Software-Änderungen benachrichtigen")}
      </label>
      <label className="chip" style={{ width: "fit-content", marginBottom: 8 }}
        title={t("Meldet, wenn ein Gerät offline geht und wenn es wieder online ist. Lässt sich zusätzlich je Kanal, per Richtlinie (Client/Standort/Gerät) und direkt am Gerät abschalten.")}>
        <input type="checkbox" checked={alerts?.alert_offline ?? true} disabled={!alerts?.enabled} onChange={(e) => setOffline.mutate(e.target.checked)} /> {t("Offline/Online-Meldungen senden")}
      </label>
      <label className="chip" style={{ width: "fit-content", marginBottom: 12 }}
        title={t("An: Ein Check mit Auto-Remediation meldet erst, wenn er nach dem Remediation-Lauf immer noch fehlschlägt; heilt er sich selbst, bleibt es still. Aus: jeder Fehlschlag wird sofort gemeldet, auch wenn gerade eine Remediation läuft (Verhalten vor 0.16.3).")}>
        <input type="checkbox" checked={alerts?.alert_after_remediation ?? true} disabled={!alerts?.enabled} onChange={(e) => setAfterRemediation.mutate(e.target.checked)} /> {t("Bei Auto-Remediation erst melden, wenn sie nicht geholfen hat")}
      </label>

      <table className="table">
        <thead><tr><th>{t("Name")}</th><th>{t("Typ")}</th><th>{t("Aktiv")}</th><th>{t("Test")}</th><th></th></tr></thead>
        <tbody>
          {channels.map((ch) => (
            <tr key={ch.id}>
              <td>{ch.name || "—"}</td>
              <td className="muted">{provLabel(ch.type)}</td>
              <td>
                <label className="chip"><input type="checkbox" checked={ch.enabled} onChange={() => toggleCh.mutate(ch)} /></label>
              </td>
              <td>
                <button className="btn ghost sm" onClick={() => testCh.mutate(ch.id)} disabled={testCh.isPending}>Test</button>
                {testState[ch.id] && <span className="muted small" style={{ marginLeft: 6 }}>{testState[ch.id]}</span>}
              </td>
              <td>
                <button className="btn ghost sm" onClick={() => setEditing(ch)}>Bearbeiten</button>
                <button className="btn ghost sm" onClick={() => removeCh.mutate(ch.id)}>Löschen</button>
              </td>
            </tr>
          ))}
          {channels.length === 0 && <tr><td colSpan={5} className="empty">{t("Noch keine Kanäle.")}</td></tr>}
        </tbody>
      </table>

      <div style={{ marginTop: 10 }}>
        <button className="btn primary" onClick={() => setEditing("new")}>{t("Kanal hinzufügen")}</button>
      </div>

      {editing && providers && (
        <ChannelForm
          providers={providers}
          channel={editing === "new" ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={inval}
        />
      )}
    </section>
  );
}

function ChannelForm({ providers, channel, onClose, onSaved }: {
  providers: AlertProvider[];
  channel: AlertChannel | null;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useI18n();
  const isEdit = !!channel;
  const [type, setType] = useState(channel?.type ?? providers[0]?.type ?? "");
  const [name, setName] = useState(channel?.name ?? "");
  const [config, setConfig] = useState<Record<string, string>>(channel?.config ?? {});
  const [minSeverity, setMinSeverity] = useState<"warning" | "critical">(channel?.min_severity ?? "warning");
  const [assignments, setAssignments] = useState<ChannelScope[]>(channel?.assignments ?? []);
  const [offlineAlerts, setOfflineAlerts] = useState(channel?.offline_alerts ?? true);
  const [aType, setAType] = useState<"client" | "site" | "device">("client");
  const [aTarget, setATarget] = useState("");
  const prov = providers.find((p) => p.type === type);
  const set = (k: string, v: string) => setConfig((c) => ({ ...c, [k]: v }));

  const { data: tree } = useQuery({ queryKey: ["clients"], queryFn: () => api.get<ClientTree>("/clients") });
  const { data: devices } = useQuery({ queryKey: ["devices"], queryFn: () => api.get<Device[]>("/devices") });
  const targets =
    aType === "client" ? (tree?.clients ?? []).map((c) => ({ id: c.id, name: c.name }))
    : aType === "site" ? (tree?.clients ?? []).flatMap((c) => (c.sites ?? []).map((s) => ({ id: s.id, name: `${c.name} › ${s.name}` })))
    : (devices ?? []).map((d) => ({ id: d.id, name: d.hostname }));
  const targetName = (t: ChannelScope) =>
    (t.target_type === "client" ? (tree?.clients ?? []).find((c) => c.id === t.target_id)?.name
      : t.target_type === "site" ? (tree?.clients ?? []).flatMap((c) => c.sites ?? []).find((s) => s.id === t.target_id)?.name
      : (devices ?? []).find((d) => d.id === t.target_id)?.hostname) ?? t.target_id;
  const addScope = () => {
    if (!aTarget || assignments.some((a) => a.target_type === aType && a.target_id === aTarget)) return;
    setAssignments((a) => [...a, { target_type: aType, target_id: aTarget }]);
    setATarget("");
  };

  const save = useMutation({
    mutationFn: () => {
      const body = { name, config, min_severity: minSeverity, assignments, offline_alerts: offlineAlerts };
      return isEdit
        ? api.put(`/settings/alert-channels/${channel!.id}`, { ...body, enabled: channel!.enabled })
        : api.post("/settings/alert-channels", { ...body, type, enabled: true });
    },
    onSuccess: () => { onSaved(); onClose(); },
  });

  return (
    <div className="card" style={{ marginTop: 12, background: "var(--surface-2, #f7f8fa)" }}>
      <h3>{isEdit ? t("Kanal bearbeiten") : t("Neuer Kanal")}</h3>
      <div className="inline-form">
        <label className="num">Typ
          <select value={type} onChange={(e) => { setType(e.target.value); setConfig({}); }} disabled={isEdit}>
            {providers.map((p) => <option key={p.type} value={p.type}>{p.label}</option>)}
          </select>
        </label>
        <input placeholder={t("Name (frei wählbar)")} value={name} onChange={(e) => setName(e.target.value)} />
      </div>
      <div style={{ display: "flex", flexDirection: "column", gap: 8, marginTop: 8, maxWidth: 520 }}>
        {prov?.fields.map((f) => {
          const val = config[f.key] ?? "";
          if (f.type === "checkbox") {
            return (
              <label key={f.key} className="chip" style={{ width: "fit-content" }}>
                <input type="checkbox" checked={val === "true"} onChange={(e) => set(f.key, e.target.checked ? "true" : "false")} /> {f.label}
              </label>
            );
          }
          return (
            <label key={f.key} className="field">
              <span className="muted small">{f.label}{f.required ? " *" : ""}</span>
              <input
                type={f.type === "password" ? "password" : f.type === "number" ? "number" : "text"}
                value={val}
                placeholder={f.type === "password" && isEdit ? "leer = unverändert" : f.help ?? ""}
                onChange={(e) => set(f.key, e.target.value)}
              />
              {f.help && <span className="muted small">{f.help}</span>}
            </label>
          );
        })}
      </div>

      <h4 style={{ marginBottom: 4 }}>{t("Schweregrad")}</h4>
      <select value={minSeverity} onChange={(e) => setMinSeverity(e.target.value as "warning" | "critical")}>
        <option value="warning">{t("Bei jedem Fehler benachrichtigen")}</option>
        <option value="critical">{t("Nur bei kritischen Checks")}</option>
      </select>
      <label className="chip" style={{ width: "fit-content", marginTop: 8 }}>
        <input type="checkbox" checked={offlineAlerts} onChange={(e) => setOfflineAlerts(e.target.checked)} /> {t("Offline/Online-Meldungen über diesen Kanal")}
      </label>

      <h4 style={{ marginBottom: 4, marginTop: 14 }}>{t("Geltungsbereich")}</h4>
      <p className="muted small" style={{ marginTop: 0 }}>
        {assignments.length === 0 ? "Global – gilt für alle Geräte." : "Gilt nur für die folgenden Ziele:"}
      </p>
      {assignments.map((a, i) => (
        <div key={i} className="list-row">
          <span className="muted small">{a.target_type === "client" ? "Client" : a.target_type === "site" ? "Standort" : "Gerät"}: {targetName(a)}</span>
          <button className="btn ghost sm" onClick={() => setAssignments((arr) => arr.filter((_, j) => j !== i))}>×</button>
        </div>
      ))}
      <div className="inline-form" style={{ marginTop: 6 }}>
        <select value={aType} onChange={(e) => { setAType(e.target.value as "client" | "site" | "device"); setATarget(""); }}>
          <option value="client">{t("Client")}</option>
          <option value="site">{t("Standort")}</option>
          <option value="device">{t("Gerät")}</option>
        </select>
        <select value={aTarget} onChange={(e) => setATarget(e.target.value)}>
          <option value="">{t("— wählen —")}</option>
          {targets.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
        </select>
        <button className="btn" onClick={addScope} disabled={!aTarget}>+ {t("Ziel")}</button>
      </div>

      <div style={{ marginTop: 14 }}>
        <button className="btn primary" onClick={() => save.mutate()} disabled={save.isPending}>Speichern</button>
        <button className="btn ghost" onClick={onClose}>Abbrechen</button>
        {save.isError && <span className="muted small" style={{ marginLeft: 10 }}>{save.error instanceof ApiError ? save.error.message : "Fehler"}</span>}
      </div>
    </div>
  );
}

function Tokens() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const [label, setLabel] = useState("");
  const [maxUses, setMaxUses] = useState(0);
  const [expiresInH, setExpiresInH] = useState(24);
  const [created, setCreated] = useState<EnrollmentToken | null>(null);

  const { data } = useQuery({ queryKey: ["tokens"], queryFn: () => api.get<EnrollmentToken[]>("/enrollment-tokens") });
  const create = useMutation({
    mutationFn: () =>
      api.post<EnrollmentToken>("/enrollment-tokens", { label, max_uses: maxUses, expires_in_hours: expiresInH }),
    onSuccess: (t) => {
      setCreated(t);
      setLabel("");
      qc.invalidateQueries({ queryKey: ["tokens"] });
    },
  });
  const remove = useMutation({
    mutationFn: (id: string) => api.del(`/enrollment-tokens/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["tokens"] }),
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };

  return (
    <section className="card">
      <h2>{t("Enrollment-Tokens")}</h2>
      <p className="muted">{t("Werden per GPO an die Agents verteilt und beim ersten Start gegen ein Agent-Token getauscht.")}</p>

      <form className="inline-form" onSubmit={submit}>
        <input placeholder={t("Bezeichnung")} value={label} onChange={(e) => setLabel(e.target.value)} />
        <label className="num">{t("Max. Nutzungen")}<input type="number" min={0} value={maxUses} onChange={(e) => setMaxUses(+e.target.value)} /></label>
        <label className="num">{t("Gültig (Std., max. 8760)")}<input type="number" min={1} max={8760} value={expiresInH} onChange={(e) => setExpiresInH(+e.target.value)} /></label>
        <button className="btn primary" type="submit" disabled={create.isPending}>{t("Erzeugen")}</button>
      </form>

      {created?.token && (
        <div className="token-reveal">
          <strong>{t("Token (nur jetzt sichtbar):")}</strong>
          <code className="mono">{created.token}</code>
          <button className="btn ghost sm" onClick={() => navigator.clipboard.writeText(created.token!)}>{t("Kopieren")}</button>
          <EnrollWatcher tokenId={created.id} />
        </div>
      )}

      <table className="table">
        <thead><tr><th>{t("Bezeichnung")}</th><th>{t("Nutzungen")}</th><th>{t("Läuft ab")}</th><th>{t("Erstellt von")}</th><th></th></tr></thead>
        <tbody>
          {(data ?? []).map((tok) => (
            <tr key={tok.id}>
              <td>{tok.label || "—"}</td>
              <td>{tok.used_count}{tok.max_uses ? ` / ${tok.max_uses}` : ""}</td>
              <td className="muted">{tok.expires_at ? new Date(tok.expires_at).toLocaleString() : t("nie")}</td>
              <td className="muted">{tok.created_by}</td>
              <td><button className="btn ghost sm" onClick={() => remove.mutate(tok.id)}>{t("Widerrufen")}</button></td>
            </tr>
          ))}
          {(data ?? []).length === 0 && <tr><td colSpan={5} className="empty">{t("Keine Tokens.")}</td></tr>}
        </tbody>
      </table>
    </section>
  );
}

function Users() {
  const { t } = useI18n();
  const { user: me } = useAuth();
  const qc = useQueryClient();
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [roleSel, setRoleSel] = useState("builtin:viewer"); // "builtin:<role>" | "custom:<id>"

  const { data } = useQuery({ queryKey: ["users"], queryFn: () => api.get<User[]>("/users") });
  const { data: rolesData } = useQuery({ queryKey: ["roles"], queryFn: () => api.get<{ roles: CustomRole[] }>("/roles") });
  const customRoles = rolesData?.roles ?? [];
  const invalidate = () => qc.invalidateQueries({ queryKey: ["users"] });

  // decode/encode der kombinierten Auswahl -> API-Felder {role, custom_role_id}.
  const encode = (u: User) => u.custom_role_id ? `custom:${u.custom_role_id}` : `builtin:${u.role}`;
  const toFields = (sel: string) => sel.startsWith("custom:")
    ? { role: "viewer", custom_role_id: sel.slice(7) }
    : { role: sel.slice(8), custom_role_id: "" };

  const create = useMutation({
    mutationFn: () => api.post<User>("/users", { username, email, password, ...toFields(roleSel) }),
    onSuccess: () => { setUsername(""); setEmail(""); setPassword(""); invalidate(); },
  });
  const setUserRole = useMutation({
    mutationFn: ({ id, sel }: { id: string; sel: string }) => api.put(`/users/${id}`, toFields(sel)),
    onSuccess: invalidate,
  });
  const reset2fa = useMutation({
    mutationFn: (id: string) => api.post(`/users/${id}/reset-2fa`),
    onSuccess: invalidate,
  });
  const del = useMutation({
    mutationFn: (id: string) => api.del(`/users/${id}`),
    onSuccess: invalidate,
    onError: (e) => notify((e as Error).message),
  });
  const [scopeUser, setScopeUser] = useState<User | null>(null);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (username && password) create.mutate();
  };

  const roleOptions = (
    <>
      <option value="builtin:viewer">{t("Viewer (nur lesen)")}</option>
      <option value="builtin:technician">{t("Techniker (bedienen)")}</option>
      <option value="builtin:admin">{t("Admin (alles)")}</option>
      {customRoles.length > 0 && <optgroup label={t("Eigene Rollen")}>
        {customRoles.map((r) => <option key={r.id} value={`custom:${r.id}`}>{r.name}</option>)}
      </optgroup>}
    </>
  );

  return (
    <section className="card">
      <h2>{t("Benutzer")}</h2>
      <form className="inline-form" onSubmit={submit}>
        <input placeholder={t("Benutzername")} value={username} onChange={(e) => setUsername(e.target.value)} />
        <input placeholder={t("E-Mail")} value={email} onChange={(e) => setEmail(e.target.value)} />
        <input type="password" placeholder={t("Passwort")} value={password} onChange={(e) => setPassword(e.target.value)} />
        <select value={roleSel} onChange={(e) => setRoleSel(e.target.value)}>{roleOptions}</select>
        <button className="btn primary" type="submit" disabled={create.isPending}>{t("Anlegen")}</button>
      </form>

      <table className="table">
        <thead><tr><th>{t("Benutzer")}</th><th>{t("E-Mail")}</th><th>{t("Rolle")}</th><th>2FA</th><th>{t("Quelle")}</th><th>{t("Letzte Anmeldung")}</th><th></th></tr></thead>
        <tbody>
          {(data ?? []).map((u) => (
            <tr key={u.id}>
              <td>{u.username}</td>
              <td className="muted">{u.email || "—"}</td>
              <td>
                <select value={encode(u)} onChange={(e) => setUserRole.mutate({ id: u.id, sel: e.target.value })}>{roleOptions}</select>
              </td>
              <td>{u.totp_enabled ? <span className="badge badge-online">{t("aktiv")}</span> : <span className="muted small">—</span>}</td>
              <td className="muted">{u.auth_source === "ldap" ? t("Verzeichnis") : u.auth_source === "oidc" ? "SSO" : t("lokal")}</td>
              <td className="muted">{u.last_login ? new Date(u.last_login).toLocaleString() : "—"}</td>
              <td>
                {u.role !== "admin" && (
                  <button className="btn ghost sm" onClick={() => setScopeUser(u)}>{t("Bereich")}</button>
                )}
                {u.totp_enabled && (
                  <button className="btn ghost sm" disabled={reset2fa.isPending}
                    onClick={async () => await ask(t("2FA für „{name}“ zurücksetzen? Der Nutzer muss es beim nächsten Login neu einrichten.", { name: u.username })) && reset2fa.mutate(u.id)}>
                    {t("2FA zurücksetzen")}
                  </button>
                )}
                {u.id !== me?.id && (
                  <button className="btn ghost sm" disabled={del.isPending}
                    onClick={async () => await ask(t("Benutzer „{name}“ wirklich löschen?", { name: u.username })) && del.mutate(u.id)}>
                    {t("Löschen")}
                  </button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {scopeUser && <ScopeEditor user={scopeUser} onClose={() => setScopeUser(null)} />}
    </section>
  );
}

// ScopeEditor begrenzt einen Benutzer auf bestimmte Kunden/Standorte (Daten-Scope).
// Ohne Auswahl sieht der Benutzer alles.
function ScopeEditor({ user, onClose }: { user: User; onClose: () => void }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data: tree } = useQuery({ queryKey: ["clients"], queryFn: () => api.get<ClientTree>("/clients") });
  const { data: scope } = useQuery({ queryKey: ["user-scope", user.id], queryFn: () => api.get<{ clients: string[]; sites: string[] }>(`/users/${user.id}/scope`) });
  const [clients, setClients] = useState<string[] | null>(null);
  const [sites, setSites] = useState<string[] | null>(null);
  // erst initialisieren, sobald der gespeicherte Scope geladen ist.
  const cl = clients ?? scope?.clients ?? [];
  const si = sites ?? scope?.sites ?? [];
  const toggle = (arr: string[], set: (v: string[]) => void, id: string) =>
    set(arr.includes(id) ? arr.filter((x) => x !== id) : [...arr, id]);

  const save = useMutation({
    mutationFn: () => api.put(`/users/${user.id}/scope`, { clients: cl, sites: si }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ["user-scope", user.id] }); onClose(); },
  });

  const unrestricted = cl.length === 0 && si.length === 0;
  return (
    <div className="scope-editor">
      <div className="scope-head">
        <strong>{t("Sichtbarer Bereich für {name}", { name: user.username })}</strong>
        <span className="muted small">{unrestricted ? t("(nichts ausgewählt = sieht alles)") : t("(auf Auswahl begrenzt)")}</span>
      </div>
      <div className="scope-tree">
        {(tree?.clients ?? []).map((c) => (
          <div key={c.id} className="scope-client">
            <div className="scope-client-head">
              <label className="perm-item">
                <input type="checkbox" checked={cl.includes(c.id)} onChange={() => toggle(cl, (v) => setClients(v), c.id)} />
                <strong>{c.name}</strong>
              </label>
              <span className="scope-client-hint">· {t("ganze Firma")}</span>
            </div>
            {(c.sites ?? []).length > 0 && (
              <div className="scope-sites">
                {(c.sites ?? []).map((st) => (
                  <label key={st.id} className="perm-item" style={{ opacity: cl.includes(c.id) ? 0.55 : 1 }}>
                    <input type="checkbox" checked={cl.includes(c.id) || si.includes(st.id)} disabled={cl.includes(c.id)}
                      onChange={() => toggle(si, (v) => setSites(v), st.id)} />
                    {st.name}
                  </label>
                ))}
              </div>
            )}
          </div>
        ))}
        {(tree?.clients ?? []).length === 0 && <p className="muted small">{t("Noch keine Firmen/Standorte angelegt.")}</p>}
      </div>
      <div className="actions">
        <button className="btn primary sm" disabled={save.isPending} onClick={() => save.mutate()}>{t("Speichern")}</button>
        <button className="btn ghost sm" onClick={onClose}>{t("Abbrechen")}</button>
      </div>
    </div>
  );
}
