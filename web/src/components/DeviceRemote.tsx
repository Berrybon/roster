import { useEffect, useRef, useState } from "react";
import RFB from "@novnc/novnc";
import { useI18n } from "../i18n";
import { api } from "../api";
import { useAuth } from "../auth";

import { pollCmd } from "../pollCmd";
import { LegacyError, MAX_TRANSFER, pollTransfer, uploadDirect, uploadFile } from "../transfer";

// DeviceRemote öffnet eine Web-Fernsteuerung (Remote Desktop) über noVNC. Der Server
// startet on-demand einen VNC-Server am Gerät und tunnelt die RFB-Bytes über eine
// WebSocket – gleiche Origin, daher Cookie-Auth. fill = füllt das Popout-Fenster;
// autoStart = sofort verbinden (Popout).
export interface MonitorInfo { w: number; h: number; primary?: boolean }

// parseMonitorName liest Monitorliste und Auswahl aus dem Desktopnamen
// („Roster {"monitors":[…],"current":1}“). null bei älteren Agents.
export function parseMonitorName(name?: string): { monitors: MonitorInfo[]; current: number } | null {
  if (!name) return null;
  const i = name.indexOf("{");
  if (i < 0) return null;
  try {
    const v = JSON.parse(name.slice(i));
    if (!Array.isArray(v.monitors)) return null;
    return { monitors: v.monitors, current: Number(v.current) || 0 };
  } catch { return null; }
}

// monitorOptions: echte Monitore (falls bekannt), sonst die bisherige feste Auswahl.
// „Alle Monitore“ nur, wenn die Größen bekannt sind (Wayland kann nicht zusammensetzen).
function monitorOptions(list: MonitorInfo[] | null, t: (s: string, v?: Record<string, string | number>) => string) {
  if (!list || list.length === 0) {
    return [
      <option key={1} value={1}>{t("Primär")}</option>,
      <option key={0} value={0}>{t("Alle Monitore")}</option>,
      <option key={2} value={2}>{t("Monitor 2")}</option>,
      <option key={3} value={3}>{t("Monitor 3")}</option>,
    ];
  }
  const opts = list.map((m, i) => (
    <option key={i + 1} value={i + 1}>
      {t("Monitor {n}", { n: i + 1 })}{m.primary ? ` (${t("Primär")})` : ""}{m.w > 0 ? ` – ${m.w}×${m.h}` : ""}
    </option>
  ));
  if (list.length > 1 && list.every((m) => m.w > 0)) {
    opts.push(<option key={0} value={0}>{t("Alle Monitore")}</option>);
  }
  return opts;
}

// sendMonitor schickt den Roster-Steuerbefehl „Monitor wechseln“ (250/6/n) über die
// noVNC-Verbindung. false, wenn das nicht geht (dann neu verbinden).
function sendMonitor(rfb: any, n: number): boolean {
  const sock = rfb?._sock;
  if (!sock?.sQpush8 || !sock?.flush) return false;
  try {
    sock.sQpush8(250); sock.sQpush8(6); sock.sQpush8(n); sock.flush();
    return true;
  } catch { return false; }
}

