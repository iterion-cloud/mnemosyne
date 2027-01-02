//go:build unix

package mnemosyne

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Sixteen expensive sections, including at most twelve pre-checks. Returning
// reads still get four places while every pre-check is held by a slow store.
func TestAdmissionLocalBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := localBudget{make(chan struct{}, federatedLocal), make(chan struct{}, federatedInitial)}
		var wg sync.WaitGroup
		var started atomic.Int32
		release := make(chan struct{})
		defer wg.Wait()
		unblock := sync.OnceFunc(func() { close(release) })
		defer unblock()
		hold := func() error { started.Add(1); <-release; return nil }
		for range 12 {
			wg.Go(func() {
				if err := b.run(t.Context(), true, hold); err != nil {
					t.Error("initial phase refused")
				}
			})
		}
		synctest.Wait()
		never := func() error { t.Error("unexpected local work"); return nil }
		start := time.Now()
		if err := b.run(t.Context(), true, never); err != federatedBusy || time.Since(start) != 250*time.Millisecond {
			t.Fatal("initial cap or wait limit")
		}
		for range 4 {
			wg.Go(func() {
				if err := b.run(t.Context(), false, hold); err != nil {
					t.Error("return phase refused")
				}
			})
		}
		synctest.Wait()
		if started.Load() != 16 {
			t.Fatal("missing reserved return capacity")
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- b.run(ctx, false, never) }()
		synctest.Wait()
		start = time.Now()
		cancel()
		if err := <-done; err != federatedBusy || time.Since(start) != 0 {
			t.Fatal("queue ignored cancellation")
		}
		unblock()
		wg.Wait()
		if err := b.run(t.Context(), true, func() error { return invalid }); err != invalid || len(b.initial) != 0 || len(b.work) != 0 {
			t.Fatal("local slots leaked")
		}
	})
}

// Control the instant of the sponsor's answer. Occupy the local budget
// just before A receives it, without holding the store across the wait.
func TestAdmissionQueuedDecision(t *testing.T) {
	for _, tc := range []struct {
		name string
		want int
	}{{"withdraw", 403}, {"full", 429}, {"boundary", 503}, {"inside", 200}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x := setupPair(t)
				revision := f2Note(t, x.a.Service, "local-a", "", "sample")
				const queued = 150 * time.Millisecond
				if tc.name == "boundary" || tc.name == "inside" {
					x.a.DB = observedReadStore{Store: x.a.DB, receiptKey: receiptPrefix + x.g.ID, afterCommit: func() {
						delay := 5*time.Second - queued
						if tc.name == "inside" {
							delay -= time.Nanosecond
						}
						time.Sleep(delay)
					}}
				}
				client := x.a.sponsors[x.g.Sponsor].client
				transport := client.Transport
				var local localBudget
				h := x.a.limit(func(w http.ResponseWriter, r *http.Request, b localBudget) error {
					local = b
					return x.a.knowledge(w, r, b)
				}, newReadGate())
				client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
					resp, err := transport.RoundTrip(r)
					for range cap(local.work) {
						local.work <- struct{}{}
					}
					if tc.name == "full" {
						return resp, err
					}
					go func() {
						time.Sleep(queued)
						if tc.name == "withdraw" {
							if err := RunAdmin(x.a.DB, []string{"federation", "withdraw", x.g.ID}, nil); err != nil {
								t.Error("withdraw failed")
							}
						}
						for range cap(local.work) {
							<-local.work
						}
					}()
					return resp, err
				})
				start := time.Now()
				w := queryF2(h, x.g, "visit", f2Read())
				if w.Code != tc.want || x.calls.Load() != 1 || time.Since(start) < queued {
					t.Fatalf("status=%d calls=%d elapsed=%v", w.Code, x.calls.Load(), time.Since(start))
				}
				if tc.want == 200 {
					checkF2Read(t, w, revision)
				} else if w.Body.Len() != 0 {
					t.Error("refusal returned data")
				}
				if tc.name == "boundary" && time.Since(start) != 5*time.Second {
					t.Fatal("decision deadline moved")
				}
				if tc.name == "full" && time.Since(start) != 250*time.Millisecond {
					t.Fatal("return queue exceeded its budget")
				}
			})
		})
	}
}

