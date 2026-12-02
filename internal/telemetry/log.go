// Package telemetry implements metadata-only F0 logging, without exporters.
package telemetry

import (
	"errors"
	"io"
	"log/slog"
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
