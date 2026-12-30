package mnemosyne

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type memory struct {
	sync.Mutex
	data records
}
type records map[string][]byte

func (m *memory) Update(fn func(Tx) error) error {
	m.Lock()
	defer m.Unlock()
	next := maps.Clone(m.data)
	if err := fn(next); err != nil {
		return err
	}
	m.data = next
	return nil
}
func (m records) Get(k string) ([]byte, error) { return m[k], nil }
func (m records) Put(k string, v []byte)       { m[k] = v }
func (m records) Delete(k string)              { delete(m, k) }
func (m records) Range(begin, end string, n int) ([]Row, error) {
	var rows []Row
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if k >= begin && k < end {
			rows = append(rows, Row{k, m[k]})
			if len(rows) == n {
				break
			}
		}
	}
	return rows, nil
}
func TestPilot(t *testing.T) {
	policy := map[[32]byte]Actor{}
	for _, role := range []string{"read", "write"} {
		policy[sha256.Sum256([]byte(role))] = Actor{role, map[string]string{"demo": role}}
	}
	h := testService(t, &memory{data: records{}}, policy).Handler()
	call := func(role string, in Input, status int) Result {
		req := httptest.NewRequest("POST", "/v1/knowledge", bytes.NewReader(pack(in)))
		req.Header.Set("Authorization", "Bearer "+role)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Errorf("%s: got %d want %d", in.Action, w.Code, status)
			return Result{}
		}
		var result Result
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Error(err)
			}
		}
		return result
	}
	in := Input{Action: "replace", Space: "demo", Page: "tests", Block: "linux", Text: "Été", Op: "one"}
	call("unknown", in, 401)
	call("read", in, 403)
	bad := in
	bad.Space = "other"
	call("write", bad, 403)
	first := call("write", in, 200).Events[0]
	bad = in
	bad.Text = "new"
	call("write", bad, 409)
	bad.Op = "two"
	call("write", bad, 409)
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			a := in
			a.Action = "append"
			a.Text = "!"
			a.Op = fmt.Sprint(i)
			call("write", a, 200)
			call("write", a, 200)
		})
	}
	wg.Wait()
	if call("write", in, 200).Events[0].ID != first.ID {
		t.Fatal("replay changed")
	}
	in.Action = "read"
	if call("read", in, 200).Current.Text != "Été"+strings.Repeat("!", 32) {
		t.Fatal("lost or duplicated append")
	}
	for _, action := range []string{"history", "changes", "export", "search"} {
		in = Input{Action: action, Space: "demo", Page: "tests"}
		switch action {
		case "history":
			in.Block = "linux"
		case "search":
			in.Query = "été"
		}
		n := 0
		for {
			r := call("read", in, 200)
			n += len(r.Events)
			if r.Cursor == "" {
				break
			}
			if r.Cursor <= in.Cursor {
				t.Fatal("stuck cursor")
			}
			in.Cursor = r.Cursor
		}
		want := 33
		if action == "search" {
			want = 1
		}
		if n != want {
			t.Errorf("%s: %d want %d", action, n, want)
		}
	}
}

func (m records) Append(prefix string, v []byte) {
	var stamp [10]byte
	binary.BigEndian.PutUint64(stamp[2:], uint64(len(m)+1))
	m[prefix+string(stamp[:])] = v
}

func (m records) Size(p string) (int64, error) {
	var n int64
	for k, v := range m {
		if strings.HasPrefix(k, p) {
			n += int64(len(k) + len(v))
		}
	}
	return n, nil
}

type sized struct {
	Tx
	n int64
}

func (s sized) Size(string) (int64, error) { return s.n, nil }

type sizedStore struct {
	Store
	n int64
}

func (s *sizedStore) Update(fn func(Tx) error) error {
	return s.Store.Update(func(tx Tx) error { return fn(sized{tx, s.n}) })
}
func TestSpaceLimit(t *testing.T) {
	db := &sizedStore{&memory{data: records{}}, spaceLimit}
	s := testService(t, db, map[[32]byte]Actor{sha256.Sum256([]byte("w")): {"w", map[string]string{"demo": "write"}}})
	h := s.Handler()
	call := func(action, op string, status int) string {
		t.Helper()
		in := Input{Action: action, Space: "demo", Page: "p", Block: "b", Op: op}
		if op != "" {
			in.Text = "x"
		}
		req := httptest.NewRequest("POST", "/v1/knowledge", bytes.NewReader(pack(in)))
		req.Header.Set("Authorization", "Bearer w")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d", action, op, w.Code, status)
		}
		return w.Body.String()
	}
	call("append", "one", 200)
	db.n++
	if body := call("append", "two", 507); !strings.Contains(body, "space full") {
		t.Fatal(body)
	}
	call("append", "one", 200)
	if body := call("read", "", 200); !strings.Contains(body, `"text":"x"`) {
		t.Fatal("refused write applied: " + body)
	}
}

