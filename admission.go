package mnemosyne

import (
	"bytes"
	"crypto/subtle"
	"io"
	"regexp"
	"time"

	"mnemosyne/internal/citation"
	"mnemosyne/internal/federation"
	"mnemosyne/internal/strictjson"
)

const (
	admissionRoot  = accessRoot + "f2/"
	epochKey       = admissionRoot + "epoch"
	epochPrefix    = admissionRoot + "epoch/"
	decisionPrefix = admissionRoot + "decision/"
	peerEpoch      = "peer"
)

var admissionDenied = refusal{403, "admission denied"}

// The two parties exchange only this object. Neither local credential
// fingerprint is part of the agreement, even on the private status route.
type agreement struct {
	ID      string `json:"id"`
	Origin  string `json:"origin"`
	Sponsor string `json:"sponsor"`
	Subject string `json:"subject"`
	Space   string `json:"space"`
	Role    string `json:"role"`
	Expires string `json:"expires"`
}

// time.Parse alone also accepts single-digit hours, decimal commas and
// precision beyond what the server can enforce.
var utcExpiry = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)

func (g agreement) expiry() (time.Time, bool) {
	if !citation.ValidOrigin(g.ID) || !citation.ValidOrigin(g.Origin) || !citation.ValidOrigin(g.Sponsor) ||
		g.ID == g.Origin || g.ID == g.Sponsor || g.Origin == g.Sponsor ||
		!name.MatchString(g.Subject) || !name.MatchString(g.Space) || g.Role != "read" || !utcExpiry.MatchString(g.Expires) {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, g.Expires)
	return t, err == nil
}

func (g agreement) valid() bool {
	_, ok := g.expiry()
	return ok
}

func (g agreement) active(now time.Time) bool {
	end, ok := g.expiry()
	return ok && end.After(now) && end.Sub(now) <= 24*time.Hour
}

func checkEpoch(tx Tx, expected string) error {
	if err := registryReady(tx); err != nil {
		return err
	}
	current, _, err := currentEpoch(tx)
	if err != nil {
		return err
	}
	if current == "-" || current != expected {
		return registryUnavailable
	}
	return nil
}

// Each epoch remains reserved. A local epoch records its predecessor so an
// exact replay can be distinguished from an attempt to reuse an old epoch.
func currentEpoch(tx Tx) (current, previous string, err error) {
	active, err := tx.Get(epochKey)
	if err != nil {
		return "", "", err
	}
	if active == nil {
		return "-", "", nil
	}
	current = string(active)
	if !citation.ValidOrigin(current) {
		return "", "", registryUnavailable
	}
	prior, err := tx.Get(epochPrefix + current)
	if err != nil {
		return "", "", err
	}
	previous = string(prior)
	if previous != "-" && (!citation.ValidOrigin(previous) || previous == current) {
		return "", "", registryUnavailable
	}
	return current, previous, nil
}

// An active decision is the local registry's 32-byte SHA-256 fingerprint
// followed by the immutable agreement. Withdrawal replaces it with retired.
// Reading this same key on every attempt makes concurrent withdrawals conflict
// with the origin's receipt write.
func decision(tx Tx, local, id string, now time.Time, expected *agreement) (agreement, []byte, error) {
	if err := checkEpoch(tx, local); err != nil {
		return agreement{}, nil, err
	}
	if !citation.ValidOrigin(id) {
		return agreement{}, nil, admissionDenied
	}
	row, err := tx.Get(decisionPrefix + id)
	if err != nil {
		return agreement{}, nil, err
	}
	if len(row) <= 32 {
		return agreement{}, nil, admissionDenied
	}
	// registerAgreement stores the canonical encoding. An exact match
	// still needs the ID and lifetime checks on every transaction attempt.
	if expected != nil && expected.ID == id && expected.active(now) && bytes.Equal(row[32:], pack(*expected)) {
		return *expected, row[:32], nil
	}
	var g agreement
	if !strictjson.Decode(row[32:], &g) || g.ID != id || !g.active(now) {
		return agreement{}, nil, admissionDenied
	}
	return g, row[:32], nil
}

func accepted(tx Tx, origin, id string, digest [32]byte, now time.Time) (agreement, error) {
	g, stored, err := decision(tx, origin, id, now, nil)
	if err != nil {
		return agreement{}, err
	}
	if g.Origin != origin || subtle.ConstantTimeCompare(stored, digest[:]) != 1 {
		return agreement{}, admissionDenied
	}
	owner, err := tx.Get(tokenPrefix + string(stored))
	if err != nil {
		return agreement{}, err
	}
	if string(owner) != retired {
		return agreement{}, admissionDenied
	}
	return g, nil
}

func sponsored(tx Tx, sponsor string, g agreement, now time.Time) error {
	// Invalid IDs must still go through checkEpoch before any denial.
	if citation.ValidOrigin(g.ID) && citation.ValidOrigin(sponsor) {
		if reads := prefetchStatus(tx, sponsor, g.ID); reads != nil {
			defer reads.cancelPending()
			tx = reads
		}
	}
	local, stored, err := decision(tx, sponsor, g.ID, now, &g)
	if err != nil {
		return err
	}
	if local != g || g.Sponsor != sponsor {
		return admissionDenied
	}
	current, err := subjectDigest(tx, g.Subject)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(stored, current) != 1 {
		return admissionDenied
	}
	return nil
}

func subjectDigest(tx Tx, subject string) ([]byte, error) {
	current, err := tx.Get(agentPrefix + subject)
	if err != nil {
		return nil, err
	}
	if len(current) != 32 {
		return nil, admissionDenied
	}
	owner, err := tx.Get(tokenPrefix + string(current))
	if err != nil {
		return nil, err
	}
	if string(owner) != subject {
		return nil, admissionDenied
	}
	return current, nil
}

