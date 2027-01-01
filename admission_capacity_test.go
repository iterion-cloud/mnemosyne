//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

// Identical open-loop arrivals for the reference and the candidate. A quick
// refusal cannot buy another attempt. Count late answers outside goodput.
func TestF2Capacity(t *testing.T) {
	mode := os.Getenv("TEST_F2_CAPACITY")
	if mode != "yes" && mode != "reference" {
		t.Skip("requires two isolated FDB fixtures")
	}
	a, b := timingStores(t)
	for _, delay := range []int{400, 2400} {
		for _, n := range []int{12, 48} {
			t.Run(fmt.Sprintf("RTT%d/N%d", delay, n), func(t *testing.T) {
				sites := newTimingPair(t, a, b, time.Duration(delay)*time.Millisecond)
				readers := make([]timingReader, n)
				for i := range readers {
					readers[i] = newTimingReader(t, a, b)
				}
				const waves = 8
				period := sites.rtt + 600*time.Millisecond
				duration := waves * period
				type sample struct {
					timingResult
					start, finish time.Time
				}
				out := make(chan sample, n*waves)
				start := time.Now()
				for i := range waves {
					scheduled := start.Add(time.Duration(i) * period)
					time.Sleep(time.Until(scheduled))
					for _, reader := range readers {
						go func() {
							ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
							defer cancel()
							begin := time.Now()
							result := reader.request(ctx, sites)
							out <- sample{result, begin, time.Now()}
						}()
					}
				}
				end := start.Add(duration)
				time.Sleep(time.Until(end))
				var latencies []time.Duration
				var limited, unavailable, bad, unfinished int
				for range n * waves {
					s := <-out
					if s.finish.After(end) {
						unfinished++
						continue
					}
					switch {
					case !s.valid:
						bad++
					case s.code == 200:
						latencies = append(latencies, s.end.Sub(s.start))
					case s.code == 429:
						limited++
					case s.code == 503:
						unavailable++
					default:
						bad++
					}
				}
				slices.Sort(latencies)
				count := len(latencies)
				var p95 time.Duration
				if count != 0 {
					p95 = latencies[(count*95-1)/100]
				}
				t.Logf("F2_CAPACITY rtt_ms=%d workers=%d seconds=%.3f attempts=%d offered_rps=%.3f reads=%d rps=%.3f p95_ms=%.3f http429=%d http503=%d other_errors=%d unfinished=%d", delay, n, duration.Seconds(), waves*n, float64(waves*n)/duration.Seconds(), count, float64(count)/duration.Seconds(), float64(p95)/float64(time.Millisecond), limited, unavailable, bad, unfinished)
				if bad+unfinished+unavailable != 0 || count == 0 || (mode != "reference" || n == 12) && limited != 0 {
					t.Fatal("unexpected burst response or incomplete measurement")
				}
			})
		}
	}
}
