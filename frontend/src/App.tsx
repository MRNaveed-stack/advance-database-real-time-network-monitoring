import { lazy, Suspense, useState } from "react";
import { Navigate, NavLink, Outlet, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { AuthProvider, useAuth } from "./auth";
import {
  DashboardPage,
  DeviceDetailPage,
  DevicesPage,
  FeaturePage,
  InterfacesPage,
  CascadeDemoPage,
  IncidentDetailPage,
  IncidentsPage,
  TopologyPage,
} from "./pages";
const MapPage = lazy(() => import("./MapPage"));

const mainNavigation = [
  { to: "/overview", label: "Overview", icon: "◫" },
  { to: "/devices", label: "Devices", icon: "▦" },
  { to: "/interfaces", label: "Interfaces", icon: "⌁" },
  { to: "/map", label: "Map", icon: "⌖" },
  { to: "/topology", label: "Topology", icon: "⌘" },
  { to: "/incidents", label: "Incidents", icon: "◉" },
];
const adminNavigation = [
  { to: "/demo/cascade", label: "Cascade demo", icon: "⌘" },
  { to: "/settings", label: "Settings", icon: "⚙" },
  { to: "/users", label: "Users", icon: "♙" },
  { to: "/query-performance", label: "Query performance", icon: "⌁" },
];

function LoginPage() {
  const { user, signIn, ready } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");

  if (user) return <Navigate to="/overview" replace />;
  const onSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setError("");
    try {
      await signIn(email, password);
      const candidate = (location.state as { from?: string } | null)?.from;
      const target = candidate?.startsWith("/") && !candidate.startsWith("//") && !candidate.includes("\\")
        ? candidate
        : "/overview";
      navigate(target, { replace: true });
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Sign in failed. Try again.");
    }
  };

  return (
    <main className="login-page">
      <section className="login-panel">
        <div className="brand-lockup"><span className="brand-mark">R</span><span>RMS<span className="brand-subtitle">NETWORK OPERATIONS</span></span></div>
        <div className="login-copy">
          <p className="eyebrow">SECURE CONSOLE</p>
          <h1>Good to see you.</h1>
          <p>Sign in to monitor your infrastructure and respond to incidents.</p>
        </div>
        <form className="login-form" onSubmit={onSubmit}>
          <label htmlFor="email">Work email</label>
          <input id="email" name="email" type="email" autoComplete="username" placeholder="you@company.com" required value={email} onChange={(event) => setEmail(event.target.value)} />
          <label htmlFor="password">Password</label>
          <input id="password" name="password" type="password" autoComplete="current-password" placeholder="Enter your password" required value={password} onChange={(event) => setPassword(event.target.value)} />
          {error && <div className="form-error" role="alert">{error}</div>}
          <button className="button button-primary button-wide" disabled={!ready} type="submit">{ready ? "Sign in" : "Signing in…"}<span aria-hidden="true">→</span></button>
        </form>
        <p className="login-footnote"><span className="status-dot status-dot-up" /> Protected with short-lived access tokens</p>
      </section>
      <aside className="login-art" aria-label="Network operations illustration">
        <div className="orbit orbit-one" /><div className="orbit orbit-two" />
        <div className="network-node node-main"><span>RMS</span></div>
        <div className="network-node node-a"><span>01</span></div><div className="network-node node-b"><span>02</span></div>
        <div className="network-node node-c"><span>03</span></div><div className="network-node node-d"><span>04</span></div>
        <div className="network-line line-a" /><div className="network-line line-b" /><div className="network-line line-c" /><div className="network-line line-d" />
        <div className="art-caption"><span className="live-pulse" /> All systems, one clear view</div>
      </aside>
    </main>
  );
}

function ProtectedRoute() {
  const { user } = useAuth();
  const location = useLocation();
  return user ? <Outlet /> : <Navigate to="/login" replace state={{ from: location.pathname }} />;
}

