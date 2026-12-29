package mnemosyne

import (
	"net"
	"os"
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
	a := Actor{"writer", map[string]string{"drill": "write"}}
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
	case "empty":
		if len(history().Events) != 0 {
			t.Fatal("target not empty")
		}
		return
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
