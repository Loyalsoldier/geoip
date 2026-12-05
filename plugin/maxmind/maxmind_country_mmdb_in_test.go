package maxmind

import (
	"errors"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

// testGeoMMDBRecords are in the format shared by MaxMind and DB-IP country databases.
func testGeoMMDBRecords() []mmdbRecord {
	return []mmdbRecord{
		{"1.0.0.0/24", geoCountry("country", " cn ")},
		{"1.0.1.0/24", geoCountry("country", "CN")},
		{"2.0.0.0/16", geoCountry("registered_country", "us")},
		{"3.0.0.0/8", geoCountry("represented_country", "jp")},
		{"4.0.0.0/8", mmdbtype.Map{"continent": mmdbtype.Map{"code": mmdbtype.String("AS")}}},
		{"5.0.0.0/8", mmdbtype.Map{
			"country":             mmdbtype.Map{"iso_code": mmdbtype.String("FR")},
			"registered_country":  mmdbtype.Map{"iso_code": mmdbtype.String("DE")},
			"represented_country": mmdbtype.Map{"iso_code": mmdbtype.String("IT")},
		}},
		{"6.0.0.0/8", mmdbtype.Map{
			"registered_country":  mmdbtype.Map{"iso_code": mmdbtype.String("DE")},
			"represented_country": mmdbtype.Map{"iso_code": mmdbtype.String("IT")},
		}},
		{"2001:db8::/32", geoCountry("country", "CN")},
		{"2400::/16", geoCountry("country", "JP")},
	}
}

func testIPInfoMMDBRecords() []mmdbRecord {
	return []mmdbRecord{
		{"1.0.0.0/24", ipinfoCountry(" cn ")},
		{"2.0.0.0/16", ipinfoCountry("US")},
		{"4.0.0.0/8", mmdbtype.Map{"country": mmdbtype.String("Nowhere")}},
		{"2001:db8::/32", ipinfoCountry("CN")},
	}
}

func TestGeoLite2CountryMMDBIn_Input(t *testing.T) {
	geoFile := writeTestFile(t, "geo.mmdb", buildMMDB(t, "GeoLite2-Country", testGeoMMDBRecords()))
	ipinfoFile := writeTestFile(t, "ipinfo.mmdb", buildMMDB(t, "IPInfo-Lite", testIPInfoMMDBRecords()))
	invalidFile := writeTestFile(t, "invalid.mmdb", []byte("not a mmdb file"))
	srv := newTestServer(t, map[string][]byte{
		"/geo.mmdb": buildMMDB(t, "GeoLite2-Country", testGeoMMDBRecords()),
	})

	allGeo := map[string][]string{
		"CN": {"1.0.0.0/23", "2001:db8::/32"},
		"US": {"2.0.0.0/16"},
		"JP": {"3.0.0.0/8", "2400::/16"},
		"FR": {"5.0.0.0/8"},
		"DE": {"6.0.0.0/8"},
	}

	tests := []struct {
		name      string
		converter *geolite2_country_mmdb_in
		initial   map[string][]string
		container lib.Container // takes precedence over initial
		want      map[string][]string
		wantErr   string
	}{
		{
			name:      "maxmind: add all",
			converter: &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: geoFile},
			want:      allGeo,
		},
		{
			name:      "dbip: add all",
			converter: &geolite2_country_mmdb_in{Type: TypeDBIPCountryMMDBIn, Action: lib.ActionAdd, URI: geoFile},
			want:      allGeo,
		},
		{
			name:      "ipinfo: add all",
			converter: &geolite2_country_mmdb_in{Type: TypeIPInfoCountryMMDBIn, Action: lib.ActionAdd, URI: ipinfoFile},
			want: map[string][]string{
				"CN": {"1.0.0.0/24", "2001:db8::/32"},
				"US": {"2.0.0.0/16"},
			},
		},
		{
			name:      "remote URI",
			converter: &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: srv.URL + "/geo.mmdb"},
			want:      allGeo,
		},
		{
			name: "wanted list",
			converter: &geolite2_country_mmdb_in{
				Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: geoFile,
				Want: map[string]bool{"CN": true, "JP": true, "XX": true},
			},
			want: map[string][]string{
				"CN": {"1.0.0.0/23", "2001:db8::/32"},
				"JP": {"3.0.0.0/8", "2400::/16"},
			},
		},
		{
			name: "only IPv4",
			converter: &geolite2_country_mmdb_in{
				Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: geoFile, OnlyIPType: lib.IPv4,
			},
			want: map[string][]string{
				"CN": {"1.0.0.0/23"},
				"US": {"2.0.0.0/16"},
				"JP": {"3.0.0.0/8"},
				"FR": {"5.0.0.0/8"},
				"DE": {"6.0.0.0/8"},
			},
		},
		{
			name: "only IPv6",
			converter: &geolite2_country_mmdb_in{
				Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: geoFile, OnlyIPType: lib.IPv6,
			},
			want: map[string][]string{
				"CN": {"2001:db8::/32"},
				"JP": {"2400::/16"},
			},
		},
		{
			name:      "add to existing entries",
			converter: &geolite2_country_mmdb_in{Type: TypeIPInfoCountryMMDBIn, Action: lib.ActionAdd, URI: ipinfoFile},
			initial: map[string][]string{
				"CN": {"1.0.1.0/24"},
				"KR": {"9.9.9.0/24"},
			},
			want: map[string][]string{
				"CN": {"1.0.0.0/23", "2001:db8::/32"},
				"US": {"2.0.0.0/16"},
				"KR": {"9.9.9.0/24"},
			},
		},
		{
			name: "remove",
			converter: &geolite2_country_mmdb_in{
				Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionRemove, URI: geoFile,
				Want: map[string]bool{"CN": true, "US": true},
			},
			initial: map[string][]string{
				"CN": {"1.0.0.0/22", "2001:db8::/32"},
				"US": {"2.0.0.0/16", "8.8.8.0/24"},
				"KR": {"9.9.9.0/24"},
			},
			want: map[string][]string{
				"CN": {"1.0.2.0/23"},
				"US": {"8.8.8.0/24"},
				"KR": {"9.9.9.0/24"},
			},
		},
		{
			name: "remove only IPv6",
			converter: &geolite2_country_mmdb_in{
				Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionRemove, URI: geoFile,
				Want: map[string]bool{"CN": true}, OnlyIPType: lib.IPv6,
			},
			initial: map[string][]string{
				"CN": {"1.0.0.0/22", "2001:db8::/32", "2001:db9::/32"},
			},
			want: map[string][]string{
				"CN": {"1.0.0.0/22", "2001:db9::/32"},
			},
		},
		{
			name:      "remove from non-existent entry",
			converter: &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionRemove, URI: geoFile},
			wantErr:   "not found",
		},
		{
			name:      "container fails to add",
			converter: &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: geoFile},
			container: failingContainer{lib.NewContainer()},
			wantErr:   errTestContainer.Error(),
		},
		{
			name:      "unknown action",
			converter: &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn, Action: lib.Action("unknown"), URI: geoFile},
			wantErr:   lib.ErrUnknownAction.Error(),
		},
		{
			name: "no entry is generated",
			converter: &geolite2_country_mmdb_in{
				Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: geoFile,
				Want: map[string]bool{"XX": true},
			},
			wantErr: "no entry is generated",
		},
		{
			name:      "file does not exist",
			converter: &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: geoFile + ".missing"},
			wantErr:   "[type maxmindMMDB | action add]",
		},
		{
			name:      "remote URI not found",
			converter: &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: srv.URL + "/missing.mmdb"},
			wantErr:   "failed to get remote content",
		},
		{
			name:      "invalid MMDB file",
			converter: &geolite2_country_mmdb_in{Type: TypeGeoLite2CountryMMDBIn, Action: lib.ActionAdd, URI: invalidFile},
			wantErr:   "[type maxmindMMDB | action add]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			container := tt.container
			if container == nil {
				container = newTestContainer(t, tt.initial)
			}

			got, err := tt.converter.Input(container)
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				if got != nil {
					t.Fatalf("got container %v, want nil", got)
				}
				return
			}
			assertContainer(t, got, tt.want)
		})
	}
}

