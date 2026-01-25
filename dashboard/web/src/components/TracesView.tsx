import React, { useEffect, useState, useCallback } from 'react';
import { useParams, Link, useSearchParams } from 'react-router-dom';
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
  card: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    border: '1px solid #2a2a4a',
    overflow: 'hidden',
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
  // Waterfall view styles
  waterfall: {
    padding: '20px',
  },
  waterfallHeader: {
    marginBottom: '20px',
  },
  traceId: {
    fontSize: '14px',
    color: '#888',
    marginBottom: '8px',
  },
  spanRow: {
    display: 'flex',
    alignItems: 'center',
    padding: '8px 0',
    borderBottom: '1px solid #2a2a4a',
  },
  spanInfo: {
    width: '300px',
    flexShrink: 0,
  },
  spanName: {
    fontSize: '14px',
    color: '#e0e0e0',
    marginBottom: '2px',
  },
  spanService: {
    fontSize: '12px',
    color: '#6366f1',
  },
  spanDuration: {
    fontSize: '12px',
    color: '#888',
    marginLeft: 'auto',
    marginRight: '16px',
    width: '80px',
    textAlign: 'right' as const,
  },
  waterfallBar: {
    flex: 1,
    height: '24px',
    position: 'relative' as const,
    backgroundColor: '#0f0f1a',
    borderRadius: '4px',
  },
  spanBar: {
    position: 'absolute' as const,
    height: '100%',
    borderRadius: '4px',
    minWidth: '4px',
  },
  spanDetails: {
    marginTop: '20px',
    padding: '16px',
    backgroundColor: '#0f0f1a',
    borderRadius: '8px',
  },
  detailsTitle: {
    fontSize: '14px',
    fontWeight: '600' as const,
    color: '#fff',
    marginBottom: '12px',
  },
  detailsGrid: {
    display: 'grid',
    gridTemplateColumns: 'repeat(2, 1fr)',
    gap: '12px',
  },
  detailItem: {
    fontSize: '13px',
  },
  detailLabel: {
    color: '#888',
  },
  detailValue: {
    color: '#e0e0e0',
  },
  attributes: {
    marginTop: '16px',
  },
  attrItem: {
    fontSize: '13px',
    marginBottom: '4px',
  },
  backLink: {
    display: 'inline-block',
    marginBottom: '16px',
    color: '#6366f1',
    textDecoration: 'none',
    fontSize: '14px',
  },
  noData: {
    textAlign: 'center' as const,
    color: '#888',
    padding: '40px',
  },
};

const serviceColors = [
  '#6366f1', '#ec4899', '#10b981', '#f59e0b', '#8b5cf6',
  '#06b6d4', '#f97316', '#84cc16', '#14b8a6', '#a855f7',
];

function getServiceColor(service: string, services: string[]): string {
  const index = services.indexOf(service);
  return serviceColors[index % serviceColors.length];
}