type failing struct{ Tx }

func (failing) Size(string) (int64, error) { return 0, errors.New("storage down") }

type failingStore struct{ Store }

func (s failingStore) Update(fn func(Tx) error) error {
	return s.Store.Update(func(tx Tx) error { return fn(failing{tx}) })
}

// The alerts read this page: it must tell what the write gate sees, for every open space.
func TestMetrics(t *testing.T) {
	writer := Actor{"w", map[string]string{"notes": "write", "archive": "read"}}
	agents := map[[32]byte]Actor{{1}: writer, {2}: {"r", map[string]string{"notes": "read"}}}
	db := &memory{data: records{}}
	testService(t, db, agents)
	scrape := func(db Store, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		Service{DB: db}.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
		if w.Code != status {
			t.Fatalf("got %d want %d: %s", w.Code, status, w.Body)
		}
		if status == 200 && w.Header().Get("Content-Type") != "text/plain; version=0.0.4; charset=utf-8" {
			t.Fatal(w.Header())
		}
		return w.Body.String()
	}
	write := func(db Store, space, op string) error {
		_, err := Service{DB: db}.doAs(Actor{"w", map[string]string{space: "write"}}, Input{Action: "append", Space: space, Page: "p", Block: "b", Op: op, Text: "text"})
		return err
	}
	for _, space := range []string{"notes", "closed"} {
		if err := write(db, space, "one"); err != nil {
			t.Fatal(err)
		}
	}
	var stored int
	for k, v := range db.data {
		if strings.HasPrefix(k, "kb2/notes/") {
			stored += len(k) + len(v)
		}
	}
	samples := func(page string) (out []string) {
		for line := range strings.Lines(page) {
			if !strings.HasPrefix(line, "#") {
				out = append(out, strings.TrimSpace(line))
			}
		}
		return out
	}
	want := []string{"mnemosyne_space_limit_bytes 2147483648", `mnemosyne_space_bytes{space="archive"} 0`, fmt.Sprintf(`mnemosyne_space_bytes{space="notes"} %d`, stored)}
	if got := samples(scrape(db, 200)); stored == 0 || !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
	// The write gate closes at the very size the page shows above the limit.
	for n, refused := range map[int64]error{spaceLimit: nil, spaceLimit + 1: full} {
		at := &sizedStore{db, n}
		if page := scrape(at, 200); !strings.Contains(page, fmt.Sprintf(`{space="notes"} %d`, n)) {
			t.Fatal(page)
		}
		if err := write(at, "notes", fmt.Sprint(n)); err != refused {
			t.Fatalf("size %d: %v", n, err)
		}
	}
	if page := scrape(failingStore{db}, 503); strings.Contains(page, "mnemosyne_") {
		t.Fatal("partial page: " + page)
	}
}

