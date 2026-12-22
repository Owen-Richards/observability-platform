# Lightweight Observability Platform

A prototype that collects logs, metrics, and traces with Go services, stores them in ClickHouse, and shows them in a React dashboard.

## Status

This is an unfinished learning project. The Go services compile, but there are no automated tests and the full stack has not been verified end to end. Known gaps:

- The OTLP gRPC trace endpoint is a stub that accepts requests and discards the data.
- The dashboard is built on Create React App, and its production build currently fails on Node 24.

## Architecture

```
+------------------+     +------------------+     +------------------+
|   Applications   |     |   Applications   |     |   Applications   |
|   (with SDK)     |     |   (with SDK)     |     |   (with SDK)     |
+--------+---------+     +--------+---------+     +--------+---------+
         |                        |                        |
         |    Logs/Metrics/Traces (HTTP/gRPC/OTLP)        |
         v                        v                        v
+--------+---------+     +--------+---------+     +--------+---------+
|  Log Collector   |     | Metrics Collector|     | Trace Collector  |
|    :8081/:9091   |     |      :8082       |     |   :8083/:4317    |
+--------+---------+     +--------+---------+     +--------+---------+
         |                        |                        |
         +------------------------+------------------------+
                                  |
                                  v
                    +-------------+-------------+
                    |        ClickHouse         |
                    |   (Time-Series Storage)   |
                    |        :9000/:8123        |
                    +-------------+-------------+
                                  |
                                  v
                    +-------------+-------------+
                    |        Query API          |
                    |          :8080            |
                    +-------------+-------------+
                                  |
                                  v
                    +-------------+-------------+
                    |    React Dashboard        |
                    |          :3000            |
                    +---------------------------+
```

## Data Flow

```
1. INGESTION
   +----------+       +----------+       +----------+
   |   Logs   | ----> | Buffered | ----> |ClickHouse|
   | (JSON)   |       |  Batch   |       |  (logs)  |
   +----------+       +----------+       +----------+

   +----------+       +----------+       +----------+
   | Metrics  | ----> | Buffered | ----> |ClickHouse|
   | (Prom)   |       |  Batch   |       |(metrics) |
   +----------+       +----------+       +----------+

   +----------+       +----------+       +----------+
   | Traces   | ----> | Buffered | ----> |ClickHouse|
   | (OTLP)   |       |  Batch   |       |(traces)  |
   +----------+       +----------+       +----------+

2. QUERY
   +----------+       +----------+       +----------+
   |Dashboard | ----> | Query API| ----> |ClickHouse|
   |  (React) |       |   (Go)   |       |          |
   +----------+       +----------+       +----------+
```

## Components

### 1. Log Collector (`/collector/logs`)
- HTTP endpoint for JSON log ingestion
- gRPC endpoint for high-throughput scenarios
- Buffered writes to ClickHouse
- Correlation with traces via trace_id/span_id

### 2. Metrics Collector (`/collector/metrics`)
- Push gateway for custom metrics
- Prometheus text format support
- Prometheus-compatible scrape targets
- Automatic downsampling for long-term storage

### 3. Trace Collector (`/collector/traces`)
- OpenTelemetry Protocol (OTLP) support
- HTTP and gRPC endpoints
- Automatic service dependency extraction
- W3C Trace Context propagation

### 4. Query API (`/api/query`)
- Unified query interface for logs, metrics, traces
- Full-text log search
- Time-series metric aggregation
- Trace waterfall reconstruction
- Service dependency graph

### 5. Dashboard (`/dashboard/web`)
- Real-time log viewer with filters
- Interactive metrics graphs (D3.js)
- Trace waterfall visualization
- Service dependency map
- Alert management UI

### 6. Alerting
- Rule-based alerting for metrics, logs, and traces
- Configurable thresholds and conditions
- Webhook notifications
- Alert history and analytics

## Getting Started

### Prerequisites
- Docker and Docker Compose
- Go 1.21+ (for development)
- Node.js 20+ (for dashboard development)

### Quick Start with Docker Compose

```bash
# Clone the repository
git clone https://github.com/Owen-Richards/observability-platform.git
cd observability-platform

# Start all services
docker-compose -f deployments/docker/docker-compose.yml up -d

# Access the dashboard
open http://localhost:3000
```

### Manual Setup

1. **Start ClickHouse**
```bash
docker run -d --name clickhouse \
  -p 8123:8123 -p 9000:9000 \
  -v clickhouse-data:/var/lib/clickhouse \
  clickhouse/clickhouse-server:23.8
```

2. **Initialize Schema**
```bash
cat storage/clickhouse/schema.sql | docker exec -i clickhouse clickhouse-client
```

