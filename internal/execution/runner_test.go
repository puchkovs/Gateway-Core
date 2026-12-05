package execution

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/api"
	"github.com/puchkovs/gateway-core/internal/catalog"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/planner"
	"github.com/puchkovs/gateway-core/internal/testsupport"
)

const resultBody = `{"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`

func setupRunner(t *testing.T, c config.Config, f testsupport.Identities, streaming ...bool) (*Runner, domain.RequestPlan) {
	t.Helper()
	snapshot, err := catalog.New(c)
	if err != nil {
		t.Fatal(err)
	}
	store, err := access.New(c, f.Peppers)
	if err != nil {
		t.Fatal(err)
	}
	subject, err := store.Authenticate([]string{"Bearer " + f.KeyA})
	if err != nil {
		t.Fatal(err)
	}
	m, err := domain.NewMessage(domain.User, "prompt")
	if err != nil {
		t.Fatal(err)
	}
	chat, err := domain.NewChat(domain.ChatInput{Model: "chat-a", Messages: []domain.Message{m}, OutputCap: 16, Stream: len(streaming) > 0 && streaming[0]})
	if err != nil {
		t.Fatal(err)
	}
	id, err := domain.NewRequestID()
	if err != nil {
		t.Fatal(err)
	}
	req, err := domain.NewRequest(id, chat)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	plan, err := planner.New(snapshot).Plan(ctx, subject, req)
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(c, snapshot, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.CloseIdleConnections)
	return r, plan
}

func localProvider(c *config.Config, s *httptest.Server) {
	c.Providers[0].BaseURL = s.URL
	c.Providers[0].NetworkPolicy.AllowExact = []string{s.Listener.Addr().String()}
}

func requireAttempt(t *testing.T, err error, code domain.Code, certainty domain.ExecutionCertainty, send domain.SendState) domain.AttemptError {
	t.Helper()
	var attempt domain.AttemptError
	if !errors.As(err, &attempt) || attempt.Code() != code || attempt.Certainty() != certainty || attempt.SendState() != send {
		t.Fatalf("unexpected attempt error %v (certainty %v, send %v)", err, attempt.Certainty(), attempt.SendState())
	}
	return attempt
}

func TestOpenAIHTTPSFixture(t *testing.T) {
	for _, field := range []string{"max_tokens", "max_completion_tokens"} {
		t.Run(field, func(t *testing.T) {
			var calls atomic.Int64
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				number := calls.Add(1)
				raw, err := io.ReadAll(r.Body)
				if err != nil || r.URL.Path != "/v1/chat/completions" || r.ProtoMajor != 1 ||
					r.Header.Get("Authorization") != "Bearer synthetic-provider-value" ||
					!strings.Contains(string(raw), `"`+field+`":16`) || !strings.Contains(string(raw), `"store":false`) {
					t.Error("incorrect HTTPS request")
				}
				w.Header().Set("Content-Type", "application/json")
				if number == 2 {
					w.WriteHeader(http.StatusNotFound)
					_, _ = io.WriteString(w, `{"error":{"code":"model_not_found","message":"fixture-private-value"}}`)
					return
				}
				_, _ = io.WriteString(w, resultBody)
			}))
			defer s.Close()
			f := testsupport.IdentityFixture(t)
			c := f.Config
			c.Providers[0].Adapter = "openai"
			c.Providers[0].BaseURL = "https://api.openai.com"
			c.Providers[0].Credential = &config.SecretRef{Env: "GC_F2_TLS_FIXTURE"}
			for i := range c.Deployments {
				c.Deployments[i].OpenAIOutputCapField = field
			}
			t.Setenv("GC_F2_TLS_FIXTURE", "synthetic-provider-value")
			runner, plan := setupRunner(t, c, f)

			// Pin this test runner to its local TLS fixture after validating the
			// production descriptor. OpenAI runtime policy never allows loopback.
			u, err := url.Parse(s.URL)
			if err != nil {
				t.Fatal(err)
			}
			u.Path = "/v1/chat/completions"
			b := runner.bindings["d-a"]
			b.endpoint = endpoint{url: *u, address: s.Listener.Addr().String(), local: true}
			runner.bindings["d-a"] = b
			_, err = runner.Execute(context.Background(), plan)
			a := requireAttempt(t, err, domain.OutcomeUnknown, domain.NotDispatched, domain.NotSent)
			if a.Stage() != domain.StageTLS || calls.Load() != 0 {
				t.Fatal("untrusted TLS dispatched")
			}

			runner.transport = newTransport(c)
			roots := x509.NewCertPool()
			roots.AddCert(s.Certificate())
			runner.transport.TLSClientConfig.RootCAs = roots
			result, err := runner.Execute(context.Background(), plan)
			if err != nil || result.Content() != "ok" || calls.Load() != 1 {
				t.Fatalf("trusted fixture did not execute exactly once: %v", err)
			}
			_, err = runner.Execute(context.Background(), plan)
			requireAttempt(t, err, domain.UpstreamModel, domain.CertaintyUnknown, domain.Sent)
			if calls.Load() != 2 || strings.Contains(err.Error(), "fixture-private-value") {
				t.Fatal("missing model was replayed or leaked")
			}
		})
	}
}

