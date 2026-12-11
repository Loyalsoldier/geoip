package maxmind

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

var (
	maxmindLanguages = []string{"de", "en", "es", "fr", "ja", "pt-BR", "ru", "zh-CN"}
	dbipLanguages    = []string{"de", "en", "es", "fr", "ja", "pt-BR", "ru", "zh-CN", "fa", "ko"}
)

// outputEntries are the entries of the container to be written to MMDB files.
// ZZ has no extra info in the source MMDB fixtures.
var outputEntries = map[string][]string{
	"CN": {"1.0.0.0/24", "2001:db8::/32"},
	"DE": {"2.0.0.0/24"},
	"US": {"3.0.0.0/24"},
	"ZZ": {"9.0.0.0/24"},
}

// wantNames returns decoded localized names in all the given languages.
// Languages without a name are expected to be empty strings.
func wantNames(languages []string, names map[string]string) map[string]any {
	m := make(map[string]any, len(languages))
	for _, lang := range languages {
		m[lang] = names[lang]
	}
	return m
}

func wantCountryRecord(isoCode string) map[string]any {
	return map[string]any{"country": map[string]any{"iso_code": isoCode}}
}

func wantIPInfoRecord(countryCode string) map[string]any {
	return map[string]any{"country_code": countryCode}
}

// wantGeoIP2Networks returns the networks expected to be generated from
// outputEntries with the extra info of sourceGeoIP2Records.
func wantGeoIP2Networks(languages []string) map[string]any {
	cn := map[string]any{
		"continent": map[string]any{
			"names":      wantNames(languages, map[string]string{"en": "Asia", "zh-CN": "亚洲", "fa": "آسیا", "ko": "아시아"}),
			"code":       "AS",
			"geoname_id": uint64(6255147),
		},
		"country": map[string]any{
			"names":                wantNames(languages, map[string]string{"de": "China", "en": "China", "zh-CN": "中国", "fa": "چین", "ko": "중국"}),
			"iso_code":             "CN",
			"geoname_id":           uint64(1814991),
			"is_in_european_union": false,
		},
	}
	return map[string]any{
		"1.0.0.0/24":    cn,
		"2001:db8::/32": cn,
		"2.0.0.0/24": map[string]any{
			"country": map[string]any{
				"names": wantNames(languages, map[string]string{
					"de": "Deutschland", "en": "Germany", "es": "Alemania", "fr": "Allemagne", "ja": "ドイツ",
					"pt-BR": "Alemanha", "ru": "Германия", "zh-CN": "德国", "fa": "آلمان", "ko": "독일",
				}),
				"iso_code":             "DE",
				"geoname_id":           uint64(2921044),
				"is_in_european_union": true,
			},
		},
		"3.0.0.0/24": map[string]any{
			"continent": map[string]any{
				"names":      wantNames(languages, map[string]string{"en": "North America"}),
				"code":       "NA",
				"geoname_id": uint64(6255149),
			},
			"country": map[string]any{
				"names":                wantNames(languages, map[string]string{"en": "United States", "ko": "미국"}),
				"iso_code":             "US",
				"geoname_id":           uint64(6252001),
				"is_in_european_union": false,
			},
		},
		"9.0.0.0/24": wantCountryRecord("ZZ"),
	}
}

