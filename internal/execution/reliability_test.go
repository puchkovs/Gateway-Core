package execution

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/testsupport"
)

func TestReliabilityFallbackCounted(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		name := "json"
		if streaming {
			name = "sse"
		}
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int64
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if streaming {
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
				} else {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, resultBody)
				}
			}))
			defer target.Close()
			// Reserve a local address, then release it to force a real refused dial.
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			dead := listener.Addr().String()
			if err = listener.Close(); err != nil {
				t.Fatal(err)
			}
			f := testsupport.IdentityFixture(t)
			c := f.Config
			c.Providers[0].BaseURL = "http://" + dead
			c.Providers[0].NetworkPolicy.AllowExact = []string{dead}
			alternate := c.Providers[0]
			alternate.ID = "alternate"
			alternate.BaseURL = target.URL
			alternate.NetworkPolicy.AllowExact = []string{target.Listener.Addr().String()}
			c.Providers = append(c.Providers, alternate)
			c.Deployments[1].Provider = "alternate"
			c.Deployments[1].Capabilities = c.Deployments[0].Capabilities
			r, p := setupRunner(t, c, f, streaming)
			r.jitter = func(time.Duration) time.Duration { return 0 }
			if streaming {
				handle, e := r.OpenStream(context.Background(), p)
				if e != nil {
					t.Fatal(e)
				}
				defer handle.Close()
				if e, err := handle.Next(); err != nil || e.Text != "ok" {
					t.Fatalf("invalid fallback event %v %v", e, err)
				}
				if e, err := handle.Next(); err != nil || !e.Terminal {
					t.Fatalf("invalid terminal %v %v", e, err)
				}
			} else if out, err := r.Execute(context.Background(), p); err != nil || out.Content() != "ok" {
				t.Fatalf("fallback failed %v", err)
			}
			if calls.Load() != 1 {
				t.Fatal("unexpected counted dispatch", calls.Load())
			}
			c.Keys[0].AllowDeployments = []string{"d-a"}
			blocked, restricted := setupRunner(t, c, f, streaming)
			blocked.jitter = func(time.Duration) time.Duration { return 0 }
			if len(restricted.Candidates()) != 1 {
				t.Fatal("plan includes forbidden fallback")
			}
			if streaming {
				if stream, err := blocked.OpenStream(context.Background(), restricted); err == nil {
					_ = stream.Close()
					t.Fatal("stream selected forbidden fallback")
				}
			} else if _, err := blocked.Execute(context.Background(), restricted); err == nil {
				t.Fatal("request selected forbidden fallback")
			}
			if calls.Load() != 1 {
				t.Fatal("forbidden deployment received a request")
			}

		})
	}
}

func TestReliabilityStaticRetryAndBudget(t *testing.T) {
	var hits atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, resultBody)
	}))
	defer target.Close()
	f := testsupport.IdentityFixture(t)
	c := f.Config
	localProvider(&c, target)
	c.Aliases[0].Strategy = "static"
	c.Aliases[0].Targets = c.Aliases[0].Targets[:1]
	r, p := setupRunner(t, c, f)
	realDial := r.transport.DialContext
	var dials atomic.Int64
	r.jitter = func(time.Duration) time.Duration { return 0 }
	r.transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if dials.Add(1) == 1 {
			return nil, errors.New("fixture pre-write dial failure")
		}
		return realDial(ctx, network, address)
	}
	if _, err := r.Execute(context.Background(), p); err != nil || dials.Load() != 2 || hits.Load() != 1 {
		t.Fatal("static retry failed", err, dials.Load(), hits.Load())
	}
	r.CloseIdleConnections()
	dials.Store(0)
	r.transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		dials.Add(1)
		return nil, errors.New("pre-write fault")
	}
	if _, err := r.Execute(context.Background(), p); err == nil || dials.Load() != 2 || hits.Load() != 1 {
		t.Fatal("shared budget not enforced", err)
	}
}

