package mnemosyne

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A transaction may be retried. Never emit external notifications inside it.
type Tx interface {
	Get(string) ([]byte, error)
	Put(string, []byte)
	Delete(string)
	Append(string, []byte)
	// The rows from begin, included, to end, excluded, in key order.
	Range(begin, end string, limit int) ([]Row, error)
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
type Service struct{ DB Store }
type Input struct {
	Action string `json:"action,omitempty" jsonschema:"set by the tool, leave empty"`
	Space  string `json:"space" jsonschema:"space name, as listed in the server instructions"`
	Page   string `json:"page,omitempty" jsonschema:"folder path, four levels at most, such as projets/alpaga/ci"`
	Block  string `json:"block,omitempty" jsonschema:"name of the note in its folder"`
	Base   string `json:"base,omitempty" jsonschema:"id of the version you read, for replace and archive; empty to create"`
	Op     string `json:"op,omitempty" jsonschema:"unique write ID on this note (1-80 characters, a-z A-Z 0-9 _ -). If the reply is lost, resend the exact request as the same author"`
	Text   string `json:"text,omitempty" jsonschema:"Markdown, 12000 bytes at most; the first line is the note's line in the index"`
	Query  string `json:"query,omitempty" jsonschema:"words that must all appear in the name or the text of the note"`
	Cursor string `json:"cursor,omitempty" jsonschema:"cursor of the previous answer, to get what follows"`
}
type Revision struct {
	Input
	Author string    `json:"author,omitempty"`
	At     time.Time `json:"at,omitzero"`
	Parent string    `json:"parent"`
	ID     string    `json:"id"`
}
type Snapshot struct {
	ID     string    `json:"id"`
	Text   string    `json:"text"`
	Author string    `json:"author,omitempty"`
	At     time.Time `json:"at,omitzero"`
	// Why the note left the index and the search. A replace brings it back.
	Archived string `json:"archived,omitempty"`
}
type Result struct {
	Index      string     `json:"index,omitempty"`
	Current    *Snapshot  `json:"current,omitempty"`
	Events     []Revision `json:"events,omitempty"`
	Cursor     string     `json:"cursor,omitempty"`
	Checkpoint string     `json:"checkpoint,omitempty"`
}

var name = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
var folder = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}(/[a-zA-Z0-9_-]{1,80}){0,3}$`)
var cursor = regexp.MustCompile(`^([0-9a-f]{2}){1,500}$`)

// A refusal tells the agent what to change. Any other error means that the storage failed.
type refusal struct {
	status int
	text   string
}

func (r refusal) Error() string { return r.text }

// The status and the text of an answer that failed.
func explain(err error) (int, string) {
	if r := (refusal{}); errors.As(err, &r) {
		return r.status, r.text
	}
	return 503, "storage unavailable"
}

const names = "1 to 80 characters among a-z A-Z 0-9 _ -"

var invalid = refusal{400, "invalid request: one JSON object, in UTF-8, with known fields only"}
var badAction = refusal{400, "action: one of index, read, search, replace, append, archive, history, changes, export"}
var badPage = refusal{400, "page: one to four names joined by /, each of " + names}
var badBlock = refusal{400, "block: the name of one note, " + names + "; to see a whole folder, use index with page"}
var badScope = refusal{400, "block: refused here; give page to stay in one folder, or use read or history for one note"}
var badOp = refusal{400, "op: required to write, an identifier of " + names + ", used once"}
var badText = refusal{400, "text: required to write; for archive, it is the reason"}
var badBase = refusal{400, "base: the id of the version you read, for replace and archive only; archive requires it"}
var badQuery = refusal{400, fmt.Sprintf("query: the words to look for, 1 to %d, required by search and refused elsewhere", searchWords)}
var badCursor = refusal{400, "cursor: the one of the previous answer, with the same action, space, page and query"}
var broken = refusal{400, "text holds U+FFFD, the mark of a cut character: send whole characters"}
var readonly = refusal{403, "access denied: you can only read this space"}
var missing = refusal{404, "note not found"}
var stale = refusal{409, "stale revision: the note exists or changed; read it again, merge, then send its id as base"}
var unborn = refusal{409, "stale revision: no note at this address; leave base empty to create it"}
var reused = refusal{409, "operation id reused: if the outcome is uncertain, check the op, author and arguments in this note's history before writing again. Use a new op for a different write."}
var archived = refusal{409, "note archived: read why, then replace it or write elsewhere"}
var large = refusal{413, fmt.Sprintf("block too large: %d bytes at most, continue in another block", blockLimit)}
var wordy = refusal{413, fmt.Sprintf("reason too long: %d bytes at most", reasonLimit)}
var full = refusal{507, "space full"}

// An agent only learns the names of its own spaces.
func forbidden(a Actor) refusal {
	return refusal{403, "access denied: your spaces are " + strings.Join(slices.Sorted(maps.Keys(a.Spaces)), ", ")}
}

// Bounds one write and the block it produces: a replace can always rewrite a whole block.
// JSON escaping takes at most six bytes per byte, within FoundationDB's 100 kB value limit.
const blockLimit = 12000

// An archived block keeps its text beside the reason: both must fit in one value.
const reasonLimit = 1000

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

// Read both the credential and the grant in the transaction that uses them.
// On every retry discard the previous result, including any private snapshot.
func (s Service) Do(p principal, in Input) (Result, error) {
	var out Result
	now := time.Now().UTC()
	err := s.DB.Update(func(tx Tx) error {
		out = Result{}
		a, err := authorize(tx, p, in.Space)
		if err != nil {
			return err
		}
		out, err = apply(tx, a, in, now)
		return err
	})
	return out, err
}

func apply(tx Tx, a Actor, in Input, now time.Time) (Result, error) {
	var out Result
	role := a.Spaces[in.Space]
	if !name.MatchString(a.ID) || !name.MatchString(in.Space) || (role != "read" && role != "write") {
		return out, forbidden(a)
	}
	if in.Page != "" && !folder.MatchString(in.Page) {
		return out, badPage
	}
	if in.Query != "" && in.Action != "search" {
		return out, badQuery
	}
	// Ignored, they would answer another question than the one asked.
	if in.Base != "" && in.Action != "replace" && in.Action != "archive" {
		return out, badBase
	}
	root := spaceRoot(in.Space)
	key := noteKey(in.Page, in.Block)
	switch in.Action {
	case "changes", "export", "history", "search", "index":
		if in.Cursor != "" && !cursor.MatchString(in.Cursor) {
			return out, badCursor
		}
		if in.Block != "" && in.Action != "history" {
			return out, badScope
		}
		switch in.Action {
		case "search":
			return search(tx, root, in)
		case "index":
			return index(tx, root, in)
		case "changes", "export":
			return page(tx, root, in)
		}
	case "read":
		if in.Cursor != "" {
			return out, badCursor
		}
	case "replace", "append", "archive":
		if role != "write" {
			return out, readonly
		}
		if !name.MatchString(in.Op) {
			return out, badOp
		}
		if in.Text == "" {
			return out, badText
		}
		if in.Cursor != "" {
			return out, badCursor
		}
		if len(in.Base) > 64 || (in.Action == "archive" && in.Base == "") {
			return out, badBase
		}
		if in.Action == "archive" && len(in.Text) > reasonLimit {
			return out, wordy
		}
		if len(in.Text) > blockLimit {
			return out, large
		}
		// JSON decoding turns half of a surrogate pair into U+FFFD without an error.
		if strings.ContainsRune(in.Text, utf8.RuneError) {
			return out, broken
		}
	default:
		return out, badAction
	}
	if in.Page == "" {
		return out, badPage
	}
	if !name.MatchString(in.Block) {
		return out, badBlock
	}
	if in.Action == "history" {
		return page(tx, root+"history/"+key, in)
	}
	head := root + "current/" + key
	var state Snapshot
	data, err := tx.Get(head)
	if err != nil {
		return out, err
	}
	if data != nil {
		if err = json.Unmarshal(data, &state); err != nil {
			return out, err
		}
	}
	if in.Action == "read" {
		if data == nil {
			return out, missing
		}
		out.Current = &state
		return out, nil
	}
	op := root + "op/" + key + in.Op
	old, err := tx.Get(op)
	if err != nil {
		return out, err
	}
	if old != nil {
		var r Revision
		if err = json.Unmarshal(old, &r); err != nil {
			return out, err
		}
		if r.Input != in || r.Author != a.ID {
			return out, reused
		}
		out.Events = []Revision{r}
		return out, nil
	}
	if data == nil && in.Action == "archive" {
		return out, missing
	}
	if data == nil && in.Base != "" {
		return out, unborn
	}
	if in.Action != "append" && state.ID != in.Base {
		out.Current = &state
		return out, stale
	}
	if in.Action == "append" && state.Archived != "" {
		out.Current = &state
		return out, archived
	}
	size, err := tx.Size(root)
	if err != nil {
		return out, err
	}
	if size > spaceLimit {
		return out, full
	}
	r := Revision{Input: in, Author: a.ID, At: now, Parent: state.ID}
	sum := sha256.Sum256(pack(r))
	r.ID = hex.EncodeToString(sum[:])
	state.ID, state.Author, state.At = r.ID, r.Author, r.At
	// Each note writes its own index line, in the same transaction: the index is never
	// late, and two notes never compete for it.
	entry := root + "index/" + key
	switch in.Action {
	case "append":
		state.Text += in.Text
	case "replace":
		state.Text, state.Archived = in.Text, ""
	case "archive":
		state.Archived = in.Text
	}
	// A block from before the limit can still be retired.
	if in.Action != "archive" && len(state.Text) > blockLimit {
		return out, large
	}
	if state.Archived != "" {
		tx.Delete(entry)
	} else {
		tx.Put(entry, pack(line{title(state.Text), now}))
	}
	tx.Put(head, pack(state))
	tx.Put(op, pack(r))
	tx.Append(root+"events/", pack(r))
	tx.Append(root+"history/"+key+"events/", pack(r))
	out.Events = []Revision{r}
	return out, nil
}

// The events of a space, of a folder or of a note. Advance even across a page with no hits.
func page(tx Tx, root string, in Input) (Result, error) {
	var out Result
	prefix := root + "events/"
	// The position of an event is its versionstamp. One of another action would lead past the
	// end of the stream, and answer "nothing new" for ever.
	after, err := hex.DecodeString(in.Cursor)
	if err != nil || (len(after) != 0 && len(after) != 10) {
		return out, badCursor
	}
	// The cursor is exclusive. A versionstamp may start with 0xff.
	_, end := subtree(prefix, "")
	rows, err := tx.Range(prefix+string(after)+"\x00", end, 17)
	if err != nil {
		return out, err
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
			return out, err
		}
		if !within(r.Page, in.Page) {
			continue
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
	return out, nil
}
func (s Service) serveKnowledge(w http.ResponseWriter, _ *http.Request, a principal, body []byte) {
	var in Input
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, invalid.Error(), 400)
		return
	}
	result, err := s.Do(a, in)
	status, text := 200, ""
	if err != nil {
		if status, text = explain(err); status == 503 {
			http.Error(w, text, status)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err != nil {
		w.Write(pack(map[string]any{"error": text, "current": result.Current}))
		return
	}
	w.Write(pack(result))
}
