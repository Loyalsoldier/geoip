package maxmind

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/geoip2-golang/v2"
)

// testGeoSourceRecords returns the records of a source MMDB database
// in MaxMind GeoLite2 country and DB-IP country lite formats.
func testGeoSourceRecords() []mmdbRecord {
	return []mmdbRecord{
		{"1.0.0.0/24", mmdbtype.Map{
			"continent": mmdbtype.Map{
				"code":       mmdbtype.String("AS"),
				"geoname_id": mmdbtype.Uint32(6255147),
				"names": mmdbtype.Map{
					"en":    mmdbtype.String("Asia"),
					"zh-CN": mmdbtype.String("亚洲"),
					"fa":    mmdbtype.String("آسیا"),
					"ko":    mmdbtype.String("아시아"),
				},
			},
			"country": mmdbtype.Map{
				"iso_code":   mmdbtype.String("CN"),
				"geoname_id": mmdbtype.Uint32(1814991),
				"names": mmdbtype.Map{
					"en":    mmdbtype.String("China"),
					"zh-CN": mmdbtype.String("中国"),
					"fa":    mmdbtype.String("چین"),
					"ko":    mmdbtype.String("중국"),
				},
			},
		}},
		{"2.0.0.0/24", mmdbtype.Map{
			"registered_country": mmdbtype.Map{
				"iso_code":   mmdbtype.String("US"),
				"geoname_id": mmdbtype.Uint32(6252001),
				"names": mmdbtype.Map{
					"en": mmdbtype.String("United States"),
					"ko": mmdbtype.String("미국"),
				},
			},
		}},
		{"3.0.0.0/24", mmdbtype.Map{
			"continent": mmdbtype.Map{
				"code":       mmdbtype.String("EU"),
				"geoname_id": mmdbtype.Uint32(6255148),
				"names": mmdbtype.Map{
					"en": mmdbtype.String("Europe"),
				},
			},
			"represented_country": mmdbtype.Map{
				"iso_code":             mmdbtype.String("DE"),
				"geoname_id":           mmdbtype.Uint32(2921044),
				"is_in_european_union": mmdbtype.Bool(true),
				"type":                 mmdbtype.String("military"),
				"names": mmdbtype.Map{
					"en": mmdbtype.String("Germany"),
					"fa": mmdbtype.String("آلمان"),
				},
			},
		}},
		// Country code is trimmed and upper-cased when used as the key
		{"4.0.0.0/24", geoCountry("country", " jp ")},
		// Only the first record of a country is kept
		{"5.0.0.0/24", mmdbtype.Map{
			"country": mmdbtype.Map{
				"iso_code": mmdbtype.String("CN"),
				"names":    mmdbtype.Map{"en": mmdbtype.String("Duplicated")},
			},
		}},
		{"6.0.0.0/24", mmdbtype.Map{
			"registered_country": mmdbtype.Map{
				"iso_code": mmdbtype.String("US"),
				"names":    mmdbtype.Map{"en": mmdbtype.String("Duplicated")},
			},
		}},
		{"7.0.0.0/24", mmdbtype.Map{
			"represented_country": mmdbtype.Map{
				"iso_code": mmdbtype.String("DE"),
				"names":    mmdbtype.Map{"en": mmdbtype.String("Duplicated")},
			},
		}},
		// Records without any country code are skipped
		{"8.0.0.0/24", mmdbtype.Map{
			"continent": mmdbtype.Map{"code": mmdbtype.String("OC")},
		}},
	}
}

// testIPInfoSourceRecords returns the records of a source MMDB database in IPInfo lite format.
func testIPInfoSourceRecords() []mmdbRecord {
	return []mmdbRecord{
		{"1.0.0.0/24", mmdbtype.Map{
			"asn":            mmdbtype.String("AS4134"),
			"as_name":        mmdbtype.String("Example Net"),
			"as_domain":      mmdbtype.String("example.com"),
			"continent":      mmdbtype.String("Asia"),
			"continent_code": mmdbtype.String("AS"),
			"country":        mmdbtype.String("China"),
			"country_code":   mmdbtype.String(" cn "),
		}},
		{"2.0.0.0/24", mmdbtype.Map{
			"country":      mmdbtype.String("United States"),
			"country_code": mmdbtype.String("US"),
		}},
		// Only the first record of a country is kept
		{"3.0.0.0/24", mmdbtype.Map{
			"country":      mmdbtype.String("Duplicated"),
			"country_code": mmdbtype.String("CN"),
		}},
	}
}

