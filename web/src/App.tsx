import { Todos } from "./pages/Todos";
import { Navigate, Route, Routes, useNavigate, useParams } from "react-router-dom";
import { useAuth } from "./auth";
import { Layout } from "./components/Layout";
import { Login } from "./pages/Login";
import { Dashboard } from "./pages/Dashboard";
import { Devices } from "./pages/Devices";
import { DeviceDetail } from "./pages/DeviceDetail";
import { Policies } from "./pages/Policies";
import { Scripts } from "./pages/Scripts";
import { FlowEditPage, FlowRunPage, Flows } from "./pages/Flows";
import { Patches } from "./pages/Patches";
import { Security } from "./pages/Security";
import { TwoFactorSetup } from "./pages/TwoFactorSetup";
import { TerminalPopout } from "./pages/TerminalPopout";
import { RemotePopout } from "./pages/RemotePopout";
import { Groups } from "./pages/Groups";
import { Settings, type SettingsArea } from "./pages/Settings";
import { Account } from "./pages/Account";
import { BulkActions } from "./components/BulkActions";
import { FleetVulnerabilities } from "./components/FleetVulnerabilities";
import { NetworkScan } from "./components/NetworkScan";

// Einstellungen als eigene Seite; der Bereich steht in der URL (/settings/notify …).
function SettingsPage() {
  const { area } = useParams();
  const navigate = useNavigate();
  return <Settings initialArea={area as SettingsArea | undefined} onArea={(a) => navigate(`/settings/${a}`, { replace: true })} />;
}

export default function App() {
  const { user, loading, hasPerm } = useAuth();

  if (loading) return <div className="center muted">Lädt…</div>;
  if (!user) return <Login />;
  // 2FA-Pflicht: ohne aktivierten zweiten Faktor zuerst die Einrichtung erzwingen.
  if (user.require_2fa && !user.totp_enabled) return <TwoFactorSetup />;

  // Erste für den Nutzer zugängliche Seite (Fallback/Startziel).
  const home = hasPerm("page.dashboard") ? "/dashboard" : hasPerm("page.devices") ? "/devices"
    : hasPerm("page.policies") ? "/policies" : hasPerm("page.scripts") ? "/scripts" : "/dashboard";
  // guard rendert die Seite nur mit Recht, sonst Weiterleitung aufs Startziel.
  const guard = (perm: string, el: JSX.Element) => (hasPerm(perm) ? el : <Navigate to={home} replace />);

  return (
    <Routes>
      {/* Popout-Terminal/Fernsteuerung: eigenes Vollfenster ohne Layout/Sidebar. */}
      <Route path="/devices/:id/terminal" element={<TerminalPopout />} />
      <Route path="/devices/:id/remote" element={<RemotePopout />} />
      <Route path="*" element={
        <Layout>
          <Routes>
            <Route path="/" element={<Navigate to={home} replace />} />
            <Route path="/dashboard" element={guard("page.dashboard", <Dashboard />)} />
            <Route path="/devices" element={guard("page.devices", <Devices />)} />
            <Route path="/devices/:id" element={guard("page.devices", <DeviceDetail />)} />
            <Route path="/patches" element={guard("page.devices", <Patches />)} />
            <Route path="/security" element={guard("page.devices", <Security />)} />
            <Route path="/policies" element={guard("page.policies", <Policies />)} />
            <Route path="/scripts" element={guard("page.scripts", <Scripts />)} />
            <Route path="/flows" element={hasPerm("page.scripts") || hasPerm("devices.operate") ? <Flows /> : <Navigate to={home} replace />} />
            <Route path="/flows/new" element={guard("page.scripts", <FlowEditPage />)} />
            <Route path="/flows/:id" element={guard("page.scripts", <FlowEditPage />)} />
            <Route path="/flows/:id/run" element={guard("devices.operate", <FlowRunPage />)} />
            <Route path="/vulnerabilities" element={guard("page.devices", <FleetVulnerabilities />)} />
            <Route path="/tags" element={guard("page.devices", <Groups />)} />
            <Route path="/todos" element={guard("page.devices", <Todos />)} />
            <Route path="/bulk" element={guard("devices.operate", <BulkActions />)} />
            <Route path="/netscan" element={guard("devices.operate", <NetworkScan />)} />
            <Route path="/settings" element={guard("page.settings", <SettingsPage />)} />
            <Route path="/settings/:area" element={guard("page.settings", <SettingsPage />)} />
            <Route path="/account" element={<Account />} />
            <Route path="*" element={<Navigate to={home} replace />} />
          </Routes>
        </Layout>
      } />
    </Routes>
  );
}
