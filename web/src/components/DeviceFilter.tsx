import { ask } from "../dialogs";
import { useState } from "react";
import { useI18n } from "../i18n";
import { usePref } from "../prefs";
import type { CustomField, Device, Group } from "../types";
import { fieldDisplay } from "../export";

export interface FCond { field: string; op: string; value: string; }
export interface DFilter { match: "all" | "any"; conditions: FCond[]; }

type Kind = "text" | "num" | "enum" | "check" | "tag";
export interface CheckOption { id: string; name: string; }
interface FieldDef { v: string; label: string; kind: Kind; values?: string[]; labels?: string[]; cf?: CustomField }
const FIELDS: FieldDef[] = [
  { v: "hostname", label: "Hostname", kind: "text" },
  { v: "os", label: "OS", kind: "text" },
  { v: "os_version", label: "OS-Version", kind: "text" },
  { v: "agent_version", label: "Agent-Version", kind: "text" },
  { v: "client_name", label: "Client", kind: "text" },
  { v: "site_name", label: "Standort", kind: "text" },
  { v: "status", label: "Status", kind: "enum", values: ["online", "offline", "unknown"] },
  { v: "checks_failing", label: "Fehlerhafte Checks", kind: "num" },
  { v: "tasks_failing", label: "Fehlerhafte Tasks", kind: "num" },
  { v: "vuln_count", label: "Schwachstellen", kind: "num" },
  { v: "updates_count", label: "Offene Updates", kind: "num" },
  { v: "security_updates_count", label: "Offene Sicherheits-Updates", kind: "num" },
  { v: "auto_updates", label: "Auto-Updates", kind: "enum", values: ["enabled", "security", "download", "notify", "disabled"] },
  { v: "os_codename", label: "OS-Codename", kind: "text" },
  { v: "os_edition", label: "OS-Edition", kind: "text" },
  { v: "kernel_running", label: "Kernel", kind: "text" },
  { v: "domain_controller", label: "Domänencontroller", kind: "enum", values: ["yes", "no"], labels: ["Ja", "Nein"] },
  { v: "reboot_pending", label: "Neustart ausstehend", kind: "enum", values: ["yes", "no"], labels: ["Ja", "Nein"] },
  { v: "eol_status", label: "Support-Ende", kind: "enum", values: ["ok", "soon", "eol", "unknown"] },
  { v: "incidents_open", label: "Offene Vorfälle", kind: "num" },
  { v: "compliance_score", label: "Compliance-Score", kind: "num" },
  { v: "check", label: "Check", kind: "check" }, // Wert = Check-ID, Vergleich fehlerhaft / nicht fehlerhaft
  { v: "tag", label: "Tag", kind: "tag" }, // Wert = Tag-ID, Unter-Tags zählen mit
];
const OPS: Record<Kind, string[]> = { text: ["contains", "eq", "ne"], num: ["gt", "lt", "eq"], enum: ["eq", "ne"], check: ["failing", "ok"], tag: ["has", "hasnot"] };
// Benutzerdefinierte Felder haben zusätzlich „gesetzt“ / „nicht gesetzt“ – ein Feld, das ein
// Collector-Task noch nie geschrieben hat, lässt sich sonst nicht greifen.
const CF_OPS = ["set", "unset"];
const OP_LABEL: Record<string, string> = { eq: "=", ne: "≠", contains: "enthält", gt: ">", lt: "<", failing: "fehlerhaft", ok: "nicht fehlerhaft", set: "gesetzt", unset: "nicht gesetzt", has: "hat", hasnot: "hat nicht" };

// Filterbedingungen auf benutzerdefinierte Felder tragen die Feld-ID mit Präfix (wie die Spalten).
export const CF_FILTER_PREFIX = "cf:";
export const hasFieldConditions = (f: DFilter) => f.conditions.some((c) => c.field.startsWith(CF_FILTER_PREFIX));

