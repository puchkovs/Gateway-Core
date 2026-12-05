package api

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/telemetry"
)

type streamPhase uint8

const (
	preflight streamPhase = iota
	delivering
	draining
	closed
)

type lifecycle struct {
	phase   streamPhase
	role    bool
	refusal bool
	usage   *domain.Usage
	finish  domain.FinishReason
}

func (s *lifecycle) accept(e domain.StreamEvent) error {
	if s.phase == closed || e.Role && (s.role || s.phase != preflight) ||
		s.phase == draining && (e.Refusal || e.Text != "" || e.Finish != "") {
		return domain.Err(domain.UpstreamProtocol)
	}
	if e.Finish != "" {
		switch e.Finish {
		case domain.FinishStop, domain.FinishLength, domain.FinishFilter:
		default:
			return domain.Err(domain.UpstreamProtocol)
		}
	}
	if e.Terminal && s.finish == "" && e.Finish == "" {
		return domain.Err(domain.UpstreamProtocol)
	}
	if e.Usage != nil || e.Terminal && s.usage != nil {
		var update domain.Usage
		if e.Usage != nil {
			update = *e.Usage
		} else {
			update = *s.usage
		}
		merged, err := domain.MergeStreamUsage(s.usage, update, e.Terminal)
		if err != nil {
			return err
		}
		s.usage = &merged
	}
	if e.Role {
		s.role = true
	}
	if e.Refusal {
		s.refusal = true
	}
	if s.phase == preflight && (e.Refusal || e.Text != "" || e.Finish != "") {
		s.phase = delivering
	}
	if e.Finish != "" {
		s.finish = e.Finish
		s.phase = draining
	}
	if e.Terminal {
		s.phase = closed
	}
	return nil
}

type streamDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}
type streamChoice struct {
	Index  int                  `json:"index"`
	Delta  streamDelta          `json:"delta"`
	Finish *domain.FinishReason `json:"finish_reason"`
}
type streamChunk struct {
	ID      string            `json:"id"`
	Object  string            `json:"object"`
	Created int64             `json:"created"`
	Model   domain.ModelAlias `json:"model"`
	Choices []streamChoice    `json:"choices"`
	Usage   json.RawMessage   `json:"usage,omitempty"`
}

type streamWriter struct {
	http.ResponseWriter
	control *http.ResponseController
	timeout time.Duration
	ctx     context.Context
	logger  *telemetry.Logger
}

func (w streamWriter) write(data []byte) error {
	started := time.Now()
	if w.logger != nil {
		defer func() { w.logger.WriteWait(time.Since(started)) }()
	}
	if err := w.ctx.Err(); err != nil {
		return err
	}
	deadline := time.Now().Add(w.timeout)
	if end, ok := w.ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	if err := w.control.SetWriteDeadline(deadline); err != nil {
		return err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(w.ctx, func() { _ = w.control.SetWriteDeadline(time.Now()); close(done) })
	defer func() {
		if !stop() {
			<-done
		}
		_ = w.control.SetWriteDeadline(time.Time{})
	}()
	if _, err := io.WriteString(w, "data: "); err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "\n\n"); err != nil {
		return err
	}
	return w.control.Flush()
}
func (w streamWriter) json(data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return w.write(b)
}

