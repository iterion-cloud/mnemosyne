package mnemosyne

import (
	"bytes"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"
)

// The CLI runs on a private host with direct database access. It never uses an
// agent's credential and has no corresponding HTTP route or MCP tool.
const AdminUsage = `mnemosyne                         serve HTTP and MCP
mnemosyne init                    initialize an empty access registry
mnemosyne migrate --agents-file PATH
mnemosyne onboarding --file PATH  reconcile one source (private absolute path or -)
mnemosyne agent list [--after ID] print a private JSON page of agents and grants
mnemosyne agent add ID --digest-file PATH
mnemosyne agent rotate ID --digest-file PATH
mnemosyne agent disable ID        permanently retire the ID and credential
mnemosyne grant ID SPACE read|write
mnemosyne revoke ID SPACE
mnemosyne federation epoch PREVIOUS NEXT   use - for the first PREVIOUS
mnemosyne federation sponsor FILE
mnemosyne federation accept FILE --digest-file PATH
mnemosyne federation withdraw ID
mnemosyne federation reserve --digest-file PATH
Federation files require private absolute paths or - for at most one input.
Set FDB_CLUSTER_FILE. A path of - reads from stdin. Supply a hexadecimal SHA-256
digest, never the token. Use migrate instead of init for an existing installation.`

type adminError string

func (e adminError) Error() string { return string(e) }

// End a read-only decision at its snapshot, without attempting a commit.
// There is no audit entry for the retry loop to recognise on a later snapshot.
var errUnchanged = errors.New("access already in requested state")

type change struct {
	Op         string
	At         time.Time
	Operator   string
	Action     string
	ID         string `json:",omitempty"`
	Space      string `json:",omitempty"`
	Role       string `json:",omitempty"`
	Imported   int    `json:",omitempty"`
	Request    string `json:",omitempty"`
	Source     string `json:",omitempty"`
	Revision   int64  `json:",omitempty"`
	Generation int64  `json:",omitempty"`
	LeaseUntil int64  `json:",omitempty"`
}

// RunAdmin is the error-only interface used by programmatic callers.
func RunAdmin(db Store, args []string, stdin io.Reader) error {
	return RunAdminCLI(db, args, stdin, io.Discard)
}

// RunAdminCLI prints a private listing or acknowledges a change. Never echo
// arguments, database keys, file contents or untrusted parser diagnostics.
func RunAdminCLI(db Store, args []string, stdin io.Reader, stdout io.Writer) error {
	operator := os.Getenv("MNEMOSYNE_OPERATOR")
	if operator != "" && !name.MatchString(operator) {
		return adminError("invalid MNEMOSYNE_OPERATOR")
	}
	var err error
	if len(args) >= 2 && args[0] == "agent" && args[1] == "list" {
		err = listAgents(db, args[2:], stdout)
	} else {
		c := change{Op: rand.Text(), At: time.Now().UTC(), Operator: operator}
		if err = c.run(db, args, stdin); err == nil {
			if _, err := io.WriteString(stdout, "OK\n"); err != nil {
				return adminError("cannot write acknowledgement")
			}
			return nil
		}
	}
	var safe adminError
	if err == nil || errors.As(err, &safe) {
		return err
	}
	if errors.Is(err, registryUnavailable) {
		return registryUnavailable
	}
	return adminError("access registry transaction failed, verify the database and retry")
}

// Never serialize the registry rows themselves. In particular, agent values
// carry credential material, and retired agents can still be awaiting cleanup.
type listedAgent struct {
	ID       string            `json:"id"`
	Disabled bool              `json:"disabled"`
	Spaces   map[string]string `json:"spaces"`
}

type agentPage struct {
	Agents []listedAgent `json:"agents"`
	Next   string        `json:"next,omitempty"`
}

func listAgents(db Store, args []string, stdout io.Writer) error {
	const limit = 64
	begin, end := subtree(agentPrefix, "")
	if len(args) != 0 {
		if len(args) != 2 || args[0] != "--after" || !name.MatchString(args[1]) {
			return adminError(AdminUsage)
		}
		begin = agentPrefix + args[1] + "\x00"
	}
	var page agentPage
	err := db.Update(func(tx Tx) error {
		if err := registryReady(tx); err != nil {
			return err
		}
		rows, err := tx.Range(begin, end, limit+1)
		if err != nil {
			return err
		}
		page = agentPage{Agents: make([]listedAgent, 0, len(rows))}
		for i, row := range rows {
			if i == limit {
				page.Next = page.Agents[i-1].ID
				break
			}
			id := strings.TrimPrefix(row.Key, agentPrefix)
			if !name.MatchString(id) {
				return registryUnavailable
			}
			entry := listedAgent{ID: id, Disabled: string(row.Value) == retired, Spaces: map[string]string{}}
			if !entry.Disabled {
				if len(row.Value) != len(principal{}.digest) {
					return registryUnavailable
				}
				a, err := grants(tx, id)
				if err != nil {
					return err
				}
				entry.Spaces = a.Spaces
			}
			page.Agents = append(page.Agents, entry)
		}
		return nil
	})
	if err != nil {
		return err
	}
	// FoundationDB may have retried the callback. Emit only its final result.
	if err := json.NewEncoder(stdout).Encode(page); err != nil {
		return adminError("cannot write listing")
	}
	return nil
}