// fieldDefsFor baut aus den Felddefinitionen Filterfelder: Zahl → numerisch, Checkbox → Ja/Nein,
// Auswahl → Optionen, alles andere (Text, Datum, Listen) → Textvergleich auf der Anzeigeform.
function fieldDefsFor(fields: CustomField[], t: (s: string) => string): FieldDef[] {
  return [...fields].sort((a, b) => a.name.localeCompare(b.name)).map((cf): FieldDef => {
    const v = CF_FILTER_PREFIX + cf.id;
    if (cf.type === "number") return { v, label: cf.name, kind: "num", cf };
    if (cf.type === "checkbox") return { v, label: cf.name, kind: "enum", values: ["true", "false"], labels: [t("Ja"), t("Nein")], cf };
    if (cf.type === "select" && cf.options?.length) return { v, label: cf.name, kind: "enum", values: cf.options, cf };
    return { v, label: cf.name, kind: "text", cf };
  });
}

const fieldOf = (v: string, extra: FieldDef[] = []) => FIELDS.find((f) => f.v === v) ?? extra.find((f) => f.v === v) ?? FIELDS[0];
const opsOf = (f: FieldDef) => (f.cf ? [...OPS[f.kind], ...CF_OPS] : OPS[f.kind]);

// FilterCtx liefert dem Filter die Werte benutzerdefinierter Felder (Gerät × Feld-ID).
export interface FilterCtx { fields: CustomField[]; fieldValue: (devID: string, fieldID: string) => string | undefined; t: (s: string) => string }

// tagScope liefert einen Tag samt allen Unter-Tags (ein Gerät mit „Server/Linux“ hat auch „Server“).
export function tagScope(groups: Group[], id: string): Set<string> {
  const out = new Set([id]);
  for (let grew = true; grew; ) {
    grew = false;
    for (const g of groups) if (g.parent_id && out.has(g.parent_id) && !out.has(g.id)) { out.add(g.id); grew = true; }
  }
  return out;
}

export const hasTag = (d: Device, scope: Set<string>) => (d.group_ids ?? []).some((id) => scope.has(id));

// tagOptions ordnet Tags als Baum (Eltern vor Kindern) mit Tiefe für die Einrückung.
export function tagOptions(groups: Group[]): { g: Group; depth: number }[] {
  const out: { g: Group; depth: number }[] = [];
  const ids = new Set(groups.map((g) => g.id));
  const walk = (parent: string | undefined, depth: number) => {
    for (const g of [...groups].sort((a, b) => a.name.localeCompare(b.name))) {
      const p = g.parent_id && ids.has(g.parent_id) ? g.parent_id : undefined;
      if (p === parent) { out.push({ g, depth }); walk(g.id, depth + 1); }
    }
  };
  walk(undefined, 0);
  return out;
}

