package federation

import (
	"crypto/tls"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func lookupFixture() LookupRequest {
	return LookupRequest{"demo", searchB, "mnemo/1 " + searchB.Origin + " s p n " + searchID}
}

func TestLookupBeforeContact(t *testing.T) {
	c := testClient(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected network call")
		return nil, nil
	})
	req := lookupFixture()
	for _, tc := range []struct {
		change func(*LookupRequest)
		status string
	}{
		{func(r *LookupRequest) { r.Profile = "elsewhere" }, "unknown_target"},
		{func(r *LookupRequest) { r.Target.Host = "elsewhere.test" }, "unknown_target"},
		{func(r *LookupRequest) { r.Target.Space = "elsewhere" }, "unknown_target"},
		{func(r *LookupRequest) { r.Target.Page = "p" }, "invalid_request"},
		{func(r *LookupRequest) { r.Reference += "\n" }, "invalid_request"},
		{func(r *LookupRequest) { r.Reference = strings.Replace(r.Reference, searchB.Origin, searchA.Origin, 1) }, "unknown_target"},
		{func(r *LookupRequest) { r.Reference = strings.Replace(r.Reference, " s ", " other ", 1) }, "unknown_target"},
	} {
		changed := req
		tc.change(&changed)
		if got := c.Lookup(t.Context(), changed, true); got.Status != tc.status || got.Current != nil {
			t.Errorf("expected %s, got %s", tc.status, got.Status)
		}
	}
}

func TestLookupResults(t *testing.T) {
	active := `{"current":{"id":"` + searchID + `","text":"private"}}`
	archived := strings.Replace(active, `"text"`, `"archived":"reason","text"`, 1)
	for _, tc := range []struct {
		code         int
		body, status string
	}{
		{200, active, "same_id"},
		{200, strings.Replace(active, searchID, strings.Repeat("0", 64), 1), "different_id"},
		{200, archived, "archived"},
		{200, `{}`, "invalid_response"},
		{200, strings.Replace(active, searchID, "short", 1), "invalid_response"},
		{200, strings.Replace(archived, "reason", "", 1), "invalid_response"},
		{200, strings.Replace(active, "private", "", 1), "invalid_response"},
		{200, strings.Replace(active, `"text"`, `"at":"bad","text"`, 1), "invalid_response"},
		{200, strings.Replace(active, `"text"`, `"id":"other","text"`, 1), "invalid_response"},
		{200, active + strings.Repeat(" ", responseLimit-len(active)), "same_id"},
		{200, active + strings.Repeat(" ", responseLimit+1-len(active)), "invalid_response"},
		{401, active, "denied"}, {403, active, "denied"}, {404, active, "missing"},
		{429, active, "unavailable"}, {503, active, "unavailable"}, {504, active, "timeout"},
	} {
		c := testClient(func(r *http.Request) (*http.Response, error) {
			data, _ := io.ReadAll(r.Body)
			if string(data) != `{"action":"read","block":"n","page":"p","space":"s"}` || r.URL.String() != "https://b.test/v1/knowledge" ||
				r.Header.Get("Authorization") != "Bearer b.test" || r.Method != "POST" {
				t.Fatal("unexpected read")
			}
			return testReply(tc.code, tc.body)
		})
		for _, read := range []bool{false, true} {
			got := c.Lookup(t.Context(), lookupFixture(), read)
			wantText := read && tc.code == 200 && tc.status != "invalid_response"
			if got.Status != tc.status || (got.Current != nil) != wantText {
				t.Errorf("read %t, status %s, want %s, expected text %t", read, got.Status, tc.status, wantText)
			}
		}
	}
}

func TestNoRedirectOrProxy(t *testing.T) {
	cl, ok := PeerHTTPClient("x25519")
	if !ok {
		t.Fatal("explicit hybrid rejected")
	}
	if cl.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("implicit proxy")
	}
	calls := 0
	cl.Transport = testTransport(func(*http.Request) (*http.Response, error) {
		calls++
		if calls > 1 {
			t.Fatal("followed redirect")
		}
		r, _ := testReply(307, "private")
		r.Header.Set("Location", "https://a.test/different")
		return r, nil
	})
	c := testClient(nil)
	c.origins[searchB.Origin].http = cl
	if got := c.Lookup(t.Context(), lookupFixture(), true); got.Status != "invalid_response" || got.Current != nil || calls != 1 {
		t.Fatal("expected one refused request")
	}
}

func TestPeerHTTPClient(t *testing.T) {
	for _, tc := range []struct {
		exchange string
		group    tls.CurveID
	}{
		{"", p384Hybrid},
		{"p384", p384Hybrid},
		{"x25519", tls.X25519MLKEM768},
		{"other", 0},
	} {
		cl, ok := PeerHTTPClient(tc.exchange)
		if ok != (tc.group != 0) || ok != (cl != nil) {
			t.Fatalf("unexpected support for %q", tc.exchange)
		}
		if !ok {
			continue
		}
		cfg := cl.Transport.(*http.Transport).TLSClientConfig
		if cfg.MinVersion != tls.VersionTLS13 || cfg.InsecureSkipVerify ||
			len(cfg.CurvePreferences) != 1 || cfg.CurvePreferences[0] != tc.group {
			t.Fatalf("unexpected TLS settings for %q", tc.exchange)
		}
	}
}

func TestLookupDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := testClient(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		start := time.Now()
		got := c.Lookup(t.Context(), lookupFixture(), true)
		if time.Since(start) != 10*time.Second || got.Status != "timeout" || got.Current != nil {
			t.Fatal("wrong request timeout")
		}
	})
}
