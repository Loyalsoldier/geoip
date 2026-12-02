package maxmind

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

const (
	testCountryCodeCSV = `geoname_id,locale_code,continent_code,continent_name,country_iso_code,country_name,is_in_european_union
1814991,en,AS,Asia,CN,China,0
6252001,en,NA,"North America", us ,"United States",0
1861060,en,AS,Asia,JP,Japan,0
6255147,en,AS,Asia,,,0
,en,AS,Asia,KR,"South Korea",0
`

	testCountryIPv4CSV = `network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast
1.0.0.0/24,1814991,6252001,,0,0,0
1.0.1.0/24, 1814991 ,,,0,0,0
2.0.0.0/16,,6252001,,0,0,0
3.0.0.0/8,,,1861060,0,0,0
4.0.0.0/8,6255147,6252001,,0,0,0
5.0.0.0/8,,,,0,0,0
6.0.0.0/8,999,,,0,0,0
`

	testCountryIPv6CSV = `network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast
2001:DB8::/32,1814991,,,0,0,0
 2400::/16 ,1861060,,,0,0,0
`
)

var testCountryCodeMap = map[string]string{
	"1814991": "CN",
	"6252001": "US",
	"1861060": "JP",
}

func TestNewGeoLite2CountryCSVIn(t *testing.T) {
	tests := []struct {
		name string
		opts []lib.InputOption
		want *geolite2_country_csv_in
	}{
		{
			name: "defaults",
			opts: []lib.InputOption{nil},
			want: &geolite2_country_csv_in{
				CountryCodeFile: defaultGeoLite2CountryCodeFile,
				IPv4File:        defaultGeoLite2CountryIPv4File,
				IPv6File:        defaultGeoLite2CountryIPv6File,
			},
		},
		{
			name: "blank files fall back to defaults",
			opts: []lib.InputOption{WithCountryCodeFile(" "), WithIPv4File(" "), WithIPv6File(" ")},
			want: &geolite2_country_csv_in{
				CountryCodeFile: defaultGeoLite2CountryCodeFile,
				IPv4File:        defaultGeoLite2CountryIPv4File,
				IPv6File:        defaultGeoLite2CountryIPv6File,
			},
		},
		{
			name: "only IPv4 file",
			opts: []lib.InputOption{WithIPv4File(" v4.csv ")},
			want: &geolite2_country_csv_in{
				CountryCodeFile: defaultGeoLite2CountryCodeFile,
				IPv4File:        "v4.csv",
			},
		},
		{
			name: "only IPv6 file",
			opts: []lib.InputOption{WithIPv6File(" v6.csv ")},
			want: &geolite2_country_csv_in{
				CountryCodeFile: defaultGeoLite2CountryCodeFile,
				IPv6File:        "v6.csv",
			},
		},
		{
			name: "all options",
			opts: []lib.InputOption{
				WithCountryCodeFile(" cc.csv "),
				WithIPv4File("v4.csv"),
				WithIPv6File("v6.csv"),
				WithInputWantedList([]string{" cn ", "US", " "}),
				WithInputOnlyIPType(lib.IPv6),
			},
			want: &geolite2_country_csv_in{
				CountryCodeFile: "cc.csv",
				IPv4File:        "v4.csv",
				IPv6File:        "v6.csv",
				Want:            map[string]bool{"CN": true, "US": true},
				OnlyIPType:      lib.IPv6,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := NewGeoLite2CountryCSVIn(lib.ActionAdd, tt.opts...)
			if err != nil {
				t.Fatal(err)
			}

			tt.want.Type = TypeGeoLite2CountryCSVIn
			tt.want.Action = lib.ActionAdd
			tt.want.Description = DescGeoLite2CountryCSVIn
			if got := converter.(*geolite2_country_csv_in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}

			if converter.GetType() != TypeGeoLite2CountryCSVIn {
				t.Errorf("GetType() = %q, want %q", converter.GetType(), TypeGeoLite2CountryCSVIn)
			}
			if converter.GetAction() != lib.ActionAdd {
				t.Errorf("GetAction() = %q, want %q", converter.GetAction(), lib.ActionAdd)
			}
			if converter.GetDescription() != DescGeoLite2CountryCSVIn {
				t.Errorf("GetDescription() = %q, want %q", converter.GetDescription(), DescGeoLite2CountryCSVIn)
			}
		})
	}
}