func TestMMDBOutOutput(t *testing.T) {
	geoip2Source := buildMMDB(t, "GeoLite2-Country", sourceGeoIP2Records...)
	ipinfoSource := buildMMDB(t, "IPInfo-Lite", sourceIPInfoRecords...)

	tests := []struct {
		name           string
		typ            string
		source         []byte
		entries        map[string][]string
		modify         func(*testing.T, *geolite2_country_mmdb_out)
		wantDBType     string
		wantDBDesc     string
		wantLanguages  []string
		wantRecordSize uint
		want           map[string]any
		wantNoFile     bool
		wantErr        string
	}{
		{
			name:           "maxmind without source",
			typ:            TypeGeoLite2CountryMMDBOut,
			entries:        outputEntries,
			wantDBType:     "GeoLite2-Country",
			wantDBDesc:     "Customized GeoLite2 Country database",
			wantLanguages:  maxmindLanguages,
			wantRecordSize: 24,
			want: map[string]any{
				"1.0.0.0/24":    wantCountryRecord("CN"),
				"2001:db8::/32": wantCountryRecord("CN"),
				"2.0.0.0/24":    wantCountryRecord("DE"),
				"3.0.0.0/24":    wantCountryRecord("US"),
				"9.0.0.0/24":    wantCountryRecord("ZZ"),
			},
		},
		{
			name:           "dbip without source",
			typ:            TypeDBIPCountryMMDBOut,
			entries:        outputEntries,
			wantDBType:     "DBIP-Country-Lite",
			wantDBDesc:     "Customized DB-IP Country Lite database",
			wantLanguages:  dbipLanguages,
			wantRecordSize: 24,
			want: map[string]any{
				"1.0.0.0/24":    wantCountryRecord("CN"),
				"2001:db8::/32": wantCountryRecord("CN"),
				"2.0.0.0/24":    wantCountryRecord("DE"),
				"3.0.0.0/24":    wantCountryRecord("US"),
				"9.0.0.0/24":    wantCountryRecord("ZZ"),
			},
		},
		{
			name:           "ipinfo without source",
			typ:            TypeIPInfoCountryMMDBOut,
			entries:        outputEntries,
			wantDBType:     "IPInfo-Lite",
			wantDBDesc:     "Customized IPInfo Lite database",
			wantLanguages:  []string{"en"},
			wantRecordSize: 32,
			want: map[string]any{
				"1.0.0.0/24":    wantIPInfoRecord("CN"),
				"2001:db8::/32": wantIPInfoRecord("CN"),
				"2.0.0.0/24":    wantIPInfoRecord("DE"),
				"3.0.0.0/24":    wantIPInfoRecord("US"),
				"9.0.0.0/24":    wantIPInfoRecord("ZZ"),
			},
		},
		{
			name:           "maxmind with source",
			typ:            TypeGeoLite2CountryMMDBOut,
			source:         geoip2Source,
			entries:        outputEntries,
			wantDBType:     "GeoLite2-Country",
			wantDBDesc:     "Customized GeoLite2 Country database",
			wantLanguages:  maxmindLanguages,
			wantRecordSize: 24,
			want:           wantGeoIP2Networks(maxmindLanguages),
		},
		{
			name:           "dbip with source",
			typ:            TypeDBIPCountryMMDBOut,
			source:         geoip2Source,
			entries:        outputEntries,
			wantDBType:     "DBIP-Country-Lite",
			wantDBDesc:     "Customized DB-IP Country Lite database",
			wantLanguages:  dbipLanguages,
			wantRecordSize: 24,
			want:           wantGeoIP2Networks(dbipLanguages),
		},
		{
			name:           "ipinfo with source",
			typ:            TypeIPInfoCountryMMDBOut,
			source:         ipinfoSource,
			entries:        map[string][]string{"CN": {"1.0.0.0/24", "2001:db8::/32"}, "US": {"3.0.0.0/24"}, "ZZ": {"9.0.0.0/24"}},
			wantDBType:     "IPInfo-Lite",
			wantDBDesc:     "Customized IPInfo Lite database",
			wantLanguages:  []string{"en"},
			wantRecordSize: 32,
			want: func() map[string]any {
				// AS info of the source is dropped as it does not belong to the whole country
				cn := map[string]any{
					"as_domain": "", "as_name": "", "asn": "",
					"continent": "Asia", "continent_code": "AS", "country": "China", "country_code": "CN",
				}
				return map[string]any{
					"1.0.0.0/24":    cn,
					"2001:db8::/32": cn,
					"3.0.0.0/24": map[string]any{
						"as_domain": "", "as_name": "", "asn": "",
						"continent": "", "continent_code": "", "country": "United States", "country_code": "US",
					},
					"9.0.0.0/24": wantIPInfoRecord("ZZ"),
				}
			}(),
		},
		{
			name:    "only ipv4",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: map[string][]string{"CN": {"1.0.0.0/24", "2001:db8::/32"}, "US": {"3.0.0.0/24"}},
			modify:  func(_ *testing.T, g *geolite2_country_mmdb_out) { g.OnlyIPType = lib.IPv4 },
			want: map[string]any{
				"1.0.0.0/24": wantCountryRecord("CN"),
				"3.0.0.0/24": wantCountryRecord("US"),
			},
		},
		{
			name:    "only ipv6",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: map[string][]string{"CN": {"1.0.0.0/24", "2001:db8::/32"}, "US": {"2001:4860::/32"}},
			modify:  func(_ *testing.T, g *geolite2_country_mmdb_out) { g.OnlyIPType = lib.IPv6 },
			want: map[string]any{
				"2001:db8::/32":  wantCountryRecord("CN"),
				"2001:4860::/32": wantCountryRecord("US"),
			},
		},
		{
			name:    "wanted list",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: outputEntries,
			modify:  func(_ *testing.T, g *geolite2_country_mmdb_out) { g.Want = []string{" us ", "missing", "de"} },
			want: map[string]any{
				"2.0.0.0/24": wantCountryRecord("DE"),
				"3.0.0.0/24": wantCountryRecord("US"),
			},
		},
		{
			name:    "excluded list",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: outputEntries,
			modify:  func(_ *testing.T, g *geolite2_country_mmdb_out) { g.Exclude = []string{" cn ", "zz"} },
			want: map[string]any{
				"2.0.0.0/24": wantCountryRecord("DE"),
				"3.0.0.0/24": wantCountryRecord("US"),
			},
		},
		{
			name:    "later list in alphabetical order wins",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: map[string][]string{"CN": {"1.0.0.0/23"}, "US": {"1.0.1.0/24"}},
			want: map[string]any{
				"1.0.0.0/24": wantCountryRecord("CN"),
				"1.0.1.0/24": wantCountryRecord("US"),
			},
		},
		{
			name:    "overwrite list is written last",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: map[string][]string{"CN": {"1.0.0.0/23"}, "US": {"1.0.1.0/24"}},
			modify:  func(_ *testing.T, g *geolite2_country_mmdb_out) { g.Overwrite = []string{"cn"} },
			want: map[string]any{
				"1.0.0.0/23": wantCountryRecord("CN"),
			},
		},
		{
			name:    "order of wanted list takes precedence over overwrite list",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: map[string][]string{"CN": {"1.0.0.0/23"}, "US": {"1.0.1.0/24"}},
			modify: func(_ *testing.T, g *geolite2_country_mmdb_out) {
				g.Want = []string{"us", "cn"}
				g.Overwrite = []string{"us"}
			},
			want: map[string]any{
				"1.0.0.0/23": wantCountryRecord("CN"),
			},
		},

		{
			name:       "no file is written for empty container",
			typ:        TypeGeoLite2CountryMMDBOut,
			wantNoFile: true,
		},
		{
			name:       "no file is written when wanted entries are not found",
			typ:        TypeGeoLite2CountryMMDBOut,
			entries:    outputEntries,
			modify:     func(_ *testing.T, g *geolite2_country_mmdb_out) { g.Want = []string{"missing"} },
			wantNoFile: true,
		},
		{
			name:       "no file is written when all entries are excluded",
			typ:        TypeGeoLite2CountryMMDBOut,
			entries:    map[string][]string{"CN": {"1.0.0.0/24"}},
			modify:     func(_ *testing.T, g *geolite2_country_mmdb_out) { g.Exclude = []string{"cn"} },
			wantNoFile: true,
		},
		{
			name:       "unsupported type with empty container",
			typ:        "unsupported",
			wantNoFile: true,
		},

		{
			name:    "unsupported type",
			typ:     "unsupported",
			entries: outputEntries,
			wantErr: "[type unsupported | action output] " + lib.ErrNotSupportedFormat.Error(),
		},
		{
			name:    "unsupported type with source",
			typ:     "unsupported",
			source:  geoip2Source,
			entries: outputEntries,
			wantErr: "[type unsupported | action output] " + lib.ErrNotSupportedFormat.Error(),
		},
		{
			name:    "invalid source",
			typ:     TypeGeoLite2CountryMMDBOut,
			source:  []byte("not a mmdb"),
			entries: outputEntries,
			wantErr: "invalid MaxMind DB file",
		},
		{
			name:    "missing source",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: outputEntries,
			modify:  func(t *testing.T, g *geolite2_country_mmdb_out) { g.SourceMMDBURI = missingFile(t) },
			wantErr: "not-exist",
		},
		{
			name:    "entry without prefix of the wanted ip type",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: map[string][]string{"CN": {"2001:db8::/32"}},
			modify:  func(_ *testing.T, g *geolite2_country_mmdb_out) { g.OnlyIPType = lib.IPv4 },
			wantErr: "[type maxmindMMDB | action output] entry CN has no prefix",
		},
		{
			name:    "output dir is a file",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: outputEntries,
			modify: func(t *testing.T, g *geolite2_country_mmdb_out) {
				g.OutputDir = writeTempFile(t, "file", nil)
			},
			wantErr: "[type maxmindMMDB | action output] mkdir ",
		},
		{
			name:    "output file is a directory",
			typ:     TypeGeoLite2CountryMMDBOut,
			entries: outputEntries,
			modify: func(t *testing.T, g *geolite2_country_mmdb_out) {
				if err := os.MkdirAll(filepath.Join(g.OutputDir, g.OutputName), 0755); err != nil {
					t.Fatal(err)
				}
			},
			wantErr: "[type maxmindMMDB | action output] open ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{
				Type:       tt.typ,
				Action:     lib.ActionOutput,
				OutputName: "out.mmdb",
				OutputDir:  filepath.Join(t.TempDir(), "nested", "output"),
			}
			if tt.source != nil {
				g.SourceMMDBURI = writeTempFile(t, "source.mmdb", tt.source)
			}
			if tt.modify != nil {
				tt.modify(t, g)
			}

			err := g.Output(newContainerWith(t, tt.entries))
			if assertError(t, err, tt.wantErr) {
				return
			}

			path := filepath.Join(g.OutputDir, g.OutputName)
			if tt.wantNoFile {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("expected no output file, stat error = %v", err)
				}
				return
			}

			metadata, networks := readMMDB(t, path)
			assertMMDBNetworks(t, networks, tt.want)

			if tt.wantDBType == "" {
				return
			}
			if metadata.DatabaseType != tt.wantDBType {
				t.Errorf("database type = %q, want %q", metadata.DatabaseType, tt.wantDBType)
			}
			if !reflect.DeepEqual(metadata.Description, map[string]string{"en": tt.wantDBDesc}) {
				t.Errorf("description = %v, want %q", metadata.Description, tt.wantDBDesc)
			}
			if !slices.Equal(metadata.Languages, tt.wantLanguages) {
				t.Errorf("languages = %v, want %v", metadata.Languages, tt.wantLanguages)
			}
			if metadata.RecordSize != tt.wantRecordSize {
				t.Errorf("record size = %d, want %d", metadata.RecordSize, tt.wantRecordSize)
			}
			if metadata.IPVersion != 6 {
				t.Errorf("ip version = %d, want 6", metadata.IPVersion)
			}
		})
	}
}