func TestAdmissionRouteBudgets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		revision := f2Note(t, x.a.Service, "local-a", "", "sample")
		h := x.a.handler()
		client := x.a.sponsors[x.g.Sponsor].client
		transport := client.Transport
		var waiting atomic.Int32
		release := make(chan struct{})
		// After the barrier, avoid turning a test of A's capacity into
		// a simultaneous burst of 112 requests against a single B.
		sponsor := make(chan struct{}, 64)
		unblock := sync.OnceFunc(func() { close(release) })
		client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
			waiting.Add(1)
			<-release
			sponsor <- struct{}{}
			defer func() { <-sponsor }()
			return transport.RoundTrip(r)
		})
		var wg sync.WaitGroup
		defer wg.Wait()
		defer unblock()
		for range 112 {
			wg.Go(func() { checkF2Read(t, queryF2(h, x.g, "visit", f2Read()), revision) })
		}
		synctest.Wait()
		if waiting.Load() != 112 {
			t.Fatalf("outgoing requests=%d", waiting.Load())
		}
		// Check the other routes while the 113th read waits. Advancing
		// the clock to the queue deadline would expire every peer call.
		queued := make(chan *httptest.ResponseRecorder, 1)
		go func() { queued <- queryF2(h, x.g, "visit", f2Read()) }()
		synctest.Wait()
		if waiting.Load() != 112 || len(queued) != 0 {
			t.Fatal("113th read did not wait")
		}
		// The missing status payload must reach the status handler (400), while
		// a valid local health check still reaches the local API (204).
		for _, probe := range []struct {
			method, path string
			code         int
		}{{"POST", statusPath, 400}, {"GET", "/readyz", 204}} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(probe.method, probe.path, nil))
			if w.Code != probe.code {
				t.Errorf("%s returned %d", probe.path, w.Code)
			}
		}
		unblock()
		wg.Wait()
		checkF2Read(t, <-queued, revision)
		if waiting.Load() != 113 || x.calls.Load() != 113 {
			t.Fatal("expected one status call per admitted read")
		}
	})
}

// Hold the actual sponsor responses after their transactions. This fills the
// status route without consuming any of the sixteen local transaction slots.
func TestAdmissionStatusRouteCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		h := x.b.handler()
		blocked := make(chan struct{}, 64)
		resume := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(resume) })
		var wg sync.WaitGroup
		defer wg.Wait()
		defer unblock()
		for range 64 {
			wg.Go(func() {
				w := httptest.NewRecorder()
				h.ServeHTTP(&slowF2Writer{w, blocked, resume}, x.statusProbe())
				if w.Code != 200 {
					t.Errorf("held status returned %d", w.Code)
				}
			})
		}
		synctest.Wait()
		if len(blocked) != 64 {
			t.Fatalf("held %d status responses, want 64", len(blocked))
		}
		send := func(ctx context.Context) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, x.statusProbe().WithContext(ctx))
			return w
		}
		start := time.Now()
		checkGateRefusal(t, send(t.Context()), 429)
		if time.Since(start) != 150*time.Millisecond {
			t.Fatal("65th status request did not wait for the status deadline")
		}

		// A canceled waiter frees one position, even while every writer stalls.
		ctx, cancel := context.WithCancel(t.Context())
		canceled := make(chan *httptest.ResponseRecorder, 1)
		go func() { canceled <- send(ctx) }()
		pending := make(chan *httptest.ResponseRecorder, 112)
		for range 111 {
			go func() { pending <- send(t.Context()) }()
		}
		synctest.Wait()
		start = time.Now()
		checkGateRefusal(t, send(t.Context()), 429)
		cancel()
		checkGateRefusal(t, <-canceled, 429)
		go func() { pending <- send(t.Context()) }()
		synctest.Wait()
		if time.Since(start) != 0 || len(pending) != 0 {
			t.Fatal("overflow waited or replacement was refused")
		}
		// The mismatched origin must reach the independent read handler.
		checkGateRefusal(t, queryF2(h, x.g, "visit", f2Read()), 403)
		time.Sleep(149 * time.Millisecond)
		f2Admin(t, x.b.DB, "", "federation", "withdraw", x.g.ID)
		unblock()
		wg.Wait()
		for range 112 {
			checkGateRefusal(t, <-pending, 403)
		}
		checkGateRefusal(t, send(t.Context()), 403)
	})
}

