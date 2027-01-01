package mnemosyne

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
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
