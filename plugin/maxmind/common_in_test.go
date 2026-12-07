package maxmind

import (
	"reflect"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

// mmdbInputConstructors lists the constructors of all the MMDB input formats.
var mmdbInputConstructors = []struct {
	name       string
	typ        string
	desc       string
	defaultURI string
	newFn      func(lib.Action, ...lib.InputOption) (lib.InputConverter, error)
	fromBytes  func(lib.Action, []byte) (lib.InputConverter, error)
}{
	{"maxmind", TypeGeoLite2CountryMMDBIn, DescGeoLite2CountryMMDBIn, defaultGeoLite2CountryMMDBFile, NewGeoLite2CountryMMDBIn, NewGeoLite2CountryMMDBInFromBytes},
	{"dbip", TypeDBIPCountryMMDBIn, DescDBIPCountryMMDBIn, defaultDBIPCountryMMDBFile, NewDBIPCountryMMDBIn, NewDBIPCountryMMDBInFromBytes},
	{"ipinfo", TypeIPInfoCountryMMDBIn, DescIPInfoCountryMMDBIn, defaultIPInfoCountryMMDBFile, NewIPInfoCountryMMDBIn, NewIPInfoCountryMMDBInFromBytes},
}

func TestMMDBInConstructors(t *testing.T) {
	for _, c := range mmdbInputConstructors {
		tests := []struct {
			name    string
			create  func() (lib.InputConverter, error)
			want    *geolite2_country_mmdb_in
			wantErr string
		}{
			{
				name:   "defaults",
				create: func() (lib.InputConverter, error) { return c.newFn(lib.ActionAdd) },
				want:   &geolite2_country_mmdb_in{Type: c.typ, Action: lib.ActionAdd, Description: c.desc, URI: c.defaultURI},
			},
			{
				name:   "nil option is ignored",
				create: func() (lib.InputConverter, error) { return c.newFn(lib.ActionRemove, nil) },
				want:   &geolite2_country_mmdb_in{Type: c.typ, Action: lib.ActionRemove, Description: c.desc, URI: c.defaultURI},
			},
			{
				name: "all options",
				create: func() (lib.InputConverter, error) {
					return c.newFn(lib.ActionAdd,
						WithURI("  custom.mmdb "),
						WithInputWantedList([]string{" cn", "US ", "  ", ""}),
						WithInputOnlyIPType(lib.IPv6),
					)
				},
				want: &geolite2_country_mmdb_in{
					Type: c.typ, Action: lib.ActionAdd, Description: c.desc, URI: "custom.mmdb",
					Want: map[string]bool{"CN": true, "US": true}, OnlyIPType: lib.IPv6,
				},
			},
			{
				name: "blank uri falls back to default",
				create: func() (lib.InputConverter, error) {
					return c.newFn(lib.ActionAdd, WithURI("custom.mmdb"), WithURI("   "))
				},
				want: &geolite2_country_mmdb_in{Type: c.typ, Action: lib.ActionAdd, Description: c.desc, URI: c.defaultURI},
			},
			{
				name:   "from nil bytes",
				create: func() (lib.InputConverter, error) { return c.fromBytes(lib.ActionAdd, nil) },
				want: &geolite2_country_mmdb_in{
					Type: c.typ, Action: lib.ActionAdd, Description: c.desc, URI: c.defaultURI,
					Want: map[string]bool{},
				},
			},
			{
				name:   "from empty object",
				create: func() (lib.InputConverter, error) { return c.fromBytes(lib.ActionRemove, []byte(`{}`)) },
				want: &geolite2_country_mmdb_in{
					Type: c.typ, Action: lib.ActionRemove, Description: c.desc, URI: c.defaultURI,
					Want: map[string]bool{},
				},
			},
			{
				name: "from full config",
				create: func() (lib.InputConverter, error) {
					return c.fromBytes(lib.ActionAdd, []byte(`{"uri":" https://example.com/db.mmdb ","wantedList":["cn"," jp "],"onlyIPType":"ipv4"}`))
				},
				want: &geolite2_country_mmdb_in{
					Type: c.typ, Action: lib.ActionAdd, Description: c.desc, URI: "https://example.com/db.mmdb",
					Want: map[string]bool{"CN": true, "JP": true}, OnlyIPType: lib.IPv4,
				},
			},
			{
				name:    "from invalid json",
				create:  func() (lib.InputConverter, error) { return c.fromBytes(lib.ActionAdd, []byte(`{"uri":`)) },
				wantErr: "[type " + c.typ + " | action add]",
			},
			{
				name:    "from json of wrong type",
				create:  func() (lib.InputConverter, error) { return c.fromBytes(lib.ActionAdd, []byte(`{"wantedList":"cn"}`)) },
				wantErr: "[type " + c.typ + " | action add]",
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
				if got.GetType() != c.typ || got.GetAction() != tt.want.Action || got.GetDescription() != c.desc {
					t.Fatalf("unexpected getters: type %q, action %q, description %q", got.GetType(), got.GetAction(), got.GetDescription())
				}
			})
		}
	}
}

