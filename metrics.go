package mnemosyne

import (
	"bytes"
	"fmt"
	"maps"
	"net/http"
	"slices"
)

// The size of every space the policy opens, in the Prometheus text format: a space no
// agent can write to does not grow. Read without a credential, so the ingress must not route it.
func (s Service) serveMetrics(w http.ResponseWriter, _ *http.Request) {
	spaces := map[string]bool{}
	for _, a := range s.Agents {
		for space := range a.Spaces {
			spaces[space] = true
		}
	}
	var out bytes.Buffer
	err := s.DB.Update(func(tx Tx) error {
		out.Reset()
		fmt.Fprintf(&out, "# HELP mnemosyne_space_limit_bytes Size above which a space refuses writes.\n# TYPE mnemosyne_space_limit_bytes gauge\nmnemosyne_space_limit_bytes %d\n", int64(spaceLimit))
		fmt.Fprint(&out, "# HELP mnemosyne_space_bytes Estimated size of a space, history included.\n# TYPE mnemosyne_space_bytes gauge\n")
		for _, space := range slices.Sorted(maps.Keys(spaces)) {
			size, err := tx.Size(spaceRoot(space))
			if err != nil {
				return err
			}
			fmt.Fprintf(&out, "mnemosyne_space_bytes{space=%q} %d\n", space, size)
		}
		return nil
	})
	// A failed scrape shows as such; a partial page would read as an empty space.
	if err != nil {
		http.Error(w, "storage unavailable", 503)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Write(out.Bytes())
}
