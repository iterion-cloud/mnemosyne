//go:build unix

package mnemosyne

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"
	"time"
)

func registryAgreement() agreement {
	return agreement{
		ID: strings.Repeat("c", 32), Origin: strings.Repeat("a", 32), Sponsor: strings.Repeat("b", 32),
		Subject: "fixture-subject", Space: "fixture-space", Role: "read",
		Expires: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
	}
}

func TestAgreementBounds(t *testing.T) {
	g := registryAgreement()
	end := time.Date(2027, 1, 3, 5, 6, 7, 0, time.UTC)
	g.Expires = end.Format(time.RFC3339)
	if !g.valid() || !g.active(end.Add(-24*time.Hour)) || !g.active(end.Add(-time.Nanosecond)) ||
		g.active(end.Add(-24*time.Hour-time.Nanosecond)) || g.active(end) || g.active(end.Add(time.Second)) {
		t.Fatal("wrong admission lifetime")
	}
	for _, mutate := range []func(*agreement){
		func(a *agreement) { a.ID = a.ID[1:] },
		func(a *agreement) { a.Origin = strings.ToUpper(a.Origin) },
		func(a *agreement) { a.Sponsor += "z" },
		func(a *agreement) { a.ID = a.Origin },
		func(a *agreement) { a.ID = a.Sponsor },
		func(a *agreement) { a.Sponsor = a.Origin },
		func(a *agreement) { a.Subject = "a/b" },
		func(a *agreement) { a.Space = "" },
		func(a *agreement) { a.Role = "write" },
		func(a *agreement) { a.Expires = "2027-01-03T05:06:07+00:00" },
		func(a *agreement) { a.Expires = "2027-01-03T5:06:07Z" },
		func(a *agreement) { a.Expires = "2027-01-03T05:06:07,1Z" },
		func(a *agreement) { a.Expires = "2027-01-03T05:06:07.1111111111Z" },
		func(a *agreement) { a.Expires = "2027-02-29T05:06:07Z" },
	} {
		bad := g
		mutate(&bad)
		if bad.valid() || bad.active(end.Add(-time.Hour)) {
			t.Fatal("accepted malformed agreement")
		}
	}
}

// A refusal must be atomic, and the CLI must not echo any inputs.
func registryCommand(t *testing.T, db Store, ok bool, input string, args ...string) {
	t.Helper()
	m, inMemory := db.(*memory)
	var before records
	if !ok && inMemory {
		before = maps.Clone(m.data)
	}
	var out bytes.Buffer
	err := RunAdminCLI(db, args, strings.NewReader(input), &out)
	if ok {
		if err != nil || out.String() != "OK\n" {
			t.Fatalf("unexpected refusal of %s", args[0])
		}
		return
	}
	if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "fixture-") ||
		strings.Contains(err.Error(), testDigest("visitor")) {
		t.Fatal("expected a safe refusal")
	}
	if inMemory && !maps.EqualFunc(before, m.data, bytes.Equal) {
		t.Fatal("rejected command changed the registry")
	}
}

func admissionStore(t *testing.T, epoch string) *memory {
	t.Helper()
	db := &memory{data: records{}}
	registryCommand(t, db, true, "", "init")
	registryCommand(t, db, true, "", "federation", "epoch", "-", epoch)
	return db
}

func agreementFile(t *testing.T, g agreement) string {
	t.Helper()
	path := t.TempDir() + "/fixture-agreement"
	if err := os.WriteFile(path, pack(g), 0600); err != nil {
		t.Fatal("could not write agreement fixture")
	}
	return path
}

