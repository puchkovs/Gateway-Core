// Package telemetry implements metadata-only logging, without exporters.
package telemetry

import (
	"errors"
	"fmt"
	"github.com/puchkovs/gateway-core/internal/domain"
	"io"
	"log/slog"
	"time"
)

// Logger intentionally exposes no arbitrary message, attribute or error sink.
// This limits the F0 surface to fixed events; it is not a general redactor.
type Logger struct {
	log     *slog.Logger
	metrics *metrics
}
type Event uint8

const (
	ConfigurationValidated Event = iota
	ConfigurationRejected
)

func New(w io.Writer, level string) (*Logger, error) {
	var l slog.Level
	switch level {
	case "debug":
		l = slog.LevelDebug
	case "info":
		l = slog.LevelInfo
	case "warn":
		l = slog.LevelWarn
	case "error":
		l = slog.LevelError
	default:
		return nil, errors.New("logging: invalid_level")
	}
	return &Logger{metrics: newMetrics(), log: slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: l}))}, nil
}
func (l *Logger) Record(e Event) {
	switch e {
	case ConfigurationValidated:
		l.log.Info("configuration_validated", slog.Int("config_schema", 1))
	case ConfigurationRejected:
		l.log.Warn("configuration_rejected", slog.Int("config_schema", 1))
	default:
		l.log.Warn("unknown_event")
	}
}

// Request accepts only validated gateway identity and fixed typed metadata.
func (l *Logger) Request(id domain.RequestID, op domain.Operation, outcome domain.Code, status int, latency time.Duration) {
	if !domain.ValidRequestID(id) {
		return
	}
	operation := "unknown"
	if op == domain.Chat || op == domain.Models {
		operation = string(op)
	}
	if status < 100 || status > 599 {
		status = 500
	}
	if latency < 0 {
		latency = 0
	}
	if latency > 120*time.Second {
		latency = 120 * time.Second
	}
	code := outcome.String()
	if outcome == 0 {
		code = "success"
	}
	if op == domain.Chat && outcome != domain.InvalidAPIKey {
		l.metrics.add("gateway_requests_total", fmt.Sprintf("outcome=%q", code), 1)
		l.metrics.observe("gateway_request_duration_seconds", "", latency)
	}
	switch outcome {
	case domain.GatewayConcurrencyLimit, domain.GatewayOverloaded, domain.GatewayRateLimit:
		l.metrics.add("gateway_admission_rejections_total", fmt.Sprintf("reason=%q", code), 1)
	case domain.DeadlineExceeded, domain.UpstreamTimeout:
		l.metrics.add("gateway_deadline_exhausted_total", "", 1)
	case domain.InvalidAPIKey:
		if op == domain.Chat {
			l.metrics.add("gateway_auth_denials_total", "", 1)
		}
	}
	l.log.Info("request_completed", slog.String("request_id", string(id)), slog.String("operation", operation), slog.String("outcome", code), slog.Int("http_status", status), slog.Float64("duration_seconds", latency.Seconds()))
}

// Attempt records a fixed metadata event without provider IDs or payloads.
func (l *Logger) Attempt(id domain.RequestID, outcome domain.AttemptError, latency time.Duration) {
	if !domain.ValidRequestID(id) {
		return
	}
	code := outcome.Code().String()
	certainty, send, stage := outcome.Certainty(), outcome.SendState(), outcome.Stage()
	status, _ := outcome.HTTPStatus()
	if outcome.Code() == 0 {
		code = "success"
		certainty, send, stage, status = domain.Completed, domain.Sent, domain.StageBody, 200
	}
	if certainty > domain.Completed || send > domain.Sent {
		return
	}
	l.log.Info("attempt_completed", slog.String("request_id", string(id)), slog.String("outcome", code),
		slog.String("certainty", [...]string{"unknown", "not_dispatched", "rejected", "completed"}[certainty]),
		slog.String("send_state", [...]string{"unknown", "not_sent", "sent"}[send]), slog.String("stage", string(stage)),
		slog.Int("upstream_status", status), slog.Float64("duration_seconds", min(max(0, latency), 120*time.Second).Seconds()))
}