// evalFilter prüft, ob ein Gerät die Filterbedingungen erfüllt (clientseitig).
export function evalFilter(d: Device, f: DFilter, ctx?: FilterCtx, groups: Group[] = []): boolean {
  if (!f.conditions.length) return true;
  const rec = d as unknown as Record<string, unknown>;
  const extra = ctx ? fieldDefsFor(ctx.fields, ctx.t) : [];
  const test = (c: FCond) => {
    const fld = fieldOf(c.field, extra);
    if (c.field.startsWith(CF_FILTER_PREFIX)) {
      if (!ctx) return true; // Felder noch nicht geladen -> Bedingung nicht anwenden
      const raw = ctx.fieldValue(d.id, c.field.slice(CF_FILTER_PREFIX.length));
      if (c.op === "set") return raw !== undefined && raw !== "";
      if (c.op === "unset") return raw === undefined || raw === "";
      if (fld.v !== c.field) return false; // Feld existiert nicht mehr
      if (fld.kind === "num") {
        if (raw === undefined || raw === "") return false;
        const dv = Number(raw), cv = Number(c.value || 0);
        return c.op === "gt" ? dv > cv : c.op === "lt" ? dv < cv : dv === cv;
      }
      const shown = fld.cf ? fieldDisplay(fld.cf.type, raw ?? "", ctx.t) : (raw ?? "");
      const dv = (fld.kind === "enum" ? (raw ?? "") : shown).toLowerCase(), cv = c.value.toLowerCase();
      return c.op === "eq" ? dv === cv : c.op === "ne" ? dv !== cv : dv.includes(cv);
    }
    if (fld.kind === "tag") {
      const hit = hasTag(d, tagScope(groups, c.value));
      return c.op === "has" ? hit : !hit;
    }
    if (fld.kind === "check") {
      const hit = (d.failing_checks ?? []).some((fc) => fc.id === c.value);
      return c.op === "failing" ? hit : !hit;
    }
    if (fld.kind === "num") {
      const dv = Number(rec[c.field] ?? 0), cv = Number(c.value || 0);
      return c.op === "gt" ? dv > cv : c.op === "lt" ? dv < cv : dv === cv;
    }
    const raw = c.field === "domain_controller" ? (d.domain_controller ? "yes" : "no") : rec[c.field];
    const dv = String(raw ?? "").toLowerCase(), cv = c.value.toLowerCase();
    return c.op === "eq" ? dv === cv : c.op === "ne" ? dv !== cv : dv.includes(cv);
  };
  return f.match === "any" ? f.conditions.some(test) : f.conditions.every(test);
}

interface Saved { name: string; filter: DFilter; }

