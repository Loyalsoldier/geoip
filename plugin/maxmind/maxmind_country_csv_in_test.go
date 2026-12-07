package maxmind

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

const (
	countryCodeCSV = `geoname_id,locale_code,continent_code,continent_name,country_iso_code,country_name,is_in_european_union
1814991,en,AS,Asia,CN,China,0
6252001,en,NA,"North America", us ,"United States",0
1861060,en,AS,Asia,jp,Japan,0
2921044,en,EU,Europe,DE,Germany,1
6255148,en,EU,Europe,,,0
,en,AS,Asia,XX,Nowhere,0
`

	countryIPv4CSV = `network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast
1.0.0.0/24,1814991,1814991,,0,0,
1.0.2.0/23, 1814991 ,6252001,,0,0,
8.8.8.0/24,,6252001,1861060,0,0,
9.9.9.0/24,,,1861060,0,0,
5.5.5.0/24,6255148,2921044,,0,0,
6.6.6.0/24,6255148,,,0,0,
7.7.7.0/24,,,,0,0,
7.7.8.0/24,999,999,999,0,0,
`

	countryIPv6CSV = `network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast
 2001:DB8::/32 ,1814991,1814991,,0,0,
2001:4860::/32,6252001,6252001,,0,0,
`
)

var (
	countryCodeMap = map[string]string{
		"1814991": "CN",
		"6252001": "US",
		"1861060": "JP",
		"2921044": "DE",
	}

	countryCSVIPv4Entries = map[string][]string{
		"CN": {"1.0.0.0/24", "1.0.2.0/23"},
		"US": {"8.8.8.0/24"},
		"JP": {"9.9.9.0/24"},
		"DE": {"5.5.5.0/24"},
	}

	countryCSVIPv6Entries = map[string][]string{
		"CN": {"2001:db8::/32"},
		"US": {"2001:4860::/32"},
	}

	countryCSVEntries = map[string][]string{
		"CN": {"1.0.0.0/24", "1.0.2.0/23", "2001:db8::/32"},
		"US": {"8.8.8.0/24", "2001:4860::/32"},
		"JP": {"9.9.9.0/24"},
		"DE": {"5.5.5.0/24"},
	}
)

