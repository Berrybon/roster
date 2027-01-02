import { useI18n } from "../i18n";
import type { Disk, HardwareInfo, PhysicalDisk } from "../types";

// Erweitertes Hardware-Inventar (Agent ab 0.49): Mainboard/Firmware/TPM, Speicherbänke,
// Laufwerke mit SMART-Werten und Volumes mit Verschlüsselung.

function fmtSize(n: number): string {
  if (!n) return "—";
  const tb = n / 1024 ** 4, gb = n / 1024 ** 3, mb = n / 1024 ** 2;
  if (tb >= 1) return `${tb.toFixed(1)} TB`;
  if (gb >= 1) return `${gb.toFixed(0)} GB`;
  return `${mb.toFixed(0)} MB`;
}

function YesNo({ v, good = true, warnText }: { v?: boolean; good?: boolean; warnText?: string }) {
  const { t } = useI18n();
  if (v == null) return <span className="muted">—</span>;
  const ok = v === good;
  return <span className={`badge ${ok ? "badge-online" : "badge-warn"}`} title={!ok ? warnText : undefined}>{v ? t("ja") : t("nein")}</span>;
}

// FirmwareCard: Mainboard, BIOS/UEFI, Secure Boot und TPM.
export function FirmwareCard({ hw }: { hw?: HardwareInfo }) {
  const { t } = useI18n();
  if (!hw) return null;
  const board = [hw.board_vendor, hw.board_product].filter(Boolean).join(" ");
  const bios = [hw.bios_vendor, hw.bios_version].filter(Boolean).join(" ");
  return (
    <section className="card">
      <h2>{t("Mainboard und Firmware")}</h2>
      <dl className="kv">
        <dt>{t("Mainboard")}</dt><dd>{board || "—"}{hw.board_version && <span className="muted small"> · {hw.board_version}</span>}</dd>
        <dt>BIOS</dt><dd>{bios || "—"}{hw.bios_date && <span className="muted small"> · {hw.bios_date}</span>}</dd>
        <dt>{t("Startmodus")}</dt><dd>{hw.boot_mode || "—"}</dd>
        {hw.boot_mode !== "Legacy" && (<>
          <dt>Secure Boot</dt><dd><YesNo v={hw.secure_boot} warnText={t("Secure Boot ist aus.")} /></dd>
          {hw.secure_boot_ca2023 != null && (<>
            <dt>{t("Zertifikat UEFI CA 2023")}</dt>
            <dd>
              <YesNo v={hw.secure_boot_ca2023} warnText={t("Die Secure-Boot-Zertifikate von 2011 laufen ab Juni 2026 aus. Ohne das neue Zertifikat bekommt das Gerät keine Updates für den Startvorgang mehr.")} />
              {!hw.secure_boot_ca2023 && <div className="muted small">{t("Die 2011er-Zertifikate laufen 2026 aus – Firmware- bzw. Windows-Update nötig.")}</div>}
            </dd>
          </>)}
        </>)}
        <dt>TPM</dt>
        <dd>
          {hw.tpm_present == null ? <span className="muted">—</span>
            : !hw.tpm_present ? <span className="badge badge-warn">{t("keins")}</span>
            : <span className={`badge ${hw.tpm_enabled === false ? "badge-warn" : "badge-online"}`}>{hw.tpm_version ? `TPM ${hw.tpm_version}` : t("vorhanden")}{hw.tpm_enabled === false ? ` · ${t("deaktiviert")}` : ""}</span>}
        </dd>
      </dl>
    </section>
  );
}

