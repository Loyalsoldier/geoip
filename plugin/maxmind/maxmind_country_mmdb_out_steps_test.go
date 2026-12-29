package maxmind

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
)

// The key generator only speeds up the deduplication of records, so the database must be the same
// as with the default one of mmdbwriter.
func TestEntryNameKeyGeneratorKeepsOutput(t *testing.T) {
	geoip2DB := buildMMDB(t, "GeoLite2-Country", sourceGeoIP2Records...)
	ipinfoDB := buildMMDB(t, "IPInfo-Lite", sourceIPInfoRecords...)

	for _, tt := range []struct {
		name   string
		typ    string
		source []byte
	}{
		{"maxmind", TypeGeoLite2CountryMMDBOut, nil},
		{"maxmind with source", TypeGeoLite2CountryMMDBOut, geoip2DB},
		{"dbip", TypeDBIPCountryMMDBOut, nil},
		{"dbip with source", TypeDBIPCountryMMDBOut, geoip2DB},
		{"ipinfo", TypeIPInfoCountryMMDBOut, nil},
		{"ipinfo with source", TypeIPInfoCountryMMDBOut, ipinfoDB},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{Type: tt.typ}
			if tt.source != nil {
				g.SourceMMDBURI = writeTempFile(t, "source.mmdb", tt.source)
			}
			extraInfo, err := g.GetExtraInfo()
			if err != nil {
				t.Fatal(err)
			}

			build := func(options mmdbwriter.Options) []byte {
				options.BuildEpoch = 1
				options.RecordSize = 24
				options.IncludeReservedNetworks = true
				writer, err := mmdbwriter.New(options)
				if err != nil {
					t.Fatal(err)
				}
				for _, entry := range []lib.Entry{
					newEntryWith(t, "CN", "1.0.0.0/24", "1.0.1.0/24", "1.0.4.0/22", "2400::/32"),
					newEntryWith(t, "US", "1.0.2.0/23", "3.0.0.0/8", "2600::/16"),
					newEntryWith(t, "UNKNOWN", "3.1.0.0/16", "2600:1::/32"),
					newEntryWith(t, "OTHER", "1.0.1.0/24", "3.2.0.0/16"), // overwrites a part of CN and US
				} {
					if err := g.marshalData(writer, entry, extraInfo); err != nil {
						t.Fatal(err)
					}
				}
				var buf bytes.Buffer
				if _, err := writer.WriteTo(&buf); err != nil {
					t.Fatal(err)
				}
				return buf.Bytes()
			}

			want := build(mmdbwriter.Options{})
			got := build(mmdbwriter.Options{KeyGenerator: &entryNameKeyGenerator{}})
			if !bytes.Equal(got, want) {
				t.Fatal("the database differs from the one built with the default key generator")
			}
		})
	}
}

// An output may use the file of an earlier output as its source, so it must not use
// what was in the file before.
func TestMMDBOutSourceWrittenByEarlierOutput(t *testing.T) {
	first := buildMMDB(t, "GeoLite2-Country", sourceGeoIP2Records...)

	for _, tt := range []struct {
		name string
		old  []byte
	}{
		{"source does not exist before", nil},
		{"source is replaced", buildMMDB(t, "GeoLite2-Country", mmdbRecord{"9.0.0.0/24", mmdbCountry("ZZ")})},
		{"source is invalid before", []byte("not an MMDB")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			container := newContainerWith(t, map[string][]string{"CN": {"1.0.0.0/24"}, "US": {"3.0.0.0/8"}})
			run := func(run func(outputs ...lib.OutputConverter) error) map[string]any {
				dir := t.TempDir()
				intermediate := filepath.Join(dir, "intermediate.mmdb")
				if tt.old != nil {
					intermediate = writeTempFile(t, "intermediate.mmdb", tt.old)
				}

				newOutput := func(source, output string) lib.OutputConverter {
					return &geolite2_country_mmdb_out{
						Type:          TypeGeoLite2CountryMMDBOut,
						Action:        lib.ActionOutput,
						SourceMMDBURI: source,
						OutputDir:     filepath.Dir(output),
						OutputName:    filepath.Base(output),
					}
				}
				final := filepath.Join(dir, "final.mmdb")
				if err := run(
					newOutput(writeTempFile(t, "source.mmdb", first), intermediate),
					newOutput(intermediate, final),
				); err != nil {
					t.Fatal(err)
				}
				_, networks := readMMDB(t, final)
				return networks
			}

			want := run(func(outputs ...lib.OutputConverter) error {
				for _, output := range outputs {
					if err := output.Output(container); err != nil {
						return err
					}
				}
				return nil
			})
			got := run(func(outputs ...lib.OutputConverter) error {
				instance, err := lib.NewInstance()
				if err != nil {
					return err
				}
				for _, output := range outputs {
					instance.AddOutput(output)
				}
				return instance.RunOutput(container)
			})

			if reflect.DeepEqual(got["1.0.0.0/24"], wantCountryRecord("CN")) {
				t.Fatal("the output has no extra info of the source")
			}
			assertMMDBNetworks(t, got, want)
		})
	}
}

func TestMMDBOutRequestsRemoteSourceOnce(t *testing.T) {
	db := buildMMDB(t, "GeoLite2-Country", sourceGeoIP2Records...)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write(db)
	}))
	t.Cleanup(srv.Close)

	g := &geolite2_country_mmdb_out{
		Type:          TypeGeoLite2CountryMMDBOut,
		SourceMMDBURI: srv.URL,
		OutputDir:     t.TempDir(),
		OutputName:    "out.mmdb",
	}
	if err := g.Output(newContainerWith(t, map[string][]string{"CN": {"1.0.0.0/24"}})); err != nil {
		t.Fatal(err)
	}
	if n := requests.Load(); n != 1 {
		t.Fatalf("the source was requested %d times, want 1", n)
	}
}
