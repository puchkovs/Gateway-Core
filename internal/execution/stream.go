package execution

import (
	"context"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/provider"
)

type liveStream struct {
	ctx                         context.Context
	cancel                      context.CancelFunc
	body                        io.ReadCloser
	decoder                     provider.StreamDecoder
	start                       domain.StreamStart
	firstDeadline, tailDeadline time.Time
	idle, tail                  time.Duration
	first, closed               bool
	closeErr                    error
}

func (r *Runner) OpenStream(ctx context.Context, plan domain.RequestPlan) (domain.EventStream, error) {
	return r.run(ctx, plan, func(ctx context.Context, b binding) (domain.EventStream, error) {
		return r.openStreamAttempt(ctx, b, plan)
	})
}

func (r *Runner) openStreamAttempt(attempt context.Context, b binding, plan domain.RequestPlan) (domain.EventStream, error) {
	if r.stream.BufferMaxBytes < 32 {
		return nil, domain.Err(domain.UpstreamProtocol)
	}
	a, ok := b.adapter.(provider.StreamingAdapter)
	if !ok || !plan.Request().Chat().Stream() {
		return nil, domain.WithParam(domain.UnsupportedCapability, "stream")
	}
	attempt, cancel := context.WithCancel(attempt)
	closeContext := cancel
	keep := false
	defer func() {
		if !keep {
			closeContext()
		}
	}()
	first := time.Now().Add(milliseconds(r.stream.FirstMeaningfulMs))
	expired := make(chan struct{})
	timer := time.AfterFunc(time.Until(first), func() { cancel(); close(expired) })
	resp, outcome := r.open(attempt, b, plan.Request().Chat(), a.StreamMedia())
	timedOut := !timer.Stop()
	if timedOut {
		<-expired
	}
	if timedOut {
		if resp != nil {
			_ = resp.Body.Close()
		}
		if outcome.Code() != 0 {
			return nil, attemptError(domain.UpstreamTimeout, outcome.Certainty(), outcome.SendState(), outcome.Stage(), 0, nil, "")
		}
		return nil, domain.Err(domain.UpstreamTimeout)
	}
	if outcome.Code() != 0 {
		return nil, outcome
	}
	headersAt := time.Now()
	_, outcome = responseStatus(resp, b)
	if outcome.Code() != 0 {
		return nil, outcome
	}
	media, params, e := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	charset := params["charset"]
	if e != nil || charset != "" && !strings.EqualFold(charset, "utf-8") || resp.Header.Get("Content-Encoding") != "" ||
		media != a.StreamMedia() && !(b.deployment.Endpoint().Adapter() == "mock" && media == "application/x-ndjson") {
		_ = resp.Body.Close()
		return nil, attemptError(domain.UpstreamProtocol, domain.CertaintyUnknown, domain.Sent, domain.StageHeaders, 200, nil, "")
	}
	keep = true
	return &liveStream{ctx: attempt, cancel: closeContext, body: resp.Body,
		decoder: a.OpenStream(resp.Body, media, r.stream.LineMaxBytes, r.stream.FrameMaxBytes, r.stream.BufferMaxBytes),
		start:   domain.StreamStart{RequestID: plan.Request().ID(), HeadersAt: headersAt, AttemptAt: first.Add(-milliseconds(r.stream.FirstMeaningfulMs))}, firstDeadline: first,
		idle: milliseconds(r.stream.IdleMs), tail: milliseconds(r.stream.UsageTailMs)}, nil
}

func (s *liveStream) Start() domain.StreamStart { return s.start }

func useful(e domain.StreamEvent) bool {
	return e.Role || e.Refusal || e.Text != "" || e.Finish != "" || e.Usage != nil || e.Terminal
}

func (s *liveStream) Next() (domain.StreamEvent, error) {
	var empty domain.StreamEvent
	if s.closed {
		return empty, io.EOF
	}
	deadline := time.Now().Add(s.idle)
	if !s.first {
		deadline = s.firstDeadline
	}
	if !s.tailDeadline.IsZero() && s.tailDeadline.Before(deadline) {
		deadline = s.tailDeadline
	}
	expired := make(chan struct{})
	timer := time.AfterFunc(time.Until(deadline), func() { s.cancel(); close(expired) })
	var event domain.StreamEvent
	var err error
	for {
		if err = s.ctx.Err(); err != nil {
			break
		}
		event, err = s.decoder.Next()
		if err != nil || useful(event) {
			break
		}
	}
	if !timer.Stop() {
		<-expired
		return empty, domain.Err(domain.UpstreamTimeout)
	}
	if ctxErr := s.ctx.Err(); ctxErr != nil {
		return empty, domain.Err(transportCode(ctxErr))
	}
	if err != nil {
		if err == io.EOF {
			return empty, domain.Err(domain.UpstreamProtocol)
		}
		if e, ok := err.(*domain.Error); ok {
			return empty, e
		}
		return empty, domain.Err(transportCode(err))
	}
	// A usage-only update before the first meaningful generation event cannot
	// extend preflight.
	if event.Refusal || event.Text != "" || event.Finish != "" {
		s.first = true
	}
	if event.Finish != "" || event.Terminal {
		if s.tailDeadline.IsZero() {
			s.tailDeadline = time.Now().Add(s.tail)
		}
	}
	return event, nil
}

func (s *liveStream) Close() error {
	if !s.closed {
		s.closed = true
		s.cancel()
		s.closeErr = s.body.Close()
	}
	return s.closeErr
}