func TestNewGeoLite2CountryCSVInFromBytes(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    *geolite2_country_csv_in
		wantErr string
	}{
		{
			name: "no data",
			want: &geolite2_country_csv_in{
				CountryCodeFile: defaultGeoLite2CountryCodeFile,
				IPv4File:        defaultGeoLite2CountryIPv4File,
				IPv6File:        defaultGeoLite2CountryIPv6File,
				Want:            map[string]bool{},
			},
		},
		{
			name: "all fields",
			data: `{"country": " cc.csv ", "ipv4": " v4.csv ", "ipv6": " v6.csv ", "wantedList": ["cn", "us"], "onlyIPType": "ipv4"}`,
			want: &geolite2_country_csv_in{
				CountryCodeFile: "cc.csv",
				IPv4File:        "v4.csv",
				IPv6File:        "v6.csv",
				Want:            map[string]bool{"CN": true, "US": true},
				OnlyIPType:      lib.IPv4,
			},
		},
		{
			name: "only IPv6 file",
			data: `{"ipv6": "v6.csv"}`,
			want: &geolite2_country_csv_in{
				CountryCodeFile: defaultGeoLite2CountryCodeFile,
				IPv6File:        "v6.csv",
				Want:            map[string]bool{},
			},
		},
		{
			name:    "invalid JSON",
			data:    `{"country": `,
			wantErr: "[type maxmindGeoLite2CountryCSV | action remove]",
		},
		{
			name:    "wrong field type",
			data:    `{"wantedList": "cn"}`,
			wantErr: "[type maxmindGeoLite2CountryCSV | action remove]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := NewGeoLite2CountryCSVInFromBytes(lib.ActionRemove, []byte(tt.data))
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				if converter != nil {
					t.Fatalf("got converter %+v, want nil", converter)
				}
				return
			}

			tt.want.Type = TypeGeoLite2CountryCSVIn
			tt.want.Action = lib.ActionRemove
			tt.want.Description = DescGeoLite2CountryCSVIn
			if got := converter.(*geolite2_country_csv_in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestGeoLite2CountryCSVIn_Input(t *testing.T) {
	ccFile := writeTestFile(t, "cc.csv", []byte(testCountryCodeCSV))
	ipv4File := writeTestFile(t, "v4.csv", []byte(testCountryIPv4CSV))
	ipv6File := writeTestFile(t, "v6.csv", []byte(testCountryIPv6CSV))
	missingFile := ccFile + ".missing"
	srv := newTestServer(t, map[string][]byte{
		"/cc.csv": []byte(testCountryCodeCSV),
		"/v4.csv": []byte(testCountryIPv4CSV),
		"/v6.csv": []byte(testCountryIPv6CSV),
	})

	all := map[string][]string{
		"CN": {"1.0.0.0/23", "2001:db8::/32"},
		"US": {"2.0.0.0/16", "4.0.0.0/8"},
		"JP": {"3.0.0.0/8", "2400::/16"},
	}
	onlyIPv4 := map[string][]string{
		"CN": {"1.0.0.0/23"},
		"US": {"2.0.0.0/16", "4.0.0.0/8"},
		"JP": {"3.0.0.0/8"},
	}
	onlyIPv6 := map[string][]string{
		"CN": {"2001:db8::/32"},
		"JP": {"2400::/16"},
	}

	tests := []struct {
		name      string
		converter *geolite2_country_csv_in
		initial   map[string][]string
		container lib.Container // takes precedence over initial
		want      map[string][]string
		wantErr   string
	}{
		{
			name:      "add all",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: ipv4File, IPv6File: ipv6File},
			want:      all,
		},
		{
			name: "remote files",
			converter: &geolite2_country_csv_in{
				Action: lib.ActionAdd, CountryCodeFile: srv.URL + "/cc.csv", IPv4File: srv.URL + "/v4.csv", IPv6File: srv.URL + "/v6.csv",
			},
			want: all,
		},
		{
			name:      "only IPv4 file",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: ipv4File},
			want:      onlyIPv4,
		},
		{
			name:      "only IPv6 file",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv6File: ipv6File},
			want:      onlyIPv6,
		},
		{
			name: "only IPv4 type",
			converter: &geolite2_country_csv_in{
				Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: ipv4File, IPv6File: ipv6File, OnlyIPType: lib.IPv4,
			},
			want: onlyIPv4,
		},
		{
			name: "only IPv6 type",
			converter: &geolite2_country_csv_in{
				Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: ipv4File, IPv6File: ipv6File, OnlyIPType: lib.IPv6,
			},
			want: onlyIPv6,
		},
		{
			name: "wanted list",
			converter: &geolite2_country_csv_in{
				Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: ipv4File, IPv6File: ipv6File,
				Want: map[string]bool{"CN": true, "XX": true},
			},
			want: map[string][]string{"CN": {"1.0.0.0/23", "2001:db8::/32"}},
		},
		{
			name:      "add to existing entries",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv6File: ipv6File},
			initial: map[string][]string{
				"CN": {"1.0.0.0/24"},
				"KR": {"9.9.9.0/24"},
			},
			want: map[string][]string{
				"CN": {"1.0.0.0/24", "2001:db8::/32"},
				"JP": {"2400::/16"},
				"KR": {"9.9.9.0/24"},
			},
		},
		{
			name: "remove",
			converter: &geolite2_country_csv_in{
				Action: lib.ActionRemove, CountryCodeFile: ccFile, IPv4File: ipv4File, IPv6File: ipv6File,
				Want: map[string]bool{"CN": true, "JP": true},
			},
			initial: map[string][]string{
				"CN": {"1.0.0.0/22", "2001:db8::/32"},
				"JP": {"3.0.0.0/7", "2400::/15"},
				"US": {"2.0.0.0/16"},
			},
			want: map[string][]string{
				"CN": {"1.0.2.0/23"},
				"JP": {"2.0.0.0/8", "2401::/16"},
				"US": {"2.0.0.0/16"},
			},
		},
		{
			name:      "remove from non-existent entry",
			converter: &geolite2_country_csv_in{Action: lib.ActionRemove, CountryCodeFile: ccFile, IPv4File: ipv4File},
			wantErr:   "not found",
		},
		{
			name:      "container fails to add",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: ipv4File},
			container: failingContainer{lib.NewContainer()},
			wantErr:   errTestContainer.Error(),
		},
		{
			name:      "unknown action",
			converter: &geolite2_country_csv_in{Action: lib.Action("unknown"), CountryCodeFile: ccFile, IPv4File: ipv4File},
			wantErr:   lib.ErrUnknownAction.Error(),
		},
		{
			name: "no entry is generated",
			converter: &geolite2_country_csv_in{
				Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: ipv4File, Want: map[string]bool{"XX": true},
			},
			wantErr: "no entry is generated",
		},
		{
			name:      "no IP files",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: ccFile},
			wantErr:   "no entry is generated",
		},
		{
			name:      "country code file does not exist",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: missingFile, IPv4File: ipv4File},
			wantErr:   "action add]",
		},
		{
			name:      "IPv4 file does not exist",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: missingFile, IPv6File: ipv6File},
			wantErr:   "action add]",
		},
		{
			name:      "IPv6 file does not exist",
			converter: &geolite2_country_csv_in{Action: lib.ActionAdd, CountryCodeFile: ccFile, IPv4File: ipv4File, IPv6File: missingFile},
			wantErr:   "action add]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.converter.Type = TypeGeoLite2CountryCSVIn
			container := tt.container
			if container == nil {
				container = newTestContainer(t, tt.initial)
			}

			got, err := tt.converter.Input(container)
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				assertErr(t, err, "[type maxmindGeoLite2CountryCSV")
				if got != nil {
					t.Fatalf("got container %v, want nil", got)
				}
				return
			}
			assertContainer(t, got, tt.want)
		})
	}
}