func TestMMDBOutFilterAndSortList(t *testing.T) {
	entries := map[string][]string{
		"US": {"3.0.0.0/24"},
		"CN": {"1.0.0.0/24"},
		"JP": {"4.0.0.0/24"},
		"DE": {"2.0.0.0/24"},
	}

	tests := []struct {
		name      string
		want      []string
		overwrite []string
		exclude   []string
		expected  []string
	}{
		{name: "all entries sorted", expected: []string{"CN", "DE", "JP", "US"}},
		{name: "blank lists are ignored", want: []string{"", "  "}, overwrite: []string{" "}, exclude: []string{""}, expected: []string{"CN", "DE", "JP", "US"}},
		{name: "wanted list keeps its order", want: []string{" us ", "cn", "missing"}, expected: []string{"US", "CN", "MISSING"}},
		{name: "wanted list without excluded", want: []string{"us", "cn", "de"}, exclude: []string{" CN "}, expected: []string{"US", "DE"}},
		{name: "wanted list ignores overwrite list", want: []string{"us", "cn"}, overwrite: []string{"us", "jp"}, expected: []string{"US", "CN"}},
		{name: "wanted list fully excluded", want: []string{"us"}, exclude: []string{"us"}, expected: []string{}},
		{name: "excluded list", exclude: []string{"jp", " cn "}, expected: []string{"DE", "US"}},
		{name: "overwrite list comes last in its given order", overwrite: []string{" us ", "cn"}, expected: []string{"DE", "JP", "US", "CN"}},
		{name: "overwrite list without excluded", overwrite: []string{"us", "cn"}, exclude: []string{"us", "de"}, expected: []string{"JP", "CN"}},
		{name: "overwrite list with missing entry", overwrite: []string{"missing"}, expected: []string{"CN", "DE", "JP", "US", "MISSING"}},
		{name: "everything excluded", exclude: []string{"cn", "de", "jp", "us"}, expected: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{Want: tt.want, Overwrite: tt.overwrite, Exclude: tt.exclude}
			got := g.filterAndSortList(newContainerWith(t, entries))
			if got == nil {
				t.Fatal("expected a non-nil list")
			}
			if len(got) != len(tt.expected) || !slices.Equal(got, tt.expected) {
				t.Fatalf("list = %v, want %v", got, tt.expected)
			}
		})
	}
}