function TracesView() {
  const { traceId } = useParams<{ traceId: string }>();
  const [searchParams] = useSearchParams();
  const [traces, setTraces] = useState<api.TracesSearchResponse['traces']>([]);
  const [trace, setTrace] = useState<api.TraceResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [service, setService] = useState(searchParams.get('service') || '');
  const [operation, setOperation] = useState('');
  const [minDuration, setMinDuration] = useState('');
  const [selectedSpan, setSelectedSpan] = useState<api.Span | null>(null);

  const fetchTraces = useCallback(async () => {
    setLoading(true);
    try {
      const response = await api.searchTraces({
        service: service || undefined,
        name: operation || undefined,
        min_duration: minDuration ? parseInt(minDuration) : undefined,
        limit: 50,
      });
      setTraces(response.traces);
    } catch (error) {
      console.error('Error fetching traces:', error);
      setTraces([]);
    } finally {
      setLoading(false);
    }
  }, [service, operation, minDuration]);

  const fetchTrace = useCallback(async (id: string) => {
    setLoading(true);
    try {
      const response = await api.getTrace(id);
      setTrace(response);
      if (response.spans.length > 0) {
        setSelectedSpan(response.spans[0]);
      }
    } catch (error) {
      console.error('Error fetching trace:', error);
      setTrace(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (traceId) {
      fetchTrace(traceId);
    } else {
      fetchTraces();
    }
  }, [traceId, fetchTrace, fetchTraces]);

  const handleSearch = () => {
    fetchTraces();
  };

  const formatTimestamp = (ts: string) => {
    try {
      return format(new Date(ts), 'yyyy-MM-dd HH:mm:ss.SSS');
    } catch {
      return ts;
    }
  };

  // Trace detail view (waterfall)
  if (traceId && trace) {
    const spans = trace.spans;
    const services = [...new Set(spans.map(s => s.service))];

    // Calculate timing for waterfall
    const minTime = Math.min(...spans.map(s => new Date(s.start_time).getTime()));
    const maxTime = Math.max(...spans.map(s => new Date(s.end_time).getTime()));
    const totalDuration = maxTime - minTime;

    // Build span tree
    const spanMap = new Map(spans.map(s => [s.span_id, s]));
    const rootSpans = spans.filter(s => !s.parent_span_id || !spanMap.has(s.parent_span_id));

    function renderSpan(span: api.Span, depth: number = 0): React.ReactNode {
      const startOffset = new Date(span.start_time).getTime() - minTime;
      const leftPercent = totalDuration > 0 ? (startOffset / totalDuration) * 100 : 0;
      const widthPercent = totalDuration > 0 ? (span.duration_ms / totalDuration) * 100 : 100;
      const color = getServiceColor(span.service, services);
      const children = spans.filter(s => s.parent_span_id === span.span_id);

      return (
        <React.Fragment key={span.span_id}>
          <div
            style={{
              ...styles.spanRow,
              paddingLeft: `${depth * 20}px`,
              backgroundColor: selectedSpan?.span_id === span.span_id ? 'rgba(99, 102, 241, 0.1)' : 'transparent',
              cursor: 'pointer',
            }}
            onClick={() => setSelectedSpan(span)}
          >
            <div style={styles.spanInfo}>
              <div style={styles.spanName}>{span.name}</div>
              <div style={styles.spanService}>{span.service}</div>
            </div>
            <div style={styles.spanDuration}>{span.duration_ms}ms</div>
            <div style={styles.waterfallBar}>
              <div
                style={{
                  ...styles.spanBar,
                  left: `${leftPercent}%`,
                  width: `${Math.max(widthPercent, 0.5)}%`,
                  backgroundColor: color,
                  opacity: span.status_code >= 400 ? 1 : 0.8,
                  border: span.status_code >= 400 ? '2px solid #dc2626' : 'none',
                }}
              />
            </div>
          </div>
          {children.map(child => renderSpan(child, depth + 1))}
        </React.Fragment>
      );
    }

    return (
      <div style={styles.container}>
        <Link to="/traces" style={styles.backLink}>
          Back to Traces
        </Link>

        <div style={styles.header}>
          <h1 style={styles.title}>Trace Details</h1>
          <div style={styles.traceId}>Trace ID: {trace.trace_id}</div>
        </div>

        <div style={styles.card}>
          <div style={styles.waterfall}>
            <div style={styles.waterfallHeader}>
              <div style={{ display: 'flex', gap: '16px', flexWrap: 'wrap' }}>
                {services.map(s => (
                  <div key={s} style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <div style={{
                      width: '12px',
                      height: '12px',
                      backgroundColor: getServiceColor(s, services),
                      borderRadius: '2px',
                    }} />
                    <span style={{ color: '#888', fontSize: '12px' }}>{s}</span>
                  </div>
                ))}
              </div>
            </div>

            {rootSpans.map(span => renderSpan(span))}
          </div>
        </div>

        {selectedSpan && (
          <div style={styles.spanDetails}>
            <div style={styles.detailsTitle}>Span Details: {selectedSpan.name}</div>
            <div style={styles.detailsGrid}>
              <div style={styles.detailItem}>
                <span style={styles.detailLabel}>Service: </span>
                <span style={styles.detailValue}>{selectedSpan.service}</span>
              </div>
              <div style={styles.detailItem}>
                <span style={styles.detailLabel}>Span ID: </span>
                <span style={styles.detailValue}>{selectedSpan.span_id}</span>
              </div>
              <div style={styles.detailItem}>
                <span style={styles.detailLabel}>Start Time: </span>
                <span style={styles.detailValue}>{formatTimestamp(selectedSpan.start_time)}</span>
              </div>
              <div style={styles.detailItem}>
                <span style={styles.detailLabel}>Duration: </span>
                <span style={styles.detailValue}>{selectedSpan.duration_ms}ms</span>
              </div>
              <div style={styles.detailItem}>
                <span style={styles.detailLabel}>Status: </span>
                <span style={styles.detailValue}>
                  <span style={{
                    ...styles.badge,
                    backgroundColor: selectedSpan.status_code >= 400 ? '#dc2626' : '#22c55e',
                    color: '#fff',
                  }}>
                    {selectedSpan.status || (selectedSpan.status_code >= 400 ? 'Error' : 'OK')}
                  </span>
                </span>
              </div>
              <div style={styles.detailItem}>
                <span style={styles.detailLabel}>Status Code: </span>
                <span style={styles.detailValue}>{selectedSpan.status_code}</span>
              </div>
            </div>

            {selectedSpan.attributes && Object.keys(selectedSpan.attributes).length > 0 && (
              <div style={styles.attributes}>
                <div style={styles.detailsTitle}>Attributes</div>
                {Object.entries(selectedSpan.attributes).map(([key, value]) => (
                  <div key={key} style={styles.attrItem}>
                    <span style={styles.detailLabel}>{key}: </span>
                    <span style={styles.detailValue}>{value}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </div>
    );
  }

  // Trace list view
  return (
    <div style={styles.container}>
      <div style={styles.header}>
        <h1 style={styles.title}>Traces</h1>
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
          <label style={styles.label}>Operation</label>
          <input
            type="text"
            style={styles.input}
            placeholder="Any operation"
            value={operation}
            onChange={(e) => setOperation(e.target.value)}
          />
        </div>

        <div style={styles.filterGroup}>
          <label style={styles.label}>Min Duration (ms)</label>
          <input
            type="number"
            style={styles.input}
            placeholder="0"
            value={minDuration}
            onChange={(e) => setMinDuration(e.target.value)}
          />
        </div>

        <button style={styles.button} onClick={handleSearch}>
          Search
        </button>
      </div>

      <div style={styles.card}>
        {loading ? (
          <div style={styles.noData}>Loading...</div>
        ) : traces.length === 0 ? (
          <div style={styles.noData}>No traces found</div>
        ) : (
          <table style={styles.table}>
            <thead>
              <tr>
                <th style={styles.th}>Trace ID</th>
                <th style={styles.th}>Service</th>
                <th style={styles.th}>Operation</th>
                <th style={styles.th}>Duration</th>
                <th style={styles.th}>Status</th>
                <th style={styles.th}>Time</th>
              </tr>
            </thead>
            <tbody>
              {traces.map(t => (
                <tr key={t.trace_id}>
                  <td style={styles.td}>
                    <Link to={`/traces/${t.trace_id}`} style={styles.link}>
                      {t.trace_id.substring(0, 16)}...
                    </Link>
                  </td>
                  <td style={styles.td}>{t.service}</td>
                  <td style={styles.td}>{t.root_span}</td>
                  <td style={styles.td}>{t.duration_ms}ms</td>
                  <td style={styles.td}>
                    <span style={{
                      ...styles.badge,
                      backgroundColor: t.status_code >= 400 ? '#dc2626' : '#22c55e',
                      color: '#fff',
                    }}>
                      {t.status_code >= 400 ? 'Error' : 'OK'}
                    </span>
                  </td>
                  <td style={styles.td}>{formatTimestamp(t.start_time)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

export default TracesView;
