package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gorilla/mux"
)

// QueryAPI provides unified access to logs, metrics, and traces
type QueryAPI struct {
	conn clickhouse.Conn
}

// NewQueryAPI creates a new Query API instance
func NewQueryAPI(clickhouseAddr string) (*QueryAPI, error) {
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{clickhouseAddr},
		Auth: clickhouse.Auth{
			Database: "observability",
			Username: "default",
			Password: "",
		},
		Settings: clickhouse.Settings{
			"max_execution_time": 60,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to ClickHouse: %w", err)
	}

	return &QueryAPI{conn: conn}, nil
}

// LogQueryParams represents log query parameters
type LogQueryParams struct {
	Service   string    `json:"service"`
	Level     string    `json:"level"`
	Query     string    `json:"query"`
	TraceID   string    `json:"trace_id"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Limit     int       `json:"limit"`
	Offset    int       `json:"offset"`
}

// LogEntry represents a log entry in query results
type LogEntry struct {
	Timestamp  time.Time         `json:"timestamp"`
	Level      string            `json:"level"`
	Message    string            `json:"message"`
	Service    string            `json:"service"`
	TraceID    string            `json:"trace_id,omitempty"`
	SpanID     string            `json:"span_id,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// QueryLogsHandler handles log queries
func (api *QueryAPI) QueryLogsHandler(w http.ResponseWriter, r *http.Request) {
	params := LogQueryParams{
		Limit: 100,
	}

	// Parse query parameters
	if service := r.URL.Query().Get("service"); service != "" {
		params.Service = service
	}
	if level := r.URL.Query().Get("level"); level != "" {
		params.Level = level
	}
	if query := r.URL.Query().Get("query"); query != "" {
		params.Query = query
	}
	if traceID := r.URL.Query().Get("trace_id"); traceID != "" {
		params.TraceID = traceID
	}
	if limit := r.URL.Query().Get("limit"); limit != "" {
		if l, err := strconv.Atoi(limit); err == nil && l > 0 && l <= 10000 {
			params.Limit = l
		}
	}
	if offset := r.URL.Query().Get("offset"); offset != "" {
		if o, err := strconv.Atoi(offset); err == nil && o >= 0 {
			params.Offset = o
		}
	}
	if start := r.URL.Query().Get("start"); start != "" {
		if t, err := time.Parse(time.RFC3339, start); err == nil {
			params.StartTime = t
		}
	}
	if end := r.URL.Query().Get("end"); end != "" {
		if t, err := time.Parse(time.RFC3339, end); err == nil {
			params.EndTime = t
		}
	}

	// Default time range: last hour
	if params.StartTime.IsZero() {
		params.StartTime = time.Now().Add(-1 * time.Hour)
	}
	if params.EndTime.IsZero() {
		params.EndTime = time.Now()
	}

	// Build query
	conditions := []string{"timestamp >= ? AND timestamp <= ?"}
	args := []interface{}{params.StartTime, params.EndTime}

	if params.Service != "" {
		conditions = append(conditions, "service = ?")
		args = append(args, params.Service)
	}
	if params.Level != "" {
		conditions = append(conditions, "level = ?")
		args = append(args, params.Level)
	}
	if params.Query != "" {
		conditions = append(conditions, "message ILIKE ?")
		args = append(args, "%"+params.Query+"%")
	}
	if params.TraceID != "" {
		conditions = append(conditions, "trace_id = ?")
		args = append(args, params.TraceID)
	}

	query := fmt.Sprintf(`
		SELECT timestamp, level, message, service, trace_id, span_id, attributes
		FROM logs
		WHERE %s
		ORDER BY timestamp DESC
		LIMIT %d OFFSET %d
	`, strings.Join(conditions, " AND "), params.Limit, params.Offset)

	rows, err := api.conn.Query(context.Background(), query, args...)
	if err != nil {
		http.Error(w, fmt.Sprintf("Query failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	logs := make([]LogEntry, 0)
	for rows.Next() {
		var entry LogEntry
		var attrsJSON string
		if err := rows.Scan(
			&entry.Timestamp, &entry.Level, &entry.Message,
			&entry.Service, &entry.TraceID, &entry.SpanID, &attrsJSON,
		); err != nil {
			continue
		}
		if attrsJSON != "" {
			json.Unmarshal([]byte(attrsJSON), &entry.Attributes)
		}
		logs = append(logs, entry)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"logs":   logs,
		"count":  len(logs),
		"limit":  params.Limit,
		"offset": params.Offset,
	})
}

// MetricQueryParams represents metric query parameters
type MetricQueryParams struct {
	Name       string            `json:"name"`
	Labels     map[string]string `json:"labels"`
	StartTime  time.Time         `json:"start_time"`
	EndTime    time.Time         `json:"end_time"`
	Step       string            `json:"step"`
	Aggregator string            `json:"aggregator"` // avg, sum, min, max, count
}

// MetricDataPoint represents a single metric data point
type MetricDataPoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
}

// QueryMetricsHandler handles metric queries
func (api *QueryAPI) QueryMetricsHandler(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "name parameter required", http.StatusBadRequest)
		return
	}

	step := r.URL.Query().Get("step")
	if step == "" {
		step = "1m"
	}

	aggregator := r.URL.Query().Get("aggregator")
	if aggregator == "" {
		aggregator = "avg"
	}

	var startTime, endTime time.Time
	if start := r.URL.Query().Get("start"); start != "" {
		if t, err := time.Parse(time.RFC3339, start); err == nil {
			startTime = t
		}
	}
	if end := r.URL.Query().Get("end"); end != "" {
		if t, err := time.Parse(time.RFC3339, end); err == nil {
			endTime = t
		}
	}

	if startTime.IsZero() {
		startTime = time.Now().Add(-1 * time.Hour)
	}
	if endTime.IsZero() {
		endTime = time.Now()
	}

	// Map step to ClickHouse interval function
	intervalFunc := "toStartOfMinute"
	switch step {
	case "1s":
		intervalFunc = "toStartOfSecond"
	case "5s":
		intervalFunc = "toStartOfFiveSecond"
	case "1m":
		intervalFunc = "toStartOfMinute"
	case "5m":
		intervalFunc = "toStartOfFiveMinute"
	case "15m":
		intervalFunc = "toStartOfFifteenMinutes"
	case "1h":
		intervalFunc = "toStartOfHour"
	case "1d":
		intervalFunc = "toStartOfDay"
	}

	// Map aggregator
	aggFunc := "avg"
	switch aggregator {
	case "sum":
		aggFunc = "sum"
	case "min":
		aggFunc = "min"
	case "max":
		aggFunc = "max"
	case "count":
		aggFunc = "count"
	default:
		aggFunc = "avg"
	}

	query := fmt.Sprintf(`
		SELECT %s(timestamp) as t, %s(value) as v
		FROM metrics
		WHERE name = ? AND timestamp >= ? AND timestamp <= ?
		GROUP BY t
		ORDER BY t
	`, intervalFunc, aggFunc)

	rows, err := api.conn.Query(context.Background(), query, name, startTime, endTime)
	if err != nil {
		http.Error(w, fmt.Sprintf("Query failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	dataPoints := make([]MetricDataPoint, 0)
	for rows.Next() {
		var dp MetricDataPoint
		if err := rows.Scan(&dp.Timestamp, &dp.Value); err != nil {
			continue
		}
		dataPoints = append(dataPoints, dp)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"name":   name,
		"data":   dataPoints,
		"step":   step,
		"start":  startTime,
		"end":    endTime,
	})
}

// ListMetricsHandler lists available metric names
func (api *QueryAPI) ListMetricsHandler(w http.ResponseWriter, r *http.Request) {
	query := `SELECT DISTINCT name FROM metrics ORDER BY name LIMIT 1000`

	rows, err := api.conn.Query(context.Background(), query)
	if err != nil {
		http.Error(w, fmt.Sprintf("Query failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	names := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			continue
		}
		names = append(names, name)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"metrics": names,
	})
}

// Span represents a trace span in query results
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
	Events       json.RawMessage   `json:"events,omitempty"`
}

// GetTraceHandler retrieves a complete trace by ID
func (api *QueryAPI) GetTraceHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	traceID := vars["traceId"]

	if traceID == "" {
		http.Error(w, "trace_id required", http.StatusBadRequest)
		return
	}

	query := `
		SELECT trace_id, span_id, parent_span_id, name, service,
		       start_time, end_time, duration_ms, status, status_code,
		       attributes, events
		FROM traces
		WHERE trace_id = ?
		ORDER BY start_time
	`

	rows, err := api.conn.Query(context.Background(), query, traceID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Query failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	spans := make([]Span, 0)
	for rows.Next() {
		var span Span
		var attrsJSON, eventsJSON string
		if err := rows.Scan(
			&span.TraceID, &span.SpanID, &span.ParentSpanID, &span.Name, &span.Service,
			&span.StartTime, &span.EndTime, &span.Duration, &span.Status, &span.StatusCode,
			&attrsJSON, &eventsJSON,
		); err != nil {
			continue
		}
		if attrsJSON != "" {
			json.Unmarshal([]byte(attrsJSON), &span.Attributes)
		}
		if eventsJSON != "" {
			span.Events = json.RawMessage(eventsJSON)
		}
		spans = append(spans, span)
	}

	if len(spans) == 0 {
		http.Error(w, "Trace not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"trace_id": traceID,
		"spans":    spans,
		"count":    len(spans),
	})
}

// SearchTracesHandler searches for traces
func (api *QueryAPI) SearchTracesHandler(w http.ResponseWriter, r *http.Request) {
	service := r.URL.Query().Get("service")
	name := r.URL.Query().Get("name")
	minDuration := r.URL.Query().Get("min_duration")
	maxDuration := r.URL.Query().Get("max_duration")

	limit := 100
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 1000 {
			limit = parsed
		}
	}

	var startTime, endTime time.Time
	if start := r.URL.Query().Get("start"); start != "" {
		if t, err := time.Parse(time.RFC3339, start); err == nil {
			startTime = t
		}
	}
	if end := r.URL.Query().Get("end"); end != "" {
		if t, err := time.Parse(time.RFC3339, end); err == nil {
			endTime = t
		}
	}

	if startTime.IsZero() {
		startTime = time.Now().Add(-1 * time.Hour)
	}
	if endTime.IsZero() {
		endTime = time.Now()
	}

	conditions := []string{"start_time >= ? AND start_time <= ?", "parent_span_id = ''"}
	args := []interface{}{startTime, endTime}

	if service != "" {
		conditions = append(conditions, "service = ?")
		args = append(args, service)
	}
	if name != "" {
		conditions = append(conditions, "name ILIKE ?")
		args = append(args, "%"+name+"%")
	}
	if minDuration != "" {
		if d, err := strconv.ParseInt(minDuration, 10, 64); err == nil {
			conditions = append(conditions, "duration_ms >= ?")
			args = append(args, d)
		}
	}
	if maxDuration != "" {
		if d, err := strconv.ParseInt(maxDuration, 10, 64); err == nil {
			conditions = append(conditions, "duration_ms <= ?")
			args = append(args, d)
		}
	}

	query := fmt.Sprintf(`
		SELECT trace_id, span_id, name, service, start_time, end_time, duration_ms, status, status_code
		FROM traces
		WHERE %s
		ORDER BY start_time DESC
		LIMIT %d
	`, strings.Join(conditions, " AND "), limit)

	rows, err := api.conn.Query(context.Background(), query, args...)
	if err != nil {
		http.Error(w, fmt.Sprintf("Query failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	traces := make([]map[string]interface{}, 0)
	for rows.Next() {
		var traceID, spanID, name, service, status string
		var startTime, endTime time.Time
		var duration int64
		var statusCode int
		if err := rows.Scan(&traceID, &spanID, &name, &service, &startTime, &endTime, &duration, &status, &statusCode); err != nil {
			continue
		}
		traces = append(traces, map[string]interface{}{
			"trace_id":    traceID,
			"root_span":   name,
			"service":     service,
			"start_time":  startTime,
			"duration_ms": duration,
			"status":      status,
			"status_code": statusCode,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"traces": traces,
		"count":  len(traces),
	})
}

// ServiceDependenciesHandler returns service dependency graph
func (api *QueryAPI) ServiceDependenciesHandler(w http.ResponseWriter, r *http.Request) {
	var startTime, endTime time.Time
	if start := r.URL.Query().Get("start"); start != "" {
		if t, err := time.Parse(time.RFC3339, start); err == nil {
			startTime = t
		}
	}
	if end := r.URL.Query().Get("end"); end != "" {
		if t, err := time.Parse(time.RFC3339, end); err == nil {
			endTime = t
		}
	}

	if startTime.IsZero() {
		startTime = time.Now().Add(-1 * time.Hour)
	}
	if endTime.IsZero() {
		endTime = time.Now()
	}

	// Query to build service dependencies from traces
	query := `
		SELECT
			parent.service AS source_service,
			child.service AS target_service,
			count() AS call_count,
			countIf(child.status_code >= 400) AS error_count,
			avg(child.duration_ms) AS avg_duration
		FROM traces AS child
		INNER JOIN traces AS parent ON child.parent_span_id = parent.span_id AND child.trace_id = parent.trace_id
		WHERE child.start_time >= ? AND child.start_time <= ?
		  AND parent.service != child.service
		GROUP BY source_service, target_service
		ORDER BY call_count DESC
	`

	rows, err := api.conn.Query(context.Background(), query, startTime, endTime)
	if err != nil {
		http.Error(w, fmt.Sprintf("Query failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type Edge struct {
		Source      string  `json:"source"`
		Target      string  `json:"target"`
		CallCount   uint64  `json:"call_count"`
		ErrorCount  uint64  `json:"error_count"`
		AvgDuration float64 `json:"avg_duration_ms"`
	}

	edges := make([]Edge, 0)
	services := make(map[string]bool)

	for rows.Next() {
		var edge Edge
		if err := rows.Scan(&edge.Source, &edge.Target, &edge.CallCount, &edge.ErrorCount, &edge.AvgDuration); err != nil {
			continue
		}
		edges = append(edges, edge)
		services[edge.Source] = true
		services[edge.Target] = true
	}

	nodes := make([]string, 0, len(services))
	for s := range services {
		nodes = append(nodes, s)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"nodes": nodes,
		"edges": edges,
	})
}

// ServicesHandler lists all services
func (api *QueryAPI) ServicesHandler(w http.ResponseWriter, r *http.Request) {
	query := `
		SELECT service, count() as span_count, avg(duration_ms) as avg_duration
		FROM traces
		WHERE start_time >= now() - INTERVAL 1 HOUR
		GROUP BY service
		ORDER BY span_count DESC
	`

	rows, err := api.conn.Query(context.Background(), query)
	if err != nil {
		http.Error(w, fmt.Sprintf("Query failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	services := make([]map[string]interface{}, 0)
	for rows.Next() {
		var name string
		var spanCount uint64
		var avgDuration float64
		if err := rows.Scan(&name, &spanCount, &avgDuration); err != nil {
			continue
		}
		services = append(services, map[string]interface{}{
			"name":            name,
			"span_count":      spanCount,
			"avg_duration_ms": avgDuration,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"services": services,
	})
}

// HealthHandler returns health status
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
	})
}

// CORS middleware
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func main() {
	clickhouseAddr := os.Getenv("CLICKHOUSE_ADDR")
	if clickhouseAddr == "" {
		clickhouseAddr = "localhost:9000"
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	api, err := NewQueryAPI(clickhouseAddr)
	if err != nil {
		log.Printf("Warning: Could not connect to ClickHouse: %v", err)
		log.Println("Running in standalone mode - queries will fail")
		api = &QueryAPI{}
	}

	router := mux.NewRouter()

	// Health check
	router.HandleFunc("/health", HealthHandler).Methods("GET")

	// API routes
	apiRouter := router.PathPrefix("/api/v1").Subrouter()

	// Logs
	apiRouter.HandleFunc("/logs", api.QueryLogsHandler).Methods("GET")

	// Metrics
	apiRouter.HandleFunc("/metrics", api.ListMetricsHandler).Methods("GET")
	apiRouter.HandleFunc("/metrics/query", api.QueryMetricsHandler).Methods("GET")

	// Traces
	apiRouter.HandleFunc("/traces", api.SearchTracesHandler).Methods("GET")
	apiRouter.HandleFunc("/traces/{traceId}", api.GetTraceHandler).Methods("GET")

	// Services
	apiRouter.HandleFunc("/services", api.ServicesHandler).Methods("GET")
	apiRouter.HandleFunc("/services/dependencies", api.ServiceDependenciesHandler).Methods("GET")

	server := &http.Server{
		Addr:         httpAddr,
		Handler:      corsMiddleware(router),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("Query API listening on %s", httpAddr)
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	server.Shutdown(ctx)

	log.Println("Shutdown complete")
}