// Stream records lifecycle timing and terminal metadata without event data.
func (l *Logger) Stream(id domain.RequestID, o domain.StreamOutcome) {
	if !domain.ValidRequestID(id) {
		return
	}
	code := o.Code.String()
	if o.Code == 0 {
		code = "success"
	}
	l.metrics.add("gateway_streams_total", fmt.Sprintf("outcome=%q", code), 1)
	if o.FirstTextLatency > 0 {
		l.metrics.observe("gateway_ttft_seconds", "", o.FirstTextLatency)
	}
	if o.UpstreamTTFT > 0 {
		l.metrics.observe("gateway_upstream_ttft_seconds", "", o.UpstreamTTFT)
	}
	if o.UpstreamDuration > 0 {
		l.metrics.observe("gateway_upstream_duration_seconds", "", o.UpstreamDuration)
	}
	l.log.Info("stream_completed", slog.String("request_id", string(id)), slog.String("outcome", code),
		slog.Int("certainty", int(o.Certainty)), slog.Int("delivery", int(o.Delivery)),
		slog.Int("usage_completeness", int(o.Usage)), slog.Bool("cancelled", o.Cancelled),
		slog.Bool("cleanup_failed", o.CleanupFailed), slog.Float64("headers_seconds", o.HeadersLatency.Seconds()),
		slog.Float64("first_provider_seconds", o.FirstProviderLatency.Seconds()),
		slog.Float64("first_public_seconds", o.FirstPublicLatency.Seconds()), slog.Float64("duration_seconds", o.Duration.Seconds()))
}

func (l *Logger) StreamStarted(id domain.RequestID) {
	if domain.ValidRequestID(id) {
		l.log.Info("stream_started", slog.String("request_id", string(id)))
	}
}

// RouteAttempt records a bounded attempt ordinal and route decision.
func (l *Logger) RouteAttempt(id domain.RequestID, ordinal int, fallback, streamOpened bool, active int, err error, duration time.Duration) {
	if !domain.ValidRequestID(id) || ordinal < 1 || ordinal > 3 {
		return
	}
	code := "success"
	var attempt domain.AttemptError
	certainty := domain.Completed
	if streamOpened {
		code = "stream_open"
		certainty = domain.CertaintyUnknown
	}
	stage := domain.StageUnknown
	send := domain.SendUnknown
	status := 0
	if err == nil {
		send = domain.Sent
		status = 200
		stage = domain.StageBody
		if streamOpened {
			stage = domain.StageHeaders
		}
	}
	if err != nil {
		code = "internal_error"
		certainty = domain.CertaintyUnknown
		if errors.As(err, &attempt) {
			code = attempt.Code().String()
			certainty = attempt.Certainty()
			stage = attempt.Stage()
			send = attempt.SendState()
			status, _ = attempt.HTTPStatus()
		}
	}
	l.metrics.add("gateway_attempt_allocations_total", "", 1)
	if send != domain.NotSent {
		l.metrics.add("gateway_attempts_total", "", 1)
		if !streamOpened {
			l.metrics.observe("gateway_upstream_duration_seconds", "", duration)
		}
	}
	if ordinal > 1 {
		l.metrics.add("gateway_retries_total", "", 1)
	}
	if fallback {
		l.metrics.add("gateway_fallbacks_total", "", 1)
	}
	if err != nil && send != domain.NotSent {
		l.metrics.add("gateway_provider_errors_total", fmt.Sprintf("code=%q", code), 1)
	}
	l.metrics.observe("gateway_attempt_duration_seconds", "", duration)
	l.log.Info("attempt_completed", slog.String("request_id", string(id)), slog.Int("attempt", ordinal),
		slog.Bool("retry", ordinal > 1), slog.Bool("fallback", fallback), slog.String("outcome", code),
		slog.Int("certainty", int(certainty)), slog.Int("send_state", int(send)), slog.String("stage", string(stage)), slog.Int("upstream_status", status), slog.Int("active_requests", active), slog.Float64("duration_seconds", duration.Seconds()))
}
