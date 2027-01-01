// Command mnemo-ref processes one private request on standard input.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"mnemosyne/internal/citation"
	"mnemosyne/internal/federation"
	"mnemosyne/internal/strictjson"
)

const (
	inputLimit  = 64 << 10
	outputLimit = 1 << 20
)

type outcome struct {
	Status  string                    `json:"status"`
	Results []federation.SearchResult `json:"results,omitempty"`
}

func main() {
	// Even standard library transport diagnostics can quote a peer response.
	log.SetOutput(io.Discard)
	// Return the same output error code for a closed pipe as for a full disk.
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout))
}

func run(args []string, in io.Reader, out io.Writer) int {
	if len(args) == 0 {
		return fail(out, "usage")
	}
	switch args[0] {
	case "parse", "format":
		if len(args) != 1 {
			return fail(out, "usage")
		}
	case "check", "read", "search":
		if len(args) != 2 {
			return fail(out, "usage")
		}
	default:
		return fail(out, "usage")
	}

	// Require EOF even when a valid object or line has already arrived.
	data, err := io.ReadAll(io.LimitReader(in, inputLimit+1))
	if err != nil || len(data) > inputLimit {
		return fail(out, "invalid_request")
	}
	var lookup federation.LookupRequest
	var search federation.SearchRequest
	switch args[0] {
	case "format":
		var ref citation.Reference
		if !strictjson.Decode(data, &ref) || !ref.Valid() {
			return fail(out, "invalid_request")
		}
		return writeLine(out, []byte(ref.String()), 0)
	case "parse":
		if line, ok := bytes.CutSuffix(data, []byte("\n")); ok {
			data = bytes.TrimSuffix(line, []byte("\r"))
		}
		ref, ok := citation.Parse(string(data))
		if !ok {
			return fail(out, "invalid_request")
		}
		return writeJSON(out, ref, 0)
	case "search":
		if !strictjson.Decode(data, &search) {
			return fail(out, "invalid_request")
		}
	default:
		if !strictjson.Decode(data, &lookup) {
			return fail(out, "invalid_request")
		}
	}

	client, ok := federation.Open(args[1])
	if !ok {
		return fail(out, "invalid_config")
	}
	defer client.Close()
	ctx := context.Background() // The client owns the request and search deadlines.
	if args[0] == "search" {
		results, status := client.Search(ctx, search)
		return writeSearch(out, results, status)
	}
	read := args[0] == "read"
	return writeLookup(out, client.Lookup(ctx, lookup, read), read)
}

func localError(status string) bool {
	return status == "invalid_request" || status == "unknown_target" || status == "invalid_config"
}

func writeLookup(out io.Writer, result federation.LookupResult, read bool) int {
	if localError(result.Status) {
		return fail(out, result.Status)
	}
	if read && (result.Status == "same_id" || result.Status == "different_id" || result.Status == "archived") {
		return writeJSON(out, result, 0)
	}
	// Never return a snapshot on a check or an unsuccessful read.
	code := 1
	if result.Status == "same_id" {
		code = 0
	}
	return writeJSON(out, outcome{Status: result.Status}, code)
}

func writeSearch(out io.Writer, results []federation.SearchResult, status string) int {
	if localError(status) {
		return fail(out, status)
	}
	code := 1
	if status == "ok" {
		code = 0
	}
	return writeJSON(out, outcome{Status: status, Results: results}, code)
}

func fail(out io.Writer, status string) int {
	return writeJSON(out, outcome{Status: status}, 2)
}

func writeJSON(out io.Writer, value any, code int) int {
	data, err := json.Marshal(value)
	if err != nil || len(data) >= outputLimit {
		return writeLine(out, []byte(`{"status":"output_error"}`), 2)
	}
	return writeLine(out, data, code)
}

func writeLine(out io.Writer, data []byte, code int) int {
	line := append(data, '\n')
	if n, err := out.Write(line); err != nil || n != len(line) {
		return 2
	}
	return code
}
