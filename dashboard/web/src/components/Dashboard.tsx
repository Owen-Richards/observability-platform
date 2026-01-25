import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import * as api from '../api';

const styles = {
  container: {
    maxWidth: '1400px',
  },
  header: {
    marginBottom: '24px',
  },
  title: {
    fontSize: '24px',
    fontWeight: 'bold' as const,
    color: '#fff',
    marginBottom: '8px',
  },
  subtitle: {
    color: '#888',
  },
  grid: {
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))',
    gap: '20px',
    marginBottom: '24px',
  },
  card: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    padding: '20px',
    border: '1px solid #2a2a4a',
  },
  cardTitle: {
    fontSize: '14px',
    color: '#888',
    marginBottom: '8px',
    textTransform: 'uppercase' as const,
    letterSpacing: '0.5px',
  },
  cardValue: {
    fontSize: '32px',
    fontWeight: 'bold' as const,
    color: '#fff',
  },
  cardSubtext: {
    fontSize: '12px',
    color: '#666',
    marginTop: '4px',
  },
  section: {
    marginBottom: '24px',
  },
  sectionTitle: {
    fontSize: '18px',
    fontWeight: '600' as const,
    color: '#fff',
    marginBottom: '16px',
  },
  table: {
    width: '100%',
    borderCollapse: 'collapse' as const,
  },
  th: {
    textAlign: 'left' as const,
    padding: '12px',
    borderBottom: '1px solid #2a2a4a',
    color: '#888',
    fontSize: '12px',
    textTransform: 'uppercase' as const,
  },
  td: {
    padding: '12px',
    borderBottom: '1px solid #1a1a2e',
    color: '#e0e0e0',
  },
  link: {
    color: '#6366f1',
    textDecoration: 'none',
  },
  badge: {
    display: 'inline-block',
    padding: '2px 8px',
    borderRadius: '4px',
    fontSize: '12px',
    fontWeight: '500' as const,
  },
  alertCard: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    padding: '16px',
    border: '1px solid #2a2a4a',
    marginBottom: '12px',
  },
  alertHeader: {
    display: 'flex',
    justifyContent: 'space-between',
    alignItems: 'center',
    marginBottom: '8px',
  },
  alertName: {
    fontWeight: '600' as const,
    color: '#fff',
  },
  alertMessage: {
    color: '#888',
    fontSize: '14px',
  },
};

