package mnemosyne

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"mnemosyne/internal/citation"
	"mnemosyne/internal/federation"
	"mnemosyne/internal/strictjson"
)

type federated struct {
	Service
	*peers
}

// HandlerWithFederation is opt-in. The local handler never accepts an
// admission as a principal, even on a replica that predates federation.
func (s Service) HandlerWithFederation(path string) (http.Handler, error) {
	p, err := loadPeers(path)
	if err != nil {
		return nil, err
	}
	return (federated{s, p}).handler(), nil
}

func (f federated) handler() http.Handler {
	return f.handlerWithGate(newReadGate())
}

func (f federated) handlerWithGate(reads *admissionGate) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", f.Handler())
	// Separate lanes: waiting on a peer must neither occupy local slots
	// nor prevent us from answering another server's status request.
	mux.Handle("POST "+statusPath, f.limit(f.status, newStatusGate()))
	mux.Handle("POST "+federation.KnowledgePathV2, f.limit(f.knowledge, reads))
	return http.NewCrossOriginProtection().Handler(mux)
}

const (
	federatedLocal   = 16
	federatedInitial = 12 // Leave four local slots for returning decisions.
	federatedWait    = 250 * time.Millisecond
)

var federatedBusy = refusal{http.StatusTooManyRequests, "federation busy"}

// Only local work competes for the smaller transaction budget.
type localBudget struct {
	work, initial chan struct{}
}

func (f federated) limit(fn func(http.ResponseWriter, *http.Request, localBudget) error, gate *admissionGate) http.HandlerFunc {
	budget := localBudget{make(chan struct{}, federatedLocal), make(chan struct{}, federatedInitial)}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !gate.acquire(r.Context()) {
			w.WriteHeader(429)
			return
		}
		defer gate.release()
		if r.Context().Err() != nil {
			w.WriteHeader(429)
			return
		}
		if !f.current() {
			w.WriteHeader(503)
			return
		}
		if err := fn(w, r, budget); err != nil {
			status, _ := explain(err)
			w.WriteHeader(status)
		}
	}
}

// Both acquisitions share one wait limit. Never replace the request context
// or the original decision clock with this queue deadline.
func (b localBudget) run(ctx context.Context, initial bool, fn func() error) error {
	wait, cancel := context.WithTimeout(ctx, federatedWait)
	defer cancel()
	if initial {
		select {
		case b.initial <- struct{}{}:
			defer func() { <-b.initial }()
		case <-wait.Done():
			return federatedBusy
		}
	}
	select {
	case b.work <- struct{}{}:
		defer func() { <-b.work }()
	case <-wait.Done():
		return federatedBusy
	}
	if wait.Err() != nil {
		return federatedBusy
	}
	return fn()
}

func singleHeader(h http.Header, name string) string {
	if v := h.Values(name); len(v) == 1 {
		return v[0]
	}
	return ""
}

func accessDigest(r *http.Request) ([32]byte, bool) {
	token, ok := strings.CutPrefix(singleHeader(r.Header, "Authorization"), "Bearer ")
	if !ok || token == "" || len(token) > 4096 {
		return [32]byte{}, false
	}
	return sha256.Sum256([]byte(token)), true
}

func decodeFederated(r *http.Request, limit int64, dst any) bool {
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	return err == nil && int64(len(data)) <= limit && strictjson.Decode(data, dst)
}

// Only this closed, string-only schema uses the fast path. Re-encoding
// must reproduce every byte (including field names and delimiters).
// strictjson also rejects a literal replacement character. Always fall
// back on the original input, never a partially decoded value.
func decodeStatus(data []byte, dst *statusRequest) bool {
	var check statusRequest
	if dst != nil && json.Unmarshal(data, &check) == nil &&
		!bytes.Contains(data, []byte("\uFFFD")) && bytes.Equal(data, pack(check)) {
		*dst = check
		return true
	}
	return strictjson.Decode(data, dst)
}

