//go:build unix

package mnemosyne

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func checkLeaseMetric(t *testing.T, h http.Handler, active bool) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	want := 0
	if active {
		want = 1
	}
	if w.Code != 200 || strings.Count(w.Body.String(), `mnemosyne_space_bytes{space="fixture-space"}`) != want {
		t.Fatal("metrics do not reflect active memberships")
	}
}

func TestOnboardingLeaseEndpoints(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &memory{data: records{}}
		h := testService(t, db, nil).Handler()
		r := onboardingFixture("visitor")
		applyOnboarding(t, db, true, r)
		post := func(path string, body []byte, status int) string {
			t.Helper()
			req := httptest.NewRequest("POST", path, bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer visitor")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != status {
				t.Fatalf("%s HTTP %d, want %d", path, w.Code, status)
			}
			return w.Body.String()
		}
		check := func(active bool) {
			t.Helper()
			spaces := map[string]string{}
			status := 403
			if active {
				spaces["fixture-space"] = "read"
				status = 200
			}
			post("/v1/knowledge", pack(Input{Action: "index", Space: "fixture-space"}), status)
			denial := post("/v1/knowledge", pack(Input{Action: "index", Space: "unknown"}), 403)
			if !strings.Contains(denial, "access denied") || strings.Contains(denial, "fixture-space") != active {
				t.Fatal("HTTP denial lists the wrong spaces")
			}

			hello := post("/mcp", []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`), 200)
			var init struct{ Result struct{ Instructions string } }
			if json.Unmarshal([]byte(hello), &init) != nil || init.Result.Instructions != guide(Actor{r.ID, spaces}) {
				t.Fatal("MCP guide lists the wrong spaces")
			}
			call := post("/mcp", []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"knowledge_index","arguments":{"space":"fixture-space"}}}`), 200)
			var reply struct {
				Result struct {
					IsError bool
					Content []struct{ Text string }
				}
			}
			if json.Unmarshal([]byte(call), &reply) != nil || len(reply.Result.Content) != 1 || reply.Result.IsError == active {
				t.Fatal("unexpected MCP tool result")
			}
			if text := reply.Result.Content[0].Text; !active && (!strings.Contains(text, "access denied") || strings.Contains(text, "fixture-space")) {
				t.Fatal("incorrect MCP denial after expiry")
			}
			expectAgentPage(t, db, "", "", []map[string]any{{"id": r.ID, "disabled": false, "spaces": spaces}})
			checkLeaseMetric(t, h, active)
		}

		time.Sleep(time.Until(time.Unix(r.Expires, 0)) - time.Nanosecond)
		check(true)
		time.Sleep(time.Nanosecond)
		check(false) // No withdrawal, restart or background cleanup.
		applyOnboarding(t, db, true, r)
		check(false)
		next := r
		next.Op, next.Expires = "renew", r.Expires+60
		applyOnboarding(t, db, false, next) // Expiry does not reset the generation.
		next.Generation++
		applyOnboarding(t, db, true, next)
		check(true)
		time.Sleep(time.Until(time.Unix(next.Expires, 0)))
		check(false)
	})
}

func leasePrincipal(t *testing.T, s Service) principal {
	t.Helper()
	req := httptest.NewRequest("POST", "/v1/knowledge", nil)
	req.Header.Set("Authorization", "Bearer visitor")
	p, err := s.authenticate(req)
	if err != nil {
		t.Fatal("cannot authenticate fixture")
	}
	return p
}