func newTestMMDBWriter(t *testing.T) *mmdbwriter.Tree {
	t.Helper()
	writer, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            "Test",
		Description:             map[string]string{"en": "Test"},
		IncludeReservedNetworks: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return writer
}

func TestMMDBOutMarshalDataErrors(t *testing.T) {
	for _, tt := range []struct {
		name   string
		source string
	}{
		{"unsupported type without source", ""},
		{"unsupported type with source", "source.mmdb"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{Type: "unsupported", SourceMMDBURI: tt.source}
			err := g.marshalData(newTestMMDBWriter(t), newEntryWith(t, "CN", "1.0.0.0/24"), nil)
			if !errors.Is(err, lib.ErrNotSupportedFormat) {
				t.Fatalf("error = %v, want %v", err, lib.ErrNotSupportedFormat)
			}
		})
	}

	g := &geolite2_country_mmdb_out{Type: TypeGeoLite2CountryMMDBOut}
	t.Run("entry without prefix", func(t *testing.T) {
		err := g.marshalData(newTestMMDBWriter(t), lib.NewEntry("CN"), nil)
		assertError(t, err, "entry CN has no prefix")
	})
	t.Run("aliased network", func(t *testing.T) {
		const cidr = "2002:db8::/32"
		err := g.marshalData(newTestMMDBWriter(t), newEntryWith(t, "CN", cidr), nil)
		alias, ok := errors.AsType[*mmdbwriter.AliasedNetworkError](err)
		if !ok {
			t.Fatalf("expected AliasedNetworkError, got %v", err)
		}
		if alias.InsertedNetwork.String() != cidr || alias.AliasedNetwork.String() != "2002::/16" {
			t.Fatalf("inserted %s into %s, want %s into 2002::/16", alias.InsertedNetwork, alias.AliasedNetwork, cidr)
		}
	})
}

