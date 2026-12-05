package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/puchkovs/gateway-core/internal/app"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/telemetry"
	"github.com/puchkovs/gateway-core/internal/testsupport"
)

const mockAnswer = `{"model":"internal-served-canary","choices":[{"index":0,"message":{"role":"assistant","content":"answer-canary"},"finish_reason":"stop"}]}`
const ollamaAnswer = `{"model":"internal-served-canary","message":{"role":"assistant","content":"answer-canary"},"done":true,"done_reason":"length","prompt_eval_count":4,"eval_count":2}`

func TestExecutionWire(t *testing.T) {
	for _, tt := range []struct {
		adapter, path, body, usage string
	}{
		{"mock", "/mock/chat", mockAnswer, `"usage":null`},
		{"ollama", "/api/chat", ollamaAnswer, `"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}`},
	} {
		t.Run(tt.adapter, func(t *testing.T) {
			var calls atomic.Int64
			f := testsupport.IdentityFixture(t)
			t.Setenv("GC_TEST_F2_WIRE", "provider-token-canary")
			listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != "POST" || r.URL.Path != tt.path || r.Header.Get("Authorization") != "Bearer provider-token-canary" ||
					r.Header.Get("Accept-Encoding") != "" || r.Header.Get("X-Correlation-ID") != "" {
					t.Error("unexpected upstream route or headers")
				}
				var in struct {
					Model  string `json:"model"`
					Stream *bool  `json:"stream"`
				}
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Model != "internal-a" || in.Stream == nil || *in.Stream {
					t.Error("unexpected upstream payload")
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-ID", "provider-id-canary")
				_, _ = io.WriteString(w, tt.body)
			}))
			defer listener.Close()
			f.Config.Providers[0].Adapter = tt.adapter
			f.Config.Providers[0].BaseURL = listener.URL
			f.Config.Providers[0].NetworkPolicy.AllowExact = []string{listener.Listener.Addr().String()}
			f.Config.Providers[0].Credential = &config.SecretRef{Env: "GC_TEST_F2_WIRE"}
			var logs bytes.Buffer
			logger, err := telemetry.New(&logs, "info")
			if err != nil {
				t.Fatal(err)
			}
			runtime, err := app.BuildExecution(f.Config, f.Peppers, logger)
			if err != nil {
				t.Fatal(err)
			}
			defer runtime.CloseIdleConnections()
			handler := runtime.PublicHandler()
			for _, bad := range []struct {
				key, body string
				status    int
			}{
				{"", validChat, 401}, {f.KeyB, validChat, 403}, {f.KeyA, "{", 400},
				{f.KeyA, strings.TrimSuffix(validChat, "}") + `,"stream":true,"stream_options":{"unknown":true}}`, 400},
			} {
				assertError(t, send(t, handler, bad.key, "POST", "/v1/chat/completions", bad.body, nil), bad.status)
			}
			if calls.Load() != 0 {
				t.Fatal("rejected request sent")
			}
			response := send(t, handler, f.KeyA, "POST", "/v1/chat/completions", validChat, nil)
			body := response.Body.String()
			if response.Code != 200 || calls.Load() != 1 || !strings.Contains(body, tt.usage) ||
				!strings.Contains(body, `"model":"chat-a"`) || !strings.Contains(body, `"content":"answer-canary"`) ||
				!strings.Contains(body, `"id":"chatcmpl_`+response.Header().Get("X-Request-ID")+`"`) {
				t.Fatalf("unexpected public completion: %d %s", response.Code, body)
			}
			if strings.Contains(body, "internal-served") || strings.Contains(body, "provider-id") ||
				strings.Contains(logs.String(), "canary") || strings.Contains(logs.String(), f.KeyA) ||
				strings.Count(logs.String(), `"msg":"attempt_completed"`) != 1 {
				t.Fatal("provider metadata/content leak or incorrect attempt log count")
			}
		})
	}
}

func TestExecutionRejectsUnsafeUpstreamResult(t *testing.T) {
	for _, tt := range []struct {
		name, body                   string
		upstreamStatus, publicStatus int
		publicCode, retry            string
	}{
		{"rate limit", "provider failure canary", 429, 429, "upstream_rate_limit", "2"},
		{"unknown finish", strings.Replace(mockAnswer, `"stop"`, `"future_finish"`, 1), 200, 502, "upstream_protocol_error", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int64
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "2")
				w.WriteHeader(tt.upstreamStatus)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer s.Close()
			f := testsupport.IdentityFixture(t)
			f.Config.Providers[0].BaseURL = s.URL
			f.Config.Providers[0].NetworkPolicy.AllowExact = []string{s.Listener.Addr().String()}
			runtime, err := app.BuildExecution(f.Config, f.Peppers, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer runtime.CloseIdleConnections()
			response := send(t, runtime.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, nil)
			assertError(t, response, tt.publicStatus)
			if calls.Load() != 1 || response.Header().Get("Retry-After") != tt.retry ||
				!strings.Contains(response.Body.String(), `"code":"`+tt.publicCode+`"`) ||
				strings.Contains(response.Body.String(), "canary") {
				t.Fatal("wrong public error, leaked upstream body or repeated attempt")
			}
		})
	}
}

func TestF4AdmissionOnPublicAndManagementWire(t *testing.T) {
	var hits atomic.Int64
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, mockAnswer)
	}))
	defer provider.Close()
	f := testsupport.IdentityFixture(t)
	f.Config.Providers[0].BaseURL = provider.URL
	f.Config.Providers[0].NetworkPolicy.AllowExact = []string{provider.Listener.Addr().String()}
	f.Config.Limits.RpmPerKey = 1
	runtime, err := app.BuildExecution(f.Config, f.Peppers, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.CloseIdleConnections)
	ready := send(t, runtime.ManagementHandler(), f.KeyA, "GET", "/readyz", "", nil)
	if ready.Code != 200 {
		t.Fatal(ready.Code)
	}
	w := send(t, runtime.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	limited := send(t, runtime.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, nil)
	assertError(t, limited, 429)
	if limited.Header().Get("Retry-After") != "60" || hits.Load() != 1 {
		t.Fatal("rate admission leaked a dispatch")
	}
	if err = runtime.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertError(t, send(t, runtime.ManagementHandler(), f.KeyA, "GET", "/readyz", "", nil), 503)
	assertError(t, send(t, runtime.PublicHandler(), f.KeyA, "POST", "/v1/chat/completions", validChat, nil), 503)
	if hits.Load() != 1 {
		t.Fatal("draining runtime sent a request")
	}
}