function Shell() {
  const { user, signOut } = useAuth();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [dark, setDark] = useState(() => localStorage.getItem("rms-theme") !== "light");
  const toggleTheme = () => {
    const next = !dark;
    setDark(next);
    localStorage.setItem("rms-theme", next ? "dark" : "light");
    document.documentElement.dataset.theme = next ? "dark" : "light";
  };

  return (
    <div className={`app-shell ${dark ? "theme-dark" : "theme-light"}`}>
      {mobileOpen && <button className="mobile-backdrop" aria-label="Close navigation" onClick={() => setMobileOpen(false)} />}
      <aside className={`sidebar ${mobileOpen ? "sidebar-open" : ""}`}>
        <NavLink className="brand-lockup sidebar-brand" to="/overview" onClick={() => setMobileOpen(false)}><span className="brand-mark">R</span><span>RMS<span className="brand-subtitle">NETWORK OPERATIONS</span></span></NavLink>
        <div className="workspace-switch"><span className="workspace-avatar">N</span><span><strong>Network Ops</strong><small>Production workspace</small></span><span className="workspace-chevron">⌄</span></div>
        <div className="nav-label">WORKSPACE</div>
        <nav className="side-nav" aria-label="Main navigation">
          {mainNavigation.map((item) => <NavLink key={item.to} to={item.to} onClick={() => setMobileOpen(false)} className={({ isActive }) => `nav-link ${isActive ? "nav-link-active" : ""}`}><span className="nav-icon">{item.icon}</span>{item.label}{item.to === "/incidents" && <span className="nav-count">•</span>}</NavLink>)}
        </nav>
        {user?.role === "admin" && <>
          <div className="nav-label nav-label-spaced">ADMINISTRATION</div>
          <nav className="side-nav" aria-label="Administration">
            {adminNavigation.map((item) => <NavLink key={item.to} to={item.to} onClick={() => setMobileOpen(false)} className={({ isActive }) => `nav-link ${isActive ? "nav-link-active" : ""}`}><span className="nav-icon">{item.icon}</span>{item.label}</NavLink>)}
          </nav>
        </>}
        <div className="sidebar-bottom">
          <div className="system-health"><span className="status-dot status-dot-up" /><span><strong>Monitoring workspace</strong><small>Device health from latest report</small></span></div>
          <button className="profile-button" onClick={signOut}><span className="profile-avatar">{user?.name?.slice(0, 1).toUpperCase() || user?.email.slice(0, 1).toUpperCase()}</span><span className="profile-copy"><strong>{user?.name || user?.email}</strong><small>{user?.role || "viewer"}</small></span><span className="profile-action" title="Sign out">↗</span></button>
        </div>
      </aside>
      <div className="main-column">
        <header className="topbar">
          <button className="mobile-menu button-icon" aria-label="Open navigation" onClick={() => setMobileOpen(true)}>☰</button>
          <div className="breadcrumb"><span>RMS</span><span className="breadcrumb-divider">/</span><strong>Network Operations</strong></div>
          <div className="topbar-actions"><span className="topbar-live">SECURE</span><button className="button-icon theme-toggle" aria-label="Toggle light and dark theme" onClick={toggleTheme}>{dark ? "☼" : "☾"}</button><div className="topbar-avatar">{user?.name?.slice(0, 1).toUpperCase() || "U"}</div></div>
        </header>
        <main className="page-container"><Outlet /></main>
        <footer className="app-footer"><span>RMS · Real-time Monitoring System</span><span>API v1 <i className="footer-dot" /> Secure session</span></footer>
      </div>
    </div>
  );
}

export default function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<ProtectedRoute />}>
          <Route element={<Shell />}>
            <Route index element={<Navigate to="/overview" replace />} />
            <Route path="/overview" element={<DashboardPage />} />
            <Route path="/devices" element={<DevicesPage />} />
            <Route path="/devices/:deviceId" element={<DeviceDetailPage />} />
            <Route path="/interfaces" element={<InterfacesPage />} />
            <Route path="/map" element={<Suspense fallback={<div className="state-panel"><span className="spinner" /><strong>Loading map</strong></div>}><MapPage /></Suspense>} />
            <Route path="/topology" element={<TopologyPage />} />
            <Route path="/incidents" element={<IncidentsPage />} />
            <Route path="/incidents/:incidentId" element={<IncidentDetailPage />} />
            <Route path="/demo/cascade" element={<CascadeDemoPage />} />
            <Route path="/settings" element={<FeaturePage feature="settings" />} />
            <Route path="/users" element={<FeaturePage feature="users" />} />
            <Route path="/query-performance" element={<FeaturePage feature="query-performance" />} />
            <Route path="*" element={<FeaturePage feature="not-found" />} />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  );
}
