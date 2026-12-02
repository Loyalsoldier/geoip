package maxmind

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
	"github.com/oschwald/geoip2-golang/v2"
)

var (
	testGeoLite2Languages = []string{"de", "en", "es", "fr", "ja", "pt-BR", "ru", "zh-CN"}
	testDBIPLanguages     = []string{"de", "en", "es", "fr", "ja", "pt-BR", "ru", "zh-CN", "fa", "ko"}
)

// testNames returns names whose values are "<prefix>-<language>".
func testNames(prefix string) geoip2.Names {
	return geoip2.Names{
		German:              prefix + "-de",
		English:             prefix + "-en",
		Spanish:             prefix + "-es",
		French:              prefix + "-fr",
		Japanese:            prefix + "-ja",
		BrazilianPortuguese: prefix + "-pt-BR",
		Russian:             prefix + "-ru",
		SimplifiedChinese:   prefix + "-zh-CN",
	}
}

func testDBIPNames(prefix string) dbipLanguageNames {
	return dbipLanguageNames{
		Names:   testNames(prefix),
		Persian: prefix + "-fa",
		Korean:  prefix + "-ko",
	}
}

// wantNames returns the decoded `names` map of a record, which contains
// all of the languages. Languages not in values have an empty name.
func wantNames(languages []string, values map[string]string) map[string]any {
	names := make(map[string]any, len(languages))
	for _, language := range languages {
		names[language] = values[language]
	}
	return names
}

// wantTestNames returns the decoded `names` map generated from testNames or testDBIPNames.
func wantTestNames(languages []string, prefix string) map[string]any {
	values := make(map[string]string, len(languages))
	for _, language := range languages {
		values[language] = prefix + "-" + language
	}
	return wantNames(languages, values)
}

// wantGeoRecord is the decoded record of GeoLite2 and DB-IP formats without extra info.
func wantGeoRecord(code string) map[string]any {
	return map[string]any{"country": map[string]any{"iso_code": code}}
}

// wantIPInfoRecord is the decoded record of IPInfo format without extra info.
func wantIPInfoRecord(code string) map[string]any {
	return map[string]any{"country_code": code}
}

// newTestTree creates a MMDB writer with the same network options as the ones used by Output.
func newTestTree(t *testing.T) *mmdbwriter.Tree {
	t.Helper()

	writer, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            "Test",
		Description:             map[string]string{"en": "test database"},
		Languages:               []string{"en"},
		RecordSize:              24,
		IncludeReservedNetworks: true,
	})
	if err != nil {
		t.Fatalf("mmdbwriter.New: %v", err)
	}
	return writer
}

