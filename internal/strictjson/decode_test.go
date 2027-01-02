package strictjson

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type item struct {
	ID string `json:"id"`
}

type input struct {
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases"`
	Current  *item    `json:"current,omitempty"`
	Entries  []item   `json:"entries"`
	Cursor   *string  `json:"cursor"`
	Selected item     `json:"selected"`
}

func TestDecode(t *testing.T) {
	data := []byte(` {
		"\u006eame":"Mémoire \ud83d\ude00",
		"aliases":[],
		"current":{"id":"a"},
		"entries":[{"id":"a"},{"id":"b"}],
		"cursor":""
	} `)
	got := input{Selected: item{"old"}}
	empty := ""
	want := input{Name: "Mémoire 😀", Aliases: []string{}, Current: &item{"a"}, Entries: []item{{"a"}, {"b"}}, Cursor: &empty}
	if !Decode(data, &got) || !reflect.DeepEqual(got, want) {
		t.Fatal("incorrect decoded fields")
	}
	if !Decode([]byte("{}\r\n\t "), &got) || !reflect.DeepEqual(got, input{}) {
		t.Fatal("absent fields retained previous values")
	}
}

func TestInteger(t *testing.T) {
	var out struct {
		N int64 `json:"n"`
	}
	for _, n := range []int64{-1 << 63, 0, 9007199254740993, 1<<63 - 1} {
		if !Decode([]byte(`{"n":`+strconv.FormatInt(n, 10)+`}`), &out) || out.N != n {
			t.Fatal("integer changed")
		}
	}
	for _, n := range []string{`"1"`, "true", "null", "-9223372036854775809", "9223372036854775808", "1.0", "1e2", "+2", "02", "[]", "{}"} {
		if Decode([]byte(`{"n":`+n+`}`), &out) || out.N != 1<<63-1 {
			t.Fatal("invalid integer accepted or applied")
		}
	}
}

func TestRejectInvalid(t *testing.T) {
	for _, s := range []string{
		"", "null", "[]", "true", "3", `"object"`, "{}{}", "{} null", "{}\u00a0",
		`{"name":"ok",}`, `{"name":""`, `{"aliases":["a",]}`, `{"entries":[{}]}` + " garbage",
		`{"wrong":""}`, `{"Name":"x"}`, `{"naMe":"x"}`, `{"name":"a","name":"b"}`,
		`{"name":"a","na\u006de":"a"}`, `{"entries":[{"id":"1","\u0069d":"2"}]}`,
		`{"selected":{"ID":""}}`, `{"current":{"unknown":""}}`, `{"entries":[{},{"id":true}]}`,
		`{"name":32}`, `{"name":null}`, `{"name":[]}`, `{"current":null}`, `{"current":""}`,
		`{"cursor":null}`, `{"cursor":{}}`, `{"aliases":null}`, `{"aliases":[null]}`,
		`{"entries":[null]}`, `{"entries":{}}`, `{"selected":[]}`, `{"selected":null}`,
		`{"name":"�"}`, `{"name":"\uFFFD"}`, `{"name":"\ud800"}`, `{"name":"\udfff"}`,
		"{\"name\":\"\xff\"}", `{"entries":[{"id":"\ud800x"}]}`,
	} {
		got := input{Name: "preserve"}
		if Decode([]byte(s), &got) || !reflect.DeepEqual(got, input{Name: "preserve"}) {
			t.Errorf("accepted or partially applied %q", s)
		}
	}
}

func TestDepth(t *testing.T) {
	type node struct {
		Next *node `json:"next"`
	}
	for _, n := range []int{maxDepth, maxDepth + 1, 1000} {
		data := strings.Repeat(`{"next":`, n-1) + "{}" + strings.Repeat("}", n-1)
		if Decode([]byte(data), new(node)) != (n <= maxDepth) {
			t.Errorf("wrong result at depth %d", n)
		}
	}
}

func TestArrayBound(t *testing.T) {
	for _, n := range []int{256, 257} {
		data := `{"aliases":["a"],"entries":[` + strings.Repeat("{},", n-1) + `{}]}`
		var got input
		ok := Decode([]byte(data), &got)
		if ok != (n == 256) || (ok && len(got.Entries) != n) || (!ok && got.Entries != nil) {
			t.Errorf("wrong result for %d items", n)
		}
	}
}

func TestUnsupportedDestination(t *testing.T) {
	type Embedded struct {
		Name string `json:"name"`
	}
	for _, dst := range []any{
		nil, (*input)(nil), input{}, new([]item), new(map[string]string),
		&struct{ Name string }{}, &struct {
			Name string `json:"Name"`
		}{},
		&struct{ Embedded }{}, &struct {
			Name map[string]string `json:"name"`
		}{},
	} {
		if Decode([]byte(`{"name":{}}`), dst) {
			t.Fatal("accepted unsupported destination")
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, seed := range []string{
		`{}`, `{"name":"abc","aliases":["a","b"],"entries":[{}]}`,
		`{"cursor":""}`, `{"name":"\ud800"}`, `{"name":"x","name":"y"}`, `{"current":null}`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var got, want input
		if Decode(data, &got) {
			if err := json.Unmarshal(data, &want); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("decoded differently from standard JSON")
			}
		}
	})
}
