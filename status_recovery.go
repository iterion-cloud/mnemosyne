package mnemosyne

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"sync"
	"sync/atomic"
	"time"
)

const (
	statusDialTimeout    = 6 * time.Second // each of TCP and TLS
	statusRecoveryWindow = 15 * time.Second
	statusSlowConnect    = 500 * time.Millisecond
	statusRecoveryWait   = 400 * time.Millisecond
)

// One per configured sponsor and replica. This only influences how long to
// wait for a connection, never whether a request can access a note.
type statusRecovery struct {
	mu    sync.Mutex
	until time.Time
}

func (r *statusRecovery) active() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Now().Before(r.until)
}

func (r *statusRecovery) enter() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.until = time.Now().Add(statusRecoveryWindow)
}

// In a cold pool a connection can become available too late for one
// request after another. During recovery, stop waiting early. Go's HTTP
// transport can finish a dial and hand the connection to a later request
// with its own full decision budget. Never retry this POST ourselves.
func (p sponsorPeer) statusResponse(parent context.Context, req *http.Request, start time.Time, cancel context.CancelFunc) (*http.Response, error) {
	if p.recovery == nil {
		return p.client.Do(req)
	}
	var dialing, acquired, slow atomic.Bool
	var timer *time.Timer
	if p.recovery.active() {
		wait := time.Until(start.Add(statusRecoveryWait))
		if wait <= 0 {
			return nil, context.DeadlineExceeded
		}
		timer = time.AfterFunc(wait, func() {
			if !acquired.Load() {
				cancel()
			}
		})
		defer timer.Stop()
	}
	trace := &httptrace.ClientTrace{
		ConnectStart: func(_, _ string) { dialing.Store(true) },
		GotConn: func(info httptrace.GotConnInfo) {
			acquired.Store(true)
			if timer != nil {
				timer.Stop()
			}
			slow.Store(!info.Reused && time.Since(start) >= statusSlowConnect)
		},
	}
	resp, err := p.client.Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	if parent.Err() == nil && time.Since(start) >= statusAllowTimeout {
		stalledDial := err != nil && !acquired.Load() && dialing.Load()
		lateReply := slow.Load() && (err != nil || resp.StatusCode == http.StatusOK)
		if stalledDial || lateReply {
			p.recovery.enter()
		}
	}
	return resp, err
}