func TestMMDBOutWriteFile(t *testing.T) {
	t.Run("overwrites existing file", func(t *testing.T) {
		g := &geolite2_country_mmdb_out{Type: TypeGeoLite2CountryMMDBOut, OutputDir: t.TempDir()}
		path := filepath.Join(g.OutputDir, "out.mmdb")
		writer := newTestMMDBWriter(t)
		if err := g.marshalData(writer, newEntryWith(t, "CN", "1.0.0.0/24"), nil); err != nil {
			t.Fatal(err)
		}
		wantSize, err := writer.WriteTo(io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, wantSize+1), 0644); err != nil {
			t.Fatal(err)
		}
		if err := g.writeFile("out.mmdb", writer); err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != wantSize {
			t.Fatalf("file size = %d, want %d after truncation", info.Size(), wantSize)
		}
		_, networks := readMMDB(t, path)
		assertMMDBNetworks(t, networks, map[string]any{"1.0.0.0/24": wantCountryRecord("CN")})
	})

	t.Run("writer error", func(t *testing.T) {
		// mmdbwriter validates the record size when serializing the tree.
		writer, err := mmdbwriter.New(mmdbwriter.Options{RecordSize: 16})
		if err != nil {
			t.Fatal(err)
		}
		g := &geolite2_country_mmdb_out{OutputDir: t.TempDir()}
		assertError(t, g.writeFile("out.mmdb", writer), "unsupported record size")
	})
}

