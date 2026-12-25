package maxmind

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

// geoip2Records are records in the schema shared by MaxMind and DB-IP country databases.
var geoip2Records = []mmdbRecord{
	{"1.0.0.0/24", mmdbCountry(" cn ")},
	{"1.0.2.0/23", mmdbCountry("CN")},
	{"2001:db8::/32", mmdbCountry("CN")},
	{"8.8.8.0/24", mmdbRegisteredCountry("us")},
	{"2001:4860::/32", mmdbRegisteredCountry("US")},
	{"9.9.9.0/24", mmdbRepresentedCountry("jp")},
	// country takes precedence over registered_country
	{"5.5.5.0/24", mmdbtype.Map{
		"country":            mmdbtype.Map{"iso_code": mmdbtype.String("DE")},
		"registered_country": mmdbtype.Map{"iso_code": mmdbtype.String("FR")},
	}},
	// registered_country takes precedence over represented_country
	{"6.6.6.0/24", mmdbtype.Map{
		"country":             mmdbtype.Map{"iso_code": mmdbtype.String("  ")},
		"registered_country":  mmdbtype.Map{"iso_code": mmdbtype.String("FR")},
		"represented_country": mmdbtype.Map{"iso_code": mmdbtype.String("GB")},
	}},
	// records without any country code are skipped
	{"7.7.7.0/24", mmdbtype.Map{}},
	{"7.7.8.0/24", mmdbCountry(" ")},
}

var geoip2Entries = map[string][]string{
	"CN": {"1.0.0.0/24", "1.0.2.0/23", "2001:db8::/32"},
	"US": {"8.8.8.0/24", "2001:4860::/32"},
	"JP": {"9.9.9.0/24"},
	"DE": {"5.5.5.0/24"},
	"FR": {"6.6.6.0/24"},
}

// ipinfoRecords are records in the schema of IPInfo Lite database.
var ipinfoRecords = []mmdbRecord{
	{"1.0.0.0/24", mmdbIPInfo(" cn ")},
	{"1.0.2.0/23", mmdbIPInfo("CN")},
	{"2001:db8::/32", mmdbIPInfo("CN")},
	{"8.8.8.0/24", mmdbtype.Map{
		"asn":          mmdbtype.String("AS15169"),
		"as_name":      mmdbtype.String("Google LLC"),
		"country":      mmdbtype.String("United States"),
		"country_code": mmdbtype.String("us"),
	}},
	// records without country code are skipped
	{"7.7.7.0/24", mmdbtype.Map{"country": mmdbtype.String("Nowhere")}},
	{"7.7.8.0/24", mmdbIPInfo(" ")},
}

var ipinfoEntries = map[string][]string{
	"CN": {"1.0.0.0/24", "1.0.2.0/23", "2001:db8::/32"},
	"US": {"8.8.8.0/24"},
}

