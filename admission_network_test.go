//go:build federation && linux && go1.26

package mnemosyne

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"mnemosyne/internal/citation"
	"mnemosyne/internal/federation"
)

// Exercise the real reader, two independent registries and both HTTPS hops.
// No external listener, service or credentials are required.
func TestBilateralReader(t *testing.T) {
	x := setupPair(t)
	g := x.g
	first := f2Note(t, x.a.Service, "local-a", "", "cargo one")
	other := f2Note(t, x.b.Service, "local-b", "", "cargo local")
	const serviceKey = "private-fixture-for-a-single-direction-0123456789"
	digest := sha256.Sum256([]byte(serviceKey))
	bCfg := f2File(t, pack(map[string]any{"origin_file": x.b.witness, "callers": []map[string]string{{"origin": g.Origin, "digest_file": f2File(t, []byte(fmt.Sprintf("%x", digest)))}}}))
	bHandler, err := x.b.HandlerWithFederation(bCfg)
	if err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	listen := func(h http.Handler) *httptest.Server {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.TLS.Version != tls.VersionTLS13 || r.TLS.CurveID != tls.SecP384r1MLKEM1024 {
				t.Error("wrong negotiated transport")
				w.WriteHeader(403)
				return
			}
			if r.URL.Path == statusPath {
				count.Add(1)
			}
			h.ServeHTTP(w, r)
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	b := listen(bHandler)
	host := func(s *httptest.Server) string { return strings.TrimPrefix(s.URL, "https://") }
	aCfg := f2File(t, pack(map[string]any{"origin_file": x.a.witness, "sponsors": []map[string]string{{"origin": g.Sponsor, "host": host(b), "token_file": f2File(t, []byte(serviceKey))}}}))
	p, err := loadPeers(aCfg)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(b.Certificate())
	tr := p.sponsors[g.Sponsor].client.Transport.(*http.Transport)
	reader, ok := federation.PeerHTTPClient("")
	if !ok || tr.MaxIdleConnsPerHost != 112 || reader.Transport.(*http.Transport).MaxIdleConnsPerHost != 0 {
		t.Fatal("wrong status or reader connection pool")
	}
	tr.TLSClientConfig.RootCAs = roots
	a := listen(federated{x.a.Service, p}.handler())
	profile := f2File(t, pack(map[string]any{"profile": "lab", "origins": []map[string]any{
		{"origin": g.Origin, "host": host(a), "spaces": []string{g.Space}, "admission": g.ID, "token_file": f2File(t, []byte("visit"))},
		{"origin": g.Sponsor, "host": host(b), "spaces": []string{g.Space}, "token_file": f2File(t, []byte("local-b"))},
	}}))
	var certs []byte
	for _, s := range []*httptest.Server{a, b} {
		certs = append(certs, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})...)
	}
	ca := f2File(t, certs)
	bin := t.TempDir() + "/mnemo-ref"
	if err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./cmd/mnemo-ref").Run(); err != nil {
		t.Fatal("building reader", err)
	}
	run := func(action string, req any, wantCode int, reply any) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, action, profile)
		cmd.Env = []string{"SSL_CERT_FILE=" + ca, "SSL_CERT_DIR=" + t.TempDir()}
		cmd.Stdin = bytes.NewReader(pack(req))
		out, _ := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != wantCode || json.Unmarshal(out, reply) != nil {
			t.Fatalf("%s failed, process %v", action, cmd.ProcessState)
		}
	}
	target := federation.Target{Origin: g.Origin, Host: host(a), Space: g.Space, Admission: g.ID}
	home := federation.Target{Origin: g.Sponsor, Host: host(b), Space: g.Space}
	ref := citation.Reference{Origin: g.Origin, Space: g.Space, Page: "p", Block: "private-block", Revision: first}
	lookup := federation.LookupRequest{Profile: "lab", Target: target, Reference: ref.String()}
	read := func(status, id string) {
		t.Helper()
		code := 0
		if id == "" {
			code = 1
		}
		var result federation.LookupResult
		run("read", lookup, code, &result)
		if result.Status != status || (id == "" && result.Current != nil) || (id != "" && (result.Current == nil || result.Current.ID != id)) {
			t.Fatalf("unexpected result, state=%q", result.Status)
		}
	}
	read("same_id", first)
	second := f2Note(t, x.a.Service, "local-a", first, "cargo two")
	read("different_id", second)
	var found struct {
		Status  string
		Results []federation.SearchResult
	}
	run("search", federation.SearchRequest{Profile: "lab", Query: "cargo", Targets: []federation.Target{target, home}}, 0, &found)
	ref.Revision = second
	if found.Status != "ok" || len(found.Results) != 2 || len(found.Results[0].References) != 1 || found.Results[0].References[0] != ref.String() {
		t.Fatal("wrong remote search hit")
	}
	ref.Origin = g.Sponsor
	ref.Revision = other
	if len(found.Results[1].References) != 1 || found.Results[1].References[0] != ref.String() {
		t.Fatal("wrong local search hit")
	}
	f2Admin(t, x.b.DB, "", "federation", "withdraw", g.ID)
	read("denied", "")
	if count.Load() != 4 {
		t.Fatal("expected a fresh bilateral check for every call")
	}
	b.Close()
	read("unavailable", "")
	f2Admin(t, x.a.DB, "", "federation", "withdraw", g.ID)
	read("denied", "")
}
