// Package citation formats and parses a single Mnémosyne reference offline.
package citation

import (
	"regexp"
	"strings"
)

// Reference identifies a note and the revision a reader observed.
type Reference struct {
	Origin   string `json:"origin"`
	Space    string `json:"space"`
	Page     string `json:"page"`
	Block    string `json:"block"`
	Revision string `json:"revision"`
}

const version = "mnemo/1"

// Match the service's name and folder grammar without linking the server.
const namePattern = `[a-zA-Z0-9_-]{1,80}`

var (
	origin   = regexp.MustCompile(`^[0-9a-f]{32}$`)
	name     = regexp.MustCompile(`^` + namePattern + `$`)
	page     = regexp.MustCompile(`^` + namePattern + `(/` + namePattern + `){0,3}$`)
	revision = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func ValidOrigin(s string) bool   { return origin.MatchString(s) }
func ValidName(s string) bool     { return name.MatchString(s) }
func ValidPage(s string) bool     { return page.MatchString(s) }
func ValidRevision(s string) bool { return revision.MatchString(s) }

// Valid checks syntax alone. It never contacts an origin.
func (r Reference) Valid() bool {
	return ValidOrigin(r.Origin) && ValidName(r.Space) && ValidPage(r.Page) &&
		ValidName(r.Block) && ValidRevision(r.Revision)
}

// String returns the canonical line, or the empty string for invalid input.
func (r Reference) String() string {
	if !r.Valid() {
		return ""
	}
	return strings.Join([]string{version, r.Origin, r.Space, r.Page, r.Block, r.Revision}, " ")
}

// Parse expects the entire line without a line terminator.
func Parse(line string) (Reference, bool) {
	fields := strings.SplitN(line, " ", 6)
	if len(fields) != 6 || fields[0] != version {
		return Reference{}, false
	}
	r := Reference{fields[1], fields[2], fields[3], fields[4], fields[5]}
	if !r.Valid() {
		return Reference{}, false
	}
	return r, true
}
