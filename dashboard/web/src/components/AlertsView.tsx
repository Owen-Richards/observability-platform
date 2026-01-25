import React, { useEffect, useState } from 'react';
import * as api from '../api';
import { format } from 'date-fns';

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
  tabs: {
    display: 'flex',
    gap: '8px',
    marginBottom: '20px',
  },
  tab: {
    padding: '10px 20px',
    backgroundColor: '#2a2a4a',
    border: 'none',
    borderRadius: '4px',
    color: '#e0e0e0',
    fontSize: '14px',
    cursor: 'pointer',
  },
  tabActive: {
    backgroundColor: '#6366f1',
  },
  card: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    border: '1px solid #2a2a4a',
    marginBottom: '16px',
    overflow: 'hidden',
  },
  alertCard: {
    padding: '16px 20px',
    borderBottom: '1px solid #2a2a4a',
  },
  alertHeader: {
    display: 'flex',
    justifyContent: 'space-between',
    alignItems: 'flex-start',
    marginBottom: '8px',
  },
  alertTitle: {
    display: 'flex',
    alignItems: 'center',
    gap: '12px',
  },
  alertName: {
    fontSize: '16px',
    fontWeight: '600' as const,
    color: '#fff',
  },
  badge: {
    display: 'inline-block',
    padding: '2px 8px',
    borderRadius: '4px',
    fontSize: '11px',
    fontWeight: '600' as const,
    textTransform: 'uppercase' as const,
  },
  alertMessage: {
    color: '#888',
    fontSize: '14px',
    marginBottom: '8px',
  },
  alertMeta: {
    display: 'flex',
    gap: '24px',
    fontSize: '12px',
    color: '#666',
  },
  metaItem: {
    display: 'flex',
    gap: '4px',
  },
  metaLabel: {
    color: '#888',
  },
  table: {
    width: '100%',
    borderCollapse: 'collapse' as const,
  },
  th: {
    textAlign: 'left' as const,
    padding: '12px 16px',
    borderBottom: '1px solid #2a2a4a',
    color: '#888',
    fontSize: '12px',
    textTransform: 'uppercase' as const,
  },
  td: {
    padding: '12px 16px',
    borderBottom: '1px solid #2a2a4a',
    color: '#e0e0e0',
    fontSize: '14px',
  },
  noData: {
    textAlign: 'center' as const,
    color: '#888',
    padding: '40px',
  },
  stats: {
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))',
    gap: '16px',
    marginBottom: '24px',
  },
  statCard: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    border: '1px solid #2a2a4a',
    padding: '20px',
  },
  statLabel: {
    fontSize: '12px',
    color: '#888',
    textTransform: 'uppercase' as const,
    marginBottom: '8px',
  },
  statValue: {
    fontSize: '28px',
    fontWeight: 'bold' as const,
    color: '#fff',
  },
  button: {
    padding: '8px 16px',
    backgroundColor: '#6366f1',
    border: 'none',
    borderRadius: '4px',
    color: '#fff',
    fontSize: '14px',
    cursor: 'pointer',
    marginLeft: 'auto',
  },
  deleteButton: {
    padding: '4px 12px',
    backgroundColor: 'transparent',
    border: '1px solid #dc2626',
    borderRadius: '4px',
    color: '#dc2626',
    fontSize: '12px',
    cursor: 'pointer',
  },
};

const severityColors: Record<string, { backgroundColor: string; color: string }> = {
  critical: { backgroundColor: '#dc2626', color: '#fff' },
  warning: { backgroundColor: '#f59e0b', color: '#000' },
  info: { backgroundColor: '#3b82f6', color: '#fff' },
};

const statusColors: Record<string, { backgroundColor: string; color: string }> = {
  firing: { backgroundColor: '#dc2626', color: '#fff' },
  resolved: { backgroundColor: '#22c55e', color: '#fff' },
};

