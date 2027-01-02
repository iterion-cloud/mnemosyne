//go:build federation && unix

package mnemosyne

import (
	"context"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Hold two full waves of real Transport dials past the callers' cancellation.
// A later request, with its own deadline, can use a detached connection.
// Exercise the same mechanism on Go 1.25 via the supported hybrid profile.
func TestStatusDetachedDials(t *testing.T) {
	client, ok := statusClient("x25519")
	if !ok {
		t.Fatal("missing status transport")
	}
	var posts atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	defer client.CloseIdleConnections()
	tr := client.Transport.(*http.Transport)
	if tr.MaxConnsPerHost != 2*federatedReads || tr.MaxIdleConnsPerHost != federatedReads || tr.TLSHandshakeTimeout != statusDialTimeout || tr.DialContext == nil {
		t.Fatal("unexpected dial or idle limit")
	}
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	tr.TLSClientConfig.RootCAs = roots
	dial := tr.DialContext
	ctx, stop := context.WithTimeout(t.Context(), 8*time.Second)
	defer stop()
	arrived, release := make(chan struct{}, 2*federatedReads+1), make(chan struct{}, 1)
	var dials atomic.Int32
	tr.DialContext = func(c context.Context, n, a string) (net.Conn, error) {
		dials.Add(1)
		arrived <- struct{}{}
		select {
		case <-release:
			return dial(c, n, a)
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-c.Done():
			return nil, c.Err()
		}
	}
	peer := sponsorPeer{host: strings.TrimPrefix(server.URL, "https://"), client: client, recovery: new(statusRecovery)}
	blockWave := func() {
		wave, cancel := context.WithCancel(ctx)
		defer cancel()
		var wg sync.WaitGroup
		for range federatedReads {
			wg.Go(func() {
				if err := peer.confirm(wave, newCheck(agreement{}), time.Now()); err != unavailable {
					t.Error("canceled caller got a decision")
				}
			})
		}
		for range federatedReads {
			select {
			case <-arrived:
			case <-ctx.Done():
				t.Fatal("incomplete wave")
			}
		}
		cancel()
		wg.Wait()
		if peer.recovery.active() {
			t.Fatal("parent cancellation started recovery")
		}
	}
	blockWave()
	// Canceled dials must leave room for a second wave.
	blockWave()
	// No socket free. This request must not start another dial.
	peer.recovery.enter()
	if peer.confirm(ctx, newCheck(agreement{}), time.Now()) != unavailable || dials.Load() != 2*federatedReads || posts.Load() != 0 {
		t.Fatal("unbounded acquisition or premature POST")
	}
	release <- struct{}{}
	if err := peer.confirm(ctx, newCheck(agreement{}), time.Now()); err != admissionDenied || dials.Load() != 2*federatedReads || posts.Load() != 1 {
		t.Fatal("late connection did not serve a single new decision")
	}
}

// Refuse one transport write before any byte reaches the reused socket.
// Go can choose another connection for the same POST in this case.
type failNextWrite struct {
	net.Conn
	fail atomic.Bool
}

func (c *failNextWrite) Write(b []byte) (int, error) {
	if c.fail.Swap(false) {
		return 0, io.ErrClosedPipe
	}
	return c.Conn.Write(b)
}

func TestStatusUnsentOnReuse(t *testing.T) {
	var received, opened atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	var first atomic.Pointer[failNextWrite]
	tr := &http.Transport{DialContext: func(ctx context.Context, n, a string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, n, a)
		if err != nil {
			return nil, err
		}
		x := &failNextWrite{Conn: c}
		if opened.Add(1) == 1 {
			first.Store(x)
		}
		return x, nil
	}}
	defer tr.CloseIdleConnections()
	peer := sponsorPeer{host: strings.TrimPrefix(server.URL, "http://"), recovery: new(statusRecovery)}
	peer.client = &http.Client{Transport: peerRoundTrip(func(r *http.Request) (*http.Response, error) {
		local := r.Clone(r.Context())
		local.URL.Scheme = "http"
		return tr.RoundTrip(local)
	})}
	for i := int32(1); i <= 2; i++ {
		if i == 2 {
			first.Load().fail.Store(true)
		}
		if err := peer.confirm(t.Context(), newCheck(agreement{}), time.Now()); err != admissionDenied || opened.Load() != i || received.Load() != i {
			t.Fatalf("request %d: opens=%d posts=%d result=%v", i, opened.Load(), received.Load(), err)
		}
	}
	if first.Load().fail.Load() {
		t.Fatal("first connection was never reused")
	}
}
