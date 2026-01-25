import React from 'react';
import { BrowserRouter as Router, Routes, Route, Link, useLocation } from 'react-router-dom';
import LogsView from './components/LogsView';
import MetricsView from './components/MetricsView';
import TracesView from './components/TracesView';
import ServiceMap from './components/ServiceMap';
import AlertsView from './components/AlertsView';
import Dashboard from './components/Dashboard';

const styles = {
  app: {
    display: 'flex',
    minHeight: '100vh',
    backgroundColor: '#0f0f1a',
  },
  sidebar: {
    width: '240px',
    backgroundColor: '#1a1a2e',
    padding: '20px 0',
    borderRight: '1px solid #2a2a4a',
  },
  logo: {
    padding: '0 20px 20px',
    borderBottom: '1px solid #2a2a4a',
    marginBottom: '20px',
  },
  logoText: {
    fontSize: '18px',
    fontWeight: 'bold' as const,
    color: '#6366f1',
    textDecoration: 'none',
  },
  logoSubtext: {
    fontSize: '12px',
    color: '#888',
    marginTop: '4px',
  },
  nav: {
    listStyle: 'none',
    padding: 0,
    margin: 0,
  },
  navItem: {
    margin: '4px 0',
  },
  navLink: {
    display: 'flex',
    alignItems: 'center',
    padding: '12px 20px',
    color: '#a0a0a0',
    textDecoration: 'none',
    transition: 'all 0.2s',
    borderLeft: '3px solid transparent',
  },
  navLinkActive: {
    color: '#6366f1',
    backgroundColor: 'rgba(99, 102, 241, 0.1)',
    borderLeftColor: '#6366f1',
  },
  navIcon: {
    marginRight: '12px',
    fontSize: '18px',
  },
  main: {
    flex: 1,
    padding: '20px',
    overflow: 'auto',
  },
};

function NavItem({ to, icon, label }: { to: string; icon: string; label: string }) {
  const location = useLocation();
  const isActive = location.pathname === to || (to !== '/' && location.pathname.startsWith(to));

  return (
    <li style={styles.navItem}>
      <Link
        to={to}
        style={{
          ...styles.navLink,
          ...(isActive ? styles.navLinkActive : {}),
        }}
      >
        <span style={styles.navIcon}>{icon}</span>
        {label}
      </Link>
    </li>
  );
}

function App() {
  return (
    <Router>
      <div style={styles.app}>
        <aside style={styles.sidebar}>
          <div style={styles.logo}>
            <Link to="/" style={styles.logoText}>
              Observability
            </Link>
            <div style={styles.logoSubtext}>Lightweight Platform</div>
          </div>
          <nav>
            <ul style={styles.nav}>
              <NavItem to="/" icon="[D]" label="Dashboard" />
              <NavItem to="/logs" icon="[L]" label="Logs" />
              <NavItem to="/metrics" icon="[M]" label="Metrics" />
              <NavItem to="/traces" icon="[T]" label="Traces" />
              <NavItem to="/services" icon="[S]" label="Service Map" />
              <NavItem to="/alerts" icon="[!]" label="Alerts" />
            </ul>
          </nav>
        </aside>
        <main style={styles.main}>
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route path="/logs" element={<LogsView />} />
            <Route path="/metrics" element={<MetricsView />} />
            <Route path="/traces" element={<TracesView />} />
            <Route path="/traces/:traceId" element={<TracesView />} />
            <Route path="/services" element={<ServiceMap />} />
            <Route path="/alerts" element={<AlertsView />} />
          </Routes>
        </main>
      </div>
    </Router>
  );
}

export default App;
