// Package app is the composition root for embedded F1 HTTP foundations.
package app

import (
	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/api"
	"github.com/puchkovs/gateway-core/internal/catalog"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/planner"
	"github.com/puchkovs/gateway-core/internal/telemetry"
)

func Build(c config.Config, peppers map[int][]byte, consume api.PlanConsumer, logger *telemetry.Logger) (*api.Foundation, error) {
	catalog, e := catalog.New(c)
	if e != nil {
		return nil, e
	}
	access, e := access.New(c, peppers)
	if e != nil {
		return nil, e
	}
	return api.New(c, access, planner.New(catalog), consume, logger)
}
