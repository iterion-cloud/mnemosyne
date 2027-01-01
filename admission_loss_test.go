//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test image has neither tc nor NET_ADMIN. Both must be supplied
// explicitly in a disposable container with its own network namespace.
func lossTC(t *testing.T, args string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/netem/pilot-tc", strings.Fields(args)...).Output()
	if err != nil {
		t.Fatalf("isolated tc %s failed: %v", strings.Fields(args)[0], err)
	}
	return output
}

func (s *timingPair) packetLoss(t *testing.T, percent int) func() {
	t.Helper()
	return packetLossFleet(t, []*timingPair{s}, percent)
}

func lossBand(index int) (int, string) {
	band := 2 + index
	return band, fmt.Sprintf("%d0:", band)
}

type lossCounter struct {
	Kind, Handle   string
	Packets, Drops uint64
}

func readLossCounters(t *testing.T, n int) [][2]lossCounter {
	t.Helper()
	var rows []lossCounter
	if json.Unmarshal(lossTC(t, "-s -j qdisc show dev lo"), &rows) != nil {
		t.Fatal("invalid NetEm counters")
	}
	counts := map[string]lossCounter{}
	for _, q := range rows {
		if q.Kind == "netem" {
			counts[q.Handle] = q
		}
	}
	pairs := make([][2]lossCounter, n)
	for i := range pairs {
		for leg := range pairs[i] {
			_, key := lossBand(2*i + leg)
			q, ok := counts[key]
			if !ok {
				t.Fatalf("missing NetEm counter for sponsor %d on leg %d", i, leg)
			}
			pairs[i][leg] = q
		}
	}
	return pairs
}

// Samples are cumulative. A leg can still have zero drops at an early sample.
func logLossSample(t *testing.T, phase string, n int) {
	t.Helper()
	for i, pair := range readLossCounters(t, n) {
		ab, ba := pair[0], pair[1]
		t.Logf("F2_LB_NETEM phase=%s sponsor=%d ab_sent=%d ab_drops=%d ba_sent=%d ba_drops=%d", phase, i, ab.Packets, ab.Drops, ba.Packets, ba.Drops)
	}
}

func packetLossFleet(t *testing.T, replicas []*timingPair, percent int) func() {
	t.Helper()
	if len(replicas) == 0 || len(replicas) > 4 {
		t.Fatal("expected one to four sponsors")
	}
	ports := make([]uint16, len(replicas))
	seen := map[uint16]bool{}
	for i, s := range replicas {
		addr, err := netip.ParseAddrPort(s.sponsorHost)
		if err != nil || addr.Addr().String() != "127.0.0.1" || addr.Port() == 0 {
			t.Fatal("expected loopback sponsor with numeric port")
		}
		port := addr.Port()
		if seen[port] || s.rtt != replicas[0].rtt {
			t.Fatal("expected distinct sponsor ports and a common RTT")
		}
		ports[i], seen[port] = port, true
	}
	if _, err := os.Stat("/.dockerenv"); err != nil {
		t.Fatal("disposable test container required")
	}
	// Never replace an existing root. Band 1 carries all unmatched traffic.
	// Each sponsor gets its own pair of bands for A→B and B→A.
	lossTC(t, fmt.Sprintf("qdisc add dev lo root handle 1: prio bands %d priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0", 1+2*len(ports)))
	remove := sync.OnceFunc(func() { lossTC(t, "qdisc del dev lo root handle 1:") })
	t.Cleanup(remove)
	for i, port := range ports {
		for leg, field := range []string{"dst_port", "src_port"} {
			index := 2*i + leg
			band, handle := lossBand(index)
			lossTC(t, fmt.Sprintf("qdisc add dev lo parent 1:%d handle %s netem loss random %d%%", band, handle, percent))
			lossTC(t, fmt.Sprintf("filter add dev lo parent 1: protocol ip pref %d flower ip_proto tcp %s %d flowid 1:%d", 10+index, field, port, band))
		}
	}
	return func() {
		t.Helper()
		pairs := readLossCounters(t, len(ports))
		remove()
		var total [2]lossCounter
		for i, pair := range pairs {
			for leg, q := range pair {
				if q.Packets == 0 || q.Drops == 0 {
					t.Fatalf("missing traffic or drops for sponsor %d on leg %d", i, leg)
				}
				total[leg].Packets += q.Packets
				total[leg].Drops += q.Drops
			}
			if len(pairs) > 1 {
				ab, ba := pair[0], pair[1]
				t.Logf("F2_NETEM sponsor=%d ab_sent=%d ab_drops=%d ba_sent=%d ba_drops=%d", i, ab.Packets, ab.Drops, ba.Packets, ba.Drops)
			}
		}
		t.Logf("F2_PACKETS rtt_ms=%d loss_pct=%d ab_sent=%d ab_drops=%d ba_sent=%d ba_drops=%d", replicas[0].rtt.Milliseconds(), percent, total[0].Packets, total[0].Drops, total[1].Packets, total[1].Drops)
	}
}

