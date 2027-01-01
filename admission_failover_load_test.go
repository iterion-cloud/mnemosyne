//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type failoverRead struct {
	timingResult
	start  time.Time
	origin int
}

// Each lane owns one admission throughout. An in-flight read keeps its
// original destination. Only the next independent read can move to another A.
func startFailoverLoad(t *testing.T, nodes []*timingPair, readers []timingReader, down *atomic.Bool, failA bool) func(time.Time) {
	n := len(nodes)
	if n < 2 || len(readers) < n || down.Load() {
		t.Fatal("expected a healthy fleet and at least one reader per origin")
	}
	lanes := make([][]failoverRead, len(readers))
	ready := make(chan struct{}, len(readers))
	stop := make(chan struct{})
	var group sync.WaitGroup
	join := sync.OnceFunc(func() { close(stop); group.Wait() })
	t.Cleanup(join)
	ramp := time.Now()
	spread := max(100*time.Millisecond, nodes[0].rtt)
	for i, reader := range readers {
		group.Go(func() {
			time.Sleep(time.Until(ramp.Add(spread * time.Duration(i) / time.Duration(len(readers)))))
			warm := false
			for {
				select {
				case <-stop:
					return
				default:
				}
				start := time.Now()
				origin := i % n
				if failA && origin == n-1 && down.Load() {
					origin = (i / n) % (n - 1)
				}
				ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
				result := reader.request(ctx, nodes[origin])
				cancel()
				lanes[i] = append(lanes[i], failoverRead{result, start, origin})
				if result.code != 200 || !result.valid || result.interrupted {
					time.Sleep(50 * time.Millisecond)
				} else if !warm {
					warm = true
					ready <- struct{}{}
				}
			}
		})
	}
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	for i := range readers {
		select {
		case <-ready:
		case <-deadline.C:
			t.Fatalf("only %d of %d readers completed warm-up", i, len(readers))
		}
	}
	return func(at time.Time) {
		join()
		if at.IsZero() || !down.Load() {
			t.Fatal("missing failover")
		}
		checkFailoverFlow(t, lanes, n, failA, at)
	}
}

// Phase 0 completed before the switch, 1 straddled it, 2 started after it.
// Origin -1 is the fleet total. The first and last recovery times are the
// extrema of each reader's first phase-2 success, measured from the switch.
func checkFailoverFlow(t *testing.T, lanes [][]failoverRead, n int, failA bool, at time.Time) {
	type flow struct {
		workers, served, attempts, reads           int
		limited, unavailable, interrupted, invalid int
		first, last                                time.Duration
	}
	flows := make([][3]flow, n+1)
	for _, lane := range lanes {
		var seen, served [3]bool
		for _, r := range lane {
			phase := 1
			if r.end.Before(at) {
				phase = 0
			} else if r.start.After(at) {
				phase = 2
			}
			ok := r.valid && !r.interrupted && !r.end.Before(r.start)
			for _, index := range [...]int{r.origin, n} {
				f := &flows[index][phase]
				f.attempts++
				if !seen[phase] {
					f.workers++
				}
				switch {
				case ok && r.code == 200:
					f.reads++
					if !served[phase] {
						if phase == 2 {
							delay := r.end.Sub(at)
							if f.served == 0 || delay < f.first {
								f.first = delay
							}
							f.last = max(f.last, delay)
						}
						f.served++
					}
				case ok && r.code == 429:
					f.limited++
				case ok && r.code == 503:
					f.unavailable++
				case failA && r.origin == n-1 && r.interrupted && r.code == 0 && !r.end.Before(r.start):
					f.interrupted++
				default:
					f.invalid++
				}
			}
			seen[phase] = true
			if ok && r.code == 200 {
				served[phase] = true
			}
		}
	}
	for index, phases := range flows {
		origin := index
		if index == n {
			origin = -1
		}
		for phase, f := range phases {
			first, last := -1.0, -1.0
			if phase == 2 && f.served > 0 {
				first = float64(f.first) / float64(time.Millisecond)
				last = float64(f.last) / float64(time.Millisecond)
			}
			t.Logf("F2_FLOW origin=%d phase=%d workers=%d served=%d attempts=%d reads=%d http429=%d http503=%d interrupted=%d invalid=%d first_ms=%.3f last_ms=%.3f",
				origin, phase, f.workers, f.served, f.attempts, f.reads, f.limited, f.unavailable, f.interrupted, f.invalid, first, last)
		}
	}
	total := flows[n]
	if total[0].served != len(lanes) || total[2].served != len(lanes) {
		t.Error("each reader must succeed before the switch and on a new read after it")
	}
	for _, f := range total {
		if f.invalid != 0 {
			t.Error("invalid failover response or unexpected interruption")
		}
	}
}
