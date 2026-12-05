// Package planner authorizes and prepares candidates without dispatching requests.
package planner

import (
	"context"
	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/catalog"
	"github.com/puchkovs/gateway-core/internal/domain"
	"time"
)

type Planner struct{ catalog *catalog.Snapshot }

func New(c *catalog.Snapshot) *Planner { return &Planner{catalog: c} }
func (p *Planner) Discover(s access.Subject) []domain.ModelAlias {
	out := []domain.ModelAlias{}
	for _, id := range p.catalog.Aliases() {
		if !s.Allows(domain.Models, id, "") {
			continue
		}
		a, _ := p.catalog.Resolve(id)
		for _, target := range a.Targets() {
			if s.Allows(domain.Chat, id, target.ID()) {
				out = append(out, id)
				break
			}
		}
	}
	return out
}
func (p *Planner) Plan(ctx context.Context, s access.Subject, r domain.Request) (domain.RequestPlan, error) {
	if e := ctx.Err(); e != nil {
		if e == context.DeadlineExceeded {
			return domain.RequestPlan{}, domain.Err(domain.DeadlineExceeded)
		}
		return domain.RequestPlan{}, domain.Err(domain.Cancelled)
	}
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 120*time.Second {
		return domain.RequestPlan{}, domain.Err(domain.InvalidRequest)
	}
	if !s.Allows(domain.Chat, r.Chat().Model(), "") {
		return domain.RequestPlan{}, domain.Err(domain.PermissionDenied)
	}
	a, ok := p.catalog.Resolve(r.Chat().Model())
	if !ok {
		return domain.RequestPlan{}, domain.Err(domain.UnknownModel)
	}
	allowed := []domain.Candidate{}
	eligible := false
	for _, target := range a.Targets() {
		if !s.Allows(domain.Chat, a.ID(), target.ID()) {
			continue
		}
		eligible = true
		d, ok := p.catalog.Deployment(target.ID())
		if ok && d.Supports(r.Chat()) {
			allowed = append(allowed, target)
		}
	}
	if len(allowed) == 0 {
		code := domain.PermissionDenied
		if eligible {
			code = domain.UnsupportedCapability
		}
		return domain.RequestPlan{}, domain.Err(code)
	}
	return domain.NewPlan(domain.PlanInput{KeyID: s.KeyID(), Request: r, Principal: s.Principal(), Tenant: s.Tenant(), ConfigRevision: p.catalog.Revision(), AliasRevision: a.Revision(), Candidates: allowed, MaxAttempts: p.catalog.Attempts(), ReplayPolicy: p.catalog.ReplayPolicy(), Deadline: deadline, Profile: domain.Chat1})
}