func TestOnboardingLeaseSources(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &memory{data: records{}}
		s := testService(t, db, nil)
		channel := onboardingFixture("visitor")
		channel.Spaces = []string{"shared", "channel", "pinned", "editor", "blocked"}
		applyOnboarding(t, db, true, channel)
		p := leasePrincipal(t, s)
		registryCommand(t, db, true, "", "grant", p.ID, "pinned", "read")
		registryCommand(t, db, true, "", "grant", p.ID, "editor", "write")
		registryCommand(t, db, true, "", "revoke", p.ID, "blocked")
		team := channel
		team.Op, team.Source = "team", "team"
		team.Spaces = []string{"shared", "team", "blocked"}
		team.Expires += 60
		applyOnboarding(t, db, true, team)
		check := func(automatic ...string) {
			t.Helper()
			want := map[string]string{"pinned": "read", "editor": "write"}
			for _, space := range automatic {
				want[space] = "read"
			}
			if a, err := s.actor(p); err != nil || !maps.Equal(a.Spaces, want) {
				t.Fatal("incorrect union of manual and automatic roles")
			}
		}
		check("channel", "shared", "team")
		time.Sleep(time.Until(time.Unix(channel.Expires, 0)))
		check("shared", "team")
		team.Op, team.Generation, team.Expires = "extend", 2, team.Expires+60
		applyOnboarding(t, db, true, team)
		time.Sleep(60 * time.Second) // The original team deadline has passed.
		check("shared", "team")
		team.Op, team.Generation, team.Spaces = "leave", 3, []string{}
		applyOnboarding(t, db, true, team)
		check() // The stale channel cannot keep shared access alive.
		channel.Op, channel.Generation, channel.Expires = "return", 2, time.Now().Unix()+30
		applyOnboarding(t, db, true, channel)
		check("channel", "shared")
		time.Sleep(30 * time.Second)
		check()
	})
}

func TestOnboardingLeaseShorten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &memory{data: records{}}
		s := testService(t, db, nil)
		channel := onboardingFixture("visitor")
		channel.LeaseUntil = time.Now().Unix() + 60
		applyOnboarding(t, db, true, channel)
		p := leasePrincipal(t, s)
		team := channel
		team.Op, team.Source = "team", "team"
		applyOnboarding(t, db, true, team)
		// Withdrawing one of two equal deadlines must retain the other.
		team.Op, team.Generation, team.Spaces, team.LeaseUntil = "leave", 2, []string{}, 0
		applyOnboarding(t, db, true, team)
		in := Input{Action: "index", Space: "fixture-space"}
		if _, err := s.Do(p, in); err != nil {
			t.Fatal("withdrawal dropped the other source")
		}
		shorter := channel
		shorter.LeaseUntil -= 30
		applyOnboarding(t, db, false, shorter) // Changed deadline under the same op.
		shorter.Op, shorter.Generation = "shorten", 2
		applyOnboarding(t, db, true, shorter)
		time.Sleep(time.Until(time.Unix(shorter.LeaseUntil, 0)) - time.Nanosecond)
		if _, err := s.Do(p, in); err != nil {
			t.Fatal("lease ended early")
		}
		time.Sleep(time.Nanosecond)
		applyOnboarding(t, db, true, channel) // The original command is still fresh.
		_, err := s.Do(p, in)
		if status, _ := explain(err); status != 403 {
			t.Fatal("older or longer deadline survived the shorter lease")
		}
	})
}

func TestOnboardingLeaseMetrics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &memory{data: records{}}
		h := testService(t, db, nil).Handler()
		a, b := onboardingFixture("first"), onboardingFixture("second")
		a.ID, b.ID = "a", "b"
		b.Expires += 60
		applyOnboarding(t, db, true, a)
		applyOnboarding(t, db, true, b)
		checkLeaseMetric(t, h, true)
		time.Sleep(time.Until(time.Unix(a.Expires, 0)))
		checkLeaseMetric(t, h, true) // The first member expired, the second is active.
		time.Sleep(time.Until(time.Unix(b.Expires, 0)))
		checkLeaseMetric(t, h, false)
	})
}

func TestOnboardingLeaseRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &memory{data: records{}}
		s := testService(t, db, nil)
		r := onboardingFixture("visitor")
		applyOnboarding(t, db, true, r)
		p := leasePrincipal(t, s)
		writer := Actor{"writer", map[string]string{"fixture-space": "write"}}
		if _, err := s.doAs(writer, Input{Action: "append", Space: "fixture-space", Page: "p", Block: "b", Text: "fixture", Op: "first"}); err != nil {
			t.Fatal("cannot prepare fixture")
		}
		in := Input{Action: "index", Space: "fixture-space"}
		if out, err := s.Do(p, in); err != nil || out.Index == "" {
			t.Fatal("missing initial index")
		}
		s.DB = retryAfterCommit{db, func() {
			time.Sleep(time.Until(time.Unix(r.Expires, 0)))
		}}
		out, err := s.Do(p, in)
		if status, _ := explain(err); status != 403 || out.Index != "" {
			t.Fatal("retry across expiry must discard the previous result and deny access")
		}
	})
}

