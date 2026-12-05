package telemetry

import (
	"fmt"
	"io"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/puchkovs/gateway-core/internal/domain"
)

var latencyBuckets = [17]float64{.0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120}

type histogram struct {
	bucket [17]uint64
	count  uint64
	sum    float64
}

func (h *histogram) add(d time.Duration) {
	seconds := max(0, d.Seconds())
	h.count++
	h.sum += seconds
	for i, b := range latencyBuckets {
		if seconds <= b {
			h.bucket[i]++
		}
	}
}

type metricKey struct{ name, labels string }
type metrics struct {
	mu         sync.Mutex
	counters   map[metricKey]uint64
	histograms map[metricKey]*histogram
}

func newMetrics() *metrics {
	return &metrics{counters: make(map[metricKey]uint64), histograms: make(map[metricKey]*histogram)}
}
func (m *metrics) add(name, labels string, n uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := metricKey{name, labels}
	if old := m.counters[k]; n > math.MaxUint64-old {
		m.counters[k] = math.MaxUint64
	} else {
		m.counters[k] = old + n
	}
}
func (m *metrics) observe(name, labels string, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := metricKey{name, labels}
	h := m.histograms[k]
	if h == nil {
		h = &histogram{}
		m.histograms[k] = h
	}
	h.add(d)
}

func metricLabels(labels, extra string) string {
	if labels == "" {
		return "{" + extra + "}"
	}
	return "{" + labels + "," + extra + "}"
}

// WriteMetrics snapshots bounded process metrics before writing to the client.
// Network backpressure therefore cannot hold the collector mutex.
func (l *Logger) WriteMetrics(w io.Writer, active, queued int) error {
	m := l.metrics
	var buffer strings.Builder
	m.mu.Lock()
	keys := make([]metricKey, 0, len(m.counters)+len(m.histograms))
	for k := range m.counters {
		keys = append(keys, k)
	}
	for k := range m.histograms {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b metricKey) int {
		if compare := strings.Compare(a.name, b.name); compare != 0 {
			return compare
		}
		return strings.Compare(a.labels, b.labels)
	})
	last := ""
	for _, k := range keys {
		labels := ""
		if k.labels != "" {
			labels = "{" + k.labels + "}"
		}
		h := m.histograms[k]
		if k.name != last {
			kind := "counter"
			if h != nil {
				kind = "histogram"
			}
			fmt.Fprintf(&buffer, "# TYPE %s %s\n", k.name, kind)
			last = k.name
		}
		if h == nil {
			fmt.Fprintf(&buffer, "%s%s %d\n", k.name, labels, m.counters[k])
			continue
		}
		for i, b := range latencyBuckets {
			fmt.Fprintf(&buffer, "%s_bucket%s %d\n", k.name, metricLabels(k.labels, fmt.Sprintf("le=%q", fmt.Sprint(b))), h.bucket[i])
		}
		fmt.Fprintf(&buffer, "%s_bucket%s %d\n%s_sum%s %g\n%s_count%s %d\n",
			k.name, metricLabels(k.labels, `le="+Inf"`), h.count, k.name, labels, h.sum, k.name, labels, h.count)
	}
	m.mu.Unlock()
	fmt.Fprintf(&buffer, "# TYPE gateway_active_requests gauge\ngateway_active_requests %d\n# TYPE gateway_queued_requests gauge\ngateway_queued_requests %d\n", max(0, active), max(0, queued))
	fmt.Fprintf(&buffer, "# TYPE gateway_process_goroutines gauge\ngateway_process_goroutines %d\n", runtime.NumGoroutine())
	_, err := io.WriteString(w, buffer.String())
	return err
}

func (l *Logger) Stage(stage string, elapsed time.Duration) {
	switch stage {
	case "auth", "parse", "route", "admit", "normalize":
		l.metrics.observe("gateway_stage_duration_seconds", fmt.Sprintf("stage=%q", stage), elapsed)
	}
}
func (l *Logger) WriteWait(elapsed time.Duration) {
	l.metrics.observe("gateway_stream_write_wait_seconds", "", elapsed)
}
func (l *Logger) Usage(u domain.Usage) {
	quality := ""
	switch u.Quality() {
	case domain.UsageReported:
		quality = "reported"
	case domain.UsageEstimated:
		quality = "estimated"
	default:
		return
	}
	for i, count := range []domain.Count{u.Input(), u.Output()} {
		if n, ok := count.Value(); ok {
			direction := [2]string{"input", "output"}[i]
			l.metrics.add("gateway_usage_tokens_total", fmt.Sprintf("direction=%q,quality=%q", direction, quality), uint64(n))
		}
	}
}
