package mnemosyne

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"
)

func expectAgentPage(t *testing.T, db Store, after, next string, agents []map[string]any) {
	t.Helper()
	args := []string{"agent", "list"}
	if after != "" {
		args = append(args, "--after", after)
	}
	var out bytes.Buffer
	if err := RunAdminCLI(db, args, nil, &out); err != nil {
		t.Fatal("listing failed")
	}
	want := map[string]any{"agents": agents}
	if next != "" {
		want["next"] = next
	}
	// Compare every field, including any unexpected data, without logging the report.
	var got map[string]any
	if json.Unmarshal(out.Bytes(), &got) != nil || !bytes.Equal(pack(got), pack(want)) {
		t.Fatal("expected one JSON page with exactly the requested fields and effective grants")
	}
}

func TestAgentListPagination(t *testing.T) {
	db := &memory{data: records{schemaKey: []byte(schema)}}
	expectAgentPage(t, db, "", "", []map[string]any{})
	var agents []map[string]any
	for i := range 64 {
		id := fmt.Sprintf("a%02d", i)
		bind(db.data, id, [32]byte{byte(i)})
		agents = append(agents, map[string]any{"id": id, "disabled": false, "spaces": map[string]string{}})
	}
	expectAgentPage(t, db, "", "", agents)
	// The first ID on the next page extends the last ID on the previous page.
	bind(db.data, "a63-more", [32]byte{64})
	spaces := map[string]string{"docs": "read"}
	for i := range 256 {
		spaces[fmt.Sprint("s", i)] = "write"
	}
	for space, role := range spaces {
		setRole(db.data, "a63-more", space, role)
	}
	expectAgentPage(t, db, "", "a63", agents)
	expectAgentPage(t, db, "a63", "", []map[string]any{
		{"id": "a63-more", "disabled": false, "spaces": spaces},
	})
	expectAgentPage(t, db, "a63-more", "", []map[string]any{})
}

func TestAgentListRetryAndDisable(t *testing.T) {
	db := &memory{data: records{}}
	testService(t, db, map[[32]byte]Actor{
		{1}: {"a", map[string]string{"docs": "read", "demo": "write"}},
		{2}: {"b", map[string]string{"demo": "write"}},
	})
	if err := RunAdmin(&failSecondUpdate{Store: db}, []string{"agent", "disable", "b"}, nil); err == nil {
		t.Fatal("expected incomplete cleanup")
	}
	before := maps.Clone(db.data)
	var after records
	retry := retryAfterCommit{db, func() {
		if !maps.EqualFunc(before, db.data, bytes.Equal) {
			t.Fatal("listing changed the registry")
		}
		var out bytes.Buffer
		if err := RunAdminCLI(db, []string{"revoke", "a", "demo"}, nil, &out); err != nil || out.String() != "OK\n" {
			t.Fatal("missing mutation acknowledgement")
		}
		after = maps.Clone(db.data)
	}}
	expectAgentPage(t, retry, "", "", []map[string]any{
		{"id": "a", "disabled": false, "spaces": map[string]string{"docs": "read"}},
		{"id": "b", "disabled": true, "spaces": map[string]string{}},
	})
	if !maps.EqualFunc(after, db.data, bytes.Equal) {
		t.Fatal("listing changed the registry on retry")
	}
}

func TestAgentListRefusals(t *testing.T) {
	deny := func(db Store, extra ...string) {
		t.Helper()
		var out bytes.Buffer
		err := RunAdminCLI(db, append([]string{"agent", "list"}, extra...), nil, &out)
		if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "fixture") || strings.Contains(err.Error(), "10.0") {
			t.Fatal("expected a safe refusal without a partial listing")
		}
	}
	deny(down{})
	deny(&memory{data: records{}})
	db := &memory{data: records{schemaKey: []byte(schema)}}
	for _, args := range [][]string{{"fixture"}, {"--after"}, {"--after", ""}, {"--after", "fixture/x"}, {"--after", "a", "fixture"}} {
		deny(db, args...)
	}
	bind(db.data, "a", [32]byte{1})
	for _, kv := range []Row{
		{agentPrefix + "fixture/x", []byte(retired)},
		{agentPrefix + "b", []byte("fixture")},
		{grantRoot("a") + "docs", []byte("fixture")},
		{grantRoot("a") + "fixture/x", []byte("read")},
	} {
		db.data[kv.Key] = kv.Value
		deny(db)
		delete(db.data, kv.Key)
	}
}
