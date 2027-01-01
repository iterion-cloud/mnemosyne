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

// TestF2Peak measures completed reads under sustained closed-loop traffic.
// Select individual plateaus with -run '^TestF2Peak$/^RTT2400$/^N64$'.
// TEST_F2_PEAK_WINDOW=60s extends the measurement, excluding ramp and drain.
func TestF2Peak(t *testing.T) {
	if os.Getenv("TEST_F2_PEAK") != "yes" {
		t.Skip("requires two isolated FDB fixtures and sustained traffic")
	}
	var minimum time.Duration
	if raw := os.Getenv("TEST_F2_PEAK_WINDOW"); raw != "" {
		var err error
		minimum, err = time.ParseDuration(raw)
		if err != nil || minimum <= 0 {
			t.Fatal("TEST_F2_PEAK_WINDOW must be a positive duration")
		}
	}
	a, b := timingStores(t)
	readers := make([]timingReader, 96)
	for i := range readers {
		readers[i] = newTimingReader(t, a, b)
	}
	for _, profile := range []struct {
		delay  int
		window time.Duration
	}{{0, 8 * time.Second}, {400, 10 * time.Second}, {2400, 24 * time.Second}} {
		t.Run(fmt.Sprintf("RTT%d", profile.delay), func(t *testing.T) {
			sites := newTimingPair(t, a, b, time.Duration(profile.delay)*time.Millisecond)
			window := max(profile.window, minimum)
			var best, clean peakRate
			var maxCleanWorkers int
			for _, n := range []int{12, 48, 56, 64, 96} {
				t.Run(fmt.Sprintf("N%d", n), func(t *testing.T) {
					rate, noRefusal := measureF2Peak(t, sites, readers[:n], window, time.Second+2*sites.rtt)
					if rate > best.rps {
						best = peakRate{n, rate}
					}
					if noRefusal {
						maxCleanWorkers = max(maxCleanWorkers, n)
						if rate > clean.rps {
							clean = peakRate{n, rate}
						}
					}
				})
			}
			if best.workers != 0 && !t.Failed() {
				t.Logf("F2_PEAK_SUMMARY rtt_ms=%d peak_rps=%.3f peak_workers=%d clean_rps=%.3f clean_workers=%d max_clean_workers=%d",
					profile.delay, best.rps, best.workers, clean.rps, clean.workers, maxCleanWorkers)
			}
		})
	}
}

type peakRate struct {
	workers int
	rps     float64
}

func measureF2Peak(t *testing.T, sites *timingPair, readers []timingReader, window, warmup time.Duration) (float64, bool) {
	return measureF2Fleet(t, []*timingPair{sites}, readers, window, warmup)
}

func measureF2Fleet(t *testing.T, replicas []*timingPair, readers []timingReader, window, warmup time.Duration) (float64, bool) {
	type sample struct {
		timingResult
		begin time.Time
	}
	n := len(readers)
	if len(replicas) == 0 || n == 0 || n%len(replicas) != 0 {
		t.Fatal("each replica must have the same positive number of readers")
	}
	rtt := replicas[0].rtt
	for _, sites := range replicas {
		if sites.rtt != rtt {
			t.Fatal("all replicas must use the same added RTT")
		}
	}
	spread := rtt
	if len(replicas) > 1 && spread == 0 {
		spread = min(250*time.Millisecond, warmup/2)
	}
	lanes := make([][]sample, n)
	var group sync.WaitGroup
	ramp := time.Now()
	start := ramp.Add(warmup)
	end := start.Add(window)
	for i, reader := range readers {
		sites := replicas[i%len(replicas)]
		group.Go(func() {
			// Interleave origins throughout the ramp, then keep one request per reader.
			time.Sleep(time.Until(ramp.Add(spread * time.Duration(i) / time.Duration(n))))
			for {
				begin := time.Now()
				if !begin.Before(end) {
					return
				}
				ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
				result := reader.request(ctx, sites)
				cancel()
				if result.end.IsZero() {
					result.end = time.Now() // Transport failure without an HTTP response.
				}
				lanes[i] = append(lanes[i], sample{result, begin})
				if result.code != 200 || !result.valid {
					time.Sleep(50 * time.Millisecond)
				}
			}
		})
	}
	group.Wait()

	// Count completions in [start,end), including work already in flight
	// at start. Validate the warm-up and drained responses as well.
	type originCounts struct {
		served, reads, limited, unavailable int
	}
	origins := make([]originCounts, len(replicas))
	var latencies []time.Duration
	var carried, started, unfinished, other int
	var warmed, invalidOutside int
	for i, lane := range lanes {
		origin := &origins[i%len(replicas)]
		warm, success := false, false
		for _, s := range lane {
			latency := s.end.Sub(s.begin)
			valid := s.valid && latency >= 0 && (s.code == 429 || s.code == 503 || s.code == 200 && latency >= rtt)
			if s.end.Before(start) {
				warm = true
				if !valid {
					invalidOutside++
				}
				continue
			}
			if s.begin.Before(start) {
				carried++
			} else {
				started++
			}
			switch {
			case !s.end.Before(end):
				unfinished++
				if !valid {
					invalidOutside++
				}
			case !valid:
				other++
			case s.code == 429:
				origin.limited++
			case s.code == 503:
				origin.unavailable++
			default:
				success = true
				origin.reads++
				latencies = append(latencies, latency)
			}
		}
		if warm {
			warmed++
		}
		if success {
			origin.served++
		}
	}
	var served, limited, unavailable int
	for i, origin := range origins {
		served += origin.served
		limited += origin.limited
		unavailable += origin.unavailable
		if len(origins) > 1 {
			t.Logf("F2_ORIGIN origin=%d workers=%d served=%d reads=%d http429=%d http503=%d",
				i, n/len(origins), origin.served, origin.reads, origin.limited, origin.unavailable)
			if origin.reads == 0 {
				t.Errorf("no successful read for origin %d", i)
			}
		}
	}
	slices.Sort(latencies)
	count := len(latencies)
	percentile := func(p int) float64 {
		if count == 0 {
			return 0
		}
		return float64(latencies[(p*count-1)/100]) / float64(time.Millisecond)
	}
	rate := float64(count) / window.Seconds()
	t.Logf("F2_PEAK rtt_ms=%d workers=%d seconds=%.3f warmed=%d served=%d carried=%d started=%d reads=%d rps=%.3f p50_ms=%.3f p95_ms=%.3f p99_ms=%.3f http429=%d http503=%d other_errors=%d unfinished=%d invalid_outside=%d",
		rtt.Milliseconds(), n, window.Seconds(), warmed, served, carried, started, count, rate,
		percentile(50), percentile(95), percentile(99), limited, unavailable, other, unfinished, invalidOutside)
	if warmed != n || count == 0 || other+invalidOutside != 0 || carried > n || unfinished > n ||
		carried+started != count+limited+unavailable+other+unfinished {
		t.Fatal("incomplete warm-up, invalid read or inconsistent measurement")
	}
	return rate, limited+unavailable == 0 && served == n
}
