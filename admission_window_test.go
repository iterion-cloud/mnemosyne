//go:build unix

package mnemosyne

import (
	"testing"
	"testing/synctest"
	"time"
)

// Delay the return from a committed transaction, without extending the
// lifetime of the transaction itself. Only the receipt marks an F2 read.
type observedReadStore struct {
	Store
	receiptKey                           string
	afterAuth, beforeCommit, afterCommit func()
}

func (db observedReadStore) Update(fn func(Tx) error) error {
	var staged bool
	err := db.Store.Update(func(tx Tx) error {
		tr := &stagedNote{Tx: tx, key: db.receiptKey}
		if err := fn(tr); err != nil {
			return err
		}
		staged = tr.written
		if staged && db.beforeCommit != nil {
			db.beforeCommit()
		}
		return nil
	})
	if err == nil {
		if staged && db.afterCommit != nil {
			db.afterCommit()
		}
		if !staged && db.afterAuth != nil {
			db.afterAuth()
		}
	}
	return err
}

func TestAdmissionWindowBoundary(t *testing.T) {
	testAdmissionBoundary(t, 0)
}

func TestAdmissionWindowAfterQueue(t *testing.T) {
	testAdmissionBoundary(t, 3*time.Second)
}

func testAdmissionBoundary(t *testing.T, queue time.Duration) {
	t.Helper()
	// Use a literal five seconds so a change to the production constant
	// cannot silently move the contractual boundary in this test.
	const window = 5 * time.Second
	for _, side := range []string{"A", "B"} {
		for _, delta := range []time.Duration{-time.Nanosecond, 0, time.Nanosecond} {
			t.Run(side+"/"+delta.String(), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					x := setupPair(t)
					f2Note(t, x.a.Service, "local-a", "", "value")
					origin := x.a.DB
					withdraw := origin
					if side == "B" {
						withdraw = x.b.DB
					}
					x.a.DB = observedReadStore{Store: origin, receiptKey: receiptPrefix + x.g.ID, afterCommit: func() {
						f2Admin(t, withdraw, "", "federation", "withdraw", x.g.ID)
						time.Sleep(window + delta)
					}}
					gate := newReadGate()
					h := x.a.handlerWithGate(gate)
					if queue > 0 {
						occupyRouteGate(t, gate)
						time.AfterFunc(queue, gate.release)
					}
					start := time.Now()
					w := queryF2(h, x.g, "visit", f2Read())
					want := 503
					if delta < 0 {
						want = 200
					}
					if age := time.Since(start) - queue; age != window+delta || w.Code != want || (w.Body.Len() > 0) != (want == 200) {
						t.Fatalf("age=%v status=%d bytes=%d", age, w.Code, w.Body.Len())
					}
					if fresh := queryF2(h, x.g, "visit", f2Read()); fresh.Code != 403 || fresh.Body.Len() != 0 {
						t.Fatal("new read did not observe withdrawal")
					}
				})
			})
		}
	}
}
