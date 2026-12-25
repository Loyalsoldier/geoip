package maxmind

import (
	"fmt"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

// The writer deduplicates equal records, as in country databases where many
// networks point at the same localized metadata. Distinct ASNs model a database
// with no record reuse, even though the same country codes recur.
func benchmarkMMDB(b *testing.B, dbType string, networks int, uniqueASN bool) string {
	b.Helper()
	records := make([]mmdbRecord, networks)
	for i := range records {
		id := i % 64
		code := fmt.Sprintf("%c%c", 'A'+id/26, 'A'+id%26)
		var data mmdbtype.Map
		if dbType == "IPInfo-Lite" {
			data = mmdbIPInfo(code)
			data["country"] = mmdbtype.String("Country " + code)
			data["continent_code"] = mmdbtype.String("EU")
			if uniqueASN {
				data["asn"] = mmdbtype.String(fmt.Sprintf("AS%d", i))
			}
		} else {
			country := mmdbtype.Map{
				"iso_code":   mmdbtype.String(code),
				"geoname_id": mmdbtype.Uint32(id),
				"names": mmdbNames(map[string]string{
					"de": "Land " + code, "en": "Country " + code, "es": "País " + code, "fr": "Pays " + code,
					"ja": "国 " + code, "pt-BR": "País " + code, "ru": "Страна " + code, "zh-CN": "国家 " + code,
				}),
			}
			data = mmdbtype.Map{
				"continent":          mmdbtype.Map{"code": mmdbtype.String("EU"), "names": mmdbNames(map[string]string{"en": "Europe"})},
				"country":            country,
				"registered_country": country,
			}
		}
		cidr := fmt.Sprintf("10.%d.%d.0/24", i>>8, i%256)
		if i >= networks/2 {
			cidr = fmt.Sprintf("2001:db8:%x::/48", i)
		}
		records[i] = mmdbRecord{cidr, data}
	}
	return writeTempFile(b, "source.mmdb", buildMMDB(b, dbType, records...))
}

func BenchmarkMMDB(b *testing.B) {
	for _, tc := range []struct {
		name      string
		dbType    string
		format    string
		networks  int
		uniqueASN bool
	}{
		{"MaxMind", "GeoLite2-Country", TypeGeoLite2CountryMMDBIn, 16384, false},
		{"DBIP", "DBIP-Country-Lite", TypeDBIPCountryMMDBIn, 16384, false},
		{"IPInfo", "IPInfo-Lite", TypeIPInfoCountryMMDBIn, 16384, false},
		{"IPInfoUnique", "IPInfo-Lite", TypeIPInfoCountryMMDBIn, 2048, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			path := benchmarkMMDB(b, tc.dbType, tc.networks, tc.uniqueASN)
			// Include file reading, verification and traversal on every iteration.
			for _, filter := range []bool{false, true} {
				in := geolite2_country_mmdb_in{Type: tc.format, Action: lib.ActionAdd, URI: path}
				name, want := "Input", 64
				if filter {
					in.Want = map[string]bool{"AA": true}
					name, want = "InputFiltered", 1
				}
				b.Run(name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						c, err := in.Input(lib.NewContainer())
						if err != nil {
							b.Fatal(err)
						}
						if c.Len() != want {
							b.Fatalf("got %d entries, want %d", c.Len(), want)
						}
					}
				})
			}
			b.Run("GetExtraInfo", func(b *testing.B) {
				out := geolite2_country_mmdb_out{Type: tc.format, SourceMMDBURI: path}
				b.ReportAllocs()
				for b.Loop() {
					info, err := out.GetExtraInfo()
					if err != nil {
						b.Fatal(err)
					}
					if len(info) != 64 {
						b.Fatalf("got %d countries, want 64", len(info))
					}
				}
			})
		})
	}
}
