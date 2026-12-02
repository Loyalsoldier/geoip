package maxmind

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

const (
	testASNIPv4CSV = `network,autonomous_system_number,autonomous_system_organization
1.0.0.0/24,13335,CLOUDFLARENET
1.0.1.0/24, 13335 ,CLOUDFLARENET
8.8.8.0/24,15169,GOOGLE
9.9.9.0/24,19281,"Quad9, Inc"
`

	testASNIPv6CSV = `network,autonomous_system_number,autonomous_system_organization
2606:4700::/32,13335,CLOUDFLARENET
 2001:4860::/32 ,15169,GOOGLE
`
)

func TestNewGeoLite2ASNCSVIn(t *testing.T) {
	tests := []struct {
		name string
		opts []lib.InputOption
		want *geolite2_asn_csv_in
	}{
		{
			name: "defaults",
			opts: []lib.InputOption{nil},
			want: &geolite2_asn_csv_in{
				IPv4File: defaultGeoLite2ASNCSVIPv4File,
				IPv6File: defaultGeoLite2ASNCSVIPv6File,
			},
		},
		{
			name: "blank files fall back to defaults",
			opts: []lib.InputOption{WithIPv4File(" "), WithIPv6File(" ")},
			want: &geolite2_asn_csv_in{
				IPv4File: defaultGeoLite2ASNCSVIPv4File,
				IPv6File: defaultGeoLite2ASNCSVIPv6File,
			},
		},
		{
			name: "only IPv4 file",
			opts: []lib.InputOption{WithIPv4File(" v4.csv ")},
			want: &geolite2_asn_csv_in{IPv4File: "v4.csv"},
		},
		{
			name: "only IPv6 file",
			opts: []lib.InputOption{WithIPv6File(" v6.csv ")},
			want: &geolite2_asn_csv_in{IPv6File: "v6.csv"},
		},
		{
			name: "all options",
			opts: []lib.InputOption{
				WithIPv4File("v4.csv"),
				WithIPv6File("v6.csv"),
				WithGeoLite2ASNCSVWantedList([]uint{13335}),
				WithInputOnlyIPType(lib.IPv4),
				// Options of other input formats are ignored
				WithInputWantedList([]string{"cn"}),
			},
			want: &geolite2_asn_csv_in{
				IPv4File:   "v4.csv",
				IPv6File:   "v6.csv",
				Want:       map[string][]string{"13335": {"AS13335"}},
				OnlyIPType: lib.IPv4,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := NewGeoLite2ASNCSVIn(lib.ActionAdd, tt.opts...)
			if err != nil {
				t.Fatal(err)
			}

			tt.want.Type = TypeGeoLite2ASNCSVIn
			tt.want.Action = lib.ActionAdd
			tt.want.Description = DescGeoLite2ASNCSVIn
			if got := converter.(*geolite2_asn_csv_in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}

			if converter.GetType() != TypeGeoLite2ASNCSVIn {
				t.Errorf("GetType() = %q, want %q", converter.GetType(), TypeGeoLite2ASNCSVIn)
			}
			if converter.GetAction() != lib.ActionAdd {
				t.Errorf("GetAction() = %q, want %q", converter.GetAction(), lib.ActionAdd)
			}
			if converter.GetDescription() != DescGeoLite2ASNCSVIn {
				t.Errorf("GetDescription() = %q, want %q", converter.GetDescription(), DescGeoLite2ASNCSVIn)
			}
		})
	}
}