func readInput(path string, stdin io.Reader, limit int64) ([]byte, error) {
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return nil, adminError("cannot open input file")
		}
		defer f.Close()
		stdin = f
	}
	if stdin == nil {
		return nil, adminError("missing input")
	}
	data, err := io.ReadAll(io.LimitReader(stdin, limit+1))
	if err != nil || len(data) == 0 || int64(len(data)) > limit {
		return nil, adminError("invalid input size or read failure")
	}
	return data, nil
}

func decodeDigest(data []byte, digest *[32]byte) error {
	data = bytes.TrimSpace(data)
	if len(data) != 64 {
		return adminError("expected a SHA-256 digest in hexadecimal")
	}
	if _, err := hex.Decode(digest[:], data); err != nil {
		return adminError("invalid hexadecimal digest")
	}
	return nil
}

func (c change) run(db Store, args []string, stdin io.Reader) error {
	const usage = adminError(AdminUsage)
	var digest [32]byte
	switch {
	case len(args) > 0 && args[0] == "federation":
		return c.federation(db, args[1:], stdin)
	case len(args) == 3 && args[0] == "onboarding" && args[1] == "--file":
		return c.onboard(db, args[2], stdin)
	case len(args) == 1 && args[0] == "init":
		return c.bootstrap(db, nil, nil)
	case len(args) == 3 && args[0] == "migrate" && args[1] == "--agents-file":
		data, err := readInput(args[2], stdin, 4<<20)
		if err != nil {
			return err
		}
		agents, err := ParseAgents(bytes.NewReader(data))
		if err != nil {
			return adminError("invalid agent policy")
		}
		fingerprint := sha512.Sum384(data)
		return c.bootstrap(db, agents, fingerprint[:])
	case len(args) == 5 && args[0] == "agent" && (args[1] == "add" || args[1] == "rotate") && args[3] == "--digest-file":
		c.Action, c.ID = args[1], args[2]
		data, err := readInput(args[4], stdin, 66)
		if err != nil {
			return err
		}
		if err := decodeDigest(data, &digest); err != nil {
			return err
		}
	case len(args) == 3 && args[0] == "agent" && args[1] == "disable":
		c.Action, c.ID = "disable", args[2]
	case len(args) == 4 && args[0] == "grant" && (args[3] == "read" || args[3] == "write"):
		c.Action, c.ID, c.Space, c.Role = "grant", args[1], args[2], args[3]
	case len(args) == 3 && args[0] == "revoke":
		c.Action, c.ID, c.Space = "revoke", args[1], args[2]
	default:
		return usage
	}
	if !name.MatchString(c.ID) || ((c.Action == "grant" || c.Action == "revoke") && !name.MatchString(c.Space)) {
		return adminError("invalid agent or space name")
	}
	err := c.update(db, func(tx Tx) error { return c.apply(tx, digest) })
	if err != nil || c.Action != "disable" {
		return err
	}
	// An ID is never reissued. Remove its memberships in bounded batches only
	// after its token has stopped working. Re-running disable resumes cleanup.
	if err := clearGrants(db, c.ID); err != nil {
		return adminError("agent disabled, repeat disable to finish removing memberships")
	}
	return nil
}

func (c change) update(db Store, apply func(Tx) error) error {
	err := db.Update(func(tx Tx) error {
		if err := registryReady(tx); err != nil {
			return err
		}
		// A retry after an unknown commit result must not undo an intervening
		// revoke. The operation ID is generated once per CLI invocation.
		prior, err := tx.Get(auditPrefix + c.Op)
		if err != nil || prior != nil {
			return err
		}
		if err := apply(tx); err != nil {
			return err
		}
		tx.Put(auditPrefix+c.Op, pack(c))
		return nil
	})
	if errors.Is(err, errUnchanged) {
		return nil
	}
	return err
}