func TestGeoLite2CountryMMDBIn_GenerateEntries(t *testing.T) {
	finalizedEntry := newTestEntry(t, "CN", "9.9.9.0/24")
	if _, err := finalizedEntry.MarshalText(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		iType   string
		content []byte
		entries map[string]lib.Entry
		want    map[string][]string
		wantErr string
		wantIs  error
	}{
		{
			name:    "append to existing entries",
			iType:   TypeGeoLite2CountryMMDBIn,
			content: buildMMDB(t, "GeoLite2-Country", []mmdbRecord{{"1.0.0.0/24", geoCountry("country", "CN")}}),
			entries: map[string]lib.Entry{"CN": newTestEntry(t, "CN", "9.9.9.0/24")},
			want:    map[string][]string{"CN": {"1.0.0.0/24", "9.9.9.0/24"}},
		},
		{
			name:    "database without networks",
			iType:   TypeGeoLite2CountryMMDBIn,
			content: buildMMDB(t, "GeoLite2-Country", nil),
			entries: map[string]lib.Entry{},
			want:    map[string][]string{},
		},
		{
			name:    "invalid content",
			iType:   TypeGeoLite2CountryMMDBIn,
			content: []byte("not a mmdb file"),
			wantErr: "invalid MaxMind DB",
		},
		{
			name:    "database fails verification",
			iType:   TypeGeoLite2CountryMMDBIn,
			content: buildMMDB(t, "", []mmdbRecord{{"1.0.0.0/24", geoCountry("country", "CN")}}),
			wantErr: "database_type",
		},
		{
			name:    "unsupported type",
			iType:   "unsupported",
			content: buildMMDB(t, "GeoLite2-Country", []mmdbRecord{{"1.0.0.0/24", geoCountry("country", "CN")}}),
			wantIs:  lib.ErrNotSupportedFormat,
		},
		{
			name:    "maxmind: malformed record",
			iType:   TypeGeoLite2CountryMMDBIn,
			content: buildMMDB(t, "GeoLite2-Country", []mmdbRecord{{"1.0.0.0/24", mmdbtype.Map{"country": mmdbtype.String("CN")}}}),
			wantErr: "country",
		},
		{
			name:    "ipinfo: malformed record",
			iType:   TypeIPInfoCountryMMDBIn,
			content: buildMMDB(t, "IPInfo-Lite", []mmdbRecord{{"1.0.0.0/24", geoCountry("country_code", "CN")}}),
			wantErr: "country_code",
		},
		{
			name:    "finalized entry",
			iType:   TypeGeoLite2CountryMMDBIn,
			content: buildMMDB(t, "GeoLite2-Country", []mmdbRecord{{"1.0.0.0/24", geoCountry("country", "CN")}}),
			entries: map[string]lib.Entry{"CN": finalizedEntry},
			wantIs:  lib.ErrFinalEntry,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_mmdb_in{Type: tt.iType}
			err := g.generateEntries(tt.content, tt.entries)

			if tt.wantIs != nil {
				if !errors.Is(err, tt.wantIs) {
					t.Fatalf("got error %v, want %v", err, tt.wantIs)
				}
				return
			}
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				return
			}
			assertEntries(t, tt.entries, tt.want)
		})
	}
}
