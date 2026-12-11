package maxmind

import (
	"bytes"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

/*
The benchmarks in this file measure the hot paths of the converters of this package
with data sets that are shaped like the real databases:
many networks which share a small number of distinct records (countries or ASNs).
*/

const (
	benchListCount       = 200 // number of countries or ASNs
	benchPrefixesPerList = 500 // number of networks of every country or ASN, half IPv4 and half IPv6
)

// benchListName returns the name of the i-th list.
func benchListName(i int) string {
	return fmt.Sprintf("C%03d", i)
}

// benchPrefix returns the i-th network. The networks are never adjacent to each other,
// so that they cannot be merged into larger ones.
func benchPrefix(i int) netip.Prefix {
	n := uint32(i / 2)
	if i%2 == 0 {
		v := uint32(1)<<24 + n<<9
		return netip.PrefixFrom(netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}), 24)
	}
	n <<= 1
	return netip.PrefixFrom(netip.AddrFrom16([16]byte{0x24, 0x00, byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}), 48)
}

// benchListPrefixes returns the networks of the i-th list.
func benchListPrefixes(i, prefixesPerList int) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, prefixesPerList)
	for j := range prefixesPerList {
		prefixes = append(prefixes, benchPrefix(i*prefixesPerList+j))
	}
	return prefixes
}

func benchContainer(tb testing.TB, listCount, prefixesPerList int) lib.Container {
	tb.Helper()
	container := lib.NewContainer()
	for i := range listCount {
		entry := lib.NewEntry(benchListName(i))
		for _, prefix := range benchListPrefixes(i, prefixesPerList) {
			if err := entry.AddPrefix(prefix); err != nil {
				tb.Fatal(err)
			}
		}
		if err := container.Add(entry); err != nil {
			tb.Fatal(err)
		}
	}
	return container
}

func benchWriteFile(tb testing.TB, name string, content []byte) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), name)
	if err := os.WriteFile(path, content, 0644); err != nil {
		tb.Fatal(err)
	}
	return path
}

func benchNames(name string) mmdbtype.Map {
	names := mmdbtype.Map{}
	for _, lang := range []string{"de", "en", "es", "fa", "fr", "ja", "ko", "pt-BR", "ru", "zh-CN"} {
		names[mmdbtype.String(lang)] = mmdbtype.String(name + " in " + lang)
	}
	return names
}

// benchMMDBRecord returns the record of the i-th country, shaped like the records of the real database.
func benchMMDBRecord(dbType string, i int) mmdbtype.DataType {
	name := benchListName(i)
	if dbType == TypeIPInfoCountryMMDBIn {
		return mmdbtype.Map{
			"asn":            mmdbtype.String("AS" + name),
			"as_name":        mmdbtype.String("Name of " + name),
			"as_domain":      mmdbtype.String(name + ".example.com"),
			"continent":      mmdbtype.String("Continent"),
			"continent_code": mmdbtype.String("CT"),
			"country":        mmdbtype.String("Country " + name),
			"country_code":   mmdbtype.String(name),
		}
	}
	country := mmdbtype.Map{
		"names":                benchNames("Country " + name),
		"iso_code":             mmdbtype.String(name),
		"geoname_id":           mmdbtype.Uint32(1000 + i),
		"is_in_european_union": mmdbtype.Bool(i%2 == 0),
	}
	return mmdbtype.Map{
		"continent": mmdbtype.Map{
			"names":      benchNames("Continent"),
			"code":       mmdbtype.String("CT"),
			"geoname_id": mmdbtype.Uint32(1),
		},
		"country":            country,
		"registered_country": country,
	}
}

