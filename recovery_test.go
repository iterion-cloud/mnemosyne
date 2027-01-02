package mnemosyne

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRecovery(t *testing.T) {
	phase := os.Getenv("RECOVERY_PHASE")
	if phase == "" {
		t.Skip("requires disposable recovery fixture")
	}
	host := "target"
	if phase == "seed" {
		host = "fdb"
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) != 1 {
		t.Fatalf("expected one fixture address: %v", err)
	}
	path := t.TempDir() + "/fixture.cluster"
	if err = os.WriteFile(path, []byte("docker:docker@"+ips[0].String()+":4500\n"), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s := Service{DB: db}
	// Both databases are disposable. Restore identity, author attribution and
	// revocations together with the notes, without needing the original file.
	signIn := func(token string) (principal, error) {
		r := httptest.NewRequest("POST", "/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		return s.authenticate(r)
	}
	if phase == "empty" {
		if _, err := signIn("drill-writer"); err != registryUnavailable {
			t.Fatal("fresh database unexpectedly initialized")
		}
		err := db.Update(func(tx Tx) error {
			result, err := page(tx, spaceRoot("drill")+"history/"+noteKey("page", "block"), Input{})
			if len(result.Events) > 0 {
				t.Fatal("target not empty")
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if phase == "seed" {
		policy := fmt.Sprintf(`[{"ID":"writer","Digest":"%x","Spaces":{"drill":"write"}},{"ID":"old","Digest":"%x","Spaces":{"drill":"read"}}]`, sha256.Sum256([]byte("drill-writer")), sha256.Sum256([]byte("drill-old")))
		if err := RunAdmin(db, []string{"migrate", "--agents-file", "-"}, strings.NewReader(policy)); err != nil {
			t.Fatal(err)
		}
		if err := RunAdmin(db, []string{"agent", "disable", "old"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	a, err := signIn("drill-writer")
	if err != nil || a.ID != "writer" {
		t.Fatal("lost original credential")
	}
	if _, err := signIn("drill-old"); err != unauthorized {
		t.Fatal("revocation not preserved")
	}
	call := func(action, op, text, cursor string) Result {
		in := Input{Space: "drill", Page: "page", Block: "block", Action: action, Op: op, Text: text, Cursor: cursor}
		if action == "changes" {
			in.Block = ""
		}
		r, e := s.Do(a, in)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	history := func() Result { return call("history", "", "", "") }
	switch phase {
	case "seed":
		call("append", "one", "knowledge", "")
		call("append", "two", " base", "")
	case "verify":
	default:
		t.Fatal("invalid phase")
	}
	h := history()
	if len(h.Events) != 2 || h.Events[1].Parent != h.Events[0].ID || h.Events[1].Author != "writer" {
		t.Fatal("invalid history")
	}
	recoveryAdmission(t, db, phase, h.Events[0].At)
	recoveryOnboarding(t, db, phase)
	current := call("read", "", "", "").Current
	if current.Text != "knowledge base" || current.ID != h.Events[1].ID {
		t.Fatal("wrong snapshot")
	}
	checkpoint := call("changes", "", "", "").Checkpoint
	if checkpoint == "" {
		t.Fatal("missing checkpoint")
	}
	t.Logf("snapshot=%s checkpoint=%s", current.ID, checkpoint)
	if phase == "verify" {
		call("append", "two", " base", "")
		if len(history().Events) != 2 {
			t.Fatal("duplicate replay")
		}
		call("append", "three", "!", "")
		delta := call("changes", "", "", checkpoint)
		if len(delta.Events) != 1 || delta.Events[0].Op != "three" {
			t.Fatal("lost post-restore change")
		}
	}
}

func recoveryOnboarding(t *testing.T, db Store, phase string) {
	t.Helper()
	const token = "drill-onboarding"
	// Keep the fixture clock independent of note writes and earlier drills.
	// Restore its original value to replay exactly the same requests.
	const clockKey = "drill/onboarding-start"
	start := time.Now().Unix()
	if err := db.Update(func(tx Tx) error {
		if phase == "seed" {
			tx.Put(clockKey, pack(start))
			return nil
		}
		data, err := tx.Get(clockKey)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, &start)
	}); err != nil || start <= 0 || start > time.Now().Unix() {
		t.Fatal("invalid recovery fixture time")
	}
	channel := onboardingRequest{
		Op: "enrol", ID: "reader", Digest: testDigest(token), Owner: "owner", Project: "project",
		Source: "channel", Revision: 1, Generation: 1, Expires: start + 300,
		Spaces: []string{"shared", "blocked"},
	}
	team := channel
	team.Op, team.Source, team.Spaces = "join", "team", []string{"shared"}
	short := channel
	short.Op, short.Source, short.Spaces = "temporary", "temporary", []string{"temporary"}
	short.LeaseUntil = start + 10
	apply := func(req onboardingRequest) {
		t.Helper()
		if err := RunAdmin(db, []string{"onboarding", "--file", "-"}, bytes.NewReader(pack(req))); err != nil {
			t.Fatal("onboarding failed during recovery")
		}
	}
	check := func(shared, temporary bool) {
		t.Helper()
		s := Service{DB: db}
		p := principal{ID: channel.ID, digest: sha256.Sum256([]byte(token))}
		before := time.Now().Unix()
		a, err := s.actor(p)
		after := time.Now().Unix()
		if err == nil && ((shared && before < team.Expires && after >= team.Expires) ||
			(temporary && before < short.LeaseUntil && after >= short.LeaseUntil)) {
			// The first read could have used either side of the boundary.
			before = time.Now().Unix()
			a, err = s.actor(p)
		}
		want := map[string]string{}
		if shared && before < team.Expires {
			want["shared"] = "read"
		}
		if temporary && before < short.LeaseUntil {
			want["temporary"] = "read"
		}
		if err != nil || !maps.Equal(a.Spaces, want) {
			t.Fatal("unexpected onboarding rights during recovery")
		}
	}
	if phase == "seed" {
		apply(channel)
		apply(team)
		apply(short)
		if err := RunAdmin(db, []string{"revoke", channel.ID, "blocked"}, nil); err != nil {
			t.Fatal("cannot revoke onboarding access")
		}
		check(true, true)
		return
	}
	// Restoration and exact replay must preserve the original deadline.
	time.Sleep(time.Until(time.Unix(short.LeaseUntil, 0)))
	check(true, false)
	apply(short)
	apply(channel)
	check(true, false)
	channel.Op, channel.Generation, channel.Spaces = "leave", 2, []string{}
	channel.Expires = time.Now().Unix() + 300
	apply(channel)
	check(true, false) // The team is now the sole source.
	channel.Op, channel.Generation, channel.Spaces = "rejoin", 3, []string{"blocked"}
	apply(channel)
	check(true, false)
	team.Op, team.Generation, team.Spaces, team.Expires = "remove", 2, []string{}, channel.Expires
	apply(team)
	check(false, false)
}
