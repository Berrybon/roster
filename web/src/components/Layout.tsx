import { ReactNode, useEffect, useState } from "react";
import { NavLink, useLocation, useNavigate } from "react-router-dom";
import { useAuth } from "../auth";
import { ThemeToggle } from "../theme";
import { LangSwitch, useI18n } from "../i18n";
import { useQuery } from "@tanstack/react-query";
import { NavIcon } from "./NavIcon";
import { SidePanelSlot } from "./SidePanel";
import { api } from "../api";
import type { SecuritySummary, VersionInfo } from "../types";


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

export function Layout({ children }: { children: ReactNode }) {
  const { user, logout, hasPerm } = useAuth();
  const { t } = useI18n();
  const canOperate = hasPerm("devices.operate");
  // Schmale Bildschirme: Navigation als ausklappbares Menü (Hamburger-Knopf).
  const [navOpen, setNavOpen] = useState(false);
  // Seitenleiste auf Symbole einklappen (im Browser gemerkt).
  const [collapsed, setCollapsed] = useState(() => readBool("roster-nav-collapsed"));
  useEffect(() => { try { localStorage.setItem("roster-nav-collapsed", collapsed ? "1" : "0"); } catch { /* */ } }, [collapsed]);
  const [panelSlot, setPanelSlot] = useState<HTMLElement | null>(null);
  const location = useLocation();
  const navigate = useNavigate();
  useEffect(() => { setNavOpen(false); }, [location.pathname]);
  useEffect(() => {
    if (!navOpen) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setNavOpen(false); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navOpen]);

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
          {hasPerm("page.devices") && <SideLink to="/vulnerabilities" icon="vulns" label={t("Schwachstellen")} collapsed={collapsed} />}
          {(hasPerm("page.policies") || hasPerm("page.scripts") || canOperate) && <div className="side-section">{t("Automatisieren")}</div>}
          {hasPerm("page.policies") && <SideLink to="/policies" icon="policies" label={t("Richtlinien")} collapsed={collapsed} />}
          {hasPerm("page.scripts") && <SideLink to="/scripts" icon="scripts" label={t("Skripte")} collapsed={collapsed} />}
          {(hasPerm("page.scripts") || canOperate) && <SideLink to="/flows" icon="flows" label={t("Abläufe")} collapsed={collapsed} />}
          {canOperate && <SideLink to="/bulk" icon="bulk" label={t("Sammelaktion")} collapsed={collapsed} />}
          {(hasPerm("page.devices") || canOperate) && <div className="side-section">{t("Werkzeuge")}</div>}
          {hasPerm("page.devices") && <SideLink to="/tags" icon="tags" label={t("Tags")} collapsed={collapsed} />}
          {hasPerm("page.devices") && <SideLink to="/todos" icon="todos" label={t("To-dos")} collapsed={collapsed} />}
          {canOperate && <SideLink to="/netscan" icon="netscan" label={t("Netzwerk-Scan")} collapsed={collapsed} />}
          {hasPerm("page.settings") && <div className="side-section">{t("Verwaltung")}</div>}
          {hasPerm("page.settings") && (
            <SideLink to="/settings" icon="settings" label={t("Einstellungen")} collapsed={collapsed} />
          )}
        </nav>
        <div className="side-foot">
          <button className="side-user" onClick={() => navigate("/account")} title={t("Mein Konto")}>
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

    </div>
  );
}
