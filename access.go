package mnemosyne

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Separate from kb2/ so that neither exports nor space quotas include the registry.
// IDs and credential fingerprints stay reserved after retirement.
const (
	accessRoot   = "access/"
	schemaKey    = accessRoot + "version"
	schema       = "1"
	agentPrefix  = accessRoot + "agent/"
	tokenPrefix  = accessRoot + "token/"
	grantPrefix  = accessRoot + "grant/"
	memberPrefix = accessRoot + "member/"
	auditPrefix  = accessRoot + "audit/"
	retired      = "!"
)

var unauthorized = refusal{http.StatusUnauthorized, "unauthorized"}
var registryUnavailable = errors.New("access registry unavailable or not initialized")

func registryReady(tx Tx) error {
	version, err := tx.Get(schemaKey)
	if err != nil {
		return err
	}
	if string(version) != schema {
		return registryUnavailable
	}
	return nil
}

// Only the server constructs a principal. Use the same hash as the old agents.json.
type principal struct {
	ID     string
	digest [sha256.Size]byte
}

func (s Service) authenticate(r *http.Request) (principal, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" || len(r.Header.Values("Authorization")) != 1 {
		return principal{}, unauthorized
	}
	p := principal{digest: sha256.Sum256([]byte(token))}
	err := s.DB.Update(func(tx Tx) error {
		if err := registryReady(tx); err != nil {
			return err
		}
		id, err := tx.Get(tokenPrefix + string(p.digest[:]))
		if err != nil {
			return err
		}
		if !name.Match(id) {
			return unauthorized
		}
		p.ID = string(id)
		return nil
	})
	return p, err
}

// Check the token again after admission and queuing. A rotation or deactivation
// changes this key, so a concurrent write conflicts even if its grant survived.
func (p principal) verify(tx Tx) error {
	id, err := tx.Get(tokenPrefix + string(p.digest[:]))
	if err != nil {
		return err
	}
	if !name.Match(id) || string(id) != p.ID {
		return unauthorized
	}
	return nil
}

func grantRoot(id string) string { return grantPrefix + id + "/" }

// A leased grant and its inverse membership carry the same exclusive
// deadline. Never persist a plain read for a lease: an older server must
// not interpret a temporary right as a permanent one.
func leaseActive(value string, now int64) (bool, error) {
	raw, ok := strings.CutPrefix(value, "read@")
	until, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || until <= 0 || raw != strconv.FormatInt(until, 10) {
		return false, registryUnavailable
	}
	return now < until, nil
}

// One agent, one transaction attempt. Only plain reads need the management
// lookup. Reuse its result across grant pages, never across retries.
type grantReader struct {
	tx               Tx
	id               string
	checked, managed bool
}

// Before leases, the pilot stored automatic reads as plain roles. Such
// entries have no proof of freshness. Only an explicit manual decision on
// a managed identity survives without a deadline.
func (g *grantReader) permanent(space string) (bool, error) {
	if !g.checked {
		managed, err := g.tx.Get(managedPrefix + g.id)
		if err != nil {
			return false, err
		}
		g.checked, g.managed = true, managed != nil
	}
	if !g.managed {
		return true, nil
	}
	override, err := g.tx.Get(manualPrefix + g.id + "/" + space)
	if err != nil {
		return false, err
	}
	return string(override) == "read" || string(override) == "write", nil
}

func (g *grantReader) role(space, stored string, now int64) (string, error) {
	if stored == "write" {
		return stored, nil
	}
	var active bool
	var err error
	if stored == "read" {
		active, err = g.permanent(space)
	} else {
		active, err = leaseActive(stored, now)
	}
	if err != nil || !active {
		return "", err
	}
	return "read", nil
}

func grants(tx Tx, id string) (Actor, error) {
	now := time.Now().Unix()
	reader := grantReader{tx: tx, id: id}
	a := Actor{id, make(map[string]string)}
	prefix := grantRoot(id)
	begin, end := subtree(prefix, "")
	for {
		rows, err := tx.Range(begin, end, 256)
		if err != nil {
			return Actor{}, err
		}
		for _, row := range rows {
			space := strings.TrimPrefix(row.Key, prefix)
			if !name.MatchString(space) {
				return Actor{}, registryUnavailable
			}
			role, err := reader.role(space, string(row.Value), now)
			if err != nil {
				return Actor{}, err
			}
			if role != "" {
				a.Spaces[space] = role
			}
		}
		if len(rows) < 256 {
			return a, nil
		}
		begin = rows[len(rows)-1].Key + "\x00"
	}
}

// Only discovery and denied-space guidance need the agent's complete list.
func (s Service) actor(p principal) (Actor, error) {
	var a Actor
	err := s.DB.Update(func(tx Tx) error {
		if err := p.verify(tx); err != nil {
			return err
		}
		var err error
		a, err = grants(tx, p.ID)
		return err
	})
	return a, err
}

func authorize(tx Tx, p principal, space string) (Actor, error) {
	if err := p.verify(tx); err != nil {
		return Actor{}, err
	}
	if name.MatchString(space) {
		role, err := tx.Get(grantRoot(p.ID) + space)
		if err != nil {
			return Actor{}, err
		}
		if role != nil {
			// Recheck the deadline on every retry, even when no registry
			// key has changed since the previous transaction attempt.
			reader := grantReader{tx: tx, id: p.ID}
			current, err := reader.role(space, string(role), time.Now().Unix())
			if err != nil {
				return Actor{}, err
			}
			if current != "" {
				return Actor{p.ID, map[string]string{space: current}}, nil
			}
		}
	}
	a, err := grants(tx, p.ID)
	if err != nil {
		return Actor{}, err
	}
	return Actor{}, forbidden(a)
}