func wantGeoLite2ExtraInfo() map[string]any {
	return map[string]any{
		"CN": geoip2.Country{
			Continent: geoip2.Continent{
				Names:     geoip2.Names{English: "Asia", SimplifiedChinese: "亚洲"},
				Code:      "AS",
				GeoNameID: 6255147,
			},
			Country: geoip2.CountryRecord{
				Names:     geoip2.Names{English: "China", SimplifiedChinese: "中国"},
				ISOCode:   "CN",
				GeoNameID: 1814991,
			},
		},
		"US": geoip2.Country{
			Country: geoip2.CountryRecord{
				Names:     geoip2.Names{English: "United States"},
				ISOCode:   "US",
				GeoNameID: 6252001,
			},
		},
		"DE": geoip2.Country{
			Continent: geoip2.Continent{
				Names:     geoip2.Names{English: "Europe"},
				Code:      "EU",
				GeoNameID: 6255148,
			},
			Country: geoip2.CountryRecord{
				Names:             geoip2.Names{English: "Germany"},
				ISOCode:           "DE",
				GeoNameID:         2921044,
				IsInEuropeanUnion: true,
			},
		},
		"JP": geoip2.Country{
			Country: geoip2.CountryRecord{ISOCode: " jp "},
		},
	}
}

// wantDBIPExtraInfo returns the extra info currently extracted from testGeoSourceRecords
// for DB-IP format.
//
// NOTE: The dbip* types embed geoip2 types, whose UnmarshalMaxMindDB methods are
// promoted to the dbip* types. As a result the decoder only fills the embedded
// geoip2 fields: the outer `Names` fields (including Persian and Korean names) are
// left empty, and the names of a represented country are dropped. The expectations
// below pin this current behavior and should be updated once it is fixed.
func wantDBIPExtraInfo() map[string]any {
	return map[string]any{
		"CN": dbipCountry{
			Continent: dbipContinent{
				Continent: geoip2.Continent{
					Names:     geoip2.Names{English: "Asia", SimplifiedChinese: "亚洲"},
					Code:      "AS",
					GeoNameID: 6255147,
				},
			},
			Country: dbipCountryRecord{
				CountryRecord: geoip2.CountryRecord{
					Names:     geoip2.Names{English: "China", SimplifiedChinese: "中国"},
					ISOCode:   "CN",
					GeoNameID: 1814991,
				},
			},
		},
		"US": dbipCountry{
			Country: dbipCountryRecord{
				CountryRecord: geoip2.CountryRecord{
					Names:     geoip2.Names{English: "United States"},
					ISOCode:   "US",
					GeoNameID: 6252001,
				},
			},
		},
		"DE": dbipCountry{
			Continent: dbipContinent{
				Continent: geoip2.Continent{
					Names:     geoip2.Names{English: "Europe"},
					Code:      "EU",
					GeoNameID: 6255148,
				},
			},
			Country: dbipCountryRecord{
				CountryRecord: geoip2.CountryRecord{
					ISOCode:           "DE",
					GeoNameID:         2921044,
					IsInEuropeanUnion: true,
				},
			},
		},
		"JP": dbipCountry{
			Country: dbipCountryRecord{
				CountryRecord: geoip2.CountryRecord{ISOCode: " jp "},
			},
		},
	}
}

func wantIPInfoExtraInfo() map[string]any {
	return map[string]any{
		"CN": ipInfoLite{
			Continent:     "Asia",
			ContinentCode: "AS",
			Country:       "China",
			CountryCode:   " cn ",
		},
		"US": ipInfoLite{
			Country:     "United States",
			CountryCode: "US",
		},
	}
}