type lossObservation struct {
	reader     timingReader
	side       string
	code, next int
}

// Capacity and withdrawal probes never compete for the same slots.
func TestF2PeakLoss(t *testing.T) {
	if os.Getenv("TEST_F2_LOSS") != "yes" {
		t.Skip("requires isolated loopback NetEm and two disposable databases")
	}
	a, b := timingStores(t)
	readers := make([]timingReader, 96)
	for i := range readers {
		readers[i] = newTimingReader(t, a, b)
	}
	for _, delay := range []int{400, 2400} {
		for _, loss := range []int{1, 5} {
			t.Run(fmt.Sprintf("RTT%d/Loss%d", delay, loss), func(t *testing.T) {
				s := newTimingPair(t, a, b, time.Duration(delay)*time.Millisecond)
				t.Logf("F2_LOSS_BEGIN rtt_ms=%d loss_pct=%d", delay, loss)
				finish := s.packetLoss(t, loss)
				for _, n := range []int{56, 64, 96} {
					t.Run(fmt.Sprintf("N%d", n), func(t *testing.T) {
						// Allow one full peer timeout for the last staggered reader.
						measureF2Peak(t, s, readers[:n], max(10*time.Second, 10*s.rtt), s.rtt+3500*time.Millisecond)
					})
				}
				finish()
			})
		}
	}
}

// Keep below saturation: 56 continuous readers, four concurrent probes
// and at most four fresh requests. The capacity experiment runs separately.
func TestF2PacketLoss(t *testing.T) {
	if os.Getenv("TEST_F2_LOSS") != "yes" {
		t.Skip("requires isolated loopback NetEm and two disposable databases")
	}
	a, b := timingStores(t)
	for _, delay := range []int{400, 2400} {
		for _, loss := range []int{1, 5} {
			t.Run(fmt.Sprintf("RTT%d/Loss%d", delay, loss), func(t *testing.T) {
				s := newTimingPair(t, a, b, time.Duration(delay)*time.Millisecond)
				t.Logf("F2_LOSS_BEGIN rtt_ms=%d loss_pct=%d", delay, loss)
				withdrawUnderLoss(t, []*timingPair{s}, loss)
			})
		}
	}
}

