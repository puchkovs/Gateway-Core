package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/puchkovs/gateway-core/internal/api"
	"github.com/puchkovs/gateway-core/internal/app"
	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/telemetry"
	"github.com/puchkovs/gateway-core/internal/testsupport"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func foundation(t *testing.T, consume api.PlanConsumer, logs *bytes.Buffer) (*api.Foundation, testsupport.Identities) {
	t.Helper()
	f := testsupport.IdentityFixture(t)
	l, e := telemetry.New(logs, "info")
	if e != nil {
		t.Fatal(e)
	}
	a, e := app.Build(f.Config, f.Peppers, consume, l)
	if e != nil {
		t.Fatal(e)
	}
	return a, f
}
func send(t *testing.T, h http.Handler, key, method, path, body string, headers http.Header) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	for k, v := range headers {
		r.Header[k] = v
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func assertError(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("want %d got %d: %s", status, w.Code, w.Body.String())
	}
	var env struct {
		Error map[string]any `json:"error"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &env); e != nil || len(env.Error) != 5 {
		t.Fatal("bad error envelope", e)
	}
	for _, k := range []string{"message", "type", "param", "code", "request_id"} {
		if _, ok := env.Error[k]; !ok {
			t.Fatal("missing field", k)
		}
	}
	if env.Error["request_id"] != w.Header().Get("X-Request-ID") || !domain.ValidRequestID(domain.RequestID(w.Header().Get("X-Request-ID"))) {
		t.Fatal("request identity")
	}
}
func TestRejectedInputNeverDispatches(t *testing.T) {
	upstream, e := testsupport.New(testsupport.Options{})
	if e != nil {
		t.Fatal(e)
	}
	defer upstream.Close()
	var calls atomic.Int64
	var logs bytes.Buffer
	a, f := foundation(t, func(ctx context.Context, p domain.RequestPlan) (domain.ChatResult, error) {
		calls.Add(1)
		r, e := http.NewRequestWithContext(ctx, "POST", upstream.URL(), nil)
		if e != nil {
			return domain.ChatResult{}, e
		}
		resp, e := upstream.Client().Do(r)
		if e == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		return domain.ChatResult{}, domain.Err(domain.NoHealthyUpstream)
	}, &logs)
	tests := []struct {
		name, key, method, path, body string
		headers                       http.Header
		status                        int
	}{
		{"no_key", "", "POST", "/v1/chat/completions", validChat, nil, 401},
		{"bad_key", "secret-key-canary", "POST", "/v1/chat/completions", validChat, nil, 401},
		{"bad_json", f.KeyA, "POST", "/v1/chat/completions", `{`, nil, 400},
		{"duplicate_json", f.KeyA, "POST", "/v1/chat/completions", strings.Replace(validChat, `"model":"chat-a"`, `"model":"chat-a","model":"chat-a"`, 1), nil, 400},
		{"foreign", f.KeyA, "POST", "/v1/chat/completions", strings.Replace(validChat, "chat-a", "chat-b", 1), nil, 403},
		{"unknown", f.KeyA, "POST", "/v1/chat/completions", strings.Replace(validChat, "chat-a", "secret-internal-canary", 1), nil, 403},
		{"capability", f.KeyB, "POST", "/v1/chat/completions", strings.TrimSuffix(strings.Replace(validChat, "chat-a", "chat-b", 1), "}") + `,"stream":true}`, nil, 400},
		{"too_big", f.KeyA, "POST", "/v1/chat/completions", strings.Repeat(" ", 262145), nil, 413},
		{"media", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"Content-Type": {"text/plain"}}, 415},
		{"charset", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"Content-Type": {"application/json; charset=latin1"}}, 415},
		{"encoding", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"Content-Encoding": {"gzip"}}, 415},
		{"authorization_duplicate", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"Authorization": {"Bearer " + f.KeyA, "Bearer " + f.KeyA}}, 400},
		{"mixed_case_duplicate", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"authorization": {"Bearer " + f.KeyA}}, 400},
		{"correlation_duplicate", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Correlation-ID": {"one", "two"}}, 400},
		{"correlation_long", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Correlation-ID": {strings.Repeat("a", 129)}}, 400},
		{"correlation_bad", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Correlation-ID": {"secret-canary/"}}, 400},
		{"timeout_low", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Gateway-Timeout-Ms": {"99"}}, 400},
		{"timeout_high", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Gateway-Timeout-Ms": {"120001"}}, 400},
		{"timeout_plus", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Gateway-Timeout-Ms": {"+100"}}, 400},
		{"timeout_duplicate", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Gateway-Timeout-Ms": {"100", "100"}}, 400},
		{"idempotency", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"Idempotency-Key": {""}}, 400},
		{"header_bound", f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Untrusted": {strings.Repeat("x", 16384)}}, 413},
		{"method", f.KeyA, "GET", "/v1/chat/completions", "", nil, 405},
		{"path", f.KeyA, "POST", "/secret-canary-path", "", nil, 404},
		{"responses", f.KeyA, "POST", "/v1/responses", `{}`, nil, 501},
		{"public_management", f.KeyA, "GET", "/readyz", "", nil, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := send(t, a.PublicHandler(), tt.key, tt.method, tt.path, tt.body, tt.headers)
			assertError(t, w, tt.status)
			if tt.status == 405 && w.Header().Get("Allow") != "POST" {
				t.Fatal("missing Allow")
			}
			if strings.Contains(w.Body.String(), "canary") {
				t.Fatal("input leak")
			}
			if calls.Load() != 0 || upstream.Requests() != 0 {
				t.Fatal("rejected request dispatched")
			}
		})
	}
	w := send(t, a.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, nil)
	assertError(t, w, 503)
	if calls.Load() != 1 || upstream.Requests() != 1 {
		t.Fatal("valid plan did not cross real HTTP boundary")
	}
	for _, s := range []string{f.KeyA, f.KeyB, "secret-prompt-canary", "secret-internal-canary", "secret-key-canary", "Authorization", "127.0.0.1"} {
		if strings.Contains(logs.String(), s) {
			t.Fatal("log leak")
		}
	}
}
func TestDiscoveryAndSurface(t *testing.T) {
	var logs bytes.Buffer
	a, f := foundation(t, nil, &logs)
	for _, tt := range []struct{ key, allowed, forbidden string }{{f.KeyA, "chat-a", "chat-b"}, {f.KeyB, "chat-b", "chat-a"}} {
		w := send(t, a.PublicHandler(), tt.key, "GET", "/v1/models", "", nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), tt.allowed) || strings.Contains(w.Body.String(), tt.forbidden) {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, secret := range []string{"internal-", "127.0.0.1", "GC_FIXTURE", "d-a", "tenant-"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("catalog leak")
			}
		}
		w2 := send(t, a.PublicHandler(), tt.key, "GET", "/v1/models", "", nil)
		if w.Body.String() != w2.Body.String() {
			t.Fatal("nondeterministic discovery")
		}
		if w.Header().Get("X-Request-ID") == w2.Header().Get("X-Request-ID") {
			t.Fatal("reused request ID")
		}
	}
	if w := send(t, a.PublicHandler(), "", "GET", "/healthz", "", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	assertError(t, send(t, a.ManagementHandler(), f.KeyA, "GET", "/readyz", "", nil), 503)
	assertError(t, send(t, a.ManagementHandler(), f.KeyA, "GET", "/metrics", "", nil), 501)
	assertError(t, send(t, a.ManagementHandler(), f.KeyA, "GET", "/v1/models", "", nil), 404)
	assertError(t, send(t, a.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, nil), 503)
}
func TestDeadlinesAndCancellation(t *testing.T) {
	for _, override := range []string{"100", "120000"} {
		t.Run(override, func(t *testing.T) {
			var logs bytes.Buffer
			a, f := foundation(t, func(ctx context.Context, p domain.RequestPlan) (domain.ChatResult, error) {
				deadline, ok := ctx.Deadline()
				if !ok || !deadline.Equal(p.Deadline()) {
					t.Fatal("deadline lost")
				}
				limit := 60 * time.Second
				if override == "100" {
					limit = 100 * time.Millisecond
				}
				if time.Until(deadline) > limit {
					t.Fatal("client enlarged timeout")
				}
				return domain.ChatResult{}, domain.Err(domain.NoHealthyUpstream)
			}, &logs)
			assertError(t, send(t, a.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, http.Header{"X-Gateway-Timeout-Ms": {override}, "X-Correlation-ID": {"secret-correlation-canary"}, "X-Request-ID": {"client-forged"}}), 503)
			if strings.Contains(logs.String(), "correlation-canary") {
				t.Fatal("correlation logged")
			}
		})
	}
	var logs bytes.Buffer
	entered := make(chan struct{})
	a, f := foundation(t, func(ctx context.Context, p domain.RequestPlan) (domain.ChatResult, error) {
		close(entered)
		<-ctx.Done()
		return domain.ChatResult{}, ctx.Err()
	}, &logs)
	server := httptest.NewServer(a.PublicHandler())
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, e := http.NewRequestWithContext(ctx, "POST", server.URL+"/v1/chat/completions", strings.NewReader(validChat))
	if e != nil {
		t.Fatal(e)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.KeyA)
	done := make(chan struct{})
	go func() {
		defer close(done)
		r, e := server.Client().Do(req)
		if e == nil {
			r.Body.Close()
		}
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("not entered")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("client not cancelled")
	}
	server.Close()
}
func TestConcurrentRequests(t *testing.T) {
	var logs bytes.Buffer
	var calls atomic.Int64
	a, f := foundation(t, func(context.Context, domain.RequestPlan) (domain.ChatResult, error) {
		calls.Add(1)
		return domain.ChatResult{}, errors.New("secret-provider-canary")
	}, &logs)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Go(func() {
			w := send(t, a.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, nil)
			assertError(t, w, 500)
		})
	}
	wg.Wait()
	if calls.Load() != 32 || strings.Contains(logs.String(), "canary") {
		t.Fatal("concurrent handling or leak")
	}
}
func TestSafePanicAndNilConsumerResult(t *testing.T) {
	for _, consumer := range []api.PlanConsumer{func(context.Context, domain.RequestPlan) (domain.ChatResult, error) { panic("secret-panic-canary") }, func(context.Context, domain.RequestPlan) (domain.ChatResult, error) { return domain.ChatResult{}, nil }} {
		var logs bytes.Buffer
		a, f := foundation(t, consumer, &logs)
		w := send(t, a.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, nil)
		assertError(t, w, 500)
		if strings.Contains(w.Body.String()+logs.String(), "canary") {
			t.Fatal("panic leaked")
		}
	}
}

func TestActualHTTPTransport(t *testing.T) {
	var calls atomic.Int64
	var logs bytes.Buffer
	a, f := foundation(t, func(context.Context, domain.RequestPlan) (domain.ChatResult, error) {
		calls.Add(1)
		return domain.ChatResult{}, domain.Err(domain.NoHealthyUpstream)
	}, &logs)
	s := httptest.NewUnstartedServer(a.PublicHandler())
	s.Config = a.Server(false)
	s.Start()
	defer s.Close()
	client := s.Client()
	client.Timeout = 2 * time.Second
	for _, tt := range []struct {
		body      string
		duplicate bool
		status    int
	}{{`{"model":"x","model":"x"}`, false, 400}, {validChat, true, 400}, {validChat, false, 503}} {
		req, e := http.NewRequest("POST", s.URL+"/v1/chat/completions", strings.NewReader(tt.body))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.KeyA)
		if tt.duplicate {
			req.Header.Add("Authorization", "Bearer "+f.KeyA)
		}
		resp, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		_, e = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if e != nil || resp.StatusCode != tt.status {
			t.Fatal("transport outcome", resp.StatusCode, e)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("invalid transport request crossed boundary")
	}
	client.CloseIdleConnections()
}

func TestSlowBodyBoundAndCleanup(t *testing.T) {
	f := testsupport.IdentityFixture(t)
	f.Config.Request.BodyTimeoutMs = 100
	var calls atomic.Int64
	a, e := app.Build(f.Config, f.Peppers, func(context.Context, domain.RequestPlan) (domain.ChatResult, error) {
		calls.Add(1)
		return domain.ChatResult{}, domain.Err(domain.Internal)
	}, nil)
	if e != nil {
		t.Fatal(e)
	}
	s := httptest.NewUnstartedServer(a.PublicHandler())
	s.Config = a.Server(false)
	s.Start()
	defer s.Close()
	conn, e := net.DialTimeout("tcp", s.Listener.Addr().String(), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	_, e = fmt.Fprintf(conn, "POST /v1/chat/completions HTTP/1.1\r\nHost: local\r\nAuthorization: Bearer %s\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{", f.KeyA)
	if e != nil {
		t.Fatal(e)
	}
	resp, e := http.ReadResponse(bufio.NewReader(conn), nil)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	if resp.StatusCode != 504 || calls.Load() != 0 {
		t.Fatal("slow body crossed execution", resp.StatusCode, calls.Load())
	}
	conn.Close()
	s.Close()
}

func TestEarlyRejectDoesNotDrainUntrustedBody(t *testing.T) {
	var logs bytes.Buffer
	a, _ := foundation(t, nil, &logs)
	s := httptest.NewUnstartedServer(a.PublicHandler())
	s.Config = a.Server(false)
	s.Start()
	defer s.Close()
	for _, tt := range []struct {
		method, path string
		status       int
	}{{"POST", "/v1/chat/completions", 401}, {"POST", "/unknown", 404}, {"GET", "/healthz", 200}} {
		conn, e := net.DialTimeout("tcp", s.Listener.Addr().String(), time.Second)
		if e != nil {
			t.Fatal(e)
		}
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		_, e = fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: local\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{", tt.method, tt.path)
		if e != nil {
			conn.Close()
			t.Fatal(e)
		}
		resp, e := http.ReadResponse(bufio.NewReader(conn), nil)
		if e != nil {
			conn.Close()
			t.Fatal("early response blocked by body drain", e)
		}
		resp.Body.Close()
		conn.Close()
		if resp.StatusCode != tt.status {
			t.Fatal(resp.StatusCode)
		}
	}
}
