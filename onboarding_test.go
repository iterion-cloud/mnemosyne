//go:build unix

package mnemosyne

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func onboardingFixture(token string) onboardingRequest {
	return onboardingRequest{
		Op: rand.Text(), ID: rand.Text(), Digest: testDigest(token),
		Owner: "fixture-owner", Project: "fixture-project", Source: "fixture-channel",
		Revision: 1, Generation: 1, Expires: time.Now().Unix() + 300, Spaces: []string{"fixture-space"},
	}
}

func applyOnboarding(t *testing.T, db Store, ok bool, req onboardingRequest) {
	t.Helper()
	registryCommand(t, db, ok, string(pack(req)), "onboarding", "--file", "-")
}

func TestOnboardingInput(t *testing.T) {
	db := &memory{data: records{}}
	r := onboardingFixture("visitor")
	applyOnboarding(t, db, false, r)
	testService(t, db, nil)
	for _, change := range []func(*onboardingRequest){
		func(r *onboardingRequest) { r.Op = "" },
		func(r *onboardingRequest) { r.ID = "bad/id" },
		func(r *onboardingRequest) { r.Digest = "fixture-secret" },
		func(r *onboardingRequest) { r.Digest += " " },
		func(r *onboardingRequest) { r.Owner = "a/b" },
		func(r *onboardingRequest) { r.Project = "" },
		func(r *onboardingRequest) { r.Source = strings.Repeat("x", 81) },
		func(r *onboardingRequest) { r.Revision = 0 },
		func(r *onboardingRequest) { r.Generation = -1 },
		func(r *onboardingRequest) { r.Expires = time.Now().Unix() },
		func(r *onboardingRequest) { r.Expires = time.Now().Unix() + 3600 },
		func(r *onboardingRequest) { r.LeaseUntil = -1 },
		func(r *onboardingRequest) { r.LeaseUntil = time.Now().Unix() },
		func(r *onboardingRequest) { r.LeaseUntil = r.Expires + 1 },
		func(r *onboardingRequest) { r.Spaces, r.LeaseUntil = []string{}, r.Expires },
		func(r *onboardingRequest) { r.Spaces = nil },
		func(r *onboardingRequest) { r.Spaces = []string{"bad/space"} },
		func(r *onboardingRequest) { r.Spaces = []string{"one", "one"} },
		func(r *onboardingRequest) {
			r.Spaces = make([]string, 65)
			for i := range r.Spaces {
				r.Spaces[i] = fmt.Sprint(i)
			}
		},
	} {
		bad := r
		change(&bad)
		applyOnboarding(t, db, false, bad)
	}
	s := string(pack(r))
	for _, bad := range []string{
		"", s + s, strings.Repeat(" ", 16<<10) + s,
		strings.Replace(s, `"id":`, `"ID":`, 1),
		strings.Replace(s, `"op":`, `"o\u0070":"other","op":`, 1),
		strings.Replace(s, `"revision":1`, `"revision":1.0`, 1),
		strings.Replace(s, `"spaces":`, `"lease_until":0,"spaces":`, 1),
		strings.Replace(s, `"spaces":`, `"lease_until":null,"spaces":`, 1),
		strings.Replace(s, `"spaces":`, `"lease_until":1,"lease_until":2,"spaces":`, 1),
		strings.Replace(s, `,"spaces":["fixture-space"]`, "", 1),
		strings.Replace(s, `"spaces":`, `"role":"write","spaces":`, 1),
	} {
		registryCommand(t, db, false, bad, "onboarding", "--file", "-")
	}
	path := t.TempDir() + "/request"
	if os.WriteFile(path, pack(r), 0600) != nil {
		t.Fatal("cannot create test request")
	}
	registryCommand(t, db, true, "", "onboarding", "--file", path)
	if os.Chmod(path, 0644) != nil {
		t.Fatal("cannot set test permissions")
	}
	registryCommand(t, db, false, "", "onboarding", "--file", path)
}