func TestNewGeoLite2ASNCSVInFromBytes(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    *geolite2_asn_csv_in
		wantErr string
	}{
		{
			name: "no data",
			want: &geolite2_asn_csv_in{
				IPv4File: defaultGeoLite2ASNCSVIPv4File,
				IPv6File: defaultGeoLite2ASNCSVIPv6File,
				Want:     map[string][]string{},
			},
		},
		{
			name: "files and IP type",
			data: `{"ipv4": " v4.csv ", "ipv6": " v6.csv ", "onlyIPType": "ipv6"}`,
			want: &geolite2_asn_csv_in{
				IPv4File:   "v4.csv",
				IPv6File:   "v6.csv",
				Want:       map[string][]string{},
				OnlyIPType: lib.IPv6,
			},
		},
		{
			name: "wanted list of numbers",
			data: `{"ipv4": "v4.csv", "wantedList": [13335, 15169]}`,
			want: &geolite2_asn_csv_in{
				IPv4File: "v4.csv",
				Want:     map[string][]string{"13335": {"AS13335"}, "15169": {"AS15169"}},
			},
		},
		{
			name: "wanted list of strings",
			data: `{"ipv6": "v6.csv", "wantedList": ["AS13335", "15169"]}`,
			want: &geolite2_asn_csv_in{
				IPv6File: "v6.csv",
				Want:     map[string][]string{"13335": {"AS13335"}, "15169": {"AS15169"}},
			},
		},
		{
			name: "wanted map of numbers",
			data: `{"ipv4": "v4.csv", "wantedList": {"cdn": [13335, 15169], "google": [15169]}}`,
			want: &geolite2_asn_csv_in{
				IPv4File: "v4.csv",
				Want:     map[string][]string{"13335": {"CDN"}, "15169": {"CDN", "GOOGLE"}},
			},
		},
		{
			name: "wanted map of strings",
			data: `{"ipv4": "v4.csv", "wantedList": {"cdn": ["AS13335"], "google": ["as15169"]}}`,
			want: &geolite2_asn_csv_in{
				IPv4File: "v4.csv",
				Want:     map[string][]string{"13335": {"CDN"}, "15169": {"GOOGLE"}},
			},
		},
		{
			name:    "invalid JSON",
			data:    `{"ipv4": `,
			wantErr: "[type maxmindGeoLite2ASNCSV | action remove]",
		},
		{
			name:    "wanted list of mixed types",
			data:    `{"wantedList": [13335, "AS15169"]}`,
			wantErr: "invalid JSON config for `wantedList`",
		},
		{
			name:    "wanted list of wrong type",
			data:    `{"wantedList": "AS13335"}`,
			wantErr: "invalid JSON config for `wantedList`",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := NewGeoLite2ASNCSVInFromBytes(lib.ActionRemove, []byte(tt.data))
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				if converter != nil {
					t.Fatalf("got converter %+v, want nil", converter)
				}
				return
			}

			tt.want.Type = TypeGeoLite2ASNCSVIn
			tt.want.Action = lib.ActionRemove
			tt.want.Description = DescGeoLite2ASNCSVIn
			if got := converter.(*geolite2_asn_csv_in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestGeoLite2ASNCSVWantedList_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    GeoLite2ASNCSVWantedList
		wantErr string
	}{
		{
			name: "blank",
			data: "  ",
		},
		{
			name: "null",
			data: "null",
		},
		{
			name: "empty array",
			data: "[]",
		},
		{
			name: "empty object",
			data: "{}",
		},
		{
			name: "array of numbers",
			data: " [13335, 15169] ",
			want: GeoLite2ASNCSVWantedList{TypeSliceNum: []uint{13335, 15169}},
		},
		{
			name: "array of strings",
			data: `["AS13335", "15169"]`,
			want: GeoLite2ASNCSVWantedList{TypeSliceStr: []string{"AS13335", "15169"}},
		},
		{
			name: "object of numbers",
			data: `{"cdn": [13335, 15169], "google": [15169]}`,
			want: GeoLite2ASNCSVWantedList{TypeMapNum: map[string][]uint{"cdn": {13335, 15169}, "google": {15169}}},
		},
		{
			name: "object of strings",
			data: `{"cdn": ["AS13335"], "google": ["15169"]}`,
			want: GeoLite2ASNCSVWantedList{TypeMapStr: map[string][]string{"cdn": {"AS13335"}, "google": {"15169"}}},
		},
		{
			name:    "array of mixed types",
			data:    `[13335, "AS15169"]`,
			wantErr: "invalid JSON config for `wantedList`",
		},
		{
			name:    "negative number",
			data:    `[-1]`,
			wantErr: "invalid JSON config for `wantedList`",
		},
		{
			name:    "scalar",
			data:    `true`,
			wantErr: "invalid JSON config for `wantedList`",
		},
		{
			name:    "malformed JSON",
			data:    `[13335`,
			wantErr: "invalid JSON config for `wantedList`",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Stale data must be reset before unmarshalling
			got := GeoLite2ASNCSVWantedList{
				TypeSliceNum: []uint{1},
				TypeSliceStr: []string{"AS1"},
				TypeMapNum:   map[string][]uint{"stale": {1}},
				TypeMapStr:   map[string][]string{"stale": {"AS1"}},
			}

			err := got.UnmarshalJSON([]byte(tt.data))
			assertErr(t, err, tt.wantErr)

			if !slices.Equal(got.TypeSliceNum, tt.want.TypeSliceNum) {
				t.Errorf("TypeSliceNum: got %v, want %v", got.TypeSliceNum, tt.want.TypeSliceNum)
			}
			if !slices.Equal(got.TypeSliceStr, tt.want.TypeSliceStr) {
				t.Errorf("TypeSliceStr: got %v, want %v", got.TypeSliceStr, tt.want.TypeSliceStr)
			}
			if !maps.EqualFunc(got.TypeMapNum, tt.want.TypeMapNum, slices.Equal) {
				t.Errorf("TypeMapNum: got %v, want %v", got.TypeMapNum, tt.want.TypeMapNum)
			}
			if !maps.EqualFunc(got.TypeMapStr, tt.want.TypeMapStr, slices.Equal) {
				t.Errorf("TypeMapStr: got %v, want %v", got.TypeMapStr, tt.want.TypeMapStr)
			}
		})
	}
}