func TestMMDBInInput(t *testing.T) {
	geoip2DB := buildMMDB(t, "GeoLite2-Country", geoip2Records...)
	ipinfoDB := buildMMDB(t, "IPInfo-Lite", ipinfoRecords...)

	type newFunc = func(lib.Action, ...lib.InputOption) (lib.InputConverter, error)

	tests := []struct {
		name      string
		newFn     newFunc
		db        []byte
		action    lib.Action
		opts      []lib.InputOption
		container map[string][]string
		want      map[string][]string
		wantErr   string
	}{
		{
			name: "maxmind add all", newFn: NewGeoLite2CountryMMDBIn, db: geoip2DB, action: lib.ActionAdd,
			want: geoip2Entries,
		},
		{
			name: "dbip add all", newFn: NewDBIPCountryMMDBIn, db: geoip2DB, action: lib.ActionAdd,
			want: geoip2Entries,
		},
		{
			name: "ipinfo add all", newFn: NewIPInfoCountryMMDBIn, db: ipinfoDB, action: lib.ActionAdd,
			want: ipinfoEntries,
		},
		{
			name: "maxmind add wanted list", newFn: NewGeoLite2CountryMMDBIn, db: geoip2DB, action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputWantedList([]string{"us", " jp ", "zz"})},
			want: map[string][]string{
				"US": {"8.8.8.0/24", "2001:4860::/32"},
				"JP": {"9.9.9.0/24"},
			},
		},
		{
			name: "ipinfo add wanted list", newFn: NewIPInfoCountryMMDBIn, db: ipinfoDB, action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputWantedList([]string{"cn"})},
			want: map[string][]string{"CN": {"1.0.0.0/24", "1.0.2.0/23", "2001:db8::/32"}},
		},
		{
			name: "maxmind add only ipv4", newFn: NewGeoLite2CountryMMDBIn, db: geoip2DB, action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputOnlyIPType(lib.IPv4)},
			want: map[string][]string{
				"CN": {"1.0.0.0/24", "1.0.2.0/23"},
				"US": {"8.8.8.0/24"},
				"JP": {"9.9.9.0/24"},
				"DE": {"5.5.5.0/24"},
				"FR": {"6.6.6.0/24"},
			},
		},
		{
			name: "dbip add only ipv6", newFn: NewDBIPCountryMMDBIn, db: geoip2DB, action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputOnlyIPType(lib.IPv6)},
			want: map[string][]string{
				"CN": {"2001:db8::/32"},
				"US": {"2001:4860::/32"},
			},
		},
		{
			name: "ipinfo add only ipv6", newFn: NewIPInfoCountryMMDBIn, db: ipinfoDB, action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputOnlyIPType(lib.IPv6)},
			want: map[string][]string{"CN": {"2001:db8::/32"}},
		},
		{
			name: "add merges into existing entries", newFn: NewGeoLite2CountryMMDBIn, db: geoip2DB, action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputWantedList([]string{"CN"})},
			container: map[string][]string{
				"CN":    {"1.0.1.0/24", "2001:db8::/48"},
				"OTHER": {"192.0.2.0/24"},
			},
			want: map[string][]string{
				"CN":    {"1.0.0.0/22", "2001:db8::/32"},
				"OTHER": {"192.0.2.0/24"},
			},
		},
		{
			name: "maxmind remove", newFn: NewGeoLite2CountryMMDBIn, db: geoip2DB, action: lib.ActionRemove,
			opts: []lib.InputOption{WithInputWantedList([]string{"CN", "US", "JP"})},
			container: map[string][]string{
				"CN":    {"1.0.0.0/22", "2001:db8::/32", "2001:db9::/32"},
				"US":    {"8.8.4.0/24", "8.8.8.0/24"},
				"JP":    {"9.9.9.0/24", "9.9.11.0/24"},
				"OTHER": {"1.0.0.0/24"},
			},
			want: map[string][]string{
				"CN":    {"1.0.1.0/24", "2001:db9::/32"},
				"US":    {"8.8.4.0/24"},
				"JP":    {"9.9.11.0/24"},
				"OTHER": {"1.0.0.0/24"},
			},
		},
		{
			name: "ipinfo remove only ipv4", newFn: NewIPInfoCountryMMDBIn, db: ipinfoDB, action: lib.ActionRemove,
			opts: []lib.InputOption{WithInputWantedList([]string{"CN"}), WithInputOnlyIPType(lib.IPv4)},
			container: map[string][]string{
				"CN": {"1.0.0.0/22", "2001:db8::/32"},
			},
			want: map[string][]string{
				"CN": {"1.0.1.0/24", "2001:db8::/32"},
			},
		},
		{
			name: "remove from missing entry", newFn: NewGeoLite2CountryMMDBIn, db: geoip2DB, action: lib.ActionRemove,
			opts:    []lib.InputOption{WithInputWantedList([]string{"CN"})},
			wantErr: "[type maxmindMMDB | action remove] entry CN not found",
		},
		{
			name: "unknown action", newFn: NewDBIPCountryMMDBIn, db: geoip2DB, action: lib.Action("unknown"),
			wantErr: "[type dbipCountryMMDB | action unknown] " + lib.ErrUnknownAction.Error(),
		},
		{
			name: "no entry is generated", newFn: NewIPInfoCountryMMDBIn, db: ipinfoDB, action: lib.ActionAdd,
			opts:    []lib.InputOption{WithInputWantedList([]string{"ZZ"})},
			wantErr: "[type ipinfoCountryMMDB | action add] no entry is generated",
		},
		{
			name: "not an MMDB file", newFn: NewGeoLite2CountryMMDBIn, db: []byte("not a mmdb"), action: lib.ActionAdd,
			wantErr: "invalid MaxMind DB file",
		},
		{
			name: "corrupted MMDB file", newFn: NewGeoLite2CountryMMDBIn, db: corruptMMDB(t, geoip2DB), action: lib.ActionAdd,
			wantErr: "data separator",
		},
		{
			name:  "maxmind record of unexpected schema",
			newFn: NewGeoLite2CountryMMDBIn,
			db: buildMMDB(t, "GeoLite2-Country",
				mmdbRecord{"1.0.0.0/24", mmdbCountry("CN")},
				mmdbRecord{"2.0.0.0/24", mmdbtype.Map{"country": mmdbtype.Map{"iso_code": mmdbtype.Uint32(1)}}},
			),
			action:  lib.ActionAdd,
			wantErr: "iso_code",
		},
		{
			name:  "ipinfo record of unexpected schema",
			newFn: NewIPInfoCountryMMDBIn,
			db: buildMMDB(t, "IPInfo-Lite",
				mmdbRecord{"1.0.0.0/24", mmdbIPInfo("CN")},
				mmdbRecord{"2.0.0.0/24", mmdbtype.Map{"country_code": mmdbtype.Uint32(1)}},
			),
			action:  lib.ActionAdd,
			wantErr: "country_code",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := append([]lib.InputOption{WithURI(writeTempFile(t, "db.mmdb", tt.db))}, tt.opts...)
			converter, err := tt.newFn(tt.action, opts...)
			if err != nil {
				t.Fatal(err)
			}

			container := newContainerWith(t, tt.container)
			got, err := converter.Input(container)
			if assertError(t, err, tt.wantErr) {
				if got != nil {
					t.Fatalf("expected nil container on error, got %v", got)
				}
				assertContainer(t, container, tt.container)
				return
			}
			if got != container {
				t.Fatal("Input should return the container passed in")
			}
			assertContainer(t, got, tt.want)
		})
	}
}

