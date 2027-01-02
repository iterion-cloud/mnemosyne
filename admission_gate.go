package mnemosyne

import (
	"container/list"
	"context"
	"sync"
	"time"
)

const (
	// Keep the total at 224. A full queue fits in one more wave
	// when all active readers finish before the queue deadline.
	federatedReads   = 112
	federatedPending = 224 - federatedReads
	federatedStatus  = 64
	admissionWait    = 3500 * time.Millisecond

	// This queue consumes part of the caller's existing status deadline.
	// Allow a burst of 176 requests in total, shared by all callers.
	statusPending = 176 - federatedStatus
	statusWait    = 150 * time.Millisecond
)

// Each replica queues requests, not identities or decisions. A slot covers
// the handler, including its writes, but not a subsequent HTTP buffer flush.
// Each route has its own queue and wait limit.
type admissionGate struct {
	mu         sync.Mutex
	active     int
	waiting    list.List // *admissionWaiter, in arrival order
	maxActive  int
	maxWaiting int
	maxWait    time.Duration
	observe    func(context.Context, admissionExit, time.Duration) // optional, outside mu
}

func newReadGate() *admissionGate {
	return &admissionGate{maxActive: federatedReads, maxWaiting: federatedPending, maxWait: admissionWait}
}

func newStatusGate() *admissionGate {
	return &admissionGate{maxActive: federatedStatus, maxWaiting: statusPending, maxWait: statusWait}
}

type admissionWaiter struct {
	ready    chan struct{}
	granted  bool // protected by admissionGate.mu
	deadline time.Time
	canceled <-chan struct{}
}

type admissionExit uint8

const (
	admittedAfterWait admissionExit = iota
	admissionFull
	admissionExpired
	admissionCanceled
	admittedImmediately
)

func (g *admissionGate) acquire(ctx context.Context) bool {
	if ctx.Err() != nil {
		if g.observe != nil {
			g.observe(ctx, admissionCanceled, 0)
		}
		return false
	}
	g.mu.Lock()
	if g.active < g.maxActive {
		g.active++
		g.mu.Unlock()
		if g.observe != nil {
			g.observe(ctx, admittedImmediately, 0)
		}
		return true
	}
	if g.waiting.Len() >= g.maxWaiting {
		g.mu.Unlock()
		if g.observe != nil {
			g.observe(ctx, admissionFull, 0)
		}
		return false
	}
	start := time.Now()
	w := &admissionWaiter{ready: make(chan struct{}), deadline: start.Add(g.maxWait), canceled: ctx.Done()}
	entry := g.waiting.PushBack(w)
	g.mu.Unlock()

	timer := time.NewTimer(time.Until(w.deadline))
	defer timer.Stop()
	select {
	case <-w.ready:
	case <-w.canceled:
	case <-timer.C:
	}
	exit := g.finish(entry)
	if g.observe != nil {
		g.observe(ctx, exit, time.Since(start))
	}
	return exit == admittedAfterWait
}

// A release may race a timeout or cancellation. Resolve ownership under
// the same lock as the handoff, regardless of which select case fired.
func (g *admissionGate) finish(entry *list.Element) admissionExit {
	g.mu.Lock()
	defer g.mu.Unlock()
	w := entry.Value.(*admissionWaiter)
	exit := w.state()
	if !w.granted {
		g.waiting.Remove(entry)
		if exit == admittedAfterWait {
			// A timer is never a grant, even if the clock is imprecise.
			return admissionExpired
		}
	} else if exit != admittedAfterWait {
		g.pass()
	}
	return exit
}

func (w *admissionWaiter) state() admissionExit {
	select {
	case <-w.canceled:
		return admissionCanceled
	default:
	}
	if !time.Now().Before(w.deadline) {
		return admissionExpired
	}
	return admittedAfterWait
}

func (g *admissionGate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pass()
}

// Called with mu held. Never expose a free slot to a newcomer while
// another request is waiting. A canceled waiter can still be asleep.
func (g *admissionGate) pass() {
	for g.waiting.Len() != 0 {
		w := g.waiting.Remove(g.waiting.Front()).(*admissionWaiter)
		if w.state() == admittedAfterWait {
			w.granted = true
			close(w.ready)
			return
		}
	}
	g.active--
}