// A search hit must be a safe base for a replace.
func TestSearchThenReplace(t *testing.T) {
	a := Actor{"w", map[string]string{"demo": "write"}}
	s := Service{DB: &memory{data: records{}}}
	do := func(in Input) Result {
		t.Helper()
		in.Space = "demo"
		r, err := s.doAs(a, in)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for i, text := range []string{"alpha ", "beta "} {
		do(Input{Action: "append", Page: "p", Block: "b", Text: text, Op: fmt.Sprint(i)})
	}
	hits := do(Input{Action: "search", Query: "ALPHA"}).Events
	if len(hits) != 1 || hits[0].Text != "alpha beta " {
		t.Fatalf("search hit does not carry the current text: %+v", hits)
	}
	do(Input{Action: "replace", Page: "p", Block: "b", Base: hits[0].ID, Text: hits[0].Text + "gamma", Op: "edit"})
	if got := do(Input{Action: "read", Page: "p", Block: "b"}).Current.Text; got != "alpha beta gamma" {
		t.Fatal(got)
	}
}
func TestMCPBatch(t *testing.T) {
	s := testService(t, &memory{data: records{}}, map[[32]byte]Actor{sha256.Sum256([]byte("w")): {"w", map[string]string{"demo": "write"}}})
	h := s.Handler()
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"knowledge_changes","arguments":{"space":"demo"}}}`
	for body, status := range map[string]int{call: 200, "[" + call + "]": 400, " \n\t[" + call + "," + call + "]": 400, `"` + strings.Repeat("x", maxBody) + `"`: 413} {
		r := httptest.NewRequest("POST", "http://localhost/mcp", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer w")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Errorf("%.40q: got %d want %d", body, w.Code, status)
		}
	}
}

// A subscription stays open as long as its client: eight sessions would take every slot of
// their agent. The tool list never changes, so the server has nothing to stream.
func TestNoHeldStream(t *testing.T) {
	s := testService(t, &memory{data: records{}}, map[[32]byte]Actor{sha256.Sum256([]byte("w")): {"w", map[string]string{"demo": "write"}}})
	h := s.Handler()
	want := `{"toolsListChanged":true,"promptsListChanged":true,"resourcesListChanged":true,"resourceSubscriptions":["a"]}`
	body := `{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"notifications":` + want + `,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"t","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "POST", "http://localhost/mcp", strings.NewReader(body))
	for k, v := range map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Authorization": "Bearer w", "Mcp-Protocol-Version": "2026-07-28", "Mcp-Method": "subscriptions/listen"} {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "acknowledged") {
		t.Fatalf("subscription not understood: %d %s", w.Code, w.Body)
	}
	if ctx.Err() != nil {
		t.Fatal("the stream was held until its client left")
	}
}

