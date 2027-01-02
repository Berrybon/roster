import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useI18n } from "../i18n";
import { api } from "../api";
import type { Device, ProxmoxGuest } from "../types";
import { formatBytes } from "../pages/Devices";
import { relTime } from "./StatusBadge";
import { cmdFinished } from "../pollCmd";
import { ask } from "../dialogs";

type Action = "start" | "shutdown" | "stop" | "reboot";

// Backup gilt als veraltet, wenn es älter als dieser Wert ist – nur für die Anzeige.
// Die verbindliche Schwelle setzt der Check „Proxmox-Backups" in der Richtlinie.
const STALE_HOURS = 26;

// replicatedFresh meldet, ob eine ZFS-Pull-Replikation (z. B. Miyagi via zsync-Property)
// aktuell ist – sie läuft komplett am PVE-Backup-Subsystem vorbei und ist daher sonst
// für backup_at/backup_job unsichtbar.
function replicatedFresh(g: ProxmoxGuest, hours = STALE_HOURS): boolean {
  return !!g.replicated_at && Date.now() - new Date(g.replicated_at).getTime() <= hours * 3600_000;
}

// BackupRules sind die Regeln, nach denen Plaketten und Zusammenfassung werten. Ohne
// Angabe gelten die Vorgaben (26 h, Backup-Job verlangt, gestoppte zählen mit); die
// Überwachung ohne Agent reicht ihre eingestellten Regeln durch, damit Liste und
// Zusammenfassung übereinstimmen.
export interface BackupRules {
  maxAgeHours?: number;
  requireJob?: boolean;
  includeStopped?: boolean;
  excludeVMIDs?: string;
}

// backupState fasst den Backup-Stand eines Gasts für Plakette und Zusammenfassung zusammen.
export function backupState(g: ProxmoxGuest, r: BackupRules = {}): "ok" | "stale" | "failed" | "none" | "nojob" | "replicated" {
  const hours = r.maxAgeHours && r.maxAgeHours > 0 ? r.maxAgeHours : STALE_HOURS;
  if (g.backup_task_status === "failed") return "failed";
  if (!g.backup_at) return replicatedFresh(g, hours) ? "replicated" : "none";
  if (Date.now() - new Date(g.backup_at).getTime() > hours * 3600_000) {
    return replicatedFresh(g, hours) ? "replicated" : "stale";
  }
  if (g.backup_job === false && !replicatedFresh(g, hours)) return "nojob";
  return "ok";
}

// backupProblem: zählt der Gast nach den Regeln als Problem?
export function backupProblem(g: ProxmoxGuest, r: BackupRules = {}): boolean {
  if (g.template) return false;
  if (r.includeStopped === false && g.status !== "running") return false;
  if (r.excludeVMIDs && r.excludeVMIDs.split(/[\s,;]+/).some((id) => id !== "" && Number(id) === g.vmid)) return false;
  const st = backupState(g, r);
  if (st === "nojob") return r.requireJob !== false;
  return st !== "ok" && st !== "replicated";
}

function uptimeText(sec?: number): string {
  if (!sec) return "—";
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  return d > 0 ? `${d}d ${h}h` : `${h}h ${Math.floor((sec % 3600) / 60)}m`;
}

