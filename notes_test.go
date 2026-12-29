package mnemosyne

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// One writer on one space.
type desk struct {
	t     *testing.T
	s     Service
	space string
	ops   int
}

func (d *desk) try(in Input) (Result, error) {
	in.Space = d.space
	if in.Text != "" && in.Op == "" {
		d.ops++
		in.Op = fmt.Sprint("op-", d.ops)
	}
	return d.s.Do(Actor{"w", map[string]string{d.space: "write"}}, in)
}
func (d *desk) do(in Input) Result {
	d.t.Helper()
	r, err := d.try(in)
	if err != nil {
		d.t.Fatalf("%s %s/%s: %v", in.Action, in.Page, in.Block, err)
	}
	return r
}
func (d *desk) refuse(want error, in Input) {
	d.t.Helper()
	if _, err := d.try(in); err != want {
		d.t.Fatalf("%s %s/%s: got %v want %v", in.Action, in.Page, in.Block, err, want)
	}
}
func (d *desk) note(page, block, text string) string {
	d.t.Helper()
	return d.do(Input{Action: "replace", Page: page, Block: block, Text: text}).Events[0].ID
}

// The names found, all pages of the answer together.
func (d *desk) names(in Input) (names []string) {
	d.t.Helper()
	for {
		r := d.do(in)
		for _, e := range r.Events {
			names = append(names, e.Page+"/"+e.Block)
		}
		if in.Cursor = r.Cursor; in.Cursor == "" {
			return names
		}
	}
}
func (d *desk) index(page string) string {
	d.t.Helper()
	text := d.do(Input{Action: "index", Page: page}).Index
	if len(text) > indexLimit || !utf8.ValidString(text) {
		d.t.Fatalf("index of %d bytes", len(text))
	}
	return text
}
func same(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// The whole life of a small tree. Also run on FoundationDB: key order decides what a folder holds.
func tree(t *testing.T, db Store, space string) {
	d := &desk{t: t, s: Service{DB: db}, space: space}
	today := time.Now().UTC().Format(time.DateOnly)
	if got := d.index(""); got != "Index de "+space+" : aucune note.\n" {
		t.Fatal(got)
	}
	d.note("a", "b", "# Une note\n\nfait commun")
	d.note("a/b", "c", "Sous le dossier du même nom\nfait commun")
	d.note("a/b", "events", "Nom réservé ailleurs")
	d.note("a/b", "a-propos", "## Le dossier b\nplus de détail")
	d.note("a-b", "c", "Voisin par le nom, fait commun")
	d.note("a0", "c", "Autre voisin, fait commun")
	old := d.note("a/b/c/d", "e", "Quatrième niveau")
	head := "Index de " + space
	where := " Une ligne de dossier donne page, le nom après le tiret donne block.\n"
	want := head + " : 6 notes." + where +
		"a (1 note)\n- b : Une note (" + today + ")\n" +
		"a/b : Le dossier b (2 notes)\n- events : Nom réservé ailleurs (" + today + ")\n- c : Sous le dossier du même nom (" + today + ")\n" +
		"a/b/c/d (1 note)\n- e : Quatrième niveau (" + today + ")\n" +
		"a-b (1 note)\n- c : Voisin par le nom, fait commun (" + today + ")\n" +
		"a0 (1 note)\n- c : Autre voisin, fait commun (" + today + ")\n"
	if got := d.index(""); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := d.index("a/b/c"); got != head+", dossier a/b/c : 1 note."+where+"a/b/c/d (1 note)\n- e : Quatrième niveau ("+today+")\n" {
		t.Fatal(got)
	}
	// A note and a folder of the same name stay apart.
	if r := d.do(Input{Action: "history", Page: "a", Block: "b"}); len(r.Events) != 1 || r.Events[0].Page != "a" {
		t.Fatalf("mixed histories: %+v", r.Events)
	}
	same(t, d.names(Input{Action: "changes", Page: "a"}), []string{"a/b", "a/b/c", "a/b/events", "a/b/a-propos", "a/b/c/d/e"})
	same(t, d.names(Input{Action: "search", Query: "commun"}), []string{"a-b/c", "a/b/c", "a/b", "a0/c"})
	same(t, d.names(Input{Action: "search", Query: "commun", Page: "a"}), []string{"a/b/c", "a/b"})
	same(t, d.names(Input{Action: "search", Query: "COMMUN dossier", Page: "a"}), []string{"a/b/c"})
	same(t, d.names(Input{Action: "search", Query: "commun absent"}), nil)
	same(t, d.names(Input{Action: "search", Query: "a/b/events"}), []string{"a/b/events"})
	// Archived, it leaves the index and the search but can still be read, with the reason.
	d.do(Input{Action: "archive", Page: "a/b/c/d", Block: "e", Base: old, Text: "Déplacée vers [[a0/c]]"})
	if got := d.index("a/b/c"); !strings.HasSuffix(got, "aucune note.\n") {
		t.Fatal(got)
	}
	same(t, d.names(Input{Action: "search", Query: "quatrième"}), nil)
	same(t, d.names(Input{Action: "search", Query: "déplacée"}), nil)
	gone := d.do(Input{Action: "read", Page: "a/b/c/d", Block: "e"}).Current
	if gone.Text != "Quatrième niveau" || gone.Archived != "Déplacée vers [[a0/c]]" || gone.Author != "w" || gone.At.IsZero() {
		t.Fatalf("%+v", gone)
	}
	d.refuse(archived, Input{Action: "append", Page: "a/b/c/d", Block: "e", Text: "suite"})
	d.do(Input{Action: "replace", Page: "a/b/c/d", Block: "e", Base: gone.ID, Text: "De retour"})
	if back := d.do(Input{Action: "read", Page: "a/b/c/d", Block: "e"}).Current; back.Archived != "" || !strings.Contains(d.index("a/b/c/d"), "- e : De retour (") {
		t.Fatalf("%+v", back)
	}
	if h := d.do(Input{Action: "history", Page: "a/b/c/d", Block: "e"}).Events; len(h) != 3 || h[1].Action != "archive" || h[1].Parent != old {
		t.Fatalf("%+v", h)
	}
	// Appends keep the title.
	d.do(Input{Action: "append", Page: "a", Block: "b", Text: "\n# Autre titre"})
	if got := d.index("a"); !strings.Contains(got, "- b : Une note (") {
		t.Fatal(got)
	}
}
func TestTree(t *testing.T) { tree(t, &memory{data: records{}}, "demo") }

func TestFolderNames(t *testing.T) {
	d := &desk{t: t, s: Service{DB: &memory{data: records{}}}, space: "demo"}
	for _, page := range []string{"/a", "a/", "a//b", "a.b", "a/b/c/d/e", "a/../b", "é", "a b", "a\n", strings.Repeat("x", 81)} {
		for _, action := range []string{"replace", "read", "history", "search", "changes", "export", "index"} {
			in := Input{Action: action, Page: page, Block: "b", Query: "q"}
			if action == "replace" {
				in.Text = "x"
			}
			if action != "search" {
				in.Query = ""
			}
			if action != "replace" && action != "read" && action != "history" {
				in.Block = ""
			}
			d.refuse(badPage, in)
		}
	}
	d.refuse(badPage, Input{Action: "read", Block: "b"})
	d.refuse(badBlock, Input{Action: "read", Page: "a"})
	d.refuse(badBlock, Input{Action: "replace", Page: "a", Block: "b/c", Text: "x"})
	d.refuse(badBlock, Input{Action: "history", Page: "a"})
	for _, action := range []string{"index", "search", "changes", "export"} {
		in := Input{Action: action, Page: "a", Block: "b"}
		if action == "search" {
			in.Query = "x"
		}
		d.refuse(badScope, in)
	}
}

// An agent corrects its call from the text alone: each refusal names the field at fault.
func TestRefusals(t *testing.T) {
	d := &desk{t: t, s: Service{DB: &memory{data: records{}}}, space: "demo"}
	id := d.note("p", "b", "x")
	for _, c := range []struct {
		field string
		in    Input
	}{
		{"action", Input{Action: "delete", Page: "p", Block: "b"}},
		{"op", Input{Action: "replace", Page: "p", Block: "c", Op: "relais-3.2", Text: "x"}},
		{"text", Input{Action: "replace", Page: "p", Block: "c", Op: "o"}},
		{"base", Input{Action: "append", Page: "p", Block: "b", Base: id, Text: "x"}},
		{"base", Input{Action: "replace", Page: "p", Block: "b", Base: strings.Repeat("a", 65), Text: "x"}},
		{"query", Input{Action: "index", Query: "words"}},
		{"query", Input{Action: "search"}},
		{"cursor", Input{Action: "index", Cursor: "00"}},
		{"cursor", Input{Action: "replace", Page: "p", Block: "c", Cursor: "00", Text: "x"}},
		{"cursor", Input{Action: "changes", Cursor: "zz"}},
	} {
		_, err := d.try(c.in)
		if status, text := explain(err); status != 400 || !strings.HasPrefix(text, c.field+": ") {
			t.Errorf("%+v: got %d %q", c.in, status, text)
		}
	}
	a := Actor{"w", map[string]string{"zoo": "read", "demo": "write"}}
	_, err := d.s.Do(a, Input{Action: "index", Space: "default"})
	if status, text := explain(err); status != 403 || text != "access denied: your spaces are demo, zoo" {
		t.Error(status, text)
	}
	if status, text := explain(fmt.Errorf("network: %w", errors.New("secret detail"))); status != 503 || text != "storage unavailable" {
		t.Error(status, text)
	}
}

func TestArchiveGuards(t *testing.T) {
	d := &desk{t: t, s: Service{DB: &memory{data: records{}}}, space: "demo"}
	first := d.note("p", "b", strings.Repeat("\x01", blockLimit))
	d.refuse(badBase, Input{Action: "archive", Page: "p", Block: "b", Text: "no base"})
	d.refuse(badText, Input{Action: "archive", Page: "p", Block: "b", Base: first, Op: "o"})
	d.refuse(missing, Input{Action: "archive", Page: "p", Block: "absent", Base: first, Text: "r"})
	d.refuse(stale, Input{Action: "archive", Page: "p", Block: "b", Base: "other", Text: "r"})
	d.refuse(wordy, Input{Action: "archive", Page: "p", Block: "b", Base: first, Text: strings.Repeat("x", reasonLimit+1)})
	again := Input{Action: "archive", Page: "p", Block: "b", Base: first, Text: strings.Repeat("\x01", reasonLimit), Op: "same"}
	if a, b := d.do(again), d.do(again); a.Events[0].ID != b.Events[0].ID {
		t.Fatal("replay applied twice")
	}
	if n := len(d.s.DB.(*memory).data["kb2/demo/current/p/b/"]); n > 100000 {
		t.Fatalf("value of %d bytes exceeds FoundationDB's limit", n)
	}
	reader := Actor{"r", map[string]string{"demo": "read"}}
	if _, err := d.s.Do(reader, Input{Action: "archive", Space: "demo", Page: "p", Block: "b", Base: first, Op: "x", Text: "r"}); err != readonly {
		t.Fatal(err)
	}
	if _, err := d.s.Do(reader, Input{Action: "index", Space: "demo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.s.Do(reader, Input{Action: "index", Space: "other"}); err != forbidden(reader) {
		t.Fatal(err)
	}
}

// Fills the index without going through writes, one second apart: the last one is the newest.
func filled(folders map[string]int, text string) *memory {
	db := &memory{data: records{}}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for page, notes := range folders {
		for i := range notes {
			db.data["kb2/demo/index/"+noteKey(page, fmt.Sprintf("n%04d", i))] = pack(line{text, at.Add(time.Duration(i) * time.Second)})
		}
	}
	return db
}

func TestIndexFolds(t *testing.T) {
	text := strings.Repeat("é", 100)
	db := filled(map[string]int{"small": 3, "p/big": 80, "p/bigger": 95, "q": 20}, text)
	d := &desk{t: t, s: Service{DB: db}, space: "demo"}
	d.note("p/bigger", "a-propos", "Le plus gros")
	got := d.index("")
	for _, l := range []string{" : 198 notes.", "\np/big (80 notes)\n- n0079", "\np/bigger : Le plus gros (95 notes, à ouvrir)\nq (20 notes)\n- n0019", "\nsmall (3 notes)\n- n0002 : " + text + " (2026-01-01)\n- n0001"} {
		if !strings.Contains(got, l) {
			t.Errorf("missing %q", l)
		}
	}
	if n := strings.Count(got, "\n- "); n != 103 {
		t.Errorf("%d notes shown", n)
	}
	// Opened, it shows its notes, and no other folder.
	if got = d.index("p/bigger"); strings.Count(got, "\n- n") != 95 || strings.Contains(got, "p/big (") {
		t.Error(got)
	}
	// Too long alone: the newest stay, and the cut is told.
	d.s.DB = filled(map[string]int{"huge": 300, "huge/sub": 200}, text)
	got = d.index("huge")
	shown := strings.Count(got, "\n- n")
	if shown < 100 || !strings.Contains(got, "\n- n0299") || strings.Contains(got, "\n- n0000") || !strings.Contains(got, cut+"huge/sub (200 notes, à ouvrir)\n") {
		t.Errorf("%d shown: %s", shown, got)
	}
	// Wherever the cut falls, the line that tells it finds its place.
	for n := range 40 {
		d.s.DB = filled(map[string]int{"huge": 300}, strings.Repeat("x", 80+n))
		if got = d.index("huge"); !strings.HasSuffix(got, cut) || strings.Contains(got, "un seul niveau") {
			t.Fatalf("title of %d bytes: %.200s", 80+n, got)
		}
	}
}

func TestIndexLevels(t *testing.T) {
	folders := map[string]int{"top": 150, "top/one": 100, "top/two/deep": 99, "top/two/deeper": 1, "top-side": 700, "other/x": 2}
	d := &desk{t: t, s: Service{DB: filled(folders, "Titre")}, space: "demo"}
	d.note("top", "a-propos", "Le sommet")
	if got, want := d.index(""), "Index de demo, un seul niveau : ouvrez un dossier avec page, ou cherchez.\nother (2 notes, à ouvrir)\ntop-side (100 notes ou plus, à ouvrir)\ntop : Le sommet (100 notes ou plus, à ouvrir)\n"; got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	// Many short folders: their lines alone exceed the budget.
	wide := map[string]int{"top": 150}
	for i := range 600 {
		wide[fmt.Sprintf("top/%s%03d", strings.Repeat("f", 60), i)] = 1
	}
	d.s.DB = filled(wide, "Titre")
	got := d.index("top")
	if !strings.Contains(got, "un seul niveau") || !strings.HasSuffix(got, "… d'autres dossiers suivent : ouvrez-en un avec page, ou cherchez.\n") {
		t.Fatal(got)
	}
	folders["top"], folders["top/more"] = 101, 1000
	d.s.DB = filled(folders, "Titre")
	d.note("top/one", "a-propos", "Premier")
	got = d.index("top")
	head := "Index de demo, dossier top, un seul niveau : ouvrez un dossier avec page, ou cherchez.\ntop/more (100 notes ou plus, à ouvrir)\ntop/one : Premier (100 notes ou plus, à ouvrir)\ntop/two (100 notes ou plus, à ouvrir)\ntop (100 notes)\n- n0099 : Titre (2026-01-01)\n"
	if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, cut) || strings.Count(got, "\n- n") != 100 {
		t.Fatal(got)
	}
}

func TestTitle(t *testing.T) {
	for text, want := range map[string]string{
		"# Piège : à savoir\nsuite":          "Piège : à savoir",
		"\n \n###\n  ##  Deux  \n":           "Deux",
		"C# et F#":                           "C# et F#",
		" \n#\n":                             "(sans titre)",
		"a\u2028- faux : (2026)\tb\x1b[1m\r": "a - faux : (2026) b [1m",
		strings.Repeat("é", 150):             strings.Repeat("é", 150),
		strings.Repeat("é", 151):             strings.Repeat("é", 149) + "…",
	} {
		if got := title(text); got != want {
			t.Errorf("%.40q: got %q want %q", text, got, want)
		}
	}
}

// Every note is read once, across pages, whatever its number of versions.
func TestSearchPages(t *testing.T) {
	d := &desk{t: t, s: Service{DB: &memory{data: records{}}}, space: "demo"}
	var want []string
	for i := range 2*searchReads + 5 {
		block, text := fmt.Sprintf("n%04d", i), "rien"
		if i%7 == 0 || i == 2*searchReads+4 {
			text, want = "trouvé", append(want, "p/"+block)
		}
		id := d.note("p", block, text)
		d.do(Input{Action: "replace", Page: "p", Block: block, Base: id, Text: text + " encore"})
	}
	same(t, d.names(Input{Action: "search", Query: "trouvé"}), want)
	r := d.do(Input{Action: "search", Query: "absent"})
	if len(r.Events) != 0 || r.Cursor == "" || r.Checkpoint != "" {
		t.Fatalf("%+v", r)
	}
	// Exactly one call's worth of notes remains.
	left := hex.EncodeToString([]byte(fmt.Sprintf("p/n%04d/", searchReads+4)))
	if last := d.do(Input{Action: "search", Query: "absent", Cursor: left}); last.Cursor != "" {
		t.Fatal("a finished search announces more")
	}
	d.refuse(badQuery, Input{Action: "search", Query: " "})
	for _, c := range []string{"zz", "0", r.Cursor, hex.EncodeToString([]byte("q0")), hex.EncodeToString([]byte("\xff"))} {
		page := "q"
		if c != r.Cursor {
			page = "p"
		}
		d.refuse(badCursor, Input{Action: "search", Query: "x", Page: page, Cursor: c})
	}
}

// What an agent receives by connecting is what makes it use the memory at all.
func TestGuide(t *testing.T) {
	spaces := map[string]string{"zoo": "read", "commun": "write"}
	s := Service{DB: &memory{data: records{}}, Agents: map[[32]byte]Actor{sha256.Sum256([]byte("w")): {"w", spaces}, sha256.Sum256([]byte("o")): {"o", map[string]string{"cache": "read"}}}}
	h := s.Handler()
	call := func(method, params string, out any) string {
		t.Helper()
		r := httptest.NewRequest("POST", "http://localhost/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer w")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if err := json.Unmarshal(w.Body.Bytes(), out); w.Code != 200 || err != nil {
			t.Fatal(w.Code, w.Body, err)
		}
		return w.Body.String()
	}
	var hello struct{ Result struct{ Instructions string } }
	call("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}`, &hello)
	text := hello.Result.Instructions
	first, rest, _ := strings.Cut(text, "\n\n")
	if n := utf8.RuneCountInString(first); n < 100 || n > 512 || !strings.Contains(first, "`knowledge_index`") {
		t.Fatalf("first paragraph of %d characters", n)
	}
	// Room for about ten more spaces under the 4096 characters that Claude Code keeps.
	if n := utf8.RuneCountInString(text); n > 3000 {
		t.Fatalf("%d characters", n)
	}
	if !strings.HasPrefix(rest, "Tes espaces : `commun` (lecture et écriture), `zoo` (lecture).\n") || strings.Contains(text, "`cache`") || strings.Contains(text, "{{") {
		t.Fatal(rest)
	}
	var list struct {
		Result struct {
			Tools []struct {
				Name, Description string
				Annotations       struct{ ReadOnlyHint bool }
				Meta              map[string]any `json:"_meta"`
			}
		}
	}
	call("tools/list", `{}`, &list)
	readonly := map[string]bool{}
	for _, tool := range list.Result.Tools {
		readonly[tool.Name] = tool.Annotations.ReadOnlyHint
		if tool.Description == "" || (tool.Meta["anthropic/alwaysLoad"] == true) != (tool.Name == "knowledge_index") {
			t.Errorf("%+v", tool)
		}
	}
	for tool, want := range map[string]bool{"index": true, "read": true, "search": true, "history": true, "changes": true, "export": true, "replace": false, "append": false, "archive": false} {
		if got, ok := readonly["knowledge_"+tool]; !ok || got != want {
			t.Errorf("%s: listed %v, read-only %v", tool, ok, got)
		}
	}
	for i, part := range strings.Split(text, "knowledge_") {
		if tool, _, _ := strings.Cut(part, "`"); i > 0 {
			if _, ok := readonly["knowledge_"+tool]; !ok {
				t.Errorf("the guide names an unknown tool: %s", tool)
			}
		}
	}
	// The index reaches the agent as text, not as escaped JSON.
	(&desk{t: t, s: s, space: "commun"}).note("p", "b", "# Titre\nfait")
	var index struct {
		Result struct{ Content []struct{ Text string } }
	}
	raw := call("tools/call", `{"name":"knowledge_index","arguments":{"space":"commun"}}`, &index)
	if c := index.Result.Content; len(c) != 1 || !strings.HasPrefix(c[0].Text, "Index de commun : 1 note.") || !strings.Contains(c[0].Text, "\np (1 note)\n- b : Titre (") || strings.Contains(raw, "structuredContent") {
		t.Fatal(raw)
	}
}