// Whatever appends can build, a replace can rewrite, even fully escaped in JSON.
func TestBlockLimit(t *testing.T) {
	a := Actor{"w", map[string]string{"demo": "write"}}
	s := Service{DB: &memory{data: records{}}}
	do := func(action, base, op, text string) (Result, error) {
		return s.doAs(a, Input{Action: action, Space: "demo", Page: "p", Block: "b", Base: base, Op: op, Text: text})
	}
	half := strings.Repeat("\x01", blockLimit/2)
	for _, op := range []string{"one", "two"} {
		if _, err := do("append", "", op, half); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := do("append", "", "three", "x"); err != large {
		t.Fatalf("grown past the limit: %v", err)
	}
	r, _ := do("read", "", "", "")
	if r.Current.Text != half+half {
		t.Fatal("refused append applied")
	}
	if _, err := do("replace", r.Current.ID, "four", r.Current.Text+"x"); err != large {
		t.Fatalf("oversized write: %v", err)
	}
	r, err := do("replace", r.Current.ID, "five", r.Current.Text)
	if err != nil {
		t.Fatalf("full block cannot be rewritten: %v", err)
	}
	if n := len(pack(r.Events[0])); n > 100000 {
		t.Fatalf("value of %d bytes exceeds FoundationDB's limit", n)
	}
}

func TestRawBody(t *testing.T) {
	s := testService(t, &memory{data: records{}}, map[[32]byte]Actor{sha256.Sum256([]byte("w")): {"w", map[string]string{"demo": "write"}}})
	h := s.Handler()
	write := `{"action":"append","space":"demo","page":"p","block":"b","op":"o","text":"%s"}`
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"knowledge_append","arguments":{"space":"demo","page":"p","block":"b","op":"o","text":"%s"}}}`
	for _, c := range []struct {
		path, body string
		status     int
	}{
		{"/v1/knowledge", fmt.Sprintf(write, "\xff"), 400},
		{"/mcp", fmt.Sprintf(call, "\xff"), 400},
		{"/v1/knowledge", fmt.Sprintf(write, strings.Repeat("x", maxBody)), 413},
		{"/v1/knowledge", fmt.Sprintf(write, "é"), 200},
		{"/mcp", fmt.Sprintf(call, "é"), 200},
	} {
		r := httptest.NewRequest("POST", "http://localhost"+c.path, strings.NewReader(c.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer w")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Errorf("%s %.90q: got %d want %d", c.path, c.body, w.Code, c.status)
		}
	}
}

// Large pages are cut without losing, repeating or reordering events.
func TestPageLimit(t *testing.T) {
	a := Actor{"w", map[string]string{"demo": "write"}}
	s := Service{DB: &memory{data: records{}}}
	const writes = 21 // the last page ends exactly on the limit
	for i := range writes {
		if _, err := s.doAs(a, Input{Action: "append", Space: "demo", Page: "p", Block: fmt.Sprintf("%02d", i), Op: "o", Text: strings.Repeat("x", blockLimit)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, action := range []string{"changes", "search"} {
		in := Input{Action: action, Space: "demo"}
		if action == "search" {
			in.Query = "x"
		}
		for n := 0; ; {
			r, err := s.doAs(a, in)
			if err != nil || len(r.Events) == 0 {
				t.Fatalf("%s: %d events, %v", action, len(r.Events), err)
			}
			for _, e := range r.Events {
				if e.Block != fmt.Sprintf("%02d", n) {
					t.Fatalf("%s: got block %s want %d", action, e.Block, n)
				}
				n++
			}
			if size := len(pack(r)); size > pageLimit+2*blockLimit {
				t.Fatalf("%s: page of %d bytes", action, size)
			}
			if (r.Cursor == "") != (n == writes) {
				t.Fatalf("%s: cursor %q after %d events", action, r.Cursor, n)
			}
			if r.Cursor == "" {
				break
			}
			in.Cursor = r.Cursor
		}
	}
}

// What an agent reads as text is what was written, on both endpoints; half an emoji is refused.
func TestPlainText(t *testing.T) {
	s := testService(t, &memory{data: records{}}, map[[32]byte]Actor{sha256.Sum256([]byte("w")): {"w", map[string]string{"demo": "write"}}})
	h := s.Handler()
	do := func(path, body string) (int, string) {
		r := httptest.NewRequest("POST", "http://localhost"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer w")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	tool := func(name, args string) (text string, isError bool) {
		_, body := do("/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"knowledge_`+name+`","arguments":`+args+`}}`)
		var out struct {
			Result struct {
				Content []struct{ Text string }
				IsError bool
			}
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil || len(out.Result.Content) != 1 {
			t.Fatalf("unexpected answer: %v %s", err, body)
		}
		return out.Result.Content[0].Text, out.Result.IsError
	}
	at := `"space":"demo","page":"p","block":"b"`
	plain := "if a < b && c > d"
	if code, body := do("/v1/knowledge", `{"action":"append",`+at+`,"op":"one","text":"`+plain+`"}`); code != 200 || !strings.Contains(body, plain) {
		t.Errorf("HTTP write: %d %s", code, body)
	}
	if text, _ := tool("read", "{"+at+"}"); !strings.Contains(text, plain) {
		t.Errorf("MCP read: %s", text)
	}
	cut := at + `,"op":"two","text":"cut \ud83d"`
	if code, body := do("/v1/knowledge", `{"action":"append",`+cut+`}`); code != 400 || !strings.Contains(body, broken.Error()) {
		t.Errorf("HTTP cut emoji: %d %s", code, body)
	}
	if text, isError := tool("append", "{"+cut+"}"); !isError || text != broken.Error() {
		t.Errorf("MCP cut emoji: %v %s", isError, text)
	}
	if text, _ := tool("read", "{"+at+"}"); strings.Contains(text, "cut") {
		t.Errorf("a refused write is stored: %s", text)
	}
}

// These tests read an immutable registry. Block note operations, not the
// preceding DB authentication. No mock lock can be held while the gate is shut.
type gated struct {
	records
	open    chan struct{}
	running atomic.Int64
}

