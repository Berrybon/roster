import { ReactNode, useEffect, useRef, useState } from "react";
import { NavLink, useLocation } from "react-router-dom";
import { useAuth } from "../auth";
import { ThemeToggle } from "../theme";
import { LangSwitch, useI18n } from "../i18n";
import { Modal } from "./Modal";
import { Groups } from "../pages/Groups";
import { Settings, type SettingsArea } from "../pages/Settings";
import { Account } from "../pages/Account";
import { BulkActions } from "./BulkActions";
import { FleetVulnerabilities } from "./FleetVulnerabilities";
import { NetworkScan } from "./NetworkScan";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import type { SecuritySummary, VersionInfo } from "../types";

type ModalKey = "groups" | "settings" | "account" | "bulk" | "vulns" | "netscan";

// NavDropdown zeigt ein klickbares Menü in der Topnav (schließt bei Klick außerhalb).
function NavDropdown({ label, items }: { label: string; items: { label: string; onClick: () => void }[] }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onDoc = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, [open]);
  return (
    <div className="nav-dropdown" ref={ref}>
      <button className={`navbtn ${open ? "active" : ""}`} onClick={() => setOpen((o) => !o)}>{label} ▾</button>
      {open && (
        <div className="nav-dropdown-menu">
          {items.map((it) => (
            <button key={it.label} className="nav-dropdown-item" onClick={() => { it.onClick(); setOpen(false); }}>{it.label}</button>
          ))}
        </div>
      )}
    </div>
  );
}

