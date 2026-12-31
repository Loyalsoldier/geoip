package maxmind

import (
	"bytes"
	"crypto/sha256"
	"reflect"
	"unsafe"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

var _ mmdbwriter.KeyGenerator = (*recordKeyGenerator)(nil)

// recordKeyGenerator generates the keys that mmdbwriter uses to deduplicate
// the records inserted into a tree.
//
// It produces exactly the same key as the default key generator of mmdbwriter,
// which is the SHA-256 hash of the serialized record, so the generated MMDB
// file stays byte-for-byte the same.
//
// The difference is that the default key generator serializes and hashes the
// record again for every single network inserted into the tree, while all the
// networks of a list share one and the same record. This key generator remembers
// the key of the record that was hashed last, so that a record is serialized and
// hashed only once, no matter how many networks it is inserted for.
//
// The records passed to the tree must not be modified after being inserted,
// which is also required by mmdbwriter itself.
type recordKeyGenerator struct {
	buf bytes.Buffer

	// lastRecord keeps the record of lastKey alive, so that the address of
	// the record cannot be reused by another record while it is remembered.
	lastRecord mmdbtype.Map
	lastID     unsafe.Pointer
	lastKey    [sha256.Size]byte
}

func newRecordKeyGenerator() *recordKeyGenerator {
	return &recordKeyGenerator{}
}

// Key implements mmdbwriter.KeyGenerator.
func (g *recordKeyGenerator) Key(v mmdbtype.DataType) ([]byte, error) {
	record, ok := v.(mmdbtype.Map)
	if !ok || record == nil {
		key, err := g.hash(v)
		if err != nil {
			return nil, err
		}
		return key[:], nil
	}

	id := reflect.ValueOf(record).UnsafePointer()
	if id != g.lastID {
		key, err := g.hash(record)
		if err != nil {
			return nil, err
		}
		g.lastRecord, g.lastID, g.lastKey = record, id, key
	}

	return g.lastKey[:], nil
}

func (g *recordKeyGenerator) hash(v mmdbtype.DataType) ([sha256.Size]byte, error) {
	g.buf.Reset()
	if _, err := v.WriteTo(g); err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(g.buf.Bytes()), nil
}

// Write, WriteByte, WriteString and WriteOrWritePointer make recordKeyGenerator
// the writer that mmdbtype.DataType serializes itself to.

func (g *recordKeyGenerator) Write(p []byte) (int, error) {
	return g.buf.Write(p)
}

func (g *recordKeyGenerator) WriteByte(c byte) error {
	return g.buf.WriteByte(c)
}

func (g *recordKeyGenerator) WriteString(s string) (int, error) {
	return g.buf.WriteString(s)
}

// WriteOrWritePointer never writes a pointer, so that the key only depends
// on the content of the record.
func (g *recordKeyGenerator) WriteOrWritePointer(v mmdbtype.DataType) (int64, error) {
	return v.WriteTo(g)
}
