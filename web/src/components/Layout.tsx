import React, { ReactNode, useEffect, useRef, useState } from "react";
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
import { NavIcon } from "./NavIcon";
import { SidePanelSlot } from "./SidePanel";
import { api } from "../api";
import type { SecuritySummary, VersionInfo } from "../types";

type ModalKey = "groups" | "settings" | "account" | "bulk" | "vulns" | "netscan";

type NavSub = { label: string; onClick: () => void };

// SideFlyout: Untermenü (z. B. Einstellungen) als Liste rechts neben dem Eintrag;
// schließt bei Klick außerhalb.
function SideFlyout({ icon, label, items, collapsed }: { icon: string; label: string; items: NavSub[]; collapsed: boolean }) {
  const [open, setOpen] = useState(false);
  // Fest positioniert neben dem Knopf: die Navigationsliste scrollt und würde
  // ein absolut positioniertes Menü abschneiden.
  const [pos, setPos] = useState<{ left: number; bottom: number }>();
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onDoc = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, [open]);
  const toggle = (e: React.MouseEvent<HTMLButtonElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    setPos(window.innerWidth > 860 ? { left: r.right + 8, bottom: Math.max(8, window.innerHeight - r.bottom) } : undefined);
    setOpen((o) => !o);
  };
  return (
    <div className="side-flyout" ref={ref}>
      <button className={`side-link${open ? " active-soft" : ""}`} onClick={toggle} title={collapsed ? label : undefined}>
        <NavIcon name={icon} /><span className="side-label">{label}</span>
      </button>
      {open && (
        <div className="side-flyout-menu" style={pos}>
          {items.map((it) => (
            <button key={it.label} className="nav-dropdown-item" onClick={() => { it.onClick(); setOpen(false); }}>{it.label}</button>
          ))}
        </div>
      )}
    </div>
  );
}

function readBool(key: string): boolean {
  try { return localStorage.getItem(key) === "1"; } catch { return false; }
}

function SideLink({ to, icon, label, collapsed, badge = 0 }: { to: string; icon: string; label: string; collapsed: boolean; badge?: number }) {
  return (
    <NavLink to={to} className="side-link" title={collapsed ? label : undefined}>
      <NavIcon name={icon} /><span className="side-label">{label}</span>
      {badge > 0 && <span className="tab-count tab-count-bad side-badge">{badge}</span>}
    </NavLink>
  );
}

