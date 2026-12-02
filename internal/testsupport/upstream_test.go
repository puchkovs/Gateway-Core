package testsupport

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func mustNew(t *testing.T, o Options) *Upstream {
	t.Helper()
	u, e := New(o)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(u.Close)
	return u
}
func await(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup deadline exceeded")
	}
}
func TestCountedHTTPSmoke(t *testing.T) {
	body := []byte(`{"answer":"fixture","usage":4}`)
	u := mustNew(t, Options{Body: body, Status: 201})
	body[0] = 'x'
	client := u.Client()
	client.Timeout = 2 * time.Second
	req, e := http.NewRequestWithContext(context.Background(), http.MethodPost, u.URL(), strings.NewReader(`{}`))
	if e != nil {
		t.Fatal(e)
	}
	resp, e := client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	if e != nil || closeErr != nil {
		t.Fatal(e, closeErr)
	}
	if resp.StatusCode != 201 || string(got) != `{"answer":"fixture","usage":4}` || u.Requests() != 1 {
		t.Fatal("unexpected response/count", resp.StatusCode, string(got), u.Requests())
	}
	raw := u.URL()
	u.Close()
	u.Close()
	await(t, u.Done())
	if u.Active() != 0 {
		t.Fatal("active handler after close")
	}
	parsed, e := url.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	conn, e := net.DialTimeout("tcp", parsed.Host, 100*time.Millisecond)
	if e == nil {
		conn.Close()
		t.Fatal("listener still open")
	}
}
func TestContextCancellation(t *testing.T) {
	u := mustNew(t, Options{Delay: time.Minute})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "POST", u.URL(), nil)
	if e != nil {
		t.Fatal(e)
	}
	result := make(chan error, 1)
	go func() {
		resp, e := u.Client().Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		result <- e
	}()
	await(t, u.Started())
	cancel()
	select {
	case e := <-result:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("client did not cancel")
	}
	await(t, u.Cancelled())
	u.Close()
	if u.Requests() != 1 || u.Active() != 0 {
		t.Fatal("count/cleanup")
	}
}
func TestCloseCancelsHandlers(t *testing.T) {
	u := mustNew(t, Options{Delay: time.Minute})
	client := u.Client()
	client.Timeout = 2 * time.Second
	done := make(chan struct{})
	go func() {
		defer close(done)
		r, e := client.Post(u.URL(), "application/json", nil)
		if e == nil {
			r.Body.Close()
		}
	}()
	await(t, u.Started())
	closed := make(chan struct{})
	go func() { u.Close(); close(closed) }()
	await(t, closed)
	await(t, done)
	await(t, u.Cancelled())
	if u.Active() != 0 {
		t.Fatal("handler leaked")
	}
}
func TestFaults(t *testing.T) {
	t.Run("drop", func(t *testing.T) {
		u := mustNew(t, Options{DropConnection: true})
		c := u.Client()
		c.Timeout = 2 * time.Second
		r, e := c.Post(u.URL(), "application/json", nil)
		if r != nil {
			r.Body.Close()
		}
		if e == nil || u.Requests() != 1 {
			t.Fatal("drop not observed", e, u.Requests())
		}
	})
	t.Run("delay", func(t *testing.T) {
		u := mustNew(t, Options{Delay: 20 * time.Millisecond, Status: 429})
		start := time.Now()
		r, e := u.Client().Get(u.URL())
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != 429 || time.Since(start) < 20*time.Millisecond {
			t.Fatal("status/delay ignored")
		}
	})
	t.Run("parallel", func(t *testing.T) {
		u := mustNew(t, Options{})
		var wg sync.WaitGroup
		for i := 0; i < 20; i++ {
			wg.Go(func() {
				r, e := u.Client().Post(u.URL(), "application/json", nil)
				if e != nil {
					t.Error(e)
					return
				}
				io.Copy(io.Discard, r.Body)
				r.Body.Close()
			})
		}
		wg.Wait()
		u.Close()
		if u.Requests() != 20 || u.Active() != 0 {
			t.Fatal("counter race")
		}
	})
}
func TestInvalidOptions(t *testing.T) {
	for _, o := range []Options{{Status: 99}, {Status: 600}, {Delay: -1}, {Body: []byte("invalid")}} {
		u, e := New(o)
		if e == nil {
			u.Close()
			t.Fatal("accepted invalid options")
		}
	}
}