func TestGeoLite2CountryCSVIn_GetCountryCode(t *testing.T) {
	srv := newTestServer(t, map[string][]byte{"/cc.csv": []byte(testCountryCodeCSV)})

	tests := []struct {
		name    string
		content string // written to a file when uri is empty
		uri     string
		want    map[string]string
		wantErr string
	}{
		{
			name:    "local file",
			content: testCountryCodeCSV,
			want:    testCountryCodeMap,
		},
		{
			name: "remote file",
			uri:  srv.URL + "/cc.csv",
			want: testCountryCodeMap,
		},
		{
			name: "remote file with uppercase scheme",
			uri:  strings.Replace(srv.URL, "http://", "HTTP://", 1) + "/cc.csv",
			want: testCountryCodeMap,
		},
		{
			name:    "remote file not found",
			uri:     srv.URL + "/missing.csv",
			wantErr: "failed to get remote content",
		},
		{
			name:    "malformed CSV",
			content: "a,b,c,d,e\n1,\"en,AS,Asia,CN\n",
			wantErr: "parse error",
		},
		{
			name:    "empty file",
			content: "",
			wantErr: "empty country code file",
		},
		{
			name:    "too few fields",
			content: "geoname_id,locale_code,continent_code,continent_name\n1814991,en,AS,Asia\n",
			wantErr: "invalid record",
		},
		{
			name:    "header only",
			content: "geoname_id,locale_code,continent_code,continent_name,country_iso_code\n",
			wantErr: "invalid country code data",
		},
		{
			name:    "no valid record",
			content: "geoname_id,locale_code,continent_code,continent_name,country_iso_code\n6255147,en,AS,Asia,\n,en,AS,Asia,KR\n",
			wantErr: "invalid country code data",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uri := tt.uri
			if uri == "" {
				uri = writeTestFile(t, "cc.csv", []byte(tt.content))
			}

			g := &geolite2_country_csv_in{CountryCodeFile: uri}
			got, err := g.getCountryCode()
			assertErr(t, err, tt.wantErr)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("file does not exist", func(t *testing.T) {
		g := &geolite2_country_csv_in{CountryCodeFile: writeTestFile(t, "cc.csv", nil) + ".missing"}
		if got, err := g.getCountryCode(); err == nil || got != nil {
			t.Fatalf("got %v and error %v, want nil and an error", got, err)
		}
	})
}

func TestGeoLite2CountryCSVIn_Process(t *testing.T) {
	srv := newTestServer(t, map[string][]byte{"/v6.csv": []byte(testCountryIPv6CSV)})

	finalizedEntry := newTestEntry(t, "CN", "9.9.9.0/24")
	if _, err := finalizedEntry.MarshalText(); err != nil {
		t.Fatal(err)
	}

	const header = "network,geoname_id,registered_country_geoname_id,represented_country_geoname_id\n"

	tests := []struct {
		name    string
		content string // written to a file when uri is empty
		uri     string
		ccMap   map[string]string
		wanted  map[string]bool
		entries map[string]lib.Entry
		want    map[string][]string
		wantErr string
		wantIs  error
	}{
		{
			name:    "local file",
			content: testCountryIPv4CSV,
			ccMap:   testCountryCodeMap,
			entries: map[string]lib.Entry{},
			want: map[string][]string{
				"CN": {"1.0.0.0/23"},
				"US": {"2.0.0.0/16", "4.0.0.0/8"},
				"JP": {"3.0.0.0/8"},
			},
		},
		{
			name:    "remote file",
			uri:     srv.URL + "/v6.csv",
			ccMap:   testCountryCodeMap,
			entries: map[string]lib.Entry{},
			want: map[string][]string{
				"CN": {"2001:db8::/32"},
				"JP": {"2400::/16"},
			},
		},
		{
			name:    "append to existing entries",
			content: testCountryIPv4CSV,
			ccMap:   testCountryCodeMap,
			wanted:  map[string]bool{"CN": true},
			entries: map[string]lib.Entry{
				"CN": newTestEntry(t, "CN", "9.9.9.0/24"),
				"KR": newTestEntry(t, "KR", "7.7.7.0/24"),
			},
			want: map[string][]string{
				"CN": {"1.0.0.0/23", "9.9.9.0/24"},
				"KR": {"7.7.7.0/24"},
			},
		},
		{
			name:    "comment and plain IP are accepted as network",
			content: header + "# comment,1814991,,\n1.1.1.1,1814991,,\n",
			ccMap:   testCountryCodeMap,
			entries: map[string]lib.Entry{},
			want:    map[string][]string{"CN": {"1.1.1.1/32"}},
		},
		{
			name:    "empty file",
			content: "",
			ccMap:   testCountryCodeMap,
			entries: map[string]lib.Entry{},
			want:    map[string][]string{},
		},
		{
			name:    "header only",
			content: header,
			ccMap:   testCountryCodeMap,
			entries: map[string]lib.Entry{},
			want:    map[string][]string{},
		},
		{
			name:    "nil entries",
			content: testCountryIPv4CSV,
			ccMap:   testCountryCodeMap,
		},
		{
			name:    "empty country code map",
			content: testCountryIPv4CSV,
			ccMap:   map[string]string{},
			wantErr: "invalid country code data",
		},
		{
			name:    "remote file not found",
			uri:     srv.URL + "/missing.csv",
			ccMap:   testCountryCodeMap,
			wantErr: "failed to get remote content",
		},
		{
			name:    "inconsistent number of fields",
			content: header + "1.0.0.0/24,1814991\n",
			ccMap:   testCountryCodeMap,
			wantErr: "wrong number of fields",
		},
		{
			name:    "too few fields",
			content: "network,geoname_id,registered_country_geoname_id\n1.0.0.0/24,1814991,\n",
			ccMap:   testCountryCodeMap,
			wantErr: "invalid record",
		},
		{
			name:    "invalid CIDR",
			content: header + "1.0.0.0/33,1814991,,\n",
			ccMap:   testCountryCodeMap,
			entries: map[string]lib.Entry{},
			wantIs:  lib.ErrInvalidCIDR,
		},
		{
			name:    "invalid IP",
			content: header + "not-an-ip,1814991,,\n",
			ccMap:   testCountryCodeMap,
			entries: map[string]lib.Entry{},
			wantIs:  lib.ErrInvalidIP,
		},
		{
			name:    "finalized entry",
			content: testCountryIPv4CSV,
			ccMap:   testCountryCodeMap,
			entries: map[string]lib.Entry{"CN": finalizedEntry},
			wantIs:  lib.ErrFinalEntry,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uri := tt.uri
			if uri == "" {
				uri = writeTestFile(t, "blocks.csv", []byte(tt.content))
			}

			g := &geolite2_country_csv_in{Want: tt.wanted}
			err := g.process(uri, tt.ccMap, tt.entries)

			if tt.wantIs != nil {
				if !errors.Is(err, tt.wantIs) {
					t.Fatalf("got error %v, want %v", err, tt.wantIs)
				}
				return
			}
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" || tt.entries == nil {
				return
			}
			assertEntries(t, tt.entries, tt.want)
		})
	}

	t.Run("file does not exist", func(t *testing.T) {
		g := &geolite2_country_csv_in{}
		file := writeTestFile(t, "blocks.csv", nil) + ".missing"
		if err := g.process(file, testCountryCodeMap, map[string]lib.Entry{}); err == nil {
			t.Fatal("got nil error, want an error")
		}
	})
}