func TestAcceptanceAndReservations(t *testing.T) {
	g := registryAgreement()
	db := admissionStore(t, g.Origin)
	path := agreementFile(t, g)
	digest := sha256.Sum256([]byte("visitor"))
	accept := func(ok bool, token string, file string) {
		t.Helper()
		registryCommand(t, db, ok, testDigest(token), "federation", "accept", file, "--digest-file", "-")
	}
	accept(true, "visitor", path)
	before := maps.Clone(db.data)
	accept(true, "visitor", path)
	accept(false, "next", path)
	other := g
	other.Space = "elsewhere"
	accept(false, "visitor", agreementFile(t, other))
	other.ID = strings.Repeat("d", 32)
	second := agreementFile(t, other)
	accept(false, "visitor", second)
	registryCommand(t, db, false, testDigest("visitor"), "agent", "add", "local", "--digest-file", "-")
	if !maps.EqualFunc(before, db.data, bytes.Equal) {
		t.Fatal("replayed admission changed registry or audit")
	}
	got, err := accepted(db.data, g.Origin, g.ID, digest, time.Now())
	if err != nil || got != g {
		t.Fatal("valid acceptance refused")
	}
	if _, err := accepted(db.data, g.Origin, g.ID, [32]byte{}, time.Now()); err != admissionDenied {
		t.Fatal("accepted wrong visitor")
	}
	if _, err := accepted(db.data, g.Origin, g.ID, digest, time.Now().Add(2*time.Hour)); err != admissionDenied {
		t.Fatal("accepted expired visitor")
	}
	if err := sponsored(db.data, g.Origin, g, time.Now()); err != admissionDenied {
		t.Fatal("acceptance used as sponsorship")
	}
	missingReservation := maps.Clone(db.data)
	delete(missingReservation, tokenPrefix+string(digest[:]))
	if _, err := accepted(missingReservation, g.Origin, g.ID, digest, time.Now()); err != admissionDenied {
		t.Fatal("accepted visitor without reservation")
	}
	acceptances := 0
	for key, val := range db.data {
		if strings.HasPrefix(key, agentPrefix) || strings.HasPrefix(key, grantPrefix) || strings.HasPrefix(key, memberPrefix) {
			t.Fatal("acceptance introduced a local principal")
		}
		if !strings.HasPrefix(key, auditPrefix) {
			continue
		}
		if bytes.Contains(val, digest[:]) || bytes.Contains(val, []byte(testDigest("visitor"))) || bytes.Contains(val, []byte("fixture-")) {
			t.Fatal("sensitive admission data in audit")
		}
		if bytes.Contains(val, []byte("federation accept")) && bytes.Contains(val, []byte(g.ID)) {
			acceptances++
		}
	}
	if acceptances != 1 {
		t.Fatal("expected one acceptance in audit")
	}
	registryCommand(t, db, true, "", "federation", "withdraw", g.ID)
	accept(false, "visitor", path)
	accept(false, "next", path)
	accept(false, "visitor", second)
	accept(true, "next", second)
	if _, err := accepted(db.data, g.Origin, g.ID, digest, time.Now()); err != admissionDenied {
		t.Fatal("revived old admission")
	}
	if got, err := accepted(db.data, g.Origin, other.ID, sha256.Sum256([]byte("next")), time.Now()); err != nil || got != other {
		t.Fatal("new admission refused")
	}

	// Replay a missing reservation on an independent restored registry.
	db = admissionStore(t, g.Origin)
	reserve := []string{"federation", "reserve", "--digest-file", "-"}
	registryCommand(t, db, true, testDigest("visitor"), reserve...)
	before = maps.Clone(db.data)
	registryCommand(t, db, true, testDigest("visitor"), reserve...)
	if !maps.EqualFunc(before, db.data, bytes.Equal) {
		t.Fatal("reservation replay changed registry")
	}
	accept(false, "visitor", path)
	registryCommand(t, db, false, testDigest("visitor"), "agent", "add", "local", "--digest-file", "-")
	registryCommand(t, db, true, testDigest("local"), "agent", "add", "local", "--digest-file", "-")
	registryCommand(t, db, false, testDigest("local"), reserve...)
	accept(false, "local", path)
	registryCommand(t, db, true, "", "agent", "disable", "local")
	accept(false, "local", path)
}

func TestSponsorshipTracksIdentity(t *testing.T) {
	g := registryAgreement()
	db := admissionStore(t, g.Sponsor)
	sponsor := func(ok bool, a agreement) {
		t.Helper()
		registryCommand(t, db, ok, string(pack(a)), "federation", "sponsor", "-")
	}
	sponsor(false, g)
	registryCommand(t, db, true, testDigest("first"), "agent", "add", g.Subject, "--digest-file", "-")
	sponsor(true, g)
	before := maps.Clone(db.data)
	sponsor(true, g)
	if !maps.EqualFunc(before, db.data, bytes.Equal) || sponsored(db.data, g.Sponsor, g, time.Now()) != nil {
		t.Fatal("sponsorship replay failed")
	}
	changed := g
	changed.Expires = time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339Nano)
	sponsor(false, changed)
	if sponsored(db.data, g.Sponsor, changed, time.Now()) != admissionDenied ||
		sponsored(db.data, g.Sponsor, g, time.Now().Add(2*time.Hour)) != admissionDenied {
		t.Fatal("sponsor validated changed or expired agreement")
	}
	registryCommand(t, db, true, testDigest("second"), "agent", "rotate", g.Subject, "--digest-file", "-")
	sponsor(false, g)
	if sponsored(db.data, g.Sponsor, g, time.Now()) != admissionDenied {
		t.Fatal("rotation preserved an old sponsorship")
	}
	g.ID = strings.Repeat("d", 32)
	sponsor(true, g)
	registryCommand(t, db, true, "", "agent", "disable", g.Subject)
	sponsor(false, g)
	if sponsored(db.data, g.Sponsor, g, time.Now()) != admissionDenied {
		t.Fatal("disable preserved a sponsorship")
	}
}