// readTestTree returns all of the networks and their decoded records in the writer.
func readTestTree(t *testing.T, writer *mmdbwriter.Tree) map[string]any {
	t.Helper()

	path := filepath.Join(t.TempDir(), "tree.mmdb")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteTo(f); err != nil {
		f.Close()
		t.Fatalf("WriteTo: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	_, records := readMMDB(t, path)
	return records
}

func TestGeoLite2CountryMMDBOut_Output(t *testing.T) {
	type metadata struct {
		databaseType string
		languages    []string
		recordSize   uint
	}

	wantMetadata := map[string]metadata{
		TypeGeoLite2CountryMMDBOut: {"GeoLite2-Country", testGeoLite2Languages, 24},
		TypeDBIPCountryMMDBOut:     {"DBIP-Country-Lite", testDBIPLanguages, 24},
		TypeIPInfoCountryMMDBOut:   {"IPInfo-Lite", []string{"en"}, 32},
	}

	defaultData := map[string][]string{
		"CN": {"1.0.0.0/24", "2400::/32"},
		"US": {"2.0.0.0/24", "2.0.2.0/23"},
		"XX": {"9.0.0.0/24"},
	}
	overlappedData := map[string][]string{
		"AA": {"1.0.0.0/24"},
		"ZZ": {"1.0.0.0/23"},
	}

	tests := []struct {
		name         string
		iType        string
		opts         []lib.OutputOption
		source       []mmdbRecord // records of the source MMDB file, nil means no source MMDB file
		remoteSource bool
		data         map[string][]string
		want         map[string]any // nil means no file should be written
	}{
		{
			name:  "maxmind",
			iType: TypeGeoLite2CountryMMDBOut,
			data:  defaultData,
			want: map[string]any{
				"1.0.0.0/24": wantGeoRecord("CN"),
				"2400::/32":  wantGeoRecord("CN"),
				"2.0.0.0/24": wantGeoRecord("US"),
				"2.0.2.0/23": wantGeoRecord("US"),
				"9.0.0.0/24": wantGeoRecord("XX"),
			},
		},
		{
			name:  "dbip",
			iType: TypeDBIPCountryMMDBOut,
			data:  defaultData,
			want: map[string]any{
				"1.0.0.0/24": wantGeoRecord("CN"),
				"2400::/32":  wantGeoRecord("CN"),
				"2.0.0.0/24": wantGeoRecord("US"),
				"2.0.2.0/23": wantGeoRecord("US"),
				"9.0.0.0/24": wantGeoRecord("XX"),
			},
		},
		{
			name:  "ipinfo",
			iType: TypeIPInfoCountryMMDBOut,
			data:  defaultData,
			want: map[string]any{
				"1.0.0.0/24": wantIPInfoRecord("CN"),
				"2400::/32":  wantIPInfoRecord("CN"),
				"2.0.0.0/24": wantIPInfoRecord("US"),
				"2.0.2.0/23": wantIPInfoRecord("US"),
				"9.0.0.0/24": wantIPInfoRecord("XX"),
			},
		},
		{
			name:   "maxmind/with source MMDB",
			iType:  TypeGeoLite2CountryMMDBOut,
			source: testGeoSourceRecords(),
			data: map[string][]string{
				"CN": {"1.0.0.0/24", "2400::/32"},
				"US": {"2.0.0.0/24"},
				"XX": {"9.0.0.0/24"},
			},
			want: func() map[string]any {
				cn := map[string]any{
					"continent": map[string]any{
						"names":      wantNames(testGeoLite2Languages, map[string]string{"en": "Asia", "zh-CN": "亚洲"}),
						"code":       "AS",
						"geoname_id": uint64(6255147),
					},
					"country": map[string]any{
						"names":                wantNames(testGeoLite2Languages, map[string]string{"en": "China", "zh-CN": "中国"}),
						"iso_code":             "CN",
						"geoname_id":           uint64(1814991),
						"is_in_european_union": false,
					},
				}
				return map[string]any{
					"1.0.0.0/24": cn,
					"2400::/32":  cn,
					"2.0.0.0/24": map[string]any{
						"country": map[string]any{
							"names":                wantNames(testGeoLite2Languages, map[string]string{"en": "United States"}),
							"iso_code":             "US",
							"geoname_id":           uint64(6252001),
							"is_in_european_union": false,
						},
					},
					"9.0.0.0/24": wantGeoRecord("XX"),
				}
			}(),
		},
		{
			// NOTE: All of the names are empty because of the decoding behavior
			// described in the comment of wantDBIPExtraInfo.
			name:   "dbip/with source MMDB",
			iType:  TypeDBIPCountryMMDBOut,
			source: testGeoSourceRecords(),
			data: map[string][]string{
				"CN": {"1.0.0.0/24", "2400::/32"},
				"US": {"2.0.0.0/24"},
				"XX": {"9.0.0.0/24"},
			},
			want: func() map[string]any {
				cn := map[string]any{
					"continent": map[string]any{
						"names":      wantNames(testDBIPLanguages, nil),
						"code":       "AS",
						"geoname_id": uint64(6255147),
					},
					"country": map[string]any{
						"names":                wantNames(testDBIPLanguages, nil),
						"iso_code":             "CN",
						"geoname_id":           uint64(1814991),
						"is_in_european_union": false,
					},
				}
				return map[string]any{
					"1.0.0.0/24": cn,
					"2400::/32":  cn,
					"2.0.0.0/24": map[string]any{
						"country": map[string]any{
							"names":                wantNames(testDBIPLanguages, nil),
							"iso_code":             "US",
							"geoname_id":           uint64(6252001),
							"is_in_european_union": false,
						},
					},
					"9.0.0.0/24": wantGeoRecord("XX"),
				}
			}(),
		},
		{
			name:   "ipinfo/with source MMDB",
			iType:  TypeIPInfoCountryMMDBOut,
			source: testIPInfoSourceRecords(),
			data: map[string][]string{
				"CN": {"1.0.0.0/24", "2400::/32"},
				"US": {"2.0.0.0/24"},
				"XX": {"9.0.0.0/24"},
			},
			want: func() map[string]any {
				cn := map[string]any{
					"as_domain":      "",
					"as_name":        "",
					"asn":            "",
					"continent":      "Asia",
					"continent_code": "AS",
					"country":        "China",
					"country_code":   "CN",
				}
				return map[string]any{
					"1.0.0.0/24": cn,
					"2400::/32":  cn,
					"2.0.0.0/24": map[string]any{
						"as_domain":      "",
						"as_name":        "",
						"asn":            "",
						"continent":      "",
						"continent_code": "",
						"country":        "United States",
						"country_code":   "US",
					},
					"9.0.0.0/24": wantIPInfoRecord("XX"),
				}
			}(),
		},
		{
			name:         "ipinfo/with remote source MMDB",
			iType:        TypeIPInfoCountryMMDBOut,
			source:       testIPInfoSourceRecords(),
			remoteSource: true,
			data:         map[string][]string{"US": {"2.0.0.0/24"}},
			want: map[string]any{
				"2.0.0.0/24": map[string]any{
					"as_domain":      "",
					"as_name":        "",
					"asn":            "",
					"continent":      "",
					"continent_code": "",
					"country":        "United States",
					"country_code":   "US",
				},
			},
		},
		{
			name:  "customized output name",
			iType: TypeGeoLite2CountryMMDBOut,
			opts:  []lib.OutputOption{WithOutputName("custom.mmdb")},
			data:  map[string][]string{"CN": {"1.0.0.0/24"}},
			want:  map[string]any{"1.0.0.0/24": wantGeoRecord("CN")},
		},
		{
			name:  "wanted list with a missing entry",
			iType: TypeGeoLite2CountryMMDBOut,
			opts:  []lib.OutputOption{WithOutputWantedList([]string{"us", "missing", " cn "})},
			data:  defaultData,
			want: map[string]any{
				"1.0.0.0/24": wantGeoRecord("CN"),
				"2400::/32":  wantGeoRecord("CN"),
				"2.0.0.0/24": wantGeoRecord("US"),
				"2.0.2.0/23": wantGeoRecord("US"),
			},
		},
		{
			name:  "excluded list",
			iType: TypeIPInfoCountryMMDBOut,
			opts:  []lib.OutputOption{WithOutputExcludedList([]string{"us", " xx "})},
			data:  defaultData,
			want: map[string]any{
				"1.0.0.0/24": wantIPInfoRecord("CN"),
				"2400::/32":  wantIPInfoRecord("CN"),
			},
		},
		{
			name:  "only IPv4",
			iType: TypeGeoLite2CountryMMDBOut,
			opts:  []lib.OutputOption{WithOutputOnlyIPType(lib.IPv4)},
			data:  defaultData,
			want: map[string]any{
				"1.0.0.0/24": wantGeoRecord("CN"),
				"2.0.0.0/24": wantGeoRecord("US"),
				"2.0.2.0/23": wantGeoRecord("US"),
				"9.0.0.0/24": wantGeoRecord("XX"),
			},
		},
		{
			name:  "only IPv6",
			iType: TypeGeoLite2CountryMMDBOut,
			opts:  []lib.OutputOption{WithOutputOnlyIPType(lib.IPv6)},
			data:  map[string][]string{"CN": {"1.0.0.0/24", "2400::/32"}},
			want:  map[string]any{"2400::/32": wantGeoRecord("CN")},
		},
		{
			name:  "latter list overwrites former lists in sorted order",
			iType: TypeGeoLite2CountryMMDBOut,
			data:  overlappedData,
			want:  map[string]any{"1.0.0.0/23": wantGeoRecord("ZZ")},
		},
		{
			name:  "lists in overwrite list are written at last",
			iType: TypeGeoLite2CountryMMDBOut,
			opts:  []lib.OutputOption{WithOverwriteList([]string{"aa"})},
			data:  overlappedData,
			want: map[string]any{
				"1.0.0.0/24": wantGeoRecord("AA"),
				"1.0.1.0/24": wantGeoRecord("ZZ"),
			},
		},
		{
			name:  "lists are written in the order of wanted list",
			iType: TypeGeoLite2CountryMMDBOut,
			opts:  []lib.OutputOption{WithOutputWantedList([]string{"zz", "aa"})},
			data:  overlappedData,
			want: map[string]any{
				"1.0.0.0/24": wantGeoRecord("AA"),
				"1.0.1.0/24": wantGeoRecord("ZZ"),
			},
		},
		{
			name:  "no file is written when no wanted entry exists",
			iType: TypeGeoLite2CountryMMDBOut,
			opts:  []lib.OutputOption{WithOutputWantedList([]string{"missing"})},
			data:  defaultData,
		},
		{
			name:  "no file is written when all entries are excluded",
			iType: TypeDBIPCountryMMDBOut,
			opts:  []lib.OutputOption{WithOutputExcludedList([]string{"cn", "us", "xx"})},
			data:  defaultData,
		},
		{
			name:  "no file is written for empty container",
			iType: TypeIPInfoCountryMMDBOut,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputDir := filepath.Join(t.TempDir(), "nested", "output")
			opts := append(slices.Clone(tt.opts), WithOutputDir(outputDir))
			if tt.source != nil {
				content := buildMMDB(t, "Test", tt.source)
				uri := writeTestFile(t, "source.mmdb", content)
				if tt.remoteSource {
					uri = newTestServer(t, map[string][]byte{"/source.mmdb": content}).URL + "/source.mmdb"
				}
				opts = append(opts, WithSourceMMDBURI(uri))
			}

			converter, err := newGeoLite2CountryMMDBOut(tt.iType, "", lib.ActionOutput, opts...)
			if err != nil {
				t.Fatal(err)
			}
			if err := converter.Output(newTestContainer(t, tt.data)); err != nil {
				t.Fatalf("Output: %v", err)
			}

			outputFile := filepath.Join(outputDir, converter.(*geolite2_country_mmdb_out).OutputName)
			if tt.want == nil {
				if _, err := os.Stat(outputDir); !os.IsNotExist(err) {
					t.Fatalf("output directory %s should not be created, stat error: %v", outputDir, err)
				}
				return
			}

			gotMetadata, got := readMMDB(t, outputFile)
			assertMMDBRecords(t, got, tt.want)

			want := wantMetadata[tt.iType]
			if gotMetadata.DatabaseType != want.databaseType {
				t.Errorf("got database type %q, want %q", gotMetadata.DatabaseType, want.databaseType)
			}
			if !slices.Equal(gotMetadata.Languages, want.languages) {
				t.Errorf("got languages %v, want %v", gotMetadata.Languages, want.languages)
			}
			if gotMetadata.RecordSize != want.recordSize {
				t.Errorf("got record size %d, want %d", gotMetadata.RecordSize, want.recordSize)
			}
			if gotMetadata.IPVersion != 6 {
				t.Errorf("got IP version %d, want 6", gotMetadata.IPVersion)
			}
			if gotMetadata.Description["en"] == "" {
				t.Errorf("got empty description")
			}
		})
	}
}

func TestGeoLite2CountryMMDBOut_Output_Errors(t *testing.T) {
	const errPrefix = "[type maxmindMMDB | action output]"

	tests := []struct {
		name string
		// setup customizes the converter, of which OutputDir is an existing empty directory.
		setup   func(t *testing.T, g *geolite2_country_mmdb_out)
		wantErr string
	}{
		{
			name: "source MMDB not found",
			setup: func(t *testing.T, g *geolite2_country_mmdb_out) {
				g.SourceMMDBURI = filepath.Join(g.OutputDir, "missing.mmdb")
			},
			wantErr: "missing.mmdb",
		},
		{
			name: "invalid source MMDB",
			setup: func(t *testing.T, g *geolite2_country_mmdb_out) {
				g.SourceMMDBURI = writeTestFile(t, "invalid.mmdb", []byte("not a MMDB database"))
			},
			wantErr: "invalid MaxMind DB",
		},
		{
			name: "unsupported type",
			setup: func(t *testing.T, g *geolite2_country_mmdb_out) {
				g.Type = "unknown"
			},
			wantErr: "[type unknown | action output] " + lib.ErrNotSupportedFormat.Error(),
		},
		{
			name: "entry has no prefix of the wanted IP type",
			setup: func(t *testing.T, g *geolite2_country_mmdb_out) {
				g.OnlyIPType = lib.IPv6
			},
			wantErr: errPrefix + " entry US has no prefix",
		},
		{
			name: "output directory is a file",
			setup: func(t *testing.T, g *geolite2_country_mmdb_out) {
				g.OutputDir = writeTestFile(t, "file", nil)
			},
			wantErr: errPrefix,
		},
		{
			name: "output file is a directory",
			setup: func(t *testing.T, g *geolite2_country_mmdb_out) {
				if err := os.Mkdir(filepath.Join(g.OutputDir, g.OutputName), 0755); err != nil {
					t.Fatal(err)
				}
			},
			wantErr: errPrefix,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{
				Type:       TypeGeoLite2CountryMMDBOut,
				Action:     lib.ActionOutput,
				OutputName: "Country.mmdb",
				OutputDir:  t.TempDir(),
			}
			tt.setup(t, g)

			err := g.Output(newTestContainer(t, map[string][]string{
				"CN": {"1.0.0.0/24", "2400::/32"},
				"US": {"2.0.0.0/24"},
			}))
			assertErr(t, err, tt.wantErr)
		})
	}
}

