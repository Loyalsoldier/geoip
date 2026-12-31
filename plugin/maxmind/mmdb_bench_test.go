package maxmind

import (
	"fmt"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

// Each fixture alternates countries and includes both address families. The
// writer deduplicates equal records; varying the ASN gives a no-reuse control.
func benchmarkMMDB(b *testing.B, typ string, networks int, distinct bool) []byte {
	b.Helper()
	records := make([]mmdbRecord, networks)
	for i := range records {
		code := []string{"US", "DE"}[i%2]
		name := []string{"United States", "Germany"}[i%2]
		cidr := fmt.Sprintf("10.%d.%d.0/24", i>>8, i&255)
		if i%4 >= 2 {
			cidr = fmt.Sprintf("2001:db8:%x::/48", i)
		}
		var data mmdbtype.Map
		if typ == TypeIPInfoCountryMMDBIn {
			asn := i % 2
			if distinct {
				asn = i
			}
			data = mmdbtype.Map{
				"asn":          mmdbtype.String(fmt.Sprintf("AS%d", 10000+asn)),
				"country":      mmdbtype.String(name),
				"country_code": mmdbtype.String(code),
			}
		} else {
			data = mmdbtype.Map{
				"country": mmdbtype.Map{
					"iso_code": mmdbtype.String(code),
					"names":    mmdbNames(map[string]string{"en": name, "de": name, "fr": name}),
				},
			}
		}
		records[i] = mmdbRecord{cidr, data}
	}
	return buildMMDB(b, typ, records...)
}

func BenchmarkMMDB(b *testing.B) {
	for _, tc := range []struct {
		name, typ string
		networks  int
		distinct  bool
	}{
		{"GeoLite2-small", TypeGeoLite2CountryMMDBIn, 8, false},
		{"GeoLite2-shared", TypeGeoLite2CountryMMDBIn, 4096, false},
		{"DBIP-shared", TypeDBIPCountryMMDBIn, 4096, false},
		{"IPInfo-shared", TypeIPInfoCountryMMDBIn, 4096, false},
		{"IPInfo-distinct", TypeIPInfoCountryMMDBIn, 4096, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			data := benchmarkMMDB(b, tc.typ, tc.networks, tc.distinct)
			path := writeTempFile(b, "country.mmdb", data)
			b.Run("Input", func(b *testing.B) {
				g := geolite2_country_mmdb_in{Type: tc.typ, URI: path, Action: lib.ActionAdd}
				b.ReportAllocs()
				for b.Loop() {
					c, err := g.Input(lib.NewContainer())
					if err != nil {
						b.Fatal(err)
					}
					if c.Len() != 2 {
						b.Fatalf("got %d entries, want 2", c.Len())
					}
				}
			})
			b.Run("ExtraInfo", func(b *testing.B) {
				g := geolite2_country_mmdb_out{Type: tc.typ, SourceMMDBURI: path}
				b.ReportAllocs()
				for b.Loop() {
					info, err := g.GetExtraInfo()
					if err != nil {
						b.Fatal(err)
					}
					if len(info) != 2 {
						b.Fatalf("got %d countries, want 2", len(info))
					}
				}
			})
		})
	}
}