func TestAttemptFailures(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		code      domain.Code
		certainty domain.ExecutionCertainty
	}{
		{"redirect", 307, "", domain.UpstreamProtocol, domain.CertaintyUnknown},
		{"provider auth", 401, "provider-canary", domain.UpstreamAuth, domain.Rejected},
		{"rate limit", 429, "provider-canary", domain.UpstreamRateLimit, domain.CertaintyUnknown},
		{"server error", 503, "provider-canary", domain.OutcomeUnknown, domain.CertaintyUnknown},
		{"malformed", 200, "{", domain.UpstreamProtocol, domain.CertaintyUnknown},
		{"oversize", 200, strings.Repeat("x", 257), domain.UpstreamProtocol, domain.CertaintyUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int64
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-ID", "fixture-id")
				w.Header().Set("Retry-After", "15")
				w.Header().Set("Location", "/redirect-target")
				w.WriteHeader(tt.status)
				w.(http.Flusher).Flush()
				_, _ = io.WriteString(w, tt.body)
			}))
			defer s.Close()
			f := testsupport.IdentityFixture(t)
			localProvider(&f.Config, s)
			f.Config.Response.NonstreamMaxBytes = 256
			runner, plan := setupRunner(t, f.Config, f)
			if plan.MaxAttempts() != 2 || len(plan.Candidates()) != 2 {
				t.Fatal("fixture must permit future retries and fallback")
			}
			_, err := runner.Execute(context.Background(), plan)
			a := requireAttempt(t, err, tt.code, tt.certainty, domain.Sent)
			status, _ := a.HTTPStatus()
			if calls.Load() != 1 || status != tt.status || a.ProviderRequestID() != "fixture-id" || strings.Contains(err.Error(), "canary") {
				t.Fatal("attempt count, metadata or error leak")
			}
			if tt.status == 429 {
				retry, ok := a.RetryAfter()
				if !ok || retry != 15*time.Second {
					t.Fatal("missing bounded Retry-After")
				}
			}
		})
	}
}

func TestNoReplayOnReusedConnection(t *testing.T) {
	var calls atomic.Int64
	addresses := make(chan string, 3)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		n := calls.Add(1)
		if n <= 3 {
			addresses <- r.RemoteAddr
		}
		if n == 2 {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, resultBody)
	}))
	defer s.Close()
	f := testsupport.IdentityFixture(t)
	localProvider(&f.Config, s)
	runner, plan := setupRunner(t, f.Config, f)
	if _, err := runner.Execute(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	_, err := runner.Execute(context.Background(), plan)
	requireAttempt(t, err, domain.OutcomeUnknown, domain.CertaintyUnknown, domain.Sent)
	if calls.Load() != 2 || <-addresses != <-addresses {
		t.Fatal("connection not reused or attempt replayed")
	}
}

func TestAttemptCancellation(t *testing.T) {
	cancelled := make(chan struct{})
	entered := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.(http.Flusher).Flush()
		close(entered)
		<-r.Context().Done()
		close(cancelled)
	}))
	defer s.Close()
	f := testsupport.IdentityFixture(t)
	localProvider(&f.Config, s)
	runner, plan := setupRunner(t, f.Config, f)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := runner.Execute(ctx, plan); done <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no upstream request")
	}
	cancel()
	select {
	case err := <-done:
		requireAttempt(t, err, domain.Cancelled, domain.CertaintyUnknown, domain.Sent)
	case <-time.After(3 * time.Second):
		t.Fatal("runner did not exit")
	}
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream request not cancelled")
	}
}

func TestOpenAIStreamingTLSWire(t *testing.T) {
	var hits atomic.Int64
	fixture := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		raw, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-stream-value" ||
			r.Header.Get("Accept") != "text/event-stream" || !strings.Contains(string(raw), `"stream":true`) ||
			!strings.Contains(string(raw), `"stream_options":{"include_usage":true}`) {
			t.Error("invalid OpenAI stream wire")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"},\"finish_reason\":null}]}\n\n")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer fixture.Close()
	f := testsupport.IdentityFixture(t)
	c := f.Config
	c.Providers[0].Adapter = "openai"
	c.Providers[0].BaseURL = "https://api.openai.com"
	c.Providers[0].Credential = &config.SecretRef{Env: "GC_F3_TLS_FIXTURE"}
	for i := range c.Deployments {
		c.Deployments[i].OpenAIOutputCapField = "max_completion_tokens"
	}
	t.Setenv("GC_F3_TLS_FIXTURE", "synthetic-stream-value")
	r, p := setupRunner(t, c, f, true)
	u, err := url.Parse(fixture.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/v1/chat/completions"
	binding := r.bindings["d-a"]
	binding.endpoint = endpoint{url: *u, address: fixture.Listener.Addr().String(), local: true}
	r.bindings["d-a"] = binding
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	r.transport.TLSClientConfig.RootCAs = roots
	stream, err := r.OpenStream(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	for i := range 3 {
		e, err := stream.Next()
		if err != nil || i == 0 && e.Text != "hello" || i == 1 && e.Finish != domain.FinishStop || i == 2 && !e.Terminal {
			t.Fatalf("event %d: %+v %v", i, e, err)
		}
	}
	if hits.Load() != 1 {
		t.Fatal("upstream replay")
	}

	// Use the real public HTTP handler with the same validated snapshot and the
	// local trust seam above. Loopback tests never contact a live model.
	store, err := access.New(c, f.Peppers)
	if err != nil {
		t.Fatal(err)
	}
	handlers, err := api.New(c, store, planner.New(r.snapshot), r.Execute, nil, r.OpenStream)
	if err != nil {
		t.Fatal(err)
	}
	gateway := httptest.NewServer(handlers.PublicHandler())
	defer gateway.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "POST", gateway.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-a","messages":[{"role":"user","content":"question"}],"max_tokens":16,"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+f.KeyA)
	request.Header.Set("Content-Type", "application/json")
	response, err := gateway.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" ||
		!strings.Contains(string(body), `"content":"hello"`) || strings.Count(string(body), "[DONE]") != 1 || hits.Load() != 2 {
		t.Fatal("OpenAI TLS to public SSE did not complete as one attempt", err)
	}
}
