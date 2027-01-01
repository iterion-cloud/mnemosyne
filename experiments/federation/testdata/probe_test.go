package mnemosyne

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"testing"
)

// Single-threaded fixture for counting calls to Service.Do. No timing,
// storage estimates, transaction retries or failures after mutation.
type fixture struct {
	data map[string][]byte
	keys []string
	seq  uint64
}

func (f *fixture) Update(fn func(Tx) error) error { return fn(f) }
func (f *fixture) Get(k string) ([]byte, error)   { return f.data[k], nil }
func (f *fixture) Size(string) (int64, error)     { return 0, nil }
func (f *fixture) Put(k string, v []byte)         { f.data[k], f.keys = v, nil }
func (f *fixture) Delete(k string) {
	delete(f.data, k)
	f.keys = nil
}
func (f *fixture) Append(prefix string, v []byte) {
	f.seq++
	var pos [10]byte
	binary.BigEndian.PutUint64(pos[2:], f.seq)
	f.Put(prefix+string(pos[:]), v)
}

func (f *fixture) Range(begin, end string, limit int) ([]Row, error) {
	if f.keys == nil {
		f.keys = slices.Sorted(maps.Keys(f.data))
	}
	i, _ := slices.BinarySearch(f.keys, begin)
	var rows []Row
	for _, k := range f.keys[i:] {
		if k >= end || len(rows) == limit {
			break
		}
		rows = append(rows, Row{k, f.data[k]})
	}
	return rows, nil
}

// Start after admission, with a synthetic identity local to each fixture.
var actor = principal{ID: "agent"}

func newFixture() *fixture {
	f := &fixture{data: map[string][]byte{}}
	f.Put(tokenPrefix+string(actor.digest[:]), []byte(actor.ID))
	return f
}

func (f *fixture) call(t *testing.T, in Input) Result {
	t.Helper()
	r, err := (Service{DB: f}).Do(actor, in)
	if err != nil {
		status, _ := explain(err)
		t.Fatalf("%s failed (%d)", in.Action, status)
	}
	return r
}

func TestTwoOrigins(t *testing.T) {
	a, b := newFixture(), newFixture()
	reject := func(in Input, want error) {
		t.Helper()
		if _, err := (Service{DB: a}).Do(actor, in); err != want {
			t.Fatalf("unexpected outcome for %s", in.Action)
		}
	}
	grant := grantRoot(actor.ID) + "demo"
	a.Put(grant, []byte("write"))
	b.Put(grant, []byte("write"))
	first := Input{Action: "replace", Space: "demo", Page: "tools", Block: "build", Op: "one", Text: "A"}
	cited := a.call(t, first).Events[0].ID
	other := first
	other.Text = "B"
	b.call(t, other)
	reject(other, reused)
	read := Input{Action: "read", Space: "demo", Page: "tools", Block: "build"}
	write := first
	write.Op, write.Base, write.Text = "two", cited, "corrected"
	latest := a.call(t, write).Events[0].ID
	if latest == cited || a.call(t, first).Events[0].ID != cited || a.call(t, read).Current.ID != latest {
		t.Fatal("a replay must return the old revision without undoing the correction")
	}
	write.Op = "late"
	reject(write, stale)
	write.Action, write.Base, write.Op, write.Text = "archive", latest, "three", "obsolete"
	a.call(t, write)
	if a.call(t, read).Current.Archived == "" {
		t.Fatal("missing archive")
	}
	a.Delete(grant)
	_, err := (Service{DB: a}).Do(actor, read)
	if status, _ := explain(err); status != 403 {
		t.Fatal("expected revoked access on A")
	}
	if b.call(t, read).Current.Text != "B" {
		t.Fatal("unexpected effect on B")
	}
	guest := principal{ID: "guest"}
	guest.digest[0] = 1 // Distinct synthetic slot in this fixture.
	a.Put(tokenPrefix+string(guest.digest[:]), []byte(guest.ID))
	a.Put(grantRoot(guest.ID)+"demo", []byte("read"))
	read.Action = "history"
	history, err := (Service{DB: a}).Do(guest, read)
	if err != nil || len(history.Events) != 3 || history.Events[0].ID != cited {
		t.Fatal("grant should give access to the full history")
	}
}

