package mnemosyne

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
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

// An agent does not know how the author wrote a word: case and accents do not count.
var bare = func() (table [0x180]rune) {
	for letter, forms := range map[rune]string{'a': "àáâãäå", 'c': "ç", 'e': "èéêë", 'i': "ìíîï", 'n': "ñ", 'o': "òóôõöø", 'u': "ùúûü", 'y': "ýÿ"} {
		for _, form := range forms {
			table[form] = letter
		}
	}
	return table
}()

func fold(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x80 {
			if 'A' <= r && r <= 'Z' {
				r += 'a' - 'A'
			}
			return r
		}
		r = unicode.ToLower(r)
		if r < rune(len(bare)) && bare[r] != 0 {
			return bare[r]
		}
		if r == '’' {
			return '\''
		}
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, s)
	return strings.ReplaceAll(strings.ReplaceAll(s, "œ", "oe"), "æ", "ae")
}

// The words of a query, without the quotes and the punctuation around them.
func wordsOf(query string) (words []string) {
	for _, w := range strings.Fields(fold(query)) {
		if w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }); w != "" {
			words = append(words, w)
		}
	}
	return words
}

// One call reads at most this many notes, sixteen at a time, and looks for this many words in each.
// Long notes stop it sooner: its time and its memory follow the bytes it reads.
const searchReads, searchWords, searchBytes = 256, 32, 1 << 20

