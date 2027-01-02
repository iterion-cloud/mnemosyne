//go:build unix

package mnemosyne

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"testing"
	"testing/synctest"
	"time"
)

func TestStatusRecoveryTriggers(t *testing.T) {
	for _, tc := range []struct {
		name              string
		dial, got, reused bool
		code              int
		enter             bool
	}{
		{"waiting only", false, false, false, 0, false},
		{"dial still pending", true, false, false, 0, true},
		{"new, expired before headers", true, true, false, 0, true},
		{"new, late allow", true, true, false, 200, true},
		{"new, late denial", true, true, false, 403, false},
		{"busy sponsor", true, true, false, 429, false},
		{"reused, expired before headers", false, true, true, 0, false},
		{"idle connection wins over dial", true, true, true, 200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x := setupPair(t)
				peer := x.a.sponsors[x.g.Sponsor]
				peer.recovery = new(statusRecovery)
				copyOfPeer := peer
				var body blockedStatusBody
				peer.client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
					tr := httptrace.ContextClientTrace(r.Context())
					if tc.dial {
						tr.ConnectStart("tcp", "")
					}
					time.Sleep(800 * time.Millisecond)
					if tc.got {
						tr.GotConn(httptrace.GotConnInfo{Reused: tc.reused})
					}
					if tc.code == 0 {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					time.Sleep(2400 * time.Millisecond)
					w := httptest.NewRecorder()
					w.WriteHeader(tc.code)
					resp := w.Result()
					body.ctx = r.Context()
					resp.Body = &body
					return resp, nil
				})
				want := error(unavailable)
				if tc.code == 403 {
					want = admissionDenied
				}
				if err := peer.confirm(t.Context(), newCheck(x.g), time.Now()); err != want || body.read || tc.code != 0 && !body.closed {
					t.Fatal("late status mishandled")
				}
				if copyOfPeer.recovery.active() != tc.enter || new(statusRecovery).active() {
					t.Fatal("unexpected recovery state")
				}
				time.Sleep(statusRecoveryWindow)
				if peer.recovery.active() {
					t.Fatal("recovery did not expire")
				}
			})
		})
	}
}

func TestStatusRecoveryBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		peer := x.a.sponsors[x.g.Sponsor]
		peer.recovery = new(statusRecovery)
		upstream := peer.client.Transport
		count := 0
		parent, cancel := context.WithTimeout(t.Context(), 3100*time.Millisecond)
		defer cancel()
		peer.client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
			count++
			tr := httptrace.ContextClientTrace(r.Context())
			tr.ConnectStart("tcp", "")
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		if err := peer.confirm(parent, newCheck(x.g), time.Now()); err != unavailable || peer.recovery.active() {
			t.Fatal("parent cancellation became a recovery signal")
		}
		peer.recovery.enter()
		start := time.Now()
		time.Sleep(100 * time.Millisecond)
		if err := peer.confirm(t.Context(), newCheck(x.g), start); err != unavailable || time.Since(start) != statusRecoveryWait || count != 2 {
			t.Fatal("acquisition waited beyond the original budget or retried")
		}
		if err := peer.confirm(t.Context(), newCheck(x.g), start); err != unavailable || count != 2 {
			t.Fatal("dispatch after acquisition deadline")
		}
		peer.client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
			tr := httptrace.ContextClientTrace(r.Context())
			time.Sleep(statusRecoveryWait - time.Nanosecond)
			tr.GotConn(httptrace.GotConnInfo{})
			time.Sleep(2400 * time.Millisecond)
			return upstream.RoundTrip(r)
		})
		if err := peer.confirm(t.Context(), newCheck(x.g), time.Now()); err != nil {
			t.Fatal("timer interrupted the acquired connection")
		}
		f2Admin(t, x.b.DB, "", "federation", "withdraw", x.g.ID)
		x.a.sponsors[x.g.Sponsor] = peer
		checkGateRefusal(t, queryF2(x.a.handler(), x.g, "visit", f2Read()), 403)
		if x.calls.Load() != 2 {
			t.Fatal("decision was reused or retried")
		}
	})
}
