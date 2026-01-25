package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gorilla/mux"
	"google.golang.org/grpc"
)

// LogEntry represents a single log entry
type LogEntry struct {
	Timestamp   time.Time         `json:"timestamp"`
	Level       string            `json:"level"`
	Message     string            `json:"message"`
	Service     string            `json:"service"`
	TraceID     string            `json:"trace_id,omitempty"`
	SpanID      string            `json:"span_id,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
}

// LogBatch represents a batch of log entries
type LogBatch struct {
	Logs []LogEntry `json:"logs"`
}

// LogCollector handles log ingestion
type LogCollector struct {
	conn       clickhouse.Conn
	buffer     []LogEntry
	bufferMu   sync.Mutex
	flushTick  *time.Ticker
	bufferSize int
}

// NewLogCollector creates a new log collector
func NewLogCollector(clickhouseAddr string) (*LogCollector, error) {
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

	collector := &LogCollector{
		conn:       conn,
		buffer:     make([]LogEntry, 0, 1000),
		flushTick:  time.NewTicker(5 * time.Second),
		bufferSize: 1000,
	}

	go collector.flushLoop()

	return collector, nil
}

// flushLoop periodically flushes the buffer to ClickHouse
func (lc *LogCollector) flushLoop() {
	for range lc.flushTick.C {
		lc.flush()
	}
}

// flush writes buffered logs to ClickHouse
func (lc *LogCollector) flush() error {
	lc.bufferMu.Lock()
	if len(lc.buffer) == 0 {
		lc.bufferMu.Unlock()
		return nil
	}
	logs := lc.buffer
	lc.buffer = make([]LogEntry, 0, lc.bufferSize)
	lc.bufferMu.Unlock()

	ctx := context.Background()
	batch, err := lc.conn.PrepareBatch(ctx, `
		INSERT INTO logs (timestamp, level, message, service, trace_id, span_id, attributes)
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare batch: %w", err)
	}

	for _, entry := range logs {
		attrs, _ := json.Marshal(entry.Attributes)
		err := batch.Append(
			entry.Timestamp,
			entry.Level,
			entry.Message,
			entry.Service,
			entry.TraceID,
			entry.SpanID,
			string(attrs),
		)
		if err != nil {
			log.Printf("Failed to append log entry: %v", err)
		}
	}

	if err := batch.Send(); err != nil {
		return fmt.Errorf("failed to send batch: %w", err)
	}

	log.Printf("Flushed %d logs to ClickHouse", len(logs))
	return nil
}

// AddLog adds a log entry to the buffer
func (lc *LogCollector) AddLog(entry LogEntry) {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now()
	}

	lc.bufferMu.Lock()
	lc.buffer = append(lc.buffer, entry)
	shouldFlush := len(lc.buffer) >= lc.bufferSize
	lc.bufferMu.Unlock()

	if shouldFlush {
		go lc.flush()
	}
}

// HTTPHandler handles HTTP log ingestion
func (lc *LogCollector) HTTPHandler(w http.ResponseWriter, r *http.Request) {
	var batch LogBatch
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	for _, entry := range batch.Logs {
		lc.AddLog(entry)
	}

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"accepted": len(batch.Logs),
	})
}

// SingleLogHandler handles single log entry ingestion
func (lc *LogCollector) SingleLogHandler(w http.ResponseWriter, r *http.Request) {
	var entry LogEntry
	if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	lc.AddLog(entry)

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "accepted",
	})
}

// HealthHandler returns the health status
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
	})
}

// LogService implements gRPC log service
type LogService struct {
	collector *LogCollector
	UnimplementedLogServiceServer
}

// UnimplementedLogServiceServer for forward compatibility
type UnimplementedLogServiceServer struct{}

func main() {
	clickhouseAddr := os.Getenv("CLICKHOUSE_ADDR")
	if clickhouseAddr == "" {
		clickhouseAddr = "localhost:9000"
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8081"
	}

	grpcAddr := os.Getenv("GRPC_ADDR")
	if grpcAddr == "" {
		grpcAddr = ":9091"
	}

	collector, err := NewLogCollector(clickhouseAddr)
	if err != nil {
		log.Printf("Warning: Could not connect to ClickHouse: %v", err)
		log.Println("Running in standalone mode without persistence")
		collector = &LogCollector{
			buffer:     make([]LogEntry, 0, 1000),
			bufferSize: 1000,
		}
	}

	// HTTP Server
	router := mux.NewRouter()
	router.HandleFunc("/health", HealthHandler).Methods("GET")
	router.HandleFunc("/v1/logs", collector.HTTPHandler).Methods("POST")
	router.HandleFunc("/v1/log", collector.SingleLogHandler).Methods("POST")

	httpServer := &http.Server{
		Addr:         httpAddr,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// gRPC Server
	grpcServer := grpc.NewServer()

	// Start servers
	go func() {
		log.Printf("Log Collector HTTP server listening on %s", httpAddr)
		if err := httpServer.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	go func() {
		lis, err := net.Listen("tcp", grpcAddr)
		if err != nil {
			log.Fatalf("Failed to listen on %s: %v", grpcAddr, err)
		}
		log.Printf("Log Collector gRPC server listening on %s", grpcAddr)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("gRPC server error: %v", err)
		}
	}()

	// Graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	collector.flush()
	httpServer.Shutdown(ctx)
	grpcServer.GracefulStop()

	log.Println("Shutdown complete")
}
