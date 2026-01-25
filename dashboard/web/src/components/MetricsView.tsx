import React, { useEffect, useState, useRef, useCallback } from 'react';
import * as d3 from 'd3';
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
  controls: {
    display: 'flex',
    gap: '12px',
    marginBottom: '20px',
    flexWrap: 'wrap' as const,
    alignItems: 'flex-end',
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
  select: {
    padding: '8px 12px',
    backgroundColor: '#1a1a2e',
    border: '1px solid #2a2a4a',
    borderRadius: '4px',
    color: '#e0e0e0',
    fontSize: '14px',
    cursor: 'pointer',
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
  },
  chartContainer: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    border: '1px solid #2a2a4a',
    padding: '20px',
    marginBottom: '20px',
  },
  chartTitle: {
    fontSize: '16px',
    fontWeight: '600' as const,
    color: '#fff',
    marginBottom: '16px',
  },
  metricsList: {
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fill, minmax(250px, 1fr))',
    gap: '12px',
    marginBottom: '24px',
  },
  metricCard: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    border: '1px solid #2a2a4a',
    padding: '16px',
    cursor: 'pointer',
    transition: 'border-color 0.2s',
  },
  metricCardSelected: {
    borderColor: '#6366f1',
  },
  metricName: {
    fontSize: '14px',
    color: '#e0e0e0',
    wordBreak: 'break-all' as const,
  },
  noData: {
    textAlign: 'center' as const,
    color: '#888',
    padding: '40px',
  },
  timeRanges: {
    display: 'flex',
    gap: '8px',
  },
  timeButton: {
    padding: '6px 12px',
    backgroundColor: '#2a2a4a',
    border: 'none',
    borderRadius: '4px',
    color: '#e0e0e0',
    fontSize: '12px',
    cursor: 'pointer',
  },
  timeButtonActive: {
    backgroundColor: '#6366f1',
  },
};

interface TimeRange {
  label: string;
  duration: number; // in minutes
  step: string;
}

const timeRanges: TimeRange[] = [
  { label: '15m', duration: 15, step: '1m' },
  { label: '1h', duration: 60, step: '1m' },
  { label: '6h', duration: 360, step: '5m' },
  { label: '24h', duration: 1440, step: '15m' },
  { label: '7d', duration: 10080, step: '1h' },
];

