//go:build federation && linux && go1.26

package mnemosyne

import (
	"net/http"
	"net/http/httptrace"
	"sync"
	"testing"
)

// One pool per origin's status transport. PutIdleConn(nil) can hand a
// connection directly to another request. It cannot measure pool occupancy.
const observeServicePool = -1

type proxyPool struct {
	idle                          int
	service                       bool
	mu                            sync.Mutex
	fresh, reused, kept, rejected int
}

func newProxyPool(t *testing.T, idle int) *proxyPool {
	t.Helper()
	switch idle {
	case 0:
		return nil
	case observeServicePool:
		return &proxyPool{idle: 112, service: true}
	case 2, 64:
		return &proxyPool{idle: idle}
	default:
		t.Fatal("expected a status idle limit of 2 or 64")
		return nil
	}
}

func (p *proxyPool) configure(t *testing.T, tr *http.Transport) {
	t.Helper()
	if p == nil {
		return
	}
	if tr.DisableKeepAlives || (tr.MaxIdleConns > 0 && tr.MaxIdleConns < p.idle) {
		t.Fatal("status transport cannot exercise the selected idle limit")
	}
	if p.service {
		if tr.MaxIdleConnsPerHost != p.idle {
			t.Fatal("unexpected service status connection limit")
		}
		return
	}
	tr.MaxIdleConnsPerHost = p.idle
}

func (p *proxyPool) count(r *http.Request) *http.Request {
	if p == nil {
		return r
	}
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			p.mu.Lock()
			defer p.mu.Unlock()
			if info.Reused {
				p.reused++
			} else {
				p.fresh++
			}
		},
		PutIdleConn: func(err error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			if err == nil {
				p.kept++
			} else {
				p.rejected++
			}
		},
	}
	return r.WithContext(httptrace.WithClientTrace(r.Context(), trace))
}

func (p *proxyPool) report(t *testing.T, phase string, origin int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	fresh, reused, kept, rejected := p.fresh, p.reused, p.kept, p.rejected
	p.mu.Unlock()
	t.Logf("F2_LB_POOL phase=%s origin=%d idle_limit=%d fresh=%d reused=%d kept=%d rejected=%d",
		phase, origin, p.idle, fresh, reused, kept, rejected)
}

func TestProxyPool(t *testing.T) {
	client, ok := statusClient("")
	if !ok {
		t.Fatal("status transport unavailable")
	}
	newProxyPool(t, observeServicePool).configure(t, client.Transport.(*http.Transport))
	var got, put int
	parent := &httptrace.ClientTrace{
		GotConn:     func(httptrace.GotConnInfo) { got++ },
		PutIdleConn: func(error) { put++ },
	}
	ctx := httptrace.WithClientTrace(t.Context(), parent)
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.test/", nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{MaxIdleConnsPerHost: 7, MaxIdleConns: 128}
	off := newProxyPool(t, 0)
	off.configure(t, tr)
	if off != nil || off.count(r) != r || tr.MaxIdleConnsPerHost != 7 {
		t.Fatal("disabled instrumentation changed the request or transport")
	}
	for _, limit := range []int{2, 64} {
		p := newProxyPool(t, limit)
		p.configure(t, tr)
		if tr.MaxIdleConnsPerHost != limit || tr.MaxIdleConns != 128 {
			t.Fatal("wrong status transport limits")
		}
		trace := httptrace.ContextClientTrace(p.count(r).Context())
		trace.GotConn(httptrace.GotConnInfo{})
		trace.GotConn(httptrace.GotConnInfo{Reused: true})
		trace.PutIdleConn(nil)
		trace.PutIdleConn(http.ErrServerClosed)
		if p.fresh != 1 || p.reused != 1 || p.kept != 1 || p.rejected != 1 {
			t.Fatal("incorrect connection counts")
		}
	}
	if got != 4 || put != 4 || httptrace.ContextClientTrace(r.Context()) != parent {
		t.Fatal("request trace was lost or changed")
	}
}
