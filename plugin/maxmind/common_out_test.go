package maxmind

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/geoip2-golang/v2"
)

// mmdbOutputConstructors lists the constructors of all the MMDB output formats.
var mmdbOutputConstructors = []struct {
	name       string
	typ        string
	desc       string
	defaultDir string
	newFn      func(lib.Action, ...lib.OutputOption) (lib.OutputConverter, error)
	fromBytes  func(lib.Action, []byte) (lib.OutputConverter, error)
}{
	{"maxmind", TypeGeoLite2CountryMMDBOut, DescGeoLite2CountryMMDBOut, defaultMaxmindOutputDir, NewGeoLite2CountryMMDBOut, NewGeoLite2CountryMMDBOutFromBytes},
	{"dbip", TypeDBIPCountryMMDBOut, DescDBIPCountryMMDBOut, defaultDBIPOutputDir, NewDBIPCountryMMDBOut, NewDBIPCountryMMDBOutFromBytes},
	{"ipinfo", TypeIPInfoCountryMMDBOut, DescIPInfoCountryMMDBOut, defaultIPInfoOutputDir, NewIPInfoCountryMMDBOut, NewIPInfoCountryMMDBOutFromBytes},
}

// sourceGeoIP2Records are the records of a source MMDB file in the schema
// shared by MaxMind and DB-IP country databases. The names in Persian and
// Korean are only available in DB-IP databases.
var sourceGeoIP2Records = []mmdbRecord{
	// The primary country takes precedence over both fallbacks.
	{"1.0.0.0/24", mmdbtype.Map{
		"continent": mmdbtype.Map{
			"names":      mmdbNames(map[string]string{"en": "Asia", "zh-CN": "亚洲", "fa": "آسیا", "ko": "아시아"}),
			"code":       mmdbtype.String("AS"),
			"geoname_id": mmdbtype.Uint32(6255147),
		},
		"country": mmdbtype.Map{
			"names":      mmdbNames(map[string]string{"de": "China", "en": "China", "zh-CN": "中国", "fa": "چین", "ko": "중국"}),
			"iso_code":   mmdbtype.String(" cn "),
			"geoname_id": mmdbtype.Uint32(1814991),
		},
		"registered_country":  mmdbtype.Map{"iso_code": mmdbtype.String("FR")},
		"represented_country": mmdbtype.Map{"iso_code": mmdbtype.String("GB")},
	}},
	// only the first record of a country is used
	{"1.0.1.0/24", mmdbtype.Map{
		"country": mmdbtype.Map{"iso_code": mmdbtype.String("CN"), "geoname_id": mmdbtype.Uint32(1)},
	}},
	// country without continent
	{"2.0.0.0/24", mmdbtype.Map{
		"country": mmdbtype.Map{
			"names": mmdbNames(map[string]string{
				"de": "Deutschland", "en": "Germany", "es": "Alemania", "fr": "Allemagne", "ja": "ドイツ",
				"pt-BR": "Alemanha", "ru": "Германия", "zh-CN": "德国", "fa": "آلمان", "ko": "독일",
			}),
			"iso_code":             mmdbtype.String("DE"),
			"geoname_id":           mmdbtype.Uint32(2921044),
			"is_in_european_union": mmdbtype.Bool(true),
		},
	}},
	// registered country is used when country is absent
	{"3.0.0.0/24", mmdbtype.Map{
		"continent": mmdbtype.Map{
			"names":      mmdbNames(map[string]string{"en": "North America"}),
			"code":       mmdbtype.String("NA"),
			"geoname_id": mmdbtype.Uint32(6255149),
		},
		"registered_country": mmdbtype.Map{
			"names":      mmdbNames(map[string]string{"en": "United States", "ko": "미국"}),
			"iso_code":   mmdbtype.String("us"),
			"geoname_id": mmdbtype.Uint32(6252001),
		},
		"represented_country": mmdbtype.Map{"iso_code": mmdbtype.String("GB")},
	}},
	{"3.0.1.0/24", mmdbtype.Map{
		"registered_country": mmdbtype.Map{"iso_code": mmdbtype.String("US"), "geoname_id": mmdbtype.Uint32(1)},
	}},
	// represented country is used when both country and registered country are absent
	{"4.0.0.0/24", mmdbtype.Map{
		"represented_country": mmdbtype.Map{
			"names":                mmdbNames(map[string]string{"en": "Japan", "ja": "日本", "fa": "ژاپن"}),
			"iso_code":             mmdbtype.String("JP"),
			"type":                 mmdbtype.String("military"),
			"geoname_id":           mmdbtype.Uint32(1861060),
			"is_in_european_union": mmdbtype.Bool(true),
		},
	}},
	{"4.0.1.0/24", mmdbtype.Map{
		"represented_country": mmdbtype.Map{"iso_code": mmdbtype.String("JP"), "geoname_id": mmdbtype.Uint32(1)},
	}},
	// records without any country code are skipped
	{"5.0.0.0/24", mmdbtype.Map{}},
	{"5.0.1.0/24", mmdbtype.Map{
		"continent": mmdbtype.Map{"code": mmdbtype.String("EU")},
		"country":   mmdbtype.Map{"iso_code": mmdbtype.String(" ")},
	}},
	{"2001:db8::/32", mmdbtype.Map{
		"country": mmdbtype.Map{"iso_code": mmdbtype.String("CN"), "geoname_id": mmdbtype.Uint32(1)},
	}},
}

