package mnemosyne

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func testStore(t *testing.T) Store {
	return testStoreAt(t, "fdb")
}

func testStoreAt(t *testing.T, host string) Store {
	t.Helper()
	if os.Getenv("TEST_FDB") != "yes" {
		t.Skip("no isolated cluster")
	}
	ips, err := net.LookupHost(host)
	if err != nil || len(ips) != 1 {
		t.Fatal("expected one isolated FoundationDB fixture address")
	}
	path := t.TempDir() + "/test.cluster"
	if err = os.WriteFile(path, []byte("docker:docker@"+ips[0]+":4500\n"), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return db
}
func TestFoundationMCP(t *testing.T) {
	db := testStore(t)
	writer, reader, author := rand.Text(), rand.Text(), rand.Text()
	s := testService(t, db, map[[32]byte]Actor{
		sha256.Sum256([]byte(writer)): {author, map[string]string{"demo": "write"}},
		sha256.Sum256([]byte(reader)): {rand.Text(), map[string]string{"demo": "read"}},
	})
	h := s.Handler()
	page := rand.Text()
	call := func(role, action string, fail bool) {
		t.Helper()
		in := Input{Space: "demo", Page: page, Block: "linux", Text: "Été", Op: "one"}
		body := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "knowledge_" + action, "arguments": in}}
		r := httptest.NewRequest("POST", "http://localhost/mcp", bytes.NewReader(pack(body)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer "+role)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var resp struct {
			Result *struct {
				IsError bool `json:"isError"`
				Content []struct{ Text string }
			}
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &resp) != nil || resp.Result == nil || resp.Result.IsError != fail || len(resp.Result.Content) == 0 {
			t.Fatalf("MCP %s %d: %s", action, w.Code, w.Body.String())
		}
		if action == "read" && !strings.Contains(resp.Result.Content[0].Text, "Été") {
			t.Fatal("wrong text")
		}
	}
	call(reader, "append", true)
	call(writer, "append", false)
	call(writer, "append", false)
	call(reader, "read", false)
	r := httptest.NewRequest("POST", "/v1/knowledge", bytes.NewReader(pack(Input{Space: "demo", Page: page, Block: "linux", Action: "history"})))
	r.Header.Set("Authorization", "Bearer "+reader)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var history Result
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &history) != nil || len(history.Events) != 1 || history.Events[0].Author != author {
		t.Fatal(w.Body.String())
	}
}

func TestResume(t *testing.T) {
	if os.Getenv("TEST_FDB") != "yes" {
		t.Skip("no isolated cluster")
	}
	db := testStore(t)
	space := rand.Text()
	a := Actor{"agent", map[string]string{space: "write"}}
	s := Service{DB: db}
	read := func(c string, n int) Result {
		r, e := s.doAs(a, Input{Action: "changes", Space: space, Cursor: c})
		if e != nil || len(r.Events) != n {
			t.Fatalf("delta: %v count=%d expected=%d", e, len(r.Events), n)
		}
		return r
	}
	write := func(i int) {
		_, e := s.doAs(a, Input{Space: space, Action: "append", Page: "p", Block: fmt.Sprint(i), Text: "test", Op: "one"})
		if e != nil {
			t.Error(e)
		}
	}
	for i := range 17 {
		write(i)
	}
	first := read("", 16)
	if first.Cursor == "" {
		t.Fatal("missing pagination")
	}
	last := read(first.Cursor, 1)
	if last.Cursor != "" || last.Checkpoint == "" {
		t.Fatal("missing final checkpoint")
	}
	empty := read(last.Checkpoint, 0)
	if empty.Checkpoint != last.Checkpoint {
		t.Fatal("lost checkpoint")
	}
	write(17)
	if read(empty.Checkpoint, 1).Events[0].Block != "17" {
		t.Fatal("wrong delta")
	}
}

// The estimate must follow the space it is asked about, and only that one.
func TestSpaceSize(t *testing.T) {
	db := testStore(t)
	space := rand.Text()
	s := Service{DB: db}
	a := Actor{rand.Text(), map[string]string{space: "write", space + "-next": "write"}}
	testService(t, db, map[[32]byte]Actor{sha256.Sum256([]byte(rand.Text())): a})
	for i := range 150 {
		var text strings.Builder
		for text.Len() < 11900 {
			text.WriteString(rand.Text())
		}
		if _, err := s.doAs(a, Input{Space: space, Action: "replace", Page: "p", Block: fmt.Sprint(i), Text: text.String(), Op: "one"}); err != nil {
			t.Fatal(err)
		}
	}
	// The largest block, fully escaped, must fit the database's value limit.
	if _, err := s.doAs(a, Input{Space: space + "-next", Action: "append", Page: "p", Block: "b", Text: strings.Repeat("\x01", blockLimit), Op: "one"}); err != nil {
		t.Fatal(err)
	}
	size := func(space string) (n int64) {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
		_, sample, found := strings.Cut(w.Body.String(), fmt.Sprintf("mnemosyne_space_bytes{space=%q} ", space))
		if _, err := fmt.Sscan(sample, &n); w.Code != 200 || !found || err != nil {
			t.Fatal(w.Code, w.Body)
		}
		return n
	}
	// Four copies: current, operation, space event, block event.
	stored := int64(4 * 150 * 11900)
	if n := size(space); n < stored/2 || n > stored*2 {
		t.Fatalf("estimate %d for about %d bytes", n, stored)
	}
	if n := size(space + "-next"); n > stored/10 {
		t.Fatalf("neighbour counted: %d", n)
	}
}

func TestTreeOnFoundation(t *testing.T)   { tree(t, testStore(t), rand.Text()) }
func TestLevelsOnFoundation(t *testing.T) { levels(t, testStore(t), rand.Text()) }