// Two independent timelines behind the same logical address. A consumer
// cannot infer continuity just because the server accepted the cursor.
func TestChangedTimeline(t *testing.T) {
	stream := Input{Action: "changes", Space: "demo"}
	load := func(n int) *fixture {
		f := newFixture()
		f.Put(grantRoot(actor.ID)+stream.Space, []byte("write"))
		for i := range n {
			f.call(t, Input{Space: stream.Space, Action: "replace", Page: "tools",
				Block: fmt.Sprintf("b%d", i), Op: "create", Text: "synthetic"})
		}
		return f
	}
	previous, next := load(5), load(2)
	resume := stream
	resume.Cursor = previous.call(t, stream).Checkpoint
	if resume.Cursor == "" || len(next.call(t, resume).Events) != 0 {
		t.Fatal("event cursor behavior changed, revisit timeline assumptions")
	}
	if len(next.call(t, stream).Events) != 2 {
		t.Fatal("the new timeline should have two events")
	}
}

type counts struct {
	calls, empty int
	seen         map[string]bool
}

func (c *counts) scan(t *testing.T, f *fixture, in Input) {
	t.Helper()
	if c.seen == nil {
		c.seen = map[string]bool{}
	}
	for {
		out := f.call(t, in)
		c.calls++
		for _, event := range out.Events {
			if c.seen[event.ID] || event.Space != in.Space || !within(event.Page, in.Page) {
				t.Fatal("unexpected or repeated revision")
			}
			c.seen[event.ID] = true
		}
		if len(out.Events) == 0 {
			c.empty++
		}
		if out.Cursor == "" {
			return
		}
		if in.Cursor == out.Cursor || (in.Action == "changes" && out.Checkpoint != out.Cursor) {
			t.Fatal("cursor did not advance")
		}
		in.Cursor = out.Cursor
	}
}

func TestCatchUp(t *testing.T) {
	const n, groups = 10000, 100
	for _, trial := range []struct {
		split                                            bool
		folderCalls, emptyPages, spaceCalls, searchCalls int
	}{
		{false, 62500, 52500, 625, 40},
		{true, 700, 0, 700, 100},
	} {
		f := newFixture()
		target := func(i int) Input {
			group := fmt.Sprintf("g%02d", i%groups)
			in := Input{Space: "demo", Page: group}
			if trial.split {
				in.Space = group
			}
			return in
		}
		created := make(map[string]bool, n)
		for i := range n {
			in := target(i)
			f.Put(grantRoot(actor.ID)+in.Space, []byte("write"))
			in.Action, in.Block, in.Op, in.Text = "replace", fmt.Sprintf("b%05d", i), "create", "synthetic"
			created[f.call(t, in).Events[0].ID] = true
		}
		var all, folders, miss counts
		for i := range groups {
			in := target(i)
			in.Action = "changes"
			folders.scan(t, f, in)
			if i == 0 || trial.split {
				in.Page = ""
				all.scan(t, f, in)
				in.Action, in.Query = "search", "absent"
				miss.scan(t, f, in)
			}
		}
		if len(created) != n || !maps.Equal(created, all.seen) || !maps.Equal(created, folders.seen) || len(miss.seen) != 0 {
			t.Fatal("incomplete catch-up or unexpected search hit")
		}
		t.Logf("split=%t, %d revisions, changes by folder %d (%d empty), by space %d (%d empty), search miss %d",
			trial.split, len(all.seen), folders.calls, folders.empty, all.calls, all.empty, miss.calls)
		if folders.calls != trial.folderCalls || folders.empty != trial.emptyPages ||
			all.calls != trial.spaceCalls || all.empty != 0 || miss.calls != trial.searchCalls {
			t.Error("pagination changed, revisit the figures in the study")
		}
	}
}
