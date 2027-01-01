//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type outageRoute struct {
	down    *atomic.Bool
	pin     map[string]bool
	proxy   string
	unpin   atomic.Bool
	live    int
	after   []atomic.Int64
	recheck atomic.Int32
}

func (d *outageRoute) choose(id string, ticket uint64, restored bool) (int, bool) {
	if restored {
		return int(d.recheck.Load()), false
	}
	if d.down.Load() {
		return int(ticket % uint64(d.live)), true
	}
	if d.pin[id] {
		return len(d.after) - 1, false
	}
	return int(ticket % uint64(len(d.after))), false
}

type crashFleet struct {
	nodes        []*timingPair
	liveA, liveB int
	down         atomic.Bool
	child        *crashProcess
}

func crashCluster(t *testing.T, a, b Store, count int, failA bool, rtt time.Duration, probes []*crashRead) *crashFleet {
	return crashClusterVia(t, a, b, count, failA, rtt, probes, "", 0)
}

func crashClusterVia(t *testing.T, a, b Store, count int, failA bool, rtt time.Duration, probes []*crashRead, proxyB string, idle int) *crashFleet {
	f := &crashFleet{nodes: make([]*timingPair, count), liveA: count, liveB: count}
	if failA {
		f.liveA--
	} else {
		f.liveB--
	}
	c := crashConfig{FailA: failA, Pair: rand.Text() + rand.Text(), RTT: rtt, Idle: idle}
	var audit *proxyAudit
	if idle != 0 {
		audit = &proxyAudit{}
	}
	origin, sponsor := strings.Repeat("a", 32), strings.Repeat("b", 32)
	pin := make(map[string]bool)
	for i, p := range probes {
		if i < 2 {
			c.Hold[i] = p.reader.g.ID
		}
		// On a B failure all six reads must depend on the doomed B,
		// including the four already-authorized reads held at A.
		if !failA {
			pin[p.reader.g.ID] = true
		}
	}
	roots := make([]*x509.Certificate, count)
	for i := range f.nodes {
		s := &timingPair{a: a, b: b, rtt: rtt, audit: audit}
		if i != 0 {
			s.a, s.b = testStoreAt(t, "fdb"), testStoreAt(t, "fdbb")
		}
		f.nodes[i] = s
		if i < f.liveB {
			h := sponsorHandler(t, s.b, origin, sponsor, c.Pair)
			if audit != nil {
				h = audit.sponsor(i, h)
			}
			server := timingServer(t, h)
			s.sponsorHost = server.Listener.Addr().String()
			roots[i] = server.Certificate()
			c.Hosts = append(c.Hosts, s.sponsorHost)
		}
	}
	// All httptest loopback endpoints use the same test certificate.
	c.Root = roots[0].Raw
	if failA && proxyB != "" {
		c.Hosts = []string{proxyB}
	}
	child, event := launchCrashProcess(t, c)
	f.child = child
	cert, err := x509.ParseCertificate(event.Certificate)
	if err != nil || !cert.Equal(roots[0]) {
		t.Fatal("unexpected replica test certificate")
	}
	last := f.nodes[count-1]
	if failA {
		last.host, last.client = event.Host, timingClient(t, cert)
	} else {
		last.sponsorHost, roots[count-1] = event.Host, cert
	}
	for i, s := range f.nodes[:f.liveA] {
		d := &outageRoute{down: &f.down, pin: pin, proxy: proxyB, live: f.liveB, after: make([]atomic.Int64, count)}
		s.route = &replicaRoutes{nodes: f.nodes, index: i, answers: make([]atomic.Int64, count), outage: d}
		if proxyB != "" {
			s.queue = &proxyQueueStats{}
			s.pool = newProxyPool(t, idle)
		}
		s.startOrigin(t, timingStatusClient(t, roots[i]), origin, sponsor, c.Pair)
	}
	return f
}

// Hold each real CLI withdrawal after the tombstone has been staged and
// before FoundationDB can commit. A replay must not signal another crash.
type crashGate struct {
	Store
	ready   chan<- struct{}
	release <-chan struct{}
}

func (g crashGate) Update(fn func(Tx) error) error {
	var once sync.Once
	return g.Store.Update(func(tx Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		once.Do(func() { g.ready <- struct{}{}; <-g.release })
		return nil
	})
}

type crashRead struct {
	reader timingReader
	side   string
	hold   time.Duration
	probe  *readProbe
	result chan timingResult
	ack    time.Time
	err    error
	fresh  []timingResult
}