// sourceIPInfoRecords are the records of a source MMDB file in the schema of IPInfo Lite database.
var sourceIPInfoRecords = []mmdbRecord{
	{"1.0.0.0/24", mmdbtype.Map{
		"asn":            mmdbtype.String("AS4134"),
		"as_name":        mmdbtype.String("CHINANET-BACKBONE"),
		"as_domain":      mmdbtype.String("chinatelecom.com.cn"),
		"continent":      mmdbtype.String("Asia"),
		"continent_code": mmdbtype.String("AS"),
		"country":        mmdbtype.String("China"),
		"country_code":   mmdbtype.String(" cn "),
	}},
	// only the first record of a country is used
	{"1.0.1.0/24", mmdbtype.Map{
		"country":      mmdbtype.String("Another China"),
		"country_code": mmdbtype.String("CN"),
	}},
	{"8.8.8.0/24", mmdbtype.Map{
		"asn":          mmdbtype.String("AS15169"),
		"country":      mmdbtype.String("United States"),
		"country_code": mmdbtype.String("US"),
	}},
	// records without country code are skipped
	{"5.0.0.0/24", mmdbtype.Map{"country": mmdbtype.String("Nowhere")}},
	{"5.0.1.0/24", mmdbtype.Map{"country_code": mmdbtype.String("  ")}},
}

