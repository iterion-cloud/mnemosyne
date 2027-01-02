package mnemosyne

import (
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func previousReadGate() *admissionGate {
	return &admissionGate{maxActive: 96, maxWaiting: 128, maxWait: 3500 * time.Millisecond}
}

// Model a skewed split between replicas, then send all readers to either
// survivor. Routing is fixed, independent of how fast a gate refuses work.
func TestAdmissionReadBursts(t *testing.T) {
	for _, n := range []int{216, 256} {
		for _, work := range []time.Duration{10 * time.Millisecond, 2400 * time.Millisecond, 4 * time.Second} {
			for _, old := range []int{3 * n / 4, n / 4, n, 0} {
				t.Run(fmt.Sprintf("%d/%v/previous=%d", n, work, old), func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						testReadBursts(t, old, n-old, work)
					})
				})
			}
		}
	}
}

func testReadBursts(t *testing.T, previous, current int, work time.Duration) {
	gates := []*admissionGate{previousReadGate(), newReadGate()}
	type counts struct{ admitted, expired, full int }
	const rounds = 3
	hits := make([]int, previous+current)
	start := time.Now()
	for round := range rounds {
		time.Sleep(time.Until(start.Add(time.Duration(round) * 5 * time.Second)))
		var group sync.WaitGroup
		results := make([]counts, len(hits))
		for id := range hits {
			g := gates[0]
			if id >= previous {
				g = gates[1]
			}
			group.Go(func() {
				before := time.Now()
				if g.acquire(t.Context()) {
					hits[id]++
					results[id].admitted++
					time.Sleep(work)
					g.release()
					return
				}
				switch wait := time.Since(before); wait {
				case 0:
					results[id].full++
				case 3500 * time.Millisecond:
					results[id].expired++
				default:
					t.Errorf("reader %d refused after %v", id, wait)
				}
			})
			// Same arrival time, same readers first in every round.
			synctest.Wait()
		}
		group.Wait()
		offset := 0
		for i, n := range []int{previous, current} {
			held := min(n, 224)
			active := []int{96, 112}[i]
			served := held
			switch work {
			case 2400 * time.Millisecond:
				// The third wave would start at 4.8 s, after expiry.
				served = min(held, 2*active)
			case 4 * time.Second:
				// Every waiter expires before the first slot is released.
				served = min(held, active)
			}
			var got counts
			for j, r := range results[offset : offset+n] {
				got.admitted += r.admitted
				got.expired += r.expired
				got.full += r.full
				// The first served readers win every time. The rest never enter.
				want := 0
				if j < served {
					want = round + 1
				}
				if hits[offset+j] != want {
					t.Fatalf("reader %d served %d times, want %d", offset+j, hits[offset+j], want)
				}
			}
			want := counts{served, held - served, n - held}
			if got != want || gates[i].active != 0 || gates[i].waiting.Len() != 0 {
				t.Fatalf("round %d replica %d: got %+v, want %+v and drained gate", round, i, got, want)
			}
			offset += n
		}
	}
}
