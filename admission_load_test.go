//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

// Keep the twelve-reader reference. At higher concurrency exercise both
// impaired links, with room for two probes and their immediate follow-ups.
func TestF2RevocationUnderLoad(t *testing.T) {
	runRevocationLoad(t, 12, []int{0, 400, 2400})
}

func TestF2RevocationHighConcurrency(t *testing.T) {
	runRevocationLoad(t, 48, []int{400, 2400})
}

func runRevocationLoad(t *testing.T, workers int, delays []int) {
	if os.Getenv("TEST_F2_LOAD") != "yes" {
		t.Skip("requires two isolated FDB fixtures and sustained traffic")
	}
	a, b := timingStores(t)
	for _, delay := range delays {
		t.Run(fmt.Sprintf("RTT%d", delay), func(t *testing.T) {
			sites := newTimingPair(t, a, b, time.Duration(delay)*time.Millisecond)
			sites.withTraffic(t, workers, func() {
				const ms = time.Millisecond
				for cycle := 1; cycle <= 4; cycle++ {
					for wave, cases := range [][2]readTiming{
						{{"A", "staged", 0, 0, 403}, {"B", "before-status", 0, 0, 403}},
						{{"A", "return", 0, 0, 403}, {"B", "return", 0, 0, 200}},
						{{"A", "committed", 0, 4950 * ms, 200}, {"B", "committed", 0, 4950 * ms, 200}},
						{{"A", "committed", 0, 5050 * ms, 503}, {"B", "committed", 0, 5050 * ms, 503}},
						{{"A", "committed", 4500 * ms, 5050 * ms, 503}, {"B", "committed", 4500 * ms, 5050 * ms, 503}},
						{{"A", "slow-status", 0, 3200 * ms, 503}, {"B", "slow-status", 0, 3200 * ms, 503}},
					} {
						ok := t.Run(fmt.Sprintf("%d-%d", cycle, wave), func(t *testing.T) {
							for _, tc := range cases {
								t.Run(tc.side, func(t *testing.T) {
									t.Parallel()
									tc.measure(t, sites)
								})
							}
						})
						if !ok {
							return
						}
					}
					t.Logf("F2_CYCLE rtt_ms=%d workers=%d cycle=%d", sites.rtt.Milliseconds(), workers, cycle)
				}
			})
		})
	}
}

type trafficRead struct {
	end     time.Time
	latency time.Duration
	code    int
	valid   bool
}

// Wait for one full round of valid reads before measuring. Drain outstanding
// requests on exit, excluding the warm-up and drain from the measured rate.
func (s *timingPair) withTraffic(t *testing.T, workers int, run func()) {
	s.traffic(t, workers, false, run)
}

func (s *timingPair) traffic(t *testing.T, workers int, allowPeerTimeout bool, run func()) {
	timeout := func(r trafficRead) bool {
		return allowPeerTimeout && r.valid && r.code == 503 && r.latency >= 3*time.Second
	}
	samples := make([][]trafficRead, workers)
	readers := make([]timingReader, workers)
	for i := range readers {
		readers[i] = newTimingReader(t, s.a, s.b)
	}
	warm := make(chan bool, workers)
	stop := make(chan struct{})
	var group sync.WaitGroup
	for i, reader := range readers {
		node := s
		if d := s.route; d != nil {
			node = d.nodes[i%len(d.nodes)]
		}
		group.Go(func() {
			// Stagger the starts to avoid artificial waves on slow profiles.
			time.Sleep(s.rtt * time.Duration(i) / time.Duration(workers))
			for {
				select {
				case <-stop:
					return
				default:
				}
				ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
				start := time.Now()
				result := reader.request(ctx, node)
				cancel()
				sample := trafficRead{result.end, result.end.Sub(start), result.code, result.valid}
				samples[i] = append(samples[i], sample)
				ok := result.code == 200 && result.valid
				if len(samples[i]) == 1 {
					warm <- ok
				}
				if !ok && !timeout(sample) {
					return
				}
			}
		})
	}
	joined := sync.OnceFunc(func() { close(stop); group.Wait() })
	defer joined()
	for range workers {
		if !<-warm {
			t.Fatal("background reader failed during warm-up")
		}
	}
	start := time.Now()
	run()
	end := time.Now()
	joined()

	var times []time.Duration
	var gap time.Duration
	var saturation, unavailable, other, timeouts, served int
	for _, lane := range samples {
		last := start
		success := false
		for _, r := range lane {
			if (!r.valid || r.code != 200) && !timeout(r) {
				switch r.code {
				case 429:
					saturation++
				case 503:
					unavailable++
				default:
					other++
				}
				continue
			}
			if r.end.Before(start) || r.end.After(end) {
				continue
			}
			gap = max(gap, r.end.Sub(last))
			last = r.end
			if timeout(r) {
				timeouts++
				continue
			}
			success = true
			times = append(times, r.latency)
		}
		if success {
			served++
		}
		gap = max(gap, end.Sub(last))
	}
	if len(times) == 0 {
		t.Fatal("no successful background reads")
	}
	slices.Sort(times)
	duration := end.Sub(start).Seconds()
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	t.Logf("F2_LOAD rtt_ms=%d workers=%d seconds=%.3f reads=%d rps=%.3f p50_ms=%.3f p95_ms=%.3f max_ms=%.3f max_gap_ms=%.3f http429=%d http503=%d other_errors=%d served=%d",
		s.rtt.Milliseconds(), workers, duration, len(times), float64(len(times))/duration, ms(times[(len(times)-1)/2]), ms(times[(95*len(times)-1)/100]), ms(times[len(times)-1]), ms(gap), saturation, unavailable+timeouts, other, served)
	if saturation+unavailable+other != 0 || served != workers || gap >= 5*time.Second || duration < 60 || times[0] < s.rtt {
		t.Error("could not establish sustained, successful background traffic at the requested latency")
	}
}