func TestOnboardingReplay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &memory{data: records{}}
		testService(t, db, nil)
		r := onboardingFixture("visitor")
		r.Expires = time.Now().Unix() + 600
		space := r.Spaces[0]
		// Commit, lose the reply, then retry after an explicit revoke.
		applyOnboarding(t, retryAfterCommit{db, func() {
			registryCommand(t, db, true, "", "revoke", r.ID, space)
		}}, true, r)
		before := maps.Clone(db.data)
		bad := r
		bad.Spaces = []string{"other"}
		applyOnboarding(t, db, false, bad)
		time.Sleep(600 * time.Second)
		applyOnboarding(t, db, true, r)
		bad = r
		bad.Op, bad.Generation = rand.Text(), 2
		applyOnboarding(t, db, false, bad)
		if !maps.EqualFunc(before, db.data, bytes.Equal) || db.data[grantRoot(r.ID)+space] != nil {
			t.Fatal("replay changed registry or restored access")
		}
		count := 0
		for k, v := range db.data {
			if !strings.HasPrefix(k, auditPrefix) {
				continue
			}
			var event change
			if json.Unmarshal(v, &event) != nil {
				t.Fatal("invalid audit")
			}
			if event.Action != "onboarding" {
				continue
			}
			count++
			if event.Request != r.Op || event.Source != r.Source || event.ID != r.ID ||
				event.Generation != r.Generation || event.Revision != r.Revision || event.LeaseUntil != r.Expires ||
				bytes.Contains(v, []byte(r.Digest)) || bytes.Contains(v, []byte(r.Owner)) ||
				bytes.Contains(v, []byte(space)) {
				t.Fatal("incorrect onboarding audit")
			}
		}
		if count != 1 {
			t.Fatal("expected one onboarding audit")
		}
	})
}

func TestOnboardingIdentity(t *testing.T) {
	db := &memory{data: records{}}
	s := testService(t, db, nil)
	r := onboardingFixture("visitor")
	// Never take over a pre-existing identity or its credential.
	registryCommand(t, db, true, r.Digest, "agent", "add", r.ID, "--digest-file", "-")
	applyOnboarding(t, db, false, r)
	r.ID = rand.Text()
	applyOnboarding(t, db, false, r)
	r.Digest = testDigest("managed")
	r.Spaces, r.Generation, r.Revision = []string{}, 2, 2
	applyOnboarding(t, db, true, r) // Withdrawal arrived before the original grant.
	next := r
	next.Op, next.Generation, next.Spaces = rand.Text(), 3, []string{"fixture-space"}
	for _, change := range []func(*onboardingRequest){
		func(r *onboardingRequest) { r.Owner = "another" },
		func(r *onboardingRequest) { r.Project = "another" },
		func(r *onboardingRequest) { r.Digest = testDigest("another") },
		func(r *onboardingRequest) { r.Revision = 1 },
		func(r *onboardingRequest) { r.Generation = 1 },
		func(r *onboardingRequest) { r.Generation = 2 },
	} {
		bad := next
		change(&bad)
		applyOnboarding(t, db, false, bad)
	}
	registryCommand(t, db, true, testDigest("rotated"), "agent", "rotate", r.ID, "--digest-file", "-")
	applyOnboarding(t, db, false, next)
	next.Digest = testDigest("rotated")
	applyOnboarding(t, db, true, next)
	p := principal{ID: r.ID, digest: sha256.Sum256([]byte("rotated"))}
	if a, err := s.actor(p); err != nil || a.Spaces["fixture-space"] != "read" {
		t.Fatal("rotation failed")
	}
	registryCommand(t, db, true, "", "agent", "disable", r.ID)
	applyOnboarding(t, db, true, next)
	next.Op, next.Generation = rand.Text(), 4
	applyOnboarding(t, db, false, next)
	if _, err := s.actor(p); err != unauthorized || db.data[grantRoot(r.ID)+"fixture-space"] != nil {
		t.Fatal("disabled identity was reactivated")
	}
}

func TestOnboardingSources(t *testing.T)    { testOnboardingSources(t, &memory{data: records{}}) }
func TestOnboardingSourcesFDB(t *testing.T) { testOnboardingSources(t, testStore(t)) }