func TestReplayPolicyAndBackoff(t *testing.T) {
	for _, tc := range []struct {
		code  domain.Code
		c     domain.ExecutionCertainty
		s     domain.SendState
		stage domain.AttemptStage
		want  bool
	}{
		{domain.OutcomeUnknown, domain.NotDispatched, domain.NotSent, domain.StageDial, true},
		{domain.OutcomeUnknown, domain.CertaintyUnknown, domain.Sent, domain.StageHeaders, false},
		{domain.UpstreamRateLimit, domain.Rejected, domain.Sent, domain.StageHeaders, false},
		{domain.UpstreamProtocol, domain.NotDispatched, domain.NotSent, domain.StageDial, false},
		{domain.UpstreamTimeout, domain.NotDispatched, domain.NotSent, domain.StageTLS, true},
		{domain.OutcomeUnknown, domain.NotDispatched, domain.NotSent, domain.StageTLS, false},
	} {
		e := attemptError(tc.code, tc.c, tc.s, tc.stage, 0, nil, "")
		if replayAllowed(e) != tc.want {
			t.Fatal("unsafe or lost replay classification", tc)
		}
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, value := range []string{"-1", "bad", "18446744073709551616"} {
		if retryAfter(value, now) != nil {
			t.Fatal("invalid Retry-After accepted")
		}
	}
	for _, value := range []string{"3", now.Add(3 * time.Second).Format(http.TimeFormat)} {
		e := attemptError(domain.UpstreamRateLimit, domain.CertaintyUnknown, domain.Sent, domain.StageHeaders, 429, retryAfter(value, now), "")
		if got := backoff(2, func(d time.Duration) time.Duration {
			if d != 200*time.Millisecond {
				t.Fatal(d)
			}
			return d
		}, e); got != 3*time.Second {
			t.Fatal(got)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := pause(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func FuzzRetryAfter(f *testing.F) {
	f.Add("3")
	f.Add("-1")
	f.Add("18446744073709551616")
	f.Fuzz(func(t *testing.T, raw string) {
		if len(raw) > 1024 {
			return
		}
		if d := retryAfter(raw, time.Unix(0, 0)); d != nil && (*d < 0 || *d > 24*time.Hour) {
			t.Fatal(*d)
		}
	})
}

func TestNoRetryWhenBackoffDoesNotFit(t *testing.T) {
	fixture := httptest.NewServer(http.NotFoundHandler())
	defer fixture.Close()
	f := testsupport.IdentityFixture(t)
	localProvider(&f.Config, fixture)
	r, p := setupRunner(t, f.Config, f)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	r.jitter = func(d time.Duration) time.Duration { return d }
	r.waitRetry = func(context.Context, time.Duration) error { t.Error("backoff cannot fit deadline"); return nil }
	var attempts int
	_, err := r.run(ctx, p, func(context.Context, binding) (domain.EventStream, error) {
		attempts++
		return nil, attemptError(domain.OutcomeUnknown, domain.NotDispatched, domain.NotSent, domain.StageDial, 0, nil, "")
	})
	if err == nil || attempts != 1 || r.admission.activeRequests() != 0 {
		t.Fatal("deadline or cleanup invariant failed", err)
	}
}

func TestDrainDuringBackoffPreventsNextAttempt(t *testing.T) {
	fixture := httptest.NewServer(http.NotFoundHandler())
	defer fixture.Close()
	f := testsupport.IdentityFixture(t)
	localProvider(&f.Config, fixture)
	r, p := setupRunner(t, f.Config, f)
	waiting := make(chan struct{})
	proceed := make(chan struct{})
	r.waitRetry = func(ctx context.Context, _ time.Duration) error {
		close(waiting)
		select {
		case <-proceed:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	var attempts atomic.Int64
	done := make(chan error, 1)
	go func() {
		_, err := r.run(context.Background(), p, func(context.Context, binding) (domain.EventStream, error) {
			attempts.Add(1)
			return nil, attemptError(domain.OutcomeUnknown, domain.NotDispatched, domain.NotSent, domain.StageDial, 0, nil, "")
		})
		done <- err
	}()
	select {
	case <-waiting:
	case <-time.After(time.Second):
		t.Fatal("did not enter backoff")
	}
	// Coordinate at the same admission transition as Shutdown's first step.
	r.admission.mu.Lock()
	r.admission.draining = true
	r.admission.signal()
	r.admission.mu.Unlock()
	close(proceed)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("draining request succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("attempt loop did not exit")
	}
	if attempts.Load() != 1 || r.admission.activeRequests() != 0 {
		t.Fatal("retry after drain or admission leak")
	}
}
