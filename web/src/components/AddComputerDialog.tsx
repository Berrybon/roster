import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { useI18n } from "../i18n";
import type { ClientTree, EnrollmentToken } from "../types";
import { EnrollWatcher } from "./EnrollWatcher";

type OS = "linux" | "windows" | "mac" | "freebsd";

const OS_LABEL: Record<OS, string> = { linux: "Linux", windows: "Windows", mac: "macOS", freebsd: "FreeBSD / OPNsense" };

// buildScript erzeugt das fertige Install-Skript mit eingesetzten Variablen.
function buildScript(os: OS, server: string, token: string): string {
  if (os === "windows") {
    return `# Roster Agent für Windows – in einer PowerShell als Administrator ausführen
$Server = "${server}"
$Token  = "${token}"

$dir = "$env:ProgramFiles\\Roster"
New-Item -ItemType Directory -Force $dir, "$env:ProgramData\\Roster" | Out-Null
# Datenordner nur für SYSTEM + Administratoren (Konfiguration, Agent-Token im State).
icacls "$env:ProgramData\\Roster" /inheritance:r /grant:r "*S-1-5-18:(OI)(CI)F" "*S-1-5-32-544:(OI)(CI)F" /T /C /Q | Out-Null
try { [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor 3072 } catch {}
Invoke-WebRequest "$Server/api/v1/agents/windows-amd64" -OutFile "$dir\\agent.exe" -UseBasicParsing

@"
server_url: "$Server"
enrollment_token: "$Token"
interval: "5m"
state_path: "C:/ProgramData/Roster/agent-state.json"
"@ | Set-Content "$env:ProgramData\\Roster\\agent.yaml" -Encoding ascii

& "$dir\\agent.exe" -config "$env:ProgramData\\Roster\\agent.yaml" install
& "$dir\\agent.exe" -config "$env:ProgramData\\Roster\\agent.yaml" start`;
  }

  if (os === "freebsd") {
    // OPNsense/FreeBSD: kein bash/curl/sudo im Basissystem -> sh + fetch, als root.
    return `#!/bin/sh
# Roster Agent für FreeBSD / OPNsense – als root ausführen
# (OPNsense: Diagnostics -> Command Prompt, oder per SSH)
set -eu
SERVER="${server}"
TOKEN="${token}"

fetch -o /usr/local/bin/roster-agent "$SERVER/api/v1/agents/freebsd-amd64"
chmod +x /usr/local/bin/roster-agent
mkdir -p /etc/roster /var/lib/roster
install -m 600 /dev/null /etc/roster/agent.yaml   # nur root darf das Token lesen
cat > /etc/roster/agent.yaml <<EOF
server_url: "$SERVER"
enrollment_token: "$TOKEN"
interval: "5m"
state_path: "/var/lib/roster/agent-state.json"
EOF

# rc.d-Dienst (hyphenfreier Name wegen rc-/Shell-Variablen)
cat > /usr/local/etc/rc.d/rosteragent <<'RC'
#!/bin/sh
# PROVIDE: rosteragent
# REQUIRE: NETWORKING
# KEYWORD: shutdown
. /etc/rc.subr
name=rosteragent
rcvar=rosteragent_enable
pidfile="/var/run/\${name}.pid"
command="/usr/sbin/daemon"
command_args="-P \${pidfile} -r -f /usr/local/bin/roster-agent -config /etc/roster/agent.yaml run"
load_rc_config \$name
run_rc_command "\$1"
RC
chmod +x /usr/local/etc/rc.d/rosteragent
mkdir -p /etc/rc.conf.d
echo 'rosteragent_enable="YES"' > /etc/rc.conf.d/rosteragent
service rosteragent restart || service rosteragent start
# Auf OPNsense registriert sich der Agent beim Start als Plugin „os-roster-agent“
# (lokales Repo /var/lib/roster/pkg) – nach Firmware-Upgrades unter
# System → Firmware → Plugins wiederherstellbar.`;
  }

  const archCase =
    os === "mac"
      ? `  arm64) PLAT=darwin-arm64 ;;\n  x86_64) PLAT=darwin-amd64 ;;`
      : `  x86_64) PLAT=linux-amd64 ;;\n  aarch64|arm64) PLAT=linux-arm64 ;;`;
  return `#!/usr/bin/env bash
# Roster Agent für ${OS_LABEL[os]} – mit Root-Rechten ausführen
set -euo pipefail
SERVER="${server}"
TOKEN="${token}"

case "$(uname -m)" in
${archCase}
  *) echo "Nicht unterstützte Architektur: $(uname -m)" >&2; exit 1 ;;
esac

sudo curl -fsSL "$SERVER/api/v1/agents/$PLAT" -o /usr/local/bin/roster-agent
sudo chmod +x /usr/local/bin/roster-agent
sudo mkdir -p /etc/roster /var/lib/roster
sudo install -m 600 /dev/null /etc/roster/agent.yaml   # nur root darf das Token lesen
sudo tee /etc/roster/agent.yaml >/dev/null <<EOF
server_url: "$SERVER"
enrollment_token: "$TOKEN"
interval: "5m"
state_path: "/var/lib/roster/agent-state.json"
EOF
sudo /usr/local/bin/roster-agent -config /etc/roster/agent.yaml install
sudo /usr/local/bin/roster-agent -config /etc/roster/agent.yaml start`;
}

