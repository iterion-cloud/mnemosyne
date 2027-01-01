package federation

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

const testAdmission = "cccccccccccccccccccccccccccccccc"

func TestAdmissionBeforeContact(t *testing.T) {
	c := testClient(func(*http.Request) (*http.Response, error) {
		t.Error("unexpected request")
		return testReply(403, "")
	})
	for _, tc := range []struct {
		profile, target, status string
	}{
		{testAdmission, "", "unknown_target"},
		{"", testAdmission, "unknown_target"},
		{testAdmission, strings.Repeat("d", 32), "unknown_target"},
		{testAdmission, searchB.Origin, "invalid_request"},
		{testAdmission, strings.ToUpper(testAdmission), "invalid_request"},
		{testAdmission, testAdmission[1:], "invalid_request"},
	} {
		c.origins[searchB.Origin].admission = tc.profile
		req := lookupFixture()
		req.Target.Admission = tc.target
		if got := c.Lookup(t.Context(), req, true); got.Status != tc.status || got.Current != nil {
			t.Errorf("lookup: expected %s, got %s", tc.status, got.Status)
		}
		// Even the valid first target must not receive the query.
		search := SearchRequest{"demo", "word", []Target{searchA, req.Target}}
		if r, status := c.Search(t.Context(), search); status != tc.status || r != nil {
			t.Errorf("search: expected %s, got %s", tc.status, status)
		}
	}
}

func checkAdmissionRequest(t *testing.T, r *http.Request, body string) {
	t.Helper()
	data, err := io.ReadAll(r.Body)
	if err != nil || string(data) != body || r.Method != "POST" || r.URL.String() != "https://b.test/v2/knowledge" ||
		r.Header.Get("Authorization") != "Bearer b.test" ||
		!slices.Equal(r.Header.Values("Mnemosyne-Origin"), []string{searchB.Origin}) ||
		!slices.Equal(r.Header.Values("Mnemosyne-Admission"), []string{testAdmission}) {
		t.Error("unexpected F2 request")
	}
}

func admissionReply(code int, body string) *http.Response {
	reply, _ := testReply(code, body)
	reply.Header.Set(OriginHeader, searchB.Origin)
	reply.Header.Set(AdmissionHeader, testAdmission)
	return reply
}

func TestAdmissionLookup(t *testing.T) {
	req := lookupFixture()
	req.Target.Admission = testAdmission
	const address = `"space":"s","page":"p","block":"n",`
	body := `{` + address + `"current":{"id":"` + searchID + `","text":"private"}}`
	check := func(code int, data string, change func(http.Header), want string) {
		t.Helper()
		calls := 0
		c := testClient(func(r *http.Request) (*http.Response, error) {
			calls++
			checkAdmissionRequest(t, r, `{"action":"read","block":"n","page":"p","space":"s"}`)
			reply := admissionReply(code, data)
			if change != nil {
				change(reply.Header)
			}
			return reply, nil
		})
		c.origins[searchB.Origin].admission = testAdmission
		for _, read := range []bool{false, true} {
			got := c.Lookup(t.Context(), req, read)
			wantText := read && (want == "same_id" || want == "different_id")
			if got.Status != want || (got.Current != nil) != wantText {
				t.Errorf("HTTP %d, read=%t: got %s, expected %s with text=%t", code, read, got.Status, want, wantText)
			}
		}
		if calls != 2 {
			t.Error("expected a single request per lookup")
		}
	}
	check(200, body, nil, "same_id")
	check(200, strings.Replace(body, searchID, strings.Repeat("0", 64), 1), nil, "different_id")
	check(404, "", nil, "missing")
	noEcho := func(h http.Header) {
		h.Del(OriginHeader)
		h.Del(AdmissionHeader)
	}
	check(403, body, noEcho, "denied")
	check(503, body, noEcho, "unavailable")
	for _, code := range []int{200, 404} {
		check(code, body, noEcho, "invalid_response")
		for _, header := range []string{OriginHeader, AdmissionHeader} {
			check(code, body, func(h http.Header) { h.Del(header) }, "invalid_response")
			check(code, body, func(h http.Header) { h.Set(header, searchA.Origin) }, "invalid_response")
			check(code, body, func(h http.Header) { h.Add(header, h.Get(header)) }, "invalid_response")
		}
	}
	for _, field := range []string{address, `"s"`, `"p"`, `"n"`} {
		replacement := `"other"`
		if field == address {
			replacement = "" // An F1 reply with matching headers.
		}
		check(200, strings.Replace(body, field, replacement, 1), nil, "invalid_response")
	}
}

func TestAdmissionSearchPages(t *testing.T) {
	federated := searchB
	federated.Admission = testAdmission
	req := SearchRequest{"demo", "word", []Target{searchA, federated}}
	for _, want := range []string{"ok", "denied", "invalid_response"} {
		var calls atomic.Int32
		c := testClient(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == searchA.Host {
				if r.URL.Path != "/v1/knowledge" || r.Header.Values(OriginHeader) != nil || r.Header.Values(AdmissionHeader) != nil {
					t.Error("F1 request changed")
				}
				return testReply(200, `{"events":[`+hitJSON("local")+`]}`)
			}
			if calls.Add(1) == 1 {
				checkAdmissionRequest(t, r, `{"action":"search","space":"s","query":"word"}`)
				return admissionReply(200, `{"events":[`+hitJSON("one")+`],"cursor":"ab"}`), nil
			}
			checkAdmissionRequest(t, r, `{"action":"search","space":"s","query":"word","cursor":"ab"}`)
			switch want {
			case "denied":
				return testReply(403, "private")
			case "invalid_response":
				return testReply(200, "{}") // Missing echoes on page two.
			default:
				return admissionReply(200, `{"events":[`+hitJSON("two")+`]}`), nil
			}
		})
		c.origins[federated.Origin].admission = testAdmission
		got, status := c.Search(t.Context(), req)
		if len(got) != 2 || calls.Load() != 2 || got[0].Status != "ok" || len(got[0].References) != 1 ||
			got[1].Target != federated || got[1].Status != want {
			t.Fatalf("unexpected result for second page %s", want)
		}
		if want == "ok" {
			prefix := "mnemo/1 " + searchB.Origin + " s p/sub "
			if status != "ok" || !slices.Equal(got[1].References, []string{prefix + "one " + searchID, prefix + "two " + searchID}) {
				t.Error("expected unchanged citations without admission")
			}
		} else if status != "incomplete" || got[1].References != nil {
			t.Error("retained results from a failed origin")
		}
	}
}
