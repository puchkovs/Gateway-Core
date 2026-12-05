// Package testsupport contains localhost transport fixtures for offline tests.
package testsupport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"time"
)

type Options struct {
	Status         int
	Body           []byte
	Delay          time.Duration
	DropConnection bool
}
type Upstream struct {
	server     *httptest.Server
	cancel     context.CancelFunc
	closeOnce  sync.Once
	startOnce  sync.Once
	cancelOnce sync.Once
	done       chan struct{}
	started    chan struct{}
	cancelled  chan struct{}
	requests   atomic.Int64
	active     atomic.Int64
}

// New makes an independent immutable scenario. It does not read external config.
func New(o Options) (*Upstream, error) {
	if o.Status == 0 {
		o.Status = http.StatusOK
	}
	if o.Body == nil {
		o.Body = []byte(`{"ok":true}`)
	}
	if o.Status < 200 || o.Status > 599 || o.Delay < 0 || o.Delay > time.Minute || len(o.Body) > 1<<20 || !json.Valid(o.Body) {
		return nil, errors.New("mock: invalid_options")
	}
	o.Body = append([]byte(nil), o.Body...)
	ctx, cancel := context.WithCancel(context.Background())
	u := &Upstream{cancel: cancel, done: make(chan struct{}), started: make(chan struct{}), cancelled: make(chan struct{})}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.requests.Add(1)
		u.active.Add(1)
		defer u.active.Add(-1)
		u.startOnce.Do(func() { close(u.started) })
		if o.Delay > 0 {
			timer := time.NewTimer(o.Delay)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-r.Context().Done():
				u.cancelOnce.Do(func() { close(u.cancelled) })
				return
			}
		}
		if r.Context().Err() != nil {
			u.cancelOnce.Do(func() { close(u.cancelled) })
			return
		}
		if o.DropConnection {
			h, ok := w.(http.Hijacker)
			if !ok {
				http.Error(w, "mock transport unavailable", 500)
				return
			}
			conn, _, e := h.Hijack()
			if e == nil {
				conn.Close()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(o.Status)
		_, _ = w.Write(o.Body)
	})
	u.server = httptest.NewUnstartedServer(handler)
	u.server.Config.BaseContext = func(net.Listener) context.Context { return ctx }
	u.server.Config.ReadHeaderTimeout = time.Second
	u.server.Start()
	return u, nil
}
func (u *Upstream) URL() string                { return u.server.URL }
func (u *Upstream) Client() *http.Client       { return u.server.Client() }
func (u *Upstream) Requests() int64            { return u.requests.Load() }
func (u *Upstream) Active() int64              { return u.active.Load() }
func (u *Upstream) Started() <-chan struct{}   { return u.started }
func (u *Upstream) Cancelled() <-chan struct{} { return u.cancelled }
func (u *Upstream) Done() <-chan struct{}      { return u.done }

// Close cancels waiting handlers before joining them and is safe to repeat.
func (u *Upstream) Close() {
	u.closeOnce.Do(func() { u.cancel(); u.server.Close(); u.server.Client().CloseIdleConnections(); close(u.done) })
}

// StreamStep emits exactly one write and flush after its optional barrier.
type StreamStep struct {
	Data string
	Wait <-chan struct{}
}

// StreamingFixture is a counted network fixture with joined request handlers.
type StreamingFixture struct {
	Server   *httptest.Server
	Hits     atomic.Int64
	Finished chan struct{}
	cancel   context.CancelFunc
}

func NewStreamingFixture(media string, status int, steps []StreamStep, inspect func(*http.Request)) *StreamingFixture {
	lifetime, cancel := context.WithCancel(context.Background())
	f := &StreamingFixture{Finished: make(chan struct{}, 64), cancel: cancel}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.Hits.Add(1)
		defer func() {
			select {
			case f.Finished <- struct{}{}:
			default:
			}
		}()
		if inspect != nil {
			inspect(r)
		}
		w.Header().Set("Content-Type", media)
		w.WriteHeader(status)
		w.(http.Flusher).Flush()
		for _, step := range steps {
			if step.Wait != nil {
				select {
				case <-step.Wait:
				case <-r.Context().Done():
					return
				case <-lifetime.Done():
					return
				}
			}
			if _, err := io.WriteString(w, step.Data); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	return f
}

func (f *StreamingFixture) Close() { f.cancel(); f.Server.Close() }