func (f *Foundation) serveStream(ctx context.Context, w http.ResponseWriter, plan domain.RequestPlan, started time.Time, committed *bool) (code domain.Code, retErr error) {
	request := plan.Request()
	outcome := domain.StreamOutcome{Code: domain.Internal, Certainty: domain.NotDispatched}
	if f.logger != nil {
		f.logger.StreamStarted(request.ID())
	}
	stream, err := f.stream(ctx, plan)
	defer func() {
		outcome.Code = code
		outcome.Duration = time.Since(started)
		outcome.Cancelled = ctx.Err() == context.Canceled
		if stream != nil {
			outcome.CleanupFailed = stream.Close() != nil
			if outcome.UpstreamDuration == 0 {
				outcome.UpstreamDuration = time.Since(stream.Start().AttemptAt)
			}
		}
		if f.logger != nil {
			f.logger.Stream(request.ID(), outcome)
		}
	}()
	if err != nil {
		if typed, ok := err.(domain.AttemptError); ok {
			outcome.Certainty = typed.Certainty()
		}
		return safeError(err).Code(), err
	}
	outcome.Certainty = domain.CertaintyUnknown
	outcome.HeadersLatency = stream.Start().HeadersAt.Sub(started)
	control := http.NewResponseController(w)
	if err := control.SetWriteDeadline(time.Time{}); err != nil {
		return domain.Internal, domain.Err(domain.Internal)
	}
	writer := streamWriter{w, control, time.Duration(f.streamSettings.WriteIdleMs) * time.Millisecond, ctx, f.logger}
	chunk := streamChunk{ID: "chatcmpl_" + string(request.ID()), Object: "chat.completion.chunk", Created: max(0, started.Unix()), Model: request.Chat().Model()}
	var state lifecycle
	writtenRole := false
	fail := func(err error) (domain.Code, error) {
		if *committed && ctx.Err() == nil {
			_ = writer.json(envelope{Error: errorDetail{Message: "The stream was interrupted.", Type: "upstream_error", Code: "stream_interrupted", RequestID: string(request.ID())}})
		}
		return safeError(err).Code(), err
	}
	for {
		ev, err := stream.Next()
		if err != nil {
			return fail(err)
		}
		priorRefusal := state.refusal
		if ev.Finish != "" && (priorRefusal || ev.Refusal) && (ev.Finish == domain.FinishStop || ev.Finish == domain.FinishLength) {
			ev.Finish = domain.FinishFilter
		}
		if outcome.UpstreamTTFT == 0 && (ev.Text != "" || ev.Refusal || ev.Finish != "") {
			outcome.UpstreamTTFT = time.Since(stream.Start().AttemptAt)
		}
		if err = state.accept(ev); err != nil {
			return fail(err)
		}
		if state.usage != nil {
			outcome.Usage = domain.UsagePartial
		}
		if state.phase == preflight {
			continue
		}
		if !*committed {
			outcome.FirstProviderLatency = time.Since(started)
			if err = ctx.Err(); err != nil {
				return fail(err)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Accel-Buffering", "no")
			// The first write/flush owns the commit boundary, including failed writes.
			*committed = true
			outcome.Delivery = domain.DeliveryPartial
		}
		if !writtenRole {
			chunk.Choices = []streamChoice{{Delta: streamDelta{Role: "assistant"}}}
			if err = writer.json(chunk); err != nil {
				return domain.Cancelled, err
			}
			writtenRole = true
			outcome.FirstPublicLatency = time.Since(started)
		}
		if ev.Refusal && !priorRefusal {
			ev.Text = "The model declined to respond."
		}
		if ev.Text != "" && (!state.refusal || ev.Refusal && !priorRefusal) && (ev.Finish != domain.FinishFilter || ev.Refusal) {
			chunk.Choices = []streamChoice{{Delta: streamDelta{Content: ev.Text}}}
			if err = writer.json(chunk); err != nil {
				return domain.Cancelled, err
			}
			if outcome.FirstTextLatency == 0 {
				outcome.FirstTextLatency = time.Since(started)
			}
		}
		if ev.Finish != "" {
			chunk.Choices = []streamChoice{{Finish: &ev.Finish}}
			if err = writer.json(chunk); err != nil {
				return domain.Cancelled, err
			}
		}
		if !ev.Terminal {
			continue
		}
		outcome.Certainty = domain.Completed
		outcome.UpstreamDuration = time.Since(stream.Start().AttemptAt)
		if state.usage != nil {
			outcome.Usage = state.usage.Completeness()
			if f.logger != nil {
				f.logger.Usage(*state.usage)
			}
		}
		if request.Chat().IncludeUsage() {
			chunk.Choices = []streamChoice{}
			chunk.Usage = json.RawMessage("null")
			if u := state.usage; u != nil {
				input, iok := u.Input().Value()
				output, ook := u.Output().Value()
				if iok && ook && input <= math.MaxInt64-output {
					chunk.Usage, _ = json.Marshal(chatUsage{input, output, input + output})
				}
			}
			if err = writer.json(chunk); err != nil {
				return domain.Cancelled, err
			}
		}
		if err = writer.write([]byte("[DONE]")); err != nil {
			return domain.Cancelled, err
		}
		outcome.Delivery = domain.DeliveryComplete
		return 0, nil
	}
}
