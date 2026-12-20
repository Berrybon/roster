import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { api } from "../api";
import { useI18n } from "../i18n";
import { useAuth } from "../auth";
import { AutoSettings, type AppUpdateSettings } from "./AppUpdates";
import { ask } from "../dialogs";

interface DockerUpdateTarget { device_id: string; hostname: string; container_id: string; name: string; image: string; compose?: string; state: string }

// DockerUpdatesTab: Container, für deren Image die Registry einen neueren Stand hat, über
// alle Geräte im eigenen Bereich – mit Aktualisieren (Auswahl, alle) und täglicher Automatik.
export function DockerUpdatesTab() {
  const { t } = useI18n();
  const { hasPerm } = useAuth();
  const canOperate = hasPerm("devices.operate");
  const canEdit = hasPerm("page.settings");
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({
    queryKey: ["docker-updates"],
    queryFn: () => api.get<{ containers: DockerUpdateTarget[]; settings: AppUpdateSettings }>("/docker-updates"),
    refetchInterval: 60000,
  });
  const list = data?.containers ?? [];
  const key = (c: DockerUpdateTarget) => `${c.device_id}/${c.container_id}`;
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [msg, setMsg] = useState("");
  const byDevice = useMemo(() => {
    const m = new Map<string, DockerUpdateTarget[]>();
    for (const c of list) m.set(c.device_id, [...(m.get(c.device_id) ?? []), c]);
    return [...m.values()];
  }, [list]);
  const run = useMutation({
    mutationFn: (body: { all?: boolean; devices?: Record<string, string[]> }) => api.post<{ queued: number }>("/docker-updates/install", body),
    onSuccess: (r) => { setMsg(t("Auf {n} Gerät(en) eingereiht – Ergebnis je Gerät in der Befehlsliste.", { n: r.queued })); setSel(new Set()); qc.invalidateQueries({ queryKey: ["docker-updates"] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  const runSelected = () => {
    const devices: Record<string, string[]> = {};
    for (const c of list) if (sel.has(key(c))) devices[c.device_id] = [...(devices[c.device_id] ?? []), c.container_id];
    setMsg(""); run.mutate({ devices });
  };
  const toggle = (k: string) => setSel((p) => { const n = new Set(p); if (n.has(k)) n.delete(k); else n.add(k); return n; });

  return (
    <>
      {data && <AutoSettings initial={data.settings} canEdit={canEdit} endpoint="/settings/docker-updates" queryKey="docker-updates"
        intro={t("Einmal täglich aktualisiert der Server die freigegebenen Container mit Image-Update: Container aus einem Compose-Projekt werden mit docker compose pull und up -d neu erstellt, einzeln gestartete bekommen nur das neue Image. Ist die Uhrzeit heute schon vorbei, ab morgen.")}
        includeLabel={t("Nur diese Images/Container (leer = alle)")} includePh="nginx*, ghcr.io/meine-firma/*" excludePh="postgres*, mariadb*, *mailcow*"
        hint={t("Image-Angabe oder Container-Name, ohne Groß-/Kleinschreibung; * als Platzhalter; mehrere mit Komma trennen. Ausnahmen gehen vor – Datenbanken und Anwendungen mit eigenem Update-Verfahren (z. B. mailcow) besser ausnehmen.")} />}
      <section className="card">
        <p className="muted small" style={{ marginTop: 0 }}>
          {t("Container, für deren Image die Registry unter demselben Tag einen neueren Stand hat (täglicher Abgleich des Agents). Ein neuer Stand unter einem festen Tag ist meist ein Sicherheits- oder Fehlerkorrektur-Build; ein Wechsel auf eine neue Version (anderer Tag) passiert hier nicht.")}
        </p>
        {msg && <p className="small">{msg}</p>}
        {isLoading ? <p className="muted">{t("Lädt…")}</p> : list.length === 0 ? (
          <p className="empty">{t("Keine Image-Updates gemeldet.")}</p>
        ) : (<>
          {canOperate && (
            <div className="inline-form" style={{ marginBottom: 8 }}>
              <button className="btn sm" disabled={run.isPending || sel.size === 0} onClick={runSelected}>{t("Ausgewählte aktualisieren ({n})", { n: sel.size })}</button>
              <button className="btn ghost sm" disabled={run.isPending} onClick={async () => { if (await ask(t("Alle {n} Container mit Image-Update aktualisieren? Sie werden dabei neu gestartet.", { n: list.length }))) { setMsg(""); run.mutate({ all: true }); } }}>{t("Alle aktualisieren")}</button>
            </div>
          )}
          <table className="table">
            <thead><tr>{canOperate && <th style={{ width: 28 }}></th>}<th>{t("Gerät")}</th><th>{t("Container")}</th><th>Image</th><th>{t("Compose-Projekt")}</th><th>{t("Status")}</th></tr></thead>
            <tbody>
              {byDevice.flatMap((group) => group.map((c, i) => (
                <tr key={key(c)}>
                  {canOperate && <td><input type="checkbox" checked={sel.has(key(c))} onChange={() => toggle(key(c))} /></td>}
                  <td>{i === 0 ? <Link to={`/devices/${c.device_id}`} className="link-strong">{c.hostname}</Link> : ""}</td>
                  <td>{c.name}</td>
                  <td className="mono small">{c.image}</td>
                  <td className="muted small">{c.compose || <span title={t("Nicht per Compose gestartet – es wird nur das neue Image geladen, der Container muss von Hand neu erstellt werden.")}>— ⚠</span>}</td>
                  <td className="muted small">{c.state}</td>
                </tr>
              )))}
            </tbody>
          </table>
        </>)}
      </section>
    </>
  );
}
