package mnemosyne

import (
	"strings"
	"testing"
	"time"

	"mnemosyne/internal/strictjson"
)

type statusJSONCase struct {
	name string
	data []byte
}

func statusJSONCases() []statusJSONCase {
	g := fdbAgreement(strings.Repeat("c", 32), "shared", time.Unix(1_800_000_000, 0))
	check := statusRequest{Agreement: g, Request: strings.Repeat("r", 32)}
	body := string(pack(check))
	return []statusJSONCase{
		{"canonical", []byte(body)},
		{"reordered", []byte(`{"request":"` + check.Request + `","agreement":` + string(pack(g)) + `}`)},
		{"duplicate", []byte(body[:len(body)-1] + `,"re\u0071uest":"other"}`)},
		{"replacement", []byte(strings.Replace(body, "shared", "�", 1))},
	}
}

func TestStatusJSONNilDestination(t *testing.T) {
	if decodeStatus(statusJSONCases()[0].data, nil) {
		t.Fatal("accepted a nil destination")
	}
}

func FuzzStatusJSON(f *testing.F) {
	for _, tc := range statusJSONCases() {
		f.Add(tc.data)
	}
	for _, s := range []string{
		"", "null", "[]", "{}", "{}{}", "{}\u00a0", "{}\r\n\t ",
		`{"request":"abc"}`, `{"agreement":{},"request":"\ud83d\ude00"}`,
		`{"\u0061greement":{"space":"mémoire","\u0069d":""}}`,
		`{"Request":"x"}`, `{"request":"x","extra":""}`, `{"agreement":{"ID":"x"}}`,
		`{"agreement":{"id":"a","\u0069d":"b"}}`, `{"agreement":{},"agreement":{}}`,
		`{"request":123}`, `{"request":null}`, `{"agreement":null}`, `{"agreement":{"role":[]}}`,
		`{"request":"x"} null`, `{"request":"x",}`, `{"request":"\uFFFD"}`,
		`{"request":"\ud800"}`, `{"agreement":{"subject":"\udfff"}}`,
		`{"request":"` + "\xff" + `"}`, `{"\uFFFD":""}`,
	} {
		f.Add([]byte(s))
	}
	// The HTTP reader enforces statusLimit. The JSON helper only decodes.
	for _, n := range []int{statusLimit - 1, statusLimit, statusLimit + 1} {
		f.Add([]byte(`{"request":"` + strings.Repeat("a", n-len(`{"request":""}`)) + `"}`))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		// Reject partial writes on failure and stale fields on success.
		want := statusRequest{Agreement: agreement{Subject: "old"}, Request: "old"}
		got := want
		ok := strictjson.Decode(data, &want)
		if decodeStatus(data, &got) != ok || got != want {
			t.Fatalf("status decoder differs from strictjson on %d bytes (strict success=%v)", len(data), ok)
		}
	})
}

func BenchmarkStatusJSON(b *testing.B) {
	for _, tc := range statusJSONCases() {
		var want statusRequest
		ok := strictjson.Decode(tc.data, &want)
		b.Run(tc.name+"/strict", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var dst statusRequest
				if strictjson.Decode(tc.data, &dst) != ok {
					b.Fatal("unexpected strict result")
				}
			}
		})
		b.Run(tc.name+"/status", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var dst statusRequest
				if decodeStatus(tc.data, &dst) != ok {
					b.Fatal("unexpected status result")
				}
			}
		})
	}
}
