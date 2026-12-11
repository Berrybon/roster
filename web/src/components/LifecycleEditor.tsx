import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { useI18n } from "../i18n";
import type { DeviceLifecycle } from "../types";
import { WarrantyBadge } from "./StatusBadge";

const EMPTY: DeviceLifecycle = { device_id: "", asset_tag: "", purchase_date: "", warranty_end: "", supplier: "", order_ref: "", notes: "" };

// LifecycleEditor pflegt Inventarnummer, Kauf- und Garantiedaten eines Geräts.
export function LifecycleEditor({ id, canEdit }: { id: string; canEdit: boolean }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const key = ["device-lifecycle", id];
  const { data } = useQuery({ queryKey: key, queryFn: () => api.get<DeviceLifecycle>(`/devices/${id}/lifecycle`) });
  const [form, setForm] = useState<DeviceLifecycle>(EMPTY);
  const [msg, setMsg] = useState("");
  useEffect(() => { if (data) setForm(data); }, [data]);
  const save = useMutation({
    mutationFn: () => api.put<DeviceLifecycle>(`/devices/${id}/lifecycle`, form),
    onSuccess: (r) => {
      qc.setQueryData(key, r);
      qc.invalidateQueries({ queryKey: ["device", id] });
      qc.invalidateQueries({ queryKey: ["devices"] });
      qc.invalidateQueries({ queryKey: ["dashboard"] });
      setMsg(t("Gespeichert."));
    },
    onError: (e: Error) => setMsg(e.message),
  });
  const dirty = !!data && (Object.keys(EMPTY) as (keyof DeviceLifecycle)[]).some((k) => (form[k] ?? "") !== (data[k] ?? ""));
  const set = (k: keyof DeviceLifecycle) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => { setMsg(""); setForm({ ...form, [k]: e.target.value }); };
  return (
    <div style={{ marginBottom: 22 }}>
      <h2>{t("Lebenszyklus")} {data?.warranty_status && <WarrantyBadge status={data.warranty_status} date={data.warranty_end} />}</h2>
      <div className="kv-grid">
        <label>{t("Inventarnummer")}<input value={form.asset_tag} onChange={set("asset_tag")} readOnly={!canEdit} maxLength={100} /></label>
        <label>{t("Kaufdatum")}<input type="date" value={form.purchase_date} onChange={set("purchase_date")} readOnly={!canEdit} /></label>
        <label>{t("Garantie bis")}<input type="date" value={form.warranty_end} onChange={set("warranty_end")} readOnly={!canEdit} /></label>
        <label>{t("Lieferant")}<input value={form.supplier} onChange={set("supplier")} readOnly={!canEdit} maxLength={200} /></label>
        <label>{t("Bestell-/Rechnungsnr.")}<input value={form.order_ref} onChange={set("order_ref")} readOnly={!canEdit} maxLength={200} /></label>
      </div>
      <label style={{ marginTop: 10 }}>{t("Vertrag / Bemerkung")}<textarea className="notes-input" value={form.notes} onChange={set("notes")} readOnly={!canEdit} maxLength={4000} placeholder={canEdit ? t("z. B. Garantiestufe, Ansprechpartner, Vertragsnummer…") : ""} /></label>
      {canEdit && (
        <div className="inline-form" style={{ marginTop: 8, marginBottom: 0 }}>
          <button className="btn primary sm" disabled={!dirty || save.isPending} onClick={() => save.mutate()}>{t("Speichern")}</button>
          {dirty && <button className="btn ghost sm" onClick={() => { setMsg(""); data && setForm(data); }}>{t("Verwerfen")}</button>}
          {msg && <span className="muted small">{msg}</span>}
        </div>
      )}
    </div>
  );
}

interface ImportRow { line: number; device_id?: string; hostname?: string; key: string; changes?: Record<string, string>; error?: string }
interface ImportResult { columns: string[]; matched: ImportRow[]; unmatched: ImportRow[]; errors: ImportRow[]; applied: boolean }

const FIELD_LABEL: Record<string, string> = {
  asset_tag: "Inventarnummer", purchase_date: "Kaufdatum", warranty_end: "Garantie bis",
  supplier: "Lieferant", order_ref: "Bestell-/Rechnungsnr.", notes: "Vertrag / Bemerkung",
};

