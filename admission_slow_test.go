//go:build unix

package mnemosyne

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Stop at the first response byte, independently of socket buffer sizes.
type slowF2Writer struct {
	http.ResponseWriter
	blocked chan<- struct{}
	resume  <-chan struct{}
}

func (w *slowF2Writer) Write(p []byte) (int, error) {
	if w.blocked != nil {
		w.blocked <- struct{}{}
		w.blocked = nil
		<-w.resume
	}
	return w.ResponseWriter.Write(p)
}

func checkF2Read(t *testing.T, w *httptest.ResponseRecorder, revision string) {
	t.Helper()
	var out Result
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil ||
		out.Current == nil || out.Current.ID != revision || out.Current.Text != "sample" {
		t.Errorf("expected current revision, status=%d", w.Code)
	}
}

func TestAdmissionSlowReaders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		revision := f2Note(t, x.a.Service, "local-a", "", "sample")
		h := x.a.handler()
		const readers = 16
		blocked := make(chan struct{}, readers)
		resume := make(chan struct{})
		slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.ServeHTTP(&slowF2Writer{w, blocked, resume}, r)
		})
		var wg sync.WaitGroup
		defer wg.Wait()
		defer close(resume)
		for range readers {
			wg.Go(func() {
				checkF2Read(t, queryF2(slow, x.g, "visit", f2Read()), revision)
			})
		}
		synctest.Wait()
		if got := len(blocked); got != readers {
			t.Fatalf("blocked responses=%d want %d", got, readers)
		}
		// All writes must still be blocked when the next read finishes.
		checkF2Read(t, queryF2(h, x.g, "visit", f2Read()), revision)
		if got := x.calls.Load(); got != readers+1 {
			t.Errorf("sponsor calls=%d want %d", got, readers+1)
		}
	})
}

func TestAdmissionBusySponsor(t *testing.T) {
	x := setupPair(t)
	revision := f2Note(t, x.a.Service, "local-a", "", "sample")
	client := x.a.sponsors[x.g.Sponsor].client
	transport := client.Transport
	var attempts atomic.Int32
	client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
		if attempts.Add(1) == 1 {
			// An older sponsor at its in-flight limit rejects the status call.
			w := httptest.NewRecorder()
			w.WriteHeader(http.StatusTooManyRequests)
			return w.Result(), nil
		}
		return transport.RoundTrip(r)
	})
	h := x.a.handler()
	w := queryF2(h, x.g, "visit", f2Read())
	if w.Code != 503 || w.Body.Len() != 0 || attempts.Load() != 1 {
		t.Fatalf("busy sponsor: status=%d bytes=%d attempts=%d", w.Code, w.Body.Len(), attempts.Load())
	}
	checkF2Read(t, queryF2(h, x.g, "visit", f2Read()), revision)
	if got := attempts.Load(); got != 2 || x.calls.Load() != 1 {
		t.Errorf("sponsor attempts=%d completed calls=%d", got, x.calls.Load())
	}
}

// A silent B can occupy every active slot longer than the FIFO wait.
// Check the two deadlines independently, then reuse the same handler.
func TestAdmissionSilentSponsor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		revision := f2Note(t, x.a.Service, "local-a", "", "sample")
		var attempts, commits atomic.Int32
		x.a.DB = observedReadStore{Store: x.a.DB, receiptKey: receiptPrefix + x.g.ID,
			afterCommit: func() { commits.Add(1) }}
		client := x.a.sponsors[x.g.Sponsor].client
		upstream := client.Transport
		client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
			if attempts.Add(1) > 112 {
				return upstream.RoundTrip(r)
			}
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		gate := newReadGate()
		h := x.a.handlerWithGate(gate)
		read := func() *httptest.ResponseRecorder { return queryF2(h, x.g, "visit", f2Read()) }
		start := time.Now()
		wave := func(n int) <-chan *httptest.ResponseRecorder {
			done := make(chan *httptest.ResponseRecorder, n)
			for range n {
				go func() { done <- read() }()
			}
			synctest.Wait()
			return done
		}
		active := wave(112)
		checkRouteGate(t, gate, 112, 0)
		const pending = 112
		queued := wave(pending)
		checkRouteGate(t, gate, 112, pending)
		checkGateRefusal(t, read(), 429)
		if time.Since(start) != 0 || attempts.Load() != 112 {
			t.Fatal("overflow waited or queued readers contacted B")
		}
		for range pending {
			checkGateRefusal(t, <-queued, 429)
			if time.Since(start) != 3500*time.Millisecond {
				t.Fatal("unexpected queue deadline")
			}
		}
		checkRouteGate(t, gate, 112, 0)
		// The first waiters have expired, but the original requests still
		// occupy all active slots. A later arrival can survive the outage.
		late := wave(1)
		checkRouteGate(t, gate, 112, 1)
		for range 112 {
			checkGateRefusal(t, <-active, 503)
			if time.Since(start) != 4*time.Second {
				t.Fatal("unexpected silent sponsor deadline")
			}
		}
		checkF2Read(t, <-late, revision)
		checkRouteGate(t, gate, 0, 0)
		if attempts.Load() != 113 || commits.Load() != 1 || x.calls.Load() != 1 {
			t.Fatal("unexpected retry or read receipt during outage")
		}

		client.Transport = upstream
		checkF2Read(t, read(), revision)
		f2Admin(t, x.b.DB, "", "federation", "withdraw", x.g.ID)
		checkGateRefusal(t, read(), 403)
		checkRouteGate(t, gate, 0, 0)
		if x.calls.Load() != 3 || commits.Load() != 2 {
			t.Fatal("unexpected sponsor calls or read receipts after recovery")
		}
	})
}