func TestAdmissionEpochs(t *testing.T) {
	g := registryAgreement()
	next := strings.Repeat("d", 32)
	db := admissionStore(t, g.Origin)
	registryCommand(t, db, true, testDigest("visitor"), "federation", "accept", agreementFile(t, g), "--digest-file", "-")
	epoch := func(ok bool, previous, current string) {
		t.Helper()
		registryCommand(t, db, ok, "", "federation", "epoch", previous, current)
	}
	epoch(false, "-", next)
	epoch(false, g.Sponsor, next)
	epoch(false, g.Origin, g.Origin)
	epoch(false, g.Origin, g.ID)
	epoch(false, g.Origin, g.Sponsor)
	epoch(true, g.Origin, next)
	epoch(true, g.Origin, next)
	epoch(false, "-", next)
	epoch(false, next, g.Origin)
	epoch(false, "-", g.Origin)
	digest := sha256.Sum256([]byte("visitor"))
	if _, err := accepted(db.data, g.Origin, g.ID, digest, time.Now()); err != registryUnavailable {
		t.Fatal("old external witness still served")
	}
	if _, err := accepted(db.data, next, g.ID, digest, time.Now()); err != admissionDenied {
		t.Fatal("old admission survived new epoch")
	}
	if sponsored(db.data, g.Origin, g, time.Now()) != registryUnavailable {
		t.Fatal("sponsor ignored stale witness")
	}
	missingEpoch := maps.Clone(db.data)
	delete(missingEpoch, epochPrefix+next)
	if _, err := accepted(missingEpoch, next, g.ID, digest, time.Now()); err != registryUnavailable {
		t.Fatal("inconsistent epoch treated as functional denial")
	}
	if _, err := accepted(failedDecisionRead{db.data}, next, g.ID, digest, time.Now()); err == nil || err == admissionDenied {
		t.Fatal("decision read error not propagated")
	}
	delete(db.data, schemaKey)
	if _, err := accepted(db.data, next, g.ID, digest, time.Now()); err != registryUnavailable {
		t.Fatal("missing registry treated as functional denial")
	}
}

type failedDecisionRead struct{ Tx }

func (tx failedDecisionRead) Get(k string) ([]byte, error) {
	if strings.HasPrefix(k, decisionPrefix) {
		return nil, errors.New("fixture-decision-unavailable")
	}
	return tx.Tx.Get(k)
}

func TestAdmissionWithdrawAndRetry(t *testing.T) {
	g := registryAgreement()
	for _, side := range []string{g.Origin, g.Sponsor} {
		db := admissionStore(t, side)
		args := []string{"federation", "accept", agreementFile(t, g), "--digest-file", "-"}
		input := testDigest("visitor")
		if side == g.Sponsor {
			registryCommand(t, db, true, testDigest("subject"), "agent", "add", g.Subject, "--digest-file", "-")
			args, input = []string{"federation", "sponsor", "-"}, string(pack(g))
		}
		withdraw := func() { registryCommand(t, db, true, "", "federation", "withdraw", g.ID) }
		withdraw()
		registryCommand(t, db, false, input, args...)

		db = admissionStore(t, side)
		if side == g.Sponsor {
			registryCommand(t, db, true, testDigest("subject"), "agent", "add", g.Subject, "--digest-file", "-")
		}
		registryCommand(t, retryAfterCommit{db, withdraw}, true, input, args...)
		before := maps.Clone(db.data)
		withdraw()
		registryCommand(t, db, false, input, args...)
		if !maps.EqualFunc(before, db.data, bytes.Equal) || string(db.data[decisionPrefix+g.ID]) != retired {
			t.Fatal("retry after uncertain commit undid withdrawal")
		}
	}
}

func TestAdmissionInputs(t *testing.T) {
	g := registryAgreement()
	db := admissionStore(t, g.Origin)
	data := string(pack(g))
	path := agreementFile(t, g)
	digest := path + "-digest"
	if err := os.WriteFile(digest, []byte(testDigest("visitor")+"\n"), 0600); err != nil {
		t.Fatal("cannot make private fixture")
	}
	accept := func(ok bool, body, file, digestPath string) {
		t.Helper()
		registryCommand(t, db, ok, body, "federation", "accept", file, "--digest-file", digestPath)
	}
	for _, bad := range []string{
		"{}", data + "{}", strings.Repeat(" ", 4096) + data,
		strings.Replace(data, `"id":`, `"ID":`, 1),
		strings.Replace(data, `"id":`, `"unknown":"fixture-private","id":`, 1),
		strings.Replace(data, `"role":`, `"role":"read","role":`, 1),
		strings.Replace(data, g.Expires, time.Now().UTC().Add(25*time.Hour).Format(time.RFC3339), 1),
		strings.Replace(data, g.Expires, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), 1),
	} {
		accept(false, bad, "-", digest)
	}
	accept(false, data, "-", "-")
	accept(false, "fixture-not-a-digest", path, "-")
	accept(false, testDigest("visitor"), "fixture-relative", "-")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal("cannot change fixture mode")
	}
	accept(false, "", path, digest)
	accept(true, data, "-", digest)
}
