package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/google/uuid"
)

// AlertRule defines a single alert rule
type AlertRule struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        string            `json:"type"` // metric, log, trace
	Query       string            `json:"query"`
	Condition   AlertCondition    `json:"condition"`
	Severity    string            `json:"severity"` // critical, warning, info
	Interval    time.Duration     `json:"interval"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	Enabled     bool              `json:"enabled"`
}

// AlertCondition defines when an alert should fire
type AlertCondition struct {
	Operator  string  `json:"operator"` // gt, lt, eq, ne, gte, lte
	Threshold float64 `json:"threshold"`
	For       string  `json:"for"` // Duration the condition must be true
}

// Alert represents an active or resolved alert
type Alert struct {
	ID         string            `json:"id"`
	RuleID     string            `json:"rule_id"`
	RuleName   string            `json:"rule_name"`
	Severity   string            `json:"severity"`
	Status     string            `json:"status"` // firing, resolved
	Message    string            `json:"message"`
	Value      float64           `json:"value"`
	Threshold  float64           `json:"threshold"`
	Labels     map[string]string `json:"labels"`
	FiredAt    time.Time         `json:"fired_at"`
	ResolvedAt *time.Time        `json:"resolved_at,omitempty"`
}

// AlertManager manages alert rules and evaluations
type AlertManager struct {
	conn      clickhouse.Conn
	rules     map[string]*AlertRule
	alerts    map[string]*Alert
	rulesMu   sync.RWMutex
	alertsMu  sync.RWMutex
	stopCh    chan struct{}
	notifiers []AlertNotifier
}

// AlertNotifier interface for sending alerts
type AlertNotifier interface {
	Send(alert *Alert) error
}

// WebhookNotifier sends alerts to a webhook
type WebhookNotifier struct {
	URL     string
	Headers map[string]string
}

// Send implements AlertNotifier
func (w *WebhookNotifier) Send(alert *Alert) error {
	// Implementation would make HTTP POST to webhook URL
	log.Printf("Alert: [%s] %s - %s", alert.Severity, alert.RuleName, alert.Message)
	return nil
}

// NewAlertManager creates a new alert manager
func NewAlertManager(conn clickhouse.Conn) *AlertManager {
	am := &AlertManager{
		conn:      conn,
		rules:     make(map[string]*AlertRule),
		alerts:    make(map[string]*Alert),
		stopCh:    make(chan struct{}),
		notifiers: make([]AlertNotifier, 0),
	}

	// Add default console notifier
	am.notifiers = append(am.notifiers, &WebhookNotifier{})

	return am
}

// AddRule adds an alert rule
func (am *AlertManager) AddRule(rule *AlertRule) {
	if rule.ID == "" {
		rule.ID = uuid.New().String()
	}
	if rule.Interval == 0 {
		rule.Interval = 1 * time.Minute
	}

	am.rulesMu.Lock()
	am.rules[rule.ID] = rule
	am.rulesMu.Unlock()
}

// RemoveRule removes an alert rule
func (am *AlertManager) RemoveRule(id string) {
	am.rulesMu.Lock()
	delete(am.rules, id)
	am.rulesMu.Unlock()
}

// Start begins alert evaluation
func (am *AlertManager) Start() {
	ticker := time.NewTicker(30 * time.Second)
	go func() {
		for {
			select {
			case <-ticker.C:
				am.evaluateRules()
			case <-am.stopCh:
				ticker.Stop()
				return
			}
		}
	}()
}

// Stop stops alert evaluation
func (am *AlertManager) Stop() {
	close(am.stopCh)
}

// evaluateRules evaluates all alert rules
func (am *AlertManager) evaluateRules() {
	am.rulesMu.RLock()
	rules := make([]*AlertRule, 0, len(am.rules))
	for _, rule := range am.rules {
		if rule.Enabled {
			rules = append(rules, rule)
		}
	}
	am.rulesMu.RUnlock()

	for _, rule := range rules {
		am.evaluateRule(rule)
	}
}

// evaluateRule evaluates a single alert rule
func (am *AlertManager) evaluateRule(rule *AlertRule) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var value float64
	var err error

	switch rule.Type {
	case "metric":
		value, err = am.evaluateMetricRule(ctx, rule)
	case "log":
		value, err = am.evaluateLogRule(ctx, rule)
	case "trace":
		value, err = am.evaluateTraceRule(ctx, rule)
	default:
		return
	}

	if err != nil {
		log.Printf("Error evaluating rule %s: %v", rule.Name, err)
		return
	}

	shouldFire := am.checkCondition(value, rule.Condition)
	alertKey := rule.ID

	am.alertsMu.Lock()
	existingAlert := am.alerts[alertKey]

	if shouldFire {
		if existingAlert == nil || existingAlert.Status == "resolved" {
			// Fire new alert
			alert := &Alert{
				ID:        uuid.New().String(),
				RuleID:    rule.ID,
				RuleName:  rule.Name,
				Severity:  rule.Severity,
				Status:    "firing",
				Message:   fmt.Sprintf("%s: value %.2f %s threshold %.2f", rule.Name, value, rule.Condition.Operator, rule.Condition.Threshold),
				Value:     value,
				Threshold: rule.Condition.Threshold,
				Labels:    rule.Labels,
				FiredAt:   time.Now(),
			}
			am.alerts[alertKey] = alert
			am.alertsMu.Unlock()

			// Notify
			for _, notifier := range am.notifiers {
				notifier.Send(alert)
			}

			// Store in ClickHouse
			am.storeAlert(alert)
		} else {
			am.alertsMu.Unlock()
		}
	} else {
		if existingAlert != nil && existingAlert.Status == "firing" {
			// Resolve alert
			now := time.Now()
			existingAlert.Status = "resolved"
			existingAlert.ResolvedAt = &now
			am.alertsMu.Unlock()

			for _, notifier := range am.notifiers {
				notifier.Send(existingAlert)
			}

			am.storeAlert(existingAlert)
		} else {
			am.alertsMu.Unlock()
		}
	}
}

// evaluateMetricRule evaluates a metric-based alert rule
func (am *AlertManager) evaluateMetricRule(ctx context.Context, rule *AlertRule) (float64, error) {
	if am.conn == nil {
		return 0, fmt.Errorf("no database connection")
	}

	// Example query: avg(value) for a metric over last 5 minutes
	query := fmt.Sprintf(`
		SELECT avg(value) FROM metrics
		WHERE name = '%s' AND timestamp > now() - INTERVAL 5 MINUTE
	`, rule.Query)

	var value float64
	err := am.conn.QueryRow(ctx, query).Scan(&value)
	return value, err
}

// evaluateLogRule evaluates a log-based alert rule
func (am *AlertManager) evaluateLogRule(ctx context.Context, rule *AlertRule) (float64, error) {
	if am.conn == nil {
		return 0, fmt.Errorf("no database connection")
	}

	// Count matching logs
	query := fmt.Sprintf(`
		SELECT count() FROM logs
		WHERE %s AND timestamp > now() - INTERVAL 5 MINUTE
	`, rule.Query)

	var count uint64
	err := am.conn.QueryRow(ctx, query).Scan(&count)
	return float64(count), err
}

// evaluateTraceRule evaluates a trace-based alert rule
func (am *AlertManager) evaluateTraceRule(ctx context.Context, rule *AlertRule) (float64, error) {
	if am.conn == nil {
		return 0, fmt.Errorf("no database connection")
	}

	// Example: error rate or latency percentile
	query := fmt.Sprintf(`
		SELECT %s FROM traces
		WHERE start_time > now() - INTERVAL 5 MINUTE
	`, rule.Query)

	var value float64
	err := am.conn.QueryRow(ctx, query).Scan(&value)
	return value, err
}

// checkCondition checks if a value meets the alert condition
func (am *AlertManager) checkCondition(value float64, cond AlertCondition) bool {
	switch cond.Operator {
	case "gt":
		return value > cond.Threshold
	case "gte":
		return value >= cond.Threshold
	case "lt":
		return value < cond.Threshold
	case "lte":
		return value <= cond.Threshold
	case "eq":
		return value == cond.Threshold
	case "ne":
		return value != cond.Threshold
	default:
		return false
	}
}

// storeAlert stores an alert in ClickHouse
func (am *AlertManager) storeAlert(alert *Alert) error {
	if am.conn == nil {
		return nil
	}

	labels, _ := json.Marshal(alert.Labels)
	_, err := am.conn.Exec(context.Background(), `
		INSERT INTO alerts (id, timestamp, rule_name, severity, message, service, status, labels, resolved_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, alert.ID, alert.FiredAt, alert.RuleName, alert.Severity, alert.Message,
		alert.Labels["service"], alert.Status, string(labels), alert.ResolvedAt)

	return err
}