func TestGeoLite2CountryMMDBOut_FilterAndSortList(t *testing.T) {
	data := map[string][]string{
		"US": {"2.0.0.0/24"},
		"CN": {"1.0.0.0/24"},
		"JP": {"3.0.0.0/24"},
		"DE": {"4.0.0.0/24"},
	}

	tests := []struct {
		name      string
		data      map[string][]string
		want      []string
		overwrite []string
		exclude   []string
		wantList  []string
	}{
		{
			name:     "all lists in sorted order",
			data:     data,
			wantList: []string{"CN", "DE", "JP", "US"},
		},
		{
			name:     "empty container",
			wantList: []string{},
		},
		{
			name:     "wanted list keeps its order and missing names",
			data:     data,
			want:     []string{" us ", "", "cn", "  ", "missing"},
			wantList: []string{"US", "CN", "MISSING"},
		},
		{
			name:     "blank wanted list is ignored",
			data:     data,
			want:     []string{"", "  "},
			wantList: []string{"CN", "DE", "JP", "US"},
		},
		{
			name:     "wanted list without excluded names",
			data:     data,
			want:     []string{"us", "cn", "jp"},
			exclude:  []string{" Cn ", ""},
			wantList: []string{"US", "JP"},
		},
		{
			name:     "wanted list fully excluded",
			data:     data,
			want:     []string{"us", "cn"},
			exclude:  []string{"cn", "us"},
			wantList: []string{},
		},
		{
			name:      "wanted list takes priority over overwrite list",
			data:      data,
			want:      []string{"jp", "cn"},
			overwrite: []string{"cn", "us"},
			wantList:  []string{"JP", "CN"},
		},
		{
			name:     "excluded list",
			data:     data,
			exclude:  []string{" jp ", "", "missing", "us"},
			wantList: []string{"CN", "DE"},
		},
		{
			name:      "overwrite list is appended in its order",
			data:      data,
			overwrite: []string{" us ", "", "cn"},
			wantList:  []string{"DE", "JP", "US", "CN"},
		},
		{
			name:      "overwrite list keeps missing names",
			data:      data,
			overwrite: []string{"missing"},
			wantList:  []string{"CN", "DE", "JP", "US", "MISSING"},
		},
		{
			name:      "overwrite list without excluded names",
			data:      data,
			overwrite: []string{"us", "cn"},
			exclude:   []string{"us", "de"},
			wantList:  []string{"JP", "CN"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{
				Want:      tt.want,
				Overwrite: tt.overwrite,
				Exclude:   tt.exclude,
			}

			got := g.filterAndSortList(newTestContainer(t, tt.data))
			if got == nil {
				t.Fatal("got nil list, want non-nil list")
			}
			if len(got) != len(tt.wantList) {
				t.Fatalf("got %d names %v, want %d names %v", len(got), got, len(tt.wantList), tt.wantList)
			}
			if !slices.Equal(got, tt.wantList) {
				t.Fatalf("got %v, want %v", got, tt.wantList)
			}
		})
	}
}