// Import is one transaction. Retrying the same input acknowledges the original
// import without ever replaying old grants, even after rotation or revocation.
func (c change) bootstrap(db Store, agents map[[32]byte]Actor, fingerprint []byte) error {
	const source = accessRoot + "migration"
	c.Action = "init"
	if agents != nil {
		c.Action, c.Imported = "migrate", len(agents)
	}
	return db.Update(func(tx Tx) error {
		begin, end := subtree(accessRoot, "")
		rows, err := tx.Range(begin, end, 1)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			if err = registryReady(tx); err != nil {
				return err
			}
			if agents == nil {
				return nil
			}
			previous, err := tx.Get(source)
			if err != nil {
				return err
			}
			if bytes.Equal(previous, fingerprint) {
				return nil
			}
			return adminError("registry already initialized, refusing a different import")
		}
		tx.Put(schemaKey, []byte(schema))
		if agents != nil {
			tx.Put(source, fingerprint)
		}
		for digest, a := range agents {
			bind(tx, a.ID, digest)
			for space, role := range a.Spaces {
				setRole(tx, a.ID, space, role)
			}
		}
		tx.Put(auditPrefix+c.Op, pack(c))
		return nil
	})
}

func bind(tx Tx, id string, digest [32]byte) {
	tx.Put(agentPrefix+id, digest[:])
	tx.Put(tokenPrefix+string(digest[:]), []byte(id))
}

func setRole(tx Tx, id, space, role string) {
	key, member := grantRoot(id)+space, memberPrefix+space+"/"+id
	if role == "" {
		tx.Delete(key)
		tx.Delete(member)
		return
	}
	tx.Put(key, []byte(role))
	tx.Put(member, []byte("1"))
}

func (c change) apply(tx Tx, digest [32]byte) error {
	current, err := tx.Get(agentPrefix + c.ID)
	if err != nil {
		return err
	}
	if string(current) == retired {
		if c.Action == "disable" {
			return errUnchanged
		}
		return adminError("agent permanently disabled")
	}
	if current == nil && c.Action != "add" {
		return adminError("unknown agent")
	}
	if current != nil && len(current) != len(digest) {
		return registryUnavailable
	}
	switch c.Action {
	case "add", "rotate":
		if bytes.Equal(current, digest[:]) {
			return errUnchanged
		}
		if current != nil && c.Action == "add" {
			return adminError("agent already exists")
		}
		owner, err := tx.Get(tokenPrefix + string(digest[:]))
		if err != nil {
			return err
		}
		if owner != nil {
			return adminError("credential already registered or retired")
		}
		if current != nil {
			tx.Put(tokenPrefix+string(current), []byte(retired))
		}
		bind(tx, c.ID, digest)
	case "disable":
		tx.Put(tokenPrefix+string(current), []byte(retired))
		tx.Put(agentPrefix+c.ID, []byte(retired))
	case "grant", "revoke":
		old, err := tx.Get(grantRoot(c.ID) + c.Space)
		if err != nil {
			return err
		}
		pinned, err := c.pinManual(tx)
		if err != nil {
			return err
		}
		if !pinned && string(old) == c.Role {
			return errUnchanged
		}
		setRole(tx, c.ID, c.Space, c.Role)
	default:
		return adminError("unknown access operation")
	}
	return nil
}

func clearGrants(db Store, id string) error {
	prefix := grantRoot(id)
	begin, end := subtree(prefix, "")
	const batch = 256
	for {
		var count int
		err := db.Update(func(tx Tx) error {
			rows, err := tx.Range(begin, end, batch)
			if err != nil {
				return err
			}
			count = len(rows)
			for _, row := range rows {
				setRole(tx, id, row.Key[len(prefix):], "")
			}
			return nil
		})
		if err != nil || count < batch {
			return err
		}
	}
}

// ParseAgents validates the complete legacy policy before starting a migration.
func ParseAgents(reader io.Reader) (map[[32]byte]Actor, error) {
	var entries []struct {
		Actor
		Digest string
	}
	dec := json.NewDecoder(reader)
	dec.DisallowUnknownFields()
	bad := errors.New("invalid agent policy")
	if dec.Decode(&entries) != nil || dec.Decode(new(any)) != io.EOF || len(entries) == 0 {
		return nil, bad
	}
	agents := make(map[[32]byte]Actor)
	ids := map[string]bool{}
	for _, entry := range entries {
		b, err := hex.DecodeString(entry.Digest)
		if err != nil || len(b) != 32 || len(entry.Spaces) == 0 || !name.MatchString(entry.ID) || ids[entry.ID] {
			return nil, bad
		}
		for space, role := range entry.Spaces {
			if !name.MatchString(space) || (role != "read" && role != "write") {
				return nil, bad
			}
		}
		key := [32]byte(b)
		if _, exists := agents[key]; exists {
			return nil, bad
		}
		agents[key] = entry.Actor
		ids[entry.ID] = true
	}
	return agents, nil
}