// ProxmoxPanel zeigt die vom Agent auf einem Proxmox-VE-Host gemeldeten VMs und
// Container samt Backup-Status. Mit Bedienrecht lassen sich Gäste starten,
// herunterfahren, hart stoppen und neu starten – der Agent führt das per pvesh aus,
// der neue Zustand kommt mit dem folgenden Checkin.
// onControl ersetzt den Weg über den Agent (z. B. Überwachung ohne Agent: der Server
// schaltet über die API-Integration); liefert die Meldung für die Anzeige.
export function ProxmoxPanel({ device, canOperate, hideHint, onControl, rules }: {
  device: Device; canOperate?: boolean; hideHint?: boolean;
  onControl?: (g: ProxmoxGuest, action: Action) => Promise<string>;
  rules?: BackupRules;
}) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const guests = device.proxmox_guests ?? [];
  const [busy, setBusy] = useState<number | null>(null);
  const [message, setMessage] = useState<{ text: string; bad: boolean } | null>(null);

  const control = useMutation({
    mutationFn: async (v: { guest: ProxmoxGuest; action: Action }) => {
      setBusy(v.guest.vmid);
      setMessage(null);
      if (onControl) return onControl(v.guest, v.action);
      const { command_id } = await api.post<{ command_id: string }>(`/devices/${device.id}/proxmox-control`, {
        node: v.guest.node, type: v.guest.type, vmid: v.guest.vmid, action: v.action,
      });
      // Herunterfahren kann dauern – bis zu 3 Minuten auf das Ergebnis warten.
      for (let i = 0; i < 180; i++) {
        await new Promise((r) => setTimeout(r, 1000));
        const cmd = await api.get<{ status: string; exit_code: number; output?: string }>(`/commands/${command_id}`);
        if (cmdFinished(cmd)) {
          if (cmd.exit_code !== 0) throw new Error(cmd.output || t("Aktion fehlgeschlagen."));
          return cmd.output ?? "";
        }
      }
      return t("Aktion läuft noch – der Status aktualisiert sich beim nächsten Checkin.");
    },
    onSuccess: (out) => setMessage({ text: out, bad: false }),
    onError: (e: Error) => setMessage({ text: e.message, bad: true }),
    onSettled: () => {
      setBusy(null);
      qc.invalidateQueries({ queryKey: ["device", device.id] });
      setTimeout(() => qc.invalidateQueries({ queryKey: ["device", device.id] }), 2000);
    },
  });

  const act = async (g: ProxmoxGuest, action: Action) => {
    const what = `${g.type === "qemu" ? "VM" : "CT"} ${g.vmid}${g.name ? ` (${g.name})` : ""}`;
    if (action === "stop" && !await ask(t("{what} hart ausschalten? Nicht gespeicherte Daten gehen verloren.", { what }))) return;
    if (action === "reboot" && !await ask(t("{what} neu starten?", { what }))) return;
    control.mutate({ guest: g, action });
  };

  const active = guests.filter((g) => !g.template);
  const running = active.filter((g) => g.status === "running").length;
  const problems = active.filter((g) => backupProblem(g, rules)).length;

  const backupCell = (g: ProxmoxGuest) => {
    if (g.template) return <span className="muted small">—</span>;
    const st = backupState(g, rules);
    const detail = [
      g.backup_at && `${t("Letztes Backup")}: ${new Date(g.backup_at).toLocaleString()}`,
      g.backup_storage && `${t("Speicher")}: ${g.backup_storage}`,
      // Kein Speicher, aber ein Zeitpunkt: der Agent leitet den Stand aus einem
      // erfolgreichen vzdump-Lauf ab, weil das Ziel gerade nicht lesbar ist.
      g.backup_at && !g.backup_storage && t("laut vzdump-Protokoll – Backup-Ziel gerade nicht erreichbar"),
      g.backup_count && `${t("Anzahl")}: ${g.backup_count}`,
      g.backup_task_at && `${t("Letzter Lauf")}: ${new Date(g.backup_task_at).toLocaleString()}`,
      g.backup_task_msg,
      g.backup_changed_pct != null && t("Geändert seit dem vorigen Backup: {pct} %{size}", {
        pct: g.backup_changed_pct.toFixed(1), size: g.backup_changed_bytes ? ` (${formatBytes(g.backup_changed_bytes)})` : "" }),
      g.replicated_at && `${t("ZFS-Replikation")} (${g.replication_label || "zsync"}): ${new Date(g.replicated_at).toLocaleString()}`,
      g.backup_job === false && g.replicated_at && t("Kein Proxmox-Job – zuletzt per ZFS-Replikation gesichert"),
    ].filter(Boolean).join("\n");
    return (
      <span title={detail}>
        {st === "failed" && <span className="badge badge-offline">{t("fehlgeschlagen")}</span>}
        {st === "none" && <span className="badge badge-offline">{t("kein Backup")}</span>}
        {st === "stale" && <span className="badge badge-warn">{relTime(g.backup_at)}</span>}
        {st === "replicated" && <span className="badge badge-online">{t("ZFS-repliziert")} {relTime(g.replicated_at)}</span>}
        {(st === "ok" || st === "nojob") && <span className="badge badge-online">{relTime(g.backup_at)}</span>}
        {g.backup_size ? <span className="muted small" style={{ marginLeft: 6 }}>{formatBytes(g.backup_size)}</span> : null}
        {g.backup_changed_pct != null && (
          <span className="muted small" style={{ marginLeft: 6 }} title={t("Geändert seit dem vorigen Backup")}>Δ {g.backup_changed_pct < 1 ? "<1" : g.backup_changed_pct.toFixed(0)} %</span>
        )}
        {g.backup_job === false && st !== "replicated" && (
          <span className={`badge ${rules?.requireJob === false ? "badge-unknown" : "badge-warn"}`} style={{ marginLeft: 6 }}
            title={rules?.requireJob === false ? t("Backup-Job wird hier nicht verlangt") : undefined}>{t("kein Backup-Job")}</span>
        )}
        {st === "failed" && g.backup_task_msg && <div className="muted small">{g.backup_task_msg}</div>}
      </span>
    );
  };

  return (
    <section className="card" style={{ marginTop: 12 }}>
      <h3 className="muted small" style={{ display: "flex", alignItems: "center", gap: 8, margin: 0, flexWrap: "wrap" }}>
        Proxmox VE {device.proxmox_version !== "unbekannt" ? device.proxmox_version : ""}
        <span className="badge badge-online"><span className="dot" /> {running} {t("laufen")}</span>
        <span className="muted small">/ {active.length} {t("Gäste")}</span>
        {problems > 0
          ? <span className="badge badge-offline">{t("{n} ohne aktuelles Backup", { n: problems })}</span>
          : active.length > 0 && <span className="badge badge-online">{t("Backups aktuell")}</span>}
      </h3>
      {guests.length === 0 ? (
        <p className="muted small">{t("Keine VMs oder Container auf diesem Host.")}</p>
      ) : (
        <div className="scroll-list">
          <table className="table">
            <thead>
              <tr>
                <th>{t("Status")}</th><th>ID</th><th>{t("Name")}</th><th>{t("Ressourcen")}</th>
                <th>{t("Laufzeit")}</th><th>{t("Backup")}</th>{canOperate && <th>{t("Aktion")}</th>}
              </tr>
            </thead>
            <tbody>
              {guests.map((g) => (
                <tr key={`${g.node}-${g.vmid}`} style={g.template ? { opacity: 0.55 } : undefined}>
                  <td>
                    {g.template ? <span className="badge badge-unknown">{t("Vorlage")}</span>
                      : g.status === "running" ? <span className="badge badge-online"><span className="dot" /> {g.status}</span>
                      : <span className="badge badge-offline"><span className="dot" /> {g.status}</span>}
                  </td>
                  <td className="mono small">{g.vmid}</td>
                  <td>
                    <span className="link-strong">{g.name || "—"}</span>
                    <div className="muted small">{g.type === "qemu" ? "VM" : "Container"} · {g.node}</div>
                  </td>
                  <td className="small">
                    {g.cpus ? `${g.cpus} vCPU` : ""}{g.status === "running" && g.cpu !== undefined ? ` · ${(g.cpu * 100).toFixed(0)} %` : ""}
                    <div className="muted small">
                      {g.status === "running" && g.mem ? `${formatBytes(g.mem)} / ` : ""}{formatBytes(g.maxmem ?? 0)} RAM
                      {g.maxdisk ? ` · ${formatBytes(g.maxdisk)}` : ""}
                    </div>
                  </td>
                  <td className="muted small">{g.status === "running" ? uptimeText(g.uptime) : "—"}</td>
                  <td>{backupCell(g)}</td>
                  {canOperate && (
                    <td style={{ whiteSpace: "nowrap" }}>
                      {g.template ? null : busy === g.vmid ? (
                        <span className="muted small">{t("läuft …")}</span>
                      ) : g.status === "running" ? (
                        <>
                          <button className="btn ghost sm" disabled={control.isPending} onClick={() => act(g, "shutdown")}
                            title={t("Sauber herunterfahren (ACPI bzw. Container-Shutdown)")}>{t("Herunterfahren")}</button>
                          <button className="btn ghost sm" style={{ marginLeft: 4 }} disabled={control.isPending} onClick={() => act(g, "reboot")}>{t("Neustart")}</button>
                          <button className="btn ghost sm" style={{ marginLeft: 4 }} disabled={control.isPending} onClick={() => act(g, "stop")}
                            title={t("Sofort ausschalten, wie Stecker ziehen")}>{t("Stoppen")}</button>
                        </>
                      ) : (
                        <button className="btn ghost sm" disabled={control.isPending} onClick={() => act(g, "start")}>{t("Starten")}</button>
                      )}
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {message && <p className={message.bad ? "error small" : "muted small"} style={{ marginTop: 6 }}>{message.text}</p>}
      {!hideHint && (
        <p className="muted small" style={{ marginTop: 6 }}>
          {t("Backups gelten hier ab {h} Stunden als veraltet. Für Alarme den Check „Proxmox-Backups“ in einer Richtlinie zuweisen.", { h: STALE_HOURS })}
        </p>
      )}
    </section>
  );
}