function SideButton({ icon, label, collapsed, onClick }: { icon: string; label: string; collapsed: boolean; onClick: () => void }) {
  return (
    <button className="side-link" onClick={onClick} title={collapsed ? label : undefined}>
      <NavIcon name={icon} /><span className="side-label">{label}</span>
    </button>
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
  // Seitenleiste auf Symbole einklappen (im Browser gemerkt).
  const [collapsed, setCollapsed] = useState(() => readBool("roster-nav-collapsed"));
  useEffect(() => { try { localStorage.setItem("roster-nav-collapsed", collapsed ? "1" : "0"); } catch { /* */ } }, [collapsed]);
  const [panelSlot, setPanelSlot] = useState<HTMLElement | null>(null);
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
    <div className={`app app-side${collapsed ? " side-collapsed" : ""}`}>
      <div className="mobilebar">
        <div className="brand"><span className="brand-mark">▣</span> Roster</div>
        <button type="button" className="nav-toggle" aria-label={t("Menü")} aria-expanded={navOpen}
          aria-controls="sidebar" onClick={() => setNavOpen((o) => !o)}>{navOpen ? "✕" : "☰"}</button>
      </div>
      {navOpen && <div className="side-backdrop" onClick={() => setNavOpen(false)} />}
      <aside id="sidebar" className={`sidebar${navOpen ? " open" : ""}`}>
        <div className="side-brand">
          <span className="brand-mark">▣</span>
          <span className="side-label">Roster</span>
          {ver?.version && (
            <span className="brand-version side-label" title={ver.latest ? t("Neuestes Release: {v}", { v: ver.latest }) : undefined}>
              {/^\d/.test(ver.version) ? "v" + ver.version : ver.version}
            </span>
          )}
        </div>
        {ver?.outdated && ver.latest && (
          <a className="brand-update side-update" href={ver.latest_url} target="_blank" rel="noreferrer"
            title={t("Neuere Version auf GitHub: {v}", { v: ver.latest })}>
            {collapsed ? "↑" : t("Update: v{v}", { v: ver.latest })}
          </a>
        )}
        <nav className="side-nav">
          <div className="side-section">{t("Überwachen")}</div>
          {hasPerm("page.dashboard") && <SideLink to="/dashboard" icon="dashboard" label={t("Übersicht")} collapsed={collapsed} />}
          {hasPerm("page.devices") && <SideLink to="/devices" icon="devices" label={t("Geräte")} collapsed={collapsed} />}
          {hasPerm("page.devices") && <SideLink to="/patches" icon="patches" label={t("Patches")} collapsed={collapsed} />}
          {hasPerm("page.devices") && <SideLink to="/security" icon="security" label={t("Sicherheit")} collapsed={collapsed} badge={openIncidents} />}
          {hasPerm("page.devices") && <SideButton icon="vulns" label={t("Schwachstellen")} collapsed={collapsed} onClick={() => setModal("vulns")} />}
          {(hasPerm("page.policies") || hasPerm("page.scripts") || canOperate) && <div className="side-section">{t("Automatisieren")}</div>}
          {hasPerm("page.policies") && <SideLink to="/policies" icon="policies" label={t("Richtlinien")} collapsed={collapsed} />}
          {hasPerm("page.scripts") && <SideLink to="/scripts" icon="scripts" label={t("Skripte")} collapsed={collapsed} />}
          {(hasPerm("page.scripts") || canOperate) && <SideLink to="/flows" icon="flows" label={t("Abläufe")} collapsed={collapsed} />}
          {canOperate && <SideButton icon="bulk" label={t("Sammelaktion")} collapsed={collapsed} onClick={() => setModal("bulk")} />}
          {(hasPerm("page.devices") || canOperate) && <div className="side-section">{t("Werkzeuge")}</div>}
          {hasPerm("page.devices") && <SideButton icon="tags" label={t("Tags")} collapsed={collapsed} onClick={() => setModal("groups")} />}
          {canOperate && <SideButton icon="netscan" label={t("Netzwerk-Scan")} collapsed={collapsed} onClick={() => setModal("netscan")} />}
          {hasPerm("page.settings") && <div className="side-section">{t("Verwaltung")}</div>}
          {hasPerm("page.settings") && (
            <SideFlyout icon="settings" label={t("Einstellungen")} collapsed={collapsed} items={[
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
        <div className="side-foot">
          <button className="side-user" onClick={() => setModal("account")} title={t("Mein Konto")}>
            <span className="side-avatar">{(user?.username ?? "?").slice(0, 1).toUpperCase()}</span>
            <span className="side-label side-user-text">
              <span className="user-name">{user?.username}</span>
              <span className="user-role">{user?.role}</span>
            </span>
          </button>
          <div className="side-tools">
            <LangSwitch />
            <ThemeToggle />
            <button className="btn ghost sm" onClick={() => logout()} title={t("Abmelden")}><NavIcon name="logout" size={15} /></button>
          </div>
        </div>
        <button type="button" className="side-collapse" onClick={() => setCollapsed((c) => !c)}
          title={collapsed ? t("Seitenleiste ausklappen") : t("Seitenleiste einklappen")}
          aria-label={collapsed ? t("Seitenleiste ausklappen") : t("Seitenleiste einklappen")}>
          <NavIcon name={collapsed ? "right" : "left"} size={14} />
        </button>
      </aside>
      <div className="side-panel-slot" ref={setPanelSlot} />
      <div className="app-main">
      {ver?.demo && (
        <div className="demo-banner">
          {t("Öffentliche Demo mit simulierten Geräten – alles darf ausprobiert werden, die Daten werden regelmäßig zurückgesetzt.")}{" "}
          <a href="https://roster-rmm.dev" target="_blank" rel="noreferrer">{t("Roster selbst hosten")} →</a>
        </div>
      )}

      <main className="content"><SidePanelSlot.Provider value={panelSlot}>{children}</SidePanelSlot.Provider></main>
      </div>

      {modal === "groups" && <Modal onClose={() => setModal(null)}><Groups /></Modal>}
      {modal === "settings" && <Modal onClose={() => setModal(null)}><Settings initialArea={settingsArea} /></Modal>}
      {modal === "account" && <Modal onClose={() => setModal(null)}><Account /></Modal>}
      {modal === "bulk" && <Modal onClose={() => setModal(null)}><BulkActions /></Modal>}
      {modal === "vulns" && <Modal onClose={() => setModal(null)}><FleetVulnerabilities /></Modal>}
      {modal === "netscan" && <Modal onClose={() => setModal(null)}><NetworkScan /></Modal>}
    </div>
  );
}
