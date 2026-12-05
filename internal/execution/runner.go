// Package execution owns one provider attempt per admitted plan.
package execution

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/http/httptrace"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/puchkovs/gateway-core/internal/catalog"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/provider"
	"github.com/puchkovs/gateway-core/internal/telemetry"
)

type binding struct {
	deployment catalog.Deployment
	adapter    provider.Adapter
	endpoint   endpoint
}

type Runner struct {
	snapshot  *catalog.Snapshot
	bindings  map[domain.DeploymentID]binding
	transport *http.Transport
	timeout   time.Duration
	bodyLimit int64
	stream    config.Stream
	logger    *telemetry.Logger
	admission *admission
	jitter    func(time.Duration) time.Duration
	waitRetry func(context.Context, time.Duration) error
	shutdown  config.Shutdown
}

func New(c config.Config, snapshot *catalog.Snapshot, logger *telemetry.Logger) (*Runner, error) {
	r := &Runner{snapshot: snapshot, bindings: make(map[domain.DeploymentID]binding),
		transport: newTransport(c), timeout: milliseconds(c.Attempt.TimeoutMs),
		bodyLimit: int64(c.Response.NonstreamMaxBytes), stream: c.Stream, logger: logger, admission: newAdmission(c), jitter: randomDelay, waitRetry: pause, shutdown: c.Shutdown}
	for _, d := range c.Deployments {
		deployment, ok := snapshot.Deployment(domain.DeploymentID(d.ID))
		if !ok {
			return nil, domain.Err(domain.Internal)
		}
		descriptor := deployment.Endpoint()
		adapter, ok := provider.Lookup(descriptor.Adapter())
		if !ok {
			return nil, domain.Err(domain.Internal)
		}
		e, err := endpointFor(descriptor, adapter.Path())
		if err != nil {
			return nil, err
		}
		if descriptor.Adapter() == "openai" && descriptor.CredentialRef() == (config.SecretRef{}) {
			return nil, credentialError()
		}
		r.bindings[deployment.ID()] = binding{deployment, adapter, e}
	}
	return r, nil
}

func (r *Runner) AdmissionCounts() (int, int) { return r.admission.counts() }

func (r *Runner) CloseIdleConnections() { r.transport.CloseIdleConnections() }

type retainThroughDelivery struct{}

// ExecuteForDelivery holds request admission through the HTTP handler's
// lifetime. The application cancels that context when public delivery ends.
func (r *Runner) ExecuteForDelivery(ctx context.Context, plan domain.RequestPlan) (domain.ChatResult, error) {
	return r.Execute(context.WithValue(ctx, retainThroughDelivery{}, true), plan)
}

func (r *Runner) Execute(ctx context.Context, plan domain.RequestPlan) (domain.ChatResult, error) {
	chat := plan.Request().Chat()
	if chat.Stream() {
		return domain.ChatResult{}, domain.WithParam(domain.UnsupportedCapability, "stream")
	}
	var result domain.ChatResult
	_, err := r.run(ctx, plan, func(ctx context.Context, b binding) (domain.EventStream, error) {
		value, outcome := r.attempt(ctx, b, chat)
		if outcome.Code() != 0 {
			return nil, outcome
		}
		result = value
		return nil, nil
	})
	return result, err
}

func (r *Runner) candidates(plan domain.RequestPlan) ([]binding, error) {
	chat := plan.Request().Chat()
	candidates := plan.Candidates()
	alias, ok := r.snapshot.Resolve(chat.Model())
	if !ok || alias.Revision() != plan.AliasRevision() || plan.ConfigRevision() != r.snapshot.Revision() ||
		plan.Profile() != domain.Chat1 || len(candidates) == 0 || !chat.Valid() || plan.Deadline().IsZero() ||
		plan.MaxAttempts() < 1 || plan.MaxAttempts() > r.snapshot.Attempts() || plan.ReplayPolicy() != r.snapshot.ReplayPolicy() {
		return nil, domain.Err(domain.Internal)
	}
	out := make([]binding, 0, len(candidates))
	targets := alias.Targets()
	for _, candidate := range candidates {
		index := slices.Index(targets, candidate)
		b, ok := r.bindings[candidate.ID()]
		if index < 0 || !ok || !b.deployment.Supports(chat) {
			return nil, domain.Err(domain.Internal)
		}
		targets = targets[index+1:]
		out = append(out, b)
	}
	return out, nil
}

