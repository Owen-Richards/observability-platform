// API client for the observability platform

const API_BASE = process.env.REACT_APP_API_URL || 'http://localhost:8080/api/v1';

interface FetchOptions {
  method?: string;
  body?: unknown;
  params?: Record<string, string | number | undefined>;
}

async function fetchAPI<T>(endpoint: string, options: FetchOptions = {}): Promise<T> {
  const { method = 'GET', body, params } = options;

  let url = `${API_BASE}${endpoint}`;
  if (params) {
    const searchParams = new URLSearchParams();
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined) {
        searchParams.append(key, String(value));
      }
    });
    const queryString = searchParams.toString();
    if (queryString) {
      url += `?${queryString}`;
    }
  }

  const response = await fetch(url, {
    method,
    headers: {
      'Content-Type': 'application/json',
    },
    body: body ? JSON.stringify(body) : undefined,
  });

  if (!response.ok) {
    throw new Error(`API error: ${response.status} ${response.statusText}`);
  }

  return response.json();
}

// Types
export interface LogEntry {
  timestamp: string;
  level: string;
  message: string;
  service: string;
  trace_id?: string;
  span_id?: string;
  attributes?: Record<string, string>;
}

export interface LogsResponse {
  logs: LogEntry[];
  count: number;
  limit: number;
  offset: number;
}

export interface MetricDataPoint {
  timestamp: string;
  value: number;
}

export interface MetricsResponse {
  name: string;
  data: MetricDataPoint[];
  step: string;
  start: string;
  end: string;
}

export interface MetricsListResponse {
  metrics: string[];
}

export interface Span {
  trace_id: string;
  span_id: string;
  parent_span_id?: string;
  name: string;
  service: string;
  start_time: string;
  end_time: string;
  duration_ms: number;
  status: string;
  status_code: number;
  attributes?: Record<string, string>;
  events?: Array<{
    name: string;
    timestamp: string;
    attributes?: Record<string, string>;
  }>;
}

export interface TraceResponse {
  trace_id: string;
  spans: Span[];
  count: number;
}

export interface TracesSearchResponse {
  traces: Array<{
    trace_id: string;
    root_span: string;
    service: string;
    start_time: string;
    duration_ms: number;
    status: string;
    status_code: number;
  }>;
  count: number;
}

export interface Service {
  name: string;
  span_count: number;
  avg_duration_ms: number;
}

export interface ServicesResponse {
  services: Service[];
}

export interface ServiceDependency {
  source: string;
  target: string;
  call_count: number;
  error_count: number;
  avg_duration_ms: number;
}

export interface ServiceDependenciesResponse {
  nodes: string[];
  edges: ServiceDependency[];
}

export interface Alert {
  id: string;
  rule_id: string;
  rule_name: string;
  severity: string;
  status: string;
  message: string;
  value: number;
  threshold: number;
  labels: Record<string, string>;
  fired_at: string;
  resolved_at?: string;
}

export interface AlertsResponse {
  alerts: Alert[];
  count: number;
}

export interface AlertRule {
  id: string;
  name: string;
  type: string;
  query: string;
  condition: {
    operator: string;
    threshold: number;
  };
  severity: string;
  interval: number;
  labels: Record<string, string>;
  enabled: boolean;
}

export interface AlertRulesResponse {
  rules: AlertRule[];
  count: number;
}

// API Functions

// Logs
export async function queryLogs(params: {
  service?: string;
  level?: string;
  query?: string;
  trace_id?: string;
  start?: string;
  end?: string;
  limit?: number;
  offset?: number;
}): Promise<LogsResponse> {
  return fetchAPI('/logs', { params });
}

// Metrics
export async function listMetrics(): Promise<MetricsListResponse> {
  return fetchAPI('/metrics');
}

export async function queryMetrics(params: {
  name: string;
  start?: string;
  end?: string;
  step?: string;
  aggregator?: string;
}): Promise<MetricsResponse> {
  return fetchAPI('/metrics/query', { params });
}

// Traces
export async function searchTraces(params: {
  service?: string;
  name?: string;
  min_duration?: number;
  max_duration?: number;
  start?: string;
  end?: string;
  limit?: number;
}): Promise<TracesSearchResponse> {
  return fetchAPI('/traces', { params });
}

export async function getTrace(traceId: string): Promise<TraceResponse> {
  return fetchAPI(`/traces/${traceId}`);
}

// Services
export async function listServices(): Promise<ServicesResponse> {
  return fetchAPI('/services');
}

export async function getServiceDependencies(params?: {
  start?: string;
  end?: string;
}): Promise<ServiceDependenciesResponse> {
  return fetchAPI('/services/dependencies', { params });
}

// Alerts
export async function getAlerts(): Promise<AlertsResponse> {
  return fetchAPI('/alerts');
}

export async function getAlertRules(): Promise<AlertRulesResponse> {
  return fetchAPI('/alerts/rules');
}

export async function createAlertRule(rule: Omit<AlertRule, 'id'>): Promise<{ id: string }> {
  return fetchAPI('/alerts/rules', {
    method: 'POST',
    body: rule,
  });
}

export async function deleteAlertRule(id: string): Promise<void> {
  return fetchAPI('/alerts/rules', {
    method: 'DELETE',
    params: { id },
  });
}