func TestWithGeoLite2ASNCSVWantedList(t *testing.T) {
	tests := []struct {
		name string
		opt  lib.InputOption
		want map[string][]string
	}{
		{
			name: "uint",
			opt:  WithGeoLite2ASNCSVWantedList(uint(13335)),
			want: map[string][]string{"13335": {"AS13335"}},
		},
		{
			name: "uint slice",
			opt:  WithGeoLite2ASNCSVWantedList([]uint{13335, 15169, 13335}),
			want: map[string][]string{"13335": {"AS13335"}, "15169": {"AS15169"}},
		},
		{
			name: "nil uint slice",
			opt:  WithGeoLite2ASNCSVWantedList([]uint(nil)),
			want: map[string][]string{},
		},
		{
			name: "string with prefix",
			opt:  WithGeoLite2ASNCSVWantedList(" as13335 "),
			want: map[string][]string{"13335": {"AS13335"}},
		},
		{
			name: "string without prefix",
			opt:  WithGeoLite2ASNCSVWantedList("13335"),
			want: map[string][]string{"13335": {"AS13335"}},
		},
		{
			name: "blank string",
			opt:  WithGeoLite2ASNCSVWantedList("  "),
			want: map[string][]string{},
		},
		{
			name: "prefix only",
			opt:  WithGeoLite2ASNCSVWantedList("AS"),
			want: map[string][]string{},
		},
		{
			name: "string slice",
			opt:  WithGeoLite2ASNCSVWantedList([]string{"AS13335", "13335", " as15169 ", ""}),
			want: map[string][]string{"13335": {"AS13335"}, "15169": {"AS15169"}},
		},
		{
			name: "uint map",
			opt: WithGeoLite2ASNCSVWantedList(map[string][]uint{
				"cdn":     {13335, 15169},
				" Google": {15169},
				"GOOGLE ": {15169},
				"  ":      {19281},
			}),
			want: map[string][]string{"13335": {"CDN"}, "15169": {"CDN", "GOOGLE"}},
		},
		{
			name: "string map",
			opt: WithGeoLite2ASNCSVWantedList(map[string][]string{
				"cdn":    {"AS13335", "as15169", " "},
				"google": {"15169"},
			}),
			want: map[string][]string{"13335": {"CDN"}, "15169": {"CDN", "GOOGLE"}},
		},
		{
			name: "parsed JSON configuration",
			opt: WithGeoLite2ASNCSVWantedList(GeoLite2ASNCSVWantedList{
				TypeSliceNum: []uint{13335},
				TypeSliceStr: []string{"AS15169"},
				TypeMapNum:   map[string][]uint{"cdn": {13335}},
				TypeMapStr:   map[string][]string{"dns": {"AS19281", "13335"}},
			}),
			want: map[string][]string{
				"13335": {"AS13335", "CDN", "DNS"},
				"15169": {"AS15169"},
				"19281": {"DNS"},
			},
		},
		{
			name: "empty JSON configuration",
			opt:  WithGeoLite2ASNCSVWantedList(GeoLite2ASNCSVWantedList{}),
			want: map[string][]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_asn_csv_in{Want: map[string][]string{"stale": {"STALE"}}}
			tt.opt(g)
			if !reflect.DeepEqual(g.Want, tt.want) {
				t.Fatalf("got %v, want %v", g.Want, tt.want)
			}
		})
	}
}

