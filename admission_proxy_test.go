//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

// Keep the offered population independent of the service concurrency limit.
const proxyReadersPerReplica = 64

// The stats socket is read-only. Neither the child exit nor the withdrawal
// acknowledgments change a route or flush an HTTP connection pool.
type proxyDown struct {
	at    time.Time
	stats map[string]lbStat
}

func observeDown(lb *testLB, victim string, kill time.Time, out chan<- proxyDown) {
	defer close(out)
	for time.Since(kill) < 10*time.Second {
		stats, err := lb.stats()
		if err != nil {
			return
		}
		if stats[victim].status == "DOWN" {
			out <- proxyDown{time.Now(), stats}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func checkProxy(t *testing.T, lb *testLB, victim string, before map[string]lbStat, kill time.Time, observed <-chan proxyDown) {
	down, ok := <-observed
	if !ok || down.at.Before(kill) || down.stats[victim].failures <= before[victim].failures {
		t.Fatal("automatic failure detection not observed")
	}
	end, err := lb.stats()
	if err != nil {
		t.Fatal("missing final HAProxy sample")
	}
	t.Logf("F2_LB_DOWN victim=%s detect_ms=%.3f", victim, crashMS(down.at.Sub(kill)))
	for id, pre := range before {
		d, post := down.stats[id], end[id]
		t.Logf("F2_LB_NODE node=%s status=%s pre_conn=%d pre_sessions=%d post_sessions=%d post_in=%d post_out=%d failed_checks=%d",
			id, post.status, pre.current, pre.sessions, post.sessions-d.sessions, post.bin-d.bin, post.bout-d.bout, post.failures-pre.failures)
		if id == victim {
			if post.status != "DOWN" || post.sessions != d.sessions {
				t.Error("lost server reused after detection")
			}
		} else if post.status != "UP" || post.bin <= d.bin || post.bout <= d.bout {
			t.Errorf("missing traffic on survivor %s after detection", id)
		}
	}
}

// Count every attempt, including unsuccessful transport. A refusal requires
// an empty 403. A busy server cannot certify the withdrawal. A second wave
// probes the same rights after the five-second boundary, still under load.
func proxyDenial(t *testing.T, entry *timingPair, p *crashRead, wave, window time.Duration) {
	time.Sleep(time.Until(p.ack.Add(wave)))
	ctx, cancel := context.WithDeadline(t.Context(), p.ack.Add(window-2*time.Second))
	defer cancel()
	var busy, failed, lost, first int
	var firstEnd, confirmed, started time.Duration
	for ctx.Err() == nil {
		start := time.Now()
		if busy+failed+lost == 0 {
			started = start.Sub(p.ack)
		}
		r := entry.probeWithdrawal(t, ctx, p, wave, 1+busy+failed+lost, start)
		if firstEnd == 0 {
			first, firstEnd = r.code, r.end.Sub(p.ack)
		}
		switch {
		case r.code == 0 && r.interrupted:
			lost++
		case !r.valid || r.end.Before(p.ack):
			t.Error("invalid response on withdrawn admission")
			return
		case r.code == 403:
			confirmed = r.end.Sub(p.ack)
		case r.code == 429:
			busy++
		case r.code == 503:
			failed++
		default:
			t.Errorf("withdrawn read returned HTTP %d", r.code)
			return
		}
		if confirmed > 0 {
			break
		}
		time.Sleep(time.Duration(60+(busy*23+failed*17+lost*11)%61) * time.Millisecond)
	}
	// Only the reread starts its own clock. Retries never reset it.
	elapsed := confirmed
	if wave != 0 && confirmed != 0 {
		elapsed -= started
	}
	within := started >= wave && elapsed > 0 && elapsed < 5*time.Second
	t.Logf("F2_LB_DENY side=%s hold_ms=%d wave_ms=%d first=%d first_ms=%.3f busy=%d unavailable=%d lost=%d confirmed_ms=%.3f start_ms=%.3f elapsed_ms=%.3f within5=%t",
		p.side, p.hold.Milliseconds(), wave.Milliseconds(), first, crashMS(firstEnd), busy, failed, lost, crashMS(confirmed), crashMS(started), crashMS(elapsed), within)
	// Continue the run even on a missed target. Keep the second wave, load
	// statistics and direct checks so a slow denial cannot hide a bad read.
	if !within {
		t.Errorf("missed denial target side=%s hold_ms=%d wave_ms=%d elapsed_ms=%.3f",
			p.side, p.hold.Milliseconds(), wave.Milliseconds(), crashMS(elapsed))
	}
}

func proxyFailure(t *testing.T, a, b Store, readers []timingReader, failed string, delay, loss int) {
	window := 18 * time.Second
	if os.Getenv("TEST_F2_LONG") == "yes" {
		window = 60 * time.Second
	}
	n := len(readers) / proxyReadersPerReplica
	t.Logf("F2_LB_CASE replicas=%d failed=%s rtt_ms=%d loss_pct=%d readers=%d", n, failed, delay, loss, len(readers))
	var probes []*crashRead
	for _, hold := range []int{0, 4950, 5050} {
		for _, side := range []string{"A", "B"} {
			probes = append(probes, &crashRead{side: side, hold: time.Duration(hold) * time.Millisecond, reader: newTimingReader(t, a, b)})
		}
	}
	frontA, frontB, release := reserveLB(t)
	var idle int
	if setting := os.Getenv("TEST_F2_STATUS_IDLE"); setting == "service" {
		idle = observeServicePool
	} else if setting != "" {
		var err error
		idle, err = strconv.Atoi(setting)
		if err != nil || (idle != 2 && idle != 64) {
			t.Fatal("invalid idle limit")
		}
	}
	f := crashClusterVia(t, a, b, n, failed == "A", time.Duration(delay)*time.Millisecond, probes, frontB, idle)
	var origins, sponsors []string
	for _, s := range f.nodes {
		origins = append(origins, s.host)
		sponsors = append(sponsors, s.sponsorHost)
	}
	release()
	lb := startLB(t, frontA, frontB, origins, sponsors)
	restore := packetLossFleet(t, f.nodes, loss)
	entry := &timingPair{host: frontA, client: f.nodes[0].client, audit: f.nodes[0].audit}
	sample := func(phase string) {
		if entry.audit != nil {
			for i, node := range f.nodes[:f.liveA] {
				node.pool.report(t, phase, i)
			}
			logLossSample(t, phase, n)
		}
	}
	load := startProxyLoad(t, entry, readers)
	waitForLoss(t, n)
	// Allow existing connections to carry real application traffic before
	// staging the six independent reads. Full load then lasts through failure.
	time.Sleep(f.nodes[0].rtt + time.Second)
	ctx, cancel := context.WithTimeout(t.Context(), window+12*time.Second)
	defer cancel()
	f.pause(t, ctx, probes)
	for _, s := range f.nodes[:f.liveA] {
		s.route.outage.unpin.Store(true)
	}
	load.full(t)
	time.Sleep(250 * time.Millisecond)
	sample("before")
	before, err := lb.stats()
	if err != nil || len(before) != 2*n {
		t.Fatal("missing HAProxy baseline")
	}
	var conns int64
	for id, s := range before {
		if s.status != "UP" || s.sessions == 0 {
			t.Fatalf("no live baseline for %s", id)
		}
		if id[0] == 'A' {
			conns += s.current
		}
	}
	if conns < int64(len(readers))*9/10 {
		t.Fatalf("only %d active frontend connections", conns)
	}
	victim := fmt.Sprintf("%s%d", failed, n-1)
	var kill time.Time
	var stopSampling func()
	observed := make(chan proxyDown, 1)
	f.cut(t, ctx, probes, func(at time.Time) {
		kill = at
		go observeDown(lb, victim, kill, observed)
		if entry.audit != nil {
			entry.audit.beginPressure()
			stopSampling = monitorAdmissions(t, f.nodes[:f.liveA], n == 2 && failed == "A" && delay == 2400)
		}
		t.Logf("F2_LB_SIGNAL victim=%s", victim)
	}, func(p *crashRead) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			proxyDenial(t, entry, p, 5100*time.Millisecond, window)
		}()
		proxyDenial(t, entry, p, 0, window)
		<-done
	})
	sample("probed")
	time.Sleep(time.Until(kill.Add(window)))
	if entry.audit != nil {
		stopSampling()
		entry.audit.endPressure(t, f.liveB)
	}
	sample("end")
	load.stop(t, kill)
	for i, node := range f.nodes[:f.liveA] {
		node.queue.report(t, i)
	}
	checkProxy(t, lb, victim, before, kill, observed)
	restore()
	f.verify(t, probes, readers[0])
}

func TestF2Proxy(t *testing.T) {
	if os.Getenv("TEST_F2_PROXY") != "yes" {
		t.Skip("requires HAProxy, disposable replicas, independent test databases and NetEm")
	}
	a, b := timingStores(t)
	readers := make([]timingReader, 4*proxyReadersPerReplica)
	for i := range readers {
		readers[i] = newTimingReader(t, a, b)
	}
	for _, n := range []int{2, 4} {
		for _, failed := range []string{"A", "B"} {
			for _, delay := range []int{400, 2400} {
				for _, loss := range []int{1, 5} {
					t.Run(fmt.Sprintf("R%d/Kill%s/RTT%d/Loss%d", n, failed, delay, loss), func(t *testing.T) {
						proxyFailure(t, a, b, readers[:n*proxyReadersPerReplica], failed, delay, loss)
					})
				}
			}
		}
	}
}