func federationInput(path string, stdin io.Reader, limit int64) ([]byte, error) {
	if path == "-" {
		return readInput(path, stdin, limit)
	}
	data, ok := federation.PrivateFile(path, limit)
	if !ok {
		return nil, adminError("cannot read private federation input")
	}
	return data, nil
}

func (c change) federation(db Store, args []string, stdin io.Reader) error {
	const usage = adminError(AdminUsage)
	var g agreement
	var digest [32]byte
	var digestPath string
	switch {
	case len(args) == 3 && args[0] == "epoch":
		if (args[1] != "-" && !citation.ValidOrigin(args[1])) || !citation.ValidOrigin(args[2]) || args[1] == args[2] {
			return adminError("invalid federation epoch")
		}
		c.ID = args[2]
	case len(args) == 2 && args[0] == "withdraw":
		if !citation.ValidOrigin(args[1]) {
			return adminError("invalid admission ID")
		}
		c.ID = args[1]
	case len(args) == 3 && args[0] == "reserve" && args[1] == "--digest-file":
		digestPath = args[2]
	case len(args) == 2 && args[0] == "sponsor",
		len(args) == 4 && args[0] == "accept" && args[2] == "--digest-file":
		if args[0] == "accept" {
			digestPath = args[3]
			if args[1] == "-" && digestPath == "-" {
				return usage
			}
		}
		data, err := federationInput(args[1], stdin, 4<<10)
		if err != nil {
			return err
		}
		if !strictjson.Decode(data, &g) || !g.valid() {
			return adminError("invalid federation agreement")
		}
		c.ID = g.ID
	default:
		return usage
	}
	if args[0] == "accept" || args[0] == "reserve" {
		data, err := federationInput(digestPath, stdin, 66)
		if err != nil {
			return err
		}
		if err := decodeDigest(data, &digest); err != nil {
			return err
		}
	}
	c.Action = "federation " + args[0]
	return c.update(db, func(tx Tx) error {
		switch args[0] {
		case "epoch":
			return advanceEpoch(tx, args[1], c.ID)
		case "reserve":
			return reserveDigest(tx, digest, true)
		case "withdraw":
			return withdraw(tx, c.ID)
		default:
			return registerAgreement(tx, g, digest, args[0] == "accept")
		}
	})
}

const idReserved = adminError("federation identifier already reserved")

// Local and peer epochs share a namespace with admission IDs. Remember even
// the peer epochs so an old sponsorship can never be mistaken for acceptance.
func reserveEpoch(tx Tx, id, previous string) error {
	d, err := tx.Get(decisionPrefix + id)
	if err != nil {
		return err
	}
	if d != nil {
		return idReserved
	}
	prior, err := tx.Get(epochPrefix + id)
	if err != nil {
		return err
	}
	if prior != nil {
		if previous == peerEpoch && string(prior) == peerEpoch {
			return nil
		}
		return idReserved
	}
	tx.Put(epochPrefix+id, []byte(previous))
	return nil
}

func advanceEpoch(tx Tx, previous, next string) error {
	current, prior, err := currentEpoch(tx)
	if err != nil {
		return err
	}
	if current == next && prior == previous {
		return errUnchanged
	}
	if current != previous {
		return adminError("unexpected current federation epoch")
	}
	if err := reserveEpoch(tx, next, previous); err != nil {
		return err
	}
	tx.Put(epochKey, []byte(next))
	return nil
}

// Restoration may reinstate a missing reservation but must never take a
// credential away from a local agent or assign it to another admission.
func reserveDigest(tx Tx, digest [32]byte, restore bool) error {
	key := tokenPrefix + string(digest[:])
	prior, err := tx.Get(key)
	if err != nil {
		return err
	}
	if restore && string(prior) == retired {
		return errUnchanged
	}
	if prior != nil {
		return adminError("credential already registered or retired")
	}
	tx.Put(key, []byte(retired))
	return nil
}

func writeDecision(tx Tx, id string, value []byte) error {
	epoch, err := tx.Get(epochPrefix + id)
	if err != nil {
		return err
	}
	if epoch != nil {
		return idReserved
	}
	tx.Put(decisionPrefix+id, value)
	return nil
}

func withdraw(tx Tx, id string) error {
	prior, err := tx.Get(decisionPrefix + id)
	if err != nil {
		return err
	}
	if string(prior) == retired {
		return errUnchanged
	}
	// A withdrawal can arrive before either operator receives the mandate.
	return writeDecision(tx, id, []byte(retired))
}

func registerAgreement(tx Tx, g agreement, digest [32]byte, accept bool) error {
	local, peer := g.Sponsor, g.Origin
	if accept {
		local, peer = g.Origin, g.Sponsor
	}
	currentEpochID, _, err := currentEpoch(tx)
	if err != nil {
		return err
	}
	if local != currentEpochID {
		return adminError("agreement does not match local epoch")
	}
	if !g.active(time.Now()) {
		return adminError("agreement must expire within the next 24 hours")
	}
	if !accept {
		current, err := subjectDigest(tx, g.Subject)
		if err == admissionDenied {
			return adminError("inactive federation subject")
		}
		if err != nil {
			return err
		}
		copy(digest[:], current)
	}
	key := decisionPrefix + g.ID
	prior, err := tx.Get(key)
	if err != nil {
		return err
	}
	row := append(digest[:], pack(g)...)
	if bytes.Equal(prior, row) {
		return errUnchanged
	}
	if prior != nil {
		return idReserved
	}
	if err := reserveEpoch(tx, peer, peerEpoch); err != nil {
		return err
	}
	if accept {
		if err := reserveDigest(tx, digest, false); err != nil {
			return err
		}
	}
	return writeDecision(tx, g.ID, row)
}