// MemoryCard: bestückte Speicherbänke.
export function MemoryCard({ hw }: { hw?: HardwareInfo }) {
  const { t } = useI18n();
  const mods = hw?.memory_modules ?? [];
  if (mods.length === 0) return null;
  const total = mods.reduce((s, m) => s + m.size_bytes, 0);
  return (
    <section className="card">
      <h2>{t("Arbeitsspeicher")}</h2>
      <p className="muted small">
        {fmtSize(total)}
        {hw?.memory_slots ? ` · ${t("{used} von {slots} Steckplätzen belegt", { used: mods.length, slots: hw.memory_slots })}` : ""}
      </p>
      <div className="scroll-list">
        <table className="table">
          <thead><tr><th>{t("Steckplatz")}</th><th>{t("Größe")}</th><th>{t("Typ")}</th><th>{t("Takt")}</th><th>{t("Hersteller")}</th><th>{t("Modell")}</th></tr></thead>
          <tbody>
            {mods.map((m, i) => (
              <tr key={i}>
                <td>{m.slot || "—"}{m.bank && <div className="muted small">{m.bank}</div>}</td>
                <td>{fmtSize(m.size_bytes)}</td>
                <td>{m.type || "—"}</td>
                <td style={{ whiteSpace: "nowrap" }}>{m.speed_mhz ? `${m.speed_mhz} MT/s` : "—"}</td>
                <td>{m.manufacturer || "—"}</td>
                <td className="mono small">{m.part_number || "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function healthBadge(h?: string) {
  if (!h) return <span className="muted">—</span>;
  const cls = h === "OK" ? "badge-online" : h === "Warnung" ? "badge-warn" : "badge-offline";
  return <span className={`badge ${cls}`}><span className="dot" /> {h}</span>;
}

// DrivesCard: Volumes (mit Verschlüsselung) und physische Laufwerke (mit SMART).
export function DrivesCard({ disks, physical }: { disks: Disk[]; physical: PhysicalDisk[] }) {
  const { t } = useI18n();
  if (disks.length === 0 && physical.length === 0) return null;
  const hasSmart = physical.some((d) => d.health || d.temp_c != null || d.power_on_hours != null || d.wear_pct != null);
  const encLabel = (e?: string) => {
    if (!e) return <span className="muted">—</span>;
    if (e === "none") return <span className="badge badge-unknown">{t("nicht verschlüsselt")}</span>;
    return <span className={`badge ${e.includes("(") ? "badge-warn" : "badge-online"}`}>{e.replace("(pausiert)", `(${t("pausiert")})`)}</span>;
  };
  return (
    <section className="card" style={{ marginBottom: 12 }}>
      {physical.length > 0 && (<>
        <h3 className="muted small">{t("Laufwerke")}</h3>
        {!hasSmart && <p className="muted small">{t("Keine SMART-Werte gemeldet. Unter Linux braucht der Agent dafür smartctl (Paket smartmontools).")}</p>}
        <div className="scroll-list">
          <table className="table">
            <thead><tr><th>{t("Modell")}</th><th>{t("Typ")}</th><th>{t("Größe")}</th><th>{t("Seriennummer")}</th>
              {hasSmart && <><th>{t("Zustand")}</th><th>{t("Temperatur")}</th><th>{t("Betriebsstunden")}</th><th>{t("Abnutzung")}</th></>}</tr></thead>
            <tbody>
              {physical.map((d, i) => (
                <tr key={i}>
                  <td>{d.model}{d.device && d.device !== d.model && <div className="muted small mono">{d.device}</div>}</td>
                  <td>{d.media_type || "—"}</td>
                  <td>{fmtSize(d.size_bytes)}</td>
                  <td className="mono small">{d.serial || "—"}</td>
                  {hasSmart && <>
                    <td>{healthBadge(d.health)}</td>
                    <td>{d.temp_c != null ? <span className={d.temp_c >= 60 ? "badge badge-warn" : ""}>{d.temp_c} °C</span> : "—"}</td>
                    <td title={d.power_on_hours != null ? t("{n} Tage", { n: Math.round(d.power_on_hours / 24) }) : undefined}>{d.power_on_hours != null ? `${d.power_on_hours.toLocaleString()} h` : "—"}</td>
                    <td>{d.wear_pct != null ? <span className={d.wear_pct >= 80 ? "badge badge-warn" : ""}>{d.wear_pct} %</span> : "—"}</td>
                  </>}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </>)}
      {disks.length > 0 && (<>
        <h3 className="muted small" style={{ marginTop: physical.length > 0 ? 14 : 0 }}>{t("Volumes")}</h3>
        <div className="scroll-list">
          <table className="table">
            <thead><tr><th>{t("Laufwerk")}</th><th>{t("Dateisystem")}</th><th>{t("Größe")}</th><th>{t("Frei")}</th><th>{t("Belegt")}</th><th>{t("Verschlüsselung")}</th></tr></thead>
            <tbody>
              {disks.map((d) => (
                <tr key={d.name}>
                  <td className="mono">{d.name}</td>
                  <td>{d.fs_type || "—"}</td>
                  <td>{fmtSize(d.size_bytes)}</td>
                  <td>{fmtSize(d.free_bytes)}</td>
                  <td><span className={d.used_percent >= 90 ? "badge badge-warn" : ""}>{Math.round(d.used_percent)} %</span></td>
                  <td>{encLabel(d.encryption)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </>)}
    </section>
  );
}
