import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../api";
import { useI18n } from "../i18n";
import { useAuth } from "../auth";
import { ask } from "../dialogs";
import { relTime } from "./StatusBadge";
import { formatBytes } from "../devutil";
import type { PBSServer } from "../types";

// PBSSettings verwaltet Proxmox Backup Server, die der Server ohne Agent überwacht:
// Datastore-Füllstand, Garbage Collection, Verify-/Sync-/Prune-Jobs und fehlgeschlagene
// Verifikationen. Probleme gehen an die Benachrichtigungskanäle ohne Zuordnung.
export function PBSSettings() {
  const { t } = useI18n();
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";
  const qc = useQueryClient();
  const { data: list } = useQuery({ queryKey: ["pbs-servers"], queryFn: () => api.get<PBSServer[]>("/pbs/servers") });
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [tokenId, setTokenId] = useState("");
  const [secret, setSecret] = useState("");
  const [verify, setVerify] = useState(false);
  const [open, setOpen] = useState<string | null>(null);
  const [err, setErr] = useState("");
  const invalidate = () => qc.invalidateQueries({ queryKey: ["pbs-servers"] });
  const add = useMutation({
    mutationFn: () => api.post<PBSServer>("/pbs/servers", { name: name.trim(), base_url: url.trim(), token_id: tokenId.trim(), token_secret: secret.trim(), verify_tls: verify }),
    onSuccess: (p) => { setName(""); setUrl(""); setTokenId(""); setSecret(""); setVerify(false); setErr(""); setOpen(p.id); invalidate(); },
    onError: (e) => setErr(e instanceof ApiError ? e.message : String(e)),
  });
  const del = useMutation({ mutationFn: (id: string) => api.del(`/pbs/servers/${id}`), onSuccess: invalidate });

  return (
    <section className="card">
      <h2>Proxmox Backup Server</h2>
      <p className="muted small">{t("Der Server fragt Backup-Server alle 10 Minuten selbst ab: Datastore-Füllstand, Garbage Collection, Verify-, Sync- und Prune-Jobs sowie fehlgeschlagene Verifikationen. Ein Nur-Lese-Token genügt: Rolle Audit auf / und DatastoreAudit auf den Datastores (für Sync-Jobs RemoteAudit auf /remote) – bei PBS für den Benutzer und den Token.")}</p>
      {(list ?? []).map((p) => (
        <div key={p.id}>
          <div className="list-row">
            <span className="link-strong">{p.name || p.base_url}</span>
            <span className="muted small">{p.base_url} · {p.token_id}{p.version ? ` · PBS ${p.version}` : ""}</span>
            <PBSBadge p={p} />
            <button className="btn ghost sm" onClick={() => setOpen(open === p.id ? null : p.id)}>{t("Details")}</button>
            {isAdmin && <button className="btn danger sm" onClick={async () => await ask(t("Backup-Server „{name}“ entfernen?", { name: p.name || p.base_url }), { danger: true, okLabel: t("Entfernen") }) && del.mutate(p.id)}>×</button>}
          </div>
          {open === p.id && <PBSDetail p={p} isAdmin={isAdmin} />}
        </div>
      ))}
      {isAdmin && (
        <form className="inline-form" style={{ marginTop: 10 }} onSubmit={(e) => { e.preventDefault(); add.mutate(); }}>
          <input placeholder={t("Name")} value={name} onChange={(e) => setName(e.target.value)} />
          <input placeholder="https://pbs.local:8007" value={url} onChange={(e) => setUrl(e.target.value)} style={{ minWidth: 190 }} />
          <input placeholder="roster@pbs!monitor" value={tokenId} onChange={(e) => setTokenId(e.target.value)} style={{ minWidth: 170 }} />
          <input placeholder={t("Token-Secret")} value={secret} onChange={(e) => setSecret(e.target.value)} type="password" style={{ minWidth: 160 }} />
          <label className="check-inline" title={t("Nur aktivieren, wenn der Backup-Server ein gültiges Zertifikat hat.")}>
            <input type="checkbox" checked={verify} onChange={(e) => setVerify(e.target.checked)} /> {t("TLS prüfen")}
          </label>
          <button className="btn primary" type="submit" disabled={add.isPending}>{add.isPending ? t("fragt ab …") : `+ ${t("Backup-Server")}`}</button>
        </form>
      )}
      {err && <p className="error small">{err}</p>}
    </section>
  );
}

