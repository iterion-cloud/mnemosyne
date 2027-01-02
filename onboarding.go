package mnemosyne

import (
	"bytes"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"mnemosyne/internal/federation"
	"mnemosyne/internal/strictjson"
)

const (
	onboardingRoot = accessRoot + "onboarding/"
	managedPrefix  = onboardingRoot + "identity/"
	manualPrefix   = onboardingRoot + "manual/"
)

// Only the private operator can submit a complete snapshot for a source.
// Membership, consent and the space catalogue are checked before this step.
type onboardingRequest struct {
	Op         string   `json:"op"`
	ID         string   `json:"id"`
	Digest     string   `json:"digest"`
	Owner      string   `json:"owner"`
	Project    string   `json:"project"`
	Source     string   `json:"source"`
	Revision   int64    `json:"revision"`
	Generation int64    `json:"generation"`
	Expires    int64    `json:"expires"`
	Spaces     []string `json:"spaces"`
	// Omit the new field for exact replay of commands from the first pilot.
	LeaseUntil int64 `json:"lease_until,omitempty"`
}

type onboardingSource struct {
	Revision   int64    `json:"revision"`
	Generation int64    `json:"generation"`
	Spaces     []string `json:"spaces"`
	LeaseUntil int64    `json:"lease_until,omitempty"`
}

func (s onboardingSource) valid() bool {
	if s.Revision <= 0 || s.Generation <= 0 || s.Spaces == nil || len(s.Spaces) > 64 {
		return false
	}
	for i, space := range s.Spaces {
		if !name.MatchString(space) || slices.Contains(s.Spaces[:i], space) {
			return false
		}
	}
	return true
}

func (c change) onboard(db Store, path string, stdin io.Reader) error {
	const limit = 16 << 10
	var data []byte
	if path == "-" {
		var err error
		data, err = readInput(path, stdin, limit)
		if err != nil {
			return err
		}
	} else {
		var ok bool
		data, ok = federation.PrivateFile(path, limit)
		if !ok {
			return adminError("cannot read private onboarding input")
		}
	}

	const invalid = adminError("invalid onboarding request")
	var req onboardingRequest
	var digest [32]byte // Existing registry credential format.
	if !strictjson.Decode(data, &req) || len(req.Digest) != 64 || decodeDigest([]byte(req.Digest), &digest) != nil {
		return invalid
	}
	for _, field := range []string{req.Op, req.ID, req.Owner, req.Project, req.Source} {
		if !name.MatchString(field) {
			return invalid
		}
	}
	next := onboardingSource{Revision: req.Revision, Generation: req.Generation, Spaces: req.Spaces}
	if !next.valid() {
		return invalid
	}
	if req.LeaseUntil == 0 {
		// An explicit zero must not silently request the longer default.
		var supplied struct {
			Lease json.RawMessage `json:"lease_until"`
		}
		if json.Unmarshal(data, &supplied) != nil || supplied.Lease != nil {
			return invalid
		}
		if len(req.Spaces) != 0 {
			next.LeaseUntil = req.Expires
		}
	} else {
		if len(req.Spaces) == 0 || req.LeaseUntil < 0 || req.LeaseUntil > req.Expires {
			return invalid
		}
		next.LeaseUntil = req.LeaseUntil
	}
	c.Action, c.ID, c.Request, c.Source = "onboarding", req.ID, req.Op, req.Source
	c.Revision, c.Generation = req.Revision, req.Generation
	c.LeaseUntil = next.LeaseUntil
	// Across CLI invocations, bind the caller's operation to every decoded
	// field. Replays acknowledge the original commit, never its current rights.
	key := onboardingRoot + "operation/" + req.Op
	fingerprint := sha512.Sum384(pack(req))
	return c.update(db, func(tx Tx) error {
		prior, err := tx.Get(key)
		if err != nil {
			return err
		}
		if prior != nil {
			if bytes.Equal(prior, fingerprint[:]) {
				return errUnchanged
			}
			return adminError("incompatible onboarding replay")
		}
		now := time.Now().Unix()
		if req.Expires <= now || req.Expires > now+600 || (next.LeaseUntil != 0 && next.LeaseUntil <= now) {
			return adminError("invalid onboarding expiry")
		}
		if err := req.bindIdentity(tx, digest); err != nil {
			return err
		}
		if err := c.reconcileSource(tx, next); err != nil {
			return err
		}
		tx.Put(key, fingerprint[:])
		return nil
	})
}