func (r *Runner) open(ctx context.Context, b binding, chat domain.ChatRequest, accept string) (*http.Response, domain.AttemptError) {
	var empty *http.Response
	payload, err := b.adapter.Encode(chat, b.deployment.InternalModel(), b.deployment.OpenAIOutputCapField())
	if err != nil || len(payload) == 0 {
		return empty, attemptError(domain.UpstreamProtocol, domain.NotDispatched, domain.NotSent, domain.StageUnknown, 0, nil, "")
	}
	var connected, written, handshake atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				written.Store(true)
			}
		},
		TLSHandshakeStart: func() { handshake.Store(true) },
	})
	ctx = context.WithValue(ctx, endpointKey{}, dialBinding{b.endpoint, ctx})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint.url.String(), bytes.NewReader(payload))
	if err != nil {
		return empty, attemptError(domain.UpstreamProtocol, domain.NotDispatched, domain.NotSent, domain.StageUnknown, 0, nil, "")
	}
	// A nonempty POST without GetBody or an idempotency header is not replayable.
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", accept)
	ref := b.deployment.Endpoint().CredentialRef()
	secret, err := credential(ref, b.deployment.Endpoint().Adapter() == "openai")
	if err != nil {
		return empty, attemptError(domain.UpstreamAuth, domain.NotDispatched, domain.NotSent, domain.StageUnknown, 0, nil, "")
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	// Calling RoundTrip directly prevents redirect handling and creates one attempt.
	resp, err := r.transport.RoundTrip(req)
	if err != nil {
		code := transportCode(err)
		if errors.Is(err, errEndpointPolicy) {
			code = domain.UpstreamProtocol
		}
		if !connected.Load() {
			stage := domain.StageDial
			if handshake.Load() {
				stage = domain.StageTLS
			}
			return empty, attemptError(code, domain.NotDispatched, domain.NotSent, stage, 0, nil, "")
		}
		send := domain.SendUnknown
		if written.Load() {
			send = domain.Sent
		}
		return empty, attemptError(code, domain.CertaintyUnknown, send, domain.StageHeaders, 0, nil, "")
	}
	return resp, domain.AttemptError{}
}

func responseStatus(resp *http.Response, b binding) (string, domain.AttemptError) {
	id := resp.Header.Get("X-Request-ID")
	if !domain.ValidID(id) {
		id = ""
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		// Read only the bounded error metadata needed by a specific wire profile.
		code, certainty := domain.UpstreamProtocol, domain.CertaintyUnknown
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			code, certainty = domain.UpstreamAuth, domain.Rejected
		case http.StatusTooManyRequests:
			code = domain.UpstreamRateLimit
		case http.StatusRequestTimeout:
			code = domain.UpstreamTimeout
		case http.StatusNotFound:
			adapter := b.deployment.Endpoint().Adapter()
			if adapter == "ollama" {
				code = domain.UpstreamModel
			} else if adapter == "openai" && isJSON(resp.Header) {
				const limit = 64 * 1024
				body, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
				if readErr == nil && len(body) <= limit && provider.OpenAIModelMissing(body) {
					code = domain.UpstreamModel
				}
			}
		default:
			if resp.StatusCode >= 500 {
				code = domain.OutcomeUnknown
			}
		}
		return id, attemptError(code, certainty, domain.Sent, domain.StageHeaders, resp.StatusCode, retryAfter(resp.Header.Get("Retry-After"), time.Now()), id)
	}
	return id, domain.AttemptError{}
}

func (r *Runner) attempt(ctx context.Context, b binding, chat domain.ChatRequest) (domain.ChatResult, domain.AttemptError) {
	var empty domain.ChatResult
	resp, outcome := r.open(ctx, b, chat, "application/json")
	if outcome.Code() != 0 {
		return empty, outcome
	}
	id, outcome := responseStatus(resp, b)
	if outcome.Code() != 0 {
		return empty, outcome
	}
	defer resp.Body.Close()
	if !isJSON(resp.Header) || resp.ContentLength > r.bodyLimit {
		return empty, attemptError(domain.UpstreamProtocol, domain.CertaintyUnknown, domain.Sent, domain.StageBody, resp.StatusCode, nil, id)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, r.bodyLimit+1))
	if err != nil {
		return empty, attemptError(transportCode(err), domain.CertaintyUnknown, domain.Sent, domain.StageBody, resp.StatusCode, nil, id)
	}
	if int64(len(body)) > r.bodyLimit {
		return empty, attemptError(domain.UpstreamProtocol, domain.CertaintyUnknown, domain.Sent, domain.StageBody, resp.StatusCode, nil, id)
	}
	startDecode := time.Now()
	result, err := b.adapter.Decode(body, id)
	if r.logger != nil {
		r.logger.Stage("normalize", time.Since(startDecode))
	}
	if err != nil || result.Finish() == domain.FinishError {
		return empty, attemptError(domain.UpstreamProtocol, domain.CertaintyUnknown, domain.Sent, domain.StageBody, resp.StatusCode, nil, id)
	}
	return result, domain.AttemptError{}
}

func isJSON(header http.Header) bool {
	media, params, err := mime.ParseMediaType(header.Get("Content-Type"))
	charset := params["charset"]
	return err == nil && media == "application/json" && (charset == "" || strings.EqualFold(charset, "utf-8")) && header.Get("Content-Encoding") == ""
}

func attemptError(code domain.Code, certainty domain.ExecutionCertainty, send domain.SendState, stage domain.AttemptStage, status int, retry *time.Duration, id string) domain.AttemptError {
	outcome, err := domain.NewAttemptErrorData(domain.AttemptErrorData{
		Code: code, Certainty: certainty, Send: send, Stage: stage, HTTPStatus: status, RetryAfter: retry, ProviderRequestID: id,
	})
	if err != nil {
		outcome, _ = domain.NewAttemptError(domain.OutcomeUnknown, domain.CertaintyUnknown, domain.SendUnknown)
	}
	return outcome
}

func retryAfter(value string, now time.Time) *time.Duration {
	const limit = 24 * time.Hour
	var duration time.Duration
	if n, err := strconv.ParseUint(value, 10, 32); err == nil && n <= uint64(limit/time.Second) {
		duration = time.Duration(n) * time.Second
	} else if date, err := http.ParseTime(value); err == nil {
		duration = max(0, date.Sub(now))
		if duration > limit {
			return nil
		}
	} else {
		return nil
	}
	return &duration
}
