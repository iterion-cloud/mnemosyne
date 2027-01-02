//go:build unix

package mnemosyne

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func occupyRouteGate(t *testing.T, gate *admissionGate) {
	t.Helper()
	for range gate.maxActive {
		if !gate.acquire(t.Context()) {
			t.Fatal("cannot fill the active slots")
		}
	}
}

func checkRouteGate(t *testing.T, gate *admissionGate, active, waiting int) {
	t.Helper()
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if gate.active != active || gate.waiting.Len() != waiting {
		t.Fatalf("active=%d waiting=%d, want %d and %d", gate.active, gate.waiting.Len(), active, waiting)
	}
}

func checkGateRefusal(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want || w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected empty no-store %d, got status=%d bytes=%d", want, w.Code, w.Body.Len())
	}
}

func TestAdmissionGateWaitLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		gate := newReadGate()
		h := x.a.handlerWithGate(gate)
		occupyRouteGate(t, gate)
		start := time.Now()
		checkGateRefusal(t, queryF2(h, x.g, "visit", f2Read()), 429)
		if time.Since(start) != 3500*time.Millisecond || x.calls.Load() != 0 {
			t.Fatal("queue expiration changed or started a sponsor check")
		}
		checkRouteGate(t, gate, 112, 0)
	})
}

// A late 403 can come from the wait before a single status check or from
// a new client request after a peer timeout. Neither may deliver the note.
func TestAdmissionDelayedDenial(t *testing.T) {
	for _, cause := range []string{"queue", "lost-reply"} {
		t.Run(cause, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x := setupPair(t)
				f2Note(t, x.a.Service, "local-a", "", "sample")
				x.a.DB = observedReadStore{Store: x.a.DB, receiptKey: receiptPrefix + x.g.ID,
					afterCommit: func() { t.Error("read committed after withdrawal") }}
				gate := newReadGate()
				h := x.a.handlerWithGate(gate)
				peer := x.a.sponsors[x.g.Sponsor].client
				upstream := peer.Transport
				peer.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
					time.Sleep(1200 * time.Millisecond)
					resp, err := upstream.RoundTrip(r)
					if err != nil || resp.StatusCode != 403 {
						t.Fatal("expected B to refuse the withdrawn admission")
					}
					if cause == "lost-reply" && x.calls.Load() == 1 {
						resp.Body.Close()
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					time.Sleep(1200 * time.Millisecond)
					return resp, nil
				})
				f2Admin(t, x.b.DB, "", "federation", "withdraw", x.g.ID)
				ack := time.Now()
				want, calls := 5400*time.Millisecond, int32(1)
				if cause == "queue" {
					occupyRouteGate(t, gate)
					time.AfterFunc(3*time.Second, gate.release)
				} else {
					checkGateRefusal(t, queryF2(h, x.g, "visit", f2Read()), 503)
					if x.calls.Load() != 1 || time.Since(ack) != 4*time.Second {
						t.Fatal("expected one peer timeout without a server retry")
					}
					time.Sleep(77 * time.Millisecond) // first client backoff in the pilot
					want, calls = 6477*time.Millisecond, 2
				}
				checkGateRefusal(t, queryF2(h, x.g, "visit", f2Read()), 403)
				if time.Since(ack) != want || x.calls.Load() != calls {
					t.Fatal("unexpected refusal time or number of status checks")
				}
			})
		})
	}
}

func checkGateSuccess(t *testing.T, in Input, w *httptest.ResponseRecorder, revision string) {
	t.Helper()
	if in.Action == "read" {
		checkF2Read(t, w, revision)
		return
	}
	var result Result
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Events) != 1 ||
		result.Events[0].ID != revision || result.Events[0].Text != "sample" {
		t.Errorf("expected matching search revision, status=%d", w.Code)
	}
}

// Record entry into the handler's decoder, independently of response order.
type gateRouteBody struct {
	io.ReadCloser
	index int
	order chan<- int
}

func (b *gateRouteBody) Read(buf []byte) (int, error) {
	if b.order != nil {
		b.order <- b.index
		b.order = nil
	}
	return b.ReadCloser.Read(buf)
}

