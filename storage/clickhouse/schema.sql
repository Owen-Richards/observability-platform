-- ClickHouse Schema for Observability Platform
-- Optimized for time-series data with high ingestion rates

-- Create database
CREATE DATABASE IF NOT EXISTS observability;

USE observability;

-- =====================
-- LOGS TABLE
-- =====================
CREATE TABLE IF NOT EXISTS logs (
    timestamp DateTime64(3) CODEC(DoubleDelta),
    level LowCardinality(String),
    message String CODEC(ZSTD(1)),
    service LowCardinality(String),
    trace_id String CODEC(ZSTD(1)),
    span_id String CODEC(ZSTD(1)),
    attributes String CODEC(ZSTD(1)),

    -- Indexes for common queries
    INDEX idx_level level TYPE set(100) GRANULARITY 4,
    INDEX idx_service service TYPE set(1000) GRANULARITY 4,
    INDEX idx_trace_id trace_id TYPE bloom_filter(0.01) GRANULARITY 4,
    INDEX idx_message message TYPE tokenbf_v1(32768, 3, 0) GRANULARITY 4
)
ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(timestamp)
ORDER BY (service, level, timestamp)
TTL toDateTime(timestamp) + INTERVAL 30 DAY
SETTINGS index_granularity = 8192;

-- Materialized view for log counts by service
CREATE MATERIALIZED VIEW IF NOT EXISTS logs_count_by_service_mv
ENGINE = SummingMergeTree()
PARTITION BY toYYYYMMDD(timestamp)
ORDER BY (timestamp, service, level)
AS SELECT
    toStartOfMinute(timestamp) AS timestamp,
    service,
    level,
    count() AS count
FROM logs
GROUP BY timestamp, service, level;

-- =====================
-- METRICS TABLE
-- =====================
CREATE TABLE IF NOT EXISTS metrics (
    timestamp DateTime64(3) CODEC(DoubleDelta),
    name LowCardinality(String),
    value Float64 CODEC(Gorilla),
    labels String CODEC(ZSTD(1)),
    type LowCardinality(String),

    INDEX idx_name name TYPE set(10000) GRANULARITY 4
)
ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(timestamp)
ORDER BY (name, timestamp)
TTL toDateTime(timestamp) + INTERVAL 90 DAY
SETTINGS index_granularity = 8192;

-- Downsampled metrics for long-term storage (1-minute resolution)
CREATE TABLE IF NOT EXISTS metrics_1m (
    timestamp DateTime CODEC(DoubleDelta),
    name LowCardinality(String),
    labels String CODEC(ZSTD(1)),
    min_value Float64 CODEC(Gorilla),
    max_value Float64 CODEC(Gorilla),
    avg_value Float64 CODEC(Gorilla),
    sum_value Float64 CODEC(Gorilla),
    count UInt64 CODEC(DoubleDelta)
)
ENGINE = SummingMergeTree()
PARTITION BY toYYYYMM(timestamp)
ORDER BY (name, labels, timestamp)
TTL timestamp + INTERVAL 1 YEAR;

-- Materialized view for 1-minute downsampling
CREATE MATERIALIZED VIEW IF NOT EXISTS metrics_1m_mv
TO metrics_1m
AS SELECT
    toStartOfMinute(timestamp) AS timestamp,
    name,
    labels,
    min(value) AS min_value,
    max(value) AS max_value,
    avg(value) AS avg_value,
    sum(value) AS sum_value,
    count() AS count
FROM metrics
GROUP BY timestamp, name, labels;

-- =====================
-- TRACES TABLE
-- =====================
CREATE TABLE IF NOT EXISTS traces (
    trace_id String CODEC(ZSTD(1)),
    span_id String CODEC(ZSTD(1)),
    parent_span_id String CODEC(ZSTD(1)),
    name LowCardinality(String),
    service LowCardinality(String),
    start_time DateTime64(6) CODEC(DoubleDelta),
    end_time DateTime64(6) CODEC(DoubleDelta),
    duration_ms Int64 CODEC(DoubleDelta),
    status LowCardinality(String),
    status_code Int32 CODEC(DoubleDelta),
    attributes String CODEC(ZSTD(1)),
    events String CODEC(ZSTD(1)),

    INDEX idx_trace_id trace_id TYPE bloom_filter(0.001) GRANULARITY 4,
    INDEX idx_service service TYPE set(1000) GRANULARITY 4,
    INDEX idx_name name TYPE set(10000) GRANULARITY 4,
    INDEX idx_status status TYPE set(10) GRANULARITY 4
)
ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(start_time)
ORDER BY (service, start_time, trace_id)
TTL toDateTime(start_time) + INTERVAL 14 DAY
SETTINGS index_granularity = 8192;

-- Service dependency map (aggregated)
CREATE TABLE IF NOT EXISTS service_dependencies (
    timestamp DateTime CODEC(DoubleDelta),
    source_service LowCardinality(String),
    target_service LowCardinality(String),
    call_count UInt64 CODEC(DoubleDelta),
    error_count UInt64 CODEC(DoubleDelta),
    avg_duration_ms Float64 CODEC(Gorilla),
    p50_duration_ms Float64 CODEC(Gorilla),
    p95_duration_ms Float64 CODEC(Gorilla),
    p99_duration_ms Float64 CODEC(Gorilla)
)
ENGINE = SummingMergeTree()
PARTITION BY toYYYYMMDD(timestamp)
ORDER BY (timestamp, source_service, target_service)
TTL timestamp + INTERVAL 30 DAY;

-- =====================
-- ALERTS TABLE
-- =====================
CREATE TABLE IF NOT EXISTS alerts (
    id UUID DEFAULT generateUUIDv4(),
    timestamp DateTime64(3) CODEC(DoubleDelta),
    rule_name String,
    severity LowCardinality(String),
    message String CODEC(ZSTD(1)),
    service LowCardinality(String),
    status LowCardinality(String), -- firing, resolved
    labels String CODEC(ZSTD(1)),
    resolved_at Nullable(DateTime64(3))
)
ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(timestamp)
ORDER BY (service, timestamp)
TTL toDateTime(timestamp) + INTERVAL 90 DAY;

-- =====================
-- USEFUL QUERIES
-- =====================

-- Get recent logs for a service
-- SELECT * FROM logs WHERE service = 'my-service' AND timestamp > now() - INTERVAL 1 HOUR ORDER BY timestamp DESC LIMIT 100;

-- Get metrics time series
-- SELECT toStartOfMinute(timestamp) as t, avg(value) as avg_value FROM metrics WHERE name = 'http_request_duration' AND timestamp > now() - INTERVAL 1 HOUR GROUP BY t ORDER BY t;

-- Get trace by ID
-- SELECT * FROM traces WHERE trace_id = 'abc123' ORDER BY start_time;

-- Get service latency percentiles
-- SELECT service, quantile(0.5)(duration_ms) as p50, quantile(0.95)(duration_ms) as p95, quantile(0.99)(duration_ms) as p99 FROM traces WHERE start_time > now() - INTERVAL 1 HOUR GROUP BY service;

-- Get error rate by service
-- SELECT service, countIf(status_code >= 400) / count() as error_rate FROM traces WHERE start_time > now() - INTERVAL 1 HOUR GROUP BY service;