export function DeviceRemote({ id, os, fill, autoStart, initialMonitor }: {
  id: string; os: string; fill?: boolean; autoStart?: boolean; initialMonitor?: number;
}) {
  const { t } = useI18n();
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";
  const [status, setStatus] = useState("");
  const [connected, setConnected] = useState(false);
  const [monitor, setMonitor] = useState(initialMonitor ?? 1); // 1=primär, 0=alle, N=Monitor N
  const [session, setSession] = useState(autoStart ? 1 : 0); // hochzählen = (neu) verbinden
  // Echte Monitorliste vom Agent (ab 0.46.0, über den RFB-Desktopnamen); je Gerät gemerkt,
  // damit schon der Starter die passenden Einträge zeigt.
  const monKey = `roster-monitors-${id}`;
  const [monList, setMonList] = useState<MonitorInfo[] | null>(() => {
    try { const v = localStorage.getItem(monKey); return v ? JSON.parse(v) : null; } catch { return null; }
  });
  const [liveSwitch, setLiveSwitch] = useState(false); // Agent kann während der Sitzung wechseln
  const hostRef = useRef<HTMLDivElement>(null);
  const fillRef = useRef<HTMLDivElement>(null);
  const rfbRef = useRef<any>(null);
  const [fullscreen, setFullscreen] = useState(false);
  // Keyboard Lock (Chromium, HTTPS, nur Vollbild) fängt sonst vom Browser/OS
  // abgefangene Systemtasten ab (Win, Alt+Tab, Esc, F-Tasten, Ctrl+W …).
  const kbLockSupported = typeof navigator !== "undefined" && !!(navigator as any).keyboard?.lock;

  // Vollbild + Keyboard-Lock umschalten. Im Vollbild erreichen dann fast alle
  // Tastenkombinationen das entfernte Gerät statt den Browser.
  const toggleFullscreen = async () => {
    try {
      if (!document.fullscreenElement) {
        await fillRef.current?.requestFullscreen();
      } else {
        await document.exitFullscreen();
      }
    } catch { /* ignore */ }
  };
  useEffect(() => {
    const onFsChange = () => {
      const active = !!document.fullscreenElement;
      setFullscreen(active);
      const kb = (navigator as any).keyboard;
      if (active) {
        kb?.lock?.().catch(() => {});
        rfbRef.current?.focus?.();
      } else {
        kb?.unlock?.();
      }
    };
    document.addEventListener("fullscreenchange", onFsChange);
    return () => document.removeEventListener("fullscreenchange", onFsChange);
  }, []);

  // Einzelne Taste bzw. Kombination an das Gerät senden (RFB-Keysyms).
  const KEY = { win: [0xffeb, "MetaLeft"], alt: [0xffe9, "AltLeft"], tab: [0xff09, "Tab"], esc: [0xff1b, "Escape"] } as const;
  const tapKey = (k: readonly [number, string]) => rfbRef.current?.sendKey(k[0], k[1]);
  const sendAltTab = () => {
    const r = rfbRef.current;
    if (!r) return;
    r.sendKey(KEY.alt[0], KEY.alt[1], true);
    r.sendKey(KEY.tab[0], KEY.tab[1], true);
    r.sendKey(KEY.tab[0], KEY.tab[1], false);
    r.sendKey(KEY.alt[0], KEY.alt[1], false);
  };

  // Zustimmungs-Modus (device-level; "" = erben). Nur für Admin steuerbar.
  const [consent, setConsent] = useState<{ effective: string; device: string } | null>(null);
  useEffect(() => {
    if (!isAdmin || fill) return; // im Popout nicht anzeigen
    api.get<{ effective: string; device: string }>(`/devices/${id}/remote-consent`).then(setConsent).catch(() => {});
  }, [id, isAdmin, fill]);
  const setConsentMode = async (mode: string) => {
    await api.put(`/remote-consent`, { target_type: "device", target_id: id, mode });
    const c = await api.get<{ effective: string; device: string }>(`/devices/${id}/remote-consent`);
    setConsent(c);
  };

  // Datei per Drag&Drop auf den Bildschirm zum Gerät übertragen (öffentlicher Desktop).
  const [dropStatus, setDropStatus] = useState("");
  const uploadDropped = async (file: File) => {
    const target = /win/i.test(os) ? `C:\\Users\\Public\\Desktop\\${file.name}` : `/tmp/${file.name}`;
    if (file.size > MAX_TRANSFER) { setDropStatus(t("Datei zu groß (max 4 GB)")); return; }
    setDropStatus(t("Übertrage {name}…", { name: file.name }));
    try {
      try {
        await uploadDirect(id, target, file, (pct) => setDropStatus(t("Hochladen: {pct} %", { pct }) + ` – ${file.name}`));
        setDropStatus(`✓ ${file.name} → ${target}`);
        return;
      } catch (e) { if (!(e instanceof LegacyError)) throw e; }
      const { command_id } = await uploadFile(`/api/v1/devices/${id}/write-file?path=${encodeURIComponent(target)}`, file,
        (pct) => setDropStatus(t("Hochladen zum Server: {pct} %", { pct }) + ` – ${file.name}`));
      setDropStatus(t("Gerät übernimmt {name}…", { name: file.name }));
      const cmd = await pollTransfer(command_id, (p) => setDropStatus(`${p} – ${file.name}`));
      if (cmd.exit_code !== 0) throw new Error(cmd.output);
      setDropStatus(`✓ ${file.name} → ${target}`);
    } catch (e) { setDropStatus(t("Übertragung fehlgeschlagen") + ((e as Error).message ? `: ${(e as Error).message}` : "")); }
  };
  const onDrop = (e: React.DragEvent) => {
    e.preventDefault();
    const f = e.dataTransfer.files?.[0];
    if (f) void uploadDropped(f);
  };

  const popout = () => {
    window.open(`/devices/${id}/remote?os=${encodeURIComponent(os)}&monitor=${monitor}`, `remote-${id}`,
      "width=1280,height=800,menubar=no,toolbar=no,location=no,status=no");
  };

  // Nativer Viewer (Linux/Wayland): erzeugt einen base64-Startcode für roster-viewer.
  // Der Viewer greift die Tastatur per shortcuts-inhibit ab – so erreichen auch Win+T,
  // Win+Zahlen, Alt+Tab das Gerät, was der Browser auf Wayland/niri nicht garantiert.
  const [nativeCode, setNativeCode] = useState("");
  const [nativeStatus, setNativeStatus] = useState("");
  const [copied, setCopied] = useState(false);
  // base64url (url-sicher, passt für roster://-Links UND das Copy-Paste-Kommando).
  const b64url = (s: string) => btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  const genCode = async (): Promise<string | null> => {
    setNativeStatus(t("Startcode wird erzeugt…"));
    setNativeCode("");
    try {
      const s = await api.post<{ session: string; password: string; token: string; version?: string }>(
        `/devices/${id}/remote/start`, { monitor });
      const blob = { url: location.origin, device: id, session: s.session, token: s.token, title: `Fernsteuerung ${id}`, sv: s.version };
      const code = b64url(JSON.stringify(blob));
      setNativeCode(code);
      setNativeStatus("");
      setCopied(false);
      return code;
    } catch {
      setNativeStatus(t("Startcode konnte nicht erzeugt werden."));
      return null;
    }
  };
  const startNative = () => { void genCode(); };
  const openInViewer = async () => {
    const code = await genCode();
    if (code) window.location.href = `roster://${code}`;
  };
  const nativeCmd = `roster-viewer ${nativeCode}`;
  const copyNative = () => {
    navigator.clipboard?.writeText(nativeCmd).then(() => { setCopied(true); }).catch(() => {});
  };

  // Anzeige/Auflösung – v. a. für VMs (Proxmox VirtIO-GPU/QXL), wo die Auflösung
  // ohne Gasttreiber ausgegraut ist.
  const [resModes, setResModes] = useState<{ width: number; height: number }[]>([]);
  const [curRes, setCurRes] = useState("");
  const [selRes, setSelRes] = useState("");
  const [resStatus, setResStatus] = useState("");
  const [guestStatus, setGuestStatus] = useState("");
  const loadResolutions = async () => {
    setResStatus(t("Frage ab…"));
    try {
      const { command_id } = await api.post<{ command_id: string }>(`/devices/${id}/resolutions`, {});
      const cmd = await pollCmd(command_id);
      const data = JSON.parse(cmd.output || "{}");
      const modes = data.modes ?? [];
      setResModes(modes);
      if (data.current) { const c = `${data.current.width}x${data.current.height}`; setCurRes(c); setSelRes(c); }
      setResStatus(modes.length <= 1
        ? t("Nur eine Auflösung verfügbar – im Gast fehlt der Anzeigetreiber. Gast-Treiber installieren und in Proxmox Display auf VirtIO-GPU/QXL stellen.")
        : "");
    } catch { setResStatus(t("Konnte Auflösungen nicht abfragen.")); }
  };
  const applyResolution = async () => {
    const [ws, hs] = selRes.split("x");
    const width = Number(ws), height = Number(hs);
    if (!width || !height) return;
    setResStatus(t("Setze Auflösung…"));
    try {
      const { command_id } = await api.post<{ command_id: string }>(`/devices/${id}/resolution`, { width, height });
      const cmd = await pollCmd(command_id);
      setResStatus((cmd.exit_code === 0 ? "✓ " : "⚠ ") + (cmd.output || "") + " — " + t("Viewer neu verbinden."));
      if (cmd.exit_code === 0) setCurRes(selRes);
    } catch { setResStatus(t("Setzen fehlgeschlagen.")); }
  };
  const installGuestTools = async () => {
    setGuestStatus(t("Installation gestartet – kann einige Minuten dauern, ggf. Neustart am Gerät."));
    try { await api.post(`/devices/${id}/install-guest-tools`, {}); }
    catch { setGuestStatus(t("Konnte Installation nicht starten.")); }
  };

  useEffect(() => {
    if (session === 0 || !hostRef.current) return;
    let rfb: any = null;
    let cancelled = false;
    setStatus(t("verbinde…"));
    setConnected(false);

    (async () => {
      let start: { session: string; password: string };
      try {
        start = await api.post<{ session: string; password: string }>(`/devices/${id}/remote/start`, { monitor });
      } catch (e) {
        if (!cancelled) setStatus(t("Fernsteuerung konnte nicht gestartet werden."));
        return;
      }
      if (cancelled || !hostRef.current) return;

      const proto = location.protocol === "https:" ? "wss" : "ws";
      const url = `${proto}://${location.host}/api/v1/devices/${id}/remote/ws?session=${encodeURIComponent(start.session)}`;
      rfb = new RFB(hostRef.current, url, { credentials: { password: start.password } });
      rfb.scaleViewport = true;
      rfb.clipViewport = true;
      rfb.background = "#0b0e14";
      rfbRef.current = rfb;

      rfb.addEventListener("connect", () => { setStatus(t("verbunden")); setConnected(true); try { rfb.focus(); } catch { /* */ } });
      rfb.addEventListener("disconnect", (e: any) => {
        setConnected(false);
        setLiveSwitch(false);
        setStatus(e?.detail?.clean ? t("getrennt") : t("Verbindung verloren"));
      });
      rfb.addEventListener("desktopname", (e: any) => {
        const info = parseMonitorName(e?.detail?.name);
        if (!info || cancelled) return;
        setMonList(info.monitors);
        setMonitor(info.current);
        setLiveSwitch(true);
        try { localStorage.setItem(monKey, JSON.stringify(info.monitors)); } catch { /* */ }
      });
      rfb.addEventListener("credentialsrequired", () => rfb.sendCredentials({ password: start.password }));
      rfb.addEventListener("securityfailure", () => setStatus(t("Authentifizierung fehlgeschlagen")));
      // Zwischenablage Gerät → Browser: in die lokale Zwischenablage schreiben.
      rfb.addEventListener("clipboard", (e: any) => {
        if (e?.detail?.text) navigator.clipboard?.writeText(e.detail.text).catch(() => {});
      });
    })();

    return () => {
      cancelled = true;
      try { rfb?.disconnect(); } catch { /* ignore */ }
      rfbRef.current = null;
    };
  }, [session, id]);

  const consentBox = consent && (
    <p className="muted small">
      {t("Zustimmung")}:{" "}
      <select value={consent.device} onChange={(e) => setConsentMode(e.target.value)}>
        <option value="">{t("Erben")} ({consent.effective === "prompt" ? t("nachfragen") : consent.effective === "notify" ? t("unbeaufsichtigt mit Hinweis") : t("unbeaufsichtigt")})</option>
        <option value="unattended">{t("unbeaufsichtigt")}</option>
        <option value="notify">{t("unbeaufsichtigt mit Hinweis")}</option>
        <option value="prompt">{t("nachfragen")}</option>
      </select>{" "}
      {t("— nachfragen verlangt eine Bestätigung am Gerät (für Nutzer-PCs), mit Hinweis zeigt dem Benutzer nur eine Meldung „Fernwartung aktiv“ (Windows), unbeaufsichtigt für Server.")}
    </p>
  );

  // Im Tab (nicht Popout): nur ein Starter – die Fernsteuerung läuft im eigenen Fenster.
  if (!fill) {
    return (
      <div className="remote-panel">
        <p className="muted">{t("Die Fernsteuerung öffnet sich in einem eigenen, großen Fenster.")}</p>
        <div className="inline-form">
          <label className="num">{t("Monitor")}
            <select value={monitor} onChange={(e) => setMonitor(Number(e.target.value))}>
              {monitorOptions(monList, t)}
            </select>
          </label>
          <button className="btn primary" onClick={popout}>⧉ {t("Fernsteuerung öffnen")}</button>
        </div>
        {consentBox}
        <p className="muted small">{t("Startet on-demand einen VNC-Server am Gerät (nur während der Sitzung, nur lokal). Bei Nutzer-PCs muss die Verbindung ggf. am Gerät bestätigt werden.")} {t("Datei per Drag&Drop auf den Bildschirm ziehen, um sie zum Gerät zu übertragen.")}</p>

        <div className="remote-native">
          <div className="remote-native-head">
            <strong>⌨️ {t("Nativer Viewer – volle Tastatur-Erfassung")}</strong>
            <span className="row-gap">
              <button className="btn primary sm" onClick={openInViewer} title={t("Startet den installierten Viewer direkt (roster://). Einmalig: roster-viewer --register")}>▶ {t("Im Viewer öffnen")}</button>
              <button className="btn ghost sm" onClick={startNative}>{t("Startcode erzeugen")}</button>
            </span>
          </div>
          <p className="muted small">{t("Für Wayland/niri: der native Viewer erfasst alle Tasten (Win+T, Win+Zahlen, Alt+Tab …) und reicht sie ans Gerät durch – der Browser kann das auf Wayland nicht garantieren. Einmalig roster-viewer installieren.")}</p>
          <p className="muted small">
            <a href="/api/v1/viewer/linux-amd64" download>⭳ {t("Viewer herunterladen (Linux x86-64)")}</a>
            {" — "}{t("ausführbar machen und in den PATH legen:")}{" "}
            <code>chmod +x roster-viewer &amp;&amp; mv roster-viewer ~/.local/bin/</code>
          </p>
          <p className="muted small">
            <a href="/api/v1/viewer/windows-amd64" download>⭳ {t("Viewer herunterladen (Windows x86-64, .zip)")}</a>
            {" — "}{t("entpacken (SDL3.dll enthalten); Handler registrieren:")}{" "}
            <code>roster-viewer.exe --register</code>
          </p>
          <p className="muted small">
            <a href="/api/v1/viewer/darwin-arm64" download>⭳ {t("Viewer herunterladen (macOS Apple Silicon, .zip)")}</a>
            {" — "}{t("entpacken (libSDL3.dylib enthalten).")}
          </p>
          <p className="muted small">{t("Für den „Im Viewer öffnen\"-Button einmalig den Protokoll-Handler registrieren:")} <code>roster-viewer --register</code>{". "}{t("Ohne Startcode gestartet, öffnet roster-viewer einen Dialog zum Einfügen.")}</p>
          {nativeStatus && <p className="muted small">{nativeStatus}</p>}
          {nativeCode && (
            <div className="remote-native-cmd">
              <code>{nativeCmd}</code>
              <button className="btn sm" onClick={copyNative}>{copied ? "✓ " + t("Kopiert") : t("Kopieren")}</button>
              <p className="muted small">{t("Im Terminal ausführen – gültig ~2 Minuten, danach im Browser neu erzeugen.")}</p>
            </div>
          )}
        </div>

        {/win/i.test(os) && (
          <div className="remote-native">
            <div className="remote-native-head">
              <strong>🖥️ {t("Anzeige / Auflösung")}</strong>
              <button className="btn ghost sm" onClick={loadResolutions}>{t("Auflösungen laden")}</button>
            </div>
            {resModes.length > 0 && (
              <div className="inline-form">
                <select value={selRes} onChange={(e) => setSelRes(e.target.value)}>
                  {resModes.map((m) => {
                    const v = `${m.width}x${m.height}`;
                    return <option key={v} value={v}>{m.width}×{m.height}{v === curRes ? ` (${t("aktuell")})` : ""}</option>;
                  })}
                </select>
                <button className="btn sm" onClick={applyResolution}>{t("Anwenden")}</button>
              </div>
            )}
            {resStatus && <p className="muted small">{resStatus}</p>}
            <p className="muted small">
              <button className="btn ghost sm" onClick={installGuestTools}>{t("Gast-Grafiktreiber installieren (VM: VirtIO/SPICE)")}</button>
              {" "}{t("Für Proxmox/VMs mit ausgegrauter Auflösung: installiert die VirtIO-Gasttools. Zusätzlich in Proxmox das Display auf VirtIO-GPU oder SPICE (qxl) stellen.")}
            </p>
            {guestStatus && <p className="muted small">{guestStatus}</p>}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="remote-fill" ref={fillRef}>
      <div className="remote-bar">
        <span className={`badge ${connected ? "badge-online" : "badge-unknown"}`}>{status || t("getrennt")}</span>
        <div className="spacer" />
        <select value={monitor} title={t("Monitor")}
          onChange={(e) => {
            const n = Number(e.target.value);
            setMonitor(n);
            // Neuer Agent: ohne Neuverbinden umschalten; älterer: Sitzung neu starten.
            if (connected && liveSwitch && sendMonitor(rfbRef.current, n)) return;
            if (session > 0) setSession((k) => k + 1);
          }}>
          {monitorOptions(monList, t)}
        </select>
        {connected && (
          <>
            <button className={`btn sm ${fullscreen ? "primary" : "ghost"}`} onClick={toggleFullscreen}
              title={kbLockSupported
                ? t("Vollbild aktiviert die Tastatur-Erfassung – dann erreichen auch Win, Alt+Tab, Esc, F-Tasten das Gerät.")
                : t("Vollbild. Hinweis: Vollständige Tastatur-Erfassung (Win/Alt+Tab) unterstützt nur Chrome/Edge über HTTPS.")}>
              ⛶ {t("Vollbild")}
            </button>
            <button className="btn ghost sm" title={t("Windows-Taste")} onClick={() => tapKey(KEY.win)}>⊞ Win</button>
            <button className="btn ghost sm" onClick={sendAltTab}>Alt+Tab</button>
            <button className="btn ghost sm" onClick={() => rfbRef.current?.sendCtrlAltDel()}>Ctrl+Alt+Entf</button>
            <button className="btn ghost sm" title={t("Lokale Zwischenablage zum Gerät senden")}
              onClick={() => navigator.clipboard?.readText().then((tx) => rfbRef.current?.clipboardPasteFrom(tx)).catch(() => {})}>
              📋 → {t("Gerät")}
            </button>
            <button className="btn ghost sm" onClick={() => setSession((n) => n + 1)}>{t("Neu verbinden")}</button>
            <button className="btn ghost sm" onClick={() => { try { rfbRef.current?.disconnect(); } catch { /* */ } setSession(0); }}>{t("Trennen")}</button>
          </>
        )}
        {!connected && <button className="btn primary sm" onClick={() => setSession((n) => n + 1)}>{t("Verbinden")}</button>}
      </div>
      <div ref={hostRef} className="remote-screen" onDragOver={(e) => e.preventDefault()} onDrop={onDrop} />
      {connected && !fullscreen && (
        <p className="muted small">⌨️ {kbLockSupported
          ? t("Tipp: „Vollbild“ für vollständige Tastatur-Erfassung – sonst fängt der Browser Tasten wie Win, Alt+Tab, Esc oder F-Tasten ab.")
          : t("Tipp: Win/Alt+Tab-Tasten oben nutzen. Vollständige Tastatur-Erfassung gibt es nur in Chrome/Edge über HTTPS.")}</p>
      )}
      {dropStatus && <p className="muted small">📁 {dropStatus}</p>}
    </div>
  );
}