function AlertsView() {
  const [activeTab, setActiveTab] = useState<'alerts' | 'rules'>('alerts');
  const [alerts, setAlerts] = useState<api.Alert[]>([]);
  const [rules, setRules] = useState<api.AlertRule[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    async function fetchData() {
      setLoading(true);
      try {
        if (activeTab === 'alerts') {
          const response = await api.getAlerts();
          setAlerts(response.alerts);
        } else {
          const response = await api.getAlertRules();
          setRules(response.rules);
        }
      } catch (error) {
        console.error('Error fetching data:', error);
        // Demo data
        if (activeTab === 'alerts') {
          setAlerts([
            {
              id: '1',
              rule_id: 'r1',
              rule_name: 'High Error Rate',
              severity: 'critical',
              status: 'firing',
              message: 'Error rate exceeded 5% threshold: current value 7.2%',
              value: 7.2,
              threshold: 5,
              labels: { service: 'payment-service' },
              fired_at: new Date(Date.now() - 1800000).toISOString(),
            },
            {
              id: '2',
              rule_id: 'r2',
              rule_name: 'High Latency P95',
              severity: 'warning',
              status: 'firing',
              message: 'P95 latency exceeded 1000ms threshold: current value 1250ms',
              value: 1250,
              threshold: 1000,
              labels: { service: 'order-service' },
              fired_at: new Date(Date.now() - 3600000).toISOString(),
            },
            {
              id: '3',
              rule_id: 'r3',
              rule_name: 'Database Connection Pool',
              severity: 'warning',
              status: 'resolved',
              message: 'Connection pool usage exceeded 80%',
              value: 65,
              threshold: 80,
              labels: { service: 'user-service' },
              fired_at: new Date(Date.now() - 7200000).toISOString(),
              resolved_at: new Date(Date.now() - 5400000).toISOString(),
            },
          ]);
        } else {
          setRules([
            {
              id: 'r1',
              name: 'High Error Rate',
              type: 'trace',
              query: 'countIf(status_code >= 500) * 100.0 / count()',
              condition: { operator: 'gt', threshold: 5 },
              severity: 'critical',
              interval: 60000,
              labels: { category: 'availability' },
              enabled: true,
            },
            {
              id: 'r2',
              name: 'High Latency P95',
              type: 'trace',
              query: 'quantile(0.95)(duration_ms)',
              condition: { operator: 'gt', threshold: 1000 },
              severity: 'warning',
              interval: 60000,
              labels: { category: 'performance' },
              enabled: true,
            },
            {
              id: 'r3',
              name: 'Error Log Spike',
              type: 'log',
              query: "level = 'error'",
              condition: { operator: 'gt', threshold: 100 },
              severity: 'warning',
              interval: 60000,
              labels: { category: 'errors' },
              enabled: true,
            },
          ]);
        }
      } finally {
        setLoading(false);
      }
    }
    fetchData();

    const interval = setInterval(fetchData, 30000);
    return () => clearInterval(interval);
  }, [activeTab]);

  const firingAlerts = alerts.filter(a => a.status === 'firing');
  const resolvedAlerts = alerts.filter(a => a.status === 'resolved');

  const formatTime = (ts: string) => {
    try {
      return format(new Date(ts), 'MMM d, yyyy HH:mm:ss');
    } catch {
      return ts;
    }
  };

  const formatDuration = (start: string, end?: string) => {
    const startTime = new Date(start).getTime();
    const endTime = end ? new Date(end).getTime() : Date.now();
    const duration = endTime - startTime;

    const hours = Math.floor(duration / 3600000);
    const minutes = Math.floor((duration % 3600000) / 60000);

    if (hours > 0) {
      return `${hours}h ${minutes}m`;
    }
    return `${minutes}m`;
  };

  return (
    <div style={styles.container}>
      <div style={styles.header}>
        <h1 style={styles.title}>Alerts</h1>
      </div>

      {/* Stats */}
      <div style={styles.stats}>
        <div style={styles.statCard}>
          <div style={styles.statLabel}>Firing Alerts</div>
          <div style={{ ...styles.statValue, color: firingAlerts.length > 0 ? '#dc2626' : '#22c55e' }}>
            {firingAlerts.length}
          </div>
        </div>
        <div style={styles.statCard}>
          <div style={styles.statLabel}>Resolved (24h)</div>
          <div style={styles.statValue}>{resolvedAlerts.length}</div>
        </div>
        <div style={styles.statCard}>
          <div style={styles.statLabel}>Active Rules</div>
          <div style={styles.statValue}>{rules.filter(r => r.enabled).length}</div>
        </div>
      </div>

      {/* Tabs */}
      <div style={styles.tabs}>
        <button
          style={{ ...styles.tab, ...(activeTab === 'alerts' ? styles.tabActive : {}) }}
          onClick={() => setActiveTab('alerts')}
        >
          Active Alerts
        </button>
        <button
          style={{ ...styles.tab, ...(activeTab === 'rules' ? styles.tabActive : {}) }}
          onClick={() => setActiveTab('rules')}
        >
          Alert Rules
        </button>
      </div>

      {loading ? (
        <div style={styles.noData}>Loading...</div>
      ) : activeTab === 'alerts' ? (
        <div>
          {alerts.length === 0 ? (
            <div style={styles.card}>
              <div style={styles.noData}>No alerts found</div>
            </div>
          ) : (
            <div style={styles.card}>
              {alerts.map(alert => (
                <div key={alert.id} style={styles.alertCard}>
                  <div style={styles.alertHeader}>
                    <div style={styles.alertTitle}>
                      <span style={styles.alertName}>{alert.rule_name}</span>
                      <span style={{ ...styles.badge, ...severityColors[alert.severity] }}>
                        {alert.severity}
                      </span>
                      <span style={{ ...styles.badge, ...statusColors[alert.status] }}>
                        {alert.status}
                      </span>
                    </div>
                  </div>
                  <div style={styles.alertMessage}>{alert.message}</div>
                  <div style={styles.alertMeta}>
                    <div style={styles.metaItem}>
                      <span style={styles.metaLabel}>Service:</span>
                      <span>{alert.labels.service || 'N/A'}</span>
                    </div>
                    <div style={styles.metaItem}>
                      <span style={styles.metaLabel}>Value:</span>
                      <span>{alert.value.toFixed(2)}</span>
                    </div>
                    <div style={styles.metaItem}>
                      <span style={styles.metaLabel}>Threshold:</span>
                      <span>{alert.threshold}</span>
                    </div>
                    <div style={styles.metaItem}>
                      <span style={styles.metaLabel}>Fired:</span>
                      <span>{formatTime(alert.fired_at)}</span>
                    </div>
                    <div style={styles.metaItem}>
                      <span style={styles.metaLabel}>Duration:</span>
                      <span>{formatDuration(alert.fired_at, alert.resolved_at)}</span>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      ) : (
        <div style={styles.card}>
          {rules.length === 0 ? (
            <div style={styles.noData}>No alert rules configured</div>
          ) : (
            <table style={styles.table}>
              <thead>
                <tr>
                  <th style={styles.th}>Rule Name</th>
                  <th style={styles.th}>Type</th>
                  <th style={styles.th}>Condition</th>
                  <th style={styles.th}>Severity</th>
                  <th style={styles.th}>Status</th>
                  <th style={styles.th}>Actions</th>
                </tr>
              </thead>
              <tbody>
                {rules.map(rule => (
                  <tr key={rule.id}>
                    <td style={styles.td}>{rule.name}</td>
                    <td style={styles.td}>
                      <span style={{
                        ...styles.badge,
                        backgroundColor: '#2a2a4a',
                        color: '#e0e0e0',
                      }}>
                        {rule.type}
                      </span>
                    </td>
                    <td style={styles.td}>
                      <code style={{ color: '#6366f1' }}>
                        {rule.condition.operator} {rule.condition.threshold}
                      </code>
                    </td>
                    <td style={styles.td}>
                      <span style={{ ...styles.badge, ...severityColors[rule.severity] }}>
                        {rule.severity}
                      </span>
                    </td>
                    <td style={styles.td}>
                      <span style={{
                        ...styles.badge,
                        backgroundColor: rule.enabled ? '#22c55e' : '#666',
                        color: '#fff',
                      }}>
                        {rule.enabled ? 'Enabled' : 'Disabled'}
                      </span>
                    </td>
                    <td style={styles.td}>
                      <button style={styles.deleteButton}>Delete</button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      )}
    </div>
  );
}

export default AlertsView;
