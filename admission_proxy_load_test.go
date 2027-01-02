//go:build federation && linux && go1.26

package mnemosyne

import (
	"context"
	"math/rand/v2"
	"net/http/httptrace"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type proxyRead struct {
	timingResult
	start    time.Time
	timedOut bool
}

// Server-side counters include warm-up, probes and drain, unlike the
// fixed client measurement interval. A killed process cannot report them.
type proxyQueueStats struct {
	gate     *admissionGate
	admitted atomic.Int64
	mu       sync.Mutex
	exits    [4]int
	wait     []time.Duration
}

func (s *proxyQueueStats) observe(ctx context.Context, why admissionExit, elapsed time.Duration) {
	if a := tracedAttempt(ctx); a != nil {
		a.gate(why, elapsed)
	}
	if why == admittedAfterWait || why == admittedImmediately {
		s.admitted.Add(1)
	}
	if why == admittedImmediately {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.exits[why]++
	if why == admittedAfterWait {
		s.wait = append(s.wait, elapsed)
	}
}

func (s *proxyQueueStats) report(t *testing.T, origin int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	slices.Sort(s.wait)
	var p95, longest time.Duration
	if n := len(s.wait); n > 0 {
		p95, longest = s.wait[(95*n-1)/100], s.wait[n-1]
	}
	t.Logf("F2_LB_QUEUE origin=%d granted=%d full=%d expired=%d canceled=%d p95_ms=%.3f max_ms=%.3f", origin, s.exits[admittedAfterWait], s.exits[admissionFull], s.exits[admissionExpired], s.exits[admissionCanceled], crashMS(p95), crashMS(longest))
}

type proxyLoad struct {
	entry    *timingPair
	readers  []timingReader
	lanes    [][]proxyRead
	launched int
	begin    time.Time
	done     chan struct{}
	group    sync.WaitGroup
	join     func()
}

// Keep eight readers per replica in reserve until the probes are in place.
// Every reader uses the same proxy before and after the crash.
func startProxyLoad(t *testing.T, entry *timingPair, readers []timingReader) *proxyLoad {
	if len(readers) == 0 || len(readers)%proxyReadersPerReplica != 0 {
		t.Fatal("expected 64 readers per replica")
	}
	p := &proxyLoad{
		entry: entry, readers: readers, lanes: make([][]proxyRead, len(readers)),
		done: make(chan struct{}), begin: time.Now(),
	}
	p.join = sync.OnceFunc(func() { close(p.done); p.group.Wait() })
	t.Cleanup(p.join)
	p.launch(t, len(readers)/proxyReadersPerReplica*(proxyReadersPerReplica-8))
	return p
}

func (p *proxyLoad) full(t *testing.T) {
	p.launch(t, len(p.readers))
}

func (p *proxyLoad) launch(t *testing.T, target int) {
	count := target - p.launched
	ready := make(chan struct{}, count)
	for i := p.launched; i < target; i++ {
		p.group.Go(func() {
			// GetConn also fires on reused connections. Wait for the first
			// request to reach the HTTP transport, without waiting for a reply.
			started := sync.OnceFunc(func() { ready <- struct{}{} })
			for {
				select {
				case <-p.done:
					return
				default:
				}
				ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
				if len(p.lanes[i]) == 0 {
					ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GetConn: func(string) { started() }})
				}
				start := time.Now()
				result := p.readers[i].request(ctx, p.entry)
				timedOut := result.interrupted && ctx.Err() == context.DeadlineExceeded
				cancel()
				if result.end.IsZero() {
					// A partial response is invalid. Keep its actual phase.
					result = timingResult{end: time.Now()}
				}
				p.lanes[i] = append(p.lanes[i], proxyRead{result, start, timedOut})
				if result.code != 200 || !result.valid {
					time.Sleep(60*time.Millisecond + rand.N(60*time.Millisecond))
				}
			}
		})
	}
	p.launched = target
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for i := range count {
		select {
		case <-ready:
		case <-deadline.C:
			t.Fatalf("only %d of %d additional proxy readers started", i, count)
		}
	}
}

