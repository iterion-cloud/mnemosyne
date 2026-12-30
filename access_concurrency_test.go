package mnemosyne

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Pause only the transaction that staged the note, after the application
// callback has succeeded and before FoundationDB can commit its changes.
type stagedNote struct {
	Tx
	key     string
	written bool
}

func (tx *stagedNote) Put(k string, v []byte) {
	tx.Tx.Put(k, v)
	if k == tx.key {
		tx.written = true
	}
}

type pauseBeforeCommit struct {
	Store
	key             string
	ctx             context.Context
	staged, release chan struct{}
}

func (db pauseBeforeCommit) Update(fn func(Tx) error) error {
	return db.Store.Update(func(tx Tx) error {
		note := &stagedNote{Tx: tx, key: db.key}
		if err := fn(note); err != nil || !note.written {
			return err
		}
		select {
		case <-db.release: // A retry must be able to finish.
			return nil
		default:
			close(db.staged)
		}
		select {
		case <-db.release:
			return nil
		case <-db.ctx.Done():
			return db.ctx.Err()
		}
	})
}

func TestRevokeDuringWrite(t *testing.T) {
	db := testStore(t)
	id, space, token := rand.Text(), rand.Text(), rand.Text()+rand.Text()
	admin := func(args ...string) {
		t.Helper()
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
		if err := RunAdmin(db, args, strings.NewReader(digest)); err != nil {
			t.Fatalf("admin command %s failed", args[0])
		}
	}
	admin("init")
	admin("agent", "add", id, "--digest-file", "-")
	admin("grant", id, space, "write")
	admin("grant", id, space+"-other", "read")

	write := func(store Store, op string) int {
		in := Input{Action: "append", Space: space, Page: "p", Block: "b", Op: op, Text: "test"}
		r := httptest.NewRequest("POST", "/v1/knowledge", bytes.NewReader(pack(in)))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		Service{DB: store}.Handler().ServeHTTP(w, r)
		return w.Code
	}
	if status := write(db, "seed"); status != 200 {
		t.Fatalf("seed returned %d", status)
	}
	// Compare the entire space, including the op ledger, index and both event streams.
	snapshot := func() (rows []Row) {
		t.Helper()
		begin, end := subtree(spaceRoot(space), "")
		err := db.Update(func(tx Tx) error {
			var err error
			rows, err = tx.Range(begin, end, 16)
			return err
		})
		if err != nil || len(rows) == 0 || len(rows) == 16 {
			t.Fatal("could not capture the complete test space")
		}
		return rows
	}
	before := snapshot()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	gate := pauseBeforeCommit{
		Store: db, ctx: ctx, key: spaceRoot(space) + "current/" + noteKey("p", "b"),
		staged: make(chan struct{}), release: make(chan struct{}),
	}
	done := make(chan int, 1)
	go func() { done <- write(gate, "race") }()
	select {
	case status := <-done:
		t.Fatalf("write returned %d before staging", status)
	case <-ctx.Done():
		t.Fatal("timeout waiting for write")
	case <-gate.staged:
	}
	admin("revoke", id, space)
	close(gate.release)
	select {
	case <-ctx.Done():
		t.Fatal("timeout waiting for retry")
	case status := <-done:
		if status != 403 {
			t.Fatalf("write after revocation returned %d", status)
		}
	}
	if !reflect.DeepEqual(before, snapshot()) {
		t.Fatal("a refused write changed the space")
	}
}
