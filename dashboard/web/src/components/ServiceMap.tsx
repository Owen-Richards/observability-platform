import React, { useEffect, useRef, useState } from 'react';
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
  subtitle: {
    color: '#888',
    fontSize: '14px',
  },
  card: {
    backgroundColor: '#1a1a2e',
    borderRadius: '8px',
    border: '1px solid #2a2a4a',
    padding: '20px',
    marginBottom: '20px',
  },
  mapContainer: {
    width: '100%',
    height: '500px',
    position: 'relative' as const,
  },
  legend: {
    display: 'flex',
    gap: '24px',
    marginTop: '16px',
    flexWrap: 'wrap' as const,
  },
  legendItem: {
    display: 'flex',
    alignItems: 'center',
    gap: '8px',
    fontSize: '12px',
    color: '#888',
  },
  legendDot: {
    width: '12px',
    height: '12px',
    borderRadius: '50%',
  },
  tooltip: {
    position: 'absolute' as const,
    backgroundColor: '#1a1a2e',
    border: '1px solid #2a2a4a',
    borderRadius: '8px',
    padding: '12px',
    color: '#e0e0e0',
    fontSize: '13px',
    pointerEvents: 'none' as const,
    zIndex: 100,
    minWidth: '200px',
  },
  tooltipTitle: {
    fontWeight: '600' as const,
    marginBottom: '8px',
    color: '#fff',
  },
  tooltipRow: {
    display: 'flex',
    justifyContent: 'space-between',
    marginBottom: '4px',
  },
  tooltipLabel: {
    color: '#888',
  },
  noData: {
    textAlign: 'center' as const,
    color: '#888',
    padding: '100px 20px',
  },
  controls: {
    display: 'flex',
    gap: '12px',
    marginBottom: '16px',
  },
  button: {
    padding: '8px 16px',
    backgroundColor: '#2a2a4a',
    border: 'none',
    borderRadius: '4px',
    color: '#e0e0e0',
    fontSize: '14px',
    cursor: 'pointer',
  },
};

interface Node {
  id: string;
  x?: number;
  y?: number;
  fx?: number | null;
  fy?: number | null;
}

interface Link {
  source: string | Node;
  target: string | Node;
  callCount: number;
  errorCount: number;
  avgDuration: number;
}

