import { useEffect, useRef, useState } from "react";
import { useI18n } from "../i18n";
import { api } from "../api";
import type { ReauthStatus } from "../types";
import { Terminal as XTerm } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";

// DeviceTerminal öffnet ein interaktives Live-Terminal zum Agent über eine WebSocket.
// Rohe Terminal-I/O läuft als Binär-Frames, Steuerung (resize/exit) als Text-Frames.
// fill = das Terminal füllt die verfügbare Höhe (Popout-Fenster); autoStart =
// sofort verbinden (ohne Klick auf „Verbinden"), für das Popout-Fenster.
export function DeviceTerminal({ id, os, fill, autoStart, initialShell, initialRunas }: {
  id: string; os: string; fill?: boolean; autoStart?: boolean;
  initialShell?: string; initialRunas?: "system" | "user";
}) {
  const { t } = useI18n();
  const isWindows = /win/i.test(os);
  const [shell, setShell] = useState(initialShell || (isWindows ? "cmd" : "shell"));
  const [runas, setRunas] = useState<"system" | "user">(initialRunas || "system");
  const [status, setStatus] = useState<string>("");
  const [session, setSession] = useState(0); // hochzählen = (neu) verbinden
  // Erneute Bestätigung vor dem Terminal (Einstellung „Terminal-Zugriff“): vor dem
  // Verbinden prüfen und ggf. Code/Passwort abfragen.
  const [reauth, setReauth] = useState<ReauthStatus | null>(null);
  const connect = async () => {
    const st = await api.get<ReauthStatus>("/auth/reauth").catch(() => null);
    if (st?.required) { setReauth(st); return; }
    setSession((n) => n + 1);
  };
  useEffect(() => { if (autoStart) connect(); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const hostRef = useRef<HTMLDivElement>(null);
  const wsRef = useRef<WebSocket | null>(null);
  // Sondertasten-Leiste für Touch-Geräte (dort fehlen Esc/Tab/Strg/Pfeile auf der Bildschirmtastatur).
  const [ctrl, setCtrl] = useState(false);
  const ctrlRef = useRef(false);
  ctrlRef.current = ctrl;
  const termRef = useRef<XTerm | null>(null);
  const sendKey = (seq: string) => {
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(seq));
    termRef.current?.focus();
  };

  // Popout: aktuelles Terminal in eigenem Fenster öffnen (gleiche Origin →
  // Cookie-Auth + WebSocket funktionieren). shell/runas werden mitgegeben.
  const popout = () => {
    const q = new URLSearchParams({ os, shell, runas });
    window.open(`/devices/${id}/terminal?${q.toString()}`, `term-${id}`,
      "width=900,height=560,menubar=no,toolbar=no,location=no,status=no");
  };

  useEffect(() => {
    if (session === 0 || !hostRef.current) return;
    const term = new XTerm({
      fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace",
      fontSize: 13,
      cursorBlink: true,
      theme: { background: "#0b0e14", foreground: "#d7dce5" },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(hostRef.current);
    termRef.current = term;

    const proto = location.protocol === "https:" ? "wss" : "ws";
    const url = `${proto}://${location.host}/api/v1/devices/${id}/terminal?shell=${encodeURIComponent(shell)}&runas=${runas}`;
    const ws = new WebSocket(url);
    wsRef.current = ws;
    ws.binaryType = "arraybuffer";
    setStatus(t("verbinde…"));

    const sendResize = () => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }));
      }
    };
    // Neu vermessen + Server informieren. Mehrfach nötig, weil die korrekte
    // Zellenhöhe erst nach dem Laden der Monospace-Schrift feststeht – sonst wird
    // die letzte Zeile abgeschnitten.
    const refit = () => { try { fit.fit(); } catch { /* leeres Layout */ } sendResize(); };
    requestAnimationFrame(refit);
    if (document.fonts?.ready) document.fonts.ready.then(refit);
    ws.onopen = () => { setStatus(t("verbunden")); refit(); term.focus(); };
    ws.onmessage = (ev) => {
      if (typeof ev.data === "string") {
        try {
          const m = JSON.parse(ev.data);
          if (m.type === "exit" && m.reason === "reauth_required") {
            term.write(`\r\n\x1b[90m[${t("Bestätigung nötig")}]\x1b[0m\r\n`);
            setStatus(t("beendet ({code})", { code: t("Bestätigung nötig") }));
            api.get<ReauthStatus>("/auth/reauth").then(setReauth).catch(() => {});
          } else if (m.type === "exit" && m.reason === "agent_locked") {
            term.write(`\r\n\x1b[33m[${t("Terminal ist auf diesem Gerät lokal gesperrt (agent.yaml)")}]\x1b[0m\r\n`);
            setStatus(t("lokal gesperrt"));
          } else if (m.type === "exit") {
            term.write(`\r\n\x1b[90m[Sitzung beendet – Exit-Code ${m.code}]\x1b[0m\r\n`);
            setStatus(t("beendet ({code})", { code: m.code }));
          }
        } catch { /* ignorieren */ }
      } else {
        term.write(new Uint8Array(ev.data));
      }
    };
    ws.onclose = () => setStatus((s) => (s.startsWith(t("beendet")) ? s : t("getrennt")));
    ws.onerror = () => setStatus(t("Verbindungsfehler"));

    const dataSub = term.onData((d) => {
      // Aktives „Strg" der Leiste wandelt das nächste Zeichen (a–z) in seinen Steuercode um.
      if (ctrlRef.current && d.length === 1 && /[a-z@\[\\\]^_]/i.test(d)) {
        d = String.fromCharCode(d.toUpperCase().charCodeAt(0) & 0x1f);
        setCtrl(false);
      }
      if (ws.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(d));
    });
    const ro = new ResizeObserver(refit);
    ro.observe(hostRef.current);

    return () => {
      ro.disconnect();
      dataSub.dispose();
      ws.close();
      term.dispose();
      if (wsRef.current === ws) wsRef.current = null;
      if (termRef.current === term) termRef.current = null;
    };
    // shell/runas werden beim Verbinden gelesen; ein Wechsel erfordert „Neu verbinden".
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session, id]);

  const connected = status === t("verbunden") || status === t("verbinde…");
  const disconnect = () => wsRef.current?.close();

  return (
    <section className={fill ? "term-fill" : "card"}>
      <div className="inline-form" style={{ marginBottom: 10 }}>
        <select value={shell} onChange={(e) => setShell(e.target.value)} disabled={connected}>
          {isWindows
            ? <>
              <option value="cmd">{t("CMD")}</option>
              <option value="powershell">{t("PowerShell")}</option>
            </>
            : <option value="shell">{t("Shell")}</option>}
        </select>
        <select value={runas} onChange={(e) => setRunas(e.target.value as "system" | "user")} disabled={connected}>
          <option value="system">{isWindows ? t("als SYSTEM (Dienst)") : t("als root (Dienst)")}</option>
          <option value="user">{t("als angemeldeter Benutzer")}</option>
        </select>
        {connected ? (
          <button className="btn" onClick={disconnect}>{t("Trennen")}</button>
        ) : (
          <button className="btn primary" onClick={connect}>
            {status ? t("Neu verbinden") : t("Verbinden")}
          </button>
        )}
        {!fill && (
          <button className="btn ghost term-popout-btn" onClick={popout} title={t("In eigenem Fenster öffnen")}>Popout ⇗</button>
        )}
        {status && <span className="muted small">{t("Status")}: {status}</span>}
      </div>
      <div
        ref={hostRef}
        className={fill ? "term-host term-host-fill" : "term-host term-host-inline"}
        style={{ background: "#0b0e14", borderRadius: 6, paddingLeft: 6, overflow: "hidden" }}
      />
      {connected && (
        <div className="term-keys" role="toolbar" aria-label={t("Sondertasten")}>
          <button type="button" onClick={() => sendKey("\x1b")}>Esc</button>
          <button type="button" onClick={() => sendKey("\t")}>Tab</button>
          <button type="button" className={ctrl ? "on" : ""} aria-pressed={ctrl} onClick={() => { setCtrl((c) => !c); termRef.current?.focus(); }}>Strg</button>
          <button type="button" onClick={() => sendKey("\x03")}>Strg+C</button>
          <button type="button" aria-label={t("Pfeil hoch")} onClick={() => sendKey("\x1b[A")}>↑</button>
          <button type="button" aria-label={t("Pfeil runter")} onClick={() => sendKey("\x1b[B")}>↓</button>
          <button type="button" aria-label={t("Pfeil links")} onClick={() => sendKey("\x1b[D")}>←</button>
          <button type="button" aria-label={t("Pfeil rechts")} onClick={() => sendKey("\x1b[C")}>→</button>
        </div>
      )}
      {!fill && (
        <p className="muted small" style={{ marginTop: 8 }}>
          {t("Läuft mit den Rechten des Agent-Dienstes bzw. des gewählten Benutzers – wie eine lokale Konsole.")}
        </p>
      )}
      {reauth && <ReauthDialog status={reauth} onClose={() => setReauth(null)} onDone={() => { setReauth(null); setSession((n) => n + 1); }} />}
    </section>
  );
}

