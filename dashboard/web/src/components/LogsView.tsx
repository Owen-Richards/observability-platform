import React, { useEffect, useState, useCallback } from 'react';
import { Link } from 'react-router-dom';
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
  filters: {
    display: 'flex',
    gap: '12px',
    marginBottom: '20px',
    flexWrap: 'wrap' as const,
  },
  filterGroup: {
    display: 'flex',
    flexDirection: 'column' as const,
    gap: '4px',
  },
  label: {
    fontSize: '12px',
    color: '#888',
    textTransform: 'uppercase' as const,
  },
  input: {
    padding: '8px 12px',
    backgroundColor: '#1a1a2e',
    border: '1px solid #2a2a4a',
    borderRadius: '4px',
    color: '#e0e0e0',
    fontSize: '14px',
    minWidth: '150px',
  },
  select: {
    padding: '8px 12px',
    backgroundColor: '#1a1a2e',
    border: '1px solid #2a2a4a',
    borderRadius: '4px',
    color: '#e0e0e0',
    fontSize: '14px',
    cursor: 'pointer',
  },
  button: {
    padding: '8px 16px',
    backgroundColor: '#6366f1',
    border: 'none',
    borderRadius: '4px',
    color: '#fff',
    fontSize: '14px',
    cursor: 'pointer',
    alignSelf: 'flex-end',
  },
  logsContainer: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    border: '1px solid #2a2a4a',
    overflow: 'hidden',
  },
  logEntry: {
    padding: '12px 16px',
    borderBottom: '1px solid #2a2a4a',
    fontFamily: 'monospace',
    fontSize: '13px',
  },
  logHeader: {
    display: 'flex',
    gap: '12px',
    alignItems: 'center',
    marginBottom: '4px',
  },
  timestamp: {
    color: '#888',
    fontSize: '12px',
  },
  level: {
    padding: '2px 6px',
    borderRadius: '3px',
    fontSize: '11px',
    fontWeight: '600' as const,
    textTransform: 'uppercase' as const,
  },
  service: {
    color: '#6366f1',
    fontSize: '12px',
  },
  message: {
    color: '#e0e0e0',
    wordBreak: 'break-word' as const,
  },
  traceLink: {
    fontSize: '12px',
    color: '#6366f1',
    textDecoration: 'none',
    marginLeft: 'auto',
  },
  attributes: {
    marginTop: '8px',
    padding: '8px',
    backgroundColor: '#0f0f1a',
    borderRadius: '4px',
    fontSize: '12px',
  },
  pagination: {
    display: 'flex',
    justifyContent: 'center',
    gap: '8px',
    marginTop: '20px',
  },
  pageButton: {
    padding: '8px 16px',
    backgroundColor: '#2a2a4a',
    border: 'none',
    borderRadius: '4px',
    color: '#e0e0e0',
    cursor: 'pointer',
  },
  pageButtonDisabled: {
    opacity: 0.5,
    cursor: 'not-allowed',
  },
  count: {
    color: '#888',
    fontSize: '14px',
    marginTop: '12px',
    textAlign: 'center' as const,
  },
  expandButton: {
    background: 'none',
    border: 'none',
    color: '#6366f1',
    cursor: 'pointer',
    fontSize: '12px',
    marginTop: '4px',
  },
};

const levelColors: Record<string, { backgroundColor: string; color: string }> = {
  error: { backgroundColor: '#dc2626', color: '#fff' },
  warn: { backgroundColor: '#f59e0b', color: '#000' },
  warning: { backgroundColor: '#f59e0b', color: '#000' },
  info: { backgroundColor: '#3b82f6', color: '#fff' },
  debug: { backgroundColor: '#6b7280', color: '#fff' },
};