function MetricsView() {
  const [metrics, setMetrics] = useState<string[]>([]);
  const [selectedMetric, setSelectedMetric] = useState<string>('');
  const [metricData, setMetricData] = useState<api.MetricDataPoint[]>([]);
  const [loading, setLoading] = useState(true);
  const [chartLoading, setChartLoading] = useState(false);
  const [aggregator, setAggregator] = useState('avg');
  const [timeRange, setTimeRange] = useState<TimeRange>(timeRanges[1]); // 1h default
  const chartRef = useRef<SVGSVGElement>(null);

  // Fetch list of metrics
  useEffect(() => {
    async function fetchMetrics() {
      try {
        const response = await api.listMetrics();
        setMetrics(response.metrics);
        if (response.metrics.length > 0 && !selectedMetric) {
          setSelectedMetric(response.metrics[0]);
        }
      } catch (error) {
        console.error('Error fetching metrics:', error);
      } finally {
        setLoading(false);
      }
    }
    fetchMetrics();
  }, [selectedMetric]);

  // Fetch metric data when selection changes
  const fetchMetricData = useCallback(async () => {
    if (!selectedMetric) return;

    setChartLoading(true);
    try {
      const end = new Date();
      const start = new Date(end.getTime() - timeRange.duration * 60 * 1000);

      const response = await api.queryMetrics({
        name: selectedMetric,
        start: start.toISOString(),
        end: end.toISOString(),
        step: timeRange.step,
        aggregator,
      });
      setMetricData(response.data);
    } catch (error) {
      console.error('Error fetching metric data:', error);
      setMetricData([]);
    } finally {
      setChartLoading(false);
    }
  }, [selectedMetric, aggregator, timeRange]);

  useEffect(() => {
    fetchMetricData();
  }, [fetchMetricData]);

  // Draw chart with D3
  useEffect(() => {
    if (!chartRef.current || metricData.length === 0) return;

    const svg = d3.select(chartRef.current);
    svg.selectAll('*').remove();

    const margin = { top: 20, right: 30, bottom: 40, left: 60 };
    const width = chartRef.current.clientWidth - margin.left - margin.right;
    const height = 300 - margin.top - margin.bottom;

    const g = svg
      .attr('width', width + margin.left + margin.right)
      .attr('height', height + margin.top + margin.bottom)
      .append('g')
      .attr('transform', `translate(${margin.left},${margin.top})`);

    const data = metricData.map(d => ({
      timestamp: new Date(d.timestamp),
      value: d.value,
    }));

    const x = d3.scaleTime()
      .domain(d3.extent(data, d => d.timestamp) as [Date, Date])
      .range([0, width]);

    const y = d3.scaleLinear()
      .domain([0, d3.max(data, d => d.value) || 1])
      .nice()
      .range([height, 0]);

    // Grid lines
    g.append('g')
      .attr('class', 'grid')
      .attr('transform', `translate(0,${height})`)
      .call(d3.axisBottom(x).ticks(5).tickSize(-height).tickFormat(() => ''))
      .selectAll('line')
      .attr('stroke', '#2a2a4a');

    g.append('g')
      .attr('class', 'grid')
      .call(d3.axisLeft(y).ticks(5).tickSize(-width).tickFormat(() => ''))
      .selectAll('line')
      .attr('stroke', '#2a2a4a');

    // X axis
    g.append('g')
      .attr('transform', `translate(0,${height})`)
      .call(d3.axisBottom(x).ticks(5))
      .selectAll('text')
      .attr('fill', '#888');

    // Y axis
    g.append('g')
      .call(d3.axisLeft(y).ticks(5))
      .selectAll('text')
      .attr('fill', '#888');

    // Line
    const line = d3.line<{ timestamp: Date; value: number }>()
      .x(d => x(d.timestamp))
      .y(d => y(d.value))
      .curve(d3.curveMonotoneX);

    g.append('path')
      .datum(data)
      .attr('fill', 'none')
      .attr('stroke', '#6366f1')
      .attr('stroke-width', 2)
      .attr('d', line);

    // Area
    const area = d3.area<{ timestamp: Date; value: number }>()
      .x(d => x(d.timestamp))
      .y0(height)
      .y1(d => y(d.value))
      .curve(d3.curveMonotoneX);

    g.append('path')
      .datum(data)
      .attr('fill', 'rgba(99, 102, 241, 0.1)')
      .attr('d', area);

    // Dots
    g.selectAll('.dot')
      .data(data)
      .enter()
      .append('circle')
      .attr('class', 'dot')
      .attr('cx', d => x(d.timestamp))
      .attr('cy', d => y(d.value))
      .attr('r', 3)
      .attr('fill', '#6366f1');

    // Tooltip
    const tooltip = d3.select('body').append('div')
      .attr('class', 'metric-tooltip')
      .style('position', 'absolute')
      .style('background', '#1a1a2e')
      .style('border', '1px solid #2a2a4a')
      .style('border-radius', '4px')
      .style('padding', '8px')
      .style('color', '#e0e0e0')
      .style('font-size', '12px')
      .style('pointer-events', 'none')
      .style('opacity', 0);

    g.selectAll('.dot')
      .on('mouseover', (event, d: any) => {
        tooltip.transition().duration(200).style('opacity', 1);
        tooltip.html(`
          <div><strong>Value:</strong> ${d.value.toFixed(4)}</div>
          <div><strong>Time:</strong> ${d.timestamp.toLocaleString()}</div>
        `)
          .style('left', (event.pageX + 10) + 'px')
          .style('top', (event.pageY - 10) + 'px');
      })
      .on('mouseout', () => {
        tooltip.transition().duration(500).style('opacity', 0);
      });

    return () => {
      d3.selectAll('.metric-tooltip').remove();
    };
  }, [metricData]);

  if (loading) {
    return <div style={styles.container}>Loading...</div>;
  }

  return (
    <div style={styles.container}>
      <div style={styles.header}>
        <h1 style={styles.title}>Metrics</h1>
      </div>

      <div style={styles.controls}>
        <div style={styles.filterGroup}>
          <label style={styles.label}>Metric</label>
          <select
            style={{ ...styles.select, minWidth: '300px' }}
            value={selectedMetric}
            onChange={(e) => setSelectedMetric(e.target.value)}
          >
            {metrics.map(m => (
              <option key={m} value={m}>{m}</option>
            ))}
          </select>
        </div>

        <div style={styles.filterGroup}>
          <label style={styles.label}>Aggregation</label>
          <select
            style={styles.select}
            value={aggregator}
            onChange={(e) => setAggregator(e.target.value)}
          >
            <option value="avg">Average</option>
            <option value="sum">Sum</option>
            <option value="min">Minimum</option>
            <option value="max">Maximum</option>
            <option value="count">Count</option>
          </select>
        </div>

        <div style={styles.filterGroup}>
          <label style={styles.label}>Time Range</label>
          <div style={styles.timeRanges}>
            {timeRanges.map(tr => (
              <button
                key={tr.label}
                style={{
                  ...styles.timeButton,
                  ...(timeRange.label === tr.label ? styles.timeButtonActive : {}),
                }}
                onClick={() => setTimeRange(tr)}
              >
                {tr.label}
              </button>
            ))}
          </div>
        </div>

        <button style={styles.button} onClick={fetchMetricData}>
          Refresh
        </button>
      </div>

      <div style={styles.chartContainer}>
        <div style={styles.chartTitle}>
          {selectedMetric} ({aggregator})
        </div>
        {chartLoading ? (
          <div style={styles.noData}>Loading chart...</div>
        ) : metricData.length === 0 ? (
          <div style={styles.noData}>No data available for this metric</div>
        ) : (
          <svg ref={chartRef} style={{ width: '100%', height: '300px' }} />
        )}
      </div>

      <div style={styles.chartTitle}>Available Metrics</div>
      <div style={styles.metricsList}>
        {metrics.map(m => (
          <div
            key={m}
            style={{
              ...styles.metricCard,
              ...(selectedMetric === m ? styles.metricCardSelected : {}),
            }}
            onClick={() => setSelectedMetric(m)}
          >
            <div style={styles.metricName}>{m}</div>
          </div>
        ))}
        {metrics.length === 0 && (
          <div style={styles.noData}>No metrics available</div>
        )}
      </div>
    </div>
  );
}

export default MetricsView;
