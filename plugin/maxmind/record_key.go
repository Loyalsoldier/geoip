package maxmind

import (
	"bytes"
	"crypto/sha256"
	"reflect"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

var _ mmdbwriter.KeyGenerator = (*recordKeyGenerator)(nil)

// recordKeyGenerator generates the same keys as the default key generator of
// mmdbwriter, which is the SHA-256 hash of the serialized record. As all
// prefixes of an entry are inserted with the same record, the key of the last
// record is kept instead of being computed again for every single prefix.
//
// Records must not be modified after they are inserted.
type recordKeyGenerator struct {
	buf  bytes.Buffer
	last mmdbtype.Map // keeps the record alive, so its address is not reused
	key  [sha256.Size]byte
}

func (g *recordKeyGenerator) Key(v mmdbtype.DataType) ([]byte, error) {
	record, isMap := v.(mmdbtype.Map)
	if isMap && record != nil && reflect.ValueOf(record).Pointer() == reflect.ValueOf(g.last).Pointer() {
		return g.key[:], nil
	}

	g.last = nil
	g.buf.Reset()
	if _, err := v.WriteTo(recordKeyWriter{&g.buf}); err != nil {
		return nil, err
	}
	g.key = sha256.Sum256(g.buf.Bytes())
	if isMap {
		g.last = record
	}

	return g.key[:], nil
}

// recordKeyWriter serializes records without using any pointers.
type recordKeyWriter struct {
	*bytes.Buffer
}

func (w recordKeyWriter) WriteOrWritePointer(t mmdbtype.DataType) (int64, error) {
	return t.WriteTo(w)
}
