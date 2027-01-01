package main

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"mnemosyne/internal/federation"
)

const (
	origin   = "0123456789abcdef0123456789abcdef"
	revision = origin + origin
	line     = "mnemo/1 " + origin + " Shared methods/CI Cache " + revision
	object   = `{"origin":"` + origin + `","space":"Shared","page":"methods/CI","block":"Cache","revision":"` + revision + `"}`
	invalid  = "{\"status\":\"invalid_request\"}\n"
)

func expect(t *testing.T, args []string, in io.Reader, want int, output string) {
	t.Helper()
	var buf bytes.Buffer
	if code := run(args, in, &buf); code != want || buf.String() != output {
		t.Fatalf("exit %d, want %d, exact output match: %t", code, want, buf.String() == output)
	}
}

func TestOffline(t *testing.T) {
	expect(t, []string{"format"}, strings.NewReader(object), 0, line+"\n")
	for _, ending := range []string{"", "\n", "\r\n"} {
		expect(t, []string{"parse"}, strings.NewReader(line+ending), 0, object+"\n")
	}
	for _, suffix := range []string{" ", "\r", "\n\n", "\r\n\r\n", "\nprivate", "\x00"} {
		expect(t, []string{"parse"}, strings.NewReader(line+suffix), 2, invalid)
	}
	for _, s := range []string{
		"", "{}", object + object, object + " private", object[:len(object)-1],
		strings.Replace(object, revision, revision[:63], 1),
		strings.Replace(object, "methods/CI", "methods//CI", 1),
		strings.Replace(object, `"origin"`, `"Origin"`, 1),
		strings.Replace(object, `"Cache"`, "null", 1),
		strings.Replace(object, `"Cache"`, "\"\\ud800\"", 1),
		`{"private":true,` + object[1:], `{"\u006frigin":"private",` + object[1:],
	} {
		expect(t, []string{"format"}, strings.NewReader(s), 2, invalid)
	}
}

type readFailure struct{}

func (readFailure) Read([]byte) (int, error) { return 0, errors.New("private") }

func TestInputLimits(t *testing.T) {
	padded := object + strings.Repeat(" ", inputLimit-len(object))
	expect(t, []string{"format"}, strings.NewReader(padded), 0, line+"\n")
	expect(t, []string{"format"}, strings.NewReader(padded+" "), 2, invalid)
	for _, args := range [][]string{{"format"}, {"parse"}, {"read", "private"}, {"check", "private"}, {"search", "private"}} {
		data := "{}"
		switch args[0] {
		case "format":
			data = object
		case "parse":
			data = line + "\n"
		}
		expect(t, args, io.MultiReader(strings.NewReader(data), readFailure{}), 2, invalid)
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"private"}, {"parse", "extra"}, {"format", "extra"}, {"read"}, {"check"}, {"search"}, {"search", "path", "extra"}} {
		expect(t, args, readFailure{}, 2, "{\"status\":\"usage\"}\n")
	}
}

func TestRequestBeforeConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent")
	for _, name := range []string{"check", "read", "search"} {
		args := []string{name, path}
		for _, data := range []string{
			"{}{}", `{"profile":"A","profile":"B"}`, `{"profile":null}`, `{"private":"value"}`,
			`{"target":{"host":"one","host":"two"}}`, `{"targets":[{"host":"one","host":"two"}]}`,
			"{}" + strings.Repeat(" ", inputLimit),
		} {
			expect(t, args, strings.NewReader(data), 2, invalid)
		}
		const target = `{"origin":"` + origin + `","host":"demo.example","space":"Shared"}`
		data := `{"profile":"demo","target":` + target + `,"reference":"` + line + `"}`
		if name == "search" {
			data = `{"profile":"demo","targets":[` + target + `],"query":"private"}`
		}
		expect(t, args, strings.NewReader(data), 2, "{\"status\":\"invalid_config\"}\n")
	}
}

func TestLookupExit(t *testing.T) {
	for _, tc := range []struct {
		status      string
		check, read int
	}{
		{"same_id", 0, 0}, {"different_id", 1, 0}, {"archived", 1, 0},
		{"invalid_response", 1, 1}, {"unavailable", 1, 1}, {"timeout", 1, 1},
		{"missing", 1, 1}, {"denied", 1, 1},
		{"unknown_target", 2, 2}, {"invalid_config", 2, 2}, {"invalid_request", 2, 2},
	} {
		// Even a snapshot supplied by mistake must stay out of checks and refusals.
		snapshot := &federation.Snapshot{ID: revision, Text: "private\ntext"}
		for read, want := range map[bool]int{false: tc.check, true: tc.read} {
			var buf bytes.Buffer
			got := writeLookup(&buf, federation.LookupResult{Status: tc.status, Current: snapshot}, read)
			body := `{"status":"` + tc.status + `"`
			if read && want == 0 {
				body += `,"current":{"id":"` + revision + `","text":"private\ntext"}`
			}
			if got != want || buf.String() != body+"}\n" {
				t.Fatalf("unexpected result for %s read=%t", tc.status, read)
			}
		}
	}
}

func TestSearchOutput(t *testing.T) {
	results := []federation.SearchResult{{
		Target: federation.Target{Origin: origin, Host: "demo.example", Space: "Shared"},
		Status: "truncated", References: []string{line},
	}}
	var buf bytes.Buffer
	if code := writeSearch(&buf, results, "incomplete"); code != 1 ||
		buf.String() != `{"status":"incomplete","results":[{"target":{"origin":"`+origin+`","host":"demo.example","space":"Shared"},"status":"truncated","references":["`+line+`"]}]}`+"\n" {
		t.Fatal("incomplete search must retain explicitly truncated citations")
	}
	buf.Reset()
	if writeSearch(&buf, results, "unknown_target") != 2 || buf.String() != "{\"status\":\"unknown_target\"}\n" {
		t.Fatal("local error exposed results")
	}
	buf.Reset()
	if writeSearch(&buf, nil, "ok") != 0 || buf.String() != "{\"status\":\"ok\"}\n" {
		t.Fatal("empty results should be omitted")
	}
}

type shortWriter struct{ err error }

func (w shortWriter) Write(p []byte) (int, error) { return len(p) - 1, w.err }

func TestOutputLimits(t *testing.T) {
	var buf bytes.Buffer
	data := strings.Repeat("x", outputLimit-3) // Two quotes and one LF.
	if writeJSON(&buf, data, 0) != 0 || buf.Len() != outputLimit {
		t.Fatal("exact limit rejected")
	}
	buf.Reset()
	if writeJSON(&buf, data+"x", 0) != 2 || buf.String() != "{\"status\":\"output_error\"}\n" {
		t.Fatal("oversized result was not withheld")
	}
	for _, err := range []error{nil, errors.New("private")} {
		if run([]string{"format"}, strings.NewReader(object), shortWriter{err}) != 2 {
			t.Fatal("short output not reported")
		}
	}
}
