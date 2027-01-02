//go:build unix

package mnemosyne

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type pausedStatusStore struct {
	Store
	afterCheck func()
	result     error
}

func (db *pausedStatusStore) Update(fn func(Tx) error) error {
	db.result = db.Store.Update(func(tx Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		db.afterCheck()
		return nil
	})
	return db.result
}

func TestAdmissionStatusCanceledDuringFDBCheck(t *testing.T) {
	db := testStore(t)
	var id [16]byte
	rand.Read(id[:])
	g := fdbAgreement(fmt.Sprintf("%x", id), rand.Text(), time.Now())
	// Keep the shared test database's epoch when it acts as the sponsor.
	g.Origin, g.Sponsor = g.Sponsor, g.Origin
	g.Subject = rand.Text()
	s := testService(t, db, map[[32]byte]Actor{
		sha256.Sum256([]byte(rand.Text() + rand.Text())): {ID: g.Subject},
	})
	f2Admin(t, db, "", "federation", "epoch", "-", g.Sponsor)
	f2Admin(t, db, string(pack(g)), "federation", "sponsor", "-")

	checked, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	paused := &pausedStatusStore{Store: db, afterCheck: sync.OnceFunc(func() {
		close(checked)
		<-release
	})}
	s.DB = paused
	token := rand.Text() + rand.Text()
	f := federated{s, &peers{
		origin: g.Sponsor, witness: f2File(t, []byte(g.Sponsor)),
		callers: map[string][32]byte{g.Origin: sha256.Sum256([]byte(token))},
	}}
	gate := newStatusGate()
	var local localBudget
	h := f.limit(func(w http.ResponseWriter, r *http.Request, budget localBudget) error {
		local = budget
		return f.status(w, r, budget)
	}, gate)
	checkSlots := func(active int) {
		t.Helper()
		checkRouteGate(t, gate, active, 0)
		if len(local.work) != active || len(local.initial) != 0 {
			t.Fatalf("local slots in use: work=%d initial=%d, want %d and 0", len(local.work), len(local.initial), active)
		}
	}
	send := func(ctx context.Context) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(ctx, "POST", statusPath, bytes.NewReader(pack(newCheck(g))))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	ctx, stop := context.WithTimeout(t.Context(), 15*time.Second)
	defer stop()
	request, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- send(request) }()
	select {
	case w := <-done:
		t.Fatalf("status returned %d before validating the agreement", w.Code)
	case <-ctx.Done():
		t.Fatal("timeout waiting for the status transaction")
	case <-checked:
	}
	cancel()
	f2Admin(t, db, "", "federation", "withdraw", g.ID)
	checkSlots(1)
	unblock()
	select {
	case <-ctx.Done():
		t.Fatal("timeout waiting for the canceled status request")
	case w := <-done:
		// A read-only transaction need not retry. Cancellation must suppress
		// its approval. A retry may instead have observed the withdrawal.
		switch paused.result {
		case nil:
			checkGateRefusal(t, w, 503)
		case admissionDenied:
			checkGateRefusal(t, w, 403)
		default:
			t.Fatal("unexpected FoundationDB status error")
		}
	}
	checkSlots(0)
	checkGateRefusal(t, send(ctx), 403)
	checkSlots(0)
}