func TestAdmissionGateReadSearchFIFO(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		revision := f2Note(t, x.a.Service, "local-a", "", "sample")
		gate := newReadGate()
		h := x.a.handlerWithGate(gate)
		occupyRouteGate(t, gate)
		actions := []Input{f2Read(), {Action: "search", Space: x.g.Space, Query: "sample"}}
		const pending = 112
		order := make(chan int, pending+2)
		query := func(i int) *httptest.ResponseRecorder {
			traced := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Body = &gateRouteBody{r.Body, i, order}
				h.ServeHTTP(w, r)
			})
			return queryF2(traced, x.g, "visit", actions[i%2])
		}
		var group sync.WaitGroup
		for i := range pending {
			group.Go(func() { checkGateSuccess(t, actions[i%2], query(i), revision) })
			synctest.Wait()
			checkRouteGate(t, gate, 112, i+1)
		}
		start := time.Now()
		checkGateRefusal(t, query(pending), 429)
		checkGateRefusal(t, query(pending+1), 429)
		if time.Since(start) != 0 || len(order) != 0 || x.calls.Load() != 0 {
			t.Fatal("overflow waited or a pending request started work")
		}
		// A single available slot passes from read to search to read.
		gate.release()
		group.Wait()
		checkRouteGate(t, gate, 111, 0)
		if len(order) != pending || x.calls.Load() != pending {
			t.Fatalf("body reads=%d sponsor calls=%d", len(order), x.calls.Load())
		}
		for i := range pending {
			if got := <-order; got != i {
				t.Fatalf("entry %d served request %d", i, got)
			}
		}
	})
}

func TestAdmissionGateMixedWithdrawalAndRollback(t *testing.T) {
	for _, side := range []string{"A", "B"} {
		for _, in := range []Input{f2Read(), {Action: "search", Space: "common", Query: "sample"}} {
			t.Run(side+"/"+in.Action, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					x := setupPair(t)
					revision := f2Note(t, x.a.Service, "local-a", "", "sample")
					withdraw, callsPerDenial := x.a.DB, int32(0)
					if side == "B" {
						withdraw, callsPerDenial = x.b.DB, 1
					}
					var checks, commits atomic.Int32
					x.a.DB = observedReadStore{Store: x.a.DB, receiptKey: receiptPrefix + x.g.ID,
						afterAuth: func() { checks.Add(1) }, afterCommit: func() { commits.Add(1) }}
					old, current := &admissionGate{maxActive: 64}, newReadGate()
					immediate, queued := x.a.handlerWithGate(old), x.a.handlerWithGate(current)
					request := func(h http.Handler) *httptest.ResponseRecorder {
						return queryF2(h, x.g, "visit", in)
					}
					// Same revision and admission on both replicas before saturation.
					checkGateSuccess(t, in, request(immediate), revision)
					checkGateSuccess(t, in, request(queued), revision)
					occupyRouteGate(t, old)
					occupyRouteGate(t, current)
					pending := make(chan *httptest.ResponseRecorder, 1)
					go func() { pending <- request(queued) }()
					synctest.Wait()
					checkRouteGate(t, current, 112, 1)
					start := time.Now()
					checkGateRefusal(t, request(immediate), 429)
					if time.Since(start) != 0 || checks.Load() != 2 || commits.Load() != 2 || x.calls.Load() != 2 {
						t.Fatal("unexpected work during saturation")
					}
					old.release()
					time.Sleep(3 * time.Second)
					f2Admin(t, withdraw, "", "federation", "withdraw", x.g.ID)
					checkRouteGate(t, current, 112, 1)
					current.release()
					expectedCalls := int32(2)
					denied := func(w *httptest.ResponseRecorder) {
						t.Helper()
						checkGateRefusal(t, w, 403)
						expectedCalls += callsPerDenial
						if x.calls.Load() != expectedCalls || commits.Load() != 2 {
							t.Fatal("unexpected sponsor call or receipt after withdrawal")
						}
					}
					denied(<-pending)
					checkRouteGate(t, current, 111, 0)

					// Both existing replicas see the withdrawal. Replacing the
					// queuing replica restores the old overload policy only.
					denied(request(immediate))
					denied(request(queued))
					previous := &admissionGate{maxActive: 64, maxWaiting: 80, maxWait: admissionWait}
					prior := x.a.handlerWithGate(previous)
					occupyRouteGate(t, previous)
					go func() { pending <- request(prior) }()
					synctest.Wait()
					checkRouteGate(t, previous, 64, 1)
					previous.release()
					denied(<-pending)
					checkRouteGate(t, previous, 63, 0)
					replacement := &admissionGate{maxActive: 64}
					rollback := x.a.handlerWithGate(replacement)
					occupyRouteGate(t, replacement)
					start = time.Now()
					checkGateRefusal(t, request(rollback), 429)
					if time.Since(start) != 0 {
						t.Fatal("rollback still queued a request")
					}
					replacement.release()
					denied(request(rollback))
				})
			})
		}
	}
}
