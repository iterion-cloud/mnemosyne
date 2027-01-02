//go:build unix

package mnemosyne

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

type observedLeaseReads struct {
	Tx
	lookups, pages int
	failKey        string
}

func (db *observedLeaseReads) Update(fn func(Tx) error) error { return fn(db) }

func (db *observedLeaseReads) Get(key string) ([]byte, error) {
	if strings.HasPrefix(key, managedPrefix) {
		db.lookups++
	}
	if key == db.failKey {
		return nil, registryUnavailable
	}
	return db.Tx.Get(key)
}

func (db *observedLeaseReads) Range(begin, end string, limit int) ([]Row, error) {
	if strings.HasPrefix(begin, memberPrefix) {
		db.pages++
		if limit != 256 {
			return nil, registryUnavailable
		}
	}
	return db.Tx.Range(begin, end, limit)
}

func TestOnboardingLeaseGrantReads(t *testing.T) {
	data := records{}
	db := &observedLeaseReads{Tx: data}
	setRole(data, "a", "writer", "write")
	if a, err := grants(db, "a"); err != nil || db.lookups != 0 || a.Spaces["writer"] != "write" {
		t.Fatal("write role needs no management lookup")
	}
	for i := range 257 {
		setRole(data, "a", fmt.Sprintf("r%03d", i), "read")
	}
	if a, err := grants(db, "a"); err != nil || db.lookups != 1 || len(a.Spaces) != 258 {
		t.Fatal("expected one management lookup across all grant pages")
	}
	// A retry must re-read the status. Only a pinned read survives among
	// the legacy automatic reads, even when the pin is on the second page.
	data[managedPrefix+"a"] = []byte("owner/project")
	data[manualPrefix+"a/r256"] = []byte("read")
	if a, err := grants(db, "a"); err != nil || db.lookups != 2 || len(a.Spaces) != 2 || a.Spaces["r256"] != "read" {
		t.Fatal("management state leaked between attempts or roles")
	}
	for _, key := range []string{managedPrefix + "a", manualPrefix + "a/r256"} {
		db.failKey = key
		if a, err := grants(db, "a"); err != registryUnavailable || len(a.Spaces) != 0 {
			t.Fatal("failed management lookup exposed a partial grant list")
		}
	}
}

func TestOnboardingLeaseMetricBatches(t *testing.T) {
	data := records{schemaKey: []byte(schema)}
	db := &observedLeaseReads{Tx: data}
	// Skip a large active space, then cross a full page of expired members
	// to reach the only remaining reader. The next space shares its prefix.
	for i := range 800 {
		data[fmt.Sprintf("%sa/%04d", memberPrefix, i)] = []byte("1")
	}
	for i := range 256 {
		data[fmt.Sprintf("%sb/%04d", memberPrefix, i)] = []byte("read@1")
	}
	data[memberPrefix+"b/0256"] = []byte("1")
	data[memberPrefix+"b0/a"] = []byte("1")
	data[memberPrefix+"c/a"] = []byte("read@1")
	scrape := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		Service{DB: db}.serveMetrics(w, httptest.NewRequest("GET", "/metrics", nil))
		return w
	}
	w := scrape()
	if w.Code != 200 || db.pages != 3 || db.lookups != 3 || strings.Count(w.Body.String(), "mnemosyne_space_bytes{") != 3 {
		t.Fatal("metrics failed to batch expired memberships or skip an active space")
	}
	for _, space := range []string{"a", "b", "b0"} {
		if !strings.Contains(w.Body.String(), `mnemosyne_space_bytes{space="`+space+`"}`) {
			t.Fatal("missing space in metrics")
		}
	}
	data[memberPrefix+"c/a"] = []byte("read@invalid")
	if w := scrape(); w.Code != 503 || strings.Contains(w.Body.String(), "mnemosyne_") {
		t.Fatal("invalid last membership exposed partial metrics")
	}
}