func TestOnboardingLeaseLegacy(t *testing.T) {
	db := &memory{data: records{}}
	s := testService(t, db, nil)
	r := onboardingFixture("visitor")
	const space = "fixture-space"
	applyOnboarding(t, db, true, r)
	p := leasePrincipal(t, s)
	// Reproduce a stored snapshot from the pilot before lease support.
	reader := onboardingRoot + "reader/" + r.ID + "/" + space + "/" + r.Source
	if err := db.Update(func(tx Tx) error {
		tx.Delete((change{ID: r.ID, Source: r.Source}).leaseKey(space, r.Expires))
		tx.Put(reader, []byte("1"))
		tx.Put(onboardingRoot+"source/"+r.ID+"/"+r.Source, pack(onboardingSource{
			Generation: r.Generation, Revision: r.Revision, Spaces: r.Spaces,
		}))
		setRole(tx, r.ID, space, "read")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	applyOnboarding(t, db, true, r)
	in := Input{Action: "index", Space: space}
	if _, err := s.Do(p, in); err == nil {
		t.Fatal("automatic read without a deadline remained effective")
	} else if status, _ := explain(err); status != 403 {
		t.Fatal("unexpected legacy denial")
	}
	checkLeaseMetric(t, s.Handler(), false)
	r.Op, r.Generation = "fresh", 2
	applyOnboarding(t, db, true, r)
	if _, err := s.Do(p, in); err != nil || db.data[reader] != nil {
		t.Fatal("new confirmation did not replace legacy read")
	}
	checkLeaseMetric(t, s.Handler(), true)
}

func TestOnboardingLeaseInvalidRole(t *testing.T) {
	for _, invalid := range []string{"read@", "read@0", "read@-1", "read@+1", "read@01", "write@1", "read@9223372036854775808"} {
		if _, err := leaseActive(invalid, 0); err != registryUnavailable {
			t.Fatal("unexpected lease format accepted")
		}
	}
}

func TestOnboardingPreservesExistingWrite(t *testing.T) {
	db := &memory{data: records{}}
	s := testService(t, db, nil)
	r := onboardingFixture("visitor")
	const space = "fixture-space"
	applyOnboarding(t, db, true, r)
	p := leasePrincipal(t, s)
	// A CLI predating the manual marker could still assign a write.
	setRole(db.data, p.ID, space, "write")
	check := func() {
		t.Helper()
		if a, err := s.actor(p); err != nil || a.Spaces[space] != "write" {
			t.Error("existing writer lost access")
		}
		checkLeaseMetric(t, s.Handler(), true)
	}
	check()
	r.Op, r.Generation = "renew", 2
	applyOnboarding(t, db, true, r)
	check()
	r.Op, r.Generation, r.Spaces = "withdraw", 3, []string{}
	applyOnboarding(t, db, true, r)
	check()
	registryCommand(t, db, true, "", "revoke", p.ID, space)
	checkLeaseMetric(t, s.Handler(), false)
}

type delayedRecovery struct {
	*memory
	calls, pauseAt int
	delay          time.Duration
}

func (d *delayedRecovery) Update(fn func(Tx) error) error {
	d.calls++
	if d.calls == d.pauseAt {
		time.Sleep(d.delay)
	}
	return d.memory.Update(fn)
}

func TestOnboardingRecoveryAtExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &memory{data: records{}}
		testService(t, db, nil)
		time.Sleep(11 * time.Second)
		recoveryOnboarding(t, db, "seed")
		time.Sleep(299 * time.Second)
		recoveryOnboarding(t, &delayedRecovery{memory: db, pauseAt: 3, delay: time.Second}, "verify")
	})
}

func TestOnboardingSeedAtExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &memory{data: records{}}
		testService(t, db, nil)
		recoveryOnboarding(t, &delayedRecovery{memory: db, pauseAt: 6, delay: 10 * time.Second}, "seed")
		recoveryOnboarding(t, db, "verify")
	})
}