func TestNewMMDBOut(t *testing.T) {
	type constructor func(lib.Action, ...lib.OutputOption) (lib.OutputConverter, error)

	formats := []struct {
		name       string
		new        constructor
		iType      string
		desc       string
		defaultDir string
	}{
		{"maxmind", NewGeoLite2CountryMMDBOut, TypeGeoLite2CountryMMDBOut, DescGeoLite2CountryMMDBOut, defaultMaxmindOutputDir},
		{"dbip", NewDBIPCountryMMDBOut, TypeDBIPCountryMMDBOut, DescDBIPCountryMMDBOut, defaultDBIPOutputDir},
		{"ipinfo", NewIPInfoCountryMMDBOut, TypeIPInfoCountryMMDBOut, DescIPInfoCountryMMDBOut, defaultIPInfoOutputDir},
	}

	tests := []struct {
		name string
		opts []lib.OutputOption
		// want only holds the fields set by options. Empty OutputName
		// and OutputDir mean the default ones of the format.
		want geolite2_country_mmdb_out
	}{
		{
			name: "defaults",
		},
		{
			name: "nil option is ignored",
			opts: []lib.OutputOption{nil},
		},
		{
			name: "blank name and dir fall back to defaults",
			opts: []lib.OutputOption{WithOutputName("  "), WithOutputDir("  ")},
		},
		{
			name: "blank dir resets a customized dir",
			opts: []lib.OutputOption{WithOutputDir("./custom"), WithOutputDir("")},
		},
		{
			name: "all options",
			opts: []lib.OutputOption{
				WithOutputName(" my.mmdb "),
				WithOutputDir(" ./custom "),
				WithOutputWantedList([]string{"cn", " us "}),
				WithOverwriteList([]string{"jp"}),
				WithOutputExcludedList([]string{"de"}),
				WithOutputOnlyIPType(lib.IPv4),
				WithSourceMMDBURI(" ./source.mmdb "),
			},
			want: geolite2_country_mmdb_out{
				OutputName:    "my.mmdb",
				OutputDir:     "./custom",
				Want:          []string{"cn", " us "},
				Overwrite:     []string{"jp"},
				Exclude:       []string{"de"},
				OnlyIPType:    lib.IPv4,
				SourceMMDBURI: "./source.mmdb",
			},
		},
	}

	for _, format := range formats {
		for _, tt := range tests {
			t.Run(format.name+"/"+tt.name, func(t *testing.T) {
				converter, err := format.new(lib.ActionOutput, tt.opts...)
				if err != nil {
					t.Fatal(err)
				}

				want := tt.want
				want.Type = format.iType
				want.Action = lib.ActionOutput
				want.Description = format.desc
				if want.OutputName == "" {
					want.OutputName = defaultGeoLite2CountryMMDBOutputName
				}
				if want.OutputDir == "" {
					want.OutputDir = format.defaultDir
				}
				if !reflect.DeepEqual(converter, &want) {
					t.Fatalf("got %+v, want %+v", converter, &want)
				}

				if got := converter.GetType(); got != format.iType {
					t.Errorf("GetType() = %q, want %q", got, format.iType)
				}
				if got := converter.GetAction(); got != lib.ActionOutput {
					t.Errorf("GetAction() = %q, want %q", got, lib.ActionOutput)
				}
				if got := converter.GetDescription(); got != format.desc {
					t.Errorf("GetDescription() = %q, want %q", got, format.desc)
				}
			})
		}
	}
}

