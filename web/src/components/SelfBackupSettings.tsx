import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../api";
import { useI18n } from "../i18n";
import { ask } from "../dialogs";

// Sicherung von Roster selbst: täglich automatisch, auf Knopfdruck, als Download.

type Settings = { enabled: boolean; time: string; keep: number };
type BackupFile = { name: string; size: number; created: string };
type LastResult = { at: string; ok: boolean; error?: string; file?: string; size?: number; rows?: number; duration_s?: number };
type State = { dir: string; settings: Settings; files: BackupFile[]; last: LastResult | null; running: boolean };

function fmtSize(b: number) {
  if (b >= 1 << 30) return (b / (1 << 30)).toFixed(1) + " GB";
  if (b >= 1 << 20) return (b / (1 << 20)).toFixed(1) + " MB";
  return Math.max(1, Math.round(b / 1024)) + " KB";
}

export function SelfBackupSettings() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery({
    queryKey: ["self-backups"],
    queryFn: () => api.get<State>("/system/backups"),
    refetchInterval: (q) => (q.state.data?.running ? 2000 : false),
  });
  const [form, setForm] = useState<Settings | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  useEffect(() => { if (data && !form) setForm(data.settings); }, [data, form]);
  const invalidate = () => qc.invalidateQueries({ queryKey: ["self-backups"] });

  const save = useMutation({
    mutationFn: () => api.put("/system/backups/settings", form),
    onSuccess: () => { setMsg({ ok: true, text: t("Gespeichert.") }); invalidate(); },
    onError: (e) => setMsg({ ok: false, text: e instanceof ApiError ? e.message : String(e) }),
  });
  const run = useMutation({
    mutationFn: () => api.post("/system/backups"),
    onSuccess: () => { setMsg(null); invalidate(); },
    onError: (e) => setMsg({ ok: false, text: e instanceof ApiError ? e.message : String(e) }),
  });
  const del = useMutation({ mutationFn: (name: string) => api.del(`/system/backups/${name}`), onSuccess: invalidate });

  if (!data || !form) return null;
  const last = data.last;
  return (
    <section className="card">
      <h2>{t("Sicherung von Roster")}</h2>
      <p className="muted small">
        {t("Sichert die komplette Datenbank in ein Format, das sich in SQLite und PostgreSQL zurückspielen lässt (roster-server restore). Der Schlüssel secret.key gehört nicht dazu – ihn einmalig getrennt aufbewahren, sonst sind 2FA-, BitLocker- und Zugangsgeheimnisse nach einer Wiederherstellung unlesbar.")}
      </p>
      <p className="small">
        {t("Ablageordner")}: {data.dir ? <code>{data.dir}</code> : <span className="muted">{t("keiner – backup_dir in der Konfiguration setzen; Download geht trotzdem.")}</span>}
      </p>

      <div className="inline-form" style={{ alignItems: "center" }}>
        <label className="check-inline">
          <input type="checkbox" checked={form.enabled} disabled={!data.dir} onChange={(e) => setForm({ ...form, enabled: e.target.checked })} />
          {t("Täglich automatisch sichern um")}
        </label>
        <input type="time" value={form.time} onChange={(e) => setForm({ ...form, time: e.target.value })} style={{ minWidth: 0, width: 110 }} />
        <label className="check-inline">{t("aufbewahren")}
          <input type="number" min={1} max={365} value={form.keep} onChange={(e) => setForm({ ...form, keep: Number(e.target.value) })} style={{ width: 70 }} />
        </label>
        <button className="btn primary" onClick={() => { setMsg(null); save.mutate(); }} disabled={save.isPending}>{t("Speichern")}</button>
      </div>

      <div style={{ display: "flex", gap: 10, alignItems: "center", flexWrap: "wrap" }}>
        <button className="btn" onClick={() => run.mutate()} disabled={!data.dir || data.running || run.isPending}>
          {data.running ? t("Sicherung läuft…") : t("Jetzt sichern")}
        </button>
        <a className="btn" href="/api/v1/system/backup-download">{t("Sicherung herunterladen")}</a>
        {msg && <span className={msg.ok ? "muted small" : "error small"}>{msg.text}</span>}
      </div>

      {last && (
        <p className="small" style={{ marginTop: 10 }}>
          {t("Letzte Sicherung")}: {new Date(last.at).toLocaleString()} –{" "}
          {last.ok
            ? <span>{t("erfolgreich, {size}, {rows} Zeilen in {sec} s", { size: fmtSize(last.size ?? 0), rows: String(last.rows ?? 0), sec: (last.duration_s ?? 0).toFixed(1) })}</span>
            : <span className="error">{t("fehlgeschlagen")}: {last.error}</span>}
        </p>
      )}

      {data.files.length > 0 && (
        <table className="table" style={{ marginTop: 8 }}>
          <thead><tr><th>{t("Datei")}</th><th>{t("Größe")}</th><th>{t("Erstellt")}</th><th></th></tr></thead>
          <tbody>
            {data.files.map((f) => (
              <tr key={f.name}>
                <td><a href={`/api/v1/system/backups/${f.name}`}>{f.name}</a></td>
                <td className="muted">{fmtSize(f.size)}</td>
                <td className="muted">{new Date(f.created).toLocaleString()}</td>
                <td><button className="btn ghost sm" onClick={async () => await ask(t("Sicherung „{name}“ löschen?", { name: f.name })) && del.mutate(f.name)}>{t("Löschen")}</button></td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
