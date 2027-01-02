import { useState } from "react";
import { api } from "../api";
import { useI18n } from "../i18n";
import { pollCmd } from "../pollCmd";

interface AV {
  product: string; enabled: boolean; realtime: boolean; signature_age_days: number; version?: string; info?: string;
  up_to_date?: boolean; products?: { name: string; enabled: boolean; up_to_date: boolean }[];
}
interface BLVol { mount_point: string; protection: string; percent: number; recovery_key?: string; recovery_id?: string; }
interface Disk { name: string; model?: string; health: string; detail?: string; }

// SecurityPanel fragt Virenschutz, BitLocker und SMART auf Knopfdruck ab; der Virenschutz
// steht ohne Abfrage mit dem zuletzt gemeldeten Stand da.
export function SecurityPanel({ deviceId, stored }: { deviceId: string; stored?: AV }) {
  const { t } = useI18n();
  const [live, setAv] = useState<AV | null>(null);
  // Ohne Live-Abfrage den vom Agent stündlich gemeldeten Stand zeigen (ab 0.49).
  const av = live ?? stored ?? null;
  const [bl, setBl] = useState<{ volumes: BLVol[]; info?: string } | null>(null);
  const [disks, setDisks] = useState<{ disks: Disk[]; info?: string } | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  const fetchAv = async () => {
    setBusy("av"); setError("");
    try {
      const { command_id } = await api.post<{ command_id: string }>(`/devices/${deviceId}/av-status`);
      const cmd = await pollCmd(command_id);
      setAv(JSON.parse(cmd.output || "{}"));
    } catch (e) { setError((e as Error).message); } finally { setBusy(""); }
  };
  const fetchBl = async () => {
    setBusy("bl"); setError("");
    try {
      const { command_id } = await api.post<{ command_id: string }>(`/devices/${deviceId}/bitlocker`);
      await pollCmd(command_id);
      // Ergebnis über den Escrow-Endpunkt holen (speichert Recovery-Keys serverseitig).
      const res = await api.get<{ volumes: BLVol[]; info?: string }>(`/devices/${deviceId}/bitlocker/${command_id}`);
      setBl(res);
    } catch (e) { setError((e as Error).message); } finally { setBusy(""); }
  };
  const fetchSmart = async () => {
    setBusy("smart"); setError("");
    try {
      const { command_id } = await api.post<{ command_id: string }>(`/devices/${deviceId}/smart`);
      const cmd = await pollCmd(command_id);
      setDisks(JSON.parse(cmd.output || "{}"));
    } catch (e) { setError((e as Error).message); } finally { setBusy(""); }
  };

  const healthBadge = (h: string) => {
    const cls = h === "OK" ? "badge-online" : h === "Fehler" ? "badge-offline" : h === "Warnung" ? "badge-warn" : "badge-unknown";
    return <span className={`badge ${cls}`}>{h}</span>;
  };

  return (
    <section className="card">
      {error && <p className="muted">{t("Fehler")}: {error}</p>}

      <div className="page-head" style={{ marginBottom: 8 }}>
        <h3 className="muted small" style={{ margin: 0 }}>{t("Virenschutz")}</h3>
        {!live && stored && <span className="muted small">{t("Stand der letzten stündlichen Meldung")}</span>}
        <button className="btn ghost sm" disabled={!!busy} onClick={fetchAv}>{busy === "av" ? "…" : t("Abfragen")}</button>
      </div>
      {av && (av.info ? <p className="muted small">{av.info}</p> : (
        <table className="table"><tbody>
          <tr><td>{t("Produkt")}</td><td>{av.product}</td></tr>
          <tr><td>{t("Aktiv")}</td><td>{av.enabled ? t("ja") : <span className="badge badge-offline">{t("nein")}</span>}</td></tr>
          <tr><td>{t("Echtzeitschutz")}</td><td>{av.realtime ? t("ja") : <span className="badge badge-warn">{t("nein")}</span>}</td></tr>
          {av.signature_age_days >= 0
            ? <tr><td>{t("Signatur-Alter")}</td><td>{t("{n} Tage", { n: av.signature_age_days })}{av.signature_age_days > 7 ? " ⚠" : ""}</td></tr>
            : av.up_to_date != null && <tr><td>{t("Signaturen")}</td><td>{av.up_to_date ? t("aktuell") : <span className="badge badge-warn">{t("veraltet")}</span>}</td></tr>}
          {av.version && <tr><td>{t("Version")}</td><td className="mono small">{av.version}</td></tr>}
          {(av.products?.length ?? 0) > 1 && (
            <tr><td>{t("Eingetragen")}</td><td className="small">
              {av.products!.map((p) => <div key={p.name}>{p.name} <span className="muted">· {p.enabled ? t("aktiv") : t("aus")}{p.enabled && !p.up_to_date ? ` · ${t("veraltet")}` : ""}</span></div>)}
            </td></tr>
          )}
        </tbody></table>
      ))}

      <div className="page-head" style={{ marginBottom: 8, marginTop: 18 }}>
        <h3 className="muted small" style={{ margin: 0 }}>{t("BitLocker")}</h3>
        <button className="btn ghost sm" disabled={!!busy} onClick={fetchBl}>{busy === "bl" ? "…" : t("Abfragen")}</button>
      </div>
      {bl && (bl.info && (bl.volumes ?? []).length === 0 ? <p className="muted small">{bl.info}</p> : (
        <table className="table">
          <thead><tr><th>{t("Volume")}</th><th>{t("Schutz")}</th><th>{t("Verschlüsselt")}</th><th>{t("Wiederherstellungsschlüssel")}</th></tr></thead>
          <tbody>
            {(bl.volumes ?? []).map((v) => (
              <tr key={v.mount_point}>
                <td>{v.mount_point}</td>
                <td>{v.protection === "On" ? <span className="badge badge-online">{t("An")}</span> : <span className="badge badge-warn">{v.protection === "Off" ? t("Aus") : "?"}</span>}</td>
                <td className="muted">{v.percent}%</td>
                <td className="mono small">{v.recovery_key || "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ))}

      <div className="page-head" style={{ marginBottom: 8, marginTop: 18 }}>
        <h3 className="muted small" style={{ margin: 0 }}>{t("Datenträgergesundheit (SMART)")}</h3>
        <button className="btn ghost sm" disabled={!!busy} onClick={fetchSmart}>{busy === "smart" ? "…" : t("Abfragen")}</button>
      </div>
      {disks && ((disks.disks ?? []).length === 0 && disks.info ? <p className="muted small">{disks.info}</p> : (
        <table className="table">
          <thead><tr><th>{t("Gerät")}</th><th>{t("Modell")}</th><th>{t("Status")}</th></tr></thead>
          <tbody>
            {(disks.disks ?? []).map((d) => (
              <tr key={d.name}>
                <td className="mono small">{d.name}</td>
                <td>{d.model || "—"}</td>
                <td>{healthBadge(d.health)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ))}
      <p className="muted small" style={{ marginTop: 10 }}>{t("On-demand-Abfrage; der Agent muss online sein. BitLocker-Wiederherstellungsschlüssel werden serverseitig hinterlegt (Escrow).")}</p>
    </section>
  );
}
