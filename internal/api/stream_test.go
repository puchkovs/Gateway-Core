package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/puchkovs/gateway-core/internal/app"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/testsupport"
)

const sseText = "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"héllo\"},\"finish_reason\":null}]}\r\n\r\n"
const sseFinish = "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n"
const sseUsage = "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":2,\"total_tokens\":6}}\n\n"
const sseDone = "data: [DONE]\n\n"
const ndText = "{\"message\":{\"role\":\"assistant\",\"content\":\"héllo\"},\"done\":false}\n"
const ndFinish = "{\"message\":{\"role\":\"assistant\",\"content\":\"\"},\"done\":true,\"done_reason\":\"stop\",\"prompt_eval_count\":4,\"eval_count\":2}\n"

func streamGateway(t *testing.T, fixture *testsupport.StreamingFixture, adapter string, configure func(*config.Config)) (*httptest.Server, string) {
	t.Helper()
	f := testsupport.IdentityFixture(t)
	f.Config.Providers[0].Adapter = adapter
	f.Config.Providers[0].BaseURL = fixture.Server.URL
	f.Config.Providers[0].NetworkPolicy.AllowExact = []string{fixture.Server.Listener.Addr().String()}
	if configure != nil {
		configure(&f.Config)
	}
	runtime, err := app.BuildExecution(f.Config, f.Peppers, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.CloseIdleConnections)
	server := httptest.NewServer(runtime.PublicHandler())
	t.Cleanup(server.Close)
	return server, f.KeyA
}

