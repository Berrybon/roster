import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../api";
import { useI18n } from "../i18n";

// Anmeldung über Verzeichnisdienst (LDAP/Active Directory) und OIDC/SSO.

type RoleMapping = { admin: string[] | null; technician: string[] | null; viewer: string[] | null; default: string };
type LDAPConfig = {
  enabled: boolean; url: string; start_tls: boolean; skip_verify: boolean; bind_dn: string; bind_password?: string;
  base_dn: string; user_filter: string; username_attr: string; email_attr: string; group_attr: string; roles: RoleMapping;
};
type OIDCConfig = {
  enabled: boolean; name: string; issuer: string; client_id: string; client_secret?: string; redirect_url: string;
  scopes: string; username_claim: string; email_claim: string; groups_claim: string; roles: RoleMapping; skip_2fa: boolean;
};
type AuthConfigView = {
  ldap: LDAPConfig; oidc: OIDCConfig;
  ldap_has_password: boolean; oidc_has_secret: boolean; oidc_default_redirect: string;
};
type LDAPTestResult = { status: string; user?: { username: string; email: string; groups: string[] | null; role: string } };

export function ExternalAuthSettings() {
  const { t } = useI18n();
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ["auth-config"], queryFn: () => api.get<AuthConfigView>("/settings/auth") });
  const [ldap, setLdap] = useState<LDAPConfig | null>(null);
  const [oidc, setOidc] = useState<OIDCConfig | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [testUser, setTestUser] = useState("");
  const [testRes, setTestRes] = useState<LDAPTestResult | null>(null);
  const [testErr, setTestErr] = useState("");

  useEffect(() => {
    if (data) { setLdap({ ...data.ldap, bind_password: "" }); setOidc({ ...data.oidc, client_secret: "" }); }
  }, [data]);

  const save = useMutation({
    mutationFn: () => api.put("/settings/auth", { ldap, oidc }),
    onSuccess: () => { setMsg({ ok: true, text: t("Gespeichert.") }); qc.invalidateQueries({ queryKey: ["auth-config"] }); },
    onError: (e) => setMsg({ ok: false, text: e instanceof ApiError ? e.message : String(e) }),
  });
  const test = useMutation({
    mutationFn: () => api.post<LDAPTestResult>("/settings/auth/ldap-test", { config: { ldap }, username: testUser.trim() }),
    onMutate: () => { setTestRes(null); setTestErr(""); },
    onSuccess: setTestRes,
    onError: (e) => setTestErr(e instanceof ApiError ? e.message : String(e)),
  });

  if (!data || !ldap || !oidc) return null;
  const L = (p: Partial<LDAPConfig>) => setLdap({ ...ldap, ...p });
  const O = (p: Partial<OIDCConfig>) => setOidc({ ...oidc, ...p });
  const roleName: Record<string, string> = { admin: t("Admin"), technician: t("Techniker"), viewer: t("Viewer"), "": t("kein Zugang") };

  return (
    <section className="card">
      <h2>{t("Anmeldung (Verzeichnis & SSO)")}</h2>
      <p className="muted small">
        {t("Konten aus dem Verzeichnisdienst oder vom SSO-Anbieter werden beim ersten Anmelden angelegt. Lokale Konten funktionieren weiterhin – behalten Sie mindestens einen lokalen Admin als Notzugang.")}
      </p>

      <h3>{t("Verzeichnisdienst (LDAP / Active Directory)")}</h3>
      <label className="check-inline"><input type="checkbox" checked={ldap.enabled} onChange={(e) => L({ enabled: e.target.checked })} /> {t("Anmeldung über das Verzeichnis aktivieren")}</label>
      <div className="auth-grid">
        <Field label={t("Server-URL")} hint={t("Active Directory verlangt ldaps:// (Port 636) oder StartTLS.")}>
          <input value={ldap.url} placeholder="ldaps://dc.example.local:636" onChange={(e) => L({ url: e.target.value })} />
        </Field>
        <Field label={t("Basis-DN")}>
          <input value={ldap.base_dn} placeholder="DC=example,DC=local" onChange={(e) => L({ base_dn: e.target.value })} />
        </Field>
        <Field label={t("Dienstkonto (Bind-DN)")} hint={t("Leer = anonyme Suche.")}>
          <input value={ldap.bind_dn} placeholder="CN=roster,CN=Users,DC=example,DC=local" onChange={(e) => L({ bind_dn: e.target.value })} />
        </Field>
        <Field label={t("Passwort des Dienstkontos")}>
          <input type="password" autoComplete="new-password" value={ldap.bind_password ?? ""}
            placeholder={data.ldap_has_password ? t("leer = unverändert") : ""} onChange={(e) => L({ bind_password: e.target.value })} />
        </Field>
        <Field wide label={t("Benutzerfilter")} hint={t("{username} wird durch den eingegebenen Namen ersetzt.")}>
          <input value={ldap.user_filter} onChange={(e) => L({ user_filter: e.target.value })} />
        </Field>
        <div className="auth-attrs">
          <Field label={t("Attribut Name")}><input value={ldap.username_attr} onChange={(e) => L({ username_attr: e.target.value })} /></Field>
          <Field label={t("Attribut E-Mail")}><input value={ldap.email_attr} onChange={(e) => L({ email_attr: e.target.value })} /></Field>
          <Field label={t("Attribut Gruppen")}><input value={ldap.group_attr} onChange={(e) => L({ group_attr: e.target.value })} /></Field>
        </div>
      </div>
      <div className="auth-checks">
        <label className="check-inline"><input type="checkbox" checked={ldap.start_tls} onChange={(e) => L({ start_tls: e.target.checked })} /> {t("StartTLS (bei ldap://)")}</label>
        <label className="check-inline"><input type="checkbox" checked={ldap.skip_verify} onChange={(e) => L({ skip_verify: e.target.checked })} /> {t("Zertifikat nicht prüfen (nur zum Testen)")}</label>
      </div>
      <RoleMappingEditor value={ldap.roles} onChange={(roles) => L({ roles })}
        hint={t("Gruppen als vollständiger DN oder nur mit ihrem Namen (CN). Verschachtelte AD-Gruppen werden nicht aufgelöst.")} />
      <div className="inline-form" style={{ marginTop: 10, marginBottom: 4 }}>
        <input placeholder={t("Testkonto (optional)")} value={testUser} onChange={(e) => setTestUser(e.target.value)} />
        <button className="btn" onClick={() => test.mutate()} disabled={test.isPending || !ldap.url}>
          {test.isPending ? t("Prüfe…") : t("Verbindung testen")}
        </button>
      </div>
      {testErr && <p className="error small">{testErr}</p>}
      {testRes && (
        <p className="small">
          ✓ {t("Verbindung und Dienstkonto in Ordnung.")}
          {testRes.user && <> {t("Gefunden: {name} ({mail}) – Rolle bei Anmeldung: {role}.", {
            name: testRes.user.username, mail: testRes.user.email || "—", role: roleName[testRes.user.role] ?? testRes.user.role,
          })}<br /><span className="muted">{t("Gruppen")}: {(testRes.user.groups ?? []).join("; ") || "—"}</span></>}
        </p>
      )}

      <h3 style={{ marginTop: 22 }}>{t("Single Sign-on (OpenID Connect)")}</h3>
      <label className="check-inline"><input type="checkbox" checked={oidc.enabled} onChange={(e) => O({ enabled: e.target.checked })} /> {t("Anmeldung über SSO aktivieren")}</label>
      <div className="auth-grid">
        <Field label={t("Name auf dem Anmeldeknopf")}><input value={oidc.name} placeholder="Microsoft" onChange={(e) => O({ name: e.target.value })} /></Field>
        <Field label={t("Issuer-URL")} hint={t("z. B. https://login.microsoftonline.com/<Tenant-ID>/v2.0")}>
          <input value={oidc.issuer} placeholder="https://auth.example.com/realms/it" onChange={(e) => O({ issuer: e.target.value })} />
        </Field>
        <Field label={t("Client-ID")}><input value={oidc.client_id} onChange={(e) => O({ client_id: e.target.value })} /></Field>
        <Field label={t("Client-Secret")}>
          <input type="password" autoComplete="new-password" value={oidc.client_secret ?? ""}
            placeholder={data.oidc_has_secret ? t("leer = unverändert") : ""} onChange={(e) => O({ client_secret: e.target.value })} />
        </Field>
        <Field label={t("Redirect-URL")} hint={t("Diese Adresse beim Anbieter als Redirect-URI eintragen. Leer = {url}", { url: data.oidc_default_redirect })}>
          <input value={oidc.redirect_url} placeholder={data.oidc_default_redirect} onChange={(e) => O({ redirect_url: e.target.value })} />
        </Field>
        <Field label={t("Scopes")} hint={t("Zusätzlich zu openid, durch Leerzeichen getrennt.")}>
          <input value={oidc.scopes} onChange={(e) => O({ scopes: e.target.value })} />
        </Field>
        <div className="auth-attrs">
          <Field label={t("Claim Name")}><input value={oidc.username_claim} onChange={(e) => O({ username_claim: e.target.value })} /></Field>
          <Field label={t("Claim E-Mail")}><input value={oidc.email_claim} onChange={(e) => O({ email_claim: e.target.value })} /></Field>
          <Field label={t("Claim Gruppen")}><input value={oidc.groups_claim} onChange={(e) => O({ groups_claim: e.target.value })} /></Field>
        </div>
      </div>
      <div className="auth-checks">
        <label className="check-inline"><input type="checkbox" checked={oidc.skip_2fa} onChange={(e) => O({ skip_2fa: e.target.checked })} /> {t("Keine Roster-2FA für SSO-Konten (die MFA übernimmt der Anbieter)")}</label>
      </div>
      <RoleMappingEditor value={oidc.roles} onChange={(roles) => O({ roles })}
        hint={t("Werte aus dem Gruppen-Claim, z. B. Gruppen-IDs bei Entra ID oder Gruppennamen bei Keycloak.")} />

      <div style={{ marginTop: 16, display: "flex", gap: 10, alignItems: "center" }}>
        <button className="btn primary" onClick={() => { setMsg(null); save.mutate(); }} disabled={save.isPending}>{t("Speichern")}</button>
        {msg && <span className={msg.ok ? "muted small" : "error small"}>{msg.text}</span>}
      </div>
    </section>
  );
}

