//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Only in the isolated HAProxy experiment. Never use an agreement, actor,
// credential or note to correlate two requests. Each retry has its own ID.
const attemptHeader = "X-Pilot-Attempt"

type proxyAudit struct {
	next       atomic.Uint64
	active     sync.Map // decimal sequence within this run -> *proxyAttempt
	pressureMu sync.Mutex
	pressure   map[int]*sponsorPressure
}

// Count handlers entering B during the failure window, including immediate
// rejections. Their peak includes the time outside B's admission gate.
type sponsorPressure struct {
	calls, running, peak, busy int
	pending                    sync.WaitGroup
}

func (d *proxyAudit) beginPressure() {
	d.pressureMu.Lock()
	defer d.pressureMu.Unlock()
	d.pressure = make(map[int]*sponsorPressure)
}

func (d *proxyAudit) enterStatus(i int) *sponsorPressure {
	d.pressureMu.Lock()
	defer d.pressureMu.Unlock()
	if d.pressure == nil {
		return nil
	}
	p := d.pressure[i]
	if p == nil {
		p = &sponsorPressure{}
		d.pressure[i] = p
	}
	p.pending.Add(1)
	p.calls++
	p.running++
	p.peak = max(p.peak, p.running)
	return p
}

type statusWriter struct {
	http.ResponseWriter
	busy bool
}

func (w *statusWriter) WriteHeader(code int) {
	if code == http.StatusTooManyRequests {
		w.busy = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (d *proxyAudit) leaveStatus(p *sponsorPressure, w *statusWriter) {
	d.pressureMu.Lock()
	p.running--
	if w.busy {
		p.busy++
	}
	d.pressureMu.Unlock()
	p.pending.Done()
}

func (d *proxyAudit) endPressure(t *testing.T, liveB int) {
	d.pressureMu.Lock()
	window := d.pressure
	d.pressure = nil
	d.pressureMu.Unlock()
	// No further Add can reach this window. Include responses still in flight
	// at the cutoff without extending the client's throughput interval.
	t.Cleanup(func() {
		for i := range liveB {
			p := window[i]
			if p == nil {
				p = &sponsorPressure{}
			}
			p.pending.Wait()
			t.Logf("F2_LB_PRESSURE sponsor=%d calls=%d peak=%d busy=%d", i, p.calls, p.peak, p.busy)
			if p.busy != 0 {
				t.Errorf("B%d returned %d status 429 responses", i, p.busy)
			}
		}
	})
}

type attemptKey struct{}

func tracedAttempt(ctx context.Context) *proxyAttempt {
	a, _ := ctx.Value(attemptKey{}).(*proxyAttempt)
	return a
}

type proxyAttempt struct {
	id                                                                     string
	mu                                                                     sync.Mutex
	origin, sponsor, bCode                                                 int
	queue, conn                                                            string
	entry, gateEnd, status, outEnd, got, received, reply, statusEnd, write time.Time
	wait                                                                   time.Duration
	timeout                                                                bool
}

func (d *proxyAudit) lookup(r *http.Request) *proxyAttempt {
	id := r.Header.Get(attemptHeader)
	if id == "" {
		return nil
	}
	v, _ := d.active.Load(id)
	a, _ := v.(*proxyAttempt)
	return a
}

func (d *proxyAudit) origin(i int, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := d.lookup(r)
		if a == nil {
			h.ServeHTTP(w, r)
			return
		}
		a.mu.Lock()
		a.origin, a.entry = i, time.Now()
		a.mu.Unlock()
		sw := &firstWrite{ResponseWriter: w}
		h.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), attemptKey{}, a)))
		a.mu.Lock()
		a.write = sw.at
		a.mu.Unlock()
	})
}

func (d *proxyAudit) sponsor(i int, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == statusPath {
			if p := d.enterStatus(i); p != nil {
				out := &statusWriter{ResponseWriter: w}
				defer d.leaveStatus(p, out)
				w = out
			}
		}
		if a := d.lookup(r); a != nil {
			a.mu.Lock()
			a.sponsor, a.received = i, time.Now()
			a.mu.Unlock()
		}
		h.ServeHTTP(w, r)
	})
}

func (a *proxyAttempt) gate(why admissionExit, elapsed time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.gateEnd, a.wait = time.Now(), elapsed
	a.queue = [...]string{
		admittedImmediately: "immediate", admittedAfterWait: "granted",
		admissionFull: "full", admissionExpired: "expired", admissionCanceled: "canceled",
	}[why]
}

func (a *proxyAttempt) mark(dst *time.Time) {
	a.mu.Lock()
	*dst = time.Now()
	a.mu.Unlock()
}

func (a *proxyAttempt) traceStatus(r *http.Request) *http.Request {
	a.mark(&a.status)
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.got, a.conn = time.Now(), "fresh"
		if info.Reused {
			a.conn = "reused"
		}
	}}
	q := r.Clone(httptrace.WithClientTrace(r.Context(), trace))
	q.Header.Set(attemptHeader, a.id)
	return q
}

func (a *proxyAttempt) headers(code int) {
	a.mu.Lock()
	a.reply, a.bCode = time.Now(), code
	a.mu.Unlock()
}

func (a *proxyAttempt) statusDone(ctx context.Context) {
	a.mu.Lock()
	a.statusEnd, a.timeout = time.Now(), ctx.Err() == context.DeadlineExceeded
	a.mu.Unlock()
}

// All timestamps are relative to the same withdrawal acknowledgment.
// -1 means unavailable at client completion, including an interrupted request.
func (s *timingPair) probeWithdrawal(t *testing.T, ctx context.Context, p *crashRead, wave time.Duration, attempt int, start time.Time) timingResult {
	d := s.audit
	if d == nil {
		return p.reader.request(ctx, s)
	}
	a := &proxyAttempt{id: strconv.FormatUint(d.next.Add(1), 10), origin: -1, sponsor: -1, conn: "none", queue: "none", wait: -time.Millisecond}
	d.active.Store(a.id, a)
	defer d.active.Delete(a.id)
	r := p.reader.request(context.WithValue(ctx, attemptKey{}, a), s)
	ms := func(at time.Time) float64 {
		if at.IsZero() {
			return -1
		}
		return crashMS(at.Sub(p.ack))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.code != 0 && (a.entry.Before(start) || a.gateEnd.Before(a.entry) || a.write.Before(a.gateEnd) || r.end.Before(a.write)) {
		t.Error("missing or inconsistent attempt trace")
	}
	t.Logf("F2_LB_ATTEMPT id=%s side=%s hold_ms=%d wave_ms=%d attempt=%d http=%d start_ms=%.3f end_ms=%.3f origin=%d entry_ms=%.3f queue=%s wait_ms=%.3f gate_ms=%.3f status_ms=%.3f sent_ms=%.3f conn=%s got_ms=%.3f sponsor=%d received_ms=%.3f b_http=%d headers_ms=%.3f status_end_ms=%.3f timeout=%t write_ms=%.3f",
		a.id, p.side, p.hold.Milliseconds(), wave.Milliseconds(), attempt, r.code, ms(start), ms(r.end),
		a.origin, ms(a.entry), a.queue, crashMS(a.wait), ms(a.gateEnd), ms(a.status), ms(a.outEnd),
		a.conn, ms(a.got), a.sponsor, ms(a.received), a.bCode, ms(a.reply), ms(a.statusEnd), a.timeout, ms(a.write))
	return r
}
