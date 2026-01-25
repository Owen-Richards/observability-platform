-- ClickHouse Schema for Observability Platform
CREATE DATABASE IF NOT EXISTS observability;

USE observability;

-- Logs table
CREATE TABLE IF NOT EXISTS logs (
    timestamp DateTime64(3) CODEC(DoubleDelta),
    level LowCardinality(String),
    message String CODEC(ZSTD(1)),
    service LowCardinality(String),
    trace_id String CODEC(ZSTD(1)),
    span_id String CODEC(ZSTD(1)),
    attributes String CODEC(ZSTD(1)),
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

-- Metrics table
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

-- Traces table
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

-- Alerts table
CREATE TABLE IF NOT EXISTS alerts (
    id UUID DEFAULT generateUUIDv4(),
    timestamp DateTime64(3) CODEC(DoubleDelta),
    rule_name String,
    severity LowCardinality(String),
    message String CODEC(ZSTD(1)),
    service LowCardinality(String),
    status LowCardinality(String),
    labels String CODEC(ZSTD(1)),
    resolved_at Nullable(DateTime64(3))
)
ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(timestamp)
ORDER BY (service, timestamp)
TTL toDateTime(timestamp) + INTERVAL 90 DAY;
