package mnemosyne

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// An expired membership is not evidence that the whole space has closed.
func activeMemberSpace(tx Tx, row Row, now int64) (string, error) {
	space, id, ok := strings.Cut(strings.TrimPrefix(row.Key, memberPrefix), "/")
	if !ok || !name.MatchString(space) || !name.MatchString(id) {
		return "", registryUnavailable
	}
	var active bool
	var err error
	if string(row.Value) == "1" {
		reader := grantReader{tx: tx, id: id}
		active, err = reader.permanent(space)
		if err == nil && !active {
			// A legacy automatic read and a manual write have the same
			// inverse entry. Only the write survives without a marker.
			role, readErr := tx.Get(grantRoot(id) + space)
			active, err = string(role) == "write", readErr
		}
	} else {
		active, err = leaseActive(string(row.Value), now)
	}
	if err != nil || !active {
		return "", err
	}
	return space, nil
}

// The size of every space the policy opens, in the Prometheus text format: a space no
// agent can write to does not grow. Read without a credential, so the ingress must not route it.
func (s Service) serveMetrics(w http.ResponseWriter, _ *http.Request) {
	var out bytes.Buffer
	err := s.DB.Update(func(tx Tx) error {
		if err := registryReady(tx); err != nil {
			return err
		}
		out.Reset()
		fmt.Fprintf(&out, "# HELP mnemosyne_space_limit_bytes Size above which a space refuses writes.\n# TYPE mnemosyne_space_limit_bytes gauge\nmnemosyne_space_limit_bytes %d\n", int64(spaceLimit))
		fmt.Fprint(&out, "# HELP mnemosyne_space_bytes Estimated size of a space, history included.\n# TYPE mnemosyne_space_bytes gauge\n")
		const batch = 256
		now := time.Now().Unix()
		begin, end := subtree(memberPrefix, "")
		for {
			rows, err := tx.Range(begin, end, batch)
			if err != nil {
				return err
			}
			for _, row := range rows {
				if row.Key < begin { // Already measured this space in the batch.
					continue
				}
				space, err := activeMemberSpace(tx, row, now)
				if err != nil {
					return err
				}
				if space == "" {
					continue
				}
				_, begin = subtree(memberPrefix+space+"/", "")
				size, err := tx.Size(spaceRoot(space))
				if err != nil {
					return err
				}
				fmt.Fprintf(&out, "mnemosyne_space_bytes{space=%q} %d\n", space, size)
			}
			if len(rows) < batch {
				return nil
			}
			// Keep the prefix jump when a large space spans batches. If the
			// last member expired, resume immediately after that member.
			if last := rows[len(rows)-1].Key; last >= begin {
				begin = last + "\x00"
			}
		}
	})
	// A failed scrape shows as such; a partial page would read as an empty space.
	if err != nil {
		http.Error(w, "storage unavailable", 503)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Write(out.Bytes())
}
