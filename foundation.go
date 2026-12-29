package mnemosyne

import "encoding/binary"
import "github.com/apple/foundationdb/bindings/go/src/fdb"

type foundation struct{ db fdb.Database }
type transaction struct{ tr fdb.Transaction }

func Open(path string) (Store, error) {
	if err := fdb.APIVersion(730); err != nil {
		return nil, err
	}
	db, err := fdb.OpenDatabase(path)
	if err != nil {
		return nil, err
	}
	if err = db.Options().SetTransactionTimeout(10000); err != nil {
		return nil, err
	}
	return foundation{db}, nil
}
func (f foundation) Update(fn func(Tx) error) error {
	_, err := f.db.Transact(func(tr fdb.Transaction) (any, error) { return nil, fn(transaction{tr}) })
	return err
}
func (t transaction) Get(k string) ([]byte, error) { return t.tr.Get(fdb.Key(k)).Get() }
func (t transaction) Put(k string, v []byte)       { t.tr.Set(fdb.Key(k), v) }
func (t transaction) Scan(prefix, after string, limit int) ([]Row, error) {
	// The cursor is exclusive. A versionstamp may start with 0xff.
	span := fdb.KeyRange{Begin: fdb.Key(prefix + after + "\x00"), End: fdb.Key(prefix[:len(prefix)-1] + "0")}
	pairs, err := t.tr.GetRange(span, fdb.RangeOptions{Limit: limit}).GetSliceWithError()
	if err != nil {
		return nil, err
	}
	rows := make([]Row, len(pairs))
	for i, kv := range pairs {
		rows[i] = Row{string(kv.Key), kv.Value}
	}
	return rows, nil
}

// An estimate from the storage servers' samples: no read conflict, accurate above a few megabytes.
func (t transaction) Size(prefix string) (int64, error) {
	return t.tr.GetEstimatedRangeSizeBytes(fdb.KeyRange{Begin: fdb.Key(prefix), End: fdb.Key(prefix[:len(prefix)-1] + "0")}).Get()
}

// One event per prefix per transaction. The database supplies commit order.
func (t transaction) Append(prefix string, value []byte) {
	k := make([]byte, len(prefix)+10+4)
	copy(k, prefix)
	binary.LittleEndian.PutUint32(k[len(prefix)+10:], uint32(len(prefix)))
	t.tr.SetVersionstampedKey(fdb.Key(k), value)
}
