package mnemosyne

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
)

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
		// Jump over all other memberships in this space.
		begin, end := subtree(memberPrefix, "")
		for {
			rows, err := tx.Range(begin, end, 1)
			if err != nil || len(rows) == 0 {
				return err
			}
			space, _, ok := strings.Cut(strings.TrimPrefix(rows[0].Key, memberPrefix), "/")
			if !ok || !name.MatchString(space) {
				return registryUnavailable
			}
			_, begin = subtree(memberPrefix+space+"/", "")
			size, err := tx.Size(spaceRoot(space))
			if err != nil {
				return err
			}
			fmt.Fprintf(&out, "mnemosyne_space_bytes{space=%q} %d\n", space, size)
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