export function Layout({ children }: { children: ReactNode }) {
  const { user, logout, hasPerm } = useAuth();
  const { t } = useI18n();
  const isAdmin = user?.role === "admin";
  const canOperate = hasPerm("devices.operate");
  const [modal, setModalState] = useState<ModalKey | null>(null);
  const [settingsArea, setSettingsArea] = useState<SettingsArea>();
  // Schmale Bildschirme: Navigation als ausklappbares Menü (Hamburger-Knopf).
  const [navOpen, setNavOpen] = useState(false);
  const location = useLocation();
  const setModal = (m: ModalKey | null) => { setModalState(m); if (m) setNavOpen(false); };
  useEffect(() => { setNavOpen(false); }, [location.pathname]);
  useEffect(() => {
    if (!navOpen) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setNavOpen(false); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navOpen]);

  const openSettings = (area: SettingsArea) => { setSettingsArea(area); setModal("settings"); };
  const { data: secSummary } = useQuery({
    queryKey: ["security-summary"], queryFn: () => api.get<SecuritySummary>("/security/summary"),
    enabled: hasPerm("page.devices"), refetchInterval: 30000,
  });
  const openIncidents = secSummary?.open_incidents ?? 0;
  const { data: ver } = useQuery({
    queryKey: ["version"], queryFn: () => api.get<VersionInfo>("/version"),
    staleTime: 60 * 60 * 1000, refetchInterval: 60 * 60 * 1000,
  });

  return (
    <div className="app">
      <header className={`topbar${navOpen ? " nav-open" : ""}`}>
        <div className="brand">
          <span className="brand-mark">▣</span> Roster
          {ver?.version && (
            <span className="brand-version" title={ver.latest ? t("Neuestes Release: {v}", { v: ver.latest }) : undefined}>
              {/^\d/.test(ver.version) ? "v" + ver.version : ver.version}
            </span>
          )}
          {ver?.outdated && ver.latest && (
            <a className="brand-update" href={ver.latest_url} target="_blank" rel="noreferrer"
              title={t("Neuere Version auf GitHub: {v}", { v: ver.latest })}>
              {t("Update: v{v}", { v: ver.latest })}
            </a>
          )}
        </div>
        <button type="button" className="nav-toggle" aria-label={t("Menü")} aria-expanded={navOpen}
          aria-controls="topnav" onClick={() => setNavOpen((o) => !o)}>{navOpen ? "✕" : "☰"}</button>
        <nav id="topnav" className={`topnav${navOpen ? " open" : ""}`}>
          {hasPerm("page.dashboard") && <NavLink to="/dashboard">{t("Übersicht")}</NavLink>}
          {hasPerm("page.devices") && <NavLink to="/devices">{t("Geräte")}</NavLink>}
          {hasPerm("page.devices") && <NavLink to="/patches">{t("Patches")}</NavLink>}
          {hasPerm("page.devices") && <NavLink to="/security">{t("Sicherheit")}{openIncidents > 0 && <span className="tab-count tab-count-bad" style={{ marginLeft: 6 }}>{openIncidents}</span>}</NavLink>}
          {hasPerm("page.policies") && <NavLink to="/policies">{t("Richtlinien")}</NavLink>}
          {hasPerm("page.scripts") && <NavLink to="/scripts">{t("Skripte")}</NavLink>}
          {(hasPerm("page.scripts") || hasPerm("devices.operate")) && <NavLink to="/flows">{t("Abläufe")}</NavLink>}
          {hasPerm("page.devices") && <button className="navbtn" onClick={() => setModal("groups")}>{t("Tags")}</button>}
          {hasPerm("page.devices") && <button className="navbtn" onClick={() => setModal("vulns")}>{t("Schwachstellen")}</button>}
          {canOperate && <button className="navbtn" onClick={() => setModal("bulk")}>{t("Sammelaktion")}</button>}
          {canOperate && <button className="navbtn" onClick={() => setModal("netscan")}>{t("Netzwerk-Scan")}</button>}
          {hasPerm("page.settings") && (
            <NavDropdown label={t("Einstellungen")} items={[
              { label: t("Allgemein"), onClick: () => openSettings("general") },
              ...(isAdmin ? [{ label: t("Benutzer & Rollen"), onClick: () => openSettings("users") }] : []),
              { label: t("Benachrichtigungen"), onClick: () => openSettings("notify") },
              { label: t("Geräte-Verwaltung"), onClick: () => openSettings("devices") },
              { label: t("Downloads"), onClick: () => openSettings("downloads") },
              { label: t("Sicherheit & Protokoll"), onClick: () => openSettings("security") },
              ...(isAdmin ? [{ label: t("Sicherheitsüberwachung"), onClick: () => openSettings("secmon") }] : []),
            ]} />
          )}
        </nav>
        <div className="topbar-right">
          <button className="topuser topuser-btn" onClick={() => setModal("account")} title={t("Mein Konto")}>
            <div className="user-name">{user?.username}</div>
            <div className="user-role">{user?.role}</div>
          </button>
          <button className="btn ghost" onClick={() => logout()}>{t("Abmelden")}</button>
          <LangSwitch />
          <ThemeToggle />
        </div>
      </header>
      {ver?.demo && (
        <div className="demo-banner">
          {t("Öffentliche Demo mit simulierten Geräten – alles darf ausprobiert werden, die Daten werden regelmäßig zurückgesetzt.")}{" "}
          <a href="https://roster-rmm.dev" target="_blank" rel="noreferrer">{t("Roster selbst hosten")} →</a>
        </div>
      )}

      <main className="content">{children}</main>

      {modal === "groups" && <Modal onClose={() => setModal(null)}><Groups /></Modal>}
      {modal === "settings" && <Modal onClose={() => setModal(null)}><Settings initialArea={settingsArea} /></Modal>}
      {modal === "account" && <Modal onClose={() => setModal(null)}><Account /></Modal>}
      {modal === "bulk" && <Modal onClose={() => setModal(null)}><BulkActions /></Modal>}
      {modal === "vulns" && <Modal onClose={() => setModal(null)}><FleetVulnerabilities /></Modal>}
      {modal === "netscan" && <Modal onClose={() => setModal(null)}><NetworkScan /></Modal>}
    </div>
  );
}