function LogsView() {
  const [logs, setLogs] = useState<api.LogEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [service, setService] = useState('');
  const [level, setLevel] = useState('');
  const [query, setQuery] = useState('');
  const [offset, setOffset] = useState(0);
  const [total, setTotal] = useState(0);
  const [expandedLogs, setExpandedLogs] = useState<Set<number>>(new Set());
  const limit = 50;

  const fetchLogs = useCallback(async () => {
    setLoading(true);
    try {
      const response = await api.queryLogs({
        service: service || undefined,
        level: level || undefined,
        query: query || undefined,
        limit,
        offset,
      });
      setLogs(response.logs);
      setTotal(response.count);
    } catch (error) {
      console.error('Error fetching logs:', error);
      setLogs([]);
    } finally {
      setLoading(false);
    }
  }, [service, level, query, offset]);

  useEffect(() => {
    fetchLogs();
  }, [fetchLogs]);

  const handleSearch = () => {
    setOffset(0);
    fetchLogs();
  };

  const toggleExpand = (index: number) => {
    const newExpanded = new Set(expandedLogs);
    if (newExpanded.has(index)) {
      newExpanded.delete(index);
    } else {
      newExpanded.add(index);
    }
    setExpandedLogs(newExpanded);
  };

  const formatTimestamp = (ts: string) => {
    try {
      return format(new Date(ts), 'yyyy-MM-dd HH:mm:ss.SSS');
    } catch {
      return ts;
    }
  };

  return (
    <div style={styles.container}>
      <div style={styles.header}>
        <h1 style={styles.title}>Logs</h1>
      </div>

      <div style={styles.filters}>
        <div style={styles.filterGroup}>
          <label style={styles.label}>Service</label>
          <input
            type="text"
            style={styles.input}
            placeholder="All services"
            value={service}
            onChange={(e) => setService(e.target.value)}
          />
        </div>

        <div style={styles.filterGroup}>
          <label style={styles.label}>Level</label>
          <select
            style={styles.select}
            value={level}
            onChange={(e) => setLevel(e.target.value)}
          >
            <option value="">All levels</option>
            <option value="error">Error</option>
            <option value="warn">Warning</option>
            <option value="info">Info</option>
            <option value="debug">Debug</option>
          </select>
        </div>

        <div style={styles.filterGroup}>
          <label style={styles.label}>Search</label>
          <input
            type="text"
            style={{ ...styles.input, minWidth: '300px' }}
            placeholder="Search in messages..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyPress={(e) => e.key === 'Enter' && handleSearch()}
          />
        </div>

        <button style={styles.button} onClick={handleSearch}>
          Search
        </button>
      </div>

      <div style={styles.logsContainer}>
        {loading ? (
          <div style={{ padding: '20px', textAlign: 'center', color: '#888' }}>
            Loading...
          </div>
        ) : logs.length === 0 ? (
          <div style={{ padding: '20px', textAlign: 'center', color: '#888' }}>
            No logs found
          </div>
        ) : (
          logs.map((log, index) => (
            <div key={index} style={styles.logEntry}>
              <div style={styles.logHeader}>
                <span style={styles.timestamp}>{formatTimestamp(log.timestamp)}</span>
                <span style={{ ...styles.level, ...levelColors[log.level.toLowerCase()] }}>
                  {log.level}
                </span>
                <span style={styles.service}>{log.service}</span>
                {log.trace_id && (
                  <Link to={`/traces/${log.trace_id}`} style={styles.traceLink}>
                    Trace: {log.trace_id.substring(0, 8)}...
                  </Link>
                )}
              </div>
              <div style={styles.message}>{log.message}</div>
              {log.attributes && Object.keys(log.attributes).length > 0 && (
                <>
                  <button
                    style={styles.expandButton}
                    onClick={() => toggleExpand(index)}
                  >
                    {expandedLogs.has(index) ? 'Hide attributes' : 'Show attributes'}
                  </button>
                  {expandedLogs.has(index) && (
                    <div style={styles.attributes}>
                      {Object.entries(log.attributes).map(([key, value]) => (
                        <div key={key}>
                          <span style={{ color: '#6366f1' }}>{key}</span>
                          <span style={{ color: '#888' }}>=</span>
                          <span style={{ color: '#e0e0e0' }}>{value}</span>
                        </div>
                      ))}
                    </div>
                  )}
                </>
              )}
            </div>
          ))
        )}
      </div>

      {logs.length > 0 && (
        <>
          <div style={styles.count}>
            Showing {offset + 1} - {Math.min(offset + logs.length, offset + limit)} of {total}+ logs
          </div>
          <div style={styles.pagination}>
            <button
              style={{
                ...styles.pageButton,
                ...(offset === 0 ? styles.pageButtonDisabled : {}),
              }}
              onClick={() => setOffset(Math.max(0, offset - limit))}
              disabled={offset === 0}
            >
              Previous
            </button>
            <button
              style={{
                ...styles.pageButton,
                ...(logs.length < limit ? styles.pageButtonDisabled : {}),
              }}
              onClick={() => setOffset(offset + limit)}
              disabled={logs.length < limit}
            >
              Next
            </button>
          </div>
        </>
      )}
    </div>
  );
}

export default LogsView;
