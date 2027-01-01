//go:build unix

package federation

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileConfig(t *testing.T) {
	dir := t.TempDir()
	path, a, b := filepath.Join(dir, "config"), filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal("cannot create fixture")
		}
	}
	write(a, "synthetic-a\n")
	write(b, "synthetic-b")
	one, two := strings.Repeat("a", 32), strings.Repeat("b", 32)
	// Use the explicit setting supported by both Go 1.25 and 1.26.
	const site = `{"origin":%q,"host":%q,"spaces":["Shared"],"token_file":%q,"exchange":"x25519"}`
	config := `{"profile":"Lab","origins":[` + fmt.Sprintf(site, one, "a.example", a) +
		"," + fmt.Sprintf(site, two, "b.example:8443", b) + "]}"
	write(path, config)
	c, ok := Open(path)
	if !ok {
		t.Fatal("valid profile rejected")
	}
	defer c.Close()
	target := Target{Origin: one, Host: "a.example", Space: "Shared"}
	if !c.allows("Lab", target) || c.allows("lab", target) ||
		!c.allows("Lab", Target{Origin: two, Host: "b.example:8443", Space: "Shared"}) ||
		c.allows("Lab", Target{Origin: two, Host: target.Host, Space: target.Space}) ||
		c.allows("Lab", Target{Origin: one, Host: target.Host, Space: "shared"}) {
		t.Fatal("profile, origin, host and space must match together")
	}
	reject := func(label string) {
		t.Helper()
		if client, ok := Open(path); ok {
			client.Close()
			t.Errorf("accepted %s", label)
		}
	}
	for _, tc := range []struct{ label, from, to string }{
		{"duplicate profile", `"Lab"`, `"Lab","profile":"Lab"`},
		{"invalid profile", "Lab", "a/b"},
		{"unknown field", `"Lab"`, `"Lab","url":"other"`},
		{"duplicate origin", two, one},
		{"invalid origin", two, "alias"},
		{"duplicate host", "b.example:8443", "a.example"},
		{"ambiguous host", "b.example:8443", "b.example:443"},
		{"duplicate space", `["Shared"]`, `["Shared","Shared"]`},
		{"empty spaces", `["Shared"]`, "[]"},
		{"invalid space", "Shared", "x/y"},
		{"shared file", b, a},
	} {
		write(path, strings.Replace(config, tc.from, tc.to, 1))
		reject(tc.label)
	}
	mixed := strings.Replace(config, `"host":`, `"admission":"`+testAdmission+`","host":`, 1)
	write(path, mixed)
	both, ok := Open(path)
	if !ok {
		t.Fatal("mixed F1 and F2 profile rejected")
	}
	defer both.Close()
	federated := target
	federated.Admission = testAdmission
	if !both.allows("Lab", federated) || both.allows("Lab", target) || c.allows("Lab", federated) ||
		!both.allows("Lab", Target{Origin: two, Host: "b.example:8443", Space: "Shared"}) {
		t.Fatal("profile must bind an admission to exactly one origin")
	}
	for _, tc := range []struct{ label, from, to string }{
		{"empty admission", testAdmission, ""},
		{"short admission", testAdmission, testAdmission[1:]},
		{"uppercase admission", testAdmission, strings.ToUpper(testAdmission)},
		{"origin as admission", testAdmission, one},
		{"another origin as admission", testAdmission, two},
		{"reused admission", `"host":"b.example:8443"`, `"host":"b.example:8443","admission":"` + testAdmission + `"`},
		{"multiple spaces for admission", `["Shared"]`, `["Shared","Other"]`},
		{"duplicate admission field", `"host":`, `"admission":"` + testAdmission + `","host":`},
	} {
		write(path, strings.Replace(mixed, tc.from, tc.to, 1))
		reject(tc.label)
	}
	write(path, config+strings.Repeat(" ", (64<<10)+1-len(config)))
	reject("oversized configuration")
	write(path, config)
	for _, data := range []string{"", "synthetic-a", "one\ntwo", "two\n\n", "two ", strings.Repeat("z", 4097)} {
		write(b, data)
		reject("duplicate or malformed access file")
	}
}

func TestPrivateFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(name string, limit int64, want bool) {
		t.Helper()
		if _, ok := PrivateFile(name, limit); ok != want {
			t.Fatalf("private file accepted=%t, want %t", ok, want)
		}
	}
	check(path, 4, true)
	check(path, 3, false)
	check(dir, 4, false)
	check(dir+"/./data", 4, false)
	for _, mode := range []os.FileMode{0640, 0604, 0700, 0400} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		check(path, 4, mode == 0400)
	}
	link := filepath.Join(dir, "alias")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	check(link, 4, false)
	if err := os.Link(path, filepath.Join(dir, "copy")); err != nil {
		t.Fatal(err)
	}
	check(path, 4, false)
}

func TestCanonicalHost(t *testing.T) {
	for _, host := range []string{"a-b.example", "a.example:65535", "192.0.2.1", "[::1]", "[2001:db8::1]:8443"} {
		if !ValidHost(host) {
			t.Errorf("rejected %q", host)
		}
	}
	for _, host := range []string{
		"", "A.example", "a.example.", "a..example", "-a.example", "a.example/path", "user@a.example",
		"https://a.example", "a.example:443", "a.example:0", "a.example:080", "a.example:65536",
		"127.1", "192.0.02.1", "[192.0.2.1]", "::1", "[0::1]", "[fe80::1%eth0]", "[::ffff:192.0.2.1]",
	} {
		if ValidHost(host) {
			t.Errorf("accepted %q", host)
		}
	}
}
