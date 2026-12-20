import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { useI18n } from "../i18n";
import { useAuth } from "../auth";
import { CopyText } from "./CopyText";
import { relTime } from "./StatusBadge";
import { ask } from "../dialogs";

interface UserAPIToken { id: string; label: string; token?: string; created_at: string; last_used_at?: string; expires_at?: string; revoked: boolean }

// ApiTokens verwaltet die eigenen API-Tokens (z. B. für Prometheus oder Skripte). Die
// Apps (iOS, Taskleiste) legen ihre Tokens selbst an; sie erscheinen hier ebenfalls.
export function ApiTokens() {
  const { t } = useI18n();
  const { user } = useAuth();
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ["api-tokens"], queryFn: () => api.get<UserAPIToken[]>("/auth/api-tokens") });
  const [label, setLabel] = useState("");
  const [days, setDays] = useState(365);
  const [password, setPassword] = useState("");
  const [created, setCreated] = useState<UserAPIToken | null>(null);
  const [err, setErr] = useState("");
  const create = useMutation({
    mutationFn: () => api.post<UserAPIToken>("/auth/api-tokens", { label: label.trim(), expires_in_hours: days * 24, password }),
    onSuccess: (tok) => { setCreated(tok); setLabel(""); setPassword(""); setErr(""); qc.invalidateQueries({ queryKey: ["api-tokens"] }); },
    onError: (e: Error) => setErr(e.message),
  });
  const revoke = useMutation({
    mutationFn: (id: string) => api.del(`/auth/api-tokens/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["api-tokens"] }),
  });
  const active = (data ?? []).filter((x) => !x.revoked && (!x.expires_at || new Date(x.expires_at) > new Date()));
  const local = user?.auth_source === "local" || !user?.auth_source;
  return (
    <section className="card">
      <h2>{t("API-Tokens")}</h2>
      <p className="muted small">{t("Für Skripte und Abrufe wie Prometheus (/api/v1/metrics): ein Token handelt mit Ihren Rechten und Ihrem Daten-Scope. Mitschicken als Header „Authorization: Bearer <Token>“. Die Apps legen ihre Tokens selbst an.")}</p>
      <div className="inline-form">
        <label>{t("Bezeichnung")}<input value={label} onChange={(e) => setLabel(e.target.value)} placeholder="prometheus" maxLength={100} /></label>
        <label>{t("Gültig")}
          <select value={days} onChange={(e) => setDays(Number(e.target.value))}>
            <option value={30}>{t("{n} Tage", { n: 30 })}</option>
            <option value={90}>{t("{n} Tage", { n: 90 })}</option>
            <option value={365}>{t("1 Jahr")}</option>
          </select>
        </label>
        {local && <label>{t("Passwort")}<input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" /></label>}
        <button className="btn primary" disabled={!label.trim() || create.isPending} onClick={() => { setCreated(null); create.mutate(); }}>{t("Token anlegen")}</button>
      </div>
      {!local && <p className="muted small">{t("Konten aus Verzeichnis/SSO: Tokens lassen sich in den ersten 10 Minuten nach der Anmeldung anlegen.")}</p>}
      {err && <p className="error small">{err}</p>}
      {created?.token && (
        <div className="card" style={{ background: "var(--bg-subtle, transparent)", marginBottom: 12 }}>
          <strong>{t("Token „{l}“ – jetzt kopieren, es wird nicht wieder angezeigt:", { l: created.label })}</strong>
          <div className="mono" style={{ marginTop: 6, wordBreak: "break-all" }}><CopyText value={created.token} /></div>
        </div>
      )}
      {active.length > 0 ? (
        <table className="table">
          <thead><tr><th>{t("Bezeichnung")}</th><th>{t("Angelegt")}</th><th>{t("Zuletzt benutzt")}</th><th>{t("Läuft ab")}</th><th></th></tr></thead>
          <tbody>
            {active.map((x) => (
              <tr key={x.id}>
                <td>{x.label || "—"}</td>
                <td className="muted">{new Date(x.created_at).toLocaleDateString()}</td>
                <td className="muted">{x.last_used_at ? relTime(x.last_used_at) : t("nie")}</td>
                <td className="muted">{x.expires_at ? new Date(x.expires_at).toLocaleDateString() : "—"}</td>
                <td><button className="btn ghost sm danger" disabled={revoke.isPending} onClick={async () => { if (await ask(t("Token „{l}“ widerrufen?", { l: x.label }))) revoke.mutate(x.id); }}>{t("Widerrufen")}</button></td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : <p className="muted small">{t("Keine aktiven Tokens.")}</p>}
    </section>
  );
}
