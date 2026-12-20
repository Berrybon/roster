import { FormEvent, useEffect, useState } from "react";
import { useAuth } from "../auth";
import { api, ApiError } from "../api";
import { ThemeToggle } from "../theme";
import { LangSwitch, useI18n } from "../i18n";

export function Login() {
  const { login, completeTotp } = useAuth();
  const { t } = useI18n();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<string | null>(null); // gesetzt = 2. Faktor nötig
  const [code, setCode] = useState("");
  const [sso, setSso] = useState<string | null>(null); // Beschriftung des SSO-Knopfs
  const [demo, setDemo] = useState<{ user: string; password: string } | null>(null); // öffentliche Demo-Instanz

  // Rücksprung vom SSO-Anbieter: Fehler oder ausstehender 2. Faktor stehen im Fragment
  // (taucht so in keinem Server-Log auf) und werden sofort aus der Adresse entfernt.
  useEffect(() => {
    const h = new URLSearchParams(window.location.hash.slice(1));
    if (h.get("sso_error")) setError(h.get("sso_error")!);
    if (h.get("totp")) setPending(h.get("totp"));
    if (window.location.hash) history.replaceState(null, "", "/");
    api.get<{ oidc?: { name: string }; demo?: boolean; demo_user?: string; demo_password?: string }>("/auth/providers")
      .then((p) => {
        setSso(p.oidc?.name ?? null);
        if (p.demo && p.demo_user) {
          setDemo({ user: p.demo_user, password: p.demo_password ?? "" });
          setUsername((u) => u || p.demo_user!);
          setPassword((pw) => pw || (p.demo_password ?? ""));
        }
      })
      .catch(() => {});
  }, []);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      const res = await login(username, password);
      if ("totp" in res) setPending(res.pending);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t("Anmeldung fehlgeschlagen"));
    } finally {
      setBusy(false);
    }
  };

  const submitCode = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      await completeTotp(pending!, code.trim());
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t("Code ungültig"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="login-wrap">
      {pending ? (
        <form className="login-card" onSubmit={submitCode}>
          <div className="login-top"><LangSwitch /><ThemeToggle /></div>
          <div className="brand login-brand"><span className="brand-mark">▣</span> Roster</div>
          <p className="muted small">{t("Bestätigungscode aus deiner Authenticator-App (oder ein Backup-Code).")}</p>
          <label htmlFor="totp-code">
            {t("Code")}
            <input
              id="totp-code"
              name="otp"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              autoFocus
              inputMode="numeric"
              autoComplete="one-time-code"
              placeholder="123456"
            />
          </label>
          {error && <div className="form-error">{error}</div>}
          <button className="btn primary" disabled={busy} type="submit">{busy ? t("Prüfe…") : t("Bestätigen")}</button>
          <button type="button" className="btn ghost" onClick={() => { setPending(null); setCode(""); setError(""); }}>{t("Zurück")}</button>
        </form>
      ) : (
        <form className="login-card" onSubmit={submit}>
          <div className="login-top"><LangSwitch /><ThemeToggle /></div>
          <div className="brand login-brand"><span className="brand-mark">▣</span> Roster</div>
          {demo && (
            <div className="demo-login">
              <strong>{t("Live-Demo")}</strong> – {t("Anmeldung mit {u} / {p}. Alle Geräte sind simuliert.", { u: demo.user, p: demo.password })}
            </div>
          )}
          <label>
            {t("Benutzername")}
            <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" autoFocus />
          </label>
          <label>
            {t("Passwort")}
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" />
          </label>
          {error && <div className="form-error">{error}</div>}
          <button className="btn primary" disabled={busy} type="submit">{busy ? t("Anmelden…") : t("Anmelden")}</button>
          {sso && <>
            <div className="login-or muted small">{t("oder")}</div>
            <a className="btn" href="/api/v1/auth/oidc/start">{t("Anmelden mit {name}", { name: sso })}</a>
          </>}
        </form>
      )}
    </div>
  );
}
