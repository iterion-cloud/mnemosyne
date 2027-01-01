//go:build federation && linux && go1.26

package mnemosyne

import (
	"fmt"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// Each A has its own outbound pool and rotates over all the B endpoints.
// The decision, transport timeout and actual HTTP exchange remain unchanged.
// The test steers barrier probes to B[i] and their fresh requests to B[i+1].
type replicaRoutes struct {
	nodes    []*timingPair
	index    int
	next     atomic.Uint64
	answers  []atomic.Int64
	restored atomic.Bool
	denials  atomic.Int64
	outage   *outageRoute
}

func (d *replicaRoutes) send(r *http.Request, tr http.RoundTripper, probe bool, id string) (*http.Response, error) {
	dst := d.index
	restored := d.restored.Load()
	// Only the six initial barriers may force their dependency on the
	// targeted B. Every other proxied connection has one static destination.
	if o := d.outage; !restored && o != nil && o.proxy != "" && (!o.pin[id] || o.unpin.Load()) {
		q := r.Clone(r.Context())
		q.URL.Host, q.Host = o.proxy, o.proxy
		return tr.RoundTrip(q)
	}
	var moved bool
	if d.outage != nil {
		dst, moved = d.outage.choose(id, d.next.Add(1)-1, restored)
	} else if !probe && !restored {
		dst = int((d.next.Add(1) - 1) % uint64(len(d.nodes)))
	}
	q := r.Clone(r.Context())
	q.URL.Host = d.nodes[dst].sponsorHost
	q.Host = q.URL.Host
	resp, err := tr.RoundTrip(q)
	if err == nil && resp.StatusCode == 200 {
		d.answers[dst].Add(1)
		if moved {
			d.outage.after[dst].Add(1)
		}
	}
	if err == nil && restored && resp.StatusCode == 403 {
		d.denials.Add(1)
	}
	return resp, err
}

func TestF2ReplicaWithdraw(t *testing.T) {
	if os.Getenv("TEST_F2_REPLICAS") != "yes" {
		t.Skip("requires two isolated databases and disposable loopback NetEm")
	}
	a, b := timingStores(t)
	for _, count := range []int{2, 4} {
		for _, delay := range []int{400, 2400} {
			for _, loss := range []int{1, 5} {
				t.Run(fmt.Sprintf("R%d/RTT%d/Loss%d", count, delay, loss), func(t *testing.T) {
					nodes := newTimingGroup(t, a, b, time.Duration(delay)*time.Millisecond, count)
					t.Logf("F2_FLEET replicas=%d rtt_ms=%d loss_pct=%d", count, delay, loss)
					withdrawUnderLoss(t, nodes, loss)
				})
			}
		}
	}
}

// Include warm-up and drain. Count actual 200 status replies separately
// from successful end-to-end note reads in the measurement window.
func checkReplicaPaths(t *testing.T, nodes []*timingPair) {
	for i, s := range nodes {
		for j := range nodes {
			n := s.route.answers[j].Swap(0)
			t.Logf("F2_PATH origin=%d sponsor=%d allows=%d", i, j, n)
			if n == 0 {
				t.Errorf("no successful status on path %d -> %d", i, j)
			}
		}
	}
}

func TestF2ReplicaCapacity(t *testing.T) {
	if os.Getenv("TEST_F2_REPLICAS") != "yes" {
		t.Skip("requires two isolated databases and disposable loopback NetEm")
	}
	a, b := timingStores(t)
	readers := make([]timingReader, 4*80)
	for i := range readers {
		readers[i] = newTimingReader(t, a, b)
	}
	for _, count := range []int{2, 4} {
		for _, profile := range []struct {
			delay, loss int
			workers     []int
		}{
			{0, 0, []int{12, 24, 56, 64}},
			{400, 0, []int{64}},
			{400, 1, []int{64}},
			{400, 5, []int{56, 64, 80}},
			{2400, 0, []int{64}},
			{2400, 1, []int{64}},
			{2400, 5, []int{64}},
		} {
			t.Run(fmt.Sprintf("R%d/RTT%d/Loss%d", count, profile.delay, profile.loss), func(t *testing.T) {
				rtt := time.Duration(profile.delay) * time.Millisecond
				nodes := newTimingGroup(t, a, b, rtt, count)
				t.Logf("F2_FLEET replicas=%d rtt_ms=%d loss_pct=%d", count, profile.delay, profile.loss)
				finish := func() {}
				if profile.loss != 0 {
					finish = packetLossFleet(t, nodes, profile.loss)
				}
				for _, n := range profile.workers {
					t.Run(fmt.Sprintf("N%d", n), func(t *testing.T) {
						window := max(10*time.Second, 10*rtt)
						if profile.loss == 5 && n == 64 {
							window = max(24*time.Second, 15*rtt)
						}
						warm := time.Second + 2*rtt
						if profile.loss != 0 {
							warm = rtt + 3500*time.Millisecond
						}
						measureF2Fleet(t, nodes, readers[:n*count], window, warm)
						checkReplicaPaths(t, nodes)
					})
				}
				finish()
			})
		}
	}
}
