//go:build unix

package mnemosyne

import (
	"errors"
	"testing"
	"time"

	"github.com/apple/foundationdb/bindings/go/src/fdb"
)

type statusFuture struct {
	fdb.FutureByteSlice
	data          []byte
	err           error
	gets, cancels int
}

func (f *statusFuture) Get() ([]byte, error) {
	f.gets++
	return f.data, f.err
}

func (f *statusFuture) Cancel() { f.cancels++ }

func TestStatusReadOrder(t *testing.T) {
	failure := errors.New("fixture read failure")
	for _, tc := range []struct {
		name string
		stop int
		want error
	}{
		{"schema", 1, registryUnavailable},
		{"epoch", 2, failure},
		{"other-epoch", 2, registryUnavailable},
		{"reservation", 3, registryUnavailable},
		{"withdrawn", 4, admissionDenied},
		{"live", 4, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := setupPair(t)
			data := x.b.DB.(*memory).data
			r := &statusReads{Tx: data}
			var values [4]statusFuture
			for i, k := range [...]string{schemaKey, epochKey, epochPrefix + x.g.Sponsor, decisionPrefix + x.g.ID} {
				r.pending[i].key = k
				r.pending[i].value = &values[i]
				values[i].data = data[k]
				if i >= tc.stop {
					values[i].err = failure // must not mask an earlier refusal
				}
			}
			switch tc.name {
			case "schema":
				values[0].data = nil
			case "epoch":
				values[1].err = failure
			case "other-epoch":
				values[1].data = []byte(x.g.Origin)
			case "reservation":
				values[2].data = nil
			case "withdrawn":
				values[3].data = []byte(retired)
			}
			err := sponsored(r, x.g.Sponsor, x.g, time.Now())
			r.cancelPending()
			if err != tc.want {
				t.Fatal("wrong outcome for staged status reads")
			}
			for i, v := range values {
				if v.gets+v.cancels != 1 || (v.gets == 1) != (i < tc.stop) {
					t.Fatalf("read %d resolved %d times, canceled %d times", i, v.gets, v.cancels)
				}
			}
		})
	}
}
