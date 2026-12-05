// Package app composes the Alpha HTTP handlers and their runtime dependencies.
package app

import (
	"context"
	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/api"
	"github.com/puchkovs/gateway-core/internal/catalog"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/execution"
	"github.com/puchkovs/gateway-core/internal/planner"
	"github.com/puchkovs/gateway-core/internal/telemetry"
	"io"
)

func Build(c config.Config, peppers map[int][]byte, consume api.PlanConsumer, logger *telemetry.Logger) (*api.Foundation, error) {
	snapshot, err := catalog.New(c)
	if err != nil {
		return nil, err
	}
	return handlers(c, peppers, snapshot, consume, logger)
}

type Runtime struct {
	*api.Foundation
	runner *execution.Runner
}

func (r *Runtime) Shutdown(ctx context.Context) error { return r.runner.Shutdown(ctx) }

func (r *Runtime) CloseIdleConnections() { r.runner.CloseIdleConnections() }

func BuildExecution(c config.Config, peppers map[int][]byte, logger *telemetry.Logger) (*Runtime, error) {
	snapshot, err := catalog.New(c)
	if err != nil {
		return nil, err
	}
	runner, err := execution.New(c, snapshot, logger)
	if err != nil {
		return nil, err
	}
	foundation, err := handlers(c, peppers, snapshot, runner.ExecuteForDelivery, logger, runner.OpenStream)
	if err != nil {
		return nil, err
	}
	foundation = foundation.WithReadiness(runner.Ready)
	if logger != nil {
		foundation = foundation.WithMetrics(func(w io.Writer) error {
			active, queued := runner.AdmissionCounts()
			return logger.WriteMetrics(w, active, queued)
		})
	}
	return &Runtime{foundation, runner}, nil
}

func handlers(c config.Config, peppers map[int][]byte, snapshot *catalog.Snapshot, consume api.PlanConsumer, logger *telemetry.Logger, streams ...api.StreamConsumer) (*api.Foundation, error) {
	store, err := access.New(c, peppers)
	if err != nil {
		return nil, err
	}
	return api.New(c, store, planner.New(snapshot), consume, logger, streams...)
}
