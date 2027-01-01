package mnemosyne

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fdbAgreement(id, space string, at time.Time) agreement {
	return agreement{
		ID: id, Origin: strings.Repeat("a", 32), Sponsor: strings.Repeat("b", 32),
		Subject: "reader", Space: space, Role: "read",
		Expires: at.UTC().Add(time.Hour).Format(time.RFC3339),
	}
}

func acceptFDBAgreement(t *testing.T, db Store, g agreement, digest [32]byte) {
	t.Helper()
	// Replaying the same first epoch is safe across -count passes.
	if err := RunAdmin(db, []string{"federation", "epoch", "-", g.Origin}, nil); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/agreement.json"
	if err := os.WriteFile(path, pack(g), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"federation", "accept", path, "--digest-file", "-"}
	if err := RunAdmin(db, args, strings.NewReader(fmt.Sprintf("%x", digest))); err != nil {
		t.Fatal(err)
	}
}

func TestWithdrawDuringFederatedRead(t *testing.T) {
	db := testStore(t)
	var id [16]byte
	rand.Read(id[:])
	g := fdbAgreement(fmt.Sprintf("%x", id), rand.Text(), time.Now())
	writer := desk{t: t, s: testService(t, db, nil), space: g.Space}
	revision := writer.note("p", "b", "test")
	digest := sha256.Sum256([]byte(rand.Text() + rand.Text()))
	acceptFDBAgreement(t, db, g, digest)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	expires, _ := g.expiry()
	read := func(store Store) (Result, error) {
		f := federated{Service{DB: store}, &peers{origin: g.Origin}}
		d := readDecision{check: newCheck(g), digest: digest, start: time.Now(), expires: expires}
		return f.read(ctx, d, Input{Action: "read", Space: g.Space, Page: "p", Block: "b"})
	}
	if out, err := read(db); err != nil || out.Current == nil || out.Current.ID != revision {
		t.Fatal("federated read failed before withdrawal")
	}

	gate := pauseBeforeCommit{
		Store: db, ctx: ctx, key: receiptPrefix + g.ID,
		staged: make(chan struct{}), release: make(chan struct{}),
	}
	type answer struct {
		result Result
		err    error
	}
	done := make(chan answer, 1)
	go func() {
		result, err := read(gate)
		done <- answer{result, err}
	}()
	select {
	case <-done:
		t.Fatal("read returned before staging its receipt")
	case <-ctx.Done():
		t.Fatal("timeout waiting for the receipt")
	case <-gate.staged:
	}
	if err := RunAdmin(db, []string{"federation", "withdraw", g.ID}, nil); err != nil {
		t.Fatal(err)
	}
	close(gate.release)
	select {
	case <-ctx.Done():
		t.Fatal("timeout waiting for read retry")
	case got := <-done:
		if status, _ := explain(got.err); status != 403 || !reflect.DeepEqual(got.result, Result{}) {
			t.Fatalf("expected 403 with no data after withdrawal, got status %d", status)
		}
	}
}

func recoveryAdmission(t *testing.T, db Store, phase string, written time.Time) {
	t.Helper()
	// Derive the exact expiry from a timestamp present in both databases.
	g := fdbAgreement(strings.Repeat("c", 32), "drill", written)
	digest := sha256.Sum256([]byte("drill-federated-reader"))
	next := strings.Repeat("d", 32)
	check := func(witness string, want agreement, wantErr error) {
		t.Helper()
		var got agreement
		err := db.Update(func(tx Tx) error {
			var err error
			got, err = accepted(tx, witness, g.ID, digest, time.Now().UTC())
			return err
		})
		if err != wantErr || got != want {
			t.Fatal("unexpected admission or epoch after registry check")
		}
	}
	if phase == "seed" {
		acceptFDBAgreement(t, db, g, digest)
		check(g.Origin, g, nil)
		return
	}

	// Traffic is isolated. The advanced external witness must fail closed
	// even though the backup still contains the original, live admission.
	check(next, agreement{}, registryUnavailable)
	check(g.Origin, g, nil)
	if err := RunAdmin(db, []string{"federation", "epoch", g.Origin, next}, nil); err != nil {
		t.Fatal(err)
	}
	check(g.Origin, agreement{}, registryUnavailable)
	check(next, agreement{}, admissionDenied)
}
