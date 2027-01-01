package federation

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	return f(r)
}

var (
	searchA  = Target{Origin: strings.Repeat("a", 32), Host: "a.test", Space: "s", Page: "p"}
	searchB  = Target{Origin: strings.Repeat("b", 32), Host: "b.test", Space: "s"}
	searchID = strings.Repeat("1", 64)
)

func testClient(rt testTransport) *Client {
	c := &Client{profile: "demo", origins: map[string]*origin{}}
	for _, t := range []Target{searchA, searchB} {
		c.origins[t.Origin] = &origin{host: t.Host, spaces: map[string]bool{"s": true}, token: t.Host, http: &http.Client{Transport: rt}}
	}
	return c
}

func testReply(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func hitJSON(block string) string {
	return fmt.Sprintf(`{"space":"s","page":"p/sub","block":%q,"id":%q,"text":"private","parent":"","author":"agent","at":"2026-12-30T12:00:00Z"}`, block, searchID)
}

func TestSearchBeforeContact(t *testing.T) {
	c := testClient(func(*http.Request) (*http.Response, error) {
		t.Error("unexpected request")
		return testReply(200, "{}")
	})
	bad := searchB
	bad.Page = "a//b"
	unknown := searchB
	unknown.Host = "other.test"
	repeat := searchA
	repeat.Page = "another"
	for _, req := range []SearchRequest{
		{"demo", "word", nil},
		{"demo", "word", make([]Target, 9)},
		{"demo", "word", []Target{searchA, bad}},
		{"demo", "word", []Target{searchA, repeat}},
		{"demo", " « -- » ", []Target{searchA}},
		{"demo", strings.Repeat("é", 2049), []Target{searchA}},
		{"demo", strings.Repeat("x ", 33), []Target{searchA}},
	} {
		if r, status := c.Search(t.Context(), req); status != "invalid_request" || r != nil {
			t.Errorf("malformed request: %s", status)
		}
	}
	for _, req := range []SearchRequest{
		{"other", "word", []Target{searchA}},
		{"demo", "word", []Target{searchA, unknown}},
	} {
		if r, status := c.Search(t.Context(), req); status != "unknown_target" || r != nil {
			t.Errorf("unauthorised request: %s", status)
		}
	}
	if !validSearchQuery(strings.Repeat("é", 2048)) || !validSearchQuery(strings.Repeat("« été » ", 32)) {
		t.Fatal("inclusive query limits")
	}
}

func TestSearchOrigins(t *testing.T) {
	const query = "été"
	var a, b atomic.Int32
	c := testClient(func(r *http.Request) (*http.Response, error) {
		var in map[string]string
		if r.Method != "POST" || r.URL.Path != "/v1/knowledge" || r.Header.Get("Authorization") != "Bearer "+r.URL.Host ||
			json.NewDecoder(r.Body).Decode(&in) != nil || in["action"] != "search" || in["space"] != "s" || in["query"] != query {
			t.Error("wrong request")
		}
		if r.URL.Host == searchA.Host {
			if in["page"] != "p" {
				t.Error("lost folder")
			}
			if a.Add(1) == 1 {
				if len(in) != 4 {
					t.Error("extra fields")
				}
				return testReply(200, `{"cursor":"a1"}`)
			}
			if len(in) != 5 || in["cursor"] != "a1" {
				t.Error("wrong continuation")
			}
		} else if b.Add(1) != 1 || len(in) != 3 {
			t.Error("unexpected request to B")
		}
		return testReply(200, `{"events":[`+hitJSON("n1")+","+hitJSON("n2")+`]}`)
	})
	req := SearchRequest{"demo", query, []Target{searchA, searchB}}
	r, status := c.Search(t.Context(), req)
	if status != "ok" || len(r) != 2 || a.Load() != 2 || b.Load() != 1 {
		t.Fatalf("search: %s", status)
	}
	for i, target := range req.Targets {
		prefix := "mnemo/1 " + target.Origin + " s p/sub "
		if r[i].Status != "ok" || r[i].Target != target || !slices.Equal(r[i].References, []string{prefix + "n1 " + searchID, prefix + "n2 " + searchID}) {
			t.Error("wrong references or order")
		}
	}
}

func TestSearchDiscardOnFailure(t *testing.T) {
	hit := hitJSON("later")
	events := func(h string) string { return `{"events":[` + h + `]}` }
	for _, tc := range []struct {
		code         int
		body, status string
	}{
		{403, "private", "denied"},
		{503, "private", "unavailable"},
		{200, `{"cursor":"a1"}`, "invalid_response"},
		{200, `{"cursor":"a"}`, "invalid_response"},
		{200, `{"cursor":"AA"}`, "invalid_response"},
		{200, `{"events":null}`, "invalid_response"},
		{200, `{"checkpoint":"00"}`, "invalid_response"},
		{200, events(hitJSON("first")), "invalid_response"},
		{200, events(strings.Replace(hit, `"s"`, `"other"`, 1)), "invalid_response"},
		{200, events(strings.Replace(hit, "p/sub", "p-other", 1)), "invalid_response"},
		{200, events(strings.Replace(hit, "later", "a.b", 1)), "invalid_response"},
		{200, events(strings.Replace(hit, searchID, "1234", 1)), "invalid_response"},
		{200, events(strings.Replace(hit, "agent", "a.b", 1)), "invalid_response"},
		{200, events(strings.Replace(hit, "2026", "000", 1)), "invalid_response"},
		{200, events(strings.Replace(hit, `"text":"private",`, "", 1)), "invalid_response"},
		{200, events(strings.Replace(hit, `"parent":"",`, "", 1)), "invalid_response"},
	} {
		var calls atomic.Int32
		c := testClient(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == searchB.Host {
				return testReply(200, events(hit))
			}
			switch calls.Add(1) {
			case 1:
				return testReply(200, `{"events":[`+hitJSON("first")+`],"cursor":"a1"}`)
			case 2:
				return testReply(200, `{"cursor":"b2"}`)
			default:
				return testReply(tc.code, tc.body)
			}
		})
		r, status := c.Search(t.Context(), SearchRequest{"demo", "word", []Target{searchA, searchB}})
		if status != "incomplete" || calls.Load() != 3 || r[0].Status != tc.status || r[0].References != nil || r[1].Status != "ok" || len(r[1].References) != 1 {
			t.Errorf("expected isolated failure %s", tc.status)
		}
	}
}