func TestCountryCSVInConstructors(t *testing.T) {
	base := geolite2_country_csv_in{
		Type:        TypeGeoLite2CountryCSVIn,
		Description: DescGeoLite2CountryCSVIn,
	}
	with := func(action lib.Action, modify func(*geolite2_country_csv_in)) *geolite2_country_csv_in {
		g := base
		g.Action = action
		modify(&g)
		return &g
	}

	tests := []struct {
		name    string
		create  func() (lib.InputConverter, error)
		want    *geolite2_country_csv_in
		wantErr string
	}{
		{
			name:   "defaults",
			create: func() (lib.InputConverter, error) { return NewGeoLite2CountryCSVIn(lib.ActionAdd) },
			want: with(lib.ActionAdd, func(g *geolite2_country_csv_in) {
				g.CountryCodeFile = defaultGeoLite2CountryCodeFile
				g.IPv4File = defaultGeoLite2CountryIPv4File
				g.IPv6File = defaultGeoLite2CountryIPv6File
			}),
		},
		{
			name:   "nil option is ignored",
			create: func() (lib.InputConverter, error) { return NewGeoLite2CountryCSVIn(lib.ActionRemove, nil) },
			want: with(lib.ActionRemove, func(g *geolite2_country_csv_in) {
				g.CountryCodeFile = defaultGeoLite2CountryCodeFile
				g.IPv4File = defaultGeoLite2CountryIPv4File
				g.IPv6File = defaultGeoLite2CountryIPv6File
			}),
		},
		{
			name: "all options",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2CountryCSVIn(lib.ActionAdd,
					WithCountryCodeFile(" cc.csv "),
					WithIPv4File(" v4.csv "),
					WithIPv6File(" v6.csv "),
					WithInputWantedList([]string{"cn", " us "}),
					WithInputOnlyIPType(lib.IPv4),
				)
			},
			want: with(lib.ActionAdd, func(g *geolite2_country_csv_in) {
				g.CountryCodeFile = "cc.csv"
				g.IPv4File = "v4.csv"
				g.IPv6File = "v6.csv"
				g.Want = map[string]bool{"CN": true, "US": true}
				g.OnlyIPType = lib.IPv4
			}),
		},
		{
			name: "only ipv4 file",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2CountryCSVIn(lib.ActionAdd, WithIPv4File("v4.csv"))
			},
			want: with(lib.ActionAdd, func(g *geolite2_country_csv_in) {
				g.CountryCodeFile = defaultGeoLite2CountryCodeFile
				g.IPv4File = "v4.csv"
			}),
		},
		{
			name: "only ipv6 file",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2CountryCSVIn(lib.ActionAdd, WithIPv6File("v6.csv"))
			},
			want: with(lib.ActionAdd, func(g *geolite2_country_csv_in) {
				g.CountryCodeFile = defaultGeoLite2CountryCodeFile
				g.IPv6File = "v6.csv"
			}),
		},
		{
			name:   "from nil bytes",
			create: func() (lib.InputConverter, error) { return NewGeoLite2CountryCSVInFromBytes(lib.ActionAdd, nil) },
			want: with(lib.ActionAdd, func(g *geolite2_country_csv_in) {
				g.CountryCodeFile = defaultGeoLite2CountryCodeFile
				g.IPv4File = defaultGeoLite2CountryIPv4File
				g.IPv6File = defaultGeoLite2CountryIPv6File
				g.Want = map[string]bool{}
			}),
		},
		{
			name: "from full config",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2CountryCSVInFromBytes(lib.ActionRemove, []byte(`{
					"country": " cc.csv ",
					"ipv4": " v4.csv ",
					"ipv6": " v6.csv ",
					"wantedList": ["cn", "JP"],
					"onlyIPType": "ipv6"
				}`))
			},
			want: with(lib.ActionRemove, func(g *geolite2_country_csv_in) {
				g.CountryCodeFile = "cc.csv"
				g.IPv4File = "v4.csv"
				g.IPv6File = "v6.csv"
				g.Want = map[string]bool{"CN": true, "JP": true}
				g.OnlyIPType = lib.IPv6
			}),
		},
		{
			name: "from invalid json",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2CountryCSVInFromBytes(lib.ActionAdd, []byte(`{"ipv4":`))
			},
			wantErr: "[type maxmindGeoLite2CountryCSV | action add]",
		},
		{
			name: "from json of wrong type",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2CountryCSVInFromBytes(lib.ActionAdd, []byte(`{"ipv4":1}`))
			},
			wantErr: "[type maxmindGeoLite2CountryCSV | action add]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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
			if got.GetType() != TypeGeoLite2CountryCSVIn || got.GetAction() != tt.want.Action || got.GetDescription() != DescGeoLite2CountryCSVIn {
				t.Fatalf("unexpected getters: type %q, action %q, description %q", got.GetType(), got.GetAction(), got.GetDescription())
			}
		})
	}
}