function Dashboard() {
  const [services, setServices] = useState<api.Service[]>([]);
  const [alerts, setAlerts] = useState<api.Alert[]>([]);
  const [recentTraces, setRecentTraces] = useState<api.TracesSearchResponse['traces']>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    async function fetchData() {
      try {
        const [servicesRes, alertsRes, tracesRes] = await Promise.all([
          api.listServices().catch(() => ({ services: [] })),
          api.getAlerts().catch(() => ({ alerts: [], count: 0 })),
          api.searchTraces({ limit: 5 }).catch(() => ({ traces: [], count: 0 })),
        ]);
        setServices(servicesRes.services);
        setAlerts(alertsRes.alerts);
        setRecentTraces(tracesRes.traces);
      } catch (error) {
        console.error('Error fetching dashboard data:', error);
      } finally {
        setLoading(false);
      }
    }

    fetchData();
    const interval = setInterval(fetchData, 30000);
    return () => clearInterval(interval);
  }, []);

  const firingAlerts = alerts.filter(a => a.status === 'firing');
  const totalSpans = services.reduce((sum, s) => sum + s.span_count, 0);
  const avgLatency = services.length > 0
    ? services.reduce((sum, s) => sum + s.avg_duration_ms, 0) / services.length
    : 0;

  const getSeverityColor = (severity: string) => {
    switch (severity) {
      case 'critical': return { backgroundColor: '#dc2626', color: '#fff' };
      case 'warning': return { backgroundColor: '#f59e0b', color: '#000' };
      default: return { backgroundColor: '#3b82f6', color: '#fff' };
    }
  };

  const getStatusColor = (status: string) => {
    if (status === 'firing') return { backgroundColor: '#dc2626', color: '#fff' };
    return { backgroundColor: '#22c55e', color: '#fff' };
  };

  if (loading) {
    return <div style={styles.container}>Loading...</div>;
  }

  return (
    <div style={styles.container}>
      <div style={styles.header}>
        <h1 style={styles.title}>Dashboard</h1>
        <p style={styles.subtitle}>Overview of your observability data</p>
      </div>

      {/* Stats Grid */}
      <div style={styles.grid}>
        <div style={styles.card}>
          <div style={styles.cardTitle}>Services</div>
          <div style={styles.cardValue}>{services.length}</div>
          <div style={styles.cardSubtext}>Active in last hour</div>
        </div>
        <div style={styles.card}>
          <div style={styles.cardTitle}>Total Spans</div>
          <div style={styles.cardValue}>{totalSpans.toLocaleString()}</div>
          <div style={styles.cardSubtext}>Last hour</div>
        </div>
        <div style={styles.card}>
          <div style={styles.cardTitle}>Avg Latency</div>
          <div style={styles.cardValue}>{avgLatency.toFixed(1)}ms</div>
          <div style={styles.cardSubtext}>Across all services</div>
        </div>
        <div style={styles.card}>
          <div style={styles.cardTitle}>Active Alerts</div>
          <div style={{ ...styles.cardValue, color: firingAlerts.length > 0 ? '#dc2626' : '#22c55e' }}>
            {firingAlerts.length}
          </div>
          <div style={styles.cardSubtext}>
            {firingAlerts.length === 0 ? 'All systems operational' : 'Requires attention'}
          </div>
        </div>
      </div>

      {/* Active Alerts */}
      {firingAlerts.length > 0 && (
        <div style={styles.section}>
          <h2 style={styles.sectionTitle}>Active Alerts</h2>
          {firingAlerts.map(alert => (
            <div key={alert.id} style={styles.alertCard}>
              <div style={styles.alertHeader}>
                <span style={styles.alertName}>{alert.rule_name}</span>
                <div>
                  <span style={{ ...styles.badge, ...getSeverityColor(alert.severity), marginRight: '8px' }}>
                    {alert.severity}
                  </span>
                  <span style={{ ...styles.badge, ...getStatusColor(alert.status) }}>
                    {alert.status}
                  </span>
                </div>
              </div>
              <div style={styles.alertMessage}>{alert.message}</div>
            </div>
          ))}
        </div>
      )}

      {/* Services Table */}
      <div style={styles.section}>
        <h2 style={styles.sectionTitle}>Services</h2>
        <div style={styles.card}>
          <table style={styles.table}>
            <thead>
              <tr>
                <th style={styles.th}>Service</th>
                <th style={styles.th}>Spans</th>
                <th style={styles.th}>Avg Latency</th>
              </tr>
            </thead>
            <tbody>
              {services.map(service => (
                <tr key={service.name}>
                  <td style={styles.td}>
                    <Link to={`/traces?service=${service.name}`} style={styles.link}>
                      {service.name}
                    </Link>
                  </td>
                  <td style={styles.td}>{service.span_count.toLocaleString()}</td>
                  <td style={styles.td}>{service.avg_duration_ms.toFixed(2)}ms</td>
                </tr>
              ))}
              {services.length === 0 && (
                <tr>
                  <td style={styles.td} colSpan={3}>No services found</td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Recent Traces */}
      <div style={styles.section}>
        <h2 style={styles.sectionTitle}>Recent Traces</h2>
        <div style={styles.card}>
          <table style={styles.table}>
            <thead>
              <tr>
                <th style={styles.th}>Trace ID</th>
                <th style={styles.th}>Service</th>
                <th style={styles.th}>Operation</th>
                <th style={styles.th}>Duration</th>
                <th style={styles.th}>Status</th>
              </tr>
            </thead>
            <tbody>
              {recentTraces.map(trace => (
                <tr key={trace.trace_id}>
                  <td style={styles.td}>
                    <Link to={`/traces/${trace.trace_id}`} style={styles.link}>
                      {trace.trace_id.substring(0, 16)}...
                    </Link>
                  </td>
                  <td style={styles.td}>{trace.service}</td>
                  <td style={styles.td}>{trace.root_span}</td>
                  <td style={styles.td}>{trace.duration_ms}ms</td>
                  <td style={styles.td}>
                    <span style={{
                      ...styles.badge,
                      backgroundColor: trace.status_code >= 400 ? '#dc2626' : '#22c55e',
                      color: '#fff',
                    }}>
                      {trace.status_code >= 400 ? 'Error' : 'OK'}
                    </span>
                  </td>
                </tr>
              ))}
              {recentTraces.length === 0 && (
                <tr>
                  <td style={styles.td} colSpan={5}>No traces found</td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

export default Dashboard;