// ReauthDialog fragt vor dem Terminal den 2FA-Code bzw. das Passwort erneut ab.
function ReauthDialog({ status, onClose, onDone }: { status: ReauthStatus; onClose: () => void; onDone: () => void }) {
  const { t } = useI18n();
  const [value, setValue] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const totp = status.method === "totp";
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true); setErr("");
    try {
      await api.post("/auth/reauth", totp ? { code: value } : { password: value });
      onDone();
    } catch (ex) {
      setErr((ex as Error).message); setValue("");
    } finally { setBusy(false); }
  };
  return (
    <div className="dialog-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}
      onKeyDown={(e) => { if (e.key === "Escape") onClose(); }}>
      <form className="dialog-box" role="dialog" aria-modal="true" onSubmit={submit}>
        <p className="dialog-msg"><strong>{t("Terminal: Bestätigung nötig")}</strong></p>
        {status.method === "" ? (
          <p className="muted small">{t("Für die Bestätigung ist Zwei-Faktor-Anmeldung nötig – bitte unter „Mein Konto“ einrichten.")}</p>
        ) : (
          <>
            <p className="muted small">{totp ? t("Bitte den aktuellen Code aus der Authenticator-App (oder einen Backup-Code) eingeben.") : t("Bitte das eigene Passwort erneut eingeben.")}</p>
            <input autoFocus type={totp ? "text" : "password"} inputMode={totp ? "numeric" : undefined} autoComplete={totp ? "one-time-code" : "current-password"}
              value={value} onChange={(e) => setValue(e.target.value)} placeholder={totp ? "123456" : t("Passwort")} style={{ width: "100%" }} />
          </>
        )}
        {err && <p className="form-error" style={{ marginTop: 8 }}>{err}</p>}
        <div className="dialog-actions">
          <button type="button" className="btn ghost" onClick={onClose}>{t("Abbrechen")}</button>
          {status.method !== "" && <button type="submit" className="btn primary" disabled={!value || busy}>{t("Bestätigen")}</button>}
        </div>
      </form>
    </div>
  );
}
