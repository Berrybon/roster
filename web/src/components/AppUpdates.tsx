import { Fragment, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { api } from "../api";
import { useI18n } from "../i18n";
import { useAuth } from "../auth";

export interface AppUpdateGroup { manager: string; id: string; name: string; devices: number; available: string[] }
export interface AppUpdateDevice { device_id: string; hostname: string; manager: string; id: string; name: string; version: string; available: string }
export interface AppUpdateSettings { enabled: boolean; time: string; include: string[]; exclude: string[] }

const splitList = (s: string) => s.split(",").map((x) => x.trim()).filter(Boolean);

// AppUpdatesTab: veraltete Programme anderer Hersteller (Windows: winget/Chocolatey)
// über alle Geräte im eigenen Bereich, mit Aktualisieren je Programm und der täglichen
// Automatik (Freigabe/Ausnahmen).
export function AppUpdatesTab() {
  const { t } = useI18n();
  const { hasPerm } = useAuth();
  const canOperate = hasPerm("devices.operate");
  const canEdit = hasPerm("page.settings");
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({
    queryKey: ["app-updates"],
    queryFn: () => api.get<{ apps: AppUpdateGroup[]; settings: AppUpdateSettings }>("/app-updates"),
    refetchInterval: 60000,
  });
  const [open, setOpen] = useState<string | null>(null);
  const [msg, setMsg] = useState("");
  const install = useMutation({
    mutationFn: (a: AppUpdateGroup) => api.post<{ queued: number }>("/app-updates/install", { manager: a.manager, id: a.id }),
    onSuccess: (r, a) => { setMsg(t("{name}: auf {n} Gerät(en) eingereiht.", { name: a.name, n: r.queued })); qc.invalidateQueries({ queryKey: ["app-updates"] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  const apps = data?.apps ?? [];
  return (
    <>
      {data && <AutoSettings initial={data.settings} canEdit={canEdit} endpoint="/settings/app-updates" queryKey="app-updates"
        intro={t("Einmal täglich reiht der Server für jedes Windows-Gerät die freigegebenen Programm-Updates ein; ist die Uhrzeit heute schon vorbei, ab morgen. Geräte, die gerade offline sind, holen sie innerhalb von 72 Stunden nach.")}
        includeLabel={t("Nur diese Programme (leer = alle)")} includePh="Google.Chrome, Mozilla.Firefox*, 7zip.7zip" excludePh="Microsoft.Office*, *Java*"
        hint={t("Paket-ID oder Name, ohne Groß-/Kleinschreibung; * als Platzhalter, ohne * muss es genau passen; mehrere mit Komma trennen. Ausnahmen gehen vor.")} />}
      <section className="card">
        <p className="muted small" style={{ marginTop: 0 }}>
          {t("Programme mit neuerer Version laut winget bzw. Chocolatey auf Windows-Geräten. Unter Linux kommen solche Updates über den Paketmanager und stehen unter „Ausstehend“. winget sieht nur systemweit installierte Programme, keine pro Benutzer installierten.")}
        </p>
        {msg && <p className="small">{msg}</p>}
        {isLoading ? <p className="muted">{t("Lädt…")}</p> : apps.length === 0 ? (
          <p className="empty">{t("Keine veralteten Programme gemeldet.")}</p>
        ) : (
          <table className="table">
            <thead><tr><th>{t("Programm")}</th><th>{t("Paket")}</th><th>{t("Neue Version")}</th><th>{t("Geräte")}</th><th></th></tr></thead>
            <tbody>
              {apps.map((a) => {
                const key = `${a.manager}:${a.id}`;
                return (
                  <Fragment key={key}>
                    <tr className="selectable" style={{ cursor: "pointer" }} onClick={() => setOpen(open === key ? null : key)}>
                      <td><strong>{a.name}</strong></td>
                      <td className="mono small">{a.manager} · {a.id}</td>
                      <td className="mono small">{a.available.join(", ")}</td>
                      <td>{a.devices}</td>
                      <td style={{ whiteSpace: "nowrap" }} onClick={(e) => e.stopPropagation()}>
                        {canOperate && <button className="btn ghost sm" disabled={install.isPending} onClick={() => install.mutate(a)}>{t("Überall aktualisieren")}</button>}
                      </td>
                    </tr>
                    {open === key && <tr><td colSpan={5}><AppDevices app={a} canOperate={canOperate} /></td></tr>}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        )}
      </section>
    </>
  );
}

function AppDevices({ app, canOperate }: { app: AppUpdateGroup; canOperate: boolean }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({
    queryKey: ["app-update-devices", app.manager, app.id],
    queryFn: () => api.get<AppUpdateDevice[]>(`/app-updates/devices?manager=${encodeURIComponent(app.manager)}&id=${encodeURIComponent(app.id)}`),
  });
  const [done, setDone] = useState<Record<string, boolean>>({});
  const one = useMutation({
    mutationFn: (d: AppUpdateDevice) => api.post("/app-updates/install", { device_id: d.device_id, manager: d.manager, id: d.id }),
    onSuccess: (_r, d) => { setDone((x) => ({ ...x, [d.device_id]: true })); qc.invalidateQueries({ queryKey: ["device", d.device_id] }); },
  });
  if (isLoading) return <p className="muted">{t("Lädt…")}</p>;
  return (
    <table className="table compact">
      <thead><tr><th>{t("Gerät")}</th><th>{t("Installiert")}</th><th>{t("Verfügbar")}</th><th></th></tr></thead>
      <tbody>
        {(data ?? []).map((d) => (
          <tr key={d.device_id}>
            <td><Link to={`/devices/${d.device_id}`} className="link-strong">{d.hostname}</Link></td>
            <td className="mono small">{d.version}</td>
            <td className="mono small">{d.available}</td>
            <td>{canOperate && (done[d.device_id]
              ? <span className="muted small">{t("eingereiht")}</span>
              : <button className="btn ghost sm" disabled={one.isPending} onClick={() => one.mutate(d)}>{t("Update installieren")}</button>)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

// AutoSettings: tägliche Automatik mit Freigabeliste und Ausnahmen (Programme, Docker-Images).
export function AutoSettings({ initial, canEdit, endpoint, queryKey, intro, includeLabel, includePh, excludePh, hint }: {
  initial: AppUpdateSettings; canEdit: boolean; endpoint: string; queryKey: string;
  intro: string; includeLabel: string; includePh: string; excludePh: string; hint: string;
}) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const [f, setF] = useState({ enabled: initial.enabled, time: initial.time, include: initial.include.join(", "), exclude: initial.exclude.join(", ") });
  const [msg, setMsg] = useState("");
  const save = useMutation({
    mutationFn: () => api.put(endpoint, { enabled: f.enabled, time: f.time, include: splitList(f.include), exclude: splitList(f.exclude) }),
    onSuccess: () => { setMsg(t("Gespeichert.")); qc.invalidateQueries({ queryKey: [queryKey] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  return (
    <section className="card" style={{ marginBottom: 14 }}>
      <h3 style={{ marginTop: 0 }}>{t("Automatisch aktualisieren")}</h3>
      <p className="muted small">{intro}</p>
      <div className="kv-grid">
        <label className="check-inline"><input type="checkbox" disabled={!canEdit} checked={f.enabled} onChange={(e) => setF({ ...f, enabled: e.target.checked })} /> {t("Täglich automatisch aktualisieren")}</label>
        <label>{t("Uhrzeit")}<input type="time" disabled={!canEdit} value={f.time} onChange={(e) => setF({ ...f, time: e.target.value })} /></label>
      </div>
      <div className="kv-grid" style={{ marginTop: 10 }}>
        <label>{includeLabel}<input disabled={!canEdit} value={f.include} onChange={(e) => setF({ ...f, include: e.target.value })} placeholder={includePh} /></label>
        <label>{t("Ausnahmen")}<input disabled={!canEdit} value={f.exclude} onChange={(e) => setF({ ...f, exclude: e.target.value })} placeholder={excludePh} /></label>
      </div>
      <p className="muted small">{hint}</p>
      {canEdit && (
        <div className="inline-form" style={{ marginBottom: 0 }}>
          <button className="btn primary" disabled={save.isPending} onClick={() => { setMsg(""); save.mutate(); }}>{t("Speichern")}</button>
          {msg && <span className="small">{msg}</span>}
        </div>
      )}
    </section>
  );
}

// DeviceAppUpdates: veraltete Programme eines Geräts (im Updates-Bereich des Geräts).
export function DeviceAppUpdates({ deviceId, canOperate }: { deviceId: string; canOperate: boolean }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ["device-app-updates", deviceId], queryFn: () => api.get<AppUpdateDevice[]>(`/devices/${deviceId}/app-updates`) });
  const [msg, setMsg] = useState("");
  const run = useMutation({
    mutationFn: (a?: AppUpdateDevice) => api.post("/app-updates/install", a ? { device_id: deviceId, manager: a.manager, id: a.id } : { device_id: deviceId }),
    onSuccess: () => { setMsg(t("Eingereiht – Ergebnis in der Befehlsliste unter „Skript ausführen“.")); qc.invalidateQueries({ queryKey: ["device", deviceId] }); },
    onError: (e: Error) => setMsg(e.message),
  });
  if (!data || data.length === 0) return null;
  return (
    <div style={{ marginTop: 14 }}>
      <div className="inline-form" style={{ justifyContent: "space-between", marginBottom: 6 }}>
        <h4 style={{ margin: 0 }}>{t("Programme ({n})", { n: data.length })}</h4>
        {canOperate && <button className="btn ghost sm" disabled={run.isPending} onClick={() => run.mutate(undefined)}>{t("Alle aktualisieren")}</button>}
      </div>
      {msg && <p className="small">{msg}</p>}
      <table className="table compact">
        <thead><tr><th>{t("Programm")}</th><th>{t("Installiert")}</th><th>{t("Verfügbar")}</th><th>{t("Quelle")}</th><th></th></tr></thead>
        <tbody>
          {data.map((a) => (
            <tr key={`${a.manager}:${a.id}`}>
              <td>{a.name}</td>
              <td className="mono small">{a.version}</td>
              <td className="mono small">{a.available}</td>
              <td className="muted small">{a.manager}</td>
              <td>{canOperate && <button className="btn ghost sm" disabled={run.isPending} onClick={() => run.mutate(a)}>{t("Update installieren")}</button>}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
