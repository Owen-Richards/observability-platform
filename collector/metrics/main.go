package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gorilla/mux"
)

// Metric represents a single metric data point
type Metric struct {
	Name      string            `json:"name"`
	Value     float64           `json:"value"`
	Timestamp time.Time         `json:"timestamp"`
	Labels    map[string]string `json:"labels"`
	Type      string            `json:"type"` // counter, gauge, histogram
}

// MetricBatch represents a batch of metrics
type MetricBatch struct {
	Metrics []Metric `json:"metrics"`
}

// ScrapeTarget represents a Prometheus scrape target
type ScrapeTarget struct {
	URL      string            `json:"url"`
	Interval time.Duration     `json:"interval"`
	Labels   map[string]string `json:"labels"`
	stopCh   chan struct{}
}

// MetricsCollector handles metrics collection and storage
type MetricsCollector struct {
	conn          clickhouse.Conn
	buffer        []Metric
	bufferMu      sync.Mutex
	flushTick     *time.Ticker
	bufferSize    int
	targets       map[string]*ScrapeTarget
	targetsMu     sync.RWMutex
	httpClient    *http.Client
}

// NewMetricsCollector creates a new metrics collector
func NewMetricsCollector(clickhouseAddr string) (*MetricsCollector, error) {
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
		Compression: &clickhouse.Compression{
			Method: clickhouse.CompressionLZ4,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to ClickHouse: %w", err)
	}

	collector := &MetricsCollector{
		conn:       conn,
		buffer:     make([]Metric, 0, 10000),
		flushTick:  time.NewTicker(10 * time.Second),
		bufferSize: 10000,
		targets:    make(map[string]*ScrapeTarget),
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}

	go collector.flushLoop()

	return collector, nil
}

// flushLoop periodically flushes the buffer to ClickHouse
func (mc *MetricsCollector) flushLoop() {
	for range mc.flushTick.C {
		mc.flush()
	}
}