function ServiceMap() {
  const svgRef = useRef<SVGSVGElement>(null);
  const [data, setData] = useState<api.ServiceDependenciesResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [tooltip, setTooltip] = useState<{
    visible: boolean;
    x: number;
    y: number;
    content: { type: 'node' | 'edge'; data: any };
  } | null>(null);

  useEffect(() => {
    async function fetchData() {
      try {
        const response = await api.getServiceDependencies();
        setData(response);
      } catch (error) {
        console.error('Error fetching service dependencies:', error);
        // Demo data for visualization
        setData({
          nodes: ['api-gateway', 'user-service', 'order-service', 'payment-service', 'notification-service', 'database'],
          edges: [
            { source: 'api-gateway', target: 'user-service', call_count: 1500, error_count: 12, avg_duration_ms: 45 },
            { source: 'api-gateway', target: 'order-service', call_count: 2300, error_count: 8, avg_duration_ms: 120 },
            { source: 'order-service', target: 'payment-service', call_count: 1800, error_count: 25, avg_duration_ms: 200 },
            { source: 'order-service', target: 'user-service', call_count: 900, error_count: 2, avg_duration_ms: 35 },
            { source: 'payment-service', target: 'notification-service', call_count: 1200, error_count: 5, avg_duration_ms: 80 },
            { source: 'user-service', target: 'database', call_count: 5000, error_count: 10, avg_duration_ms: 15 },
            { source: 'order-service', target: 'database', call_count: 4500, error_count: 8, avg_duration_ms: 20 },
          ],
        });
      } finally {
        setLoading(false);
      }
    }
    fetchData();
  }, []);

  useEffect(() => {
    if (!svgRef.current || !data || data.nodes.length === 0) return;

    const svg = d3.select(svgRef.current);
    svg.selectAll('*').remove();

    const width = svgRef.current.clientWidth;
    const height = 500;

    // Create nodes and links for D3
    const nodes: Node[] = data.nodes.map(id => ({ id }));
    const links: Link[] = data.edges.map(e => ({
      source: e.source,
      target: e.target,
      callCount: e.call_count,
      errorCount: e.error_count,
      avgDuration: e.avg_duration_ms,
    }));

    // Color scale for error rate
    const maxErrorRate = Math.max(...links.map(l => l.errorCount / l.callCount));
    const colorScale = d3.scaleLinear<string>()
      .domain([0, maxErrorRate])
      .range(['#22c55e', '#dc2626']);

    // Create force simulation
    const simulation = d3.forceSimulation<Node>(nodes)
      .force('link', d3.forceLink<Node, Link>(links).id(d => d.id).distance(150))
      .force('charge', d3.forceManyBody().strength(-400))
      .force('center', d3.forceCenter(width / 2, height / 2))
      .force('collision', d3.forceCollide().radius(50));

    // Add arrow marker definitions
    svg.append('defs').selectAll('marker')
      .data(['arrow'])
      .enter().append('marker')
      .attr('id', 'arrow')
      .attr('viewBox', '0 -5 10 10')
      .attr('refX', 35)
      .attr('refY', 0)
      .attr('markerWidth', 6)
      .attr('markerHeight', 6)
      .attr('orient', 'auto')
      .append('path')
      .attr('fill', '#6366f1')
      .attr('d', 'M0,-5L10,0L0,5');

    // Draw links
    const link = svg.append('g')
      .selectAll('line')
      .data(links)
      .enter().append('line')
      .attr('stroke', d => colorScale(d.errorCount / d.callCount))
      .attr('stroke-opacity', 0.8)
      .attr('stroke-width', d => Math.max(2, Math.log(d.callCount) / 2))
      .attr('marker-end', 'url(#arrow)')
      .style('cursor', 'pointer')
      .on('mouseover', function(event, d) {
        d3.select(this).attr('stroke-opacity', 1).attr('stroke-width', (dd: any) => Math.max(4, Math.log(dd.callCount)));
        const sourceNode = typeof d.source === 'object' ? d.source : nodes.find(n => n.id === d.source);
        const targetNode = typeof d.target === 'object' ? d.target : nodes.find(n => n.id === d.target);
        setTooltip({
          visible: true,
          x: event.pageX,
          y: event.pageY,
          content: {
            type: 'edge',
            data: {
              source: sourceNode?.id,
              target: targetNode?.id,
              callCount: d.callCount,
              errorCount: d.errorCount,
              errorRate: ((d.errorCount / d.callCount) * 100).toFixed(2),
              avgDuration: d.avgDuration.toFixed(1),
            },
          },
        });
      })
      .on('mouseout', function(event, d) {
        d3.select(this).attr('stroke-opacity', 0.8).attr('stroke-width', (dd: any) => Math.max(2, Math.log(dd.callCount) / 2));
        setTooltip(null);
      });

    // Draw nodes
    const node = svg.append('g')
      .selectAll('g')
      .data(nodes)
      .enter().append('g')
      .style('cursor', 'pointer')
      .call(d3.drag<SVGGElement, Node>()
        .on('start', dragstarted)
        .on('drag', dragged)
        .on('end', dragended) as any);

    // Node circles
    node.append('circle')
      .attr('r', 25)
      .attr('fill', '#1a1a2e')
      .attr('stroke', '#6366f1')
      .attr('stroke-width', 2);

    // Node labels
    node.append('text')
      .attr('dy', 4)
      .attr('text-anchor', 'middle')
      .attr('fill', '#e0e0e0')
      .attr('font-size', '10px')
      .text(d => d.id.length > 10 ? d.id.substring(0, 10) + '...' : d.id);

    // Node hover
    node.on('mouseover', function(event, d) {
      d3.select(this).select('circle').attr('stroke-width', 4);
      const incomingLinks = links.filter(l => {
        const targetId = typeof l.target === 'object' ? l.target.id : l.target;
        return targetId === d.id;
      });
      const outgoingLinks = links.filter(l => {
        const sourceId = typeof l.source === 'object' ? l.source.id : l.source;
        return sourceId === d.id;
      });
      setTooltip({
        visible: true,
        x: event.pageX,
        y: event.pageY,
        content: {
          type: 'node',
          data: {
            name: d.id,
            incomingConnections: incomingLinks.length,
            outgoingConnections: outgoingLinks.length,
            totalCalls: [...incomingLinks, ...outgoingLinks].reduce((sum, l) => sum + l.callCount, 0),
          },
        },
      });
    })
    .on('mouseout', function() {
      d3.select(this).select('circle').attr('stroke-width', 2);
      setTooltip(null);
    });

    // Update positions on tick
    simulation.on('tick', () => {
      link
        .attr('x1', d => (d.source as Node).x!)
        .attr('y1', d => (d.source as Node).y!)
        .attr('x2', d => (d.target as Node).x!)
        .attr('y2', d => (d.target as Node).y!);

      node.attr('transform', d => `translate(${d.x},${d.y})`);
    });

    function dragstarted(event: d3.D3DragEvent<SVGGElement, Node, Node>, d: Node) {
      if (!event.active) simulation.alphaTarget(0.3).restart();
      d.fx = d.x;
      d.fy = d.y;
    }

    function dragged(event: d3.D3DragEvent<SVGGElement, Node, Node>, d: Node) {
      d.fx = event.x;
      d.fy = event.y;
    }

    function dragended(event: d3.D3DragEvent<SVGGElement, Node, Node>, d: Node) {
      if (!event.active) simulation.alphaTarget(0);
      d.fx = null;
      d.fy = null;
    }

    return () => {
      simulation.stop();
    };
  }, [data]);

  if (loading) {
    return <div style={styles.container}>Loading...</div>;
  }

  return (
    <div style={styles.container}>
      <div style={styles.header}>
        <h1 style={styles.title}>Service Map</h1>
        <p style={styles.subtitle}>
          Visualize service dependencies and communication patterns
        </p>
      </div>

      <div style={styles.card}>
        {data && data.nodes.length > 0 ? (
          <>
            <div style={styles.mapContainer}>
              <svg ref={svgRef} style={{ width: '100%', height: '100%' }} />
            </div>

            <div style={styles.legend}>
              <div style={styles.legendItem}>
                <div style={{ ...styles.legendDot, backgroundColor: '#22c55e' }} />
                <span>Low error rate</span>
              </div>
              <div style={styles.legendItem}>
                <div style={{ ...styles.legendDot, backgroundColor: '#f59e0b' }} />
                <span>Medium error rate</span>
              </div>
              <div style={styles.legendItem}>
                <div style={{ ...styles.legendDot, backgroundColor: '#dc2626' }} />
                <span>High error rate</span>
              </div>
              <div style={styles.legendItem}>
                <span style={{ fontSize: '14px', color: '#6366f1' }}>Line thickness = Call volume</span>
              </div>
            </div>
          </>
        ) : (
          <div style={styles.noData}>
            No service dependency data available. Start sending traces to see the service map.
          </div>
        )}
      </div>

      {tooltip && tooltip.visible && (
        <div style={{ ...styles.tooltip, left: tooltip.x + 10, top: tooltip.y + 10 }}>
          {tooltip.content.type === 'node' ? (
            <>
              <div style={styles.tooltipTitle}>{tooltip.content.data.name}</div>
              <div style={styles.tooltipRow}>
                <span style={styles.tooltipLabel}>Incoming:</span>
                <span>{tooltip.content.data.incomingConnections} services</span>
              </div>
              <div style={styles.tooltipRow}>
                <span style={styles.tooltipLabel}>Outgoing:</span>
                <span>{tooltip.content.data.outgoingConnections} services</span>
              </div>
              <div style={styles.tooltipRow}>
                <span style={styles.tooltipLabel}>Total calls:</span>
                <span>{tooltip.content.data.totalCalls.toLocaleString()}</span>
              </div>
            </>
          ) : (
            <>
              <div style={styles.tooltipTitle}>
                {tooltip.content.data.source} -&gt; {tooltip.content.data.target}
              </div>
              <div style={styles.tooltipRow}>
                <span style={styles.tooltipLabel}>Calls:</span>
                <span>{tooltip.content.data.callCount.toLocaleString()}</span>
              </div>
              <div style={styles.tooltipRow}>
                <span style={styles.tooltipLabel}>Errors:</span>
                <span>{tooltip.content.data.errorCount.toLocaleString()} ({tooltip.content.data.errorRate}%)</span>
              </div>
              <div style={styles.tooltipRow}>
                <span style={styles.tooltipLabel}>Avg Duration:</span>
                <span>{tooltip.content.data.avgDuration}ms</span>
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}

export default ServiceMap;
