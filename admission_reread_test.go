//go:build unix

package mnemosyne

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// Keep the same 128 background readers and six rereads in both cases.
// The first group of active readers has 600 ms left. Each queued reader
// needs a full 2.4 s round trip once it gets a slot.
func TestAdmissionRereadSaturation(t *testing.T) {
	for _, side := range []string{"A", "B"} {
		for _, mode := range []string{"previous", "current"} {
			t.Run(side+"/"+mode, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					const rtt = 2400 * time.Millisecond
					const remaining = 600 * time.Millisecond
					x := setupPair(t)
					f2Note(t, x.a.Service, "local-a", "", "sample")
					withdraw, calls := x.a.DB, int32(0)
					if side == "B" {
						withdraw, calls = x.b.DB, 1
					}
					x.a.DB = observedReadStore{Store: x.a.DB, receiptKey: receiptPrefix + x.g.ID,
						afterCommit: func() { t.Error("read committed after withdrawal") }}
					client := x.a.sponsors[x.g.Sponsor].client
					upstream := client.Transport
					client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
						time.Sleep(rtt / 2)
						resp, err := upstream.RoundTrip(r)
						time.Sleep(rtt / 2)
						return resp, err
					})
					gate := newReadGate()
					wait := remaining
					if mode == "previous" {
						gate = &admissionGate{maxActive: 64, maxWaiting: 80}
						wait += rtt
					}
					h := x.a.handlerWithGate(gate)
					f2Admin(t, withdraw, "", "federation", "withdraw", x.g.ID)
					ack := time.Now()
					checkGateRefusal(t, queryF2(h, x.g, "visit", f2Read()), 403)
					time.Sleep(time.Until(ack.Add(5100 * time.Millisecond)))

					// Only the background load is simulated. The rereads use
					// the real FIFO, handlers and both admission registries.
					var background sync.WaitGroup
					fill := func(n int, duration time.Duration) {
						for range n {
							background.Go(func() {
								if !gate.acquire(t.Context()) {
									t.Error("background reader refused")
									return
								}
								time.Sleep(duration)
								gate.release()
							})
						}
						synctest.Wait()
					}
					fill(gate.maxActive, remaining)
					fill(128-gate.maxActive, rtt)
					replies := make(chan *httptest.ResponseRecorder, 6)
					start := time.Now()
					for i := range cap(replies) {
						in := f2Read()
						if i%2 == 1 {
							in = Input{Action: "search", Space: x.g.Space, Query: "sample"}
						}
						go func() { replies <- queryF2(h, x.g, "visit", in) }()
					}
					synctest.Wait()
					checkRouteGate(t, gate, gate.maxActive, 134-gate.maxActive)
					if x.calls.Load() != calls {
						t.Fatal("unexpected sponsor check before leaving the queue")
					}
					want := wait
					if side == "B" {
						want += rtt
					}
					for range cap(replies) {
						checkGateRefusal(t, <-replies, 403)
						if elapsed := time.Since(start); elapsed != want || (mode == "current" && elapsed >= 5*time.Second) {
							t.Fatalf("reread confirmed after %v, want %v", elapsed, want)
						}
					}
					background.Wait()
					checkRouteGate(t, gate, 0, 0)
					if x.calls.Load() != 7*calls {
						t.Fatal("wrong number of sponsor checks")
					}
				})
			})
		}
	}
}
