package telemetry

import (
	"context"
	"io"
	"sync"
)

const logQueueSize = 256
const maxLogRecord = 4096

type asyncOutput struct {
	mu      sync.Mutex
	closed  bool
	queue   chan []byte
	dropped func()
}

func (a *asyncOutput) Write(value []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || len(value) > maxLogRecord || len(a.queue) == cap(a.queue) {
		a.dropped()
		return len(value), nil
	}
	a.queue <- append([]byte(nil), value...)
	return len(value), nil
}

// NewAsyncLogger keeps a failed or blocked operating-system log sink outside
// the request path. A single worker owns output and the shutdown caller bounds
// its final flush.
func NewAsyncLogger(output io.Writer, level string) (*Logger, func(context.Context) error, error) {
	a := &asyncOutput{queue: make(chan []byte, logQueueSize)}
	l, err := New(a, level)
	if err != nil {
		return nil, nil, err
	}
	a.dropped = func() { l.metrics.add("gateway_telemetry_dropped_total", "", 1) }
	done := make(chan struct{})
	go func() {
		defer close(done)
		for record := range a.queue {
			if n, err := output.Write(record); err != nil || n != len(record) {
				a.dropped()
			}
		}
	}()
	closeLogger := func(ctx context.Context) error {
		a.mu.Lock()
		if !a.closed {
			a.closed = true
			close(a.queue)
		}
		a.mu.Unlock()
		select {
		case <-done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return l, closeLogger, nil
}
