//go:build federation && linux && go1.26

//go:debug tlssecpmlkem=1

package mnemosyne

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mnemosyne/internal/citation"
	"mnemosyne/internal/federation"
)

// Exercise the command and both handlers using isolated in-memory registries.
func TestFederatedReaders(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if os.WriteFile(path, data, 0600) != nil {
			t.Fatal("writing fixture")
		}
		return path
	}
	bin := filepath.Join(dir, "mnemo-ref")
	if err := exec.Command("go", "build", "-o", bin, "./cmd/mnemo-ref").Run(); err != nil {
		t.Fatal("building the reader:", err)
	}
	var cfg []map[string]any
	var roots []byte
	start := func(id, reader, exchange string, group tls.CurveID) (*desk, federation.Target) {
		t.Helper()
		s := testService(t, &memory{data: records{}}, map[[32]byte]Actor{
			sha256.Sum256([]byte("w")):    {"w", map[string]string{"demo": "write"}},
			sha256.Sum256([]byte(reader)): {"guest", map[string]string{"demo": "read"}},
		})
		h := s.Handler()
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.TLS.Version != tls.VersionTLS13 || r.TLS.CurveID != group || r.Header.Get("Authorization") != "Bearer "+reader {
				t.Error("unexpected transport or reader")
				w.WriteHeader(403)
				return
			}
			h.ServeHTTP(w, r)
		}))
		t.Cleanup(server.Close)
		roots = append(roots, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})...)
		host := strings.TrimPrefix(server.URL, "https://")
		entry := map[string]any{"origin": id, "host": host, "spaces": []string{"demo"}, "token_file": write(id, []byte(reader))}
		if exchange != "" {
			entry["exchange"] = exchange
		}
		cfg = append(cfg, entry)
		return &desk{t: t, s: s, space: "demo"}, federation.Target{Origin: id, Host: host, Space: "demo"}
	}
	a, home := start(strings.Repeat("a", 32), "guest-a", "", tls.SecP384r1MLKEM1024)
	b, other := start(strings.Repeat("b", 32), "guest-b", "x25519", tls.X25519MLKEM768)
	profile := write("profile", pack(map[string]any{"profile": "pilot", "origins": cfg}))
	ca := write("roots.pem", roots)
	run := func(action string, request any, want int) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, action, profile)
		cmd.Env = []string{"SSL_CERT_FILE=" + ca, "SSL_CERT_DIR=" + dir}
		cmd.Stdin = bytes.NewReader(pack(request))
		data, _ := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
			var out struct{ Status string }
			json.Unmarshal(data, &out)
			t.Fatalf("%s (%s): %v, want %d", action, out.Status, cmd.ProcessState, want)
		}
		return data
	}
	// Start at MCP, then check the exact revision by HTTP.
	a.note("p", "b", "cache A")
	idB := b.note("p", "b", "cache B")
	mcpRead := func(s Service) *Snapshot {
		t.Helper()
		var rpc struct {
			Result struct{ StructuredContent Result }
		}
		mcp := post(s, `{"name":"knowledge_read","arguments":{"space":"demo","page":"p","block":"b"}}`)
		if json.Unmarshal([]byte(mcp), &rpc) != nil || rpc.Result.StructuredContent.Current == nil {
			t.Fatal("MCP read failed")
		}
		return rpc.Result.StructuredContent.Current
	}
	ref := citation.Reference{Origin: home.Origin, Space: "demo", Page: "p", Block: "b", Revision: mcpRead(a.s).ID}
	lookup := federation.LookupRequest{Profile: "pilot", Target: home, Reference: ref.String()}
	check := func(status string, code int) {
		t.Helper()
		if string(run("check", lookup, code)) != `{"status":"`+status+`"}`+"\n" {
			t.Fatal("unexpected comparison, or private content in the response")
		}
	}
	check("same_id", 0)
	// All of A's first page precedes p/b and none of it matches. The
	// command must follow A's real cursor without sending it to B.
	for i := range searchReads {
		a.note("earlier", strconv.Itoa(i), "filler")
	}
	search := federation.SearchRequest{Profile: "pilot", Query: "cache", Targets: []federation.Target{home, other}}
	var found struct{ Results []federation.SearchResult }
	data := run("search", search, 0)
	if json.Unmarshal(data, &found) != nil || len(found.Results) != 2 || bytes.Contains(data, []byte("cache")) {
		t.Fatal("unexpected search output")
	}
	for i, want := range []string{ref.Revision, idB} {
		hit := found.Results[i]
		if len(hit.References) != 1 {
			t.Fatal("missing result")
		}
		got, ok := citation.Parse(hit.References[0])
		if !ok || got.Origin != search.Targets[i].Origin || got.Revision != want {
			t.Fatal("crossed origins")
		}
	}
	// The second citation from HTTP must resolve to the same revision via MCP.
	otherRef, ok := citation.Parse(found.Results[1].References[0])
	if !ok || mcpRead(b.s).ID != otherRef.Revision {
		t.Fatal("MCP and HTTP disagree")
	}
	id := a.do(Input{Action: "replace", Page: "p", Block: "b", Base: ref.Revision, Text: "cache A2"}).Events[0].ID
	check("different_id", 1)
	var read federation.LookupResult
	if json.Unmarshal(run("read", lookup, 0), &read) != nil || read.Current == nil || read.Current.ID != id || read.Current.Text != "cache A2" {
		t.Fatal("expected current text on explicit read")
	}
	a.do(Input{Action: "archive", Page: "p", Block: "b", Base: id, Text: "moved"})
	check("archived", 1)
	if err := RunAdmin(a.s.DB, []string{"revoke", "guest", "demo"}, strings.NewReader("")); err != nil {
		t.Fatal("revoke failed")
	}
	check("denied", 1)
	found.Results = nil
	if json.Unmarshal(run("search", search, 1), &found) != nil || len(found.Results) != 2 || found.Results[0].Status != "denied" || found.Results[0].References != nil || found.Results[1].Status != "ok" {
		t.Fatal("one refusal must preserve the other origin")
	}
}
