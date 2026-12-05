package telemetry

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/puchkovs/gateway-core/internal/domain"
)

type blockedLog struct{ unblock <-chan struct{} }

func (w blockedLog) Write(b []byte) (int, error) { <-w.unblock; return len(b), nil }

func TestMetricsBoundedAndAsyncLogFailure(t *testing.T) {
	gate := make(chan struct{})
	l, stop, err := NewAsyncLogger(blockedLog{gate}, "info")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { close(gate); _ = stop(context.Background()) }()
	for range 600 {
		id, err := domain.NewRequestID()
		if err != nil {
			t.Fatal(err)
		}
		l.Request(id, domain.Chat, domain.GatewayRateLimit, 429, time.Millisecond)
	}
	var out strings.Builder
	if err = l.WriteMetrics(&out, 3, 2); err != nil {
		t.Fatal(err)
	}
	raw := out.String()
	if strings.Contains(raw, "request_id") ||
		!strings.Contains(raw, `gateway_requests_total{outcome="gateway_rate_limit"} 600`) ||
		!strings.Contains(raw, `gateway_request_duration_seconds_bucket{le="+Inf"} 600`) ||
		!strings.Contains(raw, "gateway_active_requests 3") ||
		!strings.Contains(raw, "gateway_telemetry_dropped_total") {
		t.Fatal("bad collector serialization")
	}
	timeout, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if err = stop(timeout); err != context.DeadlineExceeded {
		t.Fatal("blocked log sink did not respect shutdown deadline", err)
	}
}

func TestMetricsKnownUsageOnly(t *testing.T) {
	l, err := New(io.Discard, "error")
	if err != nil {
		t.Fatal(err)
	}
	l.Usage(domain.Usage{})
	count, _ := domain.KnownCount(5)
	usage, _ := domain.NewUsage(count, domain.Count{}, domain.Count{}, domain.Count{}, domain.UsageReported, domain.UsagePartial)
	l.Usage(usage)
	var out strings.Builder
	_ = l.WriteMetrics(&out, 0, 0)
	if !strings.Contains(out.String(), `gateway_usage_tokens_total{direction="input",quality="reported"} 5`) ||
		strings.Contains(out.String(), `direction="output"`) {
		t.Fatal(out.String())
	}
}
