package maxmind

import (
	"reflect"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

func TestNewMMDBIn(t *testing.T) {
	type constructor func(lib.Action, ...lib.InputOption) (lib.InputConverter, error)

	formats := []struct {
		name       string
		new        constructor
		iType      string
		desc       string
		defaultURI string
	}{
		{"maxmind", NewGeoLite2CountryMMDBIn, TypeGeoLite2CountryMMDBIn, DescGeoLite2CountryMMDBIn, defaultGeoLite2CountryMMDBFile},
		{"dbip", NewDBIPCountryMMDBIn, TypeDBIPCountryMMDBIn, DescDBIPCountryMMDBIn, defaultDBIPCountryMMDBFile},
		{"ipinfo", NewIPInfoCountryMMDBIn, TypeIPInfoCountryMMDBIn, DescIPInfoCountryMMDBIn, defaultIPInfoCountryMMDBFile},
	}

	tests := []struct {
		name           string
		opts           []lib.InputOption
		wantURI        string // empty means the default URI of the format
		wantWant       map[string]bool
		wantOnlyIPType lib.IPType
	}{
		{
			name: "defaults",
		},
		{
			name: "nil option is ignored",
			opts: []lib.InputOption{nil},
		},
		{
			name: "blank URI falls back to default",
			opts: []lib.InputOption{WithURI("  ")},
		},
		{
			name:     "empty wanted list",
			opts:     []lib.InputOption{WithInputWantedList(nil)},
			wantWant: map[string]bool{},
		},
		{
			name: "all options",
			opts: []lib.InputOption{
				WithURI(" ./my.mmdb "),
				WithInputWantedList([]string{" cn ", "US", "", "  ", "cn"}),
				WithInputOnlyIPType(lib.IPv6),
				// Options of other input formats are ignored
				WithIPv4File("ipv4.csv"),
				WithIPv6File("ipv6.csv"),
			},
			wantURI:        "./my.mmdb",
			wantWant:       map[string]bool{"CN": true, "US": true},
			wantOnlyIPType: lib.IPv6,
		},
	}

	for _, format := range formats {
		for _, tt := range tests {
			t.Run(format.name+"/"+tt.name, func(t *testing.T) {
				converter, err := format.new(lib.ActionAdd, tt.opts...)
				if err != nil {
					t.Fatal(err)
				}

				wantURI := tt.wantURI
				if wantURI == "" {
					wantURI = format.defaultURI
				}
				want := &geolite2_country_mmdb_in{
					Type:        format.iType,
					Action:      lib.ActionAdd,
					Description: format.desc,
					URI:         wantURI,
					Want:        tt.wantWant,
					OnlyIPType:  tt.wantOnlyIPType,
				}
				if got := converter.(*geolite2_country_mmdb_in); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %+v, want %+v", got, want)
				}

				if converter.GetType() != format.iType {
					t.Errorf("GetType() = %q, want %q", converter.GetType(), format.iType)
				}
				if converter.GetAction() != lib.ActionAdd {
					t.Errorf("GetAction() = %q, want %q", converter.GetAction(), lib.ActionAdd)
				}
				if converter.GetDescription() != format.desc {
					t.Errorf("GetDescription() = %q, want %q", converter.GetDescription(), format.desc)
				}
			})
		}
	}
}

func TestNewMMDBInFromBytes(t *testing.T) {
	type constructor func(lib.Action, []byte) (lib.InputConverter, error)

	formats := []struct {
		name       string
		new        constructor
		iType      string
		desc       string
		defaultURI string
	}{
		{"maxmind", NewGeoLite2CountryMMDBInFromBytes, TypeGeoLite2CountryMMDBIn, DescGeoLite2CountryMMDBIn, defaultGeoLite2CountryMMDBFile},
		{"dbip", NewDBIPCountryMMDBInFromBytes, TypeDBIPCountryMMDBIn, DescDBIPCountryMMDBIn, defaultDBIPCountryMMDBFile},
		{"ipinfo", NewIPInfoCountryMMDBInFromBytes, TypeIPInfoCountryMMDBIn, DescIPInfoCountryMMDBIn, defaultIPInfoCountryMMDBFile},
	}

	tests := []struct {
		name           string
		data           string
		wantURI        string // empty means the default URI of the format
		wantWant       map[string]bool
		wantOnlyIPType lib.IPType
		wantErr        string
	}{
		{
			name:     "no data",
			wantWant: map[string]bool{},
		},
		{
			name:     "empty object",
			data:     `{}`,
			wantWant: map[string]bool{},
		},
		{
			name:           "all fields",
			data:           `{"uri": " ./my.mmdb ", "wantedList": ["cn", " us "], "onlyIPType": "ipv4"}`,
			wantURI:        "./my.mmdb",
			wantWant:       map[string]bool{"CN": true, "US": true},
			wantOnlyIPType: lib.IPv4,
		},
		{
			name:    "invalid JSON",
			data:    `{"uri": `,
			wantErr: "action remove]",
		},
		{
			name:    "wrong field type",
			data:    `{"wantedList": "cn"}`,
			wantErr: "action remove]",
		},
	}

	for _, format := range formats {
		for _, tt := range tests {
			t.Run(format.name+"/"+tt.name, func(t *testing.T) {
				converter, err := format.new(lib.ActionRemove, []byte(tt.data))
				assertErr(t, err, tt.wantErr)
				if tt.wantErr != "" {
					assertErr(t, err, "[type "+format.iType)
					if converter != nil {
						t.Fatalf("got converter %+v, want nil", converter)
					}
					return
				}

				wantURI := tt.wantURI
				if wantURI == "" {
					wantURI = format.defaultURI
				}
				want := &geolite2_country_mmdb_in{
					Type:        format.iType,
					Action:      lib.ActionRemove,
					Description: format.desc,
					URI:         wantURI,
					Want:        tt.wantWant,
					OnlyIPType:  tt.wantOnlyIPType,
				}
				if got := converter.(*geolite2_country_mmdb_in); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %+v, want %+v", got, want)
				}
			})
		}
	}
}