function Field({ label, hint, wide, children }: { label: string; hint?: string; wide?: boolean; children: React.ReactNode }) {
  return (
    <label className="field" style={wide ? { gridColumn: "1 / -1" } : undefined}>
      <span>{label}</span>
      {children}
      {hint && <small className="muted">{hint}</small>}
    </label>
  );
}

// RoleMappingEditor: je Rolle eine Gruppe pro Zeile, dazu die Rolle ohne passende Gruppe.
function RoleMappingEditor({ value, onChange, hint }: { value: RoleMapping; onChange: (v: RoleMapping) => void; hint: string }) {
  const { t } = useI18n();
  const rows: { key: "admin" | "technician" | "viewer"; label: string }[] = [
    { key: "admin", label: t("Gruppen für Admin") },
    { key: "technician", label: t("Gruppen für Techniker") },
    { key: "viewer", label: t("Gruppen für Viewer") },
  ];
  return (
    <div className="auth-roles">
      <h4>{t("Rollen aus Gruppen")}</h4>
      <p className="muted small">{hint} {t("Sind Gruppen eingetragen, wird die Rolle bei jeder Anmeldung neu bestimmt.")}</p>
      <div className="auth-attrs">
        {rows.map((r) => (
          <label key={r.key} className="field">
            <span>{r.label}</span>
            <textarea rows={3} value={(value[r.key] ?? []).join("\n")}
              onChange={(e) => onChange({ ...value, [r.key]: e.target.value.split("\n") })} />
          </label>
        ))}
      </div>
      <label className="field" style={{ maxWidth: 360, marginTop: 8 }}>
        <span>{t("Ohne passende Gruppe")}</span>
        <select value={value.default} onChange={(e) => onChange({ ...value, default: e.target.value })}>
          <option value="">{t("Zugang verweigern")}</option>
          <option value="viewer">{t("Viewer (nur lesen)")}</option>
          <option value="technician">{t("Techniker (bedienen)")}</option>
          <option value="admin">{t("Admin (alles)")}</option>
        </select>
      </label>
    </div>
  );
}
