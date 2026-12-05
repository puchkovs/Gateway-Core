package execution

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/testsupport"
)

func TestAdmissionBoundedQueueAndCancellation(t *testing.T) {
	fixture := httptest.NewServer(http.NotFoundHandler())
	defer fixture.Close()
	f := testsupport.IdentityFixture(t)
	c := f.Config
	localProvider(&c, fixture)
	c.Admission.ActiveGlobal = 1
	c.Admission.ActiveTenant = 1
	c.Admission.PerDeployment = 1
	c.Admission.QueueGlobal = 1
	c.Admission.QueueTenant = 1
	c.Admission.QueueWaitMs = 100
	r, p := setupRunner(t, c, f)
	ctx, release, err := r.admission.begin(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	wait, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, free, e := r.admission.begin(wait, p)
		if free != nil {
			free()
		}
		done <- e
	}()
	for until := time.Now().Add(time.Second); ; {
		r.admission.mu.Lock()
		queued := len(r.admission.waiters)
		r.admission.mu.Unlock()
		if queued == 1 {
			break
		}
		if time.Now().After(until) {
			t.Fatal("request did not queue")
		}
		time.Sleep(time.Millisecond)
	}
	if _, _, e := r.admission.begin(context.Background(), p); e == nil {
		t.Fatal("queue overflow admitted")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	b, releaseDeployment, err := r.admission.acquire(ctx, p.TenantID(), []binding{r.bindings["d-a"]})
	if err != nil || b.deployment.ID() != "d-a" {
		t.Fatal(err)
	}
	defer releaseDeployment()
	timeout, stop := context.WithTimeout(ctx, 10*time.Millisecond)
	defer stop()
	if _, _, err = r.admission.acquire(timeout, p.TenantID(), []binding{b}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	releaseDeployment()
	releaseDeployment()
	release()
	release()
	r.admission.mu.Lock()
	defer r.admission.mu.Unlock()
	if len(r.admission.waiters)+len(r.admission.active)+len(r.admission.used)+len(r.admission.running) != 0 {
		t.Fatal("permits leaked")
	}
}

func TestAtomicRateBoundary(t *testing.T) {
	fixture := httptest.NewServer(http.NotFoundHandler())
	defer fixture.Close()
	f := testsupport.IdentityFixture(t)
	c := f.Config
	localProvider(&c, fixture)
	c.Limits.RpmPerKey = 13
	r, p := setupRunner(t, c, f)
	now := time.Unix(100, 0)
	r.admission.now = func() time.Time { return now }
	var accepted, limited, unexpected atomic.Int64
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			_, release, err := r.admission.begin(context.Background(), p)
			if err == nil {
				accepted.Add(1)
				release()
				return
			}
			var rate domain.RateError
			if errors.As(err, &rate) && rate.Wait > 0 {
				limited.Add(1)
			} else {
				unexpected.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 13 || limited.Load() != 11 || unexpected.Load() != 0 {
		t.Fatal(accepted.Load(), limited.Load(), unexpected.Load())
	}
	now = now.Add(time.Minute)
	_, release, err := r.admission.begin(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestRuntimeDrainCancelsAndRejects(t *testing.T) {
	fixture := httptest.NewServer(http.NotFoundHandler())
	defer fixture.Close()
	f := testsupport.IdentityFixture(t)
	c := f.Config
	localProvider(&c, fixture)
	r, p := setupRunner(t, c, f)
	ctx, release, err := r.admission.begin(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { <-ctx.Done(); release(); close(done) }()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err = r.Shutdown(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	<-done
	if r.Ready() {
		t.Fatal("runtime remained ready after drain")
	}
	if _, _, err = r.admission.begin(context.Background(), p); err == nil {
		t.Fatal("runtime admitted after drain")
	}
}

func FuzzTokenBucket(f *testing.F) {
	f.Add(int64(0), int64(1000000000), uint8(60))
	f.Fuzz(func(t *testing.T, first, second int64, raw uint8) {
		rpm := int(raw%60) + 1
		var b bucket
		start := time.Unix(20, 0)
		for _, ns := range []int64{0, first, second, 0} {
			wait, ok := b.take(start.Add(time.Duration(ns)), rpm)
			if b.balance < 0 || b.balance > int64(rpm)*tokenUnit || !ok && (wait <= 0 || wait > time.Minute) {
				t.Fatal("bucket invariant violated")
			}
		}
	})
}