func TestNewMMDBOutFromBytes(t *testing.T) {
	type constructor func(lib.Action, []byte) (lib.OutputConverter, error)

	formats := []struct {
		name       string
		new        constructor
		iType      string
		desc       string
		defaultDir string
	}{
		{"maxmind", NewGeoLite2CountryMMDBOutFromBytes, TypeGeoLite2CountryMMDBOut, DescGeoLite2CountryMMDBOut, defaultMaxmindOutputDir},
		{"dbip", NewDBIPCountryMMDBOutFromBytes, TypeDBIPCountryMMDBOut, DescDBIPCountryMMDBOut, defaultDBIPOutputDir},
		{"ipinfo", NewIPInfoCountryMMDBOutFromBytes, TypeIPInfoCountryMMDBOut, DescIPInfoCountryMMDBOut, defaultIPInfoOutputDir},
	}

	tests := []struct {
		name string
		data string
		// want only holds the fields set by the config. Empty OutputName
		// and OutputDir mean the default ones of the format.
		want    geolite2_country_mmdb_out
		wantErr bool
	}{
		{
			name: "no data",
		},
		{
			name: "empty object",
			data: `{}`,
		},
		{
			name: "blank name and dir fall back to defaults",
			data: `{"outputName": "  ", "outputDir": "  "}`,
		},
		{
			name: "all fields",
			data: `{
				"outputName": " my.mmdb ",
				"outputDir": " ./custom ",
				"wantedList": ["cn", " us "],
				"overwriteList": ["jp"],
				"excludedList": ["de"],
				"onlyIPType": "ipv6",
				"sourceMMDBURI": " ./source.mmdb "
			}`,
			want: geolite2_country_mmdb_out{
				OutputName:    "my.mmdb",
				OutputDir:     "./custom",
				Want:          []string{"cn", " us "},
				Overwrite:     []string{"jp"},
				Exclude:       []string{"de"},
				OnlyIPType:    lib.IPv6,
				SourceMMDBURI: "./source.mmdb",
			},
		},
		{
			name:    "malformed JSON",
			data:    `{"outputName": `,
			wantErr: true,
		},
		{
			name:    "wrong field type",
			data:    `{"wantedList": "cn"}`,
			wantErr: true,
		},
	}

	for _, format := range formats {
		for _, tt := range tests {
			t.Run(format.name+"/"+tt.name, func(t *testing.T) {
				converter, err := format.new(lib.ActionOutput, []byte(tt.data))
				if tt.wantErr {
					assertErr(t, err, "[type "+format.iType+" | action output]")
					if converter != nil {
						t.Fatalf("got converter %+v, want nil", converter)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}

				want := tt.want
				want.Type = format.iType
				want.Action = lib.ActionOutput
				want.Description = format.desc
				if want.OutputName == "" {
					want.OutputName = defaultGeoLite2CountryMMDBOutputName
				}
				if want.OutputDir == "" {
					want.OutputDir = format.defaultDir
				}
				if !reflect.DeepEqual(converter, &want) {
					t.Fatalf("got %+v, want %+v", converter, &want)
				}
			})
		}
	}
}

func TestGetDefaultMMDBOutputDir(t *testing.T) {
	tests := []struct {
		iType string
		want  string
	}{
		{TypeGeoLite2CountryMMDBOut, filepath.Join("output", "maxmind")},
		{TypeDBIPCountryMMDBOut, filepath.Join("output", "db-ip")},
		{TypeIPInfoCountryMMDBOut, filepath.Join("output", "ipinfo")},
		{"unknown", filepath.Join("output", "maxmind")},
		{"", filepath.Join("output", "maxmind")},
	}

	for _, tt := range tests {
		t.Run("type "+tt.iType, func(t *testing.T) {
			if got := getDefaultMMDBOutputDir(tt.iType); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDBIPTypes_HasData(t *testing.T) {
	names := dbipLanguageNames{Korean: "한국"}

	tests := []struct {
		name  string
		value interface{ HasData() bool }
		want  bool
	}{
		{"names/zero", dbipLanguageNames{}, false},
		{"names/embedded name", dbipLanguageNames{Names: geoip2.Names{English: "Korea"}}, true},
		{"names/persian", dbipLanguageNames{Persian: "کره"}, true},
		{"names/korean", names, true},

		{"continent/zero", dbipContinent{}, false},
		{"continent/code", dbipContinent{Continent: geoip2.Continent{Code: "AS"}}, true},
		{"continent/names", dbipContinent{Names: names}, true},

		{"country record/zero", dbipCountryRecord{}, false},
		{"country record/ISO code", dbipCountryRecord{CountryRecord: geoip2.CountryRecord{ISOCode: "KR"}}, true},
		{"country record/names", dbipCountryRecord{Names: names}, true},

		{"represented country/zero", dbipRepresentedCountry{}, false},
		{"represented country/type", dbipRepresentedCountry{RepresentedCountry: geoip2.RepresentedCountry{Type: "military"}}, true},
		{"represented country/names", dbipRepresentedCountry{Names: names}, true},

		{"country/zero", dbipCountry{}, false},
		{"country/continent", dbipCountry{Continent: dbipContinent{Names: names}}, true},
		{"country/represented country", dbipCountry{RepresentedCountry: dbipRepresentedCountry{Names: names}}, true},
		{"country/country", dbipCountry{Country: dbipCountryRecord{Names: names}}, true},
		{"country/registered country", dbipCountry{RegisteredCountry: dbipCountryRecord{Names: names}}, true},
		{"country/traits", dbipCountry{Traits: geoip2.CountryTraits{IsAnycast: true}}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.value.HasData(); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// assertExtraInfo compares both the length and the exact content of extra info.
func assertExtraInfo(t *testing.T, got, want map[string]any) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("got %d items %+v, want %d items %+v", len(got), got, len(want), want)
	}
	if want == nil && got != nil {
		t.Fatalf("got %+v, want nil", got)
	}
	for name, wantInfo := range want {
		gotInfo, found := got[name]
		if !found {
			t.Fatalf("extra info of %s not found in %+v", name, got)
		}
		if !reflect.DeepEqual(gotInfo, wantInfo) {
			t.Fatalf("%s: got %#v, want %#v", name, gotInfo, wantInfo)
		}
	}
}

func TestGeoLite2CountryMMDBOut_GetExtraInfo(t *testing.T) {
	tests := []struct {
		name    string
		iType   string
		records []mmdbRecord
		want    map[string]any
		wantErr string
	}{
		{
			name:    "maxmind",
			iType:   TypeGeoLite2CountryMMDBOut,
			records: testGeoSourceRecords(),
			want:    wantGeoLite2ExtraInfo(),
		},
		{
			name:    "dbip",
			iType:   TypeDBIPCountryMMDBOut,
			records: testGeoSourceRecords(),
			want:    wantDBIPExtraInfo(),
		},
		{
			name:    "ipinfo",
			iType:   TypeIPInfoCountryMMDBOut,
			records: testIPInfoSourceRecords(),
			want:    wantIPInfoExtraInfo(),
		},
		{
			name:    "maxmind/malformed record",
			iType:   TypeGeoLite2CountryMMDBOut,
			records: []mmdbRecord{{"1.0.0.0/24", mmdbtype.Map{"country": mmdbtype.String("CN")}}},
			wantErr: "country",
		},
		{
			name:    "dbip/malformed record",
			iType:   TypeDBIPCountryMMDBOut,
			records: []mmdbRecord{{"1.0.0.0/24", mmdbtype.Map{"country": mmdbtype.String("CN")}}},
			wantErr: "country",
		},
		{
			name:    "ipinfo/malformed record",
			iType:   TypeIPInfoCountryMMDBOut,
			records: []mmdbRecord{{"1.0.0.0/24", mmdbtype.Map{"country_code": mmdbtype.Map{}}}},
			wantErr: "country_code",
		},
		{
			name:    "maxmind/no country code in any record",
			iType:   TypeGeoLite2CountryMMDBOut,
			records: []mmdbRecord{{"1.0.0.0/24", mmdbtype.Map{"continent": mmdbtype.Map{"code": mmdbtype.String("AS")}}}},
			wantErr: "no extra info found in the source MMDB file",
		},
		{
			name:    "dbip/no country code in any record",
			iType:   TypeDBIPCountryMMDBOut,
			records: []mmdbRecord{{"1.0.0.0/24", geoCountry("country", "  ")}},
			wantErr: "no extra info found in the source MMDB file",
		},
		{
			name:    "ipinfo/no record",
			iType:   TypeIPInfoCountryMMDBOut,
			records: []mmdbRecord{},
			wantErr: "no extra info found in the source MMDB file",
		},
		{
			name:    "unsupported type",
			iType:   "unknown",
			records: testGeoSourceRecords(),
			wantErr: lib.ErrNotSupportedFormat.Error(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{
				Type:          tt.iType,
				SourceMMDBURI: writeTestFile(t, "source.mmdb", buildMMDB(t, "Test", tt.records)),
			}

			got, err := g.GetExtraInfo()
			assertErr(t, err, tt.wantErr)
			assertExtraInfo(t, got, tt.want)
		})
	}
}

func TestGeoLite2CountryMMDBOut_GetExtraInfo_Source(t *testing.T) {
	content := buildMMDB(t, "Test", testIPInfoSourceRecords())
	srv := newTestServer(t, map[string][]byte{
		"/source.mmdb":  content,
		"/invalid.mmdb": []byte("not a MMDB database"),
	})

	tests := []struct {
		name    string
		uri     string
		want    map[string]any
		wantErr string
	}{
		{
			name: "empty URI",
			uri:  "",
		},
		{
			name: "blank URI",
			uri:  "  ",
		},
		{
			name: "local file",
			uri:  writeTestFile(t, "source.mmdb", content),
			want: wantIPInfoExtraInfo(),
		},
		{
			name: "remote file",
			uri:  srv.URL + "/source.mmdb",
			want: wantIPInfoExtraInfo(),
		},
		{
			name: "remote file with upper case scheme",
			uri:  strings.Replace(srv.URL, "http://", "HTTP://", 1) + "/source.mmdb",
			want: wantIPInfoExtraInfo(),
		},
		{
			name:    "local file not found",
			uri:     filepath.Join(t.TempDir(), "missing.mmdb"),
			wantErr: "missing.mmdb",
		},
		{
			name:    "remote file not found",
			uri:     srv.URL + "/missing.mmdb",
			wantErr: "failed to get remote content",
		},
		{
			name:    "invalid local file",
			uri:     writeTestFile(t, "invalid.mmdb", []byte("not a MMDB database")),
			wantErr: "invalid MaxMind DB",
		},
		{
			name:    "invalid remote file",
			uri:     srv.URL + "/invalid.mmdb",
			wantErr: "invalid MaxMind DB",
		},
		{
			name:    "verification failure",
			uri:     writeTestFile(t, "unverified.mmdb", buildMMDB(t, "", testIPInfoSourceRecords())),
			wantErr: "database_type",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{
				Type:          TypeIPInfoCountryMMDBOut,
				SourceMMDBURI: tt.uri,
			}

			got, err := g.GetExtraInfo()
			assertErr(t, err, tt.wantErr)
			assertExtraInfo(t, got, tt.want)
		})
	}
}