func TestMMDBInInputContainerErrors(t *testing.T) {
	uri := writeTempFile(t, "db.mmdb", buildMMDB(t, "GeoLite2-Country", geoip2Records...))

	tests := []struct {
		name      string
		action    lib.Action
		container *mockContainer
	}{
		{"add", lib.ActionAdd, &mockContainer{Container: lib.NewContainer(), addErr: errMock}},
		{"remove", lib.ActionRemove, &mockContainer{Container: lib.NewContainer(), removeErr: errMock}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := NewGeoLite2CountryMMDBIn(tt.action, WithURI(uri))
			if err != nil {
				t.Fatal(err)
			}
			got, err := converter.Input(tt.container)
			if got != nil {
				t.Fatalf("expected nil container on error, got %v", got)
			}
			if !errors.Is(err, errMock) {
				t.Fatalf("error = %v, want it to wrap %v", err, errMock)
			}
			assertError(t, err, "[type maxmindMMDB | action "+string(tt.action)+"]")
		})
	}
}

func TestMMDBInInputURI(t *testing.T) {
	db := buildMMDB(t, "IPInfo-Lite", ipinfoRecords...)
	baseURL := newFileServer(t, map[string][]byte{"/country.mmdb": db})

	tests := []struct {
		name    string
		uri     string
		wantErr string
	}{
		{name: "local file", uri: writeTempFile(t, "country.mmdb", db)},
		{name: "remote file", uri: baseURL + "/country.mmdb"},
		{name: "remote file with uppercase scheme", uri: strings.Replace(baseURL, "http://", "HTTP://", 1) + "/country.mmdb"},
		{name: "missing local file", uri: missingFile(t), wantErr: "[type ipinfoCountryMMDB | action add]"},
		{name: "missing remote file", uri: baseURL + "/missing.mmdb", wantErr: "failed to get remote content"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := NewIPInfoCountryMMDBIn(lib.ActionAdd, WithURI(tt.uri))
			if err != nil {
				t.Fatal(err)
			}
			got, err := converter.Input(lib.NewContainer())
			if assertError(t, err, tt.wantErr) {
				return
			}
			assertContainer(t, got, ipinfoEntries)
		})
	}
}

func TestMMDBInGenerateEntriesUnsupportedType(t *testing.T) {
	db := buildMMDB(t, "GeoLite2-Country", geoip2Records...)

	g := &geolite2_country_mmdb_in{Type: "unsupported", Action: lib.ActionAdd}
	entries := make(map[string]lib.Entry)
	if err := g.generateEntries(db, entries); !errors.Is(err, lib.ErrNotSupportedFormat) {
		t.Fatalf("generateEntries error = %v, want %v", err, lib.ErrNotSupportedFormat)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no entries, got %d", len(entries))
	}

	g.URI = writeTempFile(t, "db.mmdb", db)
	_, err := g.Input(lib.NewContainer())
	if !errors.Is(err, lib.ErrNotSupportedFormat) {
		t.Fatalf("Input error = %v, want it to wrap %v", err, lib.ErrNotSupportedFormat)
	}
	assertError(t, err, "[type unsupported | action add]")
}