func TestGeoLite2ASNCSVIn_Input(t *testing.T) {
	ipv4File := writeTestFile(t, "v4.csv", []byte(testASNIPv4CSV))
	ipv6File := writeTestFile(t, "v6.csv", []byte(testASNIPv6CSV))
	missingFile := ipv4File + ".missing"
	srv := newTestServer(t, map[string][]byte{
		"/v4.csv": []byte(testASNIPv4CSV),
		"/v6.csv": []byte(testASNIPv6CSV),
	})

	all := map[string][]string{
		"AS13335": {"1.0.0.0/23", "2606:4700::/32"},
		"AS15169": {"8.8.8.0/24", "2001:4860::/32"},
		"AS19281": {"9.9.9.0/24"},
	}
	onlyIPv4 := map[string][]string{
		"AS13335": {"1.0.0.0/23"},
		"AS15169": {"8.8.8.0/24"},
		"AS19281": {"9.9.9.0/24"},
	}
	onlyIPv6 := map[string][]string{
		"AS13335": {"2606:4700::/32"},
		"AS15169": {"2001:4860::/32"},
	}

	tests := []struct {
		name      string
		converter *geolite2_asn_csv_in
		initial   map[string][]string
		container lib.Container // takes precedence over initial
		want      map[string][]string
		wantErr   string
	}{
		{
			name:      "add all",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv4File: ipv4File, IPv6File: ipv6File},
			want:      all,
		},
		{
			name:      "remote files",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv4File: srv.URL + "/v4.csv", IPv6File: srv.URL + "/v6.csv"},
			want:      all,
		},
		{
			name:      "only IPv4 file",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv4File: ipv4File},
			want:      onlyIPv4,
		},
		{
			name:      "only IPv6 file",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv6File: ipv6File},
			want:      onlyIPv6,
		},
		{
			name:      "only IPv4 type",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv4File: ipv4File, IPv6File: ipv6File, OnlyIPType: lib.IPv4},
			want:      onlyIPv4,
		},
		{
			name:      "only IPv6 type",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv4File: ipv4File, IPv6File: ipv6File, OnlyIPType: lib.IPv6},
			want:      onlyIPv6,
		},
		{
			name: "wanted ASNs",
			converter: &geolite2_asn_csv_in{
				Action: lib.ActionAdd, IPv4File: ipv4File, IPv6File: ipv6File,
				Want: map[string][]string{"13335": {"AS13335"}, "64512": {"AS64512"}},
			},
			want: map[string][]string{"AS13335": {"1.0.0.0/23", "2606:4700::/32"}},
		},
		{
			name: "customized lists",
			converter: &geolite2_asn_csv_in{
				Action: lib.ActionAdd, IPv4File: ipv4File, IPv6File: ipv6File,
				Want: map[string][]string{"13335": {"CDN", "CLOUDFLARE"}, "15169": {"CDN"}},
			},
			want: map[string][]string{
				"CDN":        {"1.0.0.0/23", "8.8.8.0/24", "2001:4860::/32", "2606:4700::/32"},
				"CLOUDFLARE": {"1.0.0.0/23", "2606:4700::/32"},
			},
		},
		{
			name:      "add to existing entries",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv6File: ipv6File},
			initial: map[string][]string{
				"AS13335": {"1.1.1.0/24"},
				"CN":      {"1.0.0.0/24"},
			},
			want: map[string][]string{
				"AS13335": {"1.1.1.0/24", "2606:4700::/32"},
				"AS15169": {"2001:4860::/32"},
				"CN":      {"1.0.0.0/24"},
			},
		},
		{
			name: "remove",
			converter: &geolite2_asn_csv_in{
				Action: lib.ActionRemove, IPv4File: ipv4File, IPv6File: ipv6File,
				Want: map[string][]string{"13335": {"AS13335"}},
			},
			initial: map[string][]string{
				"AS13335": {"1.0.0.0/22", "2606:4700::/31"},
				"AS15169": {"8.8.8.0/24"},
			},
			want: map[string][]string{
				"AS13335": {"1.0.2.0/23", "2606:4701::/32"},
				"AS15169": {"8.8.8.0/24"},
			},
		},
		{
			name:      "remove from non-existent entry",
			converter: &geolite2_asn_csv_in{Action: lib.ActionRemove, IPv4File: ipv4File},
			wantErr:   "not found",
		},
		{
			name:      "container fails to add",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv4File: ipv4File},
			container: failingContainer{lib.NewContainer()},
			wantErr:   errTestContainer.Error(),
		},
		{
			name:      "unknown action",
			converter: &geolite2_asn_csv_in{Action: lib.Action("unknown"), IPv4File: ipv4File},
			wantErr:   lib.ErrUnknownAction.Error(),
		},
		{
			name: "no entry is generated",
			converter: &geolite2_asn_csv_in{
				Action: lib.ActionAdd, IPv4File: ipv4File, Want: map[string][]string{"64512": {"AS64512"}},
			},
			wantErr: "no entry is generated",
		},
		{
			name:      "no IP files",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd},
			wantErr:   "no entry is generated",
		},
		{
			name:      "IPv4 file does not exist",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv4File: missingFile, IPv6File: ipv6File},
			wantErr:   "action add]",
		},
		{
			name:      "IPv6 file does not exist",
			converter: &geolite2_asn_csv_in{Action: lib.ActionAdd, IPv4File: ipv4File, IPv6File: missingFile},
			wantErr:   "action add]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.converter.Type = TypeGeoLite2ASNCSVIn
			container := tt.container
			if container == nil {
				container = newTestContainer(t, tt.initial)
			}

			got, err := tt.converter.Input(container)
			assertErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				assertErr(t, err, "[type maxmindGeoLite2ASNCSV")
				if got != nil {
					t.Fatalf("got container %v, want nil", got)
				}
				return
			}
			assertContainer(t, got, tt.want)
		})
	}
}