// TestMMDBOutKeyGeneratorEquivalence makes sure that the search tree and the data section
// generated with the customized key generator are byte-for-byte identical to
// those generated with the default key generator of the MMDB writer.
func TestMMDBOutKeyGeneratorEquivalence(t *testing.T) {
	const listCount, prefixesPerList = 20, 50
	metadataMarker := []byte("\xab\xcd\xefMaxMind.com")

	container := benchContainer(t, listCount, prefixesPerList)
	// Lists which overlap the others and have no extra info in the source MMDB file.
	overlap := lib.NewEntry("overlap")
	for _, cidr := range []string{"1.0.0.0/16", "2400::/40", "8.8.8.8", "2400:0:0:2::1"} {
		if err := overlap.AddPrefix(cidr); err != nil {
			t.Fatal(err)
		}
	}
	if err := container.Add(overlap); err != nil {
		t.Fatal(err)
	}

	for _, tt := range benchMMDBTypes {
		for _, withSource := range []bool{false, true} {
			name := tt.name
			if withSource {
				name += " with source MMDB"
			}
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				opts := []lib.OutputOption{
					WithOutputDir(dir),
					WithOverwriteList([]string{"overlap", benchListName(1), benchListName(1)}),
				}
				if withSource {
					opts = append(opts, WithSourceMMDBURI(benchMMDBFile(t, tt.inType, listCount, prefixesPerList)))
				}
				out, err := tt.newOut(lib.ActionOutput, opts...)
				if err != nil {
					t.Fatal(err)
				}
				if err := out.Output(container); err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(filepath.Join(dir, defaultGeoLite2CountryMMDBOutputName))
				if err != nil {
					t.Fatal(err)
				}
				db := verifyMMDB(t, got)

				g := out.(*geolite2_country_mmdb_out)
				writer, err := mmdbwriter.New(mmdbwriter.Options{
					RecordSize:              int(db.Metadata.RecordSize),
					IncludeReservedNetworks: true,
				})
				if err != nil {
					t.Fatal(err)
				}
				extraInfo, err := g.GetExtraInfo()
				if err != nil {
					t.Fatal(err)
				}
				for _, name := range g.filterAndSortList(container) {
					entry, found := container.GetEntry(name)
					if !found {
						t.Fatalf("entry %s not found", name)
					}
					if err := g.marshalData(writer, entry, extraInfo); err != nil {
						t.Fatal(err)
					}
				}
				var want bytes.Buffer
				if _, err := writer.WriteTo(&want); err != nil {
					t.Fatal(err)
				}

				gotEnd := bytes.LastIndex(got, metadataMarker)
				wantEnd := bytes.LastIndex(want.Bytes(), metadataMarker)
				if gotEnd <= 0 || wantEnd <= 0 {
					t.Fatal("metadata marker not found")
				}
				if !bytes.Equal(got[:gotEnd], want.Bytes()[:wantEnd]) {
					t.Fatal("the generated MMDB differs from the one generated with the default key generator")
				}
			})
		}
	}
}

func TestCountryCodeKeyGenerator(t *testing.T) {
	k := &countryCodeKeyGenerator{}
	for _, tt := range []struct {
		name   string
		record mmdbtype.DataType
		want   string
	}{
		{"country", mmdbtype.Map{"country": mmdbtype.Map{"iso_code": mmdbtype.String("CN")}}, "CN"},
		{"ipinfo", mmdbtype.Map{"country_code": mmdbtype.String("US")}, "US"},
		{"not a map", mmdbtype.String("CN"), ""},
		{"no country", mmdbtype.Map{"continent": mmdbtype.Map{}}, ""},
		{"no iso code", mmdbtype.Map{"country": mmdbtype.Map{"geoname_id": mmdbtype.Uint32(1)}}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := k.Key(tt.record)
			if tt.want == "" {
				if err == nil {
					t.Fatalf("expected an error, got key %q", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("key = %q, want %q", got, tt.want)
			}
		})
	}
}