3. **Start Collectors**
```bash
# Log Collector
CLICKHOUSE_ADDR=localhost:9000 go run ./collector/logs

# Metrics Collector
CLICKHOUSE_ADDR=localhost:9000 go run ./collector/metrics

# Trace Collector
CLICKHOUSE_ADDR=localhost:9000 go run ./collector/traces
```

4. **Start Query API**
```bash
CLICKHOUSE_ADDR=localhost:9000 go run ./api/query
```

5. **Start Dashboard**
```bash
cd dashboard/web
npm install
npm start
```

### Kubernetes Deployment

```bash
# Create namespace
kubectl apply -f deployments/kubernetes/namespace.yaml

# Deploy ClickHouse
kubectl apply -f deployments/kubernetes/clickhouse.yaml

# Deploy collectors
kubectl apply -f deployments/kubernetes/collectors.yaml

# Deploy API and Dashboard
kubectl apply -f deployments/kubernetes/api-dashboard.yaml
```

## Instrumentation

### Go SDK

```go
package main

import (
    "context"
    obs "github.com/Owen-Richards/observability-platform/agent/sdk/go"
)

func main() {
    // Initialize client
    client := obs.NewClient(&obs.Config{
        ServiceName:     "my-service",
        LogsEndpoint:    "http://localhost:8081/v1/logs",
        MetricsEndpoint: "http://localhost:8082/v1/metrics",
        TracesEndpoint:  "http://localhost:8083/v1/traces",
    })
    defer client.Close()

    // Logging
    logger := client.Logger()
    logger.Info("Application started")
    logger.With("user_id", "123").Error("Failed to process request")

    // Metrics
    requestCounter := client.Counter("http_requests_total", map[string]string{
        "method": "GET",
        "path":   "/api/users",
    })
    requestCounter.Inc()

    latencyHistogram := client.Histogram("http_request_duration_ms", nil)
    latencyHistogram.Observe(45.2)

    // Tracing
    ctx, span := client.StartSpan(context.Background(), "process-order")
    defer span.End()

    span.SetAttribute("order_id", "ORD-123")
    span.AddEvent("payment_processed", map[string]string{"amount": "99.99"})

    // Child span
    _, childSpan := client.StartSpan(ctx, "send-notification")
    childSpan.SetAttribute("channel", "email")
    childSpan.End()

    // HTTP middleware
    http.Handle("/", client.HTTPMiddleware(myHandler))
}
```

### Direct API Usage

**Send Logs:**
```bash
curl -X POST http://localhost:8081/v1/logs \
  -H "Content-Type: application/json" \
  -d '{
    "logs": [{
      "timestamp": "2024-01-15T10:30:00Z",
      "level": "info",
      "message": "User logged in",
      "service": "auth-service",
      "attributes": {"user_id": "123"}
    }]
  }'
```

**Send Metrics:**
```bash
curl -X POST http://localhost:8082/v1/metrics \
  -H "Content-Type: application/json" \
  -d '{
    "metrics": [{
      "name": "http_requests_total",
      "value": 1,
      "labels": {"method": "GET", "status": "200"},
      "type": "counter"
    }]
  }'
```

**Send Traces:**
```bash
curl -X POST http://localhost:8083/v1/traces \
  -H "Content-Type: application/json" \
  -d '{
    "spans": [{
      "trace_id": "abc123",
      "span_id": "def456",
      "name": "GET /api/users",
      "service": "api-gateway",
      "start_time": "2024-01-15T10:30:00Z",
      "end_time": "2024-01-15T10:30:00.045Z",
      "duration_ms": 45,
      "status_code": 200
    }]
  }'
```

## Configuration

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `CLICKHOUSE_ADDR` | ClickHouse server address | `localhost:9000` |
| `HTTP_ADDR` | HTTP server bind address | Service-specific |
| `GRPC_ADDR` | gRPC server bind address | Service-specific |
| `BATCH_SIZE` | Buffer size before flush | `1000` |
| `FLUSH_INTERVAL` | Time between flushes | `5s` |

### ClickHouse Tuning

For high-volume deployments, adjust these settings in ClickHouse:

```sql
-- Increase memory for large queries
SET max_memory_usage = 10000000000;  -- 10GB

-- Optimize for time-series workloads
SET optimize_aggregation_in_order = 1;
SET optimize_read_in_order = 1;
```

## Contributing

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## License

MIT License - see [LICENSE](LICENSE) for details.

## Acknowledgments

- [ClickHouse](https://clickhouse.com/) - High-performance columnar database
- [OpenTelemetry](https://opentelemetry.io/) - Observability framework
- [D3.js](https://d3js.org/) - Data visualization library
- [React](https://reactjs.org/) - UI framework