func (f federated) status(w http.ResponseWriter, r *http.Request, budget localBudget) error {
	var check statusRequest
	data, err := io.ReadAll(io.LimitReader(r.Body, statusLimit+1))
	if err != nil || len(data) > statusLimit || !decodeStatus(data, &check) || !name.MatchString(check.Request) {
		return invalid
	}
	g := check.Agreement
	digest, ok := accessDigest(r)
	want, known := f.callers[g.Origin]
	if !ok || !known || subtle.ConstantTimeCompare(digest[:], want[:]) != 1 {
		return unauthorized
	}
	var checked time.Time
	err = budget.run(r.Context(), false, func() error {
		return f.DB.Update(func(tx Tx) error {
			checked = time.Now().UTC()
			return sponsored(tx, f.origin, g, checked)
		})
	})
	if err != nil {
		return err
	}
	if !f.current() || r.Context().Err() != nil || !g.active(time.Now().UTC()) {
		return unavailable
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(pack(permission{Check: check, Decision: "allow", At: checked.Format(time.RFC3339Nano)}))
	return nil
}

type federatedInput struct {
	Action string `json:"action"`
	Space  string `json:"space"`
	Page   string `json:"page"`
	Block  string `json:"block"`
	Query  string `json:"query"`
	Cursor string `json:"cursor"`
}

func (fi federatedInput) input() Input {
	return Input{Action: fi.Action, Space: fi.Space, Page: fi.Page, Block: fi.Block, Query: fi.Query, Cursor: fi.Cursor}
}

type readDecision struct {
	check   statusRequest
	digest  [32]byte
	start   time.Time
	expires time.Time
}

// Bound both elapsed and wall-clock time, including on a transaction retry.
func (d readDecision) fresh(ctx context.Context, now time.Time) bool {
	elapsed := now.Sub(d.start)
	return ctx.Err() == nil && elapsed >= 0 && elapsed < decisionWindow &&
		now.UTC().Before(d.start.UTC().Add(decisionWindow)) && now.UTC().Add(clockMargin).Before(d.expires)
}

func (f federated) knowledge(w http.ResponseWriter, r *http.Request, budget localBudget) error {
	id := singleHeader(r.Header, federation.AdmissionHeader)
	if singleHeader(r.Header, federation.OriginHeader) != f.origin || !citation.ValidOrigin(id) {
		return admissionDenied
	}
	digest, ok := accessDigest(r)
	if !ok {
		return unauthorized
	}
	var fi federatedInput
	if !decodeFederated(r, maxBody, &fi) {
		return invalid
	}
	in := fi.input()
	if in.Action != "read" && in.Action != "search" {
		return admissionDenied
	}
	ctx := r.Context()
	var g agreement
	err := budget.run(ctx, true, func() error {
		return f.DB.Update(func(tx Tx) error {
			var err error
			g, err = accepted(tx, f.origin, id, digest, time.Now().UTC())
			return err
		})
	})
	if err != nil {
		return err
	}
	if g.Space != in.Space {
		return admissionDenied
	}
	peer, ok := f.sponsors[g.Sponsor]
	if !ok {
		return unavailable
	}
	expires, ok := g.expiry()
	if !ok {
		return unavailable
	}
	d := readDecision{newCheck(g), digest, time.Now(), expires}
	if !d.fresh(ctx, time.Now()) {
		return admissionDenied
	}
	if err := peer.confirm(ctx, d.check, d.start); err != nil {
		return err
	}
	var body []byte
	err = budget.run(ctx, false, func() error {
		if !d.fresh(ctx, time.Now()) {
			return unavailable
		}
		result, err := f.read(ctx, d, in)
		if err != nil {
			return err
		}
		if in.Action == "read" {
			body = pack(map[string]any{"space": in.Space, "page": in.Page, "block": in.Block, "current": result.Current})
		} else {
			body = pack(result)
		}
		return nil
	})
	if err != nil && err != missing {
		return err
	}
	if !f.current() || !d.fresh(ctx, time.Now()) {
		return unavailable
	}
	w.Header().Set(federation.OriginHeader, f.origin)
	w.Header().Set(federation.AdmissionHeader, id)
	if err == missing {
		return missing
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
	return nil
}

const receiptPrefix = admissionRoot + "last/"

type receipt struct {
	Request, Origin, Sponsor, Admission, Decision string
	Checked, Until                                time.Time
}

// Commit a bounded record even for an authorized miss. Without a mutation
// FoundationDB can complete a read-only transaction at its old snapshot.
// No operation in this callback talks to the peer or reuses a prior result.
func (f federated) read(ctx context.Context, d readDecision, in Input) (Result, error) {
	var out Result
	var outcome error
	staged := false
	g := d.check.Agreement
	if (in.Action != "read" && in.Action != "search") || in.Space != g.Space {
		return Result{}, admissionDenied
	}
	err := f.DB.Update(func(tx Tx) error {
		out, outcome = Result{}, nil
		now := time.Now()
		if !d.fresh(ctx, now) {
			return unavailable
		}
		current, err := accepted(tx, f.origin, g.ID, d.digest, now.UTC())
		if err != nil {
			return err
		}
		if current != g {
			return admissionDenied
		}
		// Once a commit has been attempted, its outcome may be unknown.
		// A new request must obtain a new decision from both parties.
		if staged {
			return unavailable
		}
		// Ephemeral, scoped to this read. No lookup of local grants by ID.
		actor := Actor{ID: g.ID, Spaces: map[string]string{g.Space: "read"}}
		out, outcome = apply(tx, actor, in, now.UTC())
		if outcome != nil && outcome != missing {
			return outcome
		}
		if !d.fresh(ctx, time.Now()) {
			return unavailable
		}
		until := d.start.UTC().Add(decisionWindow)
		if limit := d.expires.Add(-clockMargin); limit.Before(until) {
			until = limit
		}
		tx.Put(receiptPrefix+g.ID, pack(receipt{d.check.Request, g.Origin, g.Sponsor, g.ID, "allow", now.UTC(), until}))
		staged = true
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	if !d.fresh(ctx, time.Now()) {
		return Result{}, unavailable
	}
	return out, outcome
}
