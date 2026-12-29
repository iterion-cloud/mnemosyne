package mnemosyne

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// A page is a folder path. Keys join its levels with ".", which names cannot hold, so that
// a note never shares a prefix with a folder of the same name. "." and "/" are neighbours:
// the notes of a folder and those of its subfolders form a single range.
func noteKey(page, block string) string {
	return strings.ReplaceAll(page, "/", ".") + "/" + block + "/"
}

func noteName(key string) (page, block string) {
	parts := strings.Split(key, "/")
	return strings.ReplaceAll(parts[0], ".", "/"), parts[1]
}

// The range of the keys under a folder, or under the whole prefix without one.
func subtree(prefix, page string) (begin, end string) {
	if page == "" {
		return prefix, prefix[:len(prefix)-1] + "0"
	}
	p := prefix + strings.ReplaceAll(page, "/", ".")
	return p + ".", p + "0"
}

func within(page, folder string) bool {
	return folder == "" || page == folder || strings.HasPrefix(page, folder+"/")
}

// One call reads at most this many notes, sixteen at a time.
const searchReads = 256

// Search reads the notes, not the events: each note once, whatever its history. A hit
// carries the whole current text with its revision ID, a safe base for a replace.
func search(db Store, root string, in Input) (Result, error) {
	var out Result
	words := strings.Fields(strings.ToLower(in.Query))
	prefix := root + "current/"
	begin, end := subtree(prefix, in.Page)
	if len(words) == 0 {
		return out, badQuery
	}
	after, err := hex.DecodeString(in.Cursor)
	if err != nil {
		return out, badCursor
	}
	if in.Cursor != "" {
		next := prefix + string(after) + "\x00"
		if next < begin || next >= end {
			return out, badCursor
		}
		begin = next
	}
	err = db.Update(func(tx Tx) error {
		out = Result{}
		from, size := begin, 0
		for read := 0; read < searchReads && size < pageLimit; {
			rows, err := tx.Range(from, end, 16)
			if err != nil || len(rows) == 0 {
				return err
			}
			for _, row := range rows {
				if size >= pageLimit {
					break
				}
				read++
				from = row.Key + "\x00"
				var note Snapshot
				if err = json.Unmarshal(row.Value, &note); err != nil {
					return err
				}
				page, block := noteName(row.Key[len(prefix):])
				text := strings.ToLower(page + "/" + block + "\n" + note.Text)
				if note.Archived != "" || slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
					continue
				}
				hit := Revision{Input: Input{Space: in.Space, Page: page, Block: block, Text: note.Text}, Author: note.Author, At: note.At, ID: note.ID}
				out.Events = append(out.Events, hit)
				size += len(pack(hit))
			}
		}
		rest, err := tx.Range(from, end, 1)
		if len(rest) > 0 {
			out.Cursor = hex.EncodeToString([]byte(strings.TrimSuffix(from[len(prefix):], "\x00")))
		}
		return err
	})
	return out, err
}

// The line of a note in the index.
type line struct {
	Title string    `json:"title"`
	At    time.Time `json:"at"`
}

const titleLimit = 150

// The first line with a word in it, without its Markdown mark, on one line whatever it holds.
func title(text string) string {
	for l := range strings.Lines(text) {
		l = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
				return ' '
			}
			return r
		}, l)
		if l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#")); l == "" {
			continue
		}
		if r := []rune(l); len(r) > titleLimit {
			l = strings.TrimSpace(string(r[:titleLimit-1])) + "…"
		}
		return l
	}
	return "(sans titre)"
}

// An index is read whole at the start of a task: it stays within what Claude Code loads of
// its own. The biggest folders fold until it does.
const indexLimit = 25000

// Notes counted one by one. Beyond, the index only shows the next level.
const indexRows = 1000

// Folders shown, and notes counted in each, when there are more notes than that.
const levelFolders, levelNotes = 200, 100

// The note that presents its folder.
const about = "a-propos"

type entry struct {
	block string
	line
}
type section struct {
	page, about string
	notes       []entry
	open        bool
}

func (s section) head() string {
	h := s.page
	if s.about != "" {
		h += " : " + s.about
	}
	h += fmt.Sprintf(" (%s", count(len(s.notes)))
	if !s.open && len(s.notes) > 0 {
		h += ", à ouvrir"
	}
	return h + ")\n"
}
func (e entry) String() string {
	return fmt.Sprintf("- %s : %s (%s)\n", e.block, e.Title, e.At.Format(time.DateOnly))
}
func (s section) size() (n int) {
	for _, e := range s.notes {
		n += len(e.String())
	}
	return n
}
func count(n int) string {
	if n > 1 {
		return fmt.Sprintf("%d notes", n)
	}
	return fmt.Sprintf("%d note", n)
}