// At most four paused probes and four immediate follow-ups per origin.
// Using another A for the follow-up also forces another B on remote withdrawals.
func withdrawUnderLoss(t *testing.T, nodes []*timingPair, loss int) {
	const cycles = 6
	const ms = time.Millisecond
	delay := nodes[0].rtt.Milliseconds()
	waves := [][4]readTiming{
		{{"A", "staged", 0, 0, 403}, {"B", "before-status", 0, 0, 403}, {"A", "return", 0, 0, 403}, {"B", "return", 0, 0, 200}},
		{{"A", "committed", 0, 4950 * ms, 200}, {"B", "committed", 0, 4950 * ms, 200}, {"A", "committed", 0, 5050 * ms, 503}, {"B", "committed", 0, 5050 * ms, 503}},
		{{"A", "committed", 4500 * ms, 5050 * ms, 503}, {"B", "committed", 4500 * ms, 5050 * ms, 503}, {"A", "slow-status", 0, 3200 * ms, 503}, {"B", "slow-status", 0, 3200 * ms, 503}},
	}
	want := cycles * 12 * len(nodes)
	observations := make(chan lossObservation, want)
	var finish func()
	nodes[0].traffic(t, 56*len(nodes), true, func() {
		finish = packetLossFleet(t, nodes, loss)
		for cycle := 1; cycle <= cycles; cycle++ {
			for wave, cases := range waves {
				ok := t.Run(fmt.Sprintf("%d-%d", cycle, wave), func(t *testing.T) {
					for i, s := range nodes {
						for _, tc := range cases {
							t.Run(fmt.Sprintf("%s-%s-%d/%d", tc.side, tc.stage, tc.resumeAt.Milliseconds(), i), func(t *testing.T) {
								t.Parallel()
								// Count early timeouts separately. Each subsequent
								// attempt gets a new admission and its own clock.
								for range 4 {
									if tc.attempt(t, s, func(r timingReader, code, next int) {
										observations <- lossObservation{r, tc.side, code, next}
									}) {
										return
									}
								}
								t.Fatal("failed to reach the intended withdrawal point")
							})
						}
					}
				})
				if !ok {
					return
				}
			}
			t.Logf("F2_LOSS_CYCLE rtt_ms=%d loss_pct=%d cycle=%d", delay, loss, cycle)
		}
	})
	finish()
	close(observations)
	if t.Failed() {
		return
	}
	if len(nodes) > 1 {
		checkReplicaPaths(t, nodes)
	}
	confirmed := map[string]int{}
	successes := map[string]int{}
	var readers []timingReader
	for obs := range observations {
		readers = append(readers, obs.reader)
		if obs.next == 403 {
			confirmed[obs.side]++
		}
		if obs.code == 200 {
			successes[obs.side]++
		}
	}
	if len(readers) != want || confirmed["A"] != want/2 || confirmed["B"] == 0 || successes["A"] == 0 || successes["B"] == 0 {
		t.Fatal("insufficient bilateral observations")
	}
	// A 503 is never evidence of withdrawal. After draining and removing
	// NetEm, require an empty 403 on EVERY A for EVERY withdrawn admission.
	for i, s := range nodes {
		if s.route != nil {
			s.route.restored.Store(true)
		}
		checkRestored(t, s, readers)
		if d := s.route; d != nil {
			// A withdrawals stop locally. B withdrawals must each reach B[i].
			if d.denials.Load() != int64(want/2) {
				t.Fatalf("incomplete sponsor denials at replica %d", i)
			}
			live := newTimingReader(t, s.a, s.b)
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			got := live.request(ctx, s)
			cancel()
			if got.code != 200 || !got.valid {
				t.Fatalf("positive control failed on replica %d", i)
			}
			t.Logf("F2_CROSS replica=%d restored403=%d sponsor403=%d live200=1", i, len(readers), d.denials.Load())
		}
	}
	if !t.Failed() {
		t.Logf("F2_RECHECK rtt_ms=%d loss_pct=%d a403=%d b403=%d restored403=%d", delay, loss, confirmed["A"], confirmed["B"], len(readers)*len(nodes))
	}
}

func checkRestored(t *testing.T, s *timingPair, readers []timingReader) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 24)
	for _, reader := range readers {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			got := reader.request(ctx, s)
			if !got.valid || got.code != 403 {
				t.Errorf("restored link: status %d, empty denial required", got.code)
			}
		})
	}
	wg.Wait()
}
