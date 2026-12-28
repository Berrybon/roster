import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, ApiError } from "../api";
import { useI18n } from "../i18n";
import type { ClientTree, Group, Script, DeployPackage, Device } from "../types";
import { ask } from "../dialogs";

type TargetType = "devices" | "all" | "client" | "site" | "group";

// BulkActions führt Skripte oder Update-Scans auf mehreren Geräten (Ziel) aus. Mit
// initialDevices startet es mit diesen Geräten (z. B. der Auswahl aus der Geräteliste),
// initialPackage mit „Software installieren“ und diesem Paket (z. B. aus „Als Paket“).
export function BulkActions({ initialDevices, initialPackage, initialUninstall }: { initialDevices?: string[]; initialPackage?: string; initialUninstall?: string } = {}) {
  const { t } = useI18n();
  const { data: tree } = useQuery({ queryKey: ["clients"], queryFn: () => api.get<ClientTree>("/clients") });
  const { data: groups } = useQuery({ queryKey: ["groups"], queryFn: () => api.get<Group[]>("/groups") });
  const { data: scripts } = useQuery({ queryKey: ["scripts"], queryFn: () => api.get<Script[]>("/scripts") });
  const { data: packages } = useQuery({ queryKey: ["software-packages"], queryFn: () => api.get<DeployPackage[]>("/software-packages") });

  const [tType, setTType] = useState<TargetType>(initialDevices?.length || initialPackage || initialUninstall ? "devices" : "client");
  const [picked, setPicked] = useState<Set<string>>(() => new Set(initialDevices ?? []));
  const [devSearch, setDevSearch] = useState("");
  const { data: devices } = useQuery({
    queryKey: ["devices", "bulk-picker"], enabled: tType === "devices",
    queryFn: () => api.get<Device[]>("/devices"),
  });
  const managed = (devices ?? []).filter((d) => d.status !== "unmanaged" && d.managed !== false)
    .sort((a, b) => a.hostname.localeCompare(b.hostname));
  const q = devSearch.trim().toLowerCase();
  const shown = q ? managed.filter((d) => [d.hostname, d.client_name, d.site_name, d.os, d.os_version]
    .some((v) => (v ?? "").toLowerCase().includes(q))) : managed;
  const toggle = (id: string) => setPicked((p) => { const n = new Set(p); if (n.has(id)) n.delete(id); else n.add(id); return n; });
  const [target, setTarget] = useState("");
  const [action, setAction] = useState<"script" | "scan" | "install" | "package" | "uninstall" | "winget" | "agent">(initialPackage ? "package" : initialUninstall ? "uninstall" : "script");
  const [swName, setSwName] = useState(initialUninstall ?? "");
  const [installMode, setInstallMode] = useState<"all" | "approved" | "security">("all");
  const [aptMode, setAptMode] = useState<"full" | "safe">("full");
  const [phased, setPhased] = useState(false);
  const [scriptId, setScriptId] = useState("");
  const [packageId, setPackageId] = useState(initialPackage ?? "");
  const [installChoco, setInstallChoco] = useState(false);
  const [packageMode, setPackageMode] = useState<"install" | "update">("install");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const targets =
    tType === "client" ? (tree?.clients ?? []).map((c) => ({ id: c.id, name: c.name }))
    : tType === "site" ? (tree?.clients ?? []).flatMap((c) => (c.sites ?? []).map((s) => ({ id: s.id, name: `${c.name} › ${s.name}` })))
    : tType === "group" ? (groups ?? []).map((g) => ({ id: g.id, name: g.name }))
    : [];

  const run = useMutation({
    mutationFn: () => {
      const body = {
        target_type: tType, target_id: tType === "all" || tType === "devices" ? "" : target,
        device_ids: tType === "devices" ? [...picked] : undefined, script_id: scriptId, package_id: packageId, package_mode: packageMode, install_choco: installChoco,
        software_name: swName.trim(),
        approved: installMode === "approved", security_only: installMode === "security", apt_mode: aptMode, phased,
      };
      const url = action === "script" ? "/bulk/run-script"
        : action === "install" ? "/bulk/install-updates"
        : action === "package" ? "/bulk/install-package"
        : action === "uninstall" ? "/bulk/uninstall-software"
        : action === "winget" ? "/bulk/install-winget"
        : action === "agent" ? "/bulk/update-agent"
        : "/bulk/scan-updates";
      return api.post<{ queued: number }>(url, body);
    },
    onSuccess: (d) => setMsg({ ok: true, text: t("Auf {n} Gerät(en) eingereiht. Ergebnisse erscheinen je Gerät unter „Ausführen“ bzw. „Patches“.", { n: d.queued }) }),
    onError: (e) => setMsg({ ok: false, text: e instanceof ApiError ? e.message : t("Fehler") }),
  });

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setMsg(null);
    if (tType === "devices" && picked.size === 0) { setMsg({ ok: false, text: t("Bitte mindestens ein Gerät wählen.") }); return; }
    if (tType !== "all" && tType !== "devices" && !target) { setMsg({ ok: false, text: t("Bitte ein Ziel wählen.") }); return; }
    if (action === "script" && !scriptId) { setMsg({ ok: false, text: t("Bitte ein Skript wählen.") }); return; }
    if (action === "package" && !packageId) { setMsg({ ok: false, text: t("Bitte ein Paket wählen.") }); return; }
    if (action === "uninstall" && !swName.trim()) { setMsg({ ok: false, text: t("Bitte den Programmnamen angeben.") }); return; }
    if (action === "uninstall" && !await ask(t("„{name}“ auf allen Geräten des Ziels still deinstallieren? Das lässt sich nicht rückgängig machen.", { name: swName.trim() }), { danger: true })) return;
    if (action === "install" && !await ask(t("Updates auf allen Geräten des Ziels installieren? Das kann Neustarts auslösen."))) return;
    run.mutate();
  };

  return (
    <div className="page">
      <header className="page-head"><h1>{t("Sammelaktion")}</h1></header>
      <section className="card">
        <p className="muted small">{t("Führt eine Aktion auf den gewählten Geräten bzw. allen Geräten des Ziels aus. Offline-Geräte holen den Befehl beim nächsten Checkin ab.")}</p>
        <form className="form-col" onSubmit={submit} style={{ maxWidth: 620 }}>
          <label className="field">
            <span>{t("Ziel")}</span>
            <div className="inline-form">
              <select value={tType} onChange={(e) => { setTType(e.target.value as TargetType); setTarget(""); }}>
                <option value="devices">{t("Einzelne Geräte")}</option>
                <option value="client">{t("Client")}</option>
                <option value="site">{t("Standort")}</option>
                <option value="group">{t("Tag/Gruppe")}</option>
                <option value="all">{t("Alle Geräte")}</option>
              </select>
              {tType !== "all" && tType !== "devices" && (
                <select value={target} onChange={(e) => setTarget(e.target.value)} style={{ flex: 1 }}>
                  <option value="">{t("— wählen —")}</option>
                  {targets.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
                </select>
              )}
            </div>
          </label>
          {tType === "devices" && (
            <div className="field">
              <div className="inline-form">
                <input className="search" placeholder={t("Gerät suchen (Name, Kunde, Standort, OS)")} value={devSearch} onChange={(e) => setDevSearch(e.target.value)} style={{ flex: 1 }} />
                <span className="muted small" style={{ whiteSpace: "nowrap" }}>{t("{n} ausgewählt", { n: picked.size })}</span>
                {picked.size > 0 && <button type="button" className="btn ghost sm" onClick={() => setPicked(new Set())}>{t("Leeren")}</button>}
              </div>
              <div className="bulk-picker">
                {!devices && <span className="muted small">{t("Lädt …")}</span>}
                {devices && shown.length === 0 && <span className="muted small">{t("Keine Treffer")}</span>}
                {shown.slice(0, 300).map((d) => (
                  <label key={d.id} className="bulk-picker-row">
                    <input type="checkbox" checked={picked.has(d.id)} onChange={() => toggle(d.id)} />
                    <span className={`bulk-dot ${d.status === "online" ? "on" : ""}`} title={d.status} />
                    <span className="link-strong">{d.hostname}</span>
                    <span className="muted small">{[d.client_name, d.site_name].filter(Boolean).join(" › ")}</span>
                    <span className="muted small" style={{ marginLeft: "auto" }}>{d.os}</span>
                  </label>
                ))}
              </div>
            </div>
          )}
          <label className="field">
            <span>{t("Aktion")}</span>
            <select value={action} onChange={(e) => setAction(e.target.value as "script" | "scan" | "install" | "package" | "uninstall" | "winget" | "agent")}>
              <option value="script">{t("Skript ausführen")}</option>
              <option value="scan">{t("Updates prüfen")}</option>
              <option value="install">{t("Updates durchführen")}</option>
              <option value="package">{t("Software installieren / aktualisieren")}</option>
              <option value="uninstall">{t("Software deinstallieren")}</option>
              <option value="winget">{t("winget installieren (Windows)")}</option>
              <option value="agent">{t("Agent aktualisieren")}</option>
            </select>
          </label>
          {action === "agent" && (
            <p className="muted small">{t("Aktualisiert den Roster-Agent sofort auf die Version dieses Servers – auch wenn das automatische Update abgeschaltet ist. Aktuelle Agents melden „bereits aktuell“; schlägt es fehl, steht der Grund je Gerät unter „Ausführen“ und am Gerät. Agents vor 0.41.0 kennen den Befehl noch nicht.")}</p>
          )}
          {action === "winget" && (
            <p className="muted small">{t("Installiert winget (App Installer) über das PowerShell-Modul Microsoft.WinGet.Client – für Windows Server 2019/2022 und Windows 10 ab 1809, die es nicht mitbringen. Geräte mit winget und Nicht-Windows-Geräte bleiben unverändert. Das Ergebnis steht je Gerät unter „Ausführen“.")}</p>
          )}
          {action === "uninstall" && (
            <label className="field">
              <span>{t("Programmname")}</span>
              <input value={swName} onChange={(e) => setSwName(e.target.value)} placeholder={t("exakt wie in der Softwareliste, z. B. „7-Zip 19.00 (x64)“")} />
              <span className="muted small">{t("Entfernt das Programm still – unter Windows per msiexec bzw. dem hinterlegten stillen Deinstallationsbefehl, sonst über winget; unter Linux per Paketmanager (apt/dnf/pacman/apk, ohne Purge). Der Name muss exakt dem Eintrag in der Softwareliste entsprechen; Geräte ohne das Programm melden „nicht installiert“. Das Ergebnis steht je Gerät unter „Ausführen“.")}</span>
            </label>
          )}
          {action === "script" && (
            <label className="field">
              <span>{t("Skript")}</span>
              <select value={scriptId} onChange={(e) => setScriptId(e.target.value)}>
                <option value="">{t("— Skript wählen —")}</option>
                {(scripts ?? []).filter((s) => !s.check_only).map((s) => <option key={s.id} value={s.id}>{s.name} ({s.shell})</option>)}
              </select>
            </label>
          )}
          {action === "install" && (
            <label className="field">
              <span>{t("Umfang")}</span>
              <div className="inline-form">
                <select value={installMode} onChange={(e) => setInstallMode(e.target.value as "all" | "approved" | "security")}>
                  <option value="all">{t("Alle ausstehenden Updates")}</option>
                  <option value="approved">{t("Nur genehmigte Updates")}</option>
                  <option value="security">{t("Nur Sicherheits-Updates")}</option>
                </select>
                <select value={aptMode} onChange={(e) => setAptMode(e.target.value as "full" | "safe")} title={t("apt-Strategie (nur Debian/Ubuntu)")}>
                  <option value="full">{t("Voll-Upgrade (dist-upgrade)")}</option>
                  <option value="safe">{t("Sicheres Upgrade (upgrade)")}</option>
                </select>
                <label className="chip" title={t("Ubuntu Phased Updates werden bis zur Ausrollquote zurückgestellt. Mit dieser Option installiert apt sie sofort (APT::Get::Always-Include-Phased-Updates).")}><input type="checkbox" checked={phased} onChange={(e) => setPhased(e.target.checked)} /> ⏳ {t("Phased Updates sofort installieren")}</label>
              </div>
              <span className="muted small">{t("Geräte ohne passende Updates werden übersprungen.")}</span>
            </label>
          )}
          {action === "package" && (
            <label className="field">
              <span>{t("Paket")}</span>
              <select value={packageId} onChange={(e) => setPackageId(e.target.value)}>
                <option value="">{t("— Paket wählen —")}</option>
                {(packages ?? []).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
              </select>
              {(packages ?? []).length === 0 && <span className="muted small">{t("Erst unter Einstellungen → Software-Pakete anlegen.")}</span>}
              <div className="chip-row" style={{ marginTop: 6 }}>
                <label className={`chip${packageMode === "install" ? " chip-on" : ""}`}><input type="radio" name="pkgmode" checked={packageMode === "install"} onChange={() => setPackageMode("install")} /> {t("Installieren")}</label>
                <label className={`chip${packageMode === "update" ? " chip-on" : ""}`}><input type="radio" name="pkgmode" checked={packageMode === "update"} onChange={() => setPackageMode("update")} /> {t("Aktualisieren")}</label>
              </div>
              <span className="muted small">{packageMode === "install"
                ? t("Nur Geräte ohne das Paket bekommen es; vorhandene Installationen bleiben unverändert.")
                : t("Aktualisiert vorhandene Installationen. Vorsicht bei Treiberpaketen (z. B. virtio-win): Das Installationsprogramm kann den Netzwerktreiber entfernen, bevor der neue läuft – erst an einem Gerät testen.")}</span>
              {(packages ?? []).find((p) => p.id === packageId)?.choco && (
                <>
                  <label className="chip" style={{ marginTop: 6, alignSelf: "flex-start" }}><input type="checkbox" checked={installChoco} onChange={(e) => setInstallChoco(e.target.checked)} /> {t("Chocolatey bei Bedarf installieren")}</label>
                  <span className="muted small">{t("Fehlt Chocolatey auf einem Windows-Gerät und kann winget das Paket nicht übernehmen, installiert der Agent zuerst den Chocolatey-Client (offizielles Skript von chocolatey.org, als SYSTEM).")}</span>
                </>
              )}
            </label>
          )}
          {msg && <p className={msg.ok ? "form-ok" : "form-err"}>{msg.text}</p>}
          <div>
            <button className="btn primary" type="submit" disabled={run.isPending}>
              {run.isPending ? t("Reiht ein…") : t("Ausführen")}
            </button>
          </div>
        </form>
      </section>
    </div>
  );
}