func TestMMDBInUnknownTypeRequiresURI(t *testing.T) {
	tests := []struct {
		name    string
		opts    []lib.InputOption
		wantURI string
		wantErr string
	}{
		{name: "no uri", wantErr: "[type unknown | action add] uri must be specified"},
		{name: "blank uri", opts: []lib.InputOption{WithURI(" ")}, wantErr: "[type unknown | action add] uri must be specified"},
		{name: "explicit uri", opts: []lib.InputOption{WithURI("a.mmdb")}, wantURI: "a.mmdb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := newGeoLite2CountryMMDBIn("unknown", "desc", lib.ActionAdd, tt.opts...)
			if assertError(t, err, tt.wantErr) {
				return
			}
			if uri := got.(*geolite2_country_mmdb_in).URI; uri != tt.wantURI {
				t.Fatalf("URI = %q, want %q", uri, tt.wantURI)
			}
		})
	}
}

func TestGetDefaultMMDBInputURI(t *testing.T) {
	tests := []struct {
		typ  string
		want string
	}{
		{TypeGeoLite2CountryMMDBIn, defaultGeoLite2CountryMMDBFile},
		{TypeDBIPCountryMMDBIn, defaultDBIPCountryMMDBFile},
		{TypeIPInfoCountryMMDBIn, defaultIPInfoCountryMMDBFile},
		{TypeGeoLite2CountryCSVIn, ""},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.typ, func(t *testing.T) {
			if got := getDefaultMMDBInputURI(tt.typ); got != tt.want {
				t.Fatalf("getDefaultMMDBInputURI(%q) = %q, want %q", tt.typ, got, tt.want)
			}
		})
	}
}

// TestSharedInputOptions checks the options shared by several input formats
// against every input format of the package, including the ones they must not affect.
func TestSharedInputOptions(t *testing.T) {
	tests := []struct {
		name     string
		opt      lib.InputOption
		wantMMDB geolite2_country_mmdb_in
		wantCSV  geolite2_country_csv_in
		wantASN  geolite2_asn_csv_in
	}{
		{
			name:     "wanted list",
			opt:      WithInputWantedList([]string{"cn", " us ", "CN", ""}),
			wantMMDB: geolite2_country_mmdb_in{Want: map[string]bool{"CN": true, "US": true}},
			wantCSV:  geolite2_country_csv_in{Want: map[string]bool{"CN": true, "US": true}},
		},
		{
			name:     "nil wanted list",
			opt:      WithInputWantedList(nil),
			wantMMDB: geolite2_country_mmdb_in{Want: map[string]bool{}},
			wantCSV:  geolite2_country_csv_in{Want: map[string]bool{}},
		},
		{
			name:     "only ip type",
			opt:      WithInputOnlyIPType(lib.IPv4),
			wantMMDB: geolite2_country_mmdb_in{OnlyIPType: lib.IPv4},
			wantCSV:  geolite2_country_csv_in{OnlyIPType: lib.IPv4},
			wantASN:  geolite2_asn_csv_in{OnlyIPType: lib.IPv4},
		},
		{
			name:    "ipv4 file",
			opt:     WithIPv4File(" v4.csv "),
			wantCSV: geolite2_country_csv_in{IPv4File: "v4.csv"},
			wantASN: geolite2_asn_csv_in{IPv4File: "v4.csv"},
		},
		{
			name:    "ipv6 file",
			opt:     WithIPv6File(" v6.csv "),
			wantCSV: geolite2_country_csv_in{IPv6File: "v6.csv"},
			wantASN: geolite2_asn_csv_in{IPv6File: "v6.csv"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mmdb geolite2_country_mmdb_in
			var csv geolite2_country_csv_in
			var asn geolite2_asn_csv_in
			tt.opt(&mmdb)
			tt.opt(&csv)
			tt.opt(&asn)

			if !reflect.DeepEqual(mmdb, tt.wantMMDB) {
				t.Errorf("MMDB input mismatch:\n got: %+v\nwant: %+v", mmdb, tt.wantMMDB)
			}
			if !reflect.DeepEqual(csv, tt.wantCSV) {
				t.Errorf("country CSV input mismatch:\n got: %+v\nwant: %+v", csv, tt.wantCSV)
			}
			if !reflect.DeepEqual(asn, tt.wantASN) {
				t.Errorf("ASN CSV input mismatch:\n got: %+v\nwant: %+v", asn, tt.wantASN)
			}
		})
	}
}