// Stop scheduling, then drain and validate every outstanding response.
// The drain contributes neither throughput nor recovery observations.
func (p *proxyLoad) stop(t *testing.T, kill time.Time) {
	end := time.Now()
	p.join()
	if p.launched != len(p.readers) || !kill.After(p.begin) || !kill.Before(end) {
		t.Fatal("missing full load or invalid proxy failure interval")
	}
	type flow struct {
		reads, limited, unavailable, transport, invalid, unfinished int
	}
	var before, cross, after flow
	const interval = 2 * time.Second
	window := end.Sub(kill)
	bins := make([]int, window/interval+1)
	var resumed []time.Duration
	var counts []int
	var maxGap time.Duration
	var deadlines int
	for _, lane := range p.lanes {
		recovered := false
		last := kill
		reads := 0
		for _, r := range lane {
			f := &after
			if r.end.Before(kill) {
				f = &before
			} else if !r.start.After(kill) {
				f = &cross
			}
			transport := r.interrupted && r.code == 0
			valid := !r.interrupted && r.valid && (r.code == 200 || r.code == 429 || r.code == 503)
			switch {
			case r.end.Before(r.start) || !transport && !valid:
				f.invalid++
			case !r.start.Before(end):
				continue
			case !r.end.Before(end):
				f.unfinished++
			case transport:
				f.transport++
				if f != &before && r.timedOut {
					deadlines++
				}
			case r.code == 429:
				f.limited++
			case r.code == 503:
				f.unavailable++
			default:
				f.reads++
				if f != &before {
					bins[r.end.Sub(kill)/interval]++
				}
				if f == &after {
					reads++
					maxGap = max(maxGap, r.end.Sub(last))
					last = r.end
					if !recovered {
						resumed = append(resumed, r.end.Sub(kill))
						recovered = true
					}
				}
			}
		}
		counts = append(counts, reads)
		maxGap = max(maxGap, end.Sub(last))
	}
	slices.Sort(counts)
	t.Logf("F2_LB_FAIR min_reads=%d p50_reads=%d max_reads=%d gap_ms=%.3f client_timeouts=%d", counts[0], counts[(len(counts)-1)/2], counts[len(counts)-1], crashMS(maxGap), deadlines)
	// Cross and after are disjoint contributions to the same post-kill rate.
	report := func(phase string, f flow, d time.Duration) {
		attempts := f.reads + f.limited + f.unavailable + f.transport + f.invalid + f.unfinished
		t.Logf("F2_LB_FLOW phase=%s seconds=%.6f attempts=%d reads=%d rps=%.3f http429=%d http503=%d transport=%d invalid=%d unfinished=%d",
			phase, d.Seconds(), attempts, f.reads, float64(f.reads)/d.Seconds(), f.limited, f.unavailable, f.transport, f.invalid, f.unfinished)
	}
	report("before", before, kill.Sub(p.begin))
	report("cross", cross, window)
	report("after", after, window)
	for i, count := range bins {
		offset := time.Duration(i) * interval
		if d := window - offset; d >= interval {
			t.Logf("F2_LB_SLOT from_ms=%d seconds=2 reads=%d rps=%.3f", offset.Milliseconds(), count, float64(count)/interval.Seconds())
		} else if d > 0 {
			t.Logf("F2_LB_TAIL from_ms=%d seconds=%.6f reads=%d", offset.Milliseconds(), d.Seconds(), count)
		}
	}
	// Percentiles describe only the observed first successes. Readers still
	// waiting for a new successful read at the cutoff are right-censored.
	slices.Sort(resumed)
	percentile := func(p int) float64 {
		if len(resumed) == 0 {
			return -1
		}
		return float64(resumed[max(0, (len(resumed)*p-1)/100)]) / float64(time.Millisecond)
	}
	t.Logf("F2_LB_RESUME n=%d resumed=%d censored=%d min_ms=%.3f p50_ms=%.3f p95_ms=%.3f max_ms=%.3f",
		len(p.readers), len(resumed), len(p.readers)-len(resumed), percentile(0), percentile(50), percentile(95), percentile(100))
	if before.invalid+cross.invalid+after.invalid != 0 {
		t.Error("invalid proxy response or unexpected HTTP status")
	}
}

// Sample surviving origins between process exit and the end of the load
// window. A full gate with actual waiters proves contention after failover.
func monitorAdmissions(t *testing.T, nodes []*timingPair, requireSaturation bool) func() {
	type occupancy struct {
		initial                                    int64
		saturated, peakActive, peakWait, peakTotal int
	}
	stats := make([]occupancy, len(nodes))
	for i, node := range nodes {
		stats[i].initial = node.queue.admitted.Load()
	}
	stop, done := make(chan struct{}), make(chan struct{})
	var samples int
	go func() {
		defer close(done)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				samples++
				for i, node := range nodes {
					g := node.queue.gate
					g.mu.Lock()
					active, waiting := g.active, g.waiting.Len()
					g.mu.Unlock()
					o := &stats[i]
					o.peakActive = max(o.peakActive, active)
					o.peakWait = max(o.peakWait, waiting)
					o.peakTotal = max(o.peakTotal, active+waiting)
					if active == g.maxActive && waiting > 0 {
						o.saturated++
					}
				}
			}
		}
	}()
	halt := sync.OnceFunc(func() { close(stop); <-done })
	t.Cleanup(halt)
	return func() {
		halt()
		for i, node := range nodes {
			o := stats[i]
			admitted := node.queue.admitted.Load() - o.initial
			t.Logf("F2_LB_OCCUPANCY origin=%d samples=%d saturated=%d peak_active=%d peak_wait=%d peak_total=%d admitted=%d", i, samples, o.saturated, o.peakActive, o.peakWait, o.peakTotal, admitted)
			if samples == 0 || admitted == 0 || o.peakActive > 112 || o.peakWait > 112 || o.peakTotal > 224 || (requireSaturation && o.saturated == 0) {
				t.Errorf("unexpected admission occupancy on A%d", i)
			}
		}
	}
}