func (r onboardingRequest) bindIdentity(tx Tx, digest [32]byte) error {
	identity, err := tx.Get(managedPrefix + r.ID)
	if err != nil {
		return err
	}
	current, err := tx.Get(agentPrefix + r.ID)
	if err != nil {
		return err
	}
	owner, err := tx.Get(tokenPrefix + string(digest[:]))
	if err != nil {
		return err
	}
	binding := r.Owner + "/" + r.Project
	if identity == nil && current == nil && owner == nil {
		bind(tx, r.ID, digest)
		tx.Put(managedPrefix+r.ID, []byte(binding))
		return nil
	}
	// A manual or migrated ID has no binding and cannot be claimed even
	// with its own digest. Rotation and disable remain manual operations.
	if string(identity) != binding || !bytes.Equal(current, digest[:]) || string(owner) != r.ID {
		return adminError("onboarding identity unavailable")
	}
	return nil
}

func (c change) reconcileSource(tx Tx, next onboardingSource) error {
	key := onboardingRoot + "source/" + c.ID + "/" + c.Source
	data, err := tx.Get(key)
	if err != nil {
		return err
	}
	var old onboardingSource
	if data != nil {
		if !strictjson.Decode(data, &old) || !old.valid() || old.LeaseUntil < 0 {
			return registryUnavailable
		}
		if next.Generation <= old.Generation || next.Revision < old.Revision {
			return adminError("stale onboarding snapshot")
		}
	}
	// A renewal also replaces the old deadline on every retained space.
	for _, space := range old.Spaces {
		if old.LeaseUntil == 0 {
			tx.Delete(onboardingRoot + "reader/" + c.ID + "/" + space + "/" + c.Source)
		} else {
			tx.Delete(c.leaseKey(space, old.LeaseUntil))
		}
	}
	for _, space := range next.Spaces {
		tx.Put(c.leaseKey(space, next.LeaseUntil), []byte("1"))
	}
	for _, space := range old.Spaces {
		if !slices.Contains(next.Spaces, space) {
			if err := c.projectLease(tx, space); err != nil {
				return err
			}
		}
	}
	for _, space := range next.Spaces {
		if err := c.projectLease(tx, space); err != nil {
			return err
		}
	}
	// Retain the generation even after the last space is removed.
	tx.Put(key, pack(next))
	return nil
}

func (c change) leaseRoot(space string) string {
	return onboardingRoot + "lease/" + c.ID + "/" + space + "/"
}

// Sort the longest lease first, including ties on distinct sources. A single
// range read finds the union's deadline, without scanning expired readers.
func (c change) leaseKey(space string, until int64) string {
	return fmt.Sprintf("%s%019d/%s", c.leaseRoot(space), math.MaxInt64-until, c.Source)
}

func (c change) projectLease(tx Tx, space string) error {
	manual, err := tx.Get(manualPrefix + c.ID + "/" + space)
	if err != nil || manual != nil {
		return err
	}
	// No automatic source can produce a write. Preserve an explicit
	// write even if it came from a CLI that did not record manual pins.
	stored, err := tx.Get(grantRoot(c.ID) + space)
	if err != nil || string(stored) == "write" {
		return err
	}
	// The range read sees our own writes. A concurrent change to the maximum
	// must conflict, including concurrent withdrawals of the last two sources.
	prefix := c.leaseRoot(space)
	begin, end := subtree(prefix, "")
	rows, err := tx.Range(begin, end, 1)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		setRole(tx, c.ID, space, "")
		return nil
	}
	key, source, ok := strings.Cut(strings.TrimPrefix(rows[0].Key, prefix), "/")
	reverse, err := strconv.ParseInt(key, 10, 64)
	if !ok || !name.MatchString(source) || err != nil || len(key) != 19 || key[0] < '0' ||
		reverse < 0 || reverse == math.MaxInt64 || string(rows[0].Value) != "1" {
		return registryUnavailable
	}
	value := []byte("read@" + strconv.FormatInt(math.MaxInt64-reverse, 10))
	tx.Put(grantRoot(c.ID)+space, value)
	tx.Put(memberPrefix+space+"/"+c.ID, value)
	return nil
}

// An explicit grant takes precedence even when identical to the automatic
// role. Likewise a revoke blocks future snapshots, including new sources.
func (c change) pinManual(tx Tx) (bool, error) {
	identity, err := tx.Get(managedPrefix + c.ID)
	if err != nil || identity == nil {
		return false, err
	}
	key := manualPrefix + c.ID + "/" + c.Space
	old, err := tx.Get(key)
	if err != nil {
		return false, err
	}
	role := c.Role
	if role == "" {
		role = retired
	}
	if string(old) == role {
		return false, nil
	}
	tx.Put(key, []byte(role))
	return true, nil
}