func TestGeoLite2CountryMMDBOut_MarshalData(t *testing.T) {
	const sourceURI = "source.mmdb"

	geoInfo := geoip2.Country{
		Continent: geoip2.Continent{Names: testNames("continent"), Code: "AS", GeoNameID: 11},
		Country: geoip2.CountryRecord{
			Names:             testNames("country"),
			ISOCode:           "source code is not used",
			GeoNameID:         22,
			IsInEuropeanUnion: true,
		},
	}
	geoInfoNoContinent := geoInfo
	geoInfoNoContinent.Continent = geoip2.Continent{Names: testNames("continent"), GeoNameID: 11}

	dbipInfo := dbipCountry{
		Continent: dbipContinent{
			Continent: geoip2.Continent{Code: "AS", GeoNameID: 11},
			Names:     testDBIPNames("continent"),
		},
		Country: dbipCountryRecord{
			CountryRecord: geoip2.CountryRecord{
				ISOCode:           "source code is not used",
				GeoNameID:         22,
				IsInEuropeanUnion: true,
			},
			Names: testDBIPNames("country"),
		},
	}
	dbipInfoNoContinent := dbipInfo
	dbipInfoNoContinent.Continent = dbipContinent{
		Continent: geoip2.Continent{GeoNameID: 11},
		Names:     testDBIPNames("continent"),
	}

	ipinfoInfo := ipInfoLite{
		ASN:           "AS1",
		ASName:        "as name",
		ASDomain:      "as.example.com",
		Continent:     "Asia",
		ContinentCode: "AS",
		Country:       "China",
		CountryCode:   "source code is not used",
	}

	wantContinent := func(languages []string) map[string]any {
		return map[string]any{
			"names":      wantTestNames(languages, "continent"),
			"code":       "AS",
			"geoname_id": uint64(11),
		}
	}
	wantCountry := func(languages []string) map[string]any {
		return map[string]any{
			"names":                wantTestNames(languages, "country"),
			"iso_code":             "CN",
			"geoname_id":           uint64(22),
			"is_in_european_union": true,
		}
	}

	// networks returns the wanted networks of the default CIDRs with the given record.
	networks := func(record map[string]any) map[string]any {
		return map[string]any{
			"1.0.0.0/24": record,
			"1.0.2.0/23": record,
			"2400::/32":  record,
		}
	}

	tests := []struct {
		name       string
		iType      string
		sourceURI  string
		extraInfo  map[string]any
		onlyIPType lib.IPType
		cidrs      []string // nil means the default CIDRs
		want       map[string]any
		wantErr    string
	}{
		// Without source MMDB
		{
			name:  "maxmind/no source",
			iType: TypeGeoLite2CountryMMDBOut,
			want:  networks(wantGeoRecord("CN")),
		},
		{
			name:  "dbip/no source",
			iType: TypeDBIPCountryMMDBOut,
			want:  networks(wantGeoRecord("CN")),
		},
		{
			name:  "ipinfo/no source",
			iType: TypeIPInfoCountryMMDBOut,
			want:  networks(wantIPInfoRecord("CN")),
		},
		{
			name:    "unsupported type/no source",
			iType:   "unknown",
			wantErr: lib.ErrNotSupportedFormat.Error(),
		},
		{
			name:      "blank source URI is treated as no source",
			iType:     TypeGeoLite2CountryMMDBOut,
			sourceURI: "  ",
			extraInfo: map[string]any{"CN": geoInfo},
			want:      networks(wantGeoRecord("CN")),
		},

		// With source MMDB
		{
			name:      "maxmind/extra info with continent",
			iType:     TypeGeoLite2CountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": geoInfo},
			want: networks(map[string]any{
				"continent": wantContinent(testGeoLite2Languages),
				"country":   wantCountry(testGeoLite2Languages),
			}),
		},
		{
			name:      "maxmind/extra info without continent",
			iType:     TypeGeoLite2CountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": geoInfoNoContinent},
			want: networks(map[string]any{
				"country": wantCountry(testGeoLite2Languages),
			}),
		},
		{
			name:      "maxmind/extra info not found",
			iType:     TypeGeoLite2CountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"US": geoInfo},
			want:      networks(wantGeoRecord("CN")),
		},
		{
			name:      "maxmind/nil extra info",
			iType:     TypeGeoLite2CountryMMDBOut,
			sourceURI: sourceURI,
			want:      networks(wantGeoRecord("CN")),
		},
		{
			name:      "maxmind/extra info of another format",
			iType:     TypeGeoLite2CountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": dbipInfo},
			want:      networks(wantGeoRecord("CN")),
		},
		{
			name:      "dbip/extra info with continent",
			iType:     TypeDBIPCountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": dbipInfo},
			want: networks(map[string]any{
				"continent": wantContinent(testDBIPLanguages),
				"country":   wantCountry(testDBIPLanguages),
			}),
		},
		{
			name:      "dbip/extra info without continent",
			iType:     TypeDBIPCountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": dbipInfoNoContinent},
			want: networks(map[string]any{
				"country": wantCountry(testDBIPLanguages),
			}),
		},
		{
			name:      "dbip/extra info not found",
			iType:     TypeDBIPCountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"US": dbipInfo},
			want:      networks(wantGeoRecord("CN")),
		},
		{
			name:      "dbip/extra info of another format",
			iType:     TypeDBIPCountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": geoInfo},
			want:      networks(wantGeoRecord("CN")),
		},
		{
			name:      "ipinfo/extra info",
			iType:     TypeIPInfoCountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": ipinfoInfo},
			want: networks(map[string]any{
				"as_domain":      "as.example.com",
				"as_name":        "as name",
				"asn":            "AS1",
				"continent":      "Asia",
				"continent_code": "AS",
				"country":        "China",
				"country_code":   "CN",
			}),
		},
		{
			name:      "ipinfo/extra info not found",
			iType:     TypeIPInfoCountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"US": ipinfoInfo},
			want:      networks(wantIPInfoRecord("CN")),
		},
		{
			name:      "ipinfo/extra info of another format",
			iType:     TypeIPInfoCountryMMDBOut,
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": geoInfo},
			want:      networks(wantIPInfoRecord("CN")),
		},
		{
			name:      "unsupported type/with source",
			iType:     "unknown",
			sourceURI: sourceURI,
			extraInfo: map[string]any{"CN": geoInfo},
			wantErr:   lib.ErrNotSupportedFormat.Error(),
		},

		// IP types
		{
			name:       "only IPv4",
			iType:      TypeGeoLite2CountryMMDBOut,
			onlyIPType: lib.IPv4,
			want: map[string]any{
				"1.0.0.0/24": wantGeoRecord("CN"),
				"1.0.2.0/23": wantGeoRecord("CN"),
			},
		},
		{
			name:       "only IPv6",
			iType:      TypeIPInfoCountryMMDBOut,
			onlyIPType: lib.IPv6,
			want: map[string]any{
				"2400::/32": wantIPInfoRecord("CN"),
			},
		},
		{
			name:  "CIDRs are merged",
			iType: TypeGeoLite2CountryMMDBOut,
			cidrs: []string{"1.0.0.0/25", "1.0.0.128/25", "1.0.0.64/26", "2400::/33", "2400:0:8000::/33"},
			want: map[string]any{
				"1.0.0.0/24": wantGeoRecord("CN"),
				"2400::/32":  wantGeoRecord("CN"),
			},
		},
		{
			name:    "entry without prefix",
			iType:   TypeGeoLite2CountryMMDBOut,
			cidrs:   []string{},
			wantErr: "entry CN has no prefix",
		},
		{
			name:       "entry without prefix of the wanted IP type",
			iType:      TypeGeoLite2CountryMMDBOut,
			onlyIPType: lib.IPv6,
			cidrs:      []string{"1.0.0.0/24"},
			wantErr:    "entry CN has no prefix",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{
				Type:          tt.iType,
				Action:        lib.ActionOutput,
				OnlyIPType:    tt.onlyIPType,
				SourceMMDBURI: tt.sourceURI,
			}
			cidrs := tt.cidrs
			if cidrs == nil {
				cidrs = []string{"1.0.0.0/24", "1.0.2.0/23", "2400::/32"}
			}

			writer := newTestTree(t)
			err := g.marshalData(writer, newTestEntry(t, "CN", cidrs...), tt.extraInfo)
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				return
			}

			assertMMDBRecords(t, readTestTree(t, writer), tt.want)
		})
	}
}

