package citation

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	site = "0123456789abcdef0123456789abcdef"
	id   = site + site
	line = "mnemo/1 " + site + " Shared-1 A_b/ci Cache " + id
)

func TestReference(t *testing.T) {
	want := Reference{site, "Shared-1", "A_b/ci", "Cache", id}
	r, ok := Parse(line)
	if !ok || r != want || !r.Valid() || r.String() != line {
		t.Fatal("canonical reference failed to round-trip")
	}
	data, err := json.Marshal(r)
	if err != nil || string(data) != `{"origin":"`+site+`","space":"Shared-1","page":"A_b/ci","block":"Cache","revision":"`+id+`"}` {
		t.Fatal("unexpected JSON fields")
	}
	r.Origin = "atlas-a"
	if r.Valid() || r.String() != "" {
		t.Fatal("local alias formatted as an origin")
	}
}

func TestNames(t *testing.T) {
	maxName := strings.Repeat("Z", 80)
	maxPage := strings.Join([]string{maxName, maxName, maxName, maxName}, "/")
	r := Reference{site, maxName, maxPage, maxName, id}
	if got, ok := Parse(r.String()); !ok || got != r {
		t.Fatal("maximum reference rejected")
	}
	for _, s := range []string{"a", "Z", "-", "_", "0", "Aa-Zz_09", maxName} {
		if !ValidName(s) || !ValidPage(s) {
			t.Errorf("rejected %q", s)
		}
	}
	for _, s := range []string{"", " ", "a.b", "..", "%20", "a?", "é", "x\r", "x\n", maxName + "x"} {
		if ValidName(s) || ValidPage("a/"+s) {
			t.Errorf("accepted %q", s)
		}
	}
	if ValidName("a/b") {
		t.Error("accepted slash in name")
	}
	for _, s := range []string{"", "/", "/x", "x/", "a//b", "a/b/c/d/e", "a/../b", "https://site"} {
		if ValidPage(s) {
			t.Errorf("accepted folder %q", s)
		}
	}
}

func TestRejectAmbiguousReference(t *testing.T) {
	for _, bad := range []string{
		"", line[:len(line)-1], line + "0", line + "\n", line + "\r\n",
		" " + line, line + " ", line + " suffix", "see " + line, line + "\n" + line,
		strings.Replace(line, " ", "  ", 1), strings.Replace(line, " ", "\t", 1),
		strings.Replace(line, " ", "\u00a0", 1), strings.Replace(line, "mnemo/1", "mnemo/2", 1),
		strings.Replace(line, site, "https://site", 1), strings.Replace(line, site, "alias", 1),
		strings.Replace(line, site, site+"a", 1), strings.Replace(line, site, strings.ToUpper(site), 1),
		strings.Replace(line, id, strings.ToUpper(id), 1), strings.Replace(line, id, site, 1),
		strings.Replace(line, "Shared-1", "a/b", 1), strings.Replace(line, "A_b/ci", "A_b//ci", 1),
		strings.Replace(line, "Cache", "Cache/1", 1), strings.Replace(line, "Cache", "Ca\u200bche", 1),
	} {
		if r, ok := Parse(bad); ok || r != (Reference{}) {
			t.Errorf("accepted %q", bad)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{line, "", line + "\n", line + " suffix", "mnemo/1 \xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, ok := Parse(s)
		if ok {
			if !r.Valid() || r.String() != s {
				t.Fatal("accepted a noncanonical reference")
			}
		} else if r != (Reference{}) {
			t.Fatal("returned part of an invalid reference")
		}
	})
}
