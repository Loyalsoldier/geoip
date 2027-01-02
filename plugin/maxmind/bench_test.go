package maxmind

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"go4.org/netipx"
)

const (
	benchLists    = 250
	benchPrefixes = 400
)

// benchRecord returns a record as large as those of the real databases.
func benchRecord(iType, code string, i int) mmdbtype.Map {
	if iType == TypeIPInfoCountryMMDBIn {
		return mmdbtype.Map{
			// A country is made up of many ASNs, each of which has its own record.
			"asn":            mmdbtype.String(fmt.Sprintf("AS%d", i%20)),
			"as_name":        mmdbtype.String(fmt.Sprintf("Autonomous System %d", i%20)),
			"as_domain":      mmdbtype.String("example.com"),
			"continent":      mmdbtype.String("Continent"),
			"continent_code": mmdbtype.String("AS"),
			"country":        mmdbtype.String("Country " + code),
			"country_code":   mmdbtype.String(code),
		}
	}
	names := func(kind string) mmdbtype.Map {
		m := mmdbtype.Map{}
		for _, lang := range []string{"de", "en", "es", "fr", "ja", "pt-BR", "ru", "zh-CN"} {
			m[mmdbtype.String(lang)] = mmdbtype.String(kind + " " + code + " in " + lang)
		}
		return m
	}
	country := mmdbtype.Map{"iso_code": mmdbtype.String(code), "geoname_id": mmdbtype.Uint32(1000000), "names": names("Country")}
	return mmdbtype.Map{
		"continent":          mmdbtype.Map{"code": mmdbtype.String("AS"), "geoname_id": mmdbtype.Uint32(6255147), "names": names("Continent")},
		"country":            country,
		"registered_country": country,
	}
}

func benchMMDB(tb testing.TB, iType string) []byte {
	tb.Helper()
	writer, err := mmdbwriter.New(mmdbwriter.Options{DatabaseType: "Bench", Description: map[string]string{"en": "Bench"}, RecordSize: 28, IncludeReservedNetworks: true})
	if err != nil {
		tb.Fatal(err)
	}
	for list := range benchLists {
		for i, prefix := range benchdata.Prefixes(list, benchLists, benchPrefixes) {
			if err := writer.Insert(netipx.PrefixIPNet(prefix), benchRecord(iType, benchdata.Name(list), i)); err != nil {
				tb.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if _, err := writer.WriteTo(&buf); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

func BenchmarkMMDBIn(b *testing.B) {
	for _, iType := range []string{TypeGeoLite2CountryMMDBIn, TypeIPInfoCountryMMDBIn} {
		content := benchMMDB(b, iType)
		b.Run(iType, func(b *testing.B) {
			g := &geolite2_country_mmdb_in{Type: iType}
			b.ReportAllocs()
			for b.Loop() {
				if err := g.generateEntries(content, make(map[string]lib.Entry)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkMMDBOut(b *testing.B) {
	container := benchdata.Container(b, benchLists, benchPrefixes)
	for _, tt := range []struct{ out, in string }{
		{TypeGeoLite2CountryMMDBOut, TypeGeoLite2CountryMMDBIn},
		{TypeDBIPCountryMMDBOut, TypeDBIPCountryMMDBIn},
		{TypeIPInfoCountryMMDBOut, TypeIPInfoCountryMMDBIn},
	} {
		source := filepath.Join(b.TempDir(), "source.mmdb")
		if err := os.WriteFile(source, benchMMDB(b, tt.in), 0644); err != nil {
			b.Fatal(err)
		}

		b.Run("GetExtraInfo/"+tt.out, func(b *testing.B) {
			g := &geolite2_country_mmdb_out{Type: tt.out, SourceMMDBURI: source}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := g.GetExtraInfo(); err != nil {
					b.Fatal(err)
				}
			}
		})
		for _, uri := range []string{"", source} {
			name := "Output/" + tt.out
			if uri != "" {
				name += "WithSource"
			}
			b.Run(name, func(b *testing.B) {
				g := &geolite2_country_mmdb_out{Type: tt.out, OutputName: "out.mmdb", OutputDir: b.TempDir(), SourceMMDBURI: uri}
				b.ReportAllocs()
				for b.Loop() {
					if err := g.Output(container); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkCSVIn(b *testing.B) {
	var country, asn bytes.Buffer
	ccMap := make(map[string]string)
	country.WriteString("network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast\n")
	asn.WriteString("network,autonomous_system_number,autonomous_system_organization\n")
	for list := range benchLists {
		id := fmt.Sprint(1000000 + list)
		ccMap[id] = benchdata.Name(list)
		for _, prefix := range benchdata.Prefixes(list, benchLists, benchPrefixes) {
			fmt.Fprintf(&country, "%s,%s,%s,,0,0,\n", prefix, id, id)
			fmt.Fprintf(&asn, "%s,%d,\"Autonomous System %d\"\n", prefix, list+1, list)
		}
	}
	dir := b.TempDir()
	countryFile, asnFile := filepath.Join(dir, "country.csv"), filepath.Join(dir, "asn.csv")
	if err := os.WriteFile(countryFile, country.Bytes(), 0644); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(asnFile, asn.Bytes(), 0644); err != nil {
		b.Fatal(err)
	}

	b.Run("Country", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := (&geolite2_country_csv_in{}).process(countryFile, ccMap, make(map[string]lib.Entry)); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ASN", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := (&geolite2_asn_csv_in{}).process(asnFile, make(map[string]lib.Entry)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