function PBSBadge({ p }: { p: PBSServer }) {
  const { t } = useI18n();
  const cls = p.status === "passing" ? "badge-online" : p.status === "failing" ? "badge-offline" : "badge-unknown";
  const label = p.status === "passing" ? t("in Ordnung") : p.status === "failing" ? t("Problem") : p.error ? t("nicht erreichbar") : t("wird abgefragt");
  return <span className={`badge ${cls}`} title={p.error || p.output || ""}>{label}</span>;
}

const JOB_KIND: Record<string, string> = { verify: "Verify", sync: "Sync", prune: "Prune" };

function PBSDetail({ p, isAdmin }: { p: PBSServer; isAdmin: boolean }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const r = p.rules;
  const [usage, setUsage] = useState(String(r.max_usage_pct || ""));
  const [jobAge, setJobAge] = useState(String(r.max_job_age_hours || ""));
  const [gcAge, setGcAge] = useState(String(r.max_gc_age_days || ""));
  const [backupAge, setBackupAge] = useState(r.max_backup_hours ? String(r.max_backup_hours) : "");
  const [unverified, setUnverified] = useState(!!r.fail_unverified);
  const [exclude, setExclude] = useState(r.exclude ?? "");
  const [err, setErr] = useState("");
  const done = { onSuccess: () => { setErr(""); qc.invalidateQueries({ queryKey: ["pbs-servers"] }); }, onError: (e: unknown) => setErr(e instanceof ApiError ? e.message : String(e)) };
  const save = useMutation({
    mutationFn: () => api.put(`/pbs/servers/${p.id}/rules`, {
      max_usage_pct: Number(usage) || 0, max_job_age_hours: Number(jobAge) || 0, max_gc_age_days: Number(gcAge) || 0,
      max_backup_hours: Number(backupAge) || 0, fail_unverified: unverified, exclude: exclude.trim(),
    }), ...done,
  });
  const refresh = useMutation({ mutationFn: () => api.post(`/pbs/servers/${p.id}/refresh`, {}), ...done });
  const stores = p.data?.datastores ?? [];
  const jobs = p.data?.jobs ?? [];
  return (
    <div style={{ paddingLeft: 12, marginBottom: 12 }}>
      <p className="muted small">
        {p.checked_at ? t("Zuletzt abgefragt {when}", { when: relTime(p.checked_at) }) : t("Noch nicht abgefragt")}
        {" · "}<button className="btn ghost sm" onClick={() => refresh.mutate()} disabled={refresh.isPending}>{refresh.isPending ? t("fragt ab …") : t("Jetzt abfragen")}</button>
      </p>
      {p.error && <p className="error small">{p.error}</p>}
      {p.output && <p className={`small ${p.status === "failing" ? "error" : "muted"}`}>{p.output}</p>}
      {stores.length > 0 && (
        <table className="table">
          <thead><tr><th>{t("Datastore")}</th><th>{t("Belegt")}</th><th>{t("Snapshots")}</th><th>{t("Verifikation")}</th><th>{t("Garbage Collection")}</th><th>{t("Jüngster Snapshot")}</th></tr></thead>
          <tbody>
            {stores.map((d) => {
              const warn = r.max_usage_pct > 0 && d.used_pct >= r.max_usage_pct;
              return (
                <tr key={d.name}>
                  <td>{d.name}{d.error && <div className="error small">{d.error}</div>}</td>
                  <td style={{ minWidth: 170 }}>
                    <div className="disk-bar"><span className={`disk-fill ${warn ? "warn" : ""}`} style={{ width: `${Math.min(100, d.used_pct)}%` }} /></div>
                    <span className="small">{d.used_pct.toFixed(1)} % · {formatBytes(d.used)} / {formatBytes(d.total)}</span>
                    {d.full_at && <div className="muted small">{t("voll etwa {when}", { when: new Date(d.full_at).toLocaleDateString() })}</div>}
                  </td>
                  <td className="small">{d.snapshots} {t("in {n} Gruppen", { n: d.groups })}</td>
                  <td className="small">
                    {d.verify_failed > 0 ? <span className="error" title={(d.failed_list ?? []).join("\n")}>{t("{n} fehlgeschlagen", { n: d.verify_failed })}</span> : <span>{t("keine Fehler")}</span>}
                    {d.unverified > 0 && <div className="muted">{t("{n} unverifiziert", { n: d.unverified })}</div>}
                  </td>
                  <td className="small">
                    {!d.gc_state ? <span className="muted">{t("noch nie")}</span> : d.gc_state === "OK" ? <>OK {d.gc_at && <span className="muted">· {relTime(d.gc_at)}</span>}</> : <span className="error">{d.gc_state}</span>}
                    {!!d.gc_pending && <div className="muted">{t("{size} freigebbar", { size: formatBytes(d.gc_pending) })}</div>}
                  </td>
                  <td className="small">{d.last_backup ? relTime(d.last_backup) : "—"}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
      {jobs.length > 0 && (
        <table className="table" style={{ marginTop: 8 }}>
          <thead><tr><th>{t("Job")}</th><th>{t("Datastore")}</th><th>{t("Zeitplan")}</th><th>{t("Letzter Lauf")}</th><th>{t("Nächster Lauf")}</th></tr></thead>
          <tbody>
            {jobs.map((j) => (
              <tr key={j.kind + j.id} className={j.disabled ? "muted" : ""}>
                <td>{JOB_KIND[j.kind]} · {j.id}{j.disabled && <span className="muted small"> ({t("abgeschaltet")})</span>}</td>
                <td className="small">{j.store}{j.remote && <span className="muted"> ← {j.remote}</span>}</td>
                <td className="small">{j.schedule || "—"}</td>
                <td className="small">
                  {!j.state ? <span className="muted">{t("noch nie")}</span> : j.state === "OK" ? <>OK</> : <span className="error">{j.state}</span>}
                  {j.last_at && <span className="muted"> · {relTime(j.last_at)}</span>}
                </td>
                <td className="small">{j.next_at ? new Date(j.next_at).toLocaleString() : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {isAdmin && (
        <form className="inline-form" style={{ marginTop: 8 }} onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
          <label className="num" title={t("0 = aus")}>{t("max. belegt (%)")}<input type="number" min={0} max={100} value={usage} onChange={(e) => setUsage(e.target.value)} /></label>
          <label className="num" title={t("Letzter Lauf eines Verify-, Sync- oder Prune-Jobs älter als das: Problem. 0 = aus")}>{t("Job max. Alter (h)")}<input type="number" min={0} value={jobAge} onChange={(e) => setJobAge(e.target.value)} /></label>
          <label className="num" title={t("0 = aus")}>{t("GC max. Alter (Tage)")}<input type="number" min={0} value={gcAge} onChange={(e) => setGcAge(e.target.value)} /></label>
          <label className="num" title={t("Jüngster Snapshot je Datastore älter als das: Problem. Leer = aus")}>{t("Snapshot max. Alter (h)")}<input type="number" min={0} placeholder="—" value={backupAge} onChange={(e) => setBackupAge(e.target.value)} /></label>
          <label className="chip"><input type="checkbox" checked={unverified} onChange={(e) => setUnverified(e.target.checked)} /> {t("unverifizierte als Problem")}</label>
          <input placeholder={t("Datastores/Jobs ausnehmen")} value={exclude} onChange={(e) => setExclude(e.target.value)} style={{ minWidth: 170 }} />
          <button className="btn primary sm" type="submit" disabled={save.isPending}>{save.isPending ? t("fragt ab …") : t("Speichern")}</button>
        </form>
      )}
      {err && <p className="error small">{err}</p>}
    </div>
  );
}
