import { Fragment, useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { api } from "../api";
import { useI18n } from "../i18n";
import { useAuth } from "../auth";
import { relTime } from "./StatusBadge";
import { ask } from "../dialogs";

export interface SoftwareLicense {
  id: string; name: string; pattern: string; exclude: string; seats: number;
  supplier: string; order_ref: string; expires_at: string; notes: string;
  installed?: number; status?: ("over" | "expiring" | "expired")[];
}
interface LicenseDevice { device_id: string; hostname: string; site_name?: string; client_name?: string; software: string; version: string; last_seen?: string }
interface Preview { devices: number; software: { name: string; devices: number }[] }

const EMPTY: SoftwareLicense = { id: "", name: "", pattern: "", exclude: "", seats: 0, supplier: "", order_ref: "", expires_at: "", notes: "" };

// LicensesTab: gekaufte Lizenzen gegen installierte Software. Zählung im eigenen
// Daten-Scope; anlegen/ändern mit dem Recht „Einstellungen“.
export function LicensesTab() {
  const { t } = useI18n();
  const { hasPerm } = useAuth();
  const canEdit = hasPerm("page.settings");
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({ queryKey: ["licenses"], queryFn: () => api.get<SoftwareLicense[]>("/licenses"), refetchInterval: 60000 });
  const [open, setOpen] = useState<string | null>(null);
  const [edit, setEdit] = useState<SoftwareLicense | null>(null);
  const del = useMutation({
    mutationFn: (id: string) => api.del(`/licenses/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["licenses"] }),
  });
  const statusBadges = (l: SoftwareLicense) => {
    const st = l.status ?? [];
    if (st.length === 0) return <span className="badge badge-online">OK</span>;
    return <>{st.map((s) => s === "over"
      ? <span key={s} className="badge badge-offline">{t("überlizenziert")}</span>
      : s === "expired" ? <span key={s} className="badge badge-offline">{t("abgelaufen")}</span>
      : <span key={s} className="badge badge-warn">{t("läuft bald ab")}</span>)}</>;
  };
  return (
    <section className="card">
      <div className="page-head" style={{ marginBottom: 10 }}>
        <p className="muted small" style={{ margin: 0 }}>{t("Gekaufte Lizenzen gegen die tatsächlich installierte Software. Gezählt wird je Gerät, auf dem ein passendes Programm installiert ist; Alarme bei Über-Lizenzierung und Ablauf gehen an die globalen Alarmkanäle.")}</p>
        {canEdit && !edit && <button className="btn primary" onClick={() => setEdit({ ...EMPTY })}>+ {t("Lizenz")}</button>}
      </div>
      {edit && <LicenseForm initial={edit} onDone={() => setEdit(null)} />}
      {isLoading ? <p className="muted">{t("Lädt…")}</p> : (data ?? []).length === 0 ? (
        <p className="empty">{t("Noch keine Lizenzen erfasst.")}</p>
      ) : (
        <table className="table">
          <thead><tr><th>{t("Produkt")}</th><th>{t("Installiert / Lizenzen")}</th><th>{t("Status")}</th><th>{t("Läuft ab")}</th><th>{t("Lieferant")}</th><th></th></tr></thead>
          <tbody>
            {(data ?? []).map((l) => {
              const used = l.installed ?? 0;
              const pct = l.seats > 0 ? Math.min(100, Math.round((used / l.seats) * 100)) : 0;
              const over = l.seats > 0 && used > l.seats;
              return (
                <Fragment key={l.id}>
                  <tr className="selectable" onClick={() => setOpen(open === l.id ? null : l.id)} style={{ cursor: "pointer" }}>
                    <td><strong>{l.name}</strong><div className="muted small mono">{l.pattern}{l.exclude ? ` − ${l.exclude}` : ""}</div></td>
                    <td style={{ minWidth: 180 }}>
                      <span className={over ? "error" : ""}>{used} / {l.seats > 0 ? l.seats : "∞"}</span>
                      {l.seats > 0 && (
                        <div style={{ height: 6, background: "var(--border)", borderRadius: 3, marginTop: 4 }}>
                          <div style={{ width: `${pct}%`, height: 6, borderRadius: 3, background: over ? "var(--red)" : pct >= 90 ? "var(--orange, #d97706)" : "var(--green, #16a34a)" }} />
                        </div>
                      )}
                    </td>
                    <td>{statusBadges(l)}</td>
                    <td className="muted">{l.expires_at ? new Date(l.expires_at + "T00:00:00").toLocaleDateString() : "—"}</td>
                    <td className="muted">{l.supplier || "—"}{l.order_ref ? <div className="small">{l.order_ref}</div> : null}</td>
                    <td style={{ whiteSpace: "nowrap" }} onClick={(e) => e.stopPropagation()}>
                      {canEdit && <>
                        <button className="btn ghost sm" onClick={() => setEdit(l)}>{t("Bearbeiten")}</button>{" "}
                        <button className="btn ghost sm danger" disabled={del.isPending} onClick={async () => { if (await ask(t("Lizenz „{n}“ löschen?", { n: l.name }))) del.mutate(l.id); }}>{t("Löschen")}</button>
                      </>}
                    </td>
                  </tr>
                  {open === l.id && <tr><td colSpan={6} style={{ background: "var(--bg-subtle, transparent)" }}><LicenseDevices id={l.id} notes={l.notes} /></td></tr>}
                </Fragment>
              );
            })}
          </tbody>
        </table>
      )}
    </section>
  );
}

function LicenseDevices({ id, notes }: { id: string; notes: string }) {
  const { t } = useI18n();
  const { data, isLoading } = useQuery({ queryKey: ["license-devices", id], queryFn: () => api.get<LicenseDevice[]>(`/licenses/${id}/devices`) });
  return (
    <div>
      {notes && <p className="small" style={{ whiteSpace: "pre-wrap", marginTop: 0 }}>{notes}</p>}
      {isLoading ? <p className="muted">{t("Lädt…")}</p> : (data ?? []).length === 0 ? <p className="muted small">{t("Auf keinem Gerät installiert.")}</p> : (
        <table className="table compact">
          <thead><tr><th>{t("Gerät")}</th><th>{t("Firma / Standort")}</th><th>{t("Software")}</th><th>{t("Version")}</th><th>{t("Zuletzt gesehen")}</th></tr></thead>
          <tbody>
            {data!.map((d) => (
              <tr key={d.device_id}>
                <td><Link to={`/devices/${d.device_id}`} className="link-strong">{d.hostname}</Link></td>
                <td className="muted">{d.client_name ? `${d.client_name} › ${d.site_name}` : "—"}</td>
                <td>{d.software}</td>
                <td className="mono small">{d.version}</td>
                <td className="muted">{relTime(d.last_seen)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}

function LicenseForm({ initial, onDone }: { initial: SoftwareLicense; onDone: () => void }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const [f, setF] = useState<SoftwareLicense>(initial);
  const [err, setErr] = useState("");
  const [probe, setProbe] = useState({ pattern: initial.pattern, exclude: initial.exclude });
  useEffect(() => {
    const h = setTimeout(() => setProbe({ pattern: f.pattern, exclude: f.exclude }), 400);
    return () => clearTimeout(h);
  }, [f.pattern, f.exclude]);
  const { data: preview } = useQuery({
    queryKey: ["license-preview", probe],
    queryFn: () => api.get<Preview>(`/licenses/preview?pattern=${encodeURIComponent(probe.pattern)}&exclude=${encodeURIComponent(probe.exclude)}`),
    enabled: probe.pattern.trim().length >= 2,
  });
  const save = useMutation({
    mutationFn: () => f.id ? api.put(`/licenses/${f.id}`, f) : api.post("/licenses", f),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ["licenses"] }); onDone(); },
    onError: (e: Error) => setErr(e.message),
  });
  const set = (k: keyof SoftwareLicense) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
    setF({ ...f, [k]: k === "seats" ? Number(e.target.value) : e.target.value });
  return (
    <div className="card" style={{ marginBottom: 14 }}>
      <h3 style={{ marginTop: 0 }}>{f.id ? t("Lizenz bearbeiten") : t("Neue Lizenz")}</h3>
      <div className="kv-grid">
        <label>{t("Produkt")}<input value={f.name} onChange={set("name")} placeholder="Microsoft 365 Apps" maxLength={200} /></label>
        <label>{t("Anzahl Lizenzen")}<input type="number" min={0} value={f.seats} onChange={set("seats")} title={t("0 = nicht begrenzt")} /></label>
        <label>{t("Läuft ab")}<input type="date" value={f.expires_at} onChange={set("expires_at")} /></label>
        <label>{t("Lieferant")}<input value={f.supplier} onChange={set("supplier")} maxLength={200} /></label>
        <label>{t("Bestell-/Vertragsnr.")}<input value={f.order_ref} onChange={set("order_ref")} maxLength={200} /></label>
      </div>
      <div className="kv-grid" style={{ marginTop: 10 }}>
        <label>{t("Software-Name enthält")}<input value={f.pattern} onChange={set("pattern")} placeholder="Microsoft 365*, Microsoft Office Professional*" maxLength={500} /></label>
        <label>{t("außer")}<input value={f.exclude} onChange={set("exclude")} placeholder="Viewer, Proofing, Language Pack" maxLength={500} /></label>
      </div>
      <p className="muted small">{t("Ohne Groß-/Kleinschreibung; * als Platzhalter (ohne * = „enthält“); mehrere Muster mit Komma trennen.")}</p>
      {preview && (
        <div className="small" style={{ marginBottom: 8 }}>
          <strong>{t("Trifft {n} Gerät(e)", { n: preview.devices })}</strong>
          {preview.software.length > 0 && <span className="muted"> · {preview.software.slice(0, 12).map((s) => `${s.name} (${s.devices})`).join(" · ")}{preview.software.length > 12 ? " …" : ""}</span>}
        </div>
      )}
      <label>{t("Notiz")}<textarea className="notes-input" value={f.notes} onChange={set("notes")} maxLength={4000} placeholder={t("z. B. Lizenzart, Ansprechpartner, wo der Schlüssel liegt…")} /></label>
      {err && <p className="error small">{err}</p>}
      <div className="inline-form" style={{ marginTop: 8, marginBottom: 0 }}>
        <button className="btn primary" disabled={!f.name.trim() || !f.pattern.trim() || save.isPending} onClick={() => { setErr(""); save.mutate(); }}>{t("Speichern")}</button>
        <button className="btn ghost" onClick={onDone}>{t("Abbrechen")}</button>
      </div>
    </div>
  );
}