func TestCountryCSVInInput(t *testing.T) {
	const errPrefix = "[type maxmindGeoLite2CountryCSV | action add] "

	tests := []struct {
		name string
		// A nil file content means the corresponding file is not specified.
		countryCode *string
		ipv4        *string
		ipv6        *string
		action      lib.Action
		opts        []lib.InputOption
		container   map[string][]string
		want        map[string][]string
		wantErr     string
	}{
		{
			name: "add ipv4 and ipv6", ipv4: new(countryIPv4CSV), ipv6: new(countryIPv6CSV), action: lib.ActionAdd,
			want: countryCSVEntries,
		},
		{
			name: "add ipv4 file only", ipv4: new(countryIPv4CSV), action: lib.ActionAdd,
			want: countryCSVIPv4Entries,
		},
		{
			name: "add ipv6 file only", ipv6: new(countryIPv6CSV), action: lib.ActionAdd,
			want: countryCSVIPv6Entries,
		},
		{
			name: "add wanted list", ipv4: new(countryIPv4CSV), ipv6: new(countryIPv6CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputWantedList([]string{"us", " jp ", "zz"})},
			want: map[string][]string{
				"US": {"8.8.8.0/24", "2001:4860::/32"},
				"JP": {"9.9.9.0/24"},
			},
		},
		{
			name: "add only ipv4", ipv4: new(countryIPv4CSV), ipv6: new(countryIPv6CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputOnlyIPType(lib.IPv4)},
			want: countryCSVIPv4Entries,
		},
		{
			name: "add only ipv6", ipv4: new(countryIPv4CSV), ipv6: new(countryIPv6CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputOnlyIPType(lib.IPv6)},
			want: countryCSVIPv6Entries,
		},
		{
			name: "add merges into existing entries", ipv4: new(countryIPv4CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputWantedList([]string{"CN"})},
			container: map[string][]string{
				"CN":    {"1.0.1.0/24"},
				"OTHER": {"192.0.2.0/24"},
			},
			want: map[string][]string{
				"CN":    {"1.0.0.0/22"},
				"OTHER": {"192.0.2.0/24"},
			},
		},
		{
			name: "remove", ipv4: new(countryIPv4CSV), ipv6: new(countryIPv6CSV), action: lib.ActionRemove,
			opts: []lib.InputOption{WithInputWantedList([]string{"CN", "US"})},
			container: map[string][]string{
				"CN":    {"1.0.0.0/22", "2001:db8::/32", "2001:db9::/32"},
				"US":    {"8.8.4.0/24", "8.8.8.0/24"},
				"OTHER": {"1.0.0.0/24"},
			},
			want: map[string][]string{
				"CN":    {"1.0.1.0/24", "2001:db9::/32"},
				"US":    {"8.8.4.0/24"},
				"OTHER": {"1.0.0.0/24"},
			},
		},
		{
			name: "remove only ipv6", ipv4: new(countryIPv4CSV), ipv6: new(countryIPv6CSV), action: lib.ActionRemove,
			opts: []lib.InputOption{WithInputWantedList([]string{"CN"}), WithInputOnlyIPType(lib.IPv6)},
			container: map[string][]string{
				"CN": {"1.0.0.0/22", "2001:db8::/32", "2001:db9::/32"},
			},
			want: map[string][]string{
				"CN": {"1.0.0.0/22", "2001:db9::/32"},
			},
		},
		{
			name: "remove from missing entry", ipv4: new(countryIPv4CSV), action: lib.ActionRemove,
			opts:    []lib.InputOption{WithInputWantedList([]string{"CN"})},
			wantErr: "[type maxmindGeoLite2CountryCSV | action remove] entry CN not found",
		},
		{
			name: "unknown action", ipv4: new(countryIPv4CSV), action: lib.Action("unknown"),
			wantErr: "[type maxmindGeoLite2CountryCSV | action unknown] " + lib.ErrUnknownAction.Error(),
		},
		{
			name: "no entry is generated", ipv4: new(countryIPv4CSV), ipv6: new(countryIPv6CSV), action: lib.ActionAdd,
			opts:    []lib.InputOption{WithInputWantedList([]string{"ZZ"})},
			wantErr: errPrefix + "no entry is generated",
		},
		{
			name: "empty country code file", countryCode: new(""), ipv4: new(countryIPv4CSV), action: lib.ActionAdd,
			wantErr: errPrefix + "empty country code file",
		},
		{
			name: "country code file with header only", countryCode: new("geoname_id,locale_code,continent_code,continent_name,country_iso_code\n"),
			ipv4: new(countryIPv4CSV), action: lib.ActionAdd,
			wantErr: errPrefix + "invalid country code data",
		},
		{
			name: "country code file without usable record", countryCode: new("geoname_id,locale_code,continent_code,continent_name,country_iso_code\n1,en,AS,Asia,\n,en,AS,Asia,CN\n"),
			ipv4: new(countryIPv4CSV), action: lib.ActionAdd,
			wantErr: errPrefix + "invalid country code data",
		},
		{
			name: "country code file with too few fields", countryCode: new("geoname_id,locale_code,continent_code\n1814991,en,AS\n"),
			ipv4: new(countryIPv4CSV), action: lib.ActionAdd,
			wantErr: errPrefix + "invalid record: [1814991 en AS]",
		},
		{
			name: "malformed country code file", countryCode: new("geoname_id,locale_code\n1814991,en,AS,Asia,CN\n"),
			ipv4: new(countryIPv4CSV), action: lib.ActionAdd,
			wantErr: errPrefix + "record on line 2: wrong number of fields",
		},
		{
			name: "empty ipv4 file", ipv4: new(""), ipv6: new(countryIPv6CSV), action: lib.ActionAdd,
			wantErr: errPrefix + "failed to read country CSV header: EOF",
		},
		{
			name: "empty ipv6 file", ipv4: new(countryIPv4CSV), ipv6: new(""), action: lib.ActionAdd,
			wantErr: errPrefix + "failed to read country CSV header: EOF",
		},
		{
			name: "ipv4 file with header only", ipv4: new("network,geoname_id\n"), action: lib.ActionAdd,
			wantErr: errPrefix + "no entry is generated",
		},
		{
			name: "malformed ipv4 file", ipv4: new("network,geoname_id\n1.0.0.0/24,1814991,1814991,\n"), action: lib.ActionAdd,
			wantErr: errPrefix + "record on line 2: wrong number of fields",
		},
		{
			name: "ipv4 file with too few fields", ipv4: new("network,geoname_id,registered\n1.0.0.0/24,1814991,1814991\n"), action: lib.ActionAdd,
			wantErr: errPrefix + "invalid record: [1.0.0.0/24 1814991 1814991]",
		},
		{
			name: "ipv4 file with invalid CIDR", ipv4: new("network,geoname_id,registered,represented\n1.0.0.0/33,1814991,,\n"), action: lib.ActionAdd,
			wantErr: errPrefix + lib.ErrInvalidCIDR.Error(),
		},
		{
			name: "ipv6 file with invalid CIDR", ipv4: new(countryIPv4CSV), ipv6: new("network,geoname_id,registered,represented\nnot-an-ip,1814991,,\n"), action: lib.ActionAdd,
			wantErr: errPrefix + lib.ErrInvalidIP.Error(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			countryCode := countryCodeCSV
			if tt.countryCode != nil {
				countryCode = *tt.countryCode
			}
			opts := []lib.InputOption{WithCountryCodeFile(writeTempFile(t, "cc.csv", []byte(countryCode)))}
			if tt.ipv4 != nil {
				opts = append(opts, WithIPv4File(writeTempFile(t, "v4.csv", []byte(*tt.ipv4))))
			}
			if tt.ipv6 != nil {
				opts = append(opts, WithIPv6File(writeTempFile(t, "v6.csv", []byte(*tt.ipv6))))
			}

			converter, err := NewGeoLite2CountryCSVIn(tt.action, append(opts, tt.opts...)...)
			if err != nil {
				t.Fatal(err)
			}

			container := newContainerWith(t, tt.container)
			got, err := converter.Input(container)
			if assertError(t, err, tt.wantErr) {
				if got != nil {
					t.Fatalf("expected nil container on error, got %v", got)
				}
				return
			}
			if got != container {
				t.Fatal("Input should return the container passed in")
			}
			assertContainer(t, got, tt.want)
		})
	}
}

