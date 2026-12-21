// Package metrics registers and exposes Prometheus metrics for ltsocks.
package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds process-wide SOCKS5 metrics. Labels are limited to fixed values
// so the endpoint cannot create unbounded time series from client input.
type Metrics struct {
	registry *prometheus.Registry

	connectionsTotal      prometheus.Counter
	activeConnections     prometheus.Gauge
	authorizationAttempts *prometheus.CounterVec
	handshakes            *prometheus.CounterVec
	requests              *prometheus.CounterVec
	bytesTransferred      *prometheus.CounterVec
	errors                *prometheus.CounterVec
	connectionDuration    prometheus.Histogram
}

// New creates and registers the application's Prometheus collectors.
func New() *Metrics {
	registry := prometheus.NewRegistry()
	m := &Metrics{
		registry: registry,
		connectionsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ltsocks_connections_total",
			Help: "Total accepted client connections.",
		}),
		activeConnections: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "ltsocks_active_connections",
			Help: "Current client connections being handled.",
		}),
		authorizationAttempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ltsocks_authorization_attempts_total",
			Help: "SOCKS5 username/password authentication outcomes.",
		}, []string{"result"}),
		handshakes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ltsocks_handshakes_total",
			Help: "SOCKS5 method negotiation outcomes.",
		}, []string{"result"}),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ltsocks_requests_total",
			Help: "SOCKS5 requests by command and outcome.",
		}, []string{"command", "result"}),
		bytesTransferred: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ltsocks_bytes_transferred_total",
			Help: "Bytes copied through proxy tunnels.",
		}, []string{"direction"}),
		errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ltsocks_connection_errors_total",
			Help: "Connection failures by processing stage.",
		}, []string{"stage"}),
		connectionDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "ltsocks_connection_duration_seconds",
			Help:    "Duration of client connections.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		}),
	}
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.connectionsTotal,
		m.activeConnections,
		m.authorizationAttempts,
		m.handshakes,
		m.requests,
		m.bytesTransferred,
		m.errors,
		m.connectionDuration,
	)
	m.authorizationAttempts.WithLabelValues("success")
	m.authorizationAttempts.WithLabelValues("failure")
	return m
}

// AuthorizationAttempt records the outcome of a username/password attempt.
func (m *Metrics) AuthorizationAttempt(success bool) {
	result := "failure"
	if success {
		result = "success"
	}
	m.authorizationAttempts.WithLabelValues(result).Inc()
}

// ConnectionOpened tracks a newly accepted client connection.
func (m *Metrics) ConnectionOpened() {
	m.connectionsTotal.Inc()
	m.activeConnections.Inc()
}

// ConnectionClosed tracks a completed client connection and its lifetime.
func (m *Metrics) ConnectionClosed(duration time.Duration) {
	m.activeConnections.Dec()
	m.connectionDuration.Observe(duration.Seconds())
}

// Handshake records the result of a SOCKS5 method negotiation.
func (m *Metrics) Handshake(success bool) {
	result := "failure"
	if success {
		result = "success"
	}
	m.handshakes.WithLabelValues(result).Inc()
}

// Request records a parsed SOCKS5 request and its final outcome.
func (m *Metrics) Request(command, result string) {
	if command != "connect" && command != "unsupported" {
		command = "unknown"
	}
	if result != "success" {
		result = "failure"
	}
	m.requests.WithLabelValues(command, result).Inc()
}

// BytesTransferred records bytes copied in a proxy direction.
func (m *Metrics) BytesTransferred(direction string, count int64) {
	if count <= 0 {
		return
	}
	if direction != "client_to_target" && direction != "target_to_client" {
		direction = "other"
	}
	m.bytesTransferred.WithLabelValues(direction).Add(float64(count))
}

// Error records a failure at a fixed server stage.
func (m *Metrics) Error(stage string) {
	switch stage {
	case "handshake", "request", "dial", "reply", "proxy":
	default:
		stage = "other"
	}
	m.errors.WithLabelValues(stage).Inc()
}

// Handler returns an HTTP handler exposing the default metrics endpoint.
func (m *Metrics) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{}))
	return mux
}