func (f *crashFleet) pause(t *testing.T, ctx context.Context, probes []*crashRead) {
	n := len(f.nodes)
	for i, p := range probes {
		node := f.nodes[i%f.liveA]
		if p.hold == 0 {
			if f.liveA < n {
				node = f.nodes[n-1]
			}
		} else {
			p.probe = &readProbe{stage: "committed", ctx: ctx, paused: make(chan struct{}, 1), resume: make(chan struct{}), sent: make(chan time.Time, 1)}
			node.probes.Store(p.reader.g.ID, p.probe)
			defer node.probes.Delete(p.reader.g.ID)
		}
		p.result = make(chan timingResult, 1)
		go func() {
			// Don't exhaust the B caller's positive budget while waiting for
			// the four other probes to complete their full round trips.
			if p.hold == 0 && f.liveB < n {
				time.Sleep(node.rtt / 3)
			}
			p.result <- p.reader.request(ctx, node)
		}()
	}
	for _, p := range probes[2:] {
		select {
		case <-p.probe.paused:
			if p.probe.calls.Load() != 1 || p.probe.lower.IsZero() || p.probe.upper.Before(p.probe.lower) || p.probe.committed.IsZero() {
				t.Fatal("missing authorized read")
			}
		case res := <-p.result:
			t.Fatalf("surviving read missed barrier: %d", res.code)
		case <-ctx.Done():
			t.Fatal("missing survivor barrier")
		}
	}
	var seen [2]bool
	for range seen {
		select {
		case e := <-f.child.events:
			if e.Blocked < 1 || e.Blocked > 2 || seen[e.Blocked-1] {
				t.Fatal("invalid child barrier")
			}
			seen[e.Blocked-1] = true
		case <-probes[0].result:
			t.Fatal("first child request ended before crash")
		case <-probes[1].result:
			t.Fatal("second child request ended before crash")
		case <-ctx.Done():
			t.Fatal("missing child barrier")
		}
	}
}

func crashMS(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func (f *crashFleet) withdraw(t *testing.T, ctx context.Context, probes []*crashRead) time.Time {
	return f.cut(t, ctx, probes, func(time.Time) {
		f.down.Store(true)
	}, func(p *crashRead) {
		p.fresh = make([]timingResult, f.liveA)
		var jobs sync.WaitGroup
		for i, node := range f.nodes[:f.liveA] {
			jobs.Go(func() { p.fresh[i] = p.reader.request(ctx, node) })
		}
		jobs.Wait()
	})
}

// The manual pilot switches destinations here. The HAProxy pilot only
// observes routing and initiates fresh reads via the same two frontends.
func (f *crashFleet) cut(t *testing.T, ctx context.Context, probes []*crashRead, onExit func(time.Time), onAck func(*crashRead)) time.Time {
	ready := make(chan struct{}, len(probes))
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	var jobs sync.WaitGroup
	defer jobs.Wait()
	defer unblock()
	start := time.Now()
	for _, p := range probes {
		db := f.nodes[0].a
		if p.side == "B" {
			db = f.nodes[0].b
		}
		jobs.Go(func() {
			p.err = RunAdmin(crashGate{db, ready, release}, []string{"federation", "withdraw", p.reader.g.ID}, strings.NewReader(""))
			p.ack = time.Now()
			if p.err != nil {
				return
			}
			onAck(p)
		})
	}
	for range probes {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("withdrawal failed to reach commit gate")
		}
	}
	kill := time.Now()
	f.child.kill(t)
	onExit(kill)
	switched := time.Now()
	unblock()
	for _, p := range probes[2:] {
		jobs.Go(func() {
			time.Sleep(time.Until(p.probe.upper.Add(p.hold)))
			close(p.probe.resume)
		})
	}
	jobs.Wait()
	if f.down.Load() {
		t.Logf("F2_KILL prepared=%d signal=9 prepare_ms=%.3f switch_ms=%.3f", len(probes), crashMS(kill.Sub(start)), crashMS(switched.Sub(kill)))
	} else {
		t.Logf("F2_LB_KILL prepared=%d signal=9 prepare_ms=%.3f exit_ms=%.3f", len(probes), crashMS(kill.Sub(start)), crashMS(switched.Sub(kill)))
	}
	for _, p := range probes {
		if p.err != nil || p.ack.Before(switched) {
			t.Fatal("withdrawal not confirmed after replica loss")
		}
		p.check(t, ctx, kill, switched, f.liveA < len(f.nodes))
	}
	return switched
}