// DeviceFilter ist ein Builder für eigene, benannte Geräte-Filter (clientseitig).
export function DeviceFilter({ value, onChange, checks = [], fields = [], tags = [] }: { value: DFilter; onChange: (f: DFilter) => void; checks?: CheckOption[]; fields?: CustomField[]; tags?: Group[] }) {
  const { t } = useI18n();
  const cfDefs = fieldDefsFor(fields, t);
  // Gespeicherte Filter liegen im Benutzerkonto (früher nur im localStorage – wird übernommen).
  const [saved, setSaved] = usePref<Saved[]>("devices.saved_filters", [], "roster-saved-filters");
  const [name, setName] = useState("");

  const setCond = (i: number, c: Partial<FCond>) =>
    onChange({ ...value, conditions: value.conditions.map((x, j) => (j === i ? { ...x, ...c } : x)) });
  const addCond = () => onChange({ ...value, conditions: [...value.conditions, { field: "hostname", op: "contains", value: "" }] });
  const delCond = (i: number) => onChange({ ...value, conditions: value.conditions.filter((_, j) => j !== i) });

  const save = () => {
    if (!name.trim()) return;
    const next = [...saved.filter((s) => s.name !== name.trim()), { name: name.trim(), filter: value }];
    setSaved(next); setName("");
  };
  const del = async (n: string) => {
    if (!(await ask(t("Gespeicherten Filter „{name}“ löschen?", { name: n }), { danger: true, okLabel: t("Löschen") }))) return;
    setSaved(saved.filter((s) => s.name !== n));
  };

  return (
    <div className="card filter-builder">
      <div className="inline-form" style={{ alignItems: "center", flexWrap: "wrap" }}>
        <strong>{t("Filter")}</strong>
        {saved.length > 0 && (
          <select value="" onChange={(e) => { const s = saved.find((x) => x.name === e.target.value); if (s) onChange(s.filter); }}>
            <option value="">{t("Gespeicherten Filter laden…")}</option>
            {saved.map((s) => <option key={s.name} value={s.name}>{s.name}</option>)}
          </select>
        )}
        <span className="muted small">{t("Treffer, wenn")}</span>
        <select value={value.match} onChange={(e) => onChange({ ...value, match: e.target.value as "all" | "any" })}>
          <option value="all">{t("alle")}</option>
          <option value="any">{t("beliebige")}</option>
        </select>
        <span className="muted small">{t("Bedingungen zutreffen:")}</span>
      </div>

      {value.conditions.map((c, i) => {
        const f = fieldOf(c.field, cfDefs);
        const valueless = c.op === "set" || c.op === "unset";
        return (
          <div className="inline-form" key={i} style={{ marginTop: 6 }}>
            <select value={c.field} onChange={(e) => { const nf = fieldOf(e.target.value, cfDefs); setCond(i, { field: e.target.value, op: OPS[nf.kind][0], value: nf.values ? nf.values[0] : nf.kind === "check" ? (checks[0]?.id ?? "") : nf.kind === "tag" ? (tagOptions(tags)[0]?.g.id ?? "") : "" }); }}>
              {FIELDS.map((ff) => <option key={ff.v} value={ff.v}>{t(ff.label)}</option>)}
              {cfDefs.length > 0 && (
                <optgroup label={t("Benutzerdefinierte Felder")}>
                  {cfDefs.map((ff) => <option key={ff.v} value={ff.v}>{ff.label}</option>)}
                </optgroup>
              )}
            </select>
            <select value={c.op} onChange={(e) => setCond(i, { op: e.target.value })}>
              {opsOf(f).map((o) => <option key={o} value={o}>{t(OP_LABEL[o])}</option>)}
            </select>
            {valueless ? null : f.kind === "tag" ? (
              <select value={c.value} onChange={(e) => setCond(i, { value: e.target.value })} style={{ minWidth: 200 }}>
                {tags.length === 0 && <option value="">{t("— keine Tags —")}</option>}
                {tagOptions(tags).map(({ g, depth }) => <option key={g.id} value={g.id}>{"\u00a0\u00a0".repeat(depth) + g.name}</option>)}
              </select>
            ) : f.kind === "check" ? (
              <select value={c.value} onChange={(e) => setCond(i, { value: e.target.value })} style={{ minWidth: 200 }}>
                {checks.length === 0 && <option value="">{t("— keine Checks —")}</option>}
                {checks.map((ck) => <option key={ck.id} value={ck.id}>{ck.name}</option>)}
              </select>
            ) : f.kind === "enum" ? (
              <select value={c.value} onChange={(e) => setCond(i, { value: e.target.value })}>
                {f.values!.map((v, k) => <option key={v} value={v}>{f.labels?.[k] !== undefined ? t(f.labels[k]) : v}</option>)}
              </select>
            ) : (
              <input value={c.value} type={f.kind === "num" ? "number" : "text"} placeholder={f.kind === "num" ? "0" : t("Wert")} onChange={(e) => setCond(i, { value: e.target.value })} />
            )}
            <button type="button" className="btn ghost sm" onClick={() => delCond(i)}>✕</button>
          </div>
        );
      })}

      <div className="inline-form" style={{ marginTop: 8, alignItems: "center", flexWrap: "wrap" }}>
        <button type="button" className="btn ghost sm" onClick={addCond}>+ {t("Bedingung")}</button>
        {value.conditions.length > 0 && <button type="button" className="btn ghost sm" onClick={() => onChange({ match: "all", conditions: [] })}>{t("Zurücksetzen")}</button>}
        <span className="spacer" style={{ flex: 1 }} />
        <input placeholder={t("Filtername")} value={name} onChange={(e) => setName(e.target.value)} style={{ minWidth: 140 }} />
        <button type="button" className="btn ghost sm" disabled={!name.trim() || !value.conditions.length} onClick={save}>{t("Speichern")}</button>
      </div>
      {saved.length > 0 && (
        <div className="inline-form small muted" style={{ marginTop: 6, flexWrap: "wrap" }}>
          {t("Gespeichert:")} {saved.map((s) => (
            <span key={s.name} className="filter-chip" style={{ cursor: "default" }}>
              <span style={{ cursor: "pointer" }} onClick={() => onChange(s.filter)}>{s.name}</span>
              <span style={{ cursor: "pointer", marginLeft: 6 }} onClick={() => del(s.name)}>✕</span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