func TestCountryCSVInInputContainerErrors(t *testing.T) {
	opts := []lib.InputOption{
		WithCountryCodeFile(writeTempFile(t, "cc.csv", []byte(countryCodeCSV))),
		WithIPv4File(writeTempFile(t, "v4.csv", []byte(countryIPv4CSV))),
	}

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
			converter, err := NewGeoLite2CountryCSVIn(tt.action, opts...)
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
			assertError(t, err, "[type maxmindGeoLite2CountryCSV | action "+string(tt.action)+"]")
		})
	}
}

func TestCountryCSVInInputFileLocations(t *testing.T) {
	baseURL := newFileServer(t, map[string][]byte{
		"/cc.csv": []byte(countryCodeCSV),
		"/v4.csv": []byte(countryIPv4CSV),
		"/v6.csv": []byte(countryIPv6CSV),
	})
	upperURL := strings.Replace(baseURL, "http://", "HTTP://", 1)
	localCC := writeTempFile(t, "cc.csv", []byte(countryCodeCSV))
	localV4 := writeTempFile(t, "v4.csv", []byte(countryIPv4CSV))
	localV6 := writeTempFile(t, "v6.csv", []byte(countryIPv6CSV))

	tests := []struct {
		name    string
		cc      string
		ipv4    string
		ipv6    string
		wantErr string
	}{
		{name: "all local", cc: localCC, ipv4: localV4, ipv6: localV6},
		{name: "all remote", cc: baseURL + "/cc.csv", ipv4: baseURL + "/v4.csv", ipv6: baseURL + "/v6.csv"},
		{name: "remote with uppercase scheme", cc: upperURL + "/cc.csv", ipv4: upperURL + "/v4.csv", ipv6: upperURL + "/v6.csv"},
		{name: "missing local country code file", cc: missingFile(t), ipv4: localV4, ipv6: localV6, wantErr: "[type maxmindGeoLite2CountryCSV | action add]"},
		{name: "missing local ipv4 file", cc: localCC, ipv4: missingFile(t), ipv6: localV6, wantErr: "[type maxmindGeoLite2CountryCSV | action add]"},
		{name: "missing local ipv6 file", cc: localCC, ipv4: localV4, ipv6: missingFile(t), wantErr: "[type maxmindGeoLite2CountryCSV | action add]"},
		{name: "missing remote country code file", cc: baseURL + "/missing.csv", ipv4: localV4, ipv6: localV6, wantErr: "failed to get remote content"},
		{name: "missing remote ipv4 file", cc: localCC, ipv4: baseURL + "/missing.csv", ipv6: localV6, wantErr: "failed to get remote content"},
		{name: "missing remote ipv6 file", cc: localCC, ipv4: localV4, ipv6: baseURL + "/missing.csv", wantErr: "failed to get remote content"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := NewGeoLite2CountryCSVIn(lib.ActionAdd, WithCountryCodeFile(tt.cc), WithIPv4File(tt.ipv4), WithIPv6File(tt.ipv6))
			if err != nil {
				t.Fatal(err)
			}
			got, err := converter.Input(lib.NewContainer())
			if assertError(t, err, tt.wantErr) {
				return
			}
			assertContainer(t, got, countryCSVEntries)
		})
	}
}