func TestNewMMDBIn_UnknownType(t *testing.T) {
	tests := []struct {
		name    string
		opts    []lib.InputOption
		wantURI string
		wantErr string
	}{
		{
			name:    "no default URI",
			wantErr: "uri must be specified",
		},
		{
			name:    "blank URI",
			opts:    []lib.InputOption{WithURI(" ")},
			wantErr: "uri must be specified",
		},
		{
			name:    "explicit URI",
			opts:    []lib.InputOption{WithURI("./my.mmdb")},
			wantURI: "./my.mmdb",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := newGeoLite2CountryMMDBIn("unknown", "desc", lib.ActionAdd, tt.opts...)
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				if converter != nil {
					t.Fatalf("got converter %+v, want nil", converter)
				}
				return
			}
			if got := converter.(*geolite2_country_mmdb_in).URI; got != tt.wantURI {
				t.Fatalf("got URI %q, want %q", got, tt.wantURI)
			}
		})
	}

	t.Run("from bytes", func(t *testing.T) {
		_, err := newGeoLite2CountryMMDBInFromBytes("unknown", "desc", lib.ActionAdd, nil)
		assertErr(t, err, "uri must be specified")
	})
}

func TestGetDefaultMMDBInputURI(t *testing.T) {
	tests := []struct {
		iType string
		want  string
	}{
		{TypeGeoLite2CountryMMDBIn, defaultGeoLite2CountryMMDBFile},
		{TypeDBIPCountryMMDBIn, defaultDBIPCountryMMDBFile},
		{TypeIPInfoCountryMMDBIn, defaultIPInfoCountryMMDBFile},
		{TypeGeoLite2CountryCSVIn, ""},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.iType, func(t *testing.T) {
			if got := getDefaultMMDBInputURI(tt.iType); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Options shared by multiple input formats must set the fields of each
// supported format, and leave the others untouched.
func TestSharedInputOptions(t *testing.T) {
	tests := []struct {
		name      string
		opt       lib.InputOption
		converter lib.InputConverter
		want      lib.InputConverter
	}{
		{
			name:      "WithInputWantedList/country CSV",
			opt:       WithInputWantedList([]string{" cn ", "US", ""}),
			converter: &geolite2_country_csv_in{},
			want:      &geolite2_country_csv_in{Want: map[string]bool{"CN": true, "US": true}},
		},
		{
			name:      "WithInputWantedList/ASN CSV is not supported",
			opt:       WithInputWantedList([]string{"cn"}),
			converter: &geolite2_asn_csv_in{},
			want:      &geolite2_asn_csv_in{},
		},
		{
			name:      "WithInputOnlyIPType/MMDB",
			opt:       WithInputOnlyIPType(lib.IPv4),
			converter: &geolite2_country_mmdb_in{},
			want:      &geolite2_country_mmdb_in{OnlyIPType: lib.IPv4},
		},
		{
			name:      "WithInputOnlyIPType/country CSV",
			opt:       WithInputOnlyIPType(lib.IPv4),
			converter: &geolite2_country_csv_in{},
			want:      &geolite2_country_csv_in{OnlyIPType: lib.IPv4},
		},
		{
			name:      "WithInputOnlyIPType/ASN CSV",
			opt:       WithInputOnlyIPType(lib.IPv6),
			converter: &geolite2_asn_csv_in{},
			want:      &geolite2_asn_csv_in{OnlyIPType: lib.IPv6},
		},
		{
			name:      "WithIPv4File/country CSV",
			opt:       WithIPv4File(" v4.csv "),
			converter: &geolite2_country_csv_in{},
			want:      &geolite2_country_csv_in{IPv4File: "v4.csv"},
		},
		{
			name:      "WithIPv4File/ASN CSV",
			opt:       WithIPv4File(" v4.csv "),
			converter: &geolite2_asn_csv_in{},
			want:      &geolite2_asn_csv_in{IPv4File: "v4.csv"},
		},
		{
			name:      "WithIPv4File/MMDB is not supported",
			opt:       WithIPv4File("v4.csv"),
			converter: &geolite2_country_mmdb_in{},
			want:      &geolite2_country_mmdb_in{},
		},
		{
			name:      "WithIPv6File/country CSV",
			opt:       WithIPv6File(" v6.csv "),
			converter: &geolite2_country_csv_in{},
			want:      &geolite2_country_csv_in{IPv6File: "v6.csv"},
		},
		{
			name:      "WithIPv6File/ASN CSV",
			opt:       WithIPv6File(" v6.csv "),
			converter: &geolite2_asn_csv_in{},
			want:      &geolite2_asn_csv_in{IPv6File: "v6.csv"},
		},
		{
			name:      "WithIPv6File/MMDB is not supported",
			opt:       WithIPv6File("v6.csv"),
			converter: &geolite2_country_mmdb_in{},
			want:      &geolite2_country_mmdb_in{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.opt(tt.converter)
			if !reflect.DeepEqual(tt.converter, tt.want) {
				t.Fatalf("got %+v, want %+v", tt.converter, tt.want)
			}
		})
	}
}

// All formats of this package must be usable from a config file.
func TestRegisteredViaConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		wantErr bool
	}{
		{
			name: "all input formats",
			config: `{"input": [
				{"type": "maxmindMMDB", "action": "add"},
				{"type": "dbipCountryMMDB", "action": "add", "args": {"uri": "./dbip.mmdb"}},
				{"type": "ipinfoCountryMMDB", "action": "remove", "args": {"wantedList": ["cn"]}},
				{"type": "maxmindGeoLite2CountryCSV", "action": "add", "args": {"onlyIPType": "ipv4"}},
				{"type": "maxmindGeoLite2ASNCSV", "action": "add", "args": {"wantedList": {"google": [15169]}}}
			]}`,
		},
		{
			name: "all output formats",
			config: `{"output": [
				{"type": "maxmindMMDB", "action": "output"},
				{"type": "dbipCountryMMDB", "action": "output", "args": {"outputName": "dbip.mmdb"}},
				{"type": "ipinfoCountryMMDB", "action": "output", "args": {"outputDir": "./out"}}
			]}`,
		},
		{
			name:    "invalid MMDB input args",
			config:  `{"input": [{"type": "maxmindMMDB", "action": "add", "args": {"uri": 1}}]}`,
			wantErr: true,
		},
		{
			name:    "invalid DB-IP input args",
			config:  `{"input": [{"type": "dbipCountryMMDB", "action": "add", "args": {"uri": 1}}]}`,
			wantErr: true,
		},
		{
			name:    "invalid IPInfo input args",
			config:  `{"input": [{"type": "ipinfoCountryMMDB", "action": "add", "args": {"uri": 1}}]}`,
			wantErr: true,
		},
		{
			name:    "invalid country CSV input args",
			config:  `{"input": [{"type": "maxmindGeoLite2CountryCSV", "action": "add", "args": {"ipv4": 1}}]}`,
			wantErr: true,
		},
		{
			name:    "invalid ASN CSV input args",
			config:  `{"input": [{"type": "maxmindGeoLite2ASNCSV", "action": "add", "args": {"wantedList": true}}]}`,
			wantErr: true,
		},
		{
			name:    "invalid MMDB output args",
			config:  `{"output": [{"type": "maxmindMMDB", "action": "output", "args": {"outputName": 1}}]}`,
			wantErr: true,
		},
		{
			name:    "invalid DB-IP output args",
			config:  `{"output": [{"type": "dbipCountryMMDB", "action": "output", "args": {"outputName": 1}}]}`,
			wantErr: true,
		},
		{
			name:    "invalid IPInfo output args",
			config:  `{"output": [{"type": "ipinfoCountryMMDB", "action": "output", "args": {"outputName": 1}}]}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			instance, err := lib.NewInstance()
			if err != nil {
				t.Fatal(err)
			}
			err = instance.InitConfigFromBytes([]byte(tt.config))
			if (err != nil) != tt.wantErr {
				t.Fatalf("got error %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
