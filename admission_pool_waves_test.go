//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStatusPoolWaves(t *testing.T) {
	const size = 112
	client, ok := statusClient("")
	if !ok {
		t.Fatal("status transport unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	// No response until the entire wave has a connection. With HTTP/1
	// this forces distinct sockets even on a very fast loopback network.
	var arrivals atomic.Int32
	gates := [...]chan struct{}{make(chan struct{}), make(chan struct{})}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(arrivals.Add(1)) - 1
		if i >= len(gates)*size || r.ProtoMajor != 1 || r.TLS.Version != tls.VersionTLS13 || r.TLS.CurveID != tls.SecP384r1MLKEM1024 {
			t.Error("unexpected request or negotiated transport")
			cancel()
			return
		}
		gate := gates[i/size]
		if i%size == size-1 {
			close(gate)
		}
		select {
		case <-gate:
			w.WriteHeader(http.StatusForbidden)
		case <-ctx.Done():
		}
	}))
	t.Cleanup(srv.Close)
	defer client.CloseIdleConnections()
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	client.Transport.(*http.Transport).TLSClientConfig.RootCAs = roots

	for wave, wantReused := range []int32{0, size} {
		if wave > 0 {
			// A direct handoff to a waiting request would bypass the idle pool.
			time.Sleep(100 * time.Millisecond)
		}
		var fresh, reused atomic.Int32
		trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
			if info.Reused {
				reused.Add(1)
			} else {
				fresh.Add(1)
			}
		}}
		req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost, srv.URL+statusPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range size {
			wg.Go(func() {
				resp, err := client.Do(req.Clone(req.Context()))
				if err != nil {
					cancel()
					return
				}
				if resp.Body.Close() != nil || resp.StatusCode != http.StatusForbidden || resp.ContentLength != 0 {
					t.Error("expected empty 403")
				}
			})
		}
		wg.Wait()
		if ctx.Err() != nil || fresh.Load() != size-wantReused || reused.Load() != wantReused {
			t.Fatalf("wave %d: fresh=%d reused=%d err=%v", wave+1, fresh.Load(), reused.Load(), ctx.Err())
		}
	}
}
