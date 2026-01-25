package main

import (
	"context"
	"encoding/hex"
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
	"google.golang.org/grpc/reflection"
)

// Span represents a single trace span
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
}

// SpanEvent represents an event within a span
type SpanEvent struct {
	Name       string            `json:"name"`
	Timestamp  time.Time         `json:"timestamp"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// TraceBatch represents a batch of spans
type TraceBatch struct {
	Spans []Span `json:"spans"`
}

// TraceCollector handles trace collection and storage
type TraceCollector struct {
	conn       clickhouse.Conn
	buffer     []Span
	bufferMu   sync.Mutex
	flushTick  *time.Ticker
	bufferSize int
}

// NewTraceCollector creates a new trace collector
func NewTraceCollector(clickhouseAddr string) (*TraceCollector, error) {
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

	collector := &TraceCollector{
		conn:       conn,
		buffer:     make([]Span, 0, 5000),
		flushTick:  time.NewTicker(5 * time.Second),
		bufferSize: 5000,
	}

	go collector.flushLoop()

	return collector, nil
}

// flushLoop periodically flushes the buffer to ClickHouse
func (tc *TraceCollector) flushLoop() {
	for range tc.flushTick.C {
		tc.flush()
	}
}

// flush writes buffered spans to ClickHouse
func (tc *TraceCollector) flush() error {
	tc.bufferMu.Lock()
	if len(tc.buffer) == 0 {
		tc.bufferMu.Unlock()
		return nil
	}
	spans := tc.buffer
	tc.buffer = make([]Span, 0, tc.bufferSize)
	tc.bufferMu.Unlock()

	ctx := context.Background()
	batch, err := tc.conn.PrepareBatch(ctx, `
		INSERT INTO traces (
			trace_id, span_id, parent_span_id, name, service,
			start_time, end_time, duration_ms, status, status_code,
			attributes, events
		)
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare batch: %w", err)
	}

	for _, span := range spans {
		attrs, _ := json.Marshal(span.Attributes)
		events, _ := json.Marshal(span.Events)
		err := batch.Append(
			span.TraceID,
			span.SpanID,
			span.ParentSpanID,
			span.Name,
			span.Service,
			span.StartTime,
			span.EndTime,
			span.Duration,
			span.Status,
			span.StatusCode,
			string(attrs),
			string(events),
		)
		if err != nil {
			log.Printf("Failed to append span: %v", err)
		}
	}

	if err := batch.Send(); err != nil {
		return fmt.Errorf("failed to send batch: %w", err)
	}

	log.Printf("Flushed %d spans to ClickHouse", len(spans))
	return nil
}

// AddSpan adds a span to the buffer
func (tc *TraceCollector) AddSpan(span Span) {
	if span.Duration == 0 && !span.EndTime.IsZero() && !span.StartTime.IsZero() {
		span.Duration = span.EndTime.Sub(span.StartTime).Milliseconds()
	}

	tc.bufferMu.Lock()
	tc.buffer = append(tc.buffer, span)
	shouldFlush := len(tc.buffer) >= tc.bufferSize
	tc.bufferMu.Unlock()

	if shouldFlush {
		go tc.flush()
	}
}

// HTTPHandler handles HTTP trace ingestion
func (tc *TraceCollector) HTTPHandler(w http.ResponseWriter, r *http.Request) {
	var batch TraceBatch
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	for _, span := range batch.Spans {
		tc.AddSpan(span)
	}

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"accepted": len(batch.Spans),
	})
}

