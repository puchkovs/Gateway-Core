package execution

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/domain"
)

const tokenUnit int64 = int64(time.Minute)

type bucket struct {
	balance int64
	last    time.Time
}

// A token costs one minute in nanounits. Each elapsed nanosecond earns rpm
// nanounits, preserving fractional credits without drift or multiplication overflow.
func (b *bucket) take(now time.Time, rpm int) (time.Duration, bool) {
	capacity := int64(rpm) * tokenUnit
	if b.last.IsZero() {
		b.last = now
		b.balance = capacity
	}
	if elapsed := now.Sub(b.last); elapsed > 0 {
		b.balance = min(capacity, b.balance+int64(min(elapsed, time.Minute))*int64(rpm))
		b.last = now
	}
	if b.balance >= tokenUnit {
		b.balance -= tokenUnit
		return 0, true
	}
	return time.Duration((tokenUnit - b.balance + int64(rpm) - 1) / int64(rpm)), false
}

type ticket struct {
	tenant  domain.TenantID
	attempt bool
}

type admission struct {
	mu       sync.Mutex
	limits   config.Admission
	rpm      int
	now      func() time.Time
	changed  chan struct{}
	waiters  []*ticket
	queued   map[domain.TenantID]int
	active   map[domain.TenantID]int
	running  map[*context.CancelFunc]struct{}
	used     map[domain.DeploymentID]int
	keys     map[string]*bucket
	draining bool
}

func newAdmission(c config.Config) *admission {
	a := &admission{limits: c.Admission, rpm: c.Limits.RpmPerKey, now: time.Now, changed: make(chan struct{}),
		queued: make(map[domain.TenantID]int), active: make(map[domain.TenantID]int),
		used: make(map[domain.DeploymentID]int), keys: make(map[string]*bucket), running: make(map[*context.CancelFunc]struct{})}
	for _, k := range c.Keys {
		a.keys[k.ID] = &bucket{}
	}
	return a
}

func (a *admission) signal() { close(a.changed); a.changed = make(chan struct{}) }

// Capacity checks, queue mutations and grants are serialized. A class has a
// FIFO; waiting for a deployment cannot block release of a logical request.
func (a *admission) wait(ctx context.Context, t *ticket, grant func() (bool, error)) error {
	deadline := time.Now().Add(milliseconds(a.limits.QueueWaitMs))
	queued := false
	a.mu.Lock()
	defer func() {
		if queued {
			i := slices.Index(a.waiters, t)
			a.waiters = slices.Delete(a.waiters, i, i+1)
			a.queued[t.tenant]--
			if a.queued[t.tenant] == 0 {
				delete(a.queued, t.tenant)
			}
			a.signal()
		}
		a.mu.Unlock()
	}()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if a.draining {
			return domain.Err(domain.GatewayOverloaded)
		}
		if queued && !time.Now().Before(deadline) {
			return domain.Err(domain.GatewayConcurrencyLimit)
		}
		var first *ticket
		for _, w := range a.waiters {
			if w.attempt == t.attempt {
				first = w
				break
			}
		}
		if first == nil || first == t {
			ok, err := grant()
			if ok || err != nil {
				return err
			}
		}
		if !queued {
			if len(a.waiters) >= a.limits.QueueGlobal || a.queued[t.tenant] >= a.limits.QueueTenant {
				return domain.Err(domain.GatewayConcurrencyLimit)
			}
			a.waiters = append(a.waiters, t)
			a.queued[t.tenant]++
			queued = true
		}
		notify := a.changed
		a.mu.Unlock()
		timer := time.NewTimer(time.Until(deadline))
		select {
		case <-notify:
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
		a.mu.Lock()
	}
}

func (a *admission) begin(ctx context.Context, p domain.RequestPlan) (context.Context, func(), error) {
	tenant := p.TenantID()
	ctx, cancel := context.WithDeadline(ctx, p.Deadline())
	err := a.wait(ctx, &ticket{tenant: tenant}, func() (bool, error) {
		if len(a.running) >= a.limits.ActiveGlobal || a.active[tenant] >= a.limits.ActiveTenant {
			return false, nil
		}
		b := a.keys[p.KeyID()]
		if b == nil {
			return false, domain.Err(domain.PermissionDenied)
		}
		if wait, ok := b.take(a.now(), a.rpm); !ok {
			return false, domain.RateError{Wait: wait}
		}
		a.active[tenant]++
		a.running[&cancel] = struct{}{}
		return true, nil
	})
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return ctx, sync.OnceFunc(func() {
		cancel()
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.running, &cancel)
		a.active[tenant]--
		if a.active[tenant] == 0 {
			delete(a.active, tenant)
		}
		a.signal()
	}), nil
}

func (a *admission) acquire(ctx context.Context, tenant domain.TenantID, candidates []binding) (binding, func(), error) {
	var selected binding
	err := a.wait(ctx, &ticket{tenant: tenant, attempt: true}, func() (bool, error) {
		for _, b := range candidates {
			id := b.deployment.ID()
			if a.used[id] < a.limits.PerDeployment {
				selected = b
				a.used[id]++
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		return binding{}, nil, err
	}
	return selected, sync.OnceFunc(func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		id := selected.deployment.ID()
		a.used[id]--
		if a.used[id] == 0 {
			delete(a.used, id)
		}
		a.signal()
	}), nil
}

func (a *admission) counts() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.running), len(a.waiters)
}

func (a *admission) activeRequests() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.running)
}

func (a *admission) ready() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.draining
}

func (a *admission) shutdown(ctx context.Context) error {
	a.mu.Lock()
	a.draining = true
	a.signal()
	for len(a.running) != 0 {
		ch := a.changed
		a.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			a.mu.Lock()
			for cancel := range a.running {
				(*cancel)()
			}
			a.mu.Unlock()
			return ctx.Err()
		}
		a.mu.Lock()
	}
	a.mu.Unlock()
	return nil
}
