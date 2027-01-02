//go:build federation && unix

package mnemosyne

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func holdHTTPGate(t *testing.T, g *admissionGate, slots int) {
	t.Helper()
	for range slots {
		if !g.acquire(t.Context()) {
			t.Fatal("cannot fill admission gate")
		}
		t.Cleanup(g.release)
	}
}

func waitHTTPGate(t *testing.T, g *admissionGate, active, waiting int) {
	t.Helper()
	until := time.Now().Add(time.Second)
	for {
		g.mu.Lock()
		n, q := g.active, g.waiting.Len()
		g.mu.Unlock()
		if n == active && q == waiting {
			return
		}
		if time.Now().After(until) {
			t.Fatalf("active=%d waiting=%d, want %d and %d", n, q, active, waiting)
		}
		time.Sleep(time.Millisecond)
	}
}

func gateHTTPClient(t *testing.T, srv *httptest.Server, path, body string) *net.TCPConn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", srv.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal("failed to connect to local test server")
	}
	t.Cleanup(func() { conn.Close() })
	c := conn.(*net.TCPConn)
	if c.SetReadBuffer(4096) != nil || c.SetDeadline(time.Now().Add(5*time.Second)) != nil {
		t.Fatal("failed to configure test connection")
	}
	if _, err := fmt.Fprintf(c, "POST %s HTTP/1.1\r\nHost: localhost\r\nContent-Length: %d\r\n\r\n%s", path, len(body), body); err != nil {
		t.Fatal("failed to send HTTP request")
	}
	return c
}

type unreadGateBody struct {
	io.ReadCloser
	t *testing.T
}

func (b unreadGateBody) Read(p []byte) (int, error) {
	b.t.Error("queued request read its body")
	return b.ReadCloser.Read(p)
}

func TestAdmissionHTTP1AbandonedBody(t *testing.T) {
	t.Run("read", func(t *testing.T) { testAbandonedGate(t, newReadGate(), 112, 3500*time.Millisecond) })
	t.Run("status", func(t *testing.T) { testAbandonedGate(t, newStatusGate(), 64, 150*time.Millisecond) })
}

func testAbandonedGate(t *testing.T, g *admissionGate, active int, limit time.Duration) {
	x := setupPair(t)
	holdHTTPGate(t, g, active)
	h := x.a.limit(func(http.ResponseWriter, *http.Request, localBudget) error {
		t.Error("abandoned request reached application work")
		return nil
	}, g)
	started := make(chan context.Context, 1)
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = unreadGateBody{r.Body, t}
		started <- r.Context()
		h.ServeHTTP(w, r)
		close(done)
	}))
	t.Cleanup(srv.Close)
	const margin = 500 * time.Millisecond
	timeout := time.After(limit + margin)
	c := gateHTTPClient(t, srv, "/abandon", "{}")
	waitHTTPGate(t, g, active, 1)
	ctx := <-started
	if err := c.Close(); err != nil {
		t.Fatal("cannot close queued client")
	}

	// With a pending body net/http may not see the FIN until the handler
	// returns. Enforce both the queue bound and prompt exit on a real signal.
	select {
	case <-done:
	case <-ctx.Done():
		select {
		case <-done:
		case <-time.After(margin):
			t.Fatal("queued request ignored cancellation")
		case <-timeout:
			t.Fatal("queued request exceeded wait limit")
		}
	case <-timeout:
		t.Fatal("abandoned request exceeded wait limit")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active != active || g.waiting.Len() != 0 {
		t.Fatal("abandoned request left the gate occupied")
	}
}

func TestAdmissionHTTP1SlowWrite(t *testing.T) {
	x := setupPair(t)
	g := newReadGate()
	holdHTTPGate(t, g, 111)
	var progress atomic.Uint64
	h := x.a.limit(func(w http.ResponseWriter, r *http.Request, _ localBudget) error {
		if r.URL.Path == "/next" {
			w.WriteHeader(204)
			return nil
		}
		// Reuse a single chunk until TCP applies backpressure, whatever the
		// host's send buffer size. An odd counter marks a Write in progress.
		chunk := make([]byte, 32<<10)
		for {
			progress.Add(1)
			_, err := w.Write(chunk)
			progress.Add(1)
			if err != nil {
				return nil
			}
		}
	}, g)
	srv := httptest.NewUnstartedServer(h)
	srv.Config.WriteTimeout = 5 * time.Second
	srv.Start()
	t.Cleanup(srv.Close)
	slow := gateHTTPClient(t, srv, "/slow", "")
	if line, err := bufio.NewReader(slow).ReadString('\n'); err != nil || line != "HTTP/1.1 200 OK\r\n" {
		t.Fatal("slow response did not start")
	}
	next := gateHTTPClient(t, srv, "/next", "")
	waitHTTPGate(t, g, 112, 1)
	until := time.Now().Add(time.Second)
	for {
		n := progress.Load()
		time.Sleep(50 * time.Millisecond)
		if n%2 == 1 && progress.Load() == n {
			break
		}
		if time.Now().After(until) {
			t.Fatal("no blocked HTTP write observed")
		}
	}
	waitHTTPGate(t, g, 112, 1)
	if slow.Close() != nil || next.SetReadDeadline(time.Now().Add(time.Second)) != nil {
		t.Fatal("cannot close slow client or bound the next response")
	}
	if line, err := bufio.NewReader(next).ReadString('\n'); err != nil || line != "HTTP/1.1 204 No Content\r\n" {
		t.Fatal("next request did not receive the slow writer's slot")
	}
	waitHTTPGate(t, g, 111, 0)
}