func TestGeoLite2ASNCSVIn_Process(t *testing.T) {
	srv := newTestServer(t, map[string][]byte{"/v6.csv": []byte(testASNIPv6CSV)})

	newFinalizedEntry := func(name string) lib.Entry {
		entry := newTestEntry(t, name, "7.7.7.0/24")
		if _, err := entry.MarshalText(); err != nil {
			t.Fatal(err)
		}
		return entry
	}

	const header = "network,autonomous_system_number,autonomous_system_organization\n"

	tests := []struct {
		name    string
		content string // written to a file when uri is empty
		uri     string
		wanted  map[string][]string
		entries map[string]lib.Entry
		want    map[string][]string
		wantErr string
		wantIs  error
	}{
		{
			name:    "local file",
			content: testASNIPv4CSV,
			entries: map[string]lib.Entry{},
			want: map[string][]string{
				"AS13335": {"1.0.0.0/23"},
				"AS15169": {"8.8.8.0/24"},
				"AS19281": {"9.9.9.0/24"},
			},
		},
		{
			name:    "remote file",
			uri:     srv.URL + "/v6.csv",
			entries: map[string]lib.Entry{},
			want: map[string][]string{
				"AS13335": {"2606:4700::/32"},
				"AS15169": {"2001:4860::/32"},
			},
		},
		{
			name:    "append to existing entries",
			content: testASNIPv4CSV,
			entries: map[string]lib.Entry{"AS13335": newTestEntry(t, "AS13335", "1.1.1.0/24")},
			want: map[string][]string{
				"AS13335": {"1.0.0.0/23", "1.1.1.0/24"},
				"AS15169": {"8.8.8.0/24"},
				"AS19281": {"9.9.9.0/24"},
			},
		},
		{
			name:    "append to existing customized lists",
			content: testASNIPv4CSV,
			wanted:  map[string][]string{"13335": {"CDN"}, "15169": {"CDN", "GOOGLE"}},
			entries: map[string]lib.Entry{"CDN": newTestEntry(t, "CDN", "1.1.1.0/24")},
			want: map[string][]string{
				"CDN":    {"1.0.0.0/23", "1.1.1.0/24", "8.8.8.0/24"},
				"GOOGLE": {"8.8.8.0/24"},
			},
		},
		{
			name:    "records with two fields",
			content: "network,autonomous_system_number\n1.0.0.0/24,13335\n",
			entries: map[string]lib.Entry{},
			want:    map[string][]string{"AS13335": {"1.0.0.0/24"}},
		},
		{
			name:    "empty file",
			content: "",
			entries: map[string]lib.Entry{},
			want:    map[string][]string{},
		},
		{
			name:    "header only",
			content: header,
			entries: map[string]lib.Entry{},
			want:    map[string][]string{},
		},
		{
			name:    "nil entries",
			content: testASNIPv4CSV,
		},
		{
			name:    "remote file not found",
			uri:     srv.URL + "/missing.csv",
			wantErr: "failed to get remote content",
		},
		{
			name:    "inconsistent number of fields",
			content: header + "1.0.0.0/24,13335\n",
			wantErr: "wrong number of fields",
		},
		{
			name:    "too few fields",
			content: "network\n1.0.0.0/24\n",
			wantErr: "invalid record",
		},
		{
			name:    "invalid CIDR",
			content: header + "1.0.0.0/33,13335,CLOUDFLARENET\n",
			entries: map[string]lib.Entry{},
			wantIs:  lib.ErrInvalidCIDR,
		},
		{
			name:    "invalid CIDR for customized list",
			content: header + "1.0.0.0/33,13335,CLOUDFLARENET\n",
			wanted:  map[string][]string{"13335": {"CDN"}},
			entries: map[string]lib.Entry{},
			wantIs:  lib.ErrInvalidCIDR,
		},
		{
			name:    "finalized entry",
			content: testASNIPv4CSV,
			entries: map[string]lib.Entry{"AS13335": newFinalizedEntry("AS13335")},
			wantIs:  lib.ErrFinalEntry,
		},
		{
			name:    "finalized customized list",
			content: testASNIPv4CSV,
			wanted:  map[string][]string{"13335": {"CDN"}},
			entries: map[string]lib.Entry{"CDN": newFinalizedEntry("CDN")},
			wantIs:  lib.ErrFinalEntry,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uri := tt.uri
			if uri == "" {
				uri = writeTestFile(t, "blocks.csv", []byte(tt.content))
			}

			g := &geolite2_asn_csv_in{Want: tt.wanted}
			err := g.process(uri, tt.entries)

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
		g := &geolite2_asn_csv_in{}
		file := writeTestFile(t, "blocks.csv", nil) + ".missing"
		if err := g.process(file, map[string]lib.Entry{}); err == nil {
			t.Fatal("got nil error, want an error")
		}
	})
}