func TestDBIPTypesHasData(t *testing.T) {
	names := dbipLanguageNames{Persian: "چین"}

	tests := []struct {
		name string
		data interface{ HasData() bool }
		want bool
	}{
		{"empty language names", dbipLanguageNames{}, false},
		{"language names", names, true},

		{"empty continent", dbipContinent{}, false},
		{"continent with names", dbipContinent{Names: names}, true},
		{"continent with code", dbipContinent{Code: "AS"}, true},
		{"continent with geoname id", dbipContinent{GeoNameID: 1}, true},

		{"empty country record", dbipCountryRecord{}, false},
		{"country record with names", dbipCountryRecord{Names: names}, true},
		{"country record with iso code", dbipCountryRecord{ISOCode: "CN"}, true},
		{"country record with geoname id", dbipCountryRecord{GeoNameID: 1}, true},
		{"country record in european union", dbipCountryRecord{IsInEuropeanUnion: true}, true},

		{"empty represented country", dbipRepresentedCountry{}, false},
		{"represented country with names", dbipRepresentedCountry{Names: names}, true},
		{"represented country with iso code", dbipRepresentedCountry{ISOCode: "CN"}, true},
		{"represented country with type", dbipRepresentedCountry{Type: "military"}, true},
		{"represented country with geoname id", dbipRepresentedCountry{GeoNameID: 1}, true},
		{"represented country in european union", dbipRepresentedCountry{IsInEuropeanUnion: true}, true},

		{"empty country", dbipCountry{}, false},
		{"country with continent", dbipCountry{Continent: dbipContinent{Code: "AS"}}, true},
		{"country with represented country", dbipCountry{RepresentedCountry: dbipRepresentedCountry{ISOCode: "CN"}}, true},
		{"country with country", dbipCountry{Country: dbipCountryRecord{ISOCode: "CN"}}, true},
		{"country with registered country", dbipCountry{RegisteredCountry: dbipCountryRecord{ISOCode: "CN"}}, true},
		{"country with traits", dbipCountry{Traits: geoip2.CountryTraits{IsAnycast: true}}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.data.HasData(); got != tt.want {
				t.Fatalf("HasData() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMMDBOutConstructors(t *testing.T) {
	for _, c := range mmdbOutputConstructors {
		base := geolite2_country_mmdb_out{
			Type:        c.typ,
			Description: c.desc,
			OutputName:  defaultGeoLite2CountryMMDBOutputName,
			OutputDir:   c.defaultDir,
		}
		with := func(action lib.Action, modify func(*geolite2_country_mmdb_out)) *geolite2_country_mmdb_out {
			g := base
			g.Action = action
			if modify != nil {
				modify(&g)
			}
			return &g
		}

		tests := []struct {
			name    string
			create  func() (lib.OutputConverter, error)
			want    *geolite2_country_mmdb_out
			wantErr string
		}{
			{
				name:   "defaults",
				create: func() (lib.OutputConverter, error) { return c.newFn(lib.ActionOutput) },
				want:   with(lib.ActionOutput, nil),
			},
			{
				name:   "nil option is ignored",
				create: func() (lib.OutputConverter, error) { return c.newFn(lib.ActionOutput, nil) },
				want:   with(lib.ActionOutput, nil),
			},
			{
				name: "all options",
				create: func() (lib.OutputConverter, error) {
					return c.newFn(lib.ActionOutput,
						WithOutputName(" custom.mmdb "),
						WithOutputDir(" ./custom "),
						WithOutputWantedList([]string{"cn", "us"}),
						WithOverwriteList([]string{"jp"}),
						WithOutputExcludedList([]string{"de"}),
						WithOutputOnlyIPType(lib.IPv4),
						WithSourceMMDBURI(" ./source.mmdb "),
					)
				},
				want: with(lib.ActionOutput, func(g *geolite2_country_mmdb_out) {
					g.OutputName = "custom.mmdb"
					g.OutputDir = "./custom"
					g.Want = []string{"cn", "us"}
					g.Overwrite = []string{"jp"}
					g.Exclude = []string{"de"}
					g.OnlyIPType = lib.IPv4
					g.SourceMMDBURI = "./source.mmdb"
				}),
			},
			{
				name: "blank name and dir fall back to defaults",
				create: func() (lib.OutputConverter, error) {
					return c.newFn(lib.ActionOutput,
						WithOutputName("custom.mmdb"), WithOutputDir("./custom"),
						WithOutputName("  "), WithOutputDir("  "),
					)
				},
				want: with(lib.ActionOutput, nil),
			},
			{
				name:   "from nil bytes",
				create: func() (lib.OutputConverter, error) { return c.fromBytes(lib.ActionOutput, nil) },
				want:   with(lib.ActionOutput, nil),
			},
			{
				name:   "from empty object",
				create: func() (lib.OutputConverter, error) { return c.fromBytes(lib.ActionOutput, []byte(`{}`)) },
				want:   with(lib.ActionOutput, nil),
			},
			{
				name: "from full config",
				create: func() (lib.OutputConverter, error) {
					return c.fromBytes(lib.ActionOutput, []byte(`{
						"outputName": " custom.mmdb ",
						"outputDir": " ./custom ",
						"wantedList": ["cn", "us"],
						"overwriteList": ["jp"],
						"excludedList": ["de"],
						"onlyIPType": "ipv6",
						"sourceMMDBURI": " https://example.com/source.mmdb "
					}`))
				},
				want: with(lib.ActionOutput, func(g *geolite2_country_mmdb_out) {
					g.OutputName = "custom.mmdb"
					g.OutputDir = "./custom"
					g.Want = []string{"cn", "us"}
					g.Overwrite = []string{"jp"}
					g.Exclude = []string{"de"}
					g.OnlyIPType = lib.IPv6
					g.SourceMMDBURI = "https://example.com/source.mmdb"
				}),
			},
			{
				name:    "from invalid json",
				create:  func() (lib.OutputConverter, error) { return c.fromBytes(lib.ActionOutput, []byte(`{"outputName":`)) },
				wantErr: "[type " + c.typ + " | action output]",
			},
			{
				name: "from json of wrong type",
				create: func() (lib.OutputConverter, error) {
					return c.fromBytes(lib.ActionOutput, []byte(`{"wantedList":"cn"}`))
				},
				wantErr: "[type " + c.typ + " | action output]",
			},
		}

		for _, tt := range tests {
			t.Run(c.name+"/"+tt.name, func(t *testing.T) {
				got, err := tt.create()
				if assertError(t, err, tt.wantErr) {
					if got != nil {
						t.Fatalf("expected nil converter on error, got %+v", got)
					}
					return
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Fatalf("converter mismatch:\n got: %+v\nwant: %+v", got, tt.want)
				}
				if got.GetType() != c.typ || got.GetAction() != lib.ActionOutput || got.GetDescription() != c.desc {
					t.Fatalf("unexpected getters: type %q, action %q, description %q", got.GetType(), got.GetAction(), got.GetDescription())
				}
			})
		}
	}
}

func TestGetDefaultMMDBOutputDir(t *testing.T) {
	tests := []struct {
		typ  string
		want string
	}{
		{TypeGeoLite2CountryMMDBOut, defaultMaxmindOutputDir},
		{TypeDBIPCountryMMDBOut, defaultDBIPOutputDir},
		{TypeIPInfoCountryMMDBOut, defaultIPInfoOutputDir},
		{"unknown", defaultMaxmindOutputDir},
		{"", defaultMaxmindOutputDir},
	}

	for _, tt := range tests {
		t.Run(tt.typ, func(t *testing.T) {
			if got := getDefaultMMDBOutputDir(tt.typ); got != tt.want {
				t.Fatalf("getDefaultMMDBOutputDir(%q) = %q, want %q", tt.typ, got, tt.want)
			}
		})
	}
}

// Extra info expected to be extracted from the source MMDB fixtures.
var (
	wantMaxmindExtraInfo = map[string]any{
		"CN": geoip2.Country{
			Continent: geoip2.Continent{
				Names:     geoip2.Names{English: "Asia", SimplifiedChinese: "亚洲"},
				Code:      "AS",
				GeoNameID: 6255147,
			},
			Country: geoip2.CountryRecord{
				Names:     geoip2.Names{German: "China", English: "China", SimplifiedChinese: "中国"},
				ISOCode:   " cn ",
				GeoNameID: 1814991,
			},
		},
		"DE": geoip2.Country{
			Country: geoip2.CountryRecord{
				Names: geoip2.Names{
					German: "Deutschland", English: "Germany", Spanish: "Alemania", French: "Allemagne", Japanese: "ドイツ",
					BrazilianPortuguese: "Alemanha", Russian: "Германия", SimplifiedChinese: "德国",
				},
				ISOCode:           "DE",
				GeoNameID:         2921044,
				IsInEuropeanUnion: true,
			},
		},
		"US": geoip2.Country{
			Continent: geoip2.Continent{
				Names:     geoip2.Names{English: "North America"},
				Code:      "NA",
				GeoNameID: 6255149,
			},
			Country: geoip2.CountryRecord{
				Names:     geoip2.Names{English: "United States"},
				ISOCode:   "us",
				GeoNameID: 6252001,
			},
		},
		"JP": geoip2.Country{
			Country: geoip2.CountryRecord{
				Names:             geoip2.Names{English: "Japan", Japanese: "日本"},
				ISOCode:           "JP",
				GeoNameID:         1861060,
				IsInEuropeanUnion: true,
			},
		},
	}

	wantDBIPExtraInfo = map[string]any{
		"CN": dbipCountry{
			Continent: dbipContinent{
				Names:     dbipLanguageNames{English: "Asia", SimplifiedChinese: "亚洲", Persian: "آسیا", Korean: "아시아"},
				Code:      "AS",
				GeoNameID: 6255147,
			},
			Country: dbipCountryRecord{
				Names:     dbipLanguageNames{German: "China", English: "China", SimplifiedChinese: "中国", Persian: "چین", Korean: "중국"},
				ISOCode:   " cn ",
				GeoNameID: 1814991,
			},
		},
		"DE": dbipCountry{
			Country: dbipCountryRecord{
				Names: dbipLanguageNames{
					German: "Deutschland", English: "Germany", Spanish: "Alemania", French: "Allemagne", Japanese: "ドイツ",
					BrazilianPortuguese: "Alemanha", Russian: "Германия", SimplifiedChinese: "德国", Persian: "آلمان", Korean: "독일",
				},
				ISOCode:           "DE",
				GeoNameID:         2921044,
				IsInEuropeanUnion: true,
			},
		},
		"US": dbipCountry{
			Continent: dbipContinent{
				Names:     dbipLanguageNames{English: "North America"},
				Code:      "NA",
				GeoNameID: 6255149,
			},
			Country: dbipCountryRecord{
				Names:     dbipLanguageNames{English: "United States", Korean: "미국"},
				ISOCode:   "us",
				GeoNameID: 6252001,
			},
		},
		"JP": dbipCountry{
			Country: dbipCountryRecord{
				Names:             dbipLanguageNames{English: "Japan", Japanese: "日本", Persian: "ژاپن"},
				ISOCode:           "JP",
				GeoNameID:         1861060,
				IsInEuropeanUnion: true,
			},
		},
	}

	wantIPInfoExtraInfo = map[string]any{
		"CN": ipInfoLite{Continent: "Asia", ContinentCode: "AS", Country: "China", CountryCode: " cn "},
		"US": ipInfoLite{Country: "United States", CountryCode: "US"},
	}
)

func TestMMDBOutGetExtraInfo(t *testing.T) {
	geoip2DB := buildMMDB(t, "GeoLite2-Country", sourceGeoIP2Records...)
	ipinfoDB := buildMMDB(t, "IPInfo-Lite", sourceIPInfoRecords...)
	noCountryDB := buildMMDB(t, "GeoLite2-Country",
		mmdbRecord{"5.0.0.0/24", mmdbtype.Map{}},
		mmdbRecord{"5.0.1.0/24", mmdbtype.Map{"continent": mmdbtype.Map{"code": mmdbtype.String("EU")}}},
	)
	noCountryIPInfoDB := buildMMDB(t, "IPInfo-Lite",
		mmdbRecord{"5.0.0.0/24", mmdbtype.Map{"country": mmdbtype.String("Nowhere")}},
		mmdbRecord{"5.0.1.0/24", mmdbtype.Map{"country_code": mmdbtype.String("  ")}},
	)
	badGeoIP2DB := buildMMDB(t, "GeoLite2-Country", mmdbRecord{"1.0.0.0/24", mmdbtype.Map{
		"country": mmdbtype.Map{"iso_code": mmdbtype.Uint32(1)},
	}})
	badIPInfoDB := buildMMDB(t, "IPInfo-Lite", mmdbRecord{"1.0.0.0/24", mmdbtype.Map{
		"country_code": mmdbtype.Uint32(1),
	}})

	tests := []struct {
		name    string
		typ     string
		source  []byte
		want    map[string]any
		wantErr string
	}{
		{name: "maxmind", typ: TypeGeoLite2CountryMMDBOut, source: geoip2DB, want: wantMaxmindExtraInfo},
		{name: "dbip", typ: TypeDBIPCountryMMDBOut, source: geoip2DB, want: wantDBIPExtraInfo},
		{name: "ipinfo", typ: TypeIPInfoCountryMMDBOut, source: ipinfoDB, want: wantIPInfoExtraInfo},

		{name: "maxmind without country", typ: TypeGeoLite2CountryMMDBOut, source: noCountryDB, wantErr: "no extra info found in the source MMDB file"},
		{name: "dbip without country", typ: TypeDBIPCountryMMDBOut, source: noCountryDB, wantErr: "no extra info found in the source MMDB file"},
		{name: "ipinfo without country", typ: TypeIPInfoCountryMMDBOut, source: noCountryIPInfoDB, wantErr: "no extra info found in the source MMDB file"},

		{name: "maxmind record of unexpected schema", typ: TypeGeoLite2CountryMMDBOut, source: badGeoIP2DB, wantErr: "iso_code"},
		{name: "dbip record of unexpected schema", typ: TypeDBIPCountryMMDBOut, source: badGeoIP2DB, wantErr: "iso_code"},
		{name: "ipinfo record of unexpected schema", typ: TypeIPInfoCountryMMDBOut, source: badIPInfoDB, wantErr: "country_code"},

		{name: "unsupported type", typ: "unsupported", source: geoip2DB, wantErr: lib.ErrNotSupportedFormat.Error()},
		{name: "not an MMDB file", typ: TypeGeoLite2CountryMMDBOut, source: []byte("not an MMDB"), wantErr: "invalid MaxMind DB file"},
		{name: "corrupted MMDB file", typ: TypeGeoLite2CountryMMDBOut, source: corruptMMDB(t, geoip2DB), wantErr: "separator"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{Type: tt.typ, SourceMMDBURI: writeTempFile(t, "source.mmdb", tt.source)}
			got, err := g.GetExtraInfo()
			if assertError(t, err, tt.wantErr) {
				if got != nil {
					t.Fatalf("expected nil extra info on error, got %v", got)
				}
				return
			}
			assertExtraInfo(t, got, tt.want)
		})
	}
}

func TestMMDBOutGetExtraInfoURI(t *testing.T) {
	db := buildMMDB(t, "IPInfo-Lite", sourceIPInfoRecords...)
	baseURL := newFileServer(t, map[string][]byte{"/source.mmdb": db})

	tests := []struct {
		name    string
		uri     string
		want    map[string]any
		wantErr string
	}{
		{name: "empty uri", uri: ""},
		{name: "blank uri", uri: "  \t"},
		{name: "local file", uri: writeTempFile(t, "source.mmdb", db), want: wantIPInfoExtraInfo},
		{name: "remote file", uri: baseURL + "/source.mmdb", want: wantIPInfoExtraInfo},
		{name: "remote file with uppercase scheme", uri: strings.Replace(baseURL, "http://", "HTTP://", 1) + "/source.mmdb", want: wantIPInfoExtraInfo},
		{name: "missing local file", uri: missingFile(t), wantErr: "not-exist"},
		{name: "missing remote file", uri: baseURL + "/missing.mmdb", wantErr: "failed to get remote content"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_out{Type: TypeIPInfoCountryMMDBOut, SourceMMDBURI: tt.uri}
			got, err := g.GetExtraInfo()
			if assertError(t, err, tt.wantErr) {
				if got != nil {
					t.Fatalf("expected nil extra info on error, got %v", got)
				}
				return
			}
			assertExtraInfo(t, got, tt.want)
		})
	}
}

func TestMMDBOutGetExtraInfoUnsupportedTypeError(t *testing.T) {
	g := &geolite2_country_mmdb_out{
		Type:          "unsupported",
		SourceMMDBURI: writeTempFile(t, "source.mmdb", buildMMDB(t, "GeoLite2-Country", sourceGeoIP2Records...)),
	}
	if _, err := g.GetExtraInfo(); !errors.Is(err, lib.ErrNotSupportedFormat) {
		t.Fatalf("GetExtraInfo error = %v, want %v", err, lib.ErrNotSupportedFormat)
	}
}

// assertExtraInfo compares both the length and the exact content of extra info.
func assertExtraInfo(t *testing.T, got, want map[string]any) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("extra info length mismatch: got %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for name, wantInfo := range want {
		gotInfo, found := got[name]
		if !found {
			t.Errorf("extra info of %s not found", name)
			continue
		}
		if !reflect.DeepEqual(gotInfo, wantInfo) {
			t.Errorf("extra info of %s mismatch:\n got: %#v\nwant: %#v", name, gotInfo, wantInfo)
		}
	}
}

// The extra info of the last source MMDB file is kept to be used again.
// It must not be taken for the one of another file, or of another output format,
// and must not be affected by what the caller does to the returned one.
func TestMMDBOutGetExtraInfoAgain(t *testing.T) {
	geoip2DB := buildMMDB(t, "GeoLite2-Country", sourceGeoIP2Records...)
	otherDB := buildMMDB(t, "GeoLite2-Country", mmdbRecord{"1.0.0.0/24", mmdbCountry("zz")})
	path := writeTempFile(t, "source.mmdb", geoip2DB)

	extraInfo := func(typ string) map[string]any {
		t.Helper()
		g := &geolite2_country_mmdb_out{Type: typ, SourceMMDBURI: path}
		got, err := g.GetExtraInfo()
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	for range 2 {
		got := extraInfo(TypeGeoLite2CountryMMDBOut)
		assertExtraInfo(t, got, wantMaxmindExtraInfo)

		// The returned extra info belongs to the caller.
		delete(got, "CN")
		got["US"] = "modified"
		got["ZZ"] = "added"
	}

	// The same file for another output format.
	assertExtraInfo(t, extraInfo(TypeDBIPCountryMMDBOut), wantDBIPExtraInfo)
	assertExtraInfo(t, extraInfo(TypeGeoLite2CountryMMDBOut), wantMaxmindExtraInfo)

	// Another file at the same path.
	if err := os.WriteFile(path, otherDB, 0644); err != nil {
		t.Fatal(err)
	}
	got := extraInfo(TypeGeoLite2CountryMMDBOut)
	if len(got) != 1 || got["ZZ"] == nil {
		t.Fatalf("extra info = %v, want the one of ZZ only", got)
	}
	if err := os.WriteFile(path, geoip2DB, 0644); err != nil {
		t.Fatal(err)
	}
	assertExtraInfo(t, extraInfo(TypeGeoLite2CountryMMDBOut), wantMaxmindExtraInfo)

	// A file that is no longer valid fails, even though the path is the same.
	if err := os.WriteFile(path, corruptMMDB(t, geoip2DB), 0644); err != nil {
		t.Fatal(err)
	}
	g := &geolite2_country_mmdb_out{Type: TypeGeoLite2CountryMMDBOut, SourceMMDBURI: path}
	if _, err := g.GetExtraInfo(); err == nil {
		t.Fatal("expected an error for the corrupted file")
	}
}
