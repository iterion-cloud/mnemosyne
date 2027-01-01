package federation

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"mnemosyne/internal/citation"
)

type SearchRequest struct {
	Profile string   `json:"profile"`
	Query   string   `json:"query"`
	Targets []Target `json:"targets"`
}

type SearchResult struct {
	Target     Target   `json:"target"`
	Status     string   `json:"status"`
	References []string `json:"references,omitempty"`
}

// Like wordsOf in notes.go, count fields with at least one letter or number.
// Send the original query so the server handles folding and matching.
func validSearchQuery(query string) bool {
	if len(query) > 4096 || !utf8.ValidString(query) {
		return false
	}
	n := 0
	for word := range strings.FieldsSeq(query) {
		if strings.ContainsFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
			n++
		}
	}
	return n > 0 && n <= 32
}

// Search validates the entire disclosure scope before contacting any origin.
// Each worker owns a result slot, preserving target order regardless of latency.
func (c *Client) Search(ctx context.Context, req SearchRequest) ([]SearchResult, string) {
	if len(req.Targets) == 0 || len(req.Targets) > 8 || !validSearchQuery(req.Query) {
		return nil, "invalid_request"
	}
	seen := map[[2]string]bool{}
	for _, t := range req.Targets {
		key := [2]string{t.Origin, t.Space}
		if seen[key] || !validTarget(req.Profile, t) {
			return nil, "invalid_request"
		}
		seen[key] = true
	}
	for _, t := range req.Targets {
		if !c.allows(req.Profile, t) {
			return nil, "unknown_target"
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	results := make([]SearchResult, len(req.Targets))
	slots := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, t := range req.Targets {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			r := SearchResult{Target: t, Status: "not_attempted"}
			if ctx.Err() == nil {
				r.References, r.Status = c.searchTarget(ctx, t, req.Query)
			}
			results[i] = r
		})
	}
	wg.Wait()
	for _, r := range results {
		if r.Status != "ok" {
			return results, "incomplete"
		}
	}
	return results, "ok"
}

type searchInput struct {
	Action string `json:"action"`
	Space  string `json:"space"`
	Page   string `json:"page,omitempty"`
	Query  string `json:"query"`
	Cursor string `json:"cursor,omitempty"`
}

type searchPage struct {
	Events []searchHit `json:"events"`
	Cursor *string     `json:"cursor"`
}

// A search hit is a current note in a Revision envelope. Its parent is empty
// and the server omits all fields specific to writes.
type searchHit struct {
	Space  string  `json:"space"`
	Page   string  `json:"page"`
	Block  string  `json:"block"`
	Text   string  `json:"text"`
	Author *string `json:"author"`
	At     *string `json:"at"`
	Parent *string `json:"parent"`
	ID     string  `json:"id"`
}

func (h searchHit) validFor(t Target) bool {
	if h.Space != t.Space || h.Parent == nil || *h.Parent != "" || h.Text == "" {
		return false
	}
	if !validMetadata(h.Author, h.At) {
		return false
	}
	return t.Page == "" || h.Page == t.Page || strings.HasPrefix(h.Page, t.Page+"/")
}

var searchCursor = regexp.MustCompile(`^([0-9a-f]{2}){1,500}$`)

func (c *Client) searchTarget(ctx context.Context, t Target, query string) ([]string, string) {
	const maxRefs = 128
	in := searchInput{Action: "search", Space: t.Space, Page: t.Page, Query: query}
	cursors := map[string]bool{}
	notes := map[[2]string]bool{}
	var refs []string
	for range 16 {
		var out searchPage
		if status := c.post(ctx, t, in, &out); status != "ok" {
			return nil, status
		}
		if len(out.Events) > 256 {
			return nil, "invalid_response"
		}
		for _, h := range out.Events {
			key := [2]string{h.Page, h.Block}
			ref := citation.Reference{Origin: t.Origin, Space: h.Space, Page: h.Page, Block: h.Block, Revision: h.ID}.String()
			if notes[key] || !h.validFor(t) || ref == "" {
				return nil, "invalid_response"
			}
			notes[key] = true
			if len(refs) < maxRefs {
				refs = append(refs, ref)
			}
		}
		// Check the entire response even when it exceeds the local result cap.
		if out.Cursor != nil {
			in.Cursor = *out.Cursor
			if !searchCursor.MatchString(in.Cursor) || cursors[in.Cursor] {
				return nil, "invalid_response"
			}
			cursors[in.Cursor] = true
		}
		if len(notes) > maxRefs || (len(refs) == maxRefs && out.Cursor != nil) {
			return refs, "truncated"
		}
		if out.Cursor == nil {
			return refs, "ok"
		}
	}
	return refs, "truncated"
}