func TestGeoLite2CountryMMDBOut_MarshalData_InsertError(t *testing.T) {
	// Reserved networks are rejected by a writer with default options.
	writer, err := mmdbwriter.New(mmdbwriter.Options{DatabaseType: "Test"})
	if err != nil {
		t.Fatalf("mmdbwriter.New: %v", err)
	}

	g := &geolite2_country_mmdb_out{Type: TypeGeoLite2CountryMMDBOut}
	err = g.marshalData(writer, newTestEntry(t, "PRIVATE", "10.0.0.0/8"), nil)
	assertErr(t, err, "reserved network")
}

func TestGeoLite2CountryMMDBOut_WriteFile(t *testing.T) {
	newTree := func(t *testing.T) *mmdbwriter.Tree {
		t.Helper()

		writer := newTestTree(t)
		g := &geolite2_country_mmdb_out{Type: TypeGeoLite2CountryMMDBOut}
		if err := g.marshalData(writer, newTestEntry(t, "CN", "1.0.0.0/24", "2400::/32"), nil); err != nil {
			t.Fatalf("marshalData: %v", err)
		}
		return writer
	}
	want := map[string]any{
		"1.0.0.0/24": wantGeoRecord("CN"),
		"2400::/32":  wantGeoRecord("CN"),
	}

	t.Run("creates missing directories", func(t *testing.T) {
		g := &geolite2_country_mmdb_out{OutputDir: filepath.Join(t.TempDir(), "a", "b")}
		if err := g.writeFile("out.mmdb", newTree(t)); err != nil {
			t.Fatal(err)
		}

		_, got := readMMDB(t, filepath.Join(g.OutputDir, "out.mmdb"))
		assertMMDBRecords(t, got, want)
	})

	t.Run("truncates existing file", func(t *testing.T) {
		path := writeTestFile(t, "out.mmdb", make([]byte, 1<<20))
		g := &geolite2_country_mmdb_out{OutputDir: filepath.Dir(path)}
		if err := g.writeFile("out.mmdb", newTree(t)); err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() >= 1<<20 {
			t.Fatalf("got file size %d, want the existing file to be truncated", info.Size())
		}
		_, got := readMMDB(t, path)
		assertMMDBRecords(t, got, want)
	})

	t.Run("output directory is a file", func(t *testing.T) {
		g := &geolite2_country_mmdb_out{OutputDir: writeTestFile(t, "file", nil)}
		if err := g.writeFile("out.mmdb", newTree(t)); err == nil {
			t.Fatal("got nil error, want error")
		}
	})

	t.Run("output file is a directory", func(t *testing.T) {
		g := &geolite2_country_mmdb_out{OutputDir: t.TempDir()}
		if err := os.Mkdir(filepath.Join(g.OutputDir, "out.mmdb"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := g.writeFile("out.mmdb", newTree(t)); err == nil {
			t.Fatal("got nil error, want error")
		}
	})

	t.Run("write failure", func(t *testing.T) {
		// Writing to /dev/full always fails with "no space left on device".
		if info, err := os.Stat("/dev/full"); err != nil || info.Mode()&os.ModeCharDevice == 0 {
			t.Skip("/dev/full is not available")
		}

		g := &geolite2_country_mmdb_out{OutputDir: "/dev"}
		if err := g.writeFile("full", newTree(t)); err == nil {
			t.Fatal("got nil error, want error")
		}
	})
}
