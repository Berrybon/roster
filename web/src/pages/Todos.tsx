import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { useI18n } from "../i18n";
import { useAuth } from "../auth";
import type { DeviceTodo } from "../types";
import { TodoRow } from "../components/DeviceTodos";

type Status = "open" | "done" | "all";

const today = () => new Date().toISOString().slice(0, 10);

// Todos ist die Seite mit allen To-dos über alle Geräte (#53): filterbar nach Status,
// Client/Standort und Text; ein Klick auf den Gerätenamen springt zum Gerät.
export function Todos() {
  const { t } = useI18n();
  const { hasPerm } = useAuth();
  const canOperate = hasPerm("devices.operate");
  const [status, setStatus] = useState<Status>("open");
  const [client, setClient] = useState("");
  const [site, setSite] = useState("");
  const [q, setQ] = useState("");
  const { data, isLoading, isError } = useQuery({
    queryKey: ["todos", status === "open" ? "open" : "all"],
    queryFn: () => api.get<DeviceTodo[]>(status === "open" ? "/todos?open=1" : "/todos"),
    refetchInterval: 60_000,
  });

  // Clients/Standorte aus den vorhandenen Einträgen – so stehen nur Auswahlen mit Treffern da.
  const clients = useMemo(() => {
    const m = new Map<string, string>();
    for (const td of data ?? []) if (td.client_id) m.set(td.client_id, td.client_name || td.client_id);
    return [...m].sort((a, b) => a[1].localeCompare(b[1]));
  }, [data]);
  const sites = useMemo(() => {
    const m = new Map<string, string>();
    for (const td of data ?? []) if (td.site_id && (!client || td.client_id === client)) m.set(td.site_id, td.site_name || td.site_id);
    return [...m].sort((a, b) => a[1].localeCompare(b[1]));
  }, [data, client]);

  const needle = q.trim().toLowerCase();
  const list = (data ?? []).filter((td) =>
    (status !== "done" || td.done_at) &&
    (!client || td.client_id === client) &&
    (!site || td.site_id === site) &&
    (!needle || td.note.toLowerCase().includes(needle) || (td.hostname ?? "").toLowerCase().includes(needle)));
  const openCount = (data ?? []).filter((td) => !td.done_at).length;
  const overdue = (data ?? []).filter((td) => !td.done_at && td.due_date && td.due_date < today()).length;

  return (
    <div className="page">
      <header className="page-head">
        <div>
          <h1>{t("To-dos")}</h1>
          <p className="muted small">
            {t("{n} offen", { n: openCount })}{overdue > 0 && <> · <span className="badge badge-offline">{t("{n} überfällig", { n: overdue })}</span></>}
          </p>
        </div>
      </header>

      <p className="muted small">
        {t("To-dos legst du am Gerät in der Übersicht an. Die offenen Einträge kannst du dir auch aufs Dashboard legen:")}{" "}
        <Link to="/dashboard">{t("Übersicht")}</Link> → {t("„+ Diagramm hinzufügen“ → Quelle „To-dos“.")}
      </p>

      <section className="card">
        <div className="inline-form" style={{ flexWrap: "wrap", marginBottom: 8 }}>
          <select value={status} onChange={(e) => setStatus(e.target.value as Status)}>
            <option value="open">{t("Offen")}</option>
            <option value="done">{t("Erledigt")}</option>
            <option value="all">{t("Alle")}</option>
          </select>
          <select value={client} onChange={(e) => { setClient(e.target.value); setSite(""); }}>
            <option value="">{t("Alle Clients")}</option>
            {clients.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
          </select>
          <select value={site} onChange={(e) => setSite(e.target.value)}>
            <option value="">{t("Alle Standorte")}</option>
            {sites.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
          </select>
          <input placeholder={t("Suche: Gerät oder Text")} value={q} onChange={(e) => setQ(e.target.value)} style={{ minWidth: 220 }} />
        </div>
        {isLoading ? <p className="muted">{t("Lädt…")}</p>
          : isError ? <p className="muted">{t("Daten konnten nicht geladen werden.")}</p>
          : list.length === 0 ? <p className="muted">{status === "open" && !client && !site && !needle ? t("Keine offenen To-dos. Einträge legst du im Gerät auf der Übersicht an.") : t("Keine Treffer.")}</p>
          : <ul className="todo-list">{list.map((td) => <TodoRow key={td.id} td={td} canOperate={canOperate} showDevice actions />)}</ul>}
      </section>
    </div>
  );
}