func (x *pairFixture) statusProbe() *http.Request {
	r := httptest.NewRequest("POST", statusPath, bytes.NewReader(pack(newCheck(x.g))))
	r.Header.Set("Authorization", "Bearer "+x.a.sponsors[x.g.Sponsor].token)
	return r
}

// Model the part of a status transaction that cannot be interrupted by
// canceling the HTTP context. Do not hold the in-memory store's mutex.
type stalledStatusStore struct {
	Store
	started chan struct{}
	release chan struct{}
}

func (s stalledStatusStore) Update(fn func(Tx) error) error {
	s.started <- struct{}{}
	<-s.release
	return s.Store.Update(fn)
}

func TestAdmissionStatusStalledTransactions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		db := stalledStatusStore{x.b.DB, make(chan struct{}, 17), make(chan struct{})}
		x.b.DB = db
		gate := newStatusGate()
		h := x.b.limit(x.b.status, gate)
		send := func(ctx context.Context) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, x.statusProbe().WithContext(ctx))
			return w
		}
		ctx, cancel := context.WithCancel(t.Context())
		stalled := make(chan *httptest.ResponseRecorder, 16)
		for range 16 {
			go func() { stalled <- send(ctx) }()
		}
		synctest.Wait()
		cancel()
		synctest.Wait()
		checkRouteGate(t, gate, 16, 0)
		if len(db.started) != 16 {
			t.Fatal("expected sixteen blocked transactions")
		}
		start := time.Now()
		local := make(chan *httptest.ResponseRecorder, 48)
		for range 48 {
			go func() { local <- send(t.Context()) }()
		}
		synctest.Wait()
		checkRouteGate(t, gate, 64, 0)
		queued := make(chan *httptest.ResponseRecorder, 112)
		for range 112 {
			go func() { queued <- send(t.Context()) }()
		}
		synctest.Wait()
		checkRouteGate(t, gate, 64, 112)
		checkGateRefusal(t, send(t.Context()), 429)
		if time.Since(start) != 0 {
			t.Fatal("177th status request waited despite a full queue")
		}
		for range 112 {
			checkGateRefusal(t, <-queued, 429)
		}
		checkRouteGate(t, gate, 64, 0)
		if time.Since(start) != 150*time.Millisecond {
			t.Fatal("status queue did not expire first")
		}
		for range 48 {
			checkGateRefusal(t, <-local, 429)
		}
		if time.Since(start) != 250*time.Millisecond || len(db.started) != 16 {
			t.Fatal("local waits started extra work or exceeded their budget")
		}
		checkRouteGate(t, gate, 16, 0)
		time.Sleep(time.Until(start.Add(10 * time.Second)))
		close(db.release)
		for range 16 {
			checkGateRefusal(t, <-stalled, 503)
		}
		checkRouteGate(t, gate, 0, 0)
		if send(t.Context()).Code != 200 || len(db.started) != 17 || time.Since(start) != 10*time.Second {
			t.Fatal("status service did not recover when the transactions returned")
		}
	})
}
