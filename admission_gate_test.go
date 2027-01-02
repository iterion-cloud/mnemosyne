package mnemosyne

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestAdmissionGateObserver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type event struct {
			ctx  context.Context
			why  admissionExit
			wait time.Duration
		}
		g := &admissionGate{active: 95, maxActive: 96, maxWaiting: 1, maxWait: admissionWait}
		events := make(chan event, 2)
		g.observe = func(ctx context.Context, why admissionExit, wait time.Duration) {
			// A diagnostic callback must be able to take the gate lock.
			g.mu.Lock()
			g.mu.Unlock()
			events <- event{ctx, why, wait}
		}
		check := func(ctx context.Context, why admissionExit, wait time.Duration) {
			t.Helper()
			if got := <-events; got != (event{ctx, why, wait}) {
				t.Fatalf("unexpected gate event %d after %v", got.why, got.wait)
			}
		}
		g.acquire(t.Context())
		check(t.Context(), admittedImmediately, 0)
		ctx, cancel := context.WithCancel(t.Context())
		go g.acquire(ctx)
		synctest.Wait()
		g.acquire(t.Context())
		check(t.Context(), admissionFull, 0)
		time.Sleep(time.Second)
		cancel()
		check(ctx, admissionCanceled, time.Second)
		g.acquire(ctx)
		check(ctx, admissionCanceled, 0)
		g.acquire(t.Context())
		check(t.Context(), admissionExpired, admissionWait)
		time.AfterFunc(time.Second, g.release)
		g.acquire(t.Context())
		check(t.Context(), admittedAfterWait, time.Second)
	})
}

func TestAdmissionGateFIFO(t *testing.T) {
	check := func(t *testing.T, g *admissionGate, active, pending int) {
		if g.maxWaiting != pending || g.maxActive != active {
			t.Fatal("unexpected admission limits")
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if g.acquire(ctx) || g.active != 0 {
			t.Fatal("already canceled request took a slot")
		}
		for range active {
			if !g.acquire(t.Context()) {
				t.Fatal("unexpected early refusal")
			}
		}
		order := make(chan int, pending+1)
		add := func(id int) {
			go func() {
				if g.acquire(t.Context()) {
					order <- id
				} else {
					order <- -1
				}
			}()
			synctest.Wait()
		}
		for i := range pending {
			add(i)
		}
		start := time.Now()
		if g.acquire(t.Context()) || !time.Now().Equal(start) || g.waiting.Len() != pending {
			t.Fatal("overflow should fail immediately")
		}
		for i := range pending + 1 {
			g.release()
			if i == 0 {
				// A client that just completed tries again immediately.
				add(pending)
			}
			if got := <-order; got != i {
				t.Fatalf("admitted %d, want %d", got, i)
			}
		}
		if g.active != active || g.waiting.Len() != 0 {
			t.Fatal("wrong number of occupied slots after direct handoffs")
		}
		for range active {
			g.release()
		}
		if g.active != 0 {
			t.Fatal("slot leak")
		}
	}
	synctest.Test(t, func(t *testing.T) { check(t, newReadGate(), 112, 112) })
	synctest.Test(t, func(t *testing.T) { check(t, newStatusGate(), 64, 112) })
}

func TestAdmissionGateCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &admissionGate{active: 96, maxActive: 96, maxWaiting: 2, maxWait: admissionWait}
		ctx, cancel := context.WithCancel(t.Context())
		first, second := make(chan bool, 1), make(chan bool, 1)
		go func() { first <- g.acquire(ctx) }()
		synctest.Wait()
		go func() { second <- g.acquire(t.Context()) }()
		synctest.Wait()
		start := time.Now()
		cancel()
		if <-first || !time.Now().Equal(start) {
			t.Fatal("canceled waiter retained its position")
		}
		g.mu.Lock()
		pending := g.waiting.Len()
		g.mu.Unlock()
		if pending != 1 {
			t.Fatalf("waiting=%d, want 1", pending)
		}
		if <-second || time.Since(start) != 3500*time.Millisecond || g.waiting.Len() != 0 || g.active != 96 {
			t.Fatal("unexpected expiration or capacity change")
		}
		g.release()
		if !g.acquire(t.Context()) {
			t.Fatal("slot not reusable")
		}
	})
}

// Separate the grant from the wake-up to cover both losing cases without
// relying on a particular scheduling decision by the runtime.
func TestAdmissionGateHandoff(t *testing.T) {
	for _, expire := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			g := &admissionGate{active: 96, maxActive: 96, maxWaiting: 2, maxWait: admissionWait}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			w := &admissionWaiter{ready: make(chan struct{}), deadline: time.Now().Add(admissionWait), canceled: ctx.Done()}
			entry := g.waiting.PushBack(w)
			time.Sleep(time.Second)
			next := make(chan bool, 1)
			go func() { next <- g.acquire(t.Context()) }()
			synctest.Wait()
			g.release()
			<-w.ready
			want := admissionCanceled
			if expire {
				want = admissionExpired
				time.Sleep(time.Until(w.deadline))
			} else {
				cancel()
			}
			if g.finish(entry) != want || !<-next || g.active != 96 || g.waiting.Len() != 0 {
				t.Fatal("abandoned grant was not passed exactly once")
			}
		})
	}
}

func TestAdmissionGateReleaseRace(t *testing.T) {
	for range 100 {
		g := &admissionGate{active: 96, maxActive: 96, maxWaiting: 1, maxWait: admissionWait}
		ctx, cancel := context.WithCancel(t.Context())
		var wg sync.WaitGroup
		wg.Go(func() {
			if g.acquire(ctx) {
				g.release()
			}
		})
		wg.Go(cancel)
		wg.Go(g.release)
		wg.Wait()
		if g.active != 95 || g.waiting.Len() != 0 {
			t.Fatal("unbalanced cancellation")
		}
	}
}

// Fixed arrivals, independent of the number of successes or refusals.
// Model 128 direct requests arriving just before one or two origins each
// send their maximum of 112 checks. All share one gate, with no reservations.
func TestStatusBursts(t *testing.T) {
	for _, tc := range []struct {
		name          string
		gate          func() *admissionGate
		direct, first int
	}{
		{"previous", func() *admissionGate {
			return &admissionGate{maxActive: 64, maxWaiting: 48, maxWait: 150 * time.Millisecond}
		}, 112, 0},
		{"current", newStatusGate, 128, 48},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := tc.gate()
				for _, origins := range []int{1, 2} {
					burst := func(n int) <-chan bool {
						out := make(chan bool, n)
						for range n {
							go func() {
								ok := g.acquire(t.Context())
								if ok {
									time.Sleep(10 * time.Millisecond)
									g.release()
								}
								out <- ok
							}()
						}
						synctest.Wait()
						return out
					}
					start := time.Now()
					groups := []<-chan bool{burst(128)}
					for range origins {
						groups = append(groups, burst(112))
					}
					for i, group := range groups {
						served := 0
						for range cap(group) {
							if <-group {
								served++
							}
						}
						if want := []int{tc.direct, tc.first, 0}[i]; served != want {
							t.Fatalf("group %d served %d, want %d", i, served, want)
						}
					}
					if time.Since(start) > 30*time.Millisecond || g.active != 0 || g.waiting.Len() != 0 {
						t.Fatal("burst did not drain within three waves")
					}
				}
			})
		})
	}
}
