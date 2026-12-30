package mnemosyne

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func testDigest(token string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(token))) }

// Exercise the same handlers before, during and after the switch. No fixture
// ever needs a production policy, token or note.
func TestMigrateInPlace(t *testing.T) {
	db := &memory{data: records{}}
	s := Service{DB: db}
	h := s.Handler()
	op := Input{Action: "append", Space: "one", Page: "p", Block: "b", Text: "before migration", Op: "first"}
	original, err := s.doAs(Actor{"original", map[string]string{"one": "write"}}, op)
	if err != nil {
		t.Fatal(err)
	}
	post := func(status int, in Input, tokens ...string) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/knowledge", bytes.NewReader(pack(in)))
		for _, token := range tokens {
			r.Header.Add("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("HTTP %d, want %d", w.Code, status)
		}
		return w.Body.String()
	}
	ready := func(status int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
		if w.Code != status {
			t.Fatalf("readiness %d, want %d", w.Code, status)
		}
	}
	admin := func(input string, args ...string) {
		t.Helper()
		if err := RunAdmin(db, args, strings.NewReader(input)); err != nil {
			t.Fatal(err)
		}
	}
	policy := fmt.Sprintf(`[{"ID":"original","Spaces":{"one":"write","two":"read"},"Digest":"%s"},{"ID":"reader","Spaces":{"one":"read","private":"write"},"Digest":"%s"}]`, strings.ToUpper(testDigest("before")), testDigest("reader"))
	path := t.TempDir() + "/agents.json"
	if err := os.WriteFile(path, []byte(policy), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTS_FILE", path)
	ready(503)
	post(503, op, "before")
	admin("", "migrate", "--agents-file", path)
	ready(204)
	post(401, op)
	post(401, op, "")
	post(401, op, "before", "reader")
	post(401, op, "unknown")
	if body := post(200, op, "before"); body != string(pack(original)) {
		t.Fatal("pre-migration op was not replayed exactly")
	}
	post(403, op, "reader")
	op.Space = "two"
	post(403, op, "before")
	op.Space = "private"
	if body := post(403, op, "before"); !strings.Contains(body, "one, two") || strings.Contains(body, "private") {
		t.Fatal("wrong space list")
	}
	op.Space = "one"
	op.Text = "changed"
	post(409, op, "before")
	op.Action, op.Op, op.Base = "replace", "second", "stale"
	post(409, op, "before")
	admin("", "revoke", "original", "one")
	admin("", "agent", "disable", "reader")
	before := maps.Clone(db.data)
	admin(policy, "migrate", "--agents-file", "-")
	admin("", "init")
	if !maps.EqualFunc(before, db.data, bytes.Equal) {
		t.Fatal("bootstrap replay changed the registry")
	}
	post(403, op, "before")
	post(401, op, "reader")
	admin("", "grant", "original", "one", "read")
	history := Input{Action: "history", Space: "one", Page: "p", Block: "b"}
	if body := post(200, history, "before"); strings.Count(body, `"author":"original"`) != 1 || !strings.Contains(body, original.Events[0].ID) || strings.Contains(body, "changed") {
		t.Fatal("migration or refusal altered history")
	}
	admin("", "grant", "original", "one", "write")
	admin(testDigest("after")+"\n", "agent", "rotate", "original", "--digest-file", "-")
	post(401, history, "before")
	op.Base = original.Events[0].ID
	if !strings.Contains(post(200, op, "after"), `"author":"original"`) {
		t.Fatal("rotation changed the author")
	}
	// Later requests have no dependency on the policy or its mount.
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	post(200, history, "after")
	ready(204)
}

func TestAdminRefusals(t *testing.T) {
	db := &memory{data: records{}}
	one, two := testDigest("synthetic-one"), testDigest("synthetic-two")
	deny := func(input string, args ...string) {
		t.Helper()
		before := maps.Clone(db.data)
		err := RunAdmin(db, args, strings.NewReader(input))
		if err == nil || strings.Contains(err.Error(), one) || strings.Contains(err.Error(), two) || strings.Contains(err.Error(), "sensitive-fixture") {
			t.Fatal("expected a safe refusal")
		}
		if !maps.EqualFunc(before, db.data, bytes.Equal) {
			t.Fatal("refusal changed the database")
		}
	}
	entry := `{"ID":"a","Spaces":{"a":"read"},"Digest":"` + one + `"}`
	for _, data := range []string{"[]", "null", "[" + entry + "]{}", "[" + entry + ",{}]", "[" + entry + "," + strings.Replace(entry, one, two, 1) + "]", "[" + entry + "," + strings.Replace(entry, `"ID":"a"`, `"ID":"b"`, 1) + "]", "[" + strings.Replace(entry, "read", "owner", 1) + "]", "[" + strings.Replace(entry, "Digest", "sensitive-fixture", 1) + "]"} {
		deny(data, "migrate", "--agents-file", "-")
	}
	deny(one, "agent", "add", "a", "--digest-file", "-")
	if err := RunAdmin(db, []string{"init"}, nil); err != nil {
		t.Fatal(err)
	}
	deny("["+entry+"]", "migrate", "--agents-file", "-")
	deny("sensitive-fixture", "agent", "add", "a", "--digest-file", "-")
	deny("", "agent", "add", "a", "--digest-file", "/nonexistent/sensitive-fixture")
	deny(one, "agent", "add", "a/b", "--digest-file", "-")
	deny("", "grant", "a", "demo", "write")
	deny("", "revoke", "a", "demo")
	deny(one, "agent", "rotate", "a", "--digest-file", "-")
	deny("", "agent", "disable", "a")
	testService(t, db, map[[32]byte]Actor{sha256.Sum256([]byte("synthetic-one")): {"a", map[string]string{"demo": "write"}}})
	deny(one, "agent", "add", "b", "--digest-file", "-")
	deny(two, "agent", "add", "a", "--digest-file", "-")
	deny("", "grant", "a", "demo", "owner")
	deny("", "grant", "a", "demo/x", "read")
	deny("", "revoke", "a", "")
	deny("", "grant", "a", "demo", "write", "extra")
	if err := RunAdmin(db, []string{"agent", "disable", "a"}, nil); err != nil {
		t.Fatal(err)
	}
	deny("", "grant", "a", "demo", "read")
	deny(two, "agent", "add", "a", "--digest-file", "-")
	deny(one, "agent", "add", "b", "--digest-file", "-")
	if err := RunAdmin(db, []string{"agent", "disable", "a"}, nil); err != nil {
		t.Fatal(err)
	}
	events := 0
	for key, value := range db.data {
		if strings.HasPrefix(key, grantPrefix) || strings.HasPrefix(key, memberPrefix) {
			t.Fatal("disabled grant retained")
		}
		if strings.HasPrefix(key, auditPrefix) {
			events++
			if bytes.Contains(value, []byte(one)) || bytes.Contains(value, []byte("synthetic-one")) {
				t.Fatal("audit contains credentials")
			}
		}
	}
	if events != 4 {
		t.Fatalf("got %d audit events, want init/add/grant/disable", events)
	}
}

func TestStalePrincipal(t *testing.T) {
	db := &memory{data: records{}}
	p := principal{"a", sha256.Sum256([]byte("old"))}
	s := testService(t, db, map[[32]byte]Actor{p.digest: {"a", map[string]string{"s": "write"}}})
	if err := RunAdmin(db, []string{"agent", "rotate", "a", "--digest-file", "-"}, strings.NewReader(testDigest("new"))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.actor(p); err != unauthorized {
		t.Fatal("old credential disclosed the guide")
	}
	for _, action := range []string{"read", "search", "index", "history", "changes", "export", "append", "replace", "archive"} {
		if _, err := s.Do(p, Input{Action: action, Space: "s"}); err != unauthorized {
			t.Errorf("%s used an obsolete identity", action)
		}
	}
	if err := RunAdmin(db, []string{"agent", "add", "other", "--digest-file", "-"}, strings.NewReader(testDigest("old"))); err == nil {
		t.Fatal("retired credential reused")
	}
	if err := RunAdmin(down{}, []string{"init"}, nil); err == nil || strings.Contains(err.Error(), "10.0") {
		t.Fatal("unsanitized database failure")
	}
	for _, path := range []string{"/mcp", "/v1/knowledge"} {
		r := httptest.NewRequest("POST", path, nil)
		r.Header.Set("Authorization", "Bearer new")
		w := httptest.NewRecorder()
		Service{DB: down{}}.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "10.0") {
			t.Fatal("authentication failure exposed details")
		}
	}
}

// Simulate an uncertain commit result, followed by a separate revocation and
// an automatic retry of the original grant with the same operation ID.
type retryAfterCommit struct {
	Store
	intervene func()
}

func (db retryAfterCommit) Update(fn func(Tx) error) error {
	err := db.Store.Update(fn)
	db.intervene()
	if err != nil {
		return err
	}
	return db.Store.Update(fn)
}

func TestAdminUnchangedRetry(t *testing.T) {
	for _, tt := range []struct {
		name, initial, final string
		args, subsequent     []string
	}{
		{"grant", "write", "", []string{"grant", "a", "s", "write"}, []string{"revoke", "a", "s"}},
		{"revoke", "", "read", []string{"revoke", "a", "s"}, []string{"grant", "a", "s", "read"}},
		{"add", "", "", []string{"agent", "add", "a", "--digest-file", "-"}, []string{"agent", "rotate", "a", "--digest-file", "-"}},
		{"rotate", "", "", []string{"agent", "rotate", "a", "--digest-file", "-"}, []string{"agent", "rotate", "a", "--digest-file", "-"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := &memory{data: records{}}
			spaces := map[string]string{}
			if tt.initial != "" {
				spaces["s"] = tt.initial
			}
			digest := sha256.Sum256([]byte("original"))
			testService(t, db, map[[32]byte]Actor{digest: {"a", spaces}})
			before := maps.Clone(db.data)
			var after records
			retry := retryAfterCommit{db, func() {
				if !maps.EqualFunc(before, db.data, bytes.Equal) {
					t.Fatal("no-op changed the registry")
				}
				if err := RunAdmin(db, tt.subsequent, strings.NewReader(testDigest("next"))); err != nil {
					t.Fatal(err)
				}
				after = maps.Clone(db.data)
			}}
			if err := RunAdmin(retry, tt.args, strings.NewReader(testDigest("original"))); err != nil {
				t.Fatal(err)
			}
			if after == nil || !maps.EqualFunc(after, db.data, bytes.Equal) || string(db.data[grantRoot("a")+"s"]) != tt.final {
				t.Fatal("replayed no-op changed a later decision")
			}
		})
	}
}

func TestAdminRetryAfterRevoke(t *testing.T) {
	db := &memory{data: records{}}
	s := testService(t, db, map[[32]byte]Actor{{1}: {"a", map[string]string{}}})
	retry := retryAfterCommit{db, func() {
		if err := RunAdmin(db, []string{"revoke", "a", "s"}, nil); err != nil {
			t.Fatal(err)
		}
	}}
	if err := RunAdmin(retry, []string{"grant", "a", "s", "write"}, nil); err != nil {
		t.Fatal(err)
	}
	if a, err := s.actor(principal{"a", [32]byte{1}}); err != nil || len(a.Spaces) != 0 {
		t.Fatal("retried grant undid revoke")
	}
}

type failSecondUpdate struct {
	Store
	calls int
}

func (db *failSecondUpdate) Update(fn func(Tx) error) error {
	db.calls++
	if db.calls == 2 {
		return down{}.Update(fn)
	}
	return db.Store.Update(fn)
}
func TestDisableBeforeCleanup(t *testing.T) {
	db := &memory{data: records{}}
	s := testService(t, db, map[[32]byte]Actor{{1}: {"a", map[string]string{}}, {2}: {"a-other", map[string]string{"s": "read"}}})
	for i := range 520 {
		setRole(db.data, "a", fmt.Sprint("s", i), "write")
	}
	p := principal{"a", [32]byte{1}}
	if a, err := s.actor(p); err != nil || len(a.Spaces) != 520 {
		t.Fatal("incomplete guide")
	}
	disable := []string{"agent", "disable", "a"}
	if err := RunAdmin(&failSecondUpdate{Store: db}, disable, nil); err == nil {
		t.Fatal("failed cleanup went unnoticed")
	}
	if _, err := s.actor(p); err != unauthorized {
		t.Fatal("failed cleanup left credential active")
	}
	if err := RunAdmin(db, disable, nil); err != nil {
		t.Fatal(err)
	}
	if a, err := grants(db.data, "a"); err != nil || len(a.Spaces) != 0 {
		t.Fatal("incomplete cleanup")
	}
	if a, err := s.actor(principal{"a-other", [32]byte{2}}); err != nil || a.Spaces["s"] != "read" {
		t.Fatal("other agent affected")
	}
}