func requestStream(t *testing.T, ctx context.Context, server *httptest.Server, key string, usage bool) *http.Response {
	t.Helper()
	raw := strings.TrimSuffix(validChat, "}") + `,"stream":true`
	if usage {
		raw += `,"stream_options":{"include_usage":true}`
	}
	req, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/v1/chat/completions", strings.NewReader(raw+"}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestStreamingIncrementalWire(t *testing.T) {
	for _, tt := range []struct{ adapter, media, text, tail, path string }{
		{"mock", "text/event-stream", sseText, sseFinish + sseUsage + sseUsage + sseDone, "/mock/chat"},
		{"mock", "application/x-ndjson", ndText, ndFinish, "/mock/chat"},
		{"ollama", "application/x-ndjson", ndText, ndFinish, "/api/chat"},
	} {
		t.Run(tt.adapter+tt.media, func(t *testing.T) {
			gate := make(chan struct{})
			pos := strings.Index(tt.text, "é") + 1
			t.Setenv("GC_TEST_F3_WIRE", "fixture-provider-value")
			fixture := testsupport.NewStreamingFixture(tt.media, 200, []testsupport.StreamStep{
				{Data: tt.text[:pos]}, {Data: tt.text[pos:]}, {Data: tt.tail, Wait: gate},
			}, func(r *http.Request) {
				var payload struct {
					Stream  bool `json:"stream"`
					Options struct {
						IncludeUsage bool `json:"include_usage"`
					} `json:"stream_options"`
				}
				err := json.NewDecoder(r.Body).Decode(&payload)
				if err != nil || !payload.Stream || r.URL.Path != tt.path ||
					payload.Options.IncludeUsage != (tt.adapter == "mock") || r.Header.Get("Authorization") != "Bearer fixture-provider-value" {
					t.Error("unexpected stream wire request")
				}
			})
			defer fixture.Close()
			server, key := streamGateway(t, fixture, tt.adapter, func(c *config.Config) {
				c.Providers[0].Credential = &config.SecretRef{Env: "GC_TEST_F3_WIRE"}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			res := requestStream(t, ctx, server, key, true)
			if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" ||
				res.Header.Get("X-Accel-Buffering") != "no" || res.ContentLength != -1 {
				t.Fatal("incorrect public SSE headers", res.StatusCode, res.Header)
			}
			scan := bufio.NewScanner(res.Body)
			found := false
			for scan.Scan() {
				if strings.Contains(scan.Text(), "héllo") {
					found = true
					break
				}
			}
			if !found {
				t.Fatal("first text was not delivered incrementally", scan.Err())
			}
			select {
			case <-fixture.Finished:
				t.Fatal("producer passed its barrier")
			default:
			}
			close(gate)
			var tail strings.Builder
			for scan.Scan() {
				tail.WriteString(scan.Text())
				tail.WriteByte(10)
			}
			all, err := tail.String(), scan.Err()
			if err != nil || strings.Count(all, "data: [DONE]") != 1 ||
				strings.Count(all, `"total_tokens":6`) != 1 || !strings.Contains(all, `"model":"chat-a"`) || fixture.Hits.Load() != 1 {
				t.Fatalf("invalid tail or dispatch count: %s (%v)", all, err)
			}
		})
	}
}

func TestStreamingCommitOutcomes(t *testing.T) {
	cases := []struct {
		name     string
		steps    []testsupport.StreamStep
		status   int
		timeout  string
		wantDone bool
	}{
		{"preflight", []testsupport.StreamStep{{Data: "data: bad\n\n"}}, 502, "", false},
		{"role then malformed", []testsupport.StreamStep{{Data: "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\"}}]}\n\ndata: bad\n\n"}}, 502, "", false},
		{"partial", []testsupport.StreamStep{{Data: sseText + "data: bad\n\n"}}, 200, "", false},
		{"no terminal", []testsupport.StreamStep{{Data: sseText + sseFinish}}, 200, "", false},
		{"duplicate", []testsupport.StreamStep{{Data: sseText + sseFinish + sseDone}, {Data: sseDone}}, 200, "", false},
		{"unknown finish", []testsupport.StreamStep{{Data: sseText + strings.Replace(sseFinish, "stop", "unknown", 1) + sseDone}}, 200, "", false},
		{"first timeout", []testsupport.StreamStep{{Data: ": ping\n\n"}, {Wait: make(chan struct{})}}, 504, "first", false},
		{"idle timeout", []testsupport.StreamStep{{Data: sseText}, {Wait: make(chan struct{})}}, 200, "idle", false},
		{"missing usage", []testsupport.StreamStep{{Data: sseText + sseFinish + sseDone}}, 200, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := testsupport.NewStreamingFixture("text/event-stream", 200, tc.steps, nil)
			defer fixture.Close()
			server, key := streamGateway(t, fixture, "mock", func(c *config.Config) {
				if tc.timeout == "first" {
					c.Stream.FirstMeaningfulMs = 100
				}
				if tc.timeout == "idle" {
					c.Stream.IdleMs = 100
				}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			res := requestStream(t, ctx, server, key, true)
			data, err := io.ReadAll(res.Body)
			got := string(data)
			if err != nil || res.StatusCode != tc.status || fixture.Hits.Load() != 1 ||
				strings.Contains(got, "[DONE]") != tc.wantDone {
				t.Fatalf("status=%d hits=%d body=%s err=%v", res.StatusCode, fixture.Hits.Load(), got, err)
			}
			if tc.status == 200 && !tc.wantDone && !strings.Contains(got, "stream_interrupted") {
				t.Fatal("partial failure not surfaced")
			}
			if tc.wantDone && !strings.Contains(got, `"usage":null`) {
				t.Fatal("missing usage was not null")
			}
			select {
			case <-fixture.Finished:
			case <-time.After(time.Second):
				t.Fatal("producer not joined")
			}
		})
	}
}

func TestStreamingClientCancellation(t *testing.T) {
	fixture := testsupport.NewStreamingFixture("text/event-stream", 200, []testsupport.StreamStep{{Data: sseText}, {Wait: make(chan struct{})}}, nil)
	defer fixture.Close()
	server, key := streamGateway(t, fixture, "mock", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res := requestStream(t, ctx, server, key, false)
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	cancel()
	select {
	case <-fixture.Finished:
	case <-time.After(time.Second):
		t.Fatal("cancellation did not reach provider")
	}
	if fixture.Hits.Load() != 1 {
		t.Fatal("stream retried")
	}
}

func TestStreamingSlowClientBounds(t *testing.T) {
	// The local TCP client stops reading immediately after the HTTP headers.
	// Send enough repeated frames to exceed both socket buffers without large
	// allocations in the fixture itself.
	frame := "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"" + strings.Repeat("x", 48*1024) + "\"}}]}\n\n"
	steps := make([]testsupport.StreamStep, 512)
	for i := range steps {
		steps[i].Data = frame
	}
	fixture := testsupport.NewStreamingFixture("text/event-stream", 200, steps, nil)
	defer fixture.Close()
	server, key := streamGateway(t, fixture, "mock", func(c *config.Config) { c.Stream.WriteIdleMs = 100 })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res := requestStream(t, ctx, server, key, false)
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	select {
	case <-fixture.Finished:
	case <-ctx.Done():
		t.Fatal("blocked downstream did not release upstream")
	}
	if fixture.Hits.Load() != 1 {
		t.Fatal("slow stream retried")
	}
}

func TestStreamingOverallDeadline(t *testing.T) {
	fixture := testsupport.NewStreamingFixture("text/event-stream", 200, []testsupport.StreamStep{
		{Data: sseText}, {Wait: make(chan struct{})},
	}, nil)
	defer fixture.Close()
	server, key := streamGateway(t, fixture, "mock", func(c *config.Config) {
		c.Request.TimeoutMs = 200
		c.Attempt.TimeoutMs = 190
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res := requestStream(t, ctx, server, key, false)
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	data, err := io.ReadAll(res.Body)
	if err != nil || strings.Contains(string(data), "[DONE]") {
		t.Fatal("deadline produced success", err)
	}
	select {
	case <-fixture.Finished:
	case <-time.After(time.Second):
		t.Fatal("deadline did not close upstream")
	}
}

func TestConcurrentStreamingAndRejectedDispatch(t *testing.T) {
	fixture := testsupport.NewStreamingFixture("text/event-stream", 200, []testsupport.StreamStep{{Data: sseText + sseFinish + sseDone}}, nil)
	defer fixture.Close()
	server, key := streamGateway(t, fixture, "mock", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	rejected := requestStream(t, ctx, server, "invalid", false)
	if rejected.StatusCode != 401 || fixture.Hits.Load() != 0 {
		t.Fatal("unauthorized stream dispatched")
	}
	_ = rejected.Body.Close()
	const n = 8
	failures := make(chan error, n)
	for range n {
		go func() {
			raw := strings.TrimSuffix(validChat, "}") + `,"stream":true}`
			req, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/v1/chat/completions", strings.NewReader(raw))
			if err != nil {
				failures <- err
				return
			}
			req.Header.Set("Authorization", "Bearer "+key)
			req.Header.Set("Content-Type", "application/json")
			res, err := server.Client().Do(req)
			if err != nil {
				failures <- err
				return
			}
			defer res.Body.Close()
			data, err := io.ReadAll(res.Body)
			if err == nil && (res.StatusCode != 200 || strings.Count(string(data), "[DONE]") != 1 || strings.Contains(string(data), `"usage"`)) {
				err = fmt.Errorf("invalid concurrent response status %d", res.StatusCode)
			}
			failures <- err
		}()
	}
	for range n {
		if err := <-failures; err != nil {
			t.Error(err)
		}
	}
	if fixture.Hits.Load() != n {
		t.Fatal("incorrect upstream attempt count", fixture.Hits.Load())
	}
}

func TestStreamingRefusalDoesNotExposeRawData(t *testing.T) {
	refusal := "data: {\"choices\":[{\"index\":0,\"delta\":{\"refusal\":\"private-fixture-reason\"}}]}\n\n"
	fixture := testsupport.NewStreamingFixture("text/event-stream", 200, []testsupport.StreamStep{{Data: refusal + refusal + sseFinish + sseDone}}, nil)
	defer fixture.Close()
	server, key := streamGateway(t, fixture, "mock", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res := requestStream(t, ctx, server, key, false)
	raw, err := io.ReadAll(res.Body)
	body := string(raw)
	if err != nil || res.StatusCode != 200 || strings.Contains(body, "private-fixture-reason") ||
		strings.Count(body, "The model declined to respond.") != 1 || !strings.Contains(body, "content_filter") ||
		strings.Count(body, "[DONE]") != 1 {
		t.Fatalf("invalid refusal: %v %s", err, body)
	}
}

func TestF4ForcedDrainClosesActiveHTTPStream(t *testing.T) {
	fixture := testsupport.NewStreamingFixture("text/event-stream", 200, []testsupport.StreamStep{
		{Data: sseText}, {Wait: make(chan struct{})},
	}, nil)
	defer fixture.Close()
	f := testsupport.IdentityFixture(t)
	f.Config.Providers[0].BaseURL = fixture.Server.URL
	f.Config.Providers[0].NetworkPolicy.AllowExact = []string{fixture.Server.Listener.Addr().String()}
	f.Config.Shutdown = config.Shutdown{DrainMs: 25, CleanupMs: 200, TotalMs: 225}
	runtime, err := app.BuildExecution(f.Config, f.Peppers, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(runtime.PublicHandler())
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res := requestStream(t, ctx, server, f.KeyA, false)
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	start := time.Now()
	if err = runtime.Shutdown(ctx); err != context.DeadlineExceeded || time.Since(start) > time.Second {
		t.Fatal("unbounded drain or missing forced cancellation", err)
	}
	assertError(t, send(t, runtime.ManagementHandler(), f.KeyA, "GET", "/readyz", "", nil), 503)
	select {
	case <-fixture.Finished:
	case <-time.After(time.Second):
		t.Fatal("provider stream not released")
	}
	body, err := io.ReadAll(res.Body)
	if err != nil || strings.Contains(string(body), "[DONE]") || fixture.Hits.Load() != 1 {
		t.Fatal("forced drain completed or replayed stream", err)
	}
}