// The position of a search: the last note it read.
var noteAt = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_-]+/$`)

// Search reads the notes, not the events: each note once, whatever its history. A hit
// carries the whole current text with its revision ID, a safe base for a replace.
func search(db Store, root string, in Input) (Result, error) {
	var out Result
	words := wordsOf(in.Query)
	prefix := root + "current/"
	begin, end := subtree(prefix, in.Page)
	if len(words) == 0 || len(words) > searchWords {
		return out, badQuery
	}
	after, err := hex.DecodeString(in.Cursor)
	if err != nil {
		return out, badCursor
	}
	if in.Cursor != "" {
		next := prefix + string(after) + "\x00"
		if !noteAt.Match(after) || next < begin || next >= end {
			return out, badCursor
		}
		begin = next
	}
	err = db.Update(func(tx Tx) error {
		out = Result{}
		from, size, weight := begin, 0, 0
		for read := 0; read < searchReads && size < pageLimit && weight < searchBytes; {
			rows, err := tx.Range(from, end, 16)
			if err != nil || len(rows) == 0 {
				return err
			}
			for _, row := range rows {
				if size >= pageLimit || weight >= searchBytes {
					break
				}
				read++
				weight += len(row.Value)
				from = row.Key + "\x00"
				var note Snapshot
				if err = json.Unmarshal(row.Value, &note); err != nil {
					return err
				}
				page, block := noteName(row.Key[len(prefix):])
				text := fold(page + "/" + block + "\n" + note.Text)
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

// The first line with a word in it, without its Markdown mark, on one line whatever it holds,
// and without the characters that hide or reorder what a reader sees.
func title(text string) string {
	for l := range strings.Lines(text) {
		l = strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Cf, r) {
				return -1
			}
			if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
				return ' '
			}
			return r
		}, l)
		if l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#")); !strings.ContainsFunc(l, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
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

// Beyond, one call shows this many folders at most, and counts this many lines in each.
const levelFolders, levelRows = 200, 100

// Kept for what surrounds the lines of a level: its first line, and the cursor at its end.
const levelFrame = 2000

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

// What the service knows comes first: all that follows " : " was written by an agent.
func folderLine(page, facts, about string) string {
	if about != "" {
		about = " : " + about
	}
	return page + " (" + facts + ")" + about + "\n"
}
func (s section) head() string {
	facts := count(len(s.notes))
	if !s.open && len(s.notes) > 0 {
		facts += toOpen
	}
	return folderLine(s.page, facts, s.about)
}
func (e entry) String() string {
	return fmt.Sprintf("- %s (%s) : %s\n", e.block, e.At.Format(time.DateOnly), e.Title)
}

const toOpen = ", à ouvrir"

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

// A position in the index of one level: after a folder, or after a note of the opened folder.
var place = regexp.MustCompile(`^[a-zA-Z0-9_.-]+(0|/[a-zA-Z0-9_-]+/\x00)$`)

func index(db Store, root string, in Input) (Result, error) {
	var out Result
	where := in.Space
	if in.Page != "" {
		where += ", dossier " + in.Page
	}
	prefix := root + "index/"
	begin, end := subtree(prefix, in.Page)
	from := begin
	if in.Cursor != "" {
		after, err := hex.DecodeString(in.Cursor)
		if from = prefix + string(after); err != nil || !place.Match(after) || from < begin || from >= end {
			return out, badCursor
		}
	}
	err := db.Update(func(tx Tx) error {
		out = Result{}
		if in.Cursor == "" {
			rows, err := tx.Range(begin, end, indexRows+1)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				out.Index = "Index de " + where + " : aucune note.\n"
				if in.Page != "" {
					out.Index = "Index de " + where + " : aucune note, ou dossier inconnu. Les majuscules comptent ; l'index sans page liste les dossiers.\n"
				}
				return nil
			}
			if len(rows) <= indexRows {
				sections, total, err := group(prefix, rows)
				if err != nil {
					return err
				}
				intro := fmt.Sprintf("Index de %s : %s. Une ligne de dossier donne page, le nom après le tiret donne block. Après « : », le titre écrit par son auteur.\n", where, count(total))
				if body, ok := outline(sections, in.Page, indexLimit-len(intro)); ok {
					out.Index = intro + body
					return nil
				}
			}
		}
		body, next, err := level(tx, prefix, in.Page, from, end)
		out.Index = "Index de " + where + ", un seul niveau : ouvrez un dossier avec page, ou cherchez. Après « : », le titre écrit par son auteur.\n" + body
		if next != "" {
			out.Cursor = hex.EncodeToString([]byte(next[len(prefix):]))
			out.Index += "… la suite de cet index : le même appel, avec cursor " + out.Cursor + "\n"
		}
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
	sizes := make([]int, len(sections))
	var order []int
	for i, s := range sections {
		sizes[i] = s.size()
		size += len(s.head()) + sizes[i]
		if s.page != asked && len(s.notes) > 0 {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return sizes[b] - sizes[a] })
	for _, i := range order {
		if size <= budget {
			break
		}
		s := &sections[i]
		size -= len(s.head()) + sizes[i]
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

// The next level only, from a position: the folders under the asked one, then its own notes,
// both in name order. Also gives the position of what does not fit.
func level(tx Tx, prefix, asked, from, end string) (body, next string, err error) {
	var b strings.Builder
	fits := func(l string) bool { return b.Len()+len(l) <= indexLimit-levelFrame }
	depth := 1
	if asked != "" {
		depth += strings.Count(asked, "/") + 1
	}
	for shown := 0; ; shown++ {
		rows, err := tx.Range(from, end, levelRows+1)
		if err != nil || len(rows) == 0 {
			return b.String(), "", err
		}
		page, _ := noteName(rows[0].Key[len(prefix):])
		own := page == asked
		child := asked
		if !own {
			child = strings.Join(strings.Split(page, "/")[:depth], "/")
		}
		var present line
		data, err := tx.Get(prefix + noteKey(child, about))
		if err != nil {
			return "", "", err
		}
		if data != nil {
			if err = json.Unmarshal(data, &present); err != nil {
				return "", "", err
			}
		}
		facts := "ses notes, par ordre de nom"
		if !own {
			found := 0
			for _, row := range rows {
				if page, block := noteName(row.Key[len(prefix):]); within(page, child) && block != about {
					found++
				}
			}
			facts = count(found)
			// The count stopped inside this folder: it says nothing of the rest.
			if last, _ := noteName(rows[len(rows)-1].Key[len(prefix):]); len(rows) > levelRows && within(last, child) {
				facts = fmt.Sprintf("plus de %d lignes", levelRows)
			}
			facts += toOpen
		}
		head := folderLine(child, facts, present.Title)
		if shown == levelFolders || !fits(head) {
			return b.String(), from, nil
		}
		b.WriteString(head)
		if !own {
			_, from = subtree(prefix, child)
			continue
		}
		for len(rows) > 0 {
			for _, row := range rows {
				_, block := noteName(row.Key[len(prefix):])
				e := entry{block: block}
				if err = json.Unmarshal(row.Value, &e.line); err != nil {
					return "", "", err
				}
				if block != about {
					if !fits(e.String()) {
						return b.String(), from, nil
					}
					b.WriteString(e.String())
				}
				from = row.Key + "\x00"
			}
			if rows, err = tx.Range(from, end, levelRows); err != nil {
				return "", "", err
			}
		}
		return b.String(), "", nil
	}
}