func (p *crashRead) check(t *testing.T, ctx context.Context, kill, switched time.Time, failA bool) {
	t.Helper()
	first := <-p.result
	if first.end.Before(kill) {
		t.Fatal("request completed before the crash")
	}
	var age, pending, bracket time.Duration
	if p.probe == nil {
		if failA {
			if first.code != 0 || !first.interrupted {
				t.Fatal("lost A produced an HTTP response")
			}
		} else if first.code != 503 || !first.valid {
			t.Fatal("lost B must stop the read without content")
		}
	} else {
		pr := p.probe
		var write time.Time
		select {
		case write = <-pr.sent:
		case <-ctx.Done():
			t.Fatal("missing surviving response timestamp")
		}
		age, pending, bracket = write.Sub(pr.lower), write.Sub(p.ack), pr.upper.Sub(pr.lower)
		if !first.valid || pr.committed.After(kill) || write.Before(p.ack) || first.end.Before(write) || write.Sub(pr.upper) < p.hold {
			t.Fatal("incorrect ordering or response on surviving A")
		}
		if p.hold < 5*time.Second {
			if first.code != 200 || age >= 5*time.Second {
				t.Fatal("expected a fresh successful read")
			}
		} else if first.code != 503 || write.Sub(pr.upper) < 5*time.Second {
			t.Fatal("expired decision must not deliver content")
		}
	}
	t.Logf("F2_CUT side=%s hold_ms=%d http=%d age_ms=%.3f after_ack_ms=%.3f bracket_ms=%.3f kill_to_ack_ms=%.3f ack_ms=%.3f",
		p.side, p.hold.Milliseconds(), first.code, crashMS(age), crashMS(pending), crashMS(bracket), crashMS(p.ack.Sub(kill)), crashMS(p.ack.Sub(switched)))
	for i, r := range p.fresh {
		elapsed := r.end.Sub(p.ack)
		peerTimeout := p.side == "B" && r.code == 503 && elapsed >= 3*time.Second
		if !r.valid || (r.code != 403 && !peerTimeout) || elapsed < 0 || elapsed >= 5*time.Second {
			t.Fatalf("new read on A%d: HTTP %d after %v", i, r.code, elapsed)
		}
		t.Logf("F2_FRESH side=%s hold_ms=%d origin=%d http=%d next_ms=%.3f", p.side, p.hold.Milliseconds(), i, r.code, crashMS(elapsed))
	}
}

func (f *crashFleet) verify(t *testing.T, probes []*crashRead, live timingReader) {
	for i, node := range f.nodes[:f.liveA] {
		d := node.route
		d.restored.Store(true)
		for j := range d.outage.after {
			if d.outage.proxy == "" && (d.outage.after[j].Load() > 0) != (j < f.liveB) {
				t.Fatalf("incorrect redistribution A%d -> B%d", i, j)
			}
		}
		for j := range f.liveB {
			d.outage.recheck.Store(int32(j))
			before := d.denials.Load()
			for _, p := range probes {
				res := p.reader.request(t.Context(), node)
				if res.code != 403 || !res.valid {
					t.Fatal("withdrawn read not denied on restored path")
				}
			}
			control := live.request(t.Context(), node)
			if control.code != 200 || !control.valid || d.denials.Load()-before != int64(len(probes)/2) {
				t.Fatal("wrong number of sponsor denials or failed live control")
			}
			if d.outage.proxy != "" {
				t.Logf("F2_LB_VERIFY origin=%d sponsor=%d restored403=%d sponsor403=%d live200=1", i, j, len(probes), len(probes)/2)
			} else {
				t.Logf("F2_SURVIVOR origin=%d sponsor=%d after_allow=%d restored403=%d sponsor403=%d live200=1", i, j, d.outage.after[j].Load(), len(probes), len(probes)/2)
			}
		}
	}
}

// Wait for real packet loss on both legs of every path before the target
// disappears. The normal NetEm checks also run after the load drains.
func waitForLoss(t *testing.T, n int) {
	limit := time.Now().Add(45 * time.Second)
	for {
		var rows []struct {
			Kind  string
			Drops uint64
		}
		if json.Unmarshal(lossTC(t, "-s -j qdisc show dev lo"), &rows) != nil {
			t.Fatal("invalid loss counters")
		}
		var affected int
		for _, q := range rows {
			if q.Kind == "netem" && q.Drops > 0 {
				affected++
			}
		}
		if affected == 2*n {
			return
		}
		if time.Now().After(limit) {
			t.Fatal("insufficient packet loss before crash")
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func TestF2Crash(t *testing.T) {
	if os.Getenv("TEST_F2_CRASH") != "yes" {
		t.Skip("requires disposable replica processes, two isolated databases and NetEm")
	}
	a, b := timingStores(t)
	readers := make([]timingReader, 4*56)
	for i := range readers {
		readers[i] = newTimingReader(t, a, b)
	}
	for _, count := range []int{2, 4} {
		for _, failure := range []string{"A", "B"} {
			for _, delay := range []int{400, 2400} {
				for _, loss := range []int{1, 5} {
					t.Run(fmt.Sprintf("R%d/Kill%s/RTT%d/Loss%d", count, failure, delay, loss), func(t *testing.T) {
						t.Logf("F2_CRASH replicas=%d failed=%s rtt_ms=%d loss_pct=%d", count, failure, delay, loss)
						var probes []*crashRead
						for _, hold := range []int{0, 4950, 5050} {
							for _, side := range []string{"A", "B"} {
								probes = append(probes, &crashRead{side: side, hold: time.Duration(hold) * time.Millisecond, reader: newTimingReader(t, a, b)})
							}
						}
						f := crashCluster(t, a, b, count, failure == "A", time.Duration(delay)*time.Millisecond, probes)
						restore := packetLossFleet(t, f.nodes, loss)
						stop := startFailoverLoad(t, f.nodes, readers[:56*f.liveA], &f.down, failure == "A")
						waitForLoss(t, count)
						ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
						defer cancel()
						f.pause(t, ctx, probes)
						switched := f.withdraw(t, ctx, probes)
						time.Sleep(time.Until(switched.Add(9 * time.Second)))
						stop(switched)
						restore()
						f.verify(t, probes, readers[0])
					})
				}
			}
		}
	}
}