// LifecycleImport liest eine CSV (z. B. Export aus Warenwirtschaft oder Hersteller-Portal)
// und gleicht sie über Seriennummer bzw. Hostname mit den Geräten ab: erst Vorschau, dann
// übernehmen. Leere Zellen ändern nichts.
export function LifecycleImport() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const [csv, setCsv] = useState("");
  const [name, setName] = useState("");
  const [res, setRes] = useState<ImportResult | null>(null);
  const [err, setErr] = useState("");
  const run = useMutation({
    mutationFn: (dry: boolean) => api.post<ImportResult>("/lifecycle/import", { csv, dry_run: dry }),
    onSuccess: (r) => {
      setRes(r); setErr("");
      if (r.applied) { qc.invalidateQueries({ queryKey: ["devices"] }); qc.invalidateQueries({ queryKey: ["dashboard"] }); qc.invalidateQueries({ queryKey: ["device-lifecycle"] }); }
    },
    onError: (e: Error) => { setRes(null); setErr(e.message); },
  });
  const pick = async (f?: File) => {
    if (!f) return;
    setName(f.name); setRes(null); setErr("");
    setCsv(await f.text());
  };
  const changed = res?.matched.filter((m) => m.changes && Object.keys(m.changes).length > 0) ?? [];
  return (
    <section className="card">
      <h2>{t("Lebenszyklus importieren (CSV)")}</h2>
      <p className="muted small">{t("Inventarnummer, Kaufdatum, Garantieende und Lieferant aus einer CSV übernehmen – etwa aus der Warenwirtschaft oder dem Garantie-Export des Herstellers. Zuordnung über die Seriennummer, sonst den Hostnamen. Erkannte Spalten: Seriennummer, Hostname, Inventarnummer, Kaufdatum, Garantie bis, Lieferant, Bestellnummer, Notiz (deutsch oder englisch; Trennzeichen , ; oder Tab). Leere Zellen ändern nichts.")}</p>
      <div className="inline-form">
        <label className="btn ghost" style={{ cursor: "pointer" }}>
          {t("CSV wählen…")}
          <input type="file" accept=".csv,.txt,text/csv" style={{ display: "none" }} onChange={(e) => { void pick(e.target.files?.[0]); e.target.value = ""; }} />
        </label>
        {name && <span className="muted small">{name}</span>}
        <button className="btn" disabled={!csv || run.isPending} onClick={() => run.mutate(true)}>{t("Vorschau")}</button>
        {res && !res.applied && changed.length > 0 && (
          <button className="btn primary" disabled={run.isPending} onClick={() => run.mutate(false)}>{t("{n} Gerät(e) übernehmen", { n: changed.length })}</button>
        )}
      </div>
      {err && <p className="error small">{err}</p>}
      {res && (
        <>
          <p className="small">
            {res.applied ? t("Übernommen: {n} Gerät(e) geändert.", { n: changed.length }) : t("Vorschau: {n} Gerät(e) würden geändert.", { n: changed.length })}
            {" "}{t("{a} zugeordnet · {b} ohne Treffer · {c} Fehler", { a: res.matched.length, b: res.unmatched.length, c: res.errors.length })}
          </p>
          {changed.length > 0 && (
            <table className="table compact">
              <thead><tr><th>{t("Zeile")}</th><th>{t("Gerät")}</th><th>{t("Änderungen")}</th></tr></thead>
              <tbody>
                {changed.slice(0, 200).map((m) => (
                  <tr key={m.line}><td className="muted">{m.line}</td><td>{m.hostname}</td>
                    <td className="small">{Object.entries(m.changes!).map(([k, v]) => `${t(FIELD_LABEL[k] ?? k)}: ${v}`).join(" · ")}</td></tr>
                ))}
              </tbody>
            </table>
          )}
          {[...res.errors, ...res.unmatched].length > 0 && (
            <details style={{ marginTop: 8 }}>
              <summary className="small">{t("Nicht übernommen ({n})", { n: res.errors.length + res.unmatched.length })}</summary>
              <table className="table compact">
                <tbody>
                  {[...res.errors, ...res.unmatched].sort((a, b) => a.line - b.line).slice(0, 200).map((m) => (
                    <tr key={m.line}><td className="muted">{m.line}</td><td className="mono">{m.key || "—"}</td><td className="small">{m.error ? m.error : t("kein passendes Gerät")}</td></tr>
                  ))}
                </tbody>
              </table>
            </details>
          )}
        </>
      )}
    </section>
  );
}

// WarrantySettings: Vorwarnzeit und Alarm-Schalter für das Garantieende.
export function WarrantySettings() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery<{ warranty_warn_days?: number; warranty_alerts?: boolean }>({ queryKey: ["settings", "general"], queryFn: () => api.get("/settings/general") });
  const [days, setDays] = useState<number | null>(null);
  const [msg, setMsg] = useState("");
  const save = useMutation({
    mutationFn: (body: { warranty_warn_days?: number; warranty_alerts?: boolean }) => api.put("/settings/general", body),
    onSuccess: () => { setDays(null); setMsg(""); qc.invalidateQueries({ queryKey: ["settings", "general"] }); qc.invalidateQueries({ queryKey: ["devices"] }); qc.invalidateQueries({ queryKey: ["dashboard"] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  const current = days ?? data?.warranty_warn_days ?? 30;
  return (
    <section className="card">
      <h2>{t("Garantie")}</h2>
      <p className="muted small">{t("Der Server prüft täglich das Garantieende der Geräte (gepflegt unter Gerät → Lebenszyklus & Felder oder per CSV-Import) und meldet nahendes und abgelaufenes Ende einmal über die Alarmkanäle.")}</p>
      <div className="inline-form">
        <label className="num">{t("Vorwarnzeit (Tage)")}
          <input type="number" min={0} max={3650} value={current} onChange={(e) => setDays(Number(e.target.value))} style={{ width: 90 }} />
        </label>
        <button className="btn primary" disabled={days === null || save.isPending} onClick={() => save.mutate({ warranty_warn_days: current })}>{t("Speichern")}</button>
        <label className="chip" style={{ display: "inline-flex", whiteSpace: "nowrap" }}>
          <input type="checkbox" checked={data?.warranty_alerts ?? true} onChange={(e) => save.mutate({ warranty_alerts: e.target.checked })} /> {t("Alarm bei nahendem/abgelaufenem Garantieende")}
        </label>
      </div>
      {msg && <p className="muted small" style={{ marginTop: 8 }}>{msg}</p>}
    </section>
  );
}