func (g *gated) Update(fn func(Tx) error) error { return fn(g) }
func (g *gated) Range(begin, end string, n int) ([]Row, error) {
	if strings.HasPrefix(begin, "kb2/") {
		g.running.Add(1)
		<-g.open
	}
	return g.records.Range(begin, end, n)
}
func TestAgentSlots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &gated{records: records{}, open: make(chan struct{})}
		policy := map[[32]byte]Actor{}
		for _, id := range []string{"looping", "other"} {
			policy[sha256.Sum256([]byte(id))] = Actor{id, map[string]string{"demo": "read"}}
		}
		h := testService(t, db, policy).Handler()
		call := func(ctx context.Context, id, path string) chan int {
			body := `{"action":"changes","space":"demo"}`
			if path == "/mcp" {
				body = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"knowledge_changes","arguments":{"space":"demo"}}}`
			}
			r := httptest.NewRequestWithContext(ctx, "POST", "http://localhost"+path, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept", "application/json, text/event-stream")
			r.Header.Set("Authorization", "Bearer "+id)
			code := make(chan int, 1)
			go func() {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				code <- w.Code
			}()
			synctest.Wait()
			return code
		}
		running := func(want int64) {
			t.Helper()
			if n := db.running.Load(); n != want {
				t.Fatalf("%d calls reached the database, want %d", n, want)
			}
		}
		bg := t.Context()
		var admitted []chan int
		for i := range agentSlots {
			admitted = append(admitted, call(bg, "looping", []string{"/mcp", "/v1/knowledge"}[i%2]))
		}
		running(agentSlots)
		ctx, hangup := context.WithCancel(bg)
		gone, late := call(ctx, "looping", "/mcp"), call(bg, "looping", "/v1/knowledge")
		running(agentSlots)
		admitted = append(admitted, call(bg, "other", "/v1/knowledge"))
		running(agentSlots + 1)
		hangup()
		synctest.Wait()
		if len(gone) != 1 {
			t.Fatal("a client that hung up still waits")
		}
		time.Sleep(queueWait)
		synctest.Wait()
		if len(late) != 1 || <-late != 429 {
			t.Fatal("no answer after the queue delay")
		}
		admitted = append(admitted, call(bg, "looping", "/mcp"))
		running(agentSlots + 1)
		close(db.open)
		for _, code := range admitted {
			if c := <-code; c != 200 {
				t.Fatalf("admitted call: %d", c)
			}
		}
	})
}

// Many agents at full speed must not exhaust the memory of the process together.
func TestTotalSlots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &gated{records: records{}, open: make(chan struct{})}
		policy := map[[32]byte]Actor{}
		agents := totalSlots/agentSlots + 1
		for i := range agents {
			id := fmt.Sprint("agent-", i)
			policy[sha256.Sum256([]byte(id))] = Actor{id, map[string]string{"demo": "read"}}
		}
		h := testService(t, db, policy).Handler()
		codes := make(chan int, agents*agentSlots)
		call := func(agent int) {
			r := httptest.NewRequest("POST", "http://localhost/v1/knowledge", strings.NewReader(`{"action":"changes","space":"demo"}`))
			r.Header.Set("Authorization", fmt.Sprint("Bearer agent-", agent))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			codes <- w.Code
		}
		for i := range agents * agentSlots {
			go call(i / agentSlots)
			synctest.Wait()
		}
		if n := db.running.Load(); n != totalSlots {
			t.Fatalf("%d calls reached the database, want %d", n, totalSlots)
		}
		time.Sleep(queueWait)
		synctest.Wait()
		if len(codes) != agentSlots {
			t.Fatalf("%d calls refused after the queue delay, want %d", len(codes), agentSlots)
		}
		for range agentSlots {
			if c := <-codes; c != 429 {
				t.Fatalf("late call: %d", c)
			}
		}
		close(db.open)
		synctest.Wait()
		go call(agents - 1)
		synctest.Wait()
		for range totalSlots + 1 {
			if c := <-codes; c != 200 {
				t.Fatalf("admitted call: %d", c)
			}
		}
	})
}

// Unit tests for notes can exercise the transaction body with a synthetic actor.
// All transport tests go through the database registry.
func (s Service) doAs(a Actor, in Input) (Result, error) {
	var out Result
	now := time.Now().UTC()
	err := s.DB.Update(func(tx Tx) error {
		var err error
		out, err = apply(tx, a, in, now)
		return err
	})
	return out, err
}

func testService(t *testing.T, db Store, policy map[[32]byte]Actor) Service {
	t.Helper()
	admin := func(input string, args ...string) {
		t.Helper()
		if err := RunAdmin(db, args, strings.NewReader(input)); err != nil {
			t.Fatal(err)
		}
	}
	admin("", "init")
	for digest, a := range policy {
		admin(fmt.Sprintf("%x", digest), "agent", "add", a.ID, "--digest-file", "-")
		for space, role := range a.Spaces {
			admin("", "grant", a.ID, space, role)
		}
	}
	return Service{DB: db}
}