// buildOneLiner liefert den One-Liner, der das Install-Skript direkt vom Server holt
// und ausführt (kein Datei-Speichern/-Kopieren nötig).
function buildOneLiner(os: OS, server: string, token: string): string {
  if (os === "windows") return `irm ${server}/i/w/${token} | iex`;
  if (os === "freebsd") return ""; // kein Server-Install-Skript für FreeBSD – nur das volle Skript unten
  const p = os === "mac" ? "m" : "l";
  return `curl -fsSL ${server}/i/${p}/${token} | sudo bash`;
}

export function AddComputerDialog({ onClose }: { onClose: () => void }) {
  const { t } = useI18n();
  const [clientID, setClientID] = useState("");
  const [siteID, setSiteID] = useState("");
  const [os, setOs] = useState<OS>("linux");
  const [token, setToken] = useState<string | null>(null);
  const [tokenId, setTokenId] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);

  const { data: tree } = useQuery({ queryKey: ["clients"], queryFn: () => api.get<ClientTree>("/clients") });
  const sites = (tree?.clients ?? []).find((c) => c.id === clientID)?.sites ?? [];

  const generate = async () => {
    setError("");
    setBusy(true);
    try {
      const t = await api.post<EnrollmentToken>("/enrollment-tokens", {
        label: "Setup-Assistent",
        max_uses: 0,
        expires_in_hours: 24,
        site_id: siteID || null,
      });
      setToken(t.token ?? null);
      setTokenId(t.id);
    } catch {
      setError(t("Enrollment-Token konnte nicht erzeugt werden."));
    } finally {
      setBusy(false);
    }
  };

  const script = token ? buildScript(os, window.location.origin, token) : "";
  const oneLiner = token ? buildOneLiner(os, window.location.origin, token) : "";
  const [copiedLine, setCopiedLine] = useState(false);
  const copy = () => {
    navigator.clipboard.writeText(script);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };
  const copyLine = () => {
    navigator.clipboard.writeText(oneLiner);
    setCopiedLine(true);
    setTimeout(() => setCopiedLine(false), 1500);
  };

  return (
    <div className="modal-overlay" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <header className="modal-head">
          <h2>{t("Neuen Computer hinzufügen")}</h2>
          <button className="modal-close" onClick={onClose} aria-label={t("Schließen")}>×</button>
        </header>

        {!token ? (
          <>
            <p className="muted">
              {t("Optional einem Standort zuordnen – der Agent landet dann automatisch dort. Danach das erzeugte Skript auf dem Zielrechner ausführen.")}
            </p>
            <div className="inline-form">
              <label>
                {t("Client")}
                <select value={clientID} onChange={(e) => { setClientID(e.target.value); setSiteID(""); }}>
                  <option value="">{t("— kein Standort —")}</option>
                  {(tree?.clients ?? []).map((c) => (
                    <option key={c.id} value={c.id}>{c.name}</option>
                  ))}
                </select>
              </label>
              <label>
                {t("Standort")}
                <select value={siteID} onChange={(e) => setSiteID(e.target.value)} disabled={!clientID}>
                  <option value="">{t("— gesamter Client —")}</option>
                  {sites.map((s) => (
                    <option key={s.id} value={s.id}>{s.name}</option>
                  ))}
                </select>
              </label>
              <button className="btn primary" onClick={generate} disabled={busy}>
                {busy ? t("Erzeuge…") : t("Skript erzeugen")}
              </button>
            </div>
            {error && <div className="form-error">{error}</div>}
          </>
        ) : (
          <>
            <div className="tabs">
              {(Object.keys(OS_LABEL) as OS[]).map((o) => (
                <button key={o} className={`tab ${os === o ? "tab-on" : ""}`} onClick={() => setOs(o)}>
                  {OS_LABEL[o]}
                </button>
              ))}
            </div>
            {tokenId && <EnrollWatcher tokenId={tokenId} />}
            {oneLiner && (
              <>
                <label className="muted small" style={{ display: "block", marginBottom: 4 }}>
                  {os === "windows"
                    ? t("Schnell: in einer PowerShell als Administrator ausführen:")
                    : t("Schnell: mit Root-Rechten ausführen:")}
                </label>
                <div className="code-block">
                  <button className="btn ghost sm copy-btn" onClick={copyLine}>{copiedLine ? t("Kopiert ✓") : t("Kopieren")}</button>
                  <pre className="one-liner">{oneLiner}</pre>
                </div>
              </>
            )}
            <label className="muted small" style={{ display: "block", margin: "10px 0 4px" }}>
              {oneLiner ? t("Oder das vollständige Skript:") : t("Skript – als root ausführen:")}
            </label>
            <div className="code-block">
              <button className="btn ghost sm copy-btn" onClick={copy}>{copied ? t("Kopiert ✓") : t("Kopieren")}</button>
              <pre>{script}</pre>
            </div>
            <p className="muted small">
              {siteID ? t("Gerät wird dem gewählten Standort zugeordnet.") + " " : ""}
              {t("Enthält ein Enrollment-Token (24 h gültig, mehrfach nutzbar).")}
            </p>
          </>
        )}
      </div>
    </div>
  );
}