func testOnboardingSources(t *testing.T, db Store) {
	s := testService(t, db, nil)
	token := rand.Text()
	r := onboardingFixture(token)
	p := principal{ID: r.ID, digest: sha256.Sum256([]byte(token))}
	common, pinned, editor, blocked := rand.Text(), rand.Text(), rand.Text(), rand.Text()
	check := func(want map[string]string) {
		t.Helper()
		a, err := s.actor(p)
		if err != nil || !maps.Equal(a.Spaces, want) {
			t.Fatal("unexpected access after change")
		}
		if err := db.Update(func(tx Tx) error {
			for _, space := range []string{common, pinned, editor, blocked} {
				member, err := tx.Get(memberPrefix + space + "/" + r.ID)
				if err != nil || (member != nil) != (want[space] != "") {
					return registryUnavailable
				}
			}
			return nil
		}); err != nil {
			t.Fatal("inconsistent membership index")
		}
	}
	r.Spaces = []string{common, pinned, editor}
	applyOnboarding(t, db, true, r)
	check(map[string]string{common: "read", pinned: "read", editor: "read"})
	for _, tc := range []struct {
		action string
		status int
	}{{"index", 200}, {"append", 403}} {
		in := Input{Action: tc.action, Space: common}
		if tc.action == "append" {
			in.Page, in.Block, in.Op, in.Text = "p", "b", "one", "fixture"
		}
		req := httptest.NewRequest("POST", "/v1/knowledge", bytes.NewReader(pack(in)))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s HTTP %d", tc.action, w.Code)
		}
	}
	registryCommand(t, db, true, "", "grant", r.ID, pinned, "read")
	registryCommand(t, db, true, "", "grant", r.ID, editor, "write")
	registryCommand(t, db, true, "", "revoke", r.ID, blocked) // Absent now, block future automatic grants.
	team := r
	team.Op, team.Source = rand.Text(), "fixture-team"
	team.Spaces = []string{common, editor, blocked}
	applyOnboarding(t, db, true, team)
	permanent := map[string]string{pinned: "read", editor: "write"}
	check(map[string]string{common: "read", pinned: "read", editor: "write"})
	for _, src := range []onboardingRequest{r, team} {
		withdraw := src
		withdraw.Op, withdraw.Generation, withdraw.Spaces = rand.Text(), 2, []string{}
		applyOnboarding(t, db, true, withdraw)
		applyOnboarding(t, db, true, src)
		src.Op = rand.Text()
		applyOnboarding(t, db, false, src)
		if src.Source == r.Source {
			check(map[string]string{common: "read", pinned: "read", editor: "write"})
		} else {
			check(permanent)
		}
	}
	team.Op, team.Generation = rand.Text(), 3
	applyOnboarding(t, db, true, team)
	registryCommand(t, db, true, "", "revoke", r.ID, common)
	applyOnboarding(t, db, true, team)
	r.Op, r.Generation = rand.Text(), 3
	applyOnboarding(t, db, true, r)
	check(permanent)
	registryCommand(t, db, true, "", "grant", r.ID, common, "read")
	check(map[string]string{common: "read", pinned: "read", editor: "write"})
}

func TestOnboardingRevokeDuringCommitFDB(t *testing.T) {
	db := testStore(t)
	s := testService(t, db, nil)
	token := rand.Text()
	r := onboardingFixture(token)
	r.Spaces = []string{}
	applyOnboarding(t, db, true, r)
	space := rand.Text()
	r.Op, r.Generation, r.Spaces = rand.Text(), 2, []string{space}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	gate := pauseBeforeCommit{Store: db, ctx: ctx, key: grantRoot(r.ID) + space, staged: make(chan struct{}), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- RunAdmin(gate, []string{"onboarding", "--file", "-"}, bytes.NewReader(pack(r))) }()
	select {
	case <-gate.staged:
	case <-done:
		t.Fatal("onboarding completed before staging")
	case <-ctx.Done():
		t.Fatal("timeout staging grant")
	}
	registryCommand(t, db, true, "", "revoke", r.ID, space)
	close(gate.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal("retry failed")
		}
	case <-ctx.Done():
		t.Fatal("timeout retrying grant")
	}
	if a, err := s.actor(principal{ID: r.ID, digest: sha256.Sum256([]byte(token))}); err != nil || len(a.Spaces) != 0 {
		t.Fatal("concurrent revoke lost")
	}
}
