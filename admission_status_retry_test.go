//go:build unix

package mnemosyne

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestAdmissionStatusRetry(t *testing.T) {
	for _, change := range []string{"expiry", "withdrawal", "unchanged"} {
		t.Run(change, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x := setupPair(t)
				db := x.b.DB
				end, ok := x.g.expiry()
				if !ok {
					t.Fatal("invalid fixture agreement")
				}
				if change == "expiry" {
					time.Sleep(time.Until(end) - time.Millisecond)
				}
				approved := 0
				x.b.DB = retryAfterCommit{
					Store: observedReadStore{Store: db, afterAuth: func() { approved++ }},
					intervene: func() {
						if approved != 1 {
							t.Fatal("expected approval on the first attempt")
						}
						time.Sleep(time.Millisecond)
						if change == "withdrawal" {
							f2Admin(t, db, "", "federation", "withdraw", x.g.ID)
						}
					},
				}
				w := httptest.NewRecorder()
				x.b.handler().ServeHTTP(w, x.statusProbe())
				if change == "unchanged" {
					var p permission
					if approved != 2 || w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil ||
						p.Decision != "allow" || p.At != time.Now().UTC().Format(time.RFC3339Nano) {
						t.Fatal("approval must be dated by the successful retry")
					}
					return
				}
				// Expiry must be seen inside the retry (403). Waiting for the
				// final check before writing the reply would only yield 503.
				checkGateRefusal(t, w, 403)
				if approved != 1 {
					t.Fatal("retry approved an expired or withdrawn agreement")
				}
			})
		})
	}
}

type statusReadFault struct {
	Tx
	key string
}

func (db statusReadFault) Update(fn func(Tx) error) error { return fn(db) }

func (db statusReadFault) Get(key string) ([]byte, error) {
	if key == db.key {
		return nil, errors.New("fixture read failure")
	}
	return db.Tx.Get(key)
}

func TestAdmissionStatusInvalidIDPrecedence(t *testing.T) {
	x := setupPair(t)
	x.g.ID = "invalid"
	db := x.b.DB.(*memory)
	check := func(store Store, want int) {
		t.Helper()
		b := x.b
		b.DB = store
		w := httptest.NewRecorder()
		b.handler().ServeHTTP(w, x.statusProbe())
		checkGateRefusal(t, w, want)
	}
	check(db, 403)
	check(statusReadFault{db.data, decisionPrefix + x.g.ID}, 403)
	for _, key := range []string{schemaKey, epochKey, epochPrefix + x.g.Sponsor} {
		check(statusReadFault{db.data, key}, 503)
	}
	delete(db.data, schemaKey)
	check(db, 503)
}

func TestAdmissionStatusStoredAgreement(t *testing.T) {
	x := setupPair(t)
	h := x.b.handler()
	data := x.b.DB.(*memory).data
	key := decisionPrefix + x.g.ID
	row := data[key]
	// Whitespace is valid in a stored agreement even if pack never emits it.
	data[key] = append(append(row[:32:32], '\n'), row[32:]...)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, x.statusProbe())
	var p permission
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil || p.Decision != "allow" || p.Check.Agreement != x.g {
		t.Fatal("equivalent stored agreement was rejected")
	}
	x.g.Space = "other"
	for _, stored := range [][]byte{data[key], row} {
		data[key] = stored
		w := httptest.NewRecorder()
		h.ServeHTTP(w, x.statusProbe())
		checkGateRefusal(t, w, 403)
	}
}
