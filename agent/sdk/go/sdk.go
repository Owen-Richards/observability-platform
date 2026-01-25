// Package observability provides a lightweight SDK for instrumenting Go applications
// with logging, metrics, and tracing capabilities.
package observability

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"sync"
	"time"
)

// Config holds the configuration for the observability SDK
type Config struct {
	ServiceName    string
	LogsEndpoint   string
	MetricsEndpoint string
	TracesEndpoint string
	BatchSize      int
	FlushInterval  time.Duration
}

// DefaultConfig returns a default configuration
func DefaultConfig(serviceName string) *Config {
	return &Config{
		ServiceName:    serviceName,
		LogsEndpoint:   "http://localhost:8081/v1/logs",
		MetricsEndpoint: "http://localhost:8082/v1/metrics",
		TracesEndpoint: "http://localhost:8083/v1/traces",
		BatchSize:      100,
		FlushInterval:  5 * time.Second,
	}
}

// Client is the main observability client
type Client struct {
	config     *Config
	httpClient *http.Client
	logBuffer  []LogEntry
	logMu      sync.Mutex
	metricBuffer []Metric
	metricMu   sync.Mutex
	spanBuffer []Span
	spanMu     sync.Mutex
	stopCh     chan struct{}
	wg         sync.WaitGroup
}

// NewClient creates a new observability client
func NewClient(config *Config) *Client {
	if config == nil {
		config = DefaultConfig("unknown-service")
	}

	c := &Client{
		config:       config,
		httpClient:   &http.Client{Timeout: 5 * time.Second},
		logBuffer:    make([]LogEntry, 0, config.BatchSize),
		metricBuffer: make([]Metric, 0, config.BatchSize),
		spanBuffer:   make([]Span, 0, config.BatchSize),
		stopCh:       make(chan struct{}),
	}

	c.startFlusher()

	return c
}

// startFlusher starts the background flusher
func (c *Client) startFlusher() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(c.config.FlushInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				c.Flush()
			case <-c.stopCh:
				c.Flush()
				return
			}
		}
	}()
}

// Close shuts down the client and flushes remaining data
func (c *Client) Close() {
	close(c.stopCh)
	c.wg.Wait()
}

// Flush sends all buffered data to the collectors
func (c *Client) Flush() {
	c.flushLogs()
	c.flushMetrics()
	c.flushSpans()
}

// ============== LOGGING ==============

// LogLevel represents log severity levels
type LogLevel string

const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

