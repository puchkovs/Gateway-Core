package execution

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/puchkovs/gateway-core/internal/domain"
)

type executeAttempt func(context.Context, binding) (domain.EventStream, error)

type admittedStream struct {
	domain.EventStream
	release func()
}

func (s admittedStream) Close() error {
	defer s.release()
	return s.EventStream.Close()
}

func (r *Runner) Ready() bool { return len(r.bindings) > 0 && r.admission.ready() }

func (r *Runner) Shutdown(ctx context.Context) error {
	bounded, cancel := context.WithTimeout(ctx, milliseconds(r.shutdown.DrainMs))
	defer cancel()
	err := r.admission.shutdown(bounded)
	if err != nil {
		cleanup, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), milliseconds(r.shutdown.CleanupMs))
		defer cancelCleanup()
		_ = r.admission.shutdown(cleanup)
	}
	r.CloseIdleConnections()
	return err
}

// Only proven pre-write network failures in this profile are eligible. Explicit
// upstream rate/auth rejection has no certified safe replay contract in Alpha.
func replayAllowed(err error) bool {
	var outcome domain.AttemptError
	return errors.As(err, &outcome) && outcome.Certainty() == domain.NotDispatched &&
		outcome.SendState() == domain.NotSent &&
		(outcome.Stage() == domain.StageDial && (outcome.Code() == domain.OutcomeUnknown || outcome.Code() == domain.UpstreamTimeout) ||
			outcome.Stage() == domain.StageTLS && outcome.Code() == domain.UpstreamTimeout)
}

func randomDelay(maximum time.Duration) time.Duration {
	return time.Duration(rand.Int64N(int64(maximum) + 1))
}

func backoff(retry int, jitter func(time.Duration) time.Duration, err error) time.Duration {
	window := 100 * time.Millisecond
	for i := 1; i < retry && window < 2*time.Second; i++ {
		window = min(window*2, 2*time.Second)
	}
	delay := jitter(window)
	var hint interface{ RetryAfter() (time.Duration, bool) }
	if errors.As(err, &hint) {
		if floor, ok := hint.RetryAfter(); ok {
			delay = max(delay, floor)
		}
	}
	return delay
}

func pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

func (r *Runner) run(parent context.Context, plan domain.RequestPlan, execute executeAttempt) (domain.EventStream, error) {
	candidates, err := r.candidates(plan)
	if err != nil {
		return nil, err
	}
	admitStart := time.Now()
	ctx, releaseRequest, err := r.admission.begin(parent, plan)
	if r.logger != nil {
		r.logger.Stage("admit", time.Since(admitStart))
	}
	if err != nil {
		return nil, err
	}
	transferred := false
	defer func() {
		if !transferred {
			releaseRequest()
		}
	}()
	var last error
	previous := domain.DeploymentID("")
	for i := 0; i < plan.MaxAttempts(); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		chosen, releaseAttempt, err := r.admission.acquire(ctx, plan.TenantID(), candidates)
		if err != nil {
			return nil, err
		}
		attempt, cancel := context.WithTimeout(ctx, r.timeout)
		start := time.Now()
		stream, err := func() (stream domain.EventStream, err error) {
			defer func() {
				if stream == nil {
					cancel()
					releaseAttempt()
				}
			}()
			if err = attempt.Err(); err != nil {
				return nil, err
			}
			return execute(attempt, chosen)
		}()
		if r.logger != nil {
			r.logger.RouteAttempt(plan.Request().ID(), i+1, previous != "" && previous != chosen.deployment.ID(), stream != nil, r.admission.activeRequests(), err, time.Since(start))
		}
		if err == nil {
			if stream == nil {
				if parent.Value(retainThroughDelivery{}) == true {
					transferred = true
					context.AfterFunc(ctx, releaseRequest)
				}
				return nil, nil
			}
			// A stream is handed out exactly once. Once the API can see it, the
			// retry loop is over regardless of the eventual delivery boundary.
			transferred = true
			return admittedStream{stream, func() { cancel(); releaseAttempt(); releaseRequest() }}, nil
		}
		last = err
		if !replayAllowed(err) || i+1 == plan.MaxAttempts() {
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !r.admission.ready() {
			return nil, last
		}
		delay := backoff(i+1, r.jitter, last)
		if deadline, ok := ctx.Deadline(); ok && delay >= time.Until(deadline) {
			return nil, last
		}
		if err = r.waitRetry(ctx, delay); err != nil {
			return nil, err
		}
		previous = chosen.deployment.ID()
		index := slices.IndexFunc(candidates, func(b binding) bool { return b.deployment.ID() == previous })
		if index+1 < len(candidates) {
			candidates = candidates[index+1:]
		} else {
			candidates = candidates[index : index+1]
		}
	}
	return nil, last
}