// benchMMDBFile generates a source MMDB file and returns its path.
func benchMMDBFile(tb testing.TB, dbType string, listCount, prefixesPerList int) string {
	tb.Helper()
	writer, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            dbType,
		Description:             map[string]string{"en": "Benchmark fixture"},
		RecordSize:              24,
		IncludeReservedNetworks: true,
	})
	if err != nil {
		tb.Fatal(err)
	}
	for i := range listCount {
		record := benchMMDBRecord(dbType, i)
		for _, prefix := range benchListPrefixes(i, prefixesPerList) {
			network := &net.IPNet{IP: prefix.Addr().AsSlice(), Mask: net.CIDRMask(prefix.Bits(), prefix.Addr().BitLen())}
			if err := writer.Insert(network, record); err != nil {
				tb.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if _, err := writer.WriteTo(&buf); err != nil {
		tb.Fatal(err)
	}
	return benchWriteFile(tb, "source.mmdb", buf.Bytes())
}

var benchMMDBTypes = []struct {
	name   string
	inType string
	newIn  func(lib.Action, ...lib.InputOption) (lib.InputConverter, error)
	newOut func(lib.Action, ...lib.OutputOption) (lib.OutputConverter, error)
}{
	{"GeoLite2", TypeGeoLite2CountryMMDBIn, NewGeoLite2CountryMMDBIn, NewGeoLite2CountryMMDBOut},
	{"DBIP", TypeDBIPCountryMMDBIn, NewDBIPCountryMMDBIn, NewDBIPCountryMMDBOut},
	{"IPInfo", TypeIPInfoCountryMMDBIn, NewIPInfoCountryMMDBIn, NewIPInfoCountryMMDBOut},
}

func BenchmarkMMDBIn_Input(b *testing.B) {
	for _, tt := range benchMMDBTypes {
		b.Run(tt.name, func(b *testing.B) {
			in, err := tt.newIn(lib.ActionAdd, WithURI(benchMMDBFile(b, tt.inType, benchListCount, benchPrefixesPerList)))
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				container, err := in.Input(lib.NewContainer())
				if err != nil {
					b.Fatal(err)
				}
				if container.Len() != benchListCount {
					b.Fatalf("got %d entries, want %d", container.Len(), benchListCount)
				}
			}
		})
	}
}

func BenchmarkMMDBOut_GetExtraInfo(b *testing.B) {
	for _, tt := range benchMMDBTypes {
		b.Run(tt.name, func(b *testing.B) {
			out, err := tt.newOut(lib.ActionOutput, WithSourceMMDBURI(benchMMDBFile(b, tt.inType, benchListCount, benchPrefixesPerList)))
			if err != nil {
				b.Fatal(err)
			}
			g := out.(*geolite2_country_mmdb_out)
			b.ReportAllocs()
			for b.Loop() {
				info, err := g.GetExtraInfo()
				if err != nil {
					b.Fatal(err)
				}
				if len(info) != benchListCount {
					b.Fatalf("got %d records, want %d", len(info), benchListCount)
				}
			}
		})
	}
}

func BenchmarkMMDBOut_Output(b *testing.B) {
	container := benchContainer(b, benchListCount, benchPrefixesPerList)
	for _, tt := range benchMMDBTypes {
		for _, withSource := range []bool{false, true} {
			name := tt.name
			if withSource {
				name += "_with_source_mmdb"
			}
			b.Run(name, func(b *testing.B) {
				opts := []lib.OutputOption{WithOutputDir(b.TempDir())}
				if withSource {
					opts = append(opts, WithSourceMMDBURI(benchMMDBFile(b, tt.inType, benchListCount, benchPrefixesPerList)))
				}
				out, err := tt.newOut(lib.ActionOutput, opts...)
				if err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					if err := out.Output(container); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func benchCountryCSVFiles(tb testing.TB) (ccFile, ipv4File, ipv6File string) {
	tb.Helper()
	var cc, ipv4, ipv6 strings.Builder
	cc.WriteString("geoname_id,locale_code,continent_code,continent_name,country_iso_code,country_name,is_in_european_union\n")
	ipv4.WriteString("network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast\n")
	ipv6.WriteString("network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast\n")
	for i := range benchListCount {
		fmt.Fprintf(&cc, "%d,en,CT,Continent,%s,\"Country %s\",0\n", 1000+i, benchListName(i), benchListName(i))
		for _, prefix := range benchListPrefixes(i, benchPrefixesPerList) {
			w := &ipv4
			if prefix.Addr().Is6() {
				w = &ipv6
			}
			fmt.Fprintf(w, "%s,%d,%d,,0,0,\n", prefix, 1000+i, 1000+i)
		}
	}
	return benchWriteFile(tb, "cc.csv", []byte(cc.String())),
		benchWriteFile(tb, "ipv4.csv", []byte(ipv4.String())),
		benchWriteFile(tb, "ipv6.csv", []byte(ipv6.String()))
}

func BenchmarkCountryCSVIn_Input(b *testing.B) {
	ccFile, ipv4File, ipv6File := benchCountryCSVFiles(b)
	in, err := NewGeoLite2CountryCSVIn(lib.ActionAdd, WithCountryCodeFile(ccFile), WithIPv4File(ipv4File), WithIPv6File(ipv6File))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		container, err := in.Input(lib.NewContainer())
		if err != nil {
			b.Fatal(err)
		}
		if container.Len() != benchListCount {
			b.Fatalf("got %d entries, want %d", container.Len(), benchListCount)
		}
	}
}

func benchASNCSVFiles(tb testing.TB) (ipv4File, ipv6File string) {
	tb.Helper()
	var ipv4, ipv6 strings.Builder
	ipv4.WriteString("network,autonomous_system_number,autonomous_system_organization\n")
	ipv6.WriteString("network,autonomous_system_number,autonomous_system_organization\n")
	for i := range benchListCount {
		for _, prefix := range benchListPrefixes(i, benchPrefixesPerList) {
			w := &ipv4
			if prefix.Addr().Is6() {
				w = &ipv6
			}
			fmt.Fprintf(w, "%s,%d,\"Organization %d\"\n", prefix, 1000+i, i)
		}
	}
	return benchWriteFile(tb, "ipv4.csv", []byte(ipv4.String())), benchWriteFile(tb, "ipv6.csv", []byte(ipv6.String()))
}

func BenchmarkASNCSVIn_Input(b *testing.B) {
	ipv4File, ipv6File := benchASNCSVFiles(b)
	for _, tt := range []struct {
		name string
		want []string
		len  int
	}{
		{"all", nil, benchListCount},
		{"wanted_list", []string{"AS1000", "AS1001", "AS1002", "AS1003"}, 4},
	} {
		b.Run(tt.name, func(b *testing.B) {
			in, err := NewGeoLite2ASNCSVIn(lib.ActionAdd, WithIPv4File(ipv4File), WithIPv6File(ipv6File), WithGeoLite2ASNCSVWantedList(tt.want))
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				container, err := in.Input(lib.NewContainer())
				if err != nil {
					b.Fatal(err)
				}
				if container.Len() != tt.len {
					b.Fatalf("got %d entries, want %d", container.Len(), tt.len)
				}
			}
		})
	}
}
