//go:build unix

package mnemosyne

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"mnemosyne/internal/federation"
)

type peerRoundTrip func(*http.Request) (*http.Response, error)

func (fn peerRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	return fn(r)
}

type pairFixture struct {
	a, b  federated
	g     agreement
	calls atomic.Int32
}

func f2File(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input")
	if os.WriteFile(path, data, 0600) != nil {
		t.Fatal("writing private fixture")
	}
	return path
}

func f2Admin(t *testing.T, db Store, input string, args ...string) {
	t.Helper()
	if err := RunAdmin(db, args, strings.NewReader(input)); err != nil {
		t.Fatalf("%s failed: %v", args[0], err)
	}
}

func (x *pairFixture) admit(t *testing.T, g agreement, token string) {
	t.Helper()
	f2Admin(t, x.b.DB, string(pack(g)), "federation", "sponsor", "-")
	f2Admin(t, x.a.DB, fmt.Sprintf("%x", sha256.Sum256([]byte(token))), "federation", "accept", f2File(t, pack(g)), "--digest-file", "-")
}

func setupPair(t *testing.T) *pairFixture {
	t.Helper()
	g := agreement{ID: strings.Repeat("c", 32), Origin: strings.Repeat("a", 32), Sponsor: strings.Repeat("b", 32), Subject: "reader", Space: "common", Role: "read", Expires: time.Now().UTC().Add(time.Hour).Format(time.RFC3339)}
	site := func(origin, id, key string) federated {
		s := testService(t, &memory{data: records{}}, map[[32]byte]Actor{sha256.Sum256([]byte(key)): {id, map[string]string{g.Space: "write"}}})
		f2Admin(t, s.DB, "", "federation", "epoch", "-", origin)
		return federated{s, &peers{origin: origin, witness: f2File(t, []byte(origin))}}
	}
	x := &pairFixture{a: site(g.Origin, "editor", "local-a"), b: site(g.Sponsor, g.Subject, "local-b"), g: g}
	x.admit(t, g, "visit")
	x.b.callers = map[string][32]byte{g.Origin: sha256.Sum256([]byte("pair"))}
	h := x.b.handler()
	x.a.sponsors = map[string]sponsorPeer{g.Sponsor: {host: "b.example", token: "pair", client: &http.Client{Transport: peerRoundTrip(func(r *http.Request) (*http.Response, error) {
		x.calls.Add(1)
		data, err := io.ReadAll(r.Body)
		if err != nil || bytes.Contains(data, []byte("private-block")) || bytes.Contains(data, []byte("private-query")) ||
			r.URL.String() != "https://b.example"+statusPath || r.Header.Get("Authorization") != "Bearer pair" {
			t.Error("wrong peer request")
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result(), nil
	})}}}
	return x
}

func queryF2(h http.Handler, g agreement, token string, in Input) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", federation.KnowledgePathV2, bytes.NewReader(pack(in)))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set(federation.OriginHeader, g.Origin)
	r.Header.Set(federation.AdmissionHeader, g.ID)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func f2Note(t *testing.T, s Service, token, base, text string) string {
	t.Helper()
	in := Input{Space: "common", Page: "p", Block: "private-block", Action: "replace", Op: "first", Base: base, Text: text}
	if base != "" {
		in.Op = "second"
	}
	r := httptest.NewRequest("POST", "/v1/knowledge", bytes.NewReader(pack(in)))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var out Result
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Events) != 1 {
		t.Fatal("test write failed")
	}
	return out.Events[0].ID
}
func f2Read() Input { return Input{Space: "common", Page: "p", Block: "private-block", Action: "read"} }
func TestAdmissionRoutes(t *testing.T) {
	x := setupPair(t)
	h := x.a.handler()
	read := f2Read()
	expect := func(g agreement, token string, in Input, want int) {
		t.Helper()
		w := queryF2(h, g, token, in)
		if w.Code != want || (want != 200 && w.Body.Len() != 0) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status=%d want %d", in.Action, w.Code, want)
		}
	}
	for _, action := range []string{"index", "history", "changes", "export", "replace", "append", "archive", "unknown"} {
		in := read
		in.Action = action
		expect(x.g, "visit", in, 403)
	}
	other := read
	other.Space = "other"
	expect(x.g, "visit", other, 403)
	wrong := x.g
	wrong.Origin = x.g.Sponsor
	expect(wrong, "visit", read, 403)
	expect(x.g, "local-a", read, 403)
	if x.calls.Load() != 0 {
		t.Fatal("a local refusal contacted the sponsor")
	}
	for _, handler := range []http.Handler{x.a.Handler(), h} {
		for _, path := range []string{"/v1/knowledge", "/mcp"} {
			r := httptest.NewRequest("POST", path, bytes.NewReader(pack(read)))
			r.Header.Set("Authorization", "Bearer visit")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 401 {
				t.Fatal("admission accepted on local API")
			}
		}
	}
	expect(x.g, "visit", read, 404)
	f2Note(t, x.a.Service, "local-a", "", "private-query")
	expect(x.g, "visit", read, 200)
	expect(x.g, "visit", Input{Action: "search", Space: x.g.Space, Query: "private-query"}, 200)
	if x.calls.Load() != 3 {
		t.Fatal("missing fresh peer consultation")
	}
	f2Admin(t, x.b.DB, "", "federation", "withdraw", x.g.ID)
	expect(x.g, "visit", read, 403)
	next := x.g
	next.ID = strings.Repeat("d", 32)
	x.admit(t, next, "visit2")
	expect(x.g, "visit", read, 403)
	expect(next, "visit", read, 403)
	expect(next, "visit2", read, 200)
	f2Admin(t, x.a.DB, "", "federation", "withdraw", next.ID)
	before := x.calls.Load()
	expect(next, "visit2", read, 403)
	if x.calls.Load() != before {
		t.Fatal("a local withdrawal contacted the sponsor")
	}
}
func TestAdmissionContinuity(t *testing.T) {
	for _, change := range []string{"disable", "rotate", "witness-a", "witness-b", "epoch-a", "epoch-b", "wrong-peer"} {
		t.Run(change, func(t *testing.T) {
			x := setupPair(t)
			h := x.a.handler()
			f2Note(t, x.a.Service, "local-a", "", "private")
			if queryF2(h, x.g, "visit", f2Read()).Code != 200 {
				t.Fatal("initial access")
			}
			want := 403
			next := strings.Repeat("f", 32)
			switch change {
			case "disable":
				f2Admin(t, x.b.DB, "", "agent", "disable", x.g.Subject)
			case "rotate":
				f2Admin(t, x.b.DB, fmt.Sprintf("%x", sha256.Sum256([]byte("other"))), "agent", "rotate", x.g.Subject, "--digest-file", "-")
			case "wrong-peer":
				delete(x.b.callers, x.g.Origin)
			default:
				s := x.a
				if strings.HasSuffix(change, "-b") {
					s = x.b
				}
				if strings.HasPrefix(change, "epoch") {
					f2Admin(t, s.DB, "", "federation", "epoch", s.origin, next)
				} else if os.WriteFile(s.witness, []byte(next), 0600) != nil {
					t.Fatal("changing witness")
				}
				want = 503
			}
			if w := queryF2(h, x.g, "visit", f2Read()); w.Code != want || w.Body.Len() != 0 {
				t.Errorf("status=%d want %d", w.Code, want)
			}
		})
	}
}

func TestAdmissionDecisionDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := setupPair(t)
		peer := x.a.sponsors[x.g.Sponsor]
		start := time.Now()
		check := newCheck(x.g)
		peer.client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		if peer.confirm(t.Context(), check, start) != unavailable || time.Since(start) != 4*time.Second {
			t.Fatal("blocked sponsor exceeded deadline")
		}
		for _, scenario := range []string{"wrong-id", "wrong-subject", "late", "future", "wrong-decision", "invalid"} {
			peer.client.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
				out := permission{Check: check, Decision: "allow", At: time.Now().UTC().Format(time.RFC3339Nano)}
				switch scenario {
				case "wrong-id":
					out.Check.Request = "wrong"
				case "wrong-subject":
					out.Check.Agreement.Subject = "other"
				case "late":
					out.At = time.Now().Add(-2 * time.Second).UTC().Format(time.RFC3339Nano)
				case "future":
					out.At = time.Now().Add(2 * time.Second).UTC().Format(time.RFC3339Nano)
				case "wrong-decision":
					out.Decision = "deny"
				}
				w := httptest.NewRecorder()
				w.Header().Set("Content-Type", "application/json")
				w.Write(pack(out))
				if scenario == "invalid" {
					w.Write(pack(out))
				}
				return w.Result(), nil
			})
			if peer.confirm(t.Context(), check, time.Now()) != unavailable {
				t.Fatalf("accepted %s", scenario)
			}
		}
	})
}

type replayRead struct {
	Store
	delay time.Duration
}

func (r replayRead) Update(fn func(Tx) error) error {
	if err := r.Store.Update(fn); err != nil {
		return err
	}
	time.Sleep(r.delay)
	return r.Store.Update(fn)
}

func TestAdmissionReplayAfterCommit(t *testing.T) {
	for _, test := range []struct {
		name            string
		delay, lifetime time.Duration
	}{
		{"uncertain", 0, time.Hour}, {"elapsed", decisionWindow, time.Hour}, {"expiry", 2 * time.Second, 2 * time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x := setupPair(t)
				f2Note(t, x.a.Service, "local-a", "", "value")
				end := time.Now().UTC().Add(test.lifetime)
				g := x.g
				g.ID = strings.Repeat("f", 32)
				g.Expires = end.Format(time.RFC3339Nano)
				x.admit(t, g, "again")
				x.a.DB = replayRead{x.a.DB, test.delay}
				d := readDecision{check: newCheck(g), digest: sha256.Sum256([]byte("again")), start: time.Now(), expires: end}
				out, err := x.a.read(context.Background(), d, f2Read())
				if err != unavailable || out.Current != nil {
					t.Fatal("reused a decision after an uncertain commit")
				}
			})
		})
	}
}

func TestAdmissionConcurrentReceipts(t *testing.T) {
	x := setupPair(t)
	f2Note(t, x.a.Service, "local-a", "", "value")
	h := x.a.handler()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if w := queryF2(h, x.g, "visit", f2Read()); w.Code != 200 {
				t.Errorf("status %d", w.Code)
			}
		})
	}
	wg.Wait()
	if x.calls.Load() != 8 {
		t.Fatal("status shared across requests")
	}
	err := x.a.DB.Update(func(tx Tx) error {
		begin, end := subtree(receiptPrefix, "")
		rows, err := tx.Range(begin, end, 2)
		var last receipt
		if len(rows) != 1 || json.Unmarshal(rows[0].Value, &last) != nil || last.Decision != "allow" || last.Admission != x.g.ID || last.Until.Sub(last.Checked) > decisionWindow {
			t.Fatal("bad final receipt")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