// The server still returns notes written before the 12000-byte write limit.
func TestSearchLegacyText(t *testing.T) {
	hit := strings.Replace(hitJSON("old"), "private", strings.Repeat("x", 12001), 1)
	c := testClient(func(*http.Request) (*http.Response, error) {
		return testReply(200, `{"events":[`+hit+`]}`)
	})
	r, status := c.Search(t.Context(), SearchRequest{"demo", "x", []Target{searchA}})
	if status != "ok" || len(r[0].References) != 1 || !strings.HasSuffix(r[0].References[0], " old "+searchID) {
		t.Fatal("expected a citation even for a note above the new write limit")
	}
}

// A hit can take the page past 32 KiB. Escaping may even take it beyond
// the server's 96000-byte request limit, which does not apply to replies.
func TestSearchEscapedPage(t *testing.T) {
	var hits []string
	short := strings.Repeat("x", 10400)
	for i, text := range []string{short, short, short, strings.Repeat(`\u0001`, 12000)} {
		hits = append(hits, strings.Replace(hitJSON(fmt.Sprint(i)), "private", text, 1))
	}
	c := testClient(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == searchB.Host {
			return testReply(200, "{}")
		}
		return testReply(200, `{"events":[`+strings.Join(hits, ",")+`]}`)
	})
	r, status := c.Search(t.Context(), SearchRequest{"demo", "p", []Target{searchA, searchB}})
	if status != "ok" || len(r[0].References) != 4 || len(r[1].References) != 0 {
		t.Fatal("expected four hits and one empty page")
	}
}

func TestSearchLimits(t *testing.T) {
	for _, tc := range []struct {
		pages, hits, want int
		more              bool
		status            string
	}{
		{1, 0, 0, false, "ok"},
		{16, 1, 16, false, "ok"},
		{16, 1, 16, true, "truncated"},
		{1, 128, 128, false, "ok"},
		{1, 128, 128, true, "truncated"},
		{1, 129, 128, false, "truncated"},
	} {
		n := 0
		c := testClient(func(*http.Request) (*http.Response, error) {
			n++
			var hits []string
			for i := range tc.hits {
				hits = append(hits, hitJSON(fmt.Sprintf("n%02d_%03d", n, i)))
			}
			cursor := ""
			if n < tc.pages || tc.more {
				cursor = fmt.Sprintf(`,"cursor":"%02x"`, n)
			}
			return testReply(200, `{"events":[`+strings.Join(hits, ",")+`]`+cursor+`}`)
		})
		r, status := c.Search(t.Context(), SearchRequest{"demo", "word", []Target{searchA}})
		if n != tc.pages || r[0].Status != tc.status || len(r[0].References) != tc.want || (status == "ok") != (tc.status == "ok") {
			t.Errorf("limits: %+v", tc)
		}
	}
}

func TestSearchDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		c := testClient(func(r *http.Request) (*http.Response, error) {
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-time.After(8 * time.Second):
				return testReply(200, fmt.Sprintf(`{"cursor":"%02x"}`, int(time.Since(start).Seconds())))
			}
		})
		req := SearchRequest{Profile: "demo", Query: "word"}
		for i := range 8 {
			target := searchA
			target.Space = fmt.Sprint(i)
			c.origins[target.Origin].spaces[target.Space] = true
			req.Targets = append(req.Targets, target)
		}
		r, status := c.Search(t.Context(), req)
		if status != "incomplete" || len(r) != 8 || time.Since(start) != 30*time.Second {
			t.Fatal("wrong overall timeout")
		}
		for i, result := range r {
			want := "timeout"
			if i >= 4 {
				want = "not_attempted"
			}
			if result.Status != want {
				t.Errorf("target %d: %s, expected %s", i, result.Status, want)
			}
		}
	})
}
