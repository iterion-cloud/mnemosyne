package mnemosyne

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// A transaction may be retried. Never emit external notifications inside it.
type Tx interface {
	Get(string) ([]byte, error)
	Put(string, []byte)
	Append(string, []byte)
	Scan(prefix, after string, limit int) ([]Row, error)
	Size(prefix string) (int64, error)
}
type Row struct {
	Key   string
	Value []byte
}
type Store interface{ Update(func(Tx) error) error }
type Actor struct {
	ID     string
	Spaces map[string]string
}
type Service struct {
	DB     Store
	Agents map[[32]byte]Actor
}
type Input struct {
	Action string `json:"action,omitempty"`
	Space  string `json:"space"`
	Page   string `json:"page,omitempty"`
	Block  string `json:"block,omitempty"`
	Base   string `json:"base,omitempty"`
	Op     string `json:"op,omitempty"`
	Text   string `json:"text,omitempty"`
	Query  string `json:"query,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}
type Revision struct {
	Input
	Author string    `json:"author"`
	At     time.Time `json:"at"`
	Parent string    `json:"parent"`
	ID     string    `json:"id"`
}
type Snapshot struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type Result struct {
	Current    *Snapshot  `json:"current,omitempty"`
	Events     []Revision `json:"events,omitempty"`
	Cursor     string     `json:"cursor,omitempty"`
	Checkpoint string     `json:"checkpoint,omitempty"`
}

var name = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
var cursor = regexp.MustCompile(`^[0-9a-f]{20}$`)
var invalid = errors.New("invalid request")
var forbidden = errors.New("access denied")
var stale = errors.New("stale revision")
var reused = errors.New("operation id reused")
var missing = errors.New("block not found")
var full = errors.New("space full")
var large = errors.New("block too large: 12000 bytes at most, continue in another block")
var broken = errors.New("text holds U+FFFD, the mark of a cut character: send whole characters")

// Every refusal an agent can act on. Any other error means that the storage failed.
var statuses = map[error]int{invalid: 400, broken: 400, forbidden: 403, missing: 404, stale: 409, reused: 409, large: 413, full: 507}

// Bounds one write and the block it produces: a replace can always rewrite a whole block.
// JSON escaping takes at most six bytes per byte, within FoundationDB's 100 kB value limit.
const blockLimit = 12000

// A page stops at the event that reaches this size, so that an agent can read it whole.
const pageLimit = 32 << 10

// History is immutable, so a space only grows. All spaces share one database: a
// looping agent must hit this limit before it fills the volumes for everyone.
const spaceLimit = 2 << 30

// Agents read this JSON as text: HTML escaping would show them codes instead of "<" and "&".
func pack(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
func spaceRoot(space string) string { return "kb2/" + space + "/" }
func (s Service) Do(a Actor, in Input) (Result, error) {
	var out Result
	role := a.Spaces[in.Space]
	if !name.MatchString(a.ID) || !name.MatchString(in.Space) || (role != "read" && role != "write") {
		return out, forbidden
	}
	root := spaceRoot(in.Space)
	key := in.Page + "/" + in.Block + "/"
	switch in.Action {
	case "changes", "export", "history", "search":
		if in.Cursor != "" && !cursor.MatchString(in.Cursor) {
			return out, invalid
		}
		if in.Action == "search" && strings.TrimSpace(in.Query) == "" {
			return out, invalid
		}
		if in.Action != "history" {
			return page(s.DB, root, in)
		}
	case "read":
	case "replace", "append":
		if role != "write" {
			return out, forbidden
		}
		if !name.MatchString(in.Op) || in.Text == "" || in.Query != "" || in.Cursor != "" || len(in.Base) > 64 || (in.Action == "append" && in.Base != "") {
			return out, invalid
		}
		if len(in.Text) > blockLimit {
			return out, large
		}
		// JSON decoding turns half of a surrogate pair into U+FFFD without an error.
		if strings.ContainsRune(in.Text, utf8.RuneError) {
			return out, broken
		}
	default:
		return out, invalid
	}
	if !name.MatchString(in.Page) || !name.MatchString(in.Block) {
		return out, invalid
	}
	if in.Action == "history" {
		return page(s.DB, root+"history/"+key, in)
	}
	now := time.Now().UTC()
	err := s.DB.Update(func(tx Tx) error {
		out = Result{}
		head := root + "current/" + key
		var state Snapshot
		data, err := tx.Get(head)
		if err != nil {
			return err
		}
		if data != nil {
			if err = json.Unmarshal(data, &state); err != nil {
				return err
			}
		}
		if in.Action == "read" {
			if data == nil {
				return missing
			}
			out.Current = &state
			return nil
		}
		op := root + "op/" + key + in.Op
		old, err := tx.Get(op)
		if err != nil {
			return err
		}
		if old != nil {
			var r Revision
			if err = json.Unmarshal(old, &r); err != nil {
				return err
			}
			if r.Input != in || r.Author != a.ID {
				return reused
			}
			out.Events = []Revision{r}
			return nil
		}
		if in.Action == "replace" && state.ID != in.Base {
			out.Current = &state
			return stale
		}
		size, err := tx.Size(root)
		if err != nil {
			return err
		}
		if size > spaceLimit {
			return full
		}
		r := Revision{Input: in, Author: a.ID, At: now, Parent: state.ID}
		sum := sha256.Sum256(pack(r))
		r.ID = hex.EncodeToString(sum[:])
		state.ID = r.ID
		if in.Action == "append" {
			state.Text += in.Text
		} else {
			state.Text = in.Text
		}
		if len(state.Text) > blockLimit {
			return large
		}
		tx.Put(head, pack(state))
		tx.Put(op, pack(r))
		tx.Append(root+"events/", pack(r))
		tx.Append(root+"history/"+key+"events/", pack(r))
		out.Events = []Revision{r}
		return nil
	})
	return out, err
}

// Search the current revision only. Advance even across a page with no hits.
func page(db Store, root string, in Input) (Result, error) {
	var out Result
	err := db.Update(func(tx Tx) error {
		out = Result{}
		prefix := root + "events/"
		after, err := hex.DecodeString(in.Cursor)
		if err != nil {
			return invalid
		}
		rows, err := tx.Scan(prefix, string(after), 17)
		if err != nil {
			return err
		}
		more, size := len(rows) > 16, 0
		if more {
			rows = rows[:16]
		}
		out.Checkpoint = in.Cursor
		for i, row := range rows {
			out.Checkpoint = hex.EncodeToString([]byte(strings.TrimPrefix(row.Key, prefix)))
			var r Revision
			if err = json.Unmarshal(row.Value, &r); err != nil {
				return err
			}
			if in.Action == "search" {
				val, e := tx.Get(root + "current/" + r.Page + "/" + r.Block + "/")
				if e != nil {
					return e
				}
				var snap Snapshot
				if e = json.Unmarshal(val, &snap); e != nil {
					return e
				}
				if snap.ID != r.ID || !strings.Contains(strings.ToLower(snap.Text), strings.ToLower(in.Query)) {
					continue
				}
				// The hit carries the current revision ID: pair it with the whole current
				// text, or a replace built from this hit would drop the earlier appends.
				r.Text = snap.Text
			}
			out.Events = append(out.Events, r)
			if size += len(pack(r)); size >= pageLimit {
				more = more || i+1 < len(rows)
				break
			}
		}
		if more {
			out.Cursor = out.Checkpoint
		}
		return nil
	})
	return out, err
}
func (s Service) serveKnowledge(w http.ResponseWriter, _ *http.Request, a Actor, body []byte) {
	var in Input
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, invalid.Error(), 400)
		return
	}
	result, err := s.Do(a, in)
	status := 200
	if err != nil {
		if status = statuses[err]; status == 0 {
			http.Error(w, "storage unavailable", 503)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err != nil {
		w.Write(pack(map[string]any{"error": err.Error(), "current": result.Current}))
		return
	}
	w.Write(pack(result))
}
