//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"crypto/rand"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// Hold both kinds of status replies for the same total simulated RTT.
// The control uses real HTTPS, HAProxy and both registries, without NetEm,
// load or a crash. It does not depend on a particular random packet loss.
func TestF2ProxyBudget(t *testing.T) {
	if os.Getenv("TEST_F2_PROXY") != "yes" {
		t.Skip("requires HAProxy and two disposable databases")
	}
	a, b := timingStores(t)
	revoked, live := newTimingReader(t, a, b), newTimingReader(t, a, b)
	frontA, frontB, release := reserveLB(t)
	g := revoked.g
	pair := rand.Text() + rand.Text()
	sponsor := timingServer(t, sponsorHandler(t, b, g.Origin, g.Sponsor, pair))
	s := &timingPair{a: a, b: b, sponsorHost: frontB, rtt: 3170 * time.Millisecond,
		pool: newProxyPool(t, observeServicePool)}
	s.route = &replicaRoutes{nodes: []*timingPair{s}, answers: make([]atomic.Int64, 1)}
	s.startOrigin(t, timingStatusClient(t, sponsor.Certificate()), g.Origin, g.Sponsor, pair)
	release()
	lb := startLB(t, frontA, frontB, []string{s.host}, []string{sponsor.Listener.Addr().String()})
	entry := &timingPair{host: frontA, client: s.client}
	f2Admin(t, b, "", "federation", "withdraw", g.ID)
	for _, tc := range []struct {
		reader timingReader
		want   int
	}{{revoked, 403}, {live, 503}} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		start := time.Now()
		result := tc.reader.request(ctx, entry)
		cancel()
		elapsed := result.end.Sub(start)
		if !result.valid || result.code != tc.want || elapsed < s.rtt || elapsed >= 5*time.Second {
			t.Fatalf("unexpected delayed reply, HTTP %d after %v", result.code, elapsed)
		}
		t.Logf("F2_LB_BUDGET http=%d elapsed_ms=%.3f", result.code, crashMS(elapsed))
	}
	stats, err := lb.stats()
	s.pool.mu.Lock()
	fresh, reused := s.pool.fresh, s.pool.reused
	s.pool.mu.Unlock()
	if err != nil || stats["B0"].sessions != 1 || fresh != 1 || reused != 1 || s.route.answers[0].Load() != 1 {
		t.Fatal("expected a refusal and a positive status on the same connection")
	}
	for _, reader := range []timingReader{revoked, live} {
		var receipt []byte
		err := a.Update(func(tx Tx) error {
			var err error
			receipt, err = tx.Get(receiptPrefix + reader.g.ID)
			return err
		})
		if err != nil || len(receipt) != 0 {
			t.Fatal("cannot confirm absence of read receipt")
		}
	}
}
