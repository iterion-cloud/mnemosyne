//go:build unix

package mnemosyne

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestAdmissionStatusBoundaries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		peer := x.a.sponsors[x.g.Sponsor]
		for _, tc := range []struct {
			code  int
			limit time.Duration
			early error
		}{
			{200, 3 * time.Second, nil},
			{401, 3 * time.Second, admissionDenied},
			{403, 4 * time.Second, admissionDenied},
			{429, 3 * time.Second, unavailable},
			{503, 3 * time.Second, unavailable},
		} {
			for _, delta := range []time.Duration{-time.Nanosecond, 0, time.Nanosecond} {
				start, check := time.Now(), newCheck(x.g)
				// Time before dispatch is part of the decision budget.
				time.Sleep(100 * time.Millisecond)
				peer.client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
					time.Sleep(time.Until(start.Add(tc.limit + delta)))
					w := httptest.NewRecorder()
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.code)
					if tc.code == 200 {
						w.Write(pack(permission{Check: check, Decision: "allow", At: time.Now().UTC().Format(time.RFC3339Nano)}))
					}
					return w.Result(), nil
				})
				want := tc.early
				if delta >= 0 {
					want = unavailable
				}
				if got := peer.confirm(t.Context(), check, start); got != want {
					t.Fatalf("status %d at %v: got %v, want %v", tc.code, tc.limit+delta, got, want)
				}
			}
		}
	})
}

func TestAdmissionStatusParent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		peer := x.a.sponsors[x.g.Sponsor]
		for _, at := range []time.Duration{time.Second, 3 * time.Second, 3170 * time.Millisecond} {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			peer.client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
				time.Sleep(at)
				if at < 3*time.Second {
					cancel()
				}
				// A non-cooperative transport can still return a late reply.
				w := httptest.NewRecorder()
				w.WriteHeader(403)
				return w.Result(), nil
			})
			got := peer.confirm(ctx, newCheck(x.g), time.Now())
			cancel()
			if got != unavailable {
				t.Fatalf("canceled or expired request at %v reported a refusal", at)
			}
		}
	})
}

type blockedStatusBody struct {
	ctx          context.Context
	read, closed bool
}

func (b *blockedStatusBody) Read(p []byte) (int, error) {
	if !b.read {
		b.read = true
		return copy(p, "{"), nil
	}
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b *blockedStatusBody) Close() error {
	b.closed = true
	return nil
}

func TestAdmissionStatusBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		peer := x.a.sponsors[x.g.Sponsor]
		for _, headers := range []time.Duration{2 * time.Second, 3170 * time.Millisecond} {
			body := &blockedStatusBody{}
			peer.client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
				time.Sleep(headers)
				body.ctx = r.Context()
				w := httptest.NewRecorder()
				w.Header().Set("Content-Type", "application/json")
				resp := w.Result()
				resp.Body = body
				return resp, nil
			})
			start := time.Now()
			err := peer.confirm(t.Context(), newCheck(x.g), start)
			if err != unavailable || !body.closed || time.Since(start) != max(headers, 3*time.Second) || body.read != (headers < 3*time.Second) {
				t.Fatalf("headers at %v: body read=%t, elapsed=%v", headers, body.read, time.Since(start))
			}
		}
	})
}

func TestAdmissionStatusDelayedWithdrawal(t *testing.T) {
	for _, in := range []Input{f2Read(), {Action: "search", Space: "common", Query: "sample"}} {
		t.Run(in.Action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x := setupPair(t)
				f2Note(t, x.a.Service, "local-a", "", "sample")
				x.a.DB = observedReadStore{Store: x.a.DB, receiptKey: receiptPrefix + x.g.ID,
					afterCommit: func() { t.Error("read committed after withdrawal") }}
				client := x.a.sponsors[x.g.Sponsor].client
				upstream := client.Transport
				client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
					time.Sleep(1970 * time.Millisecond) // outbound delay plus connection acquisition
					resp, err := upstream.RoundTrip(r)
					if err != nil || resp.StatusCode != 403 {
						t.Fatal("expected B to refuse the withdrawn admission")
					}
					select {
					case <-time.After(1200 * time.Millisecond):
						return resp, nil
					case <-r.Context().Done():
						resp.Body.Close()
						return nil, r.Context().Err()
					}
				})
				f2Admin(t, x.b.DB, "", "federation", "withdraw", x.g.ID)
				// Model an old A's three-second HTTP cutoff, upgrade and
				// rollback against the same B and the same withdrawn right.
				for i, cutoff := range []time.Duration{3 * time.Second, 0, 3 * time.Second} {
					client.Timeout = cutoff
					want, duration := 403, 3170*time.Millisecond
					if cutoff != 0 {
						want, duration = 503, cutoff
					}
					start := time.Now()
					checkGateRefusal(t, queryF2(x.a.handler(), x.g, "visit", in), want)
					if time.Since(start) != duration || x.calls.Load() != int32(i+1) {
						t.Fatal("unexpected refusal time or number of consultations")
					}
				}
			})
		})
	}
}