// LogEntry represents a single log entry
type LogEntry struct {
	Timestamp  time.Time         `json:"timestamp"`
	Level      string            `json:"level"`
	Message    string            `json:"message"`
	Service    string            `json:"service"`
	TraceID    string            `json:"trace_id,omitempty"`
	SpanID     string            `json:"span_id,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// Logger provides logging functionality
type Logger struct {
	client     *Client
	attributes map[string]string
}

// Logger returns a logger instance
func (c *Client) Logger() *Logger {
	return &Logger{
		client:     c,
		attributes: make(map[string]string),
	}
}

// With adds attributes to the logger
func (l *Logger) With(key, value string) *Logger {
	newLogger := &Logger{
		client:     l.client,
		attributes: make(map[string]string),
	}
	for k, v := range l.attributes {
		newLogger.attributes[k] = v
	}
	newLogger.attributes[key] = value
	return newLogger
}

// WithContext extracts trace context and adds it to logs
func (l *Logger) WithContext(ctx context.Context) *Logger {
	newLogger := l.With("", "")
	if span := SpanFromContext(ctx); span != nil {
		newLogger.attributes["trace_id"] = span.TraceID
		newLogger.attributes["span_id"] = span.SpanID
	}
	return newLogger
}

// log records a log entry
func (l *Logger) log(level LogLevel, msg string) {
	entry := LogEntry{
		Timestamp:  time.Now(),
		Level:      string(level),
		Message:    msg,
		Service:    l.client.config.ServiceName,
		Attributes: l.attributes,
	}

	if traceID, ok := l.attributes["trace_id"]; ok {
		entry.TraceID = traceID
		delete(entry.Attributes, "trace_id")
	}
	if spanID, ok := l.attributes["span_id"]; ok {
		entry.SpanID = spanID
		delete(entry.Attributes, "span_id")
	}

	l.client.logMu.Lock()
	l.client.logBuffer = append(l.client.logBuffer, entry)
	shouldFlush := len(l.client.logBuffer) >= l.client.config.BatchSize
	l.client.logMu.Unlock()

	if shouldFlush {
		go l.client.flushLogs()
	}
}

// Debug logs a debug message
func (l *Logger) Debug(msg string) { l.log(LogLevelDebug, msg) }

// Info logs an info message
func (l *Logger) Info(msg string) { l.log(LogLevelInfo, msg) }

// Warn logs a warning message
func (l *Logger) Warn(msg string) { l.log(LogLevelWarn, msg) }

// Error logs an error message
func (l *Logger) Error(msg string) { l.log(LogLevelError, msg) }

// Debugf logs a formatted debug message
func (l *Logger) Debugf(format string, args ...interface{}) {
	l.Debug(fmt.Sprintf(format, args...))
}

// Infof logs a formatted info message
func (l *Logger) Infof(format string, args ...interface{}) {
	l.Info(fmt.Sprintf(format, args...))
}

// Warnf logs a formatted warning message
func (l *Logger) Warnf(format string, args ...interface{}) {
	l.Warn(fmt.Sprintf(format, args...))
}

// Errorf logs a formatted error message
func (l *Logger) Errorf(format string, args ...interface{}) {
	l.Error(fmt.Sprintf(format, args...))
}

func (c *Client) flushLogs() {
	c.logMu.Lock()
	if len(c.logBuffer) == 0 {
		c.logMu.Unlock()
		return
	}
	logs := c.logBuffer
	c.logBuffer = make([]LogEntry, 0, c.config.BatchSize)
	c.logMu.Unlock()

	payload := map[string]interface{}{
		"logs": logs,
	}
	data, _ := json.Marshal(payload)

	resp, err := c.httpClient.Post(c.config.LogsEndpoint, "application/json", bytes.NewReader(data))
	if err != nil {
		return
	}
	resp.Body.Close()
}

// ============== METRICS ==============

// Metric represents a single metric
type Metric struct {
	Name      string            `json:"name"`
	Value     float64           `json:"value"`
	Timestamp time.Time         `json:"timestamp"`
	Labels    map[string]string `json:"labels"`
	Type      string            `json:"type"`
}

// Counter provides counter metric functionality
type Counter struct {
	client *Client
	name   string
	labels map[string]string
}

// Gauge provides gauge metric functionality
type Gauge struct {
	client *Client
	name   string
	labels map[string]string
}

// Histogram provides histogram metric functionality
type Histogram struct {
	client  *Client
	name    string
	labels  map[string]string
	buckets []float64
}

// Counter returns a counter metric
func (c *Client) Counter(name string, labels map[string]string) *Counter {
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["service"] = c.config.ServiceName
	return &Counter{
		client: c,
		name:   name,
		labels: labels,
	}
}

// Inc increments the counter by 1
func (c *Counter) Inc() {
	c.Add(1)
}

// Add adds a value to the counter
func (c *Counter) Add(value float64) {
	c.client.recordMetric(Metric{
		Name:      c.name,
		Value:     value,
		Timestamp: time.Now(),
		Labels:    c.labels,
		Type:      "counter",
	})
}

// Gauge returns a gauge metric
func (c *Client) Gauge(name string, labels map[string]string) *Gauge {
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["service"] = c.config.ServiceName
	return &Gauge{
		client: c,
		name:   name,
		labels: labels,
	}
}

// Set sets the gauge value
func (g *Gauge) Set(value float64) {
	g.client.recordMetric(Metric{
		Name:      g.name,
		Value:     value,
		Timestamp: time.Now(),
		Labels:    g.labels,
		Type:      "gauge",
	})
}

// Inc increments the gauge by 1
func (g *Gauge) Inc() {
	g.Set(1)
}

// Dec decrements the gauge by 1
func (g *Gauge) Dec() {
	g.Set(-1)
}

// Histogram returns a histogram metric
func (c *Client) Histogram(name string, labels map[string]string) *Histogram {
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["service"] = c.config.ServiceName
	return &Histogram{
		client:  c,
		name:    name,
		labels:  labels,
		buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	}
}

// Observe records a value in the histogram
func (h *Histogram) Observe(value float64) {
	h.client.recordMetric(Metric{
		Name:      h.name,
		Value:     value,
		Timestamp: time.Now(),
		Labels:    h.labels,
		Type:      "histogram",
	})
}

func (c *Client) recordMetric(m Metric) {
	c.metricMu.Lock()
	c.metricBuffer = append(c.metricBuffer, m)
	shouldFlush := len(c.metricBuffer) >= c.config.BatchSize
	c.metricMu.Unlock()

	if shouldFlush {
		go c.flushMetrics()
	}
}

func (c *Client) flushMetrics() {
	c.metricMu.Lock()
	if len(c.metricBuffer) == 0 {
		c.metricMu.Unlock()
		return
	}
	metrics := c.metricBuffer
	c.metricBuffer = make([]Metric, 0, c.config.BatchSize)
	c.metricMu.Unlock()

	payload := map[string]interface{}{
		"metrics": metrics,
	}
	data, _ := json.Marshal(payload)

	resp, err := c.httpClient.Post(c.config.MetricsEndpoint, "application/json", bytes.NewReader(data))
	if err != nil {
		return
	}
	resp.Body.Close()
}

// ============== TRACING ==============

// Span represents a trace span
type Span struct {
	TraceID      string            `json:"trace_id"`
	SpanID       string            `json:"span_id"`
	ParentSpanID string            `json:"parent_span_id,omitempty"`
	Name         string            `json:"name"`
	Service      string            `json:"service"`
	StartTime    time.Time         `json:"start_time"`
	EndTime      time.Time         `json:"end_time"`
	Duration     int64             `json:"duration_ms"`
	Status       string            `json:"status"`
	StatusCode   int               `json:"status_code"`
	Attributes   map[string]string `json:"attributes,omitempty"`
	Events       []SpanEvent       `json:"events,omitempty"`
	client       *Client
}

// SpanEvent represents an event within a span
type SpanEvent struct {
	Name       string            `json:"name"`
	Timestamp  time.Time         `json:"timestamp"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type spanContextKey struct{}

// StartSpan starts a new span
func (c *Client) StartSpan(ctx context.Context, name string) (context.Context, *Span) {
	span := &Span{
		TraceID:    generateTraceID(),
		SpanID:     generateSpanID(),
		Name:       name,
		Service:    c.config.ServiceName,
		StartTime:  time.Now(),
		Attributes: make(map[string]string),
		Events:     make([]SpanEvent, 0),
		client:     c,
	}

	// Inherit trace context from parent span
	if parentSpan := SpanFromContext(ctx); parentSpan != nil {
		span.TraceID = parentSpan.TraceID
		span.ParentSpanID = parentSpan.SpanID
	}

	return context.WithValue(ctx, spanContextKey{}, span), span
}

// SpanFromContext retrieves the current span from context
func SpanFromContext(ctx context.Context) *Span {
	if span, ok := ctx.Value(spanContextKey{}).(*Span); ok {
		return span
	}
	return nil
}

// SetAttribute sets an attribute on the span
func (s *Span) SetAttribute(key, value string) {
	s.Attributes[key] = value
}

// AddEvent adds an event to the span
func (s *Span) AddEvent(name string, attrs map[string]string) {
	s.Events = append(s.Events, SpanEvent{
		Name:       name,
		Timestamp:  time.Now(),
		Attributes: attrs,
	})
}

// SetStatus sets the span status
func (s *Span) SetStatus(code int, message string) {
	s.StatusCode = code
	s.Status = message
}

// End finishes the span and records it
func (s *Span) End() {
	s.EndTime = time.Now()
	s.Duration = s.EndTime.Sub(s.StartTime).Milliseconds()

	if s.StatusCode == 0 {
		s.StatusCode = 200
		s.Status = "OK"
	}

	s.client.spanMu.Lock()
	s.client.spanBuffer = append(s.client.spanBuffer, *s)
	shouldFlush := len(s.client.spanBuffer) >= s.client.config.BatchSize
	s.client.spanMu.Unlock()

	if shouldFlush {
		go s.client.flushSpans()
	}
}

func (c *Client) flushSpans() {
	c.spanMu.Lock()
	if len(c.spanBuffer) == 0 {
		c.spanMu.Unlock()
		return
	}
	spans := c.spanBuffer
	c.spanBuffer = make([]Span, 0, c.config.BatchSize)
	c.spanMu.Unlock()

	payload := map[string]interface{}{
		"spans": spans,
	}
	data, _ := json.Marshal(payload)

	resp, err := c.httpClient.Post(c.config.TracesEndpoint, "application/json", bytes.NewReader(data))
	if err != nil {
		return
	}
	resp.Body.Close()
}

func generateTraceID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func generateSpanID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ============== HTTP MIDDLEWARE ==============

// HTTPMiddleware returns HTTP middleware for automatic instrumentation
func (c *Client) HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := c.StartSpan(r.Context(), fmt.Sprintf("%s %s", r.Method, r.URL.Path))
		defer span.End()

		span.SetAttribute("http.method", r.Method)
		span.SetAttribute("http.url", r.URL.String())
		span.SetAttribute("http.host", r.Host)

		// Wrap response writer to capture status code
		rw := &responseWriter{ResponseWriter: w, statusCode: 200}

		next.ServeHTTP(rw, r.WithContext(ctx))

		span.SetStatus(rw.statusCode, http.StatusText(rw.statusCode))
		span.SetAttribute("http.status_code", fmt.Sprintf("%d", rw.statusCode))
	})
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}