func TestCountryCSVInGetCountryCode(t *testing.T) {
	g := &geolite2_country_csv_in{CountryCodeFile: writeTempFile(t, "cc.csv", []byte(countryCodeCSV))}
	got, err := g.getCountryCode()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(countryCodeMap) || !reflect.DeepEqual(got, countryCodeMap) {
		t.Fatalf("country code map mismatch:\n got: %v\nwant: %v", got, countryCodeMap)
	}
}

func TestCountryCSVInProcess(t *testing.T) {
	ipv4File := writeTempFile(t, "v4.csv", []byte(countryIPv4CSV))

	tests := []struct {
		name    string
		ccMap   map[string]string
		entries map[string]lib.Entry
		want    map[string][]string
		wantErr string
	}{
		{name: "nil country code map", entries: map[string]lib.Entry{}, wantErr: "invalid country code data"},
		{name: "empty country code map", ccMap: map[string]string{}, entries: map[string]lib.Entry{}, wantErr: "invalid country code data"},
		{name: "nil entries", ccMap: countryCodeMap},
		{name: "fresh entries", ccMap: countryCodeMap, entries: map[string]lib.Entry{}, want: countryCSVIPv4Entries},
		{
			name:    "existing entries",
			ccMap:   countryCodeMap,
			entries: map[string]lib.Entry{"CN": newEntryWith(t, "CN", "1.0.1.0/24")},
			want: map[string][]string{
				"CN": {"1.0.0.0/22"},
				"US": {"8.8.8.0/24"},
				"JP": {"9.9.9.0/24"},
				"DE": {"5.5.5.0/24"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_country_csv_in{}
			err := g.process(ipv4File, tt.ccMap, tt.entries)
			if assertError(t, err, tt.wantErr) {
				return
			}
			assertEntries(t, tt.entries, tt.want)
		})
	}
}
