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

// Six rereads must see a withdrawal. Distinguish the host's queue and
// sponsor call from the time a remote reader spends reaching the host.
func TestAdmissionRereadSaturation(t *testing.T) {
	legacy := func() *admissionGate {
		return &admissionGate{maxActive: 64, maxWaiting: 80, maxWait: admissionWait}
	}
	for _, side := range []string{"A", "B"} {
		for _, tc := range []struct {
			name                                             string
			gate                                             func() *admissionGate
			readers, remainingMS, rttMS, waitMS, readerRTTMS int
		}{
			{"legacy", legacy, 128, 600, 2400, 3000, 0},
			{"previous", previousReadGate, 128, 600, 2400, 600, 0},
			{"current", newReadGate, 128, 600, 2400, 600, 0},
			{"previous-in-queue", previousReadGate, 216, 600, 1800, 2400, 0},
			{"late-confirmation", previousReadGate, 216, 600, 2400, 3000, 0},
			{"withdraw-in-queue", newReadGate, 216, 600, 1800, 600, 0},
			{"same-load", newReadGate, 216, 600, 2400, 600, 0},
			{"full-wave", newReadGate, 216, 2400, 2400, 2400, 0},
			{"remote-reader", newReadGate, 216, 2400, 2400, 2400, 2400},
		} {
			t.Run(side+"/"+tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					rtt := time.Duration(tc.rttMS) * time.Millisecond
					remaining := time.Duration(tc.remainingMS) * time.Millisecond
					oneWay := time.Duration(tc.readerRTTMS) * time.Millisecond / 2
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
					gate := tc.gate()
					h := x.a.handlerWithGate(gate)
					var priorCalls int32
					if tc.readers == 128 {
						f2Admin(t, withdraw, "", "federation", "withdraw", x.g.ID)
						ack := time.Now()
						checkGateRefusal(t, queryF2(h, x.g, "visit", f2Read()), 403)
						priorCalls = calls
						time.Sleep(time.Until(ack.Add(5100 * time.Millisecond)))
					}

					// The remote readers leave B just after withdrawal. The
					// first wave starts when these readers reach A, so their
					// outbound transit does not count towards time in the FIFO.
					if oneWay != 0 {
						f2Admin(t, withdraw, "", "federation", "withdraw", x.g.ID)
					}
					start := time.Now()
					time.Sleep(oneWay)
					arrival := time.Now()
					// Simulate competing readers on the real FIFO.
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
					fill(tc.readers-gate.maxActive, rtt)
					replies := make(chan *httptest.ResponseRecorder, 6)
					for i := range cap(replies) {
						in := f2Read()
						if i%2 == 1 {
							in = Input{Action: "search", Space: x.g.Space, Query: "sample"}
						}
						go func() { replies <- queryF2(h, x.g, "visit", in) }()
					}
					synctest.Wait()
					checkRouteGate(t, gate, gate.maxActive, tc.readers+cap(replies)-gate.maxActive)
					if x.calls.Load() != priorCalls {
						t.Fatal("unexpected sponsor check before leaving the queue")
					}
					if tc.readers == 216 && oneWay == 0 {
						f2Admin(t, withdraw, "", "federation", "withdraw", x.g.ID)
					}
					want := time.Duration(tc.waitMS) * time.Millisecond
					if side == "B" {
						want += rtt
					}
					for range cap(replies) {
						checkGateRefusal(t, <-replies, 403)
						if elapsed := time.Since(arrival); elapsed != want {
							t.Fatalf("host refused after %v, want %v", elapsed, want)
						}
					}
					// All six replies leave A together on established links.
					time.Sleep(oneWay)
					if elapsed := time.Since(start); elapsed != want+2*oneWay {
						t.Fatalf("reader received refusal after %v, want %v", elapsed, want+2*oneWay)
					}
					background.Wait()
					checkRouteGate(t, gate, 0, 0)
					if x.calls.Load() != priorCalls+int32(cap(replies))*calls {
						t.Fatal("wrong number of sponsor checks")
					}
				})
			})
		}
	}
}