// flush writes buffered metrics to ClickHouse
func (mc *MetricsCollector) flush() error {
	mc.bufferMu.Lock()
	if len(mc.buffer) == 0 {
		mc.bufferMu.Unlock()
		return nil
	}
	metrics := mc.buffer
	mc.buffer = make([]Metric, 0, mc.bufferSize)
	mc.bufferMu.Unlock()

	ctx := context.Background()
	batch, err := mc.conn.PrepareBatch(ctx, `
		INSERT INTO metrics (timestamp, name, value, labels, type)
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare batch: %w", err)
	}

	for _, m := range metrics {
		labels, _ := json.Marshal(m.Labels)
		err := batch.Append(
			m.Timestamp,
			m.Name,
			m.Value,
			string(labels),
			m.Type,
		)
		if err != nil {
			log.Printf("Failed to append metric: %v", err)
		}
	}

	if err := batch.Send(); err != nil {
		return fmt.Errorf("failed to send batch: %w", err)
	}

	log.Printf("Flushed %d metrics to ClickHouse", len(metrics))
	return nil
}

// AddMetric adds a metric to the buffer
func (mc *MetricsCollector) AddMetric(m Metric) {
	if m.Timestamp.IsZero() {
		m.Timestamp = time.Now()
	}
	if m.Type == "" {
		m.Type = "gauge"
	}

	mc.bufferMu.Lock()
	mc.buffer = append(mc.buffer, m)
	shouldFlush := len(mc.buffer) >= mc.bufferSize
	mc.bufferMu.Unlock()

	if shouldFlush {
		go mc.flush()
	}
}

// PushHandler handles push gateway style metric ingestion
func (mc *MetricsCollector) PushHandler(w http.ResponseWriter, r *http.Request) {
	var batch MetricBatch
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	for _, m := range batch.Metrics {
		mc.AddMetric(m)
	}

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"accepted": len(batch.Metrics),
	})
}

// PrometheusWriteHandler handles Prometheus remote write protocol
func (mc *MetricsCollector) PrometheusWriteHandler(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read body", http.StatusBadRequest)
		return
	}

	// Parse Prometheus text format (simplified)
	lines := strings.Split(string(body), "\n")
	count := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		metric, err := parsePrometheusLine(line)
		if err != nil {
			continue
		}
		mc.AddMetric(metric)
		count++
	}

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"accepted": count,
	})
}

// parsePrometheusLine parses a single Prometheus format line
func parsePrometheusLine(line string) (Metric, error) {
	metric := Metric{
		Labels:    make(map[string]string),
		Timestamp: time.Now(),
		Type:      "gauge",
	}

	// Find labels section
	labelStart := strings.Index(line, "{")
	labelEnd := strings.Index(line, "}")

	var nameAndValue string
	if labelStart > 0 && labelEnd > labelStart {
		metric.Name = line[:labelStart]
		labelsStr := line[labelStart+1 : labelEnd]
		nameAndValue = line[labelEnd+1:]

		// Parse labels
		for _, label := range strings.Split(labelsStr, ",") {
			parts := strings.SplitN(label, "=", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				value := strings.Trim(strings.TrimSpace(parts[1]), "\"")
				metric.Labels[key] = value
			}
		}
	} else {
		nameAndValue = line
	}

	// Parse name and value
	parts := strings.Fields(nameAndValue)
	if len(parts) >= 1 && metric.Name == "" {
		metric.Name = parts[0]
	}
	if len(parts) >= 2 {
		value, err := strconv.ParseFloat(parts[len(parts)-1], 64)
		if err != nil {
			return metric, err
		}
		metric.Value = value
	} else if len(parts) == 1 && metric.Name != "" {
		value, err := strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return metric, err
		}
		metric.Value = value
	}

	return metric, nil
}

// AddScrapeTarget adds a new scrape target
func (mc *MetricsCollector) AddScrapeTarget(target *ScrapeTarget) {
	mc.targetsMu.Lock()
	defer mc.targetsMu.Unlock()

	if existing, ok := mc.targets[target.URL]; ok {
		close(existing.stopCh)
	}

	target.stopCh = make(chan struct{})
	mc.targets[target.URL] = target

	go mc.scrapeLoop(target)
}

// RemoveScrapeTarget removes a scrape target
func (mc *MetricsCollector) RemoveScrapeTarget(url string) {
	mc.targetsMu.Lock()
	defer mc.targetsMu.Unlock()

	if target, ok := mc.targets[url]; ok {
		close(target.stopCh)
		delete(mc.targets, url)
	}
}

// scrapeLoop continuously scrapes a target
func (mc *MetricsCollector) scrapeLoop(target *ScrapeTarget) {
	ticker := time.NewTicker(target.Interval)
	defer ticker.Stop()

	// Initial scrape
	mc.scrape(target)

	for {
		select {
		case <-ticker.C:
			mc.scrape(target)
		case <-target.stopCh:
			return
		}
	}
}

// scrape performs a single scrape of a target
func (mc *MetricsCollector) scrape(target *ScrapeTarget) {
	resp, err := mc.httpClient.Get(target.URL)
	if err != nil {
		log.Printf("Failed to scrape %s: %v", target.URL, err)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("Failed to read response from %s: %v", target.URL, err)
		return
	}

	lines := strings.Split(string(body), "\n")
	count := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		metric, err := parsePrometheusLine(line)
		if err != nil {
			continue
		}

		// Add target labels
		for k, v := range target.Labels {
			metric.Labels[k] = v
		}

		mc.AddMetric(metric)
		count++
	}

	log.Printf("Scraped %d metrics from %s", count, target.URL)
}

// TargetsHandler handles scrape target management
func (mc *MetricsCollector) TargetsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		mc.targetsMu.RLock()
		targets := make([]map[string]interface{}, 0)
		for _, t := range mc.targets {
			targets = append(targets, map[string]interface{}{
				"url":      t.URL,
				"interval": t.Interval.String(),
				"labels":   t.Labels,
			})
		}
		mc.targetsMu.RUnlock()
		json.NewEncoder(w).Encode(targets)

	case "POST":
		var target struct {
			URL      string            `json:"url"`
			Interval string            `json:"interval"`
			Labels   map[string]string `json:"labels"`
		}
		if err := json.NewDecoder(r.Body).Decode(&target); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		interval, err := time.ParseDuration(target.Interval)
		if err != nil {
			interval = 15 * time.Second
		}

		mc.AddScrapeTarget(&ScrapeTarget{
			URL:      target.URL,
			Interval: interval,
			Labels:   target.Labels,
		})

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"status": "created"})

	case "DELETE":
		url := r.URL.Query().Get("url")
		if url == "" {
			http.Error(w, "URL required", http.StatusBadRequest)
			return
		}
		mc.RemoveScrapeTarget(url)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
	}
}

// HealthHandler returns the health status
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
	})
}

func main() {
	clickhouseAddr := os.Getenv("CLICKHOUSE_ADDR")
	if clickhouseAddr == "" {
		clickhouseAddr = "localhost:9000"
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8082"
	}

	collector, err := NewMetricsCollector(clickhouseAddr)
	if err != nil {
		log.Printf("Warning: Could not connect to ClickHouse: %v", err)
		log.Println("Running in standalone mode without persistence")
		collector = &MetricsCollector{
			buffer:     make([]Metric, 0, 10000),
			bufferSize: 10000,
			targets:    make(map[string]*ScrapeTarget),
			httpClient: &http.Client{Timeout: 5 * time.Second},
		}
	}

	router := mux.NewRouter()
	router.HandleFunc("/health", HealthHandler).Methods("GET")
	router.HandleFunc("/v1/metrics", collector.PushHandler).Methods("POST")
	router.HandleFunc("/v1/metrics/prometheus", collector.PrometheusWriteHandler).Methods("POST")
	router.HandleFunc("/v1/targets", collector.TargetsHandler).Methods("GET", "POST", "DELETE")

	server := &http.Server{
		Addr:         httpAddr,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Metrics Collector listening on %s", httpAddr)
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

	collector.flush()
	server.Shutdown(ctx)

	log.Println("Shutdown complete")
}
