// Package telemetry implements metadata-only logging, without exporters.
package telemetry

import (
	"errors"
	"github.com/puchkovs/gateway-core/internal/domain"
	"io"
	"log/slog"
	"time"
)

// Logger intentionally exposes no arbitrary message, attribute or error sink.
// This limits the F0 surface to fixed events; it is not a general redactor.
type Logger struct{ log *slog.Logger }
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
	return &Logger{log: slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: l}))}, nil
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
