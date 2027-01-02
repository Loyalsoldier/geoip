package maxmind

import (
	"bytes"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"go4.org/netipx"
)

// TestMarshalDataMatchesDefaultWriter compares the database with one which is
// written with the default key generator and one Insert call per prefix.
func TestMarshalDataMatchesDefaultWriter(t *testing.T) {
	const lists, n = 20, 100
	container := benchdata.Container(t, lists, n)

	write := func(keyGenerator mmdbwriter.KeyGenerator, insert func(*mmdbwriter.Tree, string) error) []byte {
		t.Helper()
		writer, err := mmdbwriter.New(mmdbwriter.Options{
			BuildEpoch:              1,
			DatabaseType:            "Test",
			Description:             map[string]string{"en": "Test"},
			RecordSize:              24,
			IncludeReservedNetworks: true,
			KeyGenerator:            keyGenerator,
		})
		if err != nil {
			t.Fatal(err)
		}
		// The second pass overwrites existing records.
		for i := range 2 * lists {
			if err := insert(writer, benchdata.Name(i%lists)); err != nil {
				t.Fatal(err)
			}
		}
		var buf bytes.Buffer
		if _, err := writer.WriteTo(&buf); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}

	want := write(nil, func(writer *mmdbwriter.Tree, name string) error {
		entry, _ := container.GetEntry(name)
		prefixes, err := entry.MarshalPrefix()
		if err != nil {
			return err
		}
		for _, prefix := range prefixes {
			record := mmdbtype.Map{"country": mmdbtype.Map{"iso_code": mmdbtype.String(name)}}
			if err := writer.Insert(netipx.PrefixIPNet(prefix), record); err != nil {
				return err
			}
		}
		return nil
	})
	got := write(new(recordKeyGenerator), func(writer *mmdbwriter.Tree, name string) error {
		entry, _ := container.GetEntry(name)
		return (&geolite2_country_mmdb_out{Type: TypeGeoLite2CountryMMDBOut}).marshalData(writer, entry, nil)
	})
	if !bytes.Equal(got, want) {
		t.Fatal("databases differ")
	}
}

func TestRecordKeyGenerator(t *testing.T) {
	a := mmdbtype.Map{"a": mmdbtype.String("1"), "b": mmdbtype.Uint32(2)}
	sameAsA := a.Copy()
	b := mmdbtype.Map{"a": mmdbtype.String("2")}

	g := new(recordKeyGenerator)
	key := func(v mmdbtype.DataType) string {
		t.Helper()
		k, err := g.Key(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(k)
	}

	keyA := key(a)
	for _, v := range []mmdbtype.DataType{a, sameAsA, a} {
		if key(v) != keyA {
			t.Fatal("equal records have different keys")
		}
	}
	for _, v := range []mmdbtype.DataType{b, mmdbtype.Map(nil), mmdbtype.Map{}, mmdbtype.String("1")} {
		if key(v) == keyA {
			t.Fatalf("%v has the key of another record", v)
		}
	}
	if key(a) != keyA {
		t.Fatal("key has changed")
	}
}