func index(db Store, root string, in Input) (Result, error) {
	var out Result
	if in.Cursor != "" {
		return out, refusal{400, "cursor: refused by index; give page to open a folder"}
	}
	place := in.Space
	if in.Page != "" {
		place += ", dossier " + in.Page
	}
	prefix := root + "index/"
	begin, end := subtree(prefix, in.Page)
	err := db.Update(func(tx Tx) error {
		out = Result{}
		rows, err := tx.Range(begin, end, indexRows+1)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			out.Index = "Index de " + place + " : aucune note.\n"
			return nil
		}
		if len(rows) <= indexRows {
			sections, total, err := group(prefix, rows)
			if err != nil {
				return err
			}
			intro := fmt.Sprintf("Index de %s : %s. Une ligne de dossier donne page, le nom après le tiret donne block.\n", place, count(total))
			if body, ok := outline(sections, in.Page, indexLimit-len(intro)); ok {
				out.Index = intro + body
				return nil
			}
		}
		body, err := level(tx, prefix, in.Page)
		out.Index = "Index de " + place + ", un seul niveau : ouvrez un dossier avec page, ou cherchez.\n" + body
		return err
	})
	return out, err
}

func group(prefix string, rows []Row) (sections []section, total int, err error) {
	for _, row := range rows {
		page, block := noteName(row.Key[len(prefix):])
		e := entry{block: block}
		if err = json.Unmarshal(row.Value, &e.line); err != nil {
			return nil, 0, err
		}
		if len(sections) == 0 || sections[len(sections)-1].page != page {
			sections = append(sections, section{page: page, open: true})
		}
		s := &sections[len(sections)-1]
		if block == about {
			s.about = e.Title
			continue
		}
		s.notes = append(s.notes, e)
		total++
	}
	slices.SortFunc(sections, func(a, b section) int {
		return slices.Compare(strings.Split(a.page, "/"), strings.Split(b.page, "/"))
	})
	for _, s := range sections {
		slices.SortStableFunc(s.notes, func(a, b entry) int { return b.At.Compare(a.At) })
	}
	return sections, total, nil
}

// Every folder with its notes, the newest first. Reports false when the folder lines alone
// exceed the budget.
func outline(sections []section, asked string, budget int) (string, bool) {
	size := 0
	for _, s := range sections {
		size += len(s.head()) + s.size()
	}
	for size > budget {
		big := -1
		for i, s := range sections {
			if s.open && s.page != asked && len(s.notes) > 0 && (big < 0 || s.size() > sections[big].size()) {
				big = i
			}
		}
		if big < 0 {
			break
		}
		s := &sections[big]
		size -= len(s.head()) + s.size()
		s.open = false
		size += len(s.head())
	}
	var b strings.Builder
	for _, s := range sections {
		b.WriteString(s.head())
		if !s.open {
			continue
		}
		// Only the asked folder can still be too long: its oldest notes make room.
		room := budget - (size - s.size()) - len(cut)
		for _, e := range s.notes {
			if room -= len(e.String()); room < 0 && size > budget {
				b.WriteString(cut)
				break
			}
			b.WriteString(e.String())
		}
	}
	return b.String(), b.Len() <= budget
}

const cut = "- … la suite est trop longue pour l'index : cherchez dans ce dossier.\n"

// The next level only: the folders under the asked one, then its own notes.
func level(tx Tx, prefix, asked string) (string, error) {
	var b strings.Builder
	depth := 1
	if asked != "" {
		depth += strings.Count(asked, "/") + 1
	}
	from, end := subtree(prefix, asked)
	for n := 0; n < levelFolders && b.Len() < indexLimit/2; n++ {
		rows, err := tx.Range(from, end, levelNotes+1)
		if err != nil || len(rows) == 0 {
			return b.String(), err
		}
		page, _ := noteName(rows[0].Key[len(prefix):])
		if page == asked {
			// Last in key order, and in name order here: reading them all has no bound.
			sections, _, err := group(prefix, rows[:min(len(rows), levelNotes)])
			if err != nil {
				return "", err
			}
			body, _ := outline(sections, asked, indexLimit/2-len(cut))
			b.WriteString(body)
			if len(rows) > levelNotes && !strings.HasSuffix(body, cut) {
				b.WriteString(cut)
			}
			return b.String(), nil
		}
		child := strings.Join(strings.Split(page, "/")[:depth], "/")
		found := 0
		for _, row := range rows {
			if page, block := noteName(row.Key[len(prefix):]); within(page, child) && block != about {
				found++
			}
		}
		b.WriteString(child)
		data, err := tx.Get(prefix + noteKey(child, about))
		if err != nil {
			return "", err
		}
		if data != nil {
			var l line
			if err = json.Unmarshal(data, &l); err != nil {
				return "", err
			}
			b.WriteString(" : " + l.Title)
		}
		if found >= levelNotes {
			fmt.Fprintf(&b, " (%d notes ou plus, à ouvrir)\n", levelNotes)
		} else {
			fmt.Fprintf(&b, " (%s, à ouvrir)\n", count(found))
		}
		_, from = subtree(prefix, child)
	}
	b.WriteString("… d'autres dossiers suivent : ouvrez-en un avec page, ou cherchez.\n")
	return b.String(), nil
}
