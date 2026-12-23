import { useEffect, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../api";
import { useI18n } from "../i18n";
import { pollCmd } from "../pollCmd";
import type { DeployPackage, Device } from "../types";
import { BulkActions } from "./BulkActions";

// „Als Paket übernehmen“: legt aus einem Eintrag der Softwareliste ein verteilbares Paket an.
// Windows: der Agent sucht die winget-/Chocolatey-Kennung; sonst ist der Name schon die
// Kennung des Paketmanagers der Distribution.

interface Candidate { manager: "winget" | "choco"; id: string; name: string; version?: string }

type Mgr = "winget" | "choco" | "apt" | "dnf" | "brew" | "pacman" | "apk";
const MGRS: Mgr[] = ["winget", "choco", "apt", "dnf", "pacman", "apk", "brew"];

// linuxManager ordnet ein Betriebssystem seinem Paketmanager zu ("" = unbekannt).
function linuxManager(os: string): Mgr | "" {
  const s = os.toLowerCase();
  if (/debian|ubuntu|mint|raspbian|proxmox/.test(s)) return "apt";
  if (/rocky|alma|centos|fedora|red ?hat|rhel|oracle/.test(s)) return "dnf";
  if (/arch|manjaro|cachyos|endeavour/.test(s)) return "pacman";
  if (/alpine/.test(s)) return "apk";
  if (/darwin|macos/.test(s)) return "brew";
  return "";
}

export function PackageFromSoftware({ device, software, onClose }: { device: Device; software: { name: string; version?: string }; onClose: () => void }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const isWindows = device.os?.toLowerCase().includes("windows");
  const [form, setForm] = useState<DeployPackage>(() => {
    const p: DeployPackage = { id: "", name: software.name, winget: "", choco: "", apt: "", dnf: "", brew: "", pacman: "", apk: "" };
    const m = linuxManager(device.os ?? "");
    if (!isWindows && m) p[m] = software.name;
    return p;
  });
  const [candidates, setCandidates] = useState<Candidate[] | null>(null);
  const [searching, setSearching] = useState(false);
  const [searchErr, setSearchErr] = useState("");
  const [mgrs, setMgrs] = useState<{ winget: boolean; choco: boolean } | null>(null); // null = ältere Agent-Version

  const [wingetBusy, setWingetBusy] = useState(false);
  const [wingetQueued, setWingetQueued] = useState(false);
  const installWinget = async () => {
    setWingetBusy(true);
    try {
      await api.post(`/devices/${device.id}/install-winget`);
      setWingetQueued(true);
    } catch (e) {
      setSearchErr(e instanceof Error ? e.message : String(e));
    } finally {
      setWingetBusy(false);
    }
  };

  const search = async () => {
    setSearching(true); setSearchErr("");
    try {
      const { command_id } = await api.post<{ command_id: string }>(`/devices/${device.id}/package-lookup`, { name: software.name });
      const cmd = await pollCmd(command_id, 260);
      if (cmd.status !== "done") throw new Error(cmd.output || t("Keine Rückmeldung vom Agent."));
      let list: Candidate[] = [];
      try {
        const parsed = JSON.parse(cmd.output || "[]");
        if (Array.isArray(parsed)) { list = parsed; setMgrs(null); } // Agent bis 0.36.1
        else { list = parsed?.candidates ?? []; setMgrs({ winget: !!parsed?.winget, choco: !!parsed?.choco }); }
      } catch { throw new Error(t("Agent kennt die Suche noch nicht – erst auf die aktuelle Version aktualisieren.")); }
      setCandidates(list);
      const w = list.find((c) => c.manager === "winget");
      const c = list.find((c) => c.manager === "choco");
      setForm((f) => ({ ...f, winget: f.winget || w?.id || "", choco: f.choco || c?.id || "" }));
    } catch (e) {
      setSearchErr(e instanceof Error ? e.message : String(e));
    } finally {
      setSearching(false);
    }
  };
  useEffect(() => { if (isWindows) void search(); }, []); // eslint-disable-line react-hooks/exhaustive-deps

  // installAfter: nach dem Anlegen gleich die Sammelaktion mit diesem Paket öffnen.
  const [installAfter, setInstallAfter] = useState(false);
  const save = useMutation({
    mutationFn: (_install: boolean) => api.post<DeployPackage>("/software-packages", form),
    onSuccess: (_p, install) => { setInstallAfter(install); qc.invalidateQueries({ queryKey: ["software-packages"] }); },
  });
  const hasID = MGRS.some((m) => form[m].trim() !== "");

  return (
    <div className="modal-overlay" onClick={onClose}>
      <div className="modal" style={{ width: save.isSuccess && installAfter ? "min(860px, 100%)" : "min(620px, 100%)", maxHeight: "90vh", overflowY: "auto" }} onClick={(e) => e.stopPropagation()}>
        <header className="modal-head">
          <h2>{t("Als Paket übernehmen")}</h2>
          <button className="modal-close" onClick={onClose} aria-label={t("Schließen")}>×</button>
        </header>
        {save.isSuccess && installAfter ? (
          <>
            <p className="form-ok">{t("Paket „{name}“ angelegt. Wähle die Geräte, auf denen es installiert werden soll.", { name: form.name })}</p>
            <BulkActions initialPackage={save.data.id} />
          </>
        ) : save.isSuccess ? (
          <>
            <p className="form-ok">{t("Paket „{name}“ angelegt. Verteilen über Sammelaktion → Software installieren / aktualisieren.", { name: form.name })}</p>
            <div style={{ display: "flex", justifyContent: "flex-end", marginTop: 16 }}><button className="btn primary" onClick={onClose}>{t("Schließen")}</button></div>
          </>
        ) : (<>
          <p className="muted small">{isWindows
            ? t("Der Agent sucht die winget- bzw. Chocolatey-Kennung zu diesem Programm. Prüfe den Treffer – er wird beim Verteilen exakt so installiert.")
            : t("Unter Linux/macOS ist der Name in der Softwareliste schon die Paketkennung.")}</p>
          {isWindows && (
            <div style={{ margin: "8px 0" }}>
              {searching && <p className="muted small">{t("Suche auf dem Gerät läuft …")}</p>}
              {searchErr && <p className="error small">{searchErr} <button className="btn ghost sm" onClick={() => void search()}>{t("Erneut suchen")}</button></p>}
              {mgrs && !mgrs.winget && !searching && (
                <p className="form-warn small">
                  {mgrs.choco
                    ? t("winget ist auf diesem Gerät nicht installiert – es wurde nur bei Chocolatey gesucht.")
                    : t("Weder winget noch Chocolatey ist auf diesem Gerät installiert.")}{" "}
                  {t("Windows Server bringt winget nicht mit.")}{" "}
                  {wingetQueued
                    ? <span>{t("winget-Installation eingereiht – danach erneut suchen. Ergebnis unter „Ausführen“.")}</span>
                    : <button type="button" className="btn ghost sm" disabled={wingetBusy} onClick={() => void installWinget()}>⬇ {t("winget jetzt installieren")}</button>}
                </p>
              )}
              {candidates && candidates.length === 0 && !searching && <p className="muted small">{t("Keine Kennung gefunden – trage sie selbst ein (z. B. aus winget search).")}</p>}
              {candidates && candidates.length > 0 && (
                <table className="table">
                  <thead><tr><th></th><th>{t("Quelle")}</th><th>{t("Kennung")}</th><th>{t("Name")}</th><th>{t("Version")}</th></tr></thead>
                  <tbody>
                    {candidates.map((c) => (
                      <tr key={c.manager + c.id}>
                        <td><input type="radio" name={`cand-${c.manager}`} checked={form[c.manager] === c.id} onChange={() => setForm({ ...form, [c.manager]: c.id })} /></td>
                        <td className="muted">{c.manager}</td>
                        <td className="mono small">{c.id}</td>
                        <td>{c.name}</td>
                        <td className="muted mono small">{c.version || "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          )}
          <div className="form-grid">
            <label>{t("Name")}<input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
            {MGRS.map((m) => (
              <label key={m}>{m}<input className="mono" value={form[m]} onChange={(e) => setForm({ ...form, [m]: e.target.value.trim() })} /></label>
            ))}
          </div>
          {save.isError && <p className="error small">{save.error instanceof ApiError ? save.error.message : t("Fehler")}</p>}
          <div style={{ display: "flex", justifyContent: "flex-end", gap: 10, marginTop: 16 }}>
            <button className="btn ghost" onClick={onClose}>{t("Abbrechen")}</button>
            <button className="btn" disabled={!form.name.trim() || !hasID || save.isPending} onClick={() => save.mutate(false)}>{t("Paket anlegen")}</button>
            <button className="btn primary" disabled={!form.name.trim() || !hasID || save.isPending} onClick={() => save.mutate(true)}>{t("Anlegen und installieren …")}</button>
          </div>
        </>)}
      </div>
    </div>
  );
}