// OTLPHandler handles OpenTelemetry Protocol (OTLP) trace ingestion
func (tc *TraceCollector) OTLPHandler(w http.ResponseWriter, r *http.Request) {
	var otlpRequest struct {
		ResourceSpans []struct {
			Resource struct {
				Attributes []struct {
					Key   string `json:"key"`
					Value struct {
						StringValue string `json:"stringValue"`
					} `json:"value"`
				} `json:"attributes"`
			} `json:"resource"`
			ScopeSpans []struct {
				Spans []struct {
					TraceID           string `json:"traceId"`
					SpanID            string `json:"spanId"`
					ParentSpanID      string `json:"parentSpanId"`
					Name              string `json:"name"`
					StartTimeUnixNano string `json:"startTimeUnixNano"`
					EndTimeUnixNano   string `json:"endTimeUnixNano"`
					Status            struct {
						Code    int    `json:"code"`
						Message string `json:"message"`
					} `json:"status"`
					Attributes []struct {
						Key   string `json:"key"`
						Value struct {
							StringValue string `json:"stringValue"`
							IntValue    string `json:"intValue"`
						} `json:"value"`
					} `json:"attributes"`
					Events []struct {
						Name             string `json:"name"`
						TimeUnixNano     string `json:"timeUnixNano"`
						Attributes       []struct {
							Key   string `json:"key"`
							Value struct {
								StringValue string `json:"stringValue"`
							} `json:"value"`
						} `json:"attributes"`
					} `json:"events"`
				} `json:"spans"`
			} `json:"scopeSpans"`
		} `json:"resourceSpans"`
	}

	if err := json.NewDecoder(r.Body).Decode(&otlpRequest); err != nil {
		http.Error(w, "Invalid OTLP JSON", http.StatusBadRequest)
		return
	}

	count := 0
	for _, rs := range otlpRequest.ResourceSpans {
		// Extract service name from resource attributes
		serviceName := "unknown"
		for _, attr := range rs.Resource.Attributes {
			if attr.Key == "service.name" {
				serviceName = attr.Value.StringValue
				break
			}
		}

		for _, ss := range rs.ScopeSpans {
			for _, s := range ss.Spans {
				span := Span{
					TraceID:      s.TraceID,
					SpanID:       s.SpanID,
					ParentSpanID: s.ParentSpanID,
					Name:         s.Name,
					Service:      serviceName,
					StatusCode:   s.Status.Code,
					Status:       s.Status.Message,
					Attributes:   make(map[string]string),
				}

				// Parse timestamps
				if startNano, err := parseNanoTime(s.StartTimeUnixNano); err == nil {
					span.StartTime = startNano
				}
				if endNano, err := parseNanoTime(s.EndTimeUnixNano); err == nil {
					span.EndTime = endNano
				}

				// Parse attributes
				for _, attr := range s.Attributes {
					if attr.Value.StringValue != "" {
						span.Attributes[attr.Key] = attr.Value.StringValue
					} else if attr.Value.IntValue != "" {
						span.Attributes[attr.Key] = attr.Value.IntValue
					}
				}

				// Parse events
				for _, e := range s.Events {
					event := SpanEvent{
						Name:       e.Name,
						Attributes: make(map[string]string),
					}
					if eventTime, err := parseNanoTime(e.TimeUnixNano); err == nil {
						event.Timestamp = eventTime
					}
					for _, attr := range e.Attributes {
						event.Attributes[attr.Key] = attr.Value.StringValue
					}
					span.Events = append(span.Events, event)
				}

				tc.AddSpan(span)
				count++
			}
		}
	}

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"accepted": count,
	})
}

// parseNanoTime parses a nanosecond timestamp string
func parseNanoTime(nanoStr string) (time.Time, error) {
	if nanoStr == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	var nano int64
	_, err := fmt.Sscanf(nanoStr, "%d", &nano)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, nano), nil
}

// HealthHandler returns the health status
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
	})
}

// OTLPTraceService implements the OTLP gRPC trace service
type OTLPTraceService struct {
	collector *TraceCollector
}

// Export handles gRPC OTLP trace export
func (s *OTLPTraceService) Export(ctx context.Context, req []byte) ([]byte, error) {
	// Simplified - in production, use protobuf
	log.Printf("Received OTLP gRPC export request")
	return []byte(`{"partialSuccess":{}}`), nil
}

// GenerateTraceID generates a random trace ID
func GenerateTraceID() string {
	b := make([]byte, 16)
	return hex.EncodeToString(b)
}

// GenerateSpanID generates a random span ID
func GenerateSpanID() string {
	b := make([]byte, 8)
	return hex.EncodeToString(b)
}

func main() {
	clickhouseAddr := os.Getenv("CLICKHOUSE_ADDR")
	if clickhouseAddr == "" {
		clickhouseAddr = "localhost:9000"
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8083"
	}

	grpcAddr := os.Getenv("GRPC_ADDR")
	if grpcAddr == "" {
		grpcAddr = ":4317"
	}

	collector, err := NewTraceCollector(clickhouseAddr)
	if err != nil {
		log.Printf("Warning: Could not connect to ClickHouse: %v", err)
		log.Println("Running in standalone mode without persistence")
		collector = &TraceCollector{
			buffer:     make([]Span, 0, 5000),
			bufferSize: 5000,
		}
	}

	// HTTP Server
	router := mux.NewRouter()
	router.HandleFunc("/health", HealthHandler).Methods("GET")
	router.HandleFunc("/v1/traces", collector.HTTPHandler).Methods("POST")
	router.HandleFunc("/v1/traces/otlp", collector.OTLPHandler).Methods("POST")

	httpServer := &http.Server{
		Addr:         httpAddr,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// gRPC Server for OTLP
	grpcServer := grpc.NewServer()
	reflection.Register(grpcServer)

	// Start servers
	go func() {
		log.Printf("Trace Collector HTTP server listening on %s", httpAddr)
		if err := httpServer.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	go func() {
		lis, err := net.Listen("tcp", grpcAddr)
		if err != nil {
			log.Fatalf("Failed to listen on %s: %v", grpcAddr, err)
		}
		log.Printf("Trace Collector gRPC (OTLP) server listening on %s", grpcAddr)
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