func TestMMDBInGenerateEntriesFinalizedEntry(t *testing.T) {
	db := buildMMDB(t, "GeoLite2-Country", mmdbRecord{"1.0.0.0/24", mmdbCountry("CN")})
	entry := newEntryWith(t, "CN", "192.0.2.0/24")
	if _, err := entry.GetIPv4Set(); err != nil { // Reading the set finalizes the entry.
		t.Fatal(err)
	}

	entries := map[string]lib.Entry{"CN": entry}
	g := &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn}
	if err := g.generateEntries(db, entries); !errors.Is(err, lib.ErrFinalEntry) {
		t.Fatalf("generateEntries error = %v, want %v", err, lib.ErrFinalEntry)
	}
	assertEntries(t, entries, map[string][]string{"CN": {"192.0.2.0/24"}})
}

// A data record that is shared by many networks is decoded only once.
// The lists must be the same as the ones generated by decoding the record of every network.
func TestMMDBInSharedRecords(t *testing.T) {
	// Records of the same content are stored only once in an MMDB file.
	geoip2 := []mmdbtype.DataType{
		mmdbCountry("cn"),
		mmdbCountry(" US "),
		mmdbRegisteredCountry("jp"),
		mmdbRepresentedCountry("de"),
		// Networks without a country code are skipped.
		mmdbCountry("  "),
		mmdbtype.Map{"continent": mmdbtype.Map{"code": mmdbtype.String("AS")}},
	}
	ipinfo := []mmdbtype.DataType{
		mmdbIPInfo("cn"),
		mmdbIPInfo(" US "),
		mmdbIPInfo("jp"),
		mmdbIPInfo(""),
		mmdbtype.Map{"country": mmdbtype.String("Nowhere")},
	}

	for _, tt := range []struct {
		typ     string
		dbType  string
		records []mmdbtype.DataType
	}{
		{TypeGeoLite2CountryMMDBIn, "GeoLite2-Country", geoip2},
		{TypeDBIPCountryMMDBIn, "DBIP-Country-Lite", geoip2},
		{TypeIPInfoCountryMMDBIn, "IPInfo-Lite", ipinfo},
	} {
		// Networks of the same record are apart from each other, so that they are not merged.
		var records []mmdbRecord
		for i := range 300 {
			data := tt.records[(i*7)%len(tt.records)]
			records = append(records,
				mmdbRecord{fmt.Sprintf("%d.%d.0.0/24", 1+i%200, i%256), data},
				mmdbRecord{fmt.Sprintf("2001:db8:%x::/48", 2*i), data},
			)
		}
		content := buildMMDB(t, tt.dbType, records...)

		for _, want := range [][]string{nil, {"cn", "jp"}, {"zz"}} {
			t.Run(fmt.Sprintf("%s/%v", tt.typ, want), func(t *testing.T) {
				// Decode the record of every network, the way that defines the lists.
				wantEntries := make(map[string]lib.Entry)
				for network := range verifyMMDB(t, content).Networks() {
					var record map[string]any
					if err := network.Decode(&record); err != nil {
						t.Fatal(err)
					}
					name := ""
					for _, key := range []string{"country", "registered_country", "represented_country"} {
						if country, ok := record[key].(map[string]any); ok && name == "" {
							name, _ = country["iso_code"].(string)
							name = strings.ToUpper(strings.TrimSpace(name))
						}
					}
					if tt.typ == TypeIPInfoCountryMMDBIn {
						name, _ = record["country_code"].(string)
						name = strings.ToUpper(strings.TrimSpace(name))
					}
					if name == "" || (len(want) > 0 && !slices.Contains(want, strings.ToLower(name))) {
						continue
					}
					if wantEntries[name] == nil {
						wantEntries[name] = lib.NewEntry(name)
					}
					if err := wantEntries[name].AddPrefix(network.Prefix()); err != nil {
						t.Fatal(err)
					}
				}
				wantCIDRs := make(map[string][]string)
				for name, entry := range wantEntries {
					cidrs, err := entry.MarshalText()
					if err != nil {
						t.Fatal(err)
					}
					wantCIDRs[name] = cidrs
				}

				g := &geolite2_country_mmdb_in{Type: tt.typ}
				WithInputWantedList(want)(g)
				entries := make(map[string]lib.Entry)
				if err := g.generateEntries(content, entries); err != nil {
					t.Fatal(err)
				}
				assertEntries(t, entries, wantCIDRs)

				// Every list holds a lot of networks.
				if len(want) == 0 && len(entries) < 3 {
					t.Fatalf("got %d lists, want 3 at least", len(entries))
				}
				for name, cidrs := range wantCIDRs {
					if len(cidrs) < 50 {
						t.Fatalf("list %s holds %d networks, want 50 at least", name, len(cidrs))
					}
				}
			})
		}
	}
}