// GetAlerts returns current alerts
func (am *AlertManager) GetAlerts() []*Alert {
	am.alertsMu.RLock()
	defer am.alertsMu.RUnlock()

	alerts := make([]*Alert, 0, len(am.alerts))
	for _, alert := range am.alerts {
		alerts = append(alerts, alert)
	}
	return alerts
}

// GetRules returns all alert rules
func (am *AlertManager) GetRules() []*AlertRule {
	am.rulesMu.RLock()
	defer am.rulesMu.RUnlock()

	rules := make([]*AlertRule, 0, len(am.rules))
	for _, rule := range am.rules {
		rules = append(rules, rule)
	}
	return rules
}

// HTTP Handlers

// AlertsHandler handles alert queries
func (am *AlertManager) AlertsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		alerts := am.GetAlerts()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"alerts": alerts,
			"count":  len(alerts),
		})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// RulesHandler handles alert rule management
func (am *AlertManager) RulesHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		rules := am.GetRules()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"rules": rules,
			"count": len(rules),
		})

	case "POST":
		var rule AlertRule
		if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		rule.Enabled = true
		am.AddRule(&rule)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{
			"id":     rule.ID,
			"status": "created",
		})

	case "DELETE":
		id := r.URL.Query().Get("id")
		if id == "" {
			http.Error(w, "id required", http.StatusBadRequest)
			return
		}
		am.RemoveRule(id)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// DefaultAlertRules returns a set of default alert rules
func DefaultAlertRules() []*AlertRule {
	return []*AlertRule{
		{
			Name:     "High Error Rate",
			Type:     "trace",
			Query:    "countIf(status_code >= 500) * 100.0 / count()",
			Condition: AlertCondition{
				Operator:  "gt",
				Threshold: 5.0, // 5% error rate
			},
			Severity: "critical",
			Interval: 1 * time.Minute,
			Labels: map[string]string{
				"category": "availability",
			},
		},
		{
			Name:     "High Latency P95",
			Type:     "trace",
			Query:    "quantile(0.95)(duration_ms)",
			Condition: AlertCondition{
				Operator:  "gt",
				Threshold: 1000, // 1 second
			},
			Severity: "warning",
			Interval: 1 * time.Minute,
			Labels: map[string]string{
				"category": "performance",
			},
		},
		{
			Name:     "Error Log Spike",
			Type:     "log",
			Query:    "level = 'error'",
			Condition: AlertCondition{
				Operator:  "gt",
				Threshold: 100, // More than 100 errors in 5 min
			},
			Severity: "warning",
			Interval: 1 * time.Minute,
			Labels: map[string]string{
				"category": "errors",
			},
		},
	}
}
