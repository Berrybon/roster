import type { ReactElement, ReactNode } from "react";
import { Fragment, useEffect, useMemo, useRef, useState, cloneElement, isValidElement } from "react";
import { useSearchParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../api";
import type { Device, Policy, ClientTree as Tree, CustomField, Group } from "../types";
import { ClientTree, OrgFilter } from "../components/ClientTree";
import { NavIcon } from "../components/NavIcon";
import { SidePanel } from "../components/SidePanel";
import { AddComputerDialog } from "../components/AddComputerDialog";
import { DevicePanel } from "../components/DevicePanel";
import { DeviceFilter, evalFilter, hasFieldConditions, DFilter, FilterCtx, CheckOption, tagScope, hasTag, tagOptions } from "../components/DeviceFilter";
import { useAuth } from "../auth";
import { useI18n } from "../i18n";
import { ExportDialog } from "../components/ExportDialog";
import { BulkActions } from "../components/BulkActions";
import { Modal } from "../components/Modal";
import { ColumnsDialog } from "../components/ColumnsDialog";
import type { EntityFieldValue } from "../export";
import { usePref } from "../prefs";
import { baseDeviceColumns, fieldDeviceColumns, resolveColumns, ColumnCtx, CF_PREFIX, DEFAULT_COLUMNS } from "../deviceColumns";
import { ask } from "../dialogs";

export { primaryIPv4, formatBytes } from "../devutil";

function matchesOrg(d: Device, f: OrgFilter, tagSet?: Set<string>): boolean {
  switch (f.kind) {
    case "tag": return tagSet ? hasTag(d, tagSet) : false;
    case "all": return true;
    case "unassigned": return !d.site_id;
    case "client": return d.client_id === f.id;
    case "site": return d.site_id === f.id;
  }
}

// labelCell hängt die Spaltenüberschrift als data-label an die Zelle; die Kartenansicht auf
// schmalen Bildschirmen (styles.css, .table.selectable) zeigt sie vor dem Wert an.
// data-col (Spaltenschlüssel) ist sprachunabhängig und steuert dort Reihenfolge und Sichtbarkeit.
function labelCell(cell: ReactNode, label: string, col: string): ReactNode {
  return isValidElement(cell)
    ? cloneElement(cell as ReactElement<{ "data-label"?: string; "data-col"?: string }>, { "data-label": label, "data-col": col })
    : cell;
}

export function Devices() {
  const { t } = useI18n();
  const [q, setQ] = useState("");
  const [showAdd, setShowAdd] = useState(false);
  // Filterauswahl über Navigation hinweg merken (z.B. Gerätedetail -> zurück).
  const [org, setOrg] = useState<OrgFilter>(() => {
    // Von den Kacheln der Übersicht (all=1): Deren Zahlen gelten für alle Geräte – nicht
    // im zuletzt gewählten Standort hängen bleiben (Discussion #45).
    if (new URLSearchParams(window.location.search).get("all") === "1") return { kind: "all" };
    try {
      const s = sessionStorage.getItem("roster-org");
      if (s) return JSON.parse(s) as OrgFilter;
    } catch { /* ignore */ }
    return { kind: "all" };
  });
  useEffect(() => {
    sessionStorage.setItem("roster-org", JSON.stringify(org));
  }, [org]);
  // Beim Wechsel von Client/Standort/Tag oben in der Liste anfangen, statt die
  // Scrollposition der vorigen Auswahl zu behalten.
  const listRef = useRef<HTMLDivElement>(null);
  const orgKey = JSON.stringify(org);
  useEffect(() => {
    listRef.current?.scrollTo({ top: 0 });
  }, [orgKey]);
  // Ausgewähltes Gerät (für das untere Detail-Panel) ebenfalls merken.
  const [selectedId, setSelectedId] = useState<string | null>(() => sessionStorage.getItem("roster-selected") || null);
  useEffect(() => {
    if (selectedId) sessionStorage.setItem("roster-selected", selectedId);
    else sessionStorage.removeItem("roster-selected");
  }, [selectedId]);
  // Direktsprung in einen Panel-Tab (z.B. Klick auf Checks/Tasks in der Liste).
  const [jump, setJump] = useState<{ tab: string; n: number }>({ tab: "", n: 0 });
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";

  // Höhe des oberen (Listen-)Panels – per Trenner ziehbar, in localStorage gemerkt.
  // Schmale Bildschirme: Firmen-/Tag-Baum ist einklappbar (Desktop zeigt ihn immer).
  const [treeOpen, setTreeOpen] = useState(false);
  // Spalte „Gerätekategorien“ auf einen schmalen Reiter einklappen (gemerkt).
  const [catsCollapsed, setCatsCollapsed] = useState(() => { try { return localStorage.getItem("roster-cats-collapsed") === "1"; } catch { return false; } });
  useEffect(() => { try { localStorage.setItem("roster-cats-collapsed", catsCollapsed ? "1" : "0"); } catch { /* */ } }, [catsCollapsed]);
  const [listH, setListH] = useState<number>(() => {
    const v = Number(localStorage.getItem("roster-devices-list-h"));
    return v >= 150 ? v : 380;
  });
  const startResize = (e: React.MouseEvent) => {
    e.preventDefault();
    const startY = e.clientY;
    const startH = listH;
    const onMove = (ev: MouseEvent) => {
      const max = Math.max(200, window.innerHeight - 220);
      const h = Math.min(max, Math.max(150, startH + (ev.clientY - startY)));
      setListH(h);
    };
    const onUp = () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
      document.body.style.userSelect = "";
      setListH((h) => { localStorage.setItem("roster-devices-list-h", String(h)); return h; });
    };
    document.body.style.userSelect = "none";
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
  };

  // Suche serverseitig (debounced) – deckt Hostname, IP/MAC, OS, Seriennr.,
  // installierte Software und Custom-Field-Werte ab.
  const [dq, setDq] = useState("");
  useEffect(() => {
    const t = setTimeout(() => setDq(q.trim()), 300);
    return () => clearTimeout(t);
  }, [q]);

  const { data, isLoading, error } = useQuery({
    queryKey: ["devices", dq],
    queryFn: () => api.get<Device[]>(`/devices${dq ? `?q=${encodeURIComponent(dq)}` : ""}`),
    refetchInterval: 15000,
  });
  const { data: rawTree } = useQuery({ queryKey: ["clients"], queryFn: () => api.get<Tree>("/clients") });
  // Bei aktiver Suche zählen Clients/Standorte nur die Treffer (wie „Alle Geräte“),
  // sonst die Zahlen des Servers.
  const tree = useMemo(() => {
    if (!rawTree || !dq || !data) return rawTree;
    const by = (k: "client_id" | "site_id", id: string) => data.filter((d) => d[k] === id).length;
    return {
      ...rawTree,
      unassigned_count: data.filter((d) => !d.site_id).length,
      clients: (rawTree.clients ?? []).map((c) => ({
        ...c, device_count: by("client_id", c.id),
        sites: (c.sites ?? []).map((s) => ({ ...s, device_count: by("site_id", s.id) })),
      })),
    };
  }, [rawTree, dq, data]);
  const { data: groups } = useQuery({ queryKey: ["groups"], queryFn: () => api.get<Group[]>("/groups"), retry: false });
  // Alle Policy-Checks (für die Check-Bedingung im Filter); ohne Rechte auf die
  // Richtlinien bleiben die gerade fehlschlagenden Checks aus der Liste als Auswahl.
  const { data: policies } = useQuery({ queryKey: ["policies"], queryFn: () => api.get<Policy[]>("/policies"), retry: false });

  // Fehlschlagende Checks über alle geladenen Geräte: Name + Anzahl betroffener Geräte.
  const failingChecks = useMemo(() => {
    const m = new Map<string, { id: string; name: string; count: number }>();
    for (const d of data ?? []) for (const fc of d.failing_checks ?? []) {
      const e = m.get(fc.id) ?? { id: fc.id, name: fc.name, count: 0 };
      e.count++; m.set(fc.id, e);
    }
    return [...m.values()].sort((a, b) => a.name.localeCompare(b.name));
  }, [data]);
  const checkOptions = useMemo<CheckOption[]>(() => {
    const m = new Map<string, CheckOption>();
    for (const p of policies ?? []) for (const c of p.checks ?? []) m.set(c.id, { id: c.id, name: `${c.name} (${p.name})` });
    for (const fc of failingChecks) if (!m.has(fc.id)) m.set(fc.id, { id: fc.id, name: fc.name });
    return [...m.values()].sort((a, b) => a.name.localeCompare(b.name));
  }, [policies, failingChecks]);

  // Zustands-Filter über die URL (z. B. Klick auf eine Dashboard-Kachel oder
  // „Fehlerhafter Check…“: filter=check:<id>).
  const [params, setParams] = useSearchParams();
  const health = params.get("filter") || "";
  const healthCheck = health.startsWith("check:") ? health.slice(6) : "";
  const matchesHealth = (d: Device) => {
    if (healthCheck) return (d.failing_checks ?? []).some((fc) => fc.id === healthCheck);
    switch (health) {
      case "online": return d.status === "online";
      case "offline": return d.status === "offline";
      case "failing-checks": return (d.checks_failing ?? 0) > 0;
      case "failing-tasks": return (d.tasks_failing ?? 0) > 0;
      case "vulns": return (d.vuln_count ?? 0) > 0;
      case "security-updates": return (d.security_updates_count ?? 0) > 0;
      case "eol": return d.eol_status === "eol" || d.eol_status === "soon";
      case "warranty": return d.warranty_status === "expired" || d.warranty_status === "soon";
      case "incidents": return (d.incidents_open ?? 0) > 0;
      case "low-compliance": return d.compliance_score !== undefined && d.compliance_score !== null && d.compliance_score < 80;
      default: return true;
    }
  };
  const healthLabel: Record<string, string> = {
    "online": t("Nur Geräte, die online sind"),
    "offline": t("Nur Geräte, die offline sind"),
    "failing-checks": t("Nur Geräte mit fehlerhaften Checks"),
    "failing-tasks": t("Nur Geräte mit fehlerhaften Tasks"),
    "vulns": t("Nur Geräte mit Schwachstellen"),
    "security-updates": t("Nur Geräte mit Sicherheits-Updates"),
    "eol": t("Nur Geräte mit nahendem oder erreichtem Support-Ende"),
    "warranty": t("Nur Geräte mit ablaufender oder abgelaufener Garantie"),
    "incidents": t("Nur Geräte mit offenen Sicherheitsvorfällen"),
    "low-compliance": t("Nur Geräte mit Compliance unter 80 %"),
  };
  if (healthCheck) {
    const name = failingChecks.find((fc) => fc.id === healthCheck)?.name ?? checkOptions.find((c) => c.id === healthCheck)?.name ?? healthCheck;
    healthLabel[health] = t("Check fehlerhaft: {name}", { name });
  }
  const setHealth = (v: string) => { const p = new URLSearchParams(params); if (v) p.set("filter", v); else p.delete("filter"); setParams(p, { replace: true }); };
  const clearHealth = () => setHealth("");

  // Beim Wechsel von Client/Standort/Tag kein Gerät vom vorherigen Bereich offen lassen (#53).
  const selectOrg = (f: OrgFilter) => { setOrg(f); setSelectedId(null); };
  // Eigener, benannter Filter (clientseitig, Bedingungen mit UND/ODER).
  const [savedFilters] = usePref<{ name: string; filter: DFilter }[]>("devices.saved_filters", []);
  const [filter, setFilter] = useState<DFilter>({ match: "all", conditions: [] });
  const [showFilter, setShowFilter] = useState(false);
  const filterActive = filter.conditions.length > 0;

  const [colKeys, setColKeys] = usePref<string[]>("devices.columns", DEFAULT_COLUMNS);
  const [colsOpen, setColsOpen] = useState(false);
  const { data: fieldDefs } = useQuery({
    queryKey: ["custom-fields", "device"],
    queryFn: () => api.get<CustomField[]>("/custom-fields?model=device"),
    retry: false,
    staleTime: 60_000,
  });
  // Feldwerte werden geladen, sobald eine Feld-Spalte eingeblendet ist oder der Filter ein Feld prüft.
  const anyFieldCol = colKeys.some((k) => k.startsWith(CF_PREFIX));
  const { data: fieldVals } = useQuery({
    queryKey: ["custom-field-values", "device", "all"],
    queryFn: () => api.get<EntityFieldValue[]>("/custom-field-values?model=device"),
    enabled: anyFieldCol || hasFieldConditions(filter),
    retry: false,
    refetchInterval: 15000,
  });
  const fieldMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const v of fieldVals ?? []) m.set(v.entity_id + "\0" + v.field.id, v.value);
    return m;
  }, [fieldVals]);
  const filterCtx: FilterCtx = useMemo(() => ({
    fields: fieldDefs ?? [],
    fieldValue: (devID, fieldID) => fieldMap.get(devID + "\0" + fieldID),
    t,
  }), [fieldDefs, fieldMap, t]);
  // Solange die Feldwerte noch laden, bleiben Feldbedingungen außen vor (keine leere Liste).
  const tagSet = useMemo(() => (org.kind === "tag" ? tagScope(groups ?? [], org.id) : undefined), [org, groups]);
  const tagRows = useMemo(() => tagOptions(groups ?? []).map(({ g, depth }) => {
    const scope = tagScope(groups ?? [], g.id);
    return { id: g.id, name: g.name, depth, smart: !!g.rule, count: (data ?? []).filter((d) => hasTag(d, scope)).length };
  }), [groups, data]);
  const devices = (data ?? []).filter((d) => matchesOrg(d, org, tagSet) && matchesHealth(d) && evalFilter(d, filter, fieldVals ? filterCtx : undefined, groups ?? []));

  const online = devices.filter((d) => d.status === "online").length;
  // Name des gewählten Clients/Standorts/Tags in voller Länge über der Liste – im Baum
  // werden lange Namen abgeschnitten.
  const scopeName = useMemo(() => {
    const clients = rawTree?.clients ?? [];
    if (org.kind === "client") return clients.find((c) => c.id === org.id)?.name;
    if (org.kind === "site") {
      for (const c of clients) {
        const s = (c.sites ?? []).find((x) => x.id === org.id);
        if (s) return `${c.name} › ${s.name}`;
      }
    }
    if (org.kind === "tag") return (groups ?? []).find((g) => g.id === org.id)?.name;
    if (org.kind === "unassigned") return t("Nicht zugeordnet");
    return undefined;
  }, [org, rawTree, groups, t]);

  // Mehrfachauswahl (Checkbox je Zeile) für Sammelaktionen auf genau diesen Geräten –
  // typisch: nach „Neustart ausstehend“ filtern, alle markieren, neu starten.
  const [sel, setSel] = useState<Set<string>>(new Set());
  const selectable = (d: Device) => d.managed !== false && !d.revoked && d.status !== "unmanaged";
  const visibleIds = devices.filter(selectable).map((d) => d.id);
  const allVisible = visibleIds.length > 0 && visibleIds.every((id) => sel.has(id));
  const toggleOne = (id: string) => setSel((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; });
  const toggleAll = () => setSel((s) => {
    const n = new Set(s);
    if (allVisible) visibleIds.forEach((id) => n.delete(id)); else visibleIds.forEach((id) => n.add(id));
    return n;
  });
  // Geräte, die aus der Liste verschwinden (gelöscht, widerrufen), fallen aus der Auswahl.
  useEffect(() => {
    if (!data) return;
    const known = new Set(data.map((d) => d.id));
    setSel((s) => { const n = new Set([...s].filter((id) => known.has(id))); return n.size === s.size ? s : n; });
  }, [data]);

  const qc = useQueryClient();
  const [bulkMsg, setBulkMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const bulk = useMutation({
    mutationFn: (action: "reboot" | "scan-updates" | "install-updates" | "install-security") =>
      api.post<{ queued: number }>(`/bulk/${action === "install-security" ? "install-updates" : action}`,
        { target_type: "devices", device_ids: [...sel], security_only: action === "install-security" }),
    onSuccess: (r) => {
      setBulkMsg({ ok: true, text: t("Auf {n} Gerät(en) eingereiht. Offline-Geräte holen den Befehl beim nächsten Checkin ab.", { n: r.queued }) });
      setSel(new Set());
      qc.invalidateQueries({ queryKey: ["devices"] });
    },
    onError: (e) => setBulkMsg({ ok: false, text: e instanceof ApiError ? e.message : t("Fehler") }),
  });
  // Export der markierten Geräte als CSV: Dialog mit Spaltenauswahl.
  const [exportOpen, setExportOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false); // Sammelaktion (Skript/Software) mit der Auswahl

  // Sichtbare Spalten (Benutzereinstellung, serverseitig). Benutzerdefinierte Felder
  // werden als Spalten angeboten; ihre Werte kommen aus dem Sammelabruf, der nur
  // läuft, wenn mindestens eine Feldspalte eingeblendet ist.
  const allColumns = useMemo(() => [...baseDeviceColumns(t), ...fieldDeviceColumns(fieldDefs ?? [], t)], [t, fieldDefs]);
  const columns = useMemo(() => resolveColumns(colKeys, allColumns), [colKeys, allColumns]);
  const colCtx: ColumnCtx = {
    t,
    jump: (d, tab) => { setSelectedId(d.id); setJump({ tab, n: jump.n + 1 }); },
    fieldValue: filterCtx.fieldValue,
  };
  const runBulk = async (action: "reboot" | "scan-updates" | "install-updates" | "install-security") => {
    setBulkMsg(null);
    const n = sel.size;
    if (action === "reboot" && !await ask(t("{n} ausgewählte Geräte jetzt neu starten?", { n }))) return;
    if (action === "install-updates" && !await ask(t("Updates auf {n} ausgewählten Geräten installieren? Das kann Neustarts auslösen.", { n }))) return;
    if (action === "install-security" && !await ask(t("Nur Sicherheits-Updates auf {n} ausgewählten Geräten installieren?", { n }))) return;
    bulk.mutate(action);
  };

  return (
    <div className="page devices-layout">
      <aside className={`devices-aside${treeOpen ? " open" : ""}`}>
        <button type="button" className="btn ghost org-toggle" aria-expanded={treeOpen} onClick={() => setTreeOpen((o) => !o)}>
          <span>{t("Firmen & Tags")}</span>
        </button>
        {tree && (
          <ClientTree tree={tree} total={data?.length ?? 0} selected={org} onSelect={(f) => { selectOrg(f); setTreeOpen(false); }} isAdmin={isAdmin} tags={tagRows} />
        )}
      </aside>
      {/* Breite Fenster: Gerätekategorien als eigene Leiste neben der Navigation */}
      <SidePanel>
        <aside className={`cats-panel${catsCollapsed ? " collapsed" : ""}`}>
          {catsCollapsed ? (
            <button type="button" className="cats-rail" onClick={() => setCatsCollapsed(false)} title={t("Gerätekategorien ausklappen")}>
              <NavIcon name="categories" size={16} />
              <span className="cats-rail-label">{t("Gerätekategorien")}</span>
            </button>
          ) : (
            <>
              <div className="cats-head">
                <div className="cats-title">{t("Gerätekategorien")}</div>
                <div className="muted small">{t("Kunden und Tags")}</div>
              </div>
              <div className="cats-body">
                {tree && <ClientTree tree={tree} total={data?.length ?? 0} selected={org} onSelect={selectOrg} isAdmin={isAdmin} tags={tagRows} />}
              </div>
            </>
          )}
          <button type="button" className="side-collapse" onClick={() => setCatsCollapsed((c) => !c)}
            title={catsCollapsed ? t("Gerätekategorien ausklappen") : t("Gerätekategorien einklappen")}
            aria-label={catsCollapsed ? t("Gerätekategorien ausklappen") : t("Gerätekategorien einklappen")}>
            <NavIcon name={catsCollapsed ? "right" : "left"} size={14} />
          </button>
        </aside>
      </SidePanel>

      <div className="devices-main">
        <header className="page-head">
          <div>
            <h1>{t("Geräte")}{scopeName && <span className="muted scope-name"> · {scopeName}</span>}</h1>
            <p className="muted">
              {t("{n} angezeigt · {online} online", { n: devices.length, online })}
              {health && healthLabel[health] && (
                <button className="filter-chip" onClick={clearHealth} title={t("Filter entfernen")}>
                  {healthLabel[health]} ✕
                </button>
              )}
              {filterActive && (
                <button className="filter-chip" onClick={() => setFilter({ match: "all", conditions: [] })} title={t("Filter entfernen")}>
                  {t("{n} Filterbedingung(en)", { n: filter.conditions.length })} ✕
                </button>
              )}
            </p>
          </div>
          <div className="head-actions">
            <input className="search" placeholder={t("Suche: Hostname, IP, OS, Software, Custom Fields…")} value={q} onChange={(e) => setQ(e.target.value)} />
            {failingChecks.length > 0 && (
              <select value={healthCheck ? health : ""} onChange={(e) => setHealth(e.target.value)} title={t("Nur Geräte anzeigen, bei denen dieser Check fehlschlägt")}>
                <option value="">{t("Fehlerhafter Check…")}</option>
                {failingChecks.map((fc) => <option key={fc.id} value={`check:${fc.id}`}>{fc.name} ({fc.count})</option>)}
              </select>
            )}
            <button className={`btn ghost${filterActive ? " active" : ""}`} onClick={() => setShowFilter((v) => !v)}>⛃ {t("Filter")}</button>
            {savedFilters.length > 0 && (
              <select value="" onChange={(e) => { const sf = savedFilters.find((x) => x.name === e.target.value); if (sf) setFilter(sf.filter); }} title={t("Gespeicherten Filter anwenden")}>
                <option value="">{t("Gespeicherte Filter…")}</option>
                {savedFilters.map((sf) => <option key={sf.name} value={sf.name}>{sf.name}</option>)}
              </select>
            )}
            <button className="btn ghost" onClick={() => setColsOpen(true)} title={t("Spalten der Liste wählen")}>☷ {t("Spalten")}</button>
            {isAdmin && <button className="btn primary" onClick={() => setShowAdd(true)}>{t("+ Neuer Computer")}</button>}
          </div>
        </header>

        {showFilter && <DeviceFilter value={filter} onChange={setFilter} checks={checkOptions} fields={fieldDefs ?? []} tags={groups ?? []} />}

        {(sel.size > 0 || bulkMsg) && (
          <div className="bulk-bar">
            {sel.size > 0 && <strong>{t("{n} ausgewählt", { n: sel.size })}</strong>}
            {sel.size > 0 && (
              <>
                <button className="btn sm" disabled={bulk.isPending} onClick={() => runBulk("reboot")}>⟳ {t("Neustart")}</button>
                <button className="btn sm ghost" disabled={bulk.isPending} onClick={() => runBulk("scan-updates")}>{t("Updates prüfen")}</button>
                <button className="btn sm ghost" disabled={bulk.isPending} onClick={() => runBulk("install-updates")}>{t("Updates durchführen")}</button>
                <button className="btn sm ghost" disabled={bulk.isPending} onClick={() => runBulk("install-security")}>🛡 {t("Sicherheits-Updates")}</button>
                <button className="btn sm ghost" onClick={() => { setBulkMsg(null); setMoreOpen(true); }} title={t("Skript ausführen oder Software installieren/aktualisieren – auf den markierten Geräten")}>▸ {t("Skript / Software …")}</button>
                <button className="btn sm ghost" onClick={() => { setBulkMsg(null); setExportOpen(true); }} title={t("Markierte Geräte als CSV-Datei herunterladen (Excel-kompatibel, inkl. benutzerdefinierter Felder)")}>⤓ {t("Export (CSV)")}</button>
                <button className="btn sm ghost" onClick={() => { setSel(new Set()); setBulkMsg(null); }}>{t("Auswahl aufheben")}</button>
              </>
            )}
            {bulkMsg && <span className={bulkMsg.ok ? "form-ok" : "form-err"}>{bulkMsg.text}</span>}
            {bulkMsg && sel.size === 0 && <button className="btn sm ghost" onClick={() => setBulkMsg(null)}>✕</button>}
          </div>
        )}

        {showAdd && <AddComputerDialog onClose={() => setShowAdd(false)} />}
        {colsOpen && <ColumnsDialog all={allColumns} value={columns.map((c) => c.key)} onChange={setColKeys} onClose={() => setColsOpen(false)} />}
        {moreOpen && <Modal onClose={() => setMoreOpen(false)}><BulkActions initialDevices={[...sel]} /></Modal>}
        {exportOpen && (
          <ExportDialog devices={devices.filter((d) => sel.has(d.id))} onClose={() => setExportOpen(false)}
            onDone={(n) => { setExportOpen(false); setBulkMsg({ ok: true, text: t("{n} Gerät(e) als CSV exportiert.", { n }) }); }} />
        )}
        {isLoading && <div className="muted">{t("Lädt…")}</div>}
        {error && <div className="form-error">{t("Fehler beim Laden.")}</div>}

        {data && (
          <div className="devices-split">
            <div className="devices-table-wrap" ref={listRef} style={{ height: listH, maxHeight: "none" }}>
              <table className="table selectable">
                <thead>
                  <tr>
                    <th className="sel">
                      <input type="checkbox" checked={allVisible} disabled={visibleIds.length === 0} title={t("Alle sichtbaren auswählen")}
                        ref={(el) => { if (el) el.indeterminate = !allVisible && visibleIds.some((id) => sel.has(id)); }}
                        onChange={toggleAll} />
                    </th>
                    {columns.map((c) => <th key={c.key}>{c.label}</th>)}
                  </tr>
                </thead>
                <tbody>
                  {devices.map((d) => (
                    <tr key={d.id} className={selectedId === d.id ? "row-selected" : ""} onClick={() => setSelectedId(d.id)}>
                      <td className="sel" data-label="" onClick={(e) => e.stopPropagation()}>
                        {selectable(d) && <input type="checkbox" checked={sel.has(d.id)} onChange={() => toggleOne(d.id)} />}
                      </td>
                      {columns.map((c) => <Fragment key={c.key}>{labelCell(c.render(d, colCtx), c.label, c.key)}</Fragment>)}
                    </tr>
                  ))}
                  {devices.length === 0 && (
                    <tr><td colSpan={columns.length + 1} className="empty">{t("Keine Geräte gefunden.")}</td></tr>
                  )}
                </tbody>
              </table>
            </div>

            <div className="devices-resizer" onMouseDown={startResize} title={t("Ziehen zum Anpassen")}>
              <span className="devices-resizer-grip" />
            </div>

            {selectedId && data.some((d) => d.id === selectedId) ? (
              <div className="devices-detail-wrap">
                <DevicePanel id={selectedId} focusTab={jump.tab} focusKey={jump.n} />
              </div>
            ) : (
              <div className="devices-detail-wrap empty-panel muted">{t("Gerät auswählen, um Details zu sehen.")}</div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
