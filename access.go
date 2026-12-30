package mnemosyne

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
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

func grants(tx Tx, id string) (Actor, error) {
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
			role := string(row.Value)
			if !name.MatchString(space) || (role != "read" && role != "write") {
				return Actor{}, registryUnavailable
			}
			a.Spaces[space] = role
			begin = row.Key + "\x00"
		}
		if len(rows) < 256 {
			return a, nil
		}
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
			return Actor{p.ID, map[string]string{space: string(role)}}, nil
		}
	}
	a, err := grants(tx, p.ID)
	if err != nil {
		return Actor{}, err
	}
	return Actor{}, forbidden(a)
}
