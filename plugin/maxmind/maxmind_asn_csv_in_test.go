package maxmind

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

const (
	asnIPv4CSV = `network,autonomous_system_number,autonomous_system_organization
1.0.0.0/24,13335,CLOUDFLARENET
 1.1.1.0/24 , 13335 ,CLOUDFLARENET
1.0.4.0/22,38803,"Gtelecom Pty Ltd"
8.8.8.0/24,15169,GOOGLE
`

	asnIPv6CSV = `network,autonomous_system_number,autonomous_system_organization
2606:4700::/32,13335,CLOUDFLARENET
2001:4860::/32,15169,GOOGLE
`
)

var (
	asnCSVIPv4Entries = map[string][]string{
		"AS13335": {"1.0.0.0/24", "1.1.1.0/24"},
		"AS38803": {"1.0.4.0/22"},
		"AS15169": {"8.8.8.0/24"},
	}

	asnCSVIPv6Entries = map[string][]string{
		"AS13335": {"2606:4700::/32"},
		"AS15169": {"2001:4860::/32"},
	}

	asnCSVEntries = map[string][]string{
		"AS13335": {"1.0.0.0/24", "1.1.1.0/24", "2606:4700::/32"},
		"AS38803": {"1.0.4.0/22"},
		"AS15169": {"8.8.8.0/24", "2001:4860::/32"},
	}
)

func TestASNCSVInConstructors(t *testing.T) {
	base := geolite2_asn_csv_in{
		Type:        TypeGeoLite2ASNCSVIn,
		Description: DescGeoLite2ASNCSVIn,
	}
	with := func(action lib.Action, modify func(*geolite2_asn_csv_in)) *geolite2_asn_csv_in {
		g := base
		g.Action = action
		modify(&g)
		return &g
	}
	defaults := func(g *geolite2_asn_csv_in) {
		g.IPv4File = defaultGeoLite2ASNCSVIPv4File
		g.IPv6File = defaultGeoLite2ASNCSVIPv6File
	}

	tests := []struct {
		name    string
		create  func() (lib.InputConverter, error)
		want    *geolite2_asn_csv_in
		wantErr string
	}{
		{
			name:   "defaults",
			create: func() (lib.InputConverter, error) { return NewGeoLite2ASNCSVIn(lib.ActionAdd) },
			want:   with(lib.ActionAdd, defaults),
		},
		{
			name:   "nil option is ignored",
			create: func() (lib.InputConverter, error) { return NewGeoLite2ASNCSVIn(lib.ActionRemove, nil) },
			want:   with(lib.ActionRemove, defaults),
		},
		{
			name: "all options",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2ASNCSVIn(lib.ActionAdd,
					WithIPv4File(" v4.csv "),
					WithIPv6File(" v6.csv "),
					WithGeoLite2ASNCSVWantedList([]string{"AS13335"}),
					WithInputOnlyIPType(lib.IPv6),
				)
			},
			want: with(lib.ActionAdd, func(g *geolite2_asn_csv_in) {
				g.IPv4File = "v4.csv"
				g.IPv6File = "v6.csv"
				g.Want = map[string][]string{"13335": {"AS13335"}}
				g.OnlyIPType = lib.IPv6
			}),
		},
		{
			name:   "only ipv4 file",
			create: func() (lib.InputConverter, error) { return NewGeoLite2ASNCSVIn(lib.ActionAdd, WithIPv4File("v4.csv")) },
			want:   with(lib.ActionAdd, func(g *geolite2_asn_csv_in) { g.IPv4File = "v4.csv" }),
		},
		{
			name:   "only ipv6 file",
			create: func() (lib.InputConverter, error) { return NewGeoLite2ASNCSVIn(lib.ActionAdd, WithIPv6File("v6.csv")) },
			want:   with(lib.ActionAdd, func(g *geolite2_asn_csv_in) { g.IPv6File = "v6.csv" }),
		},
		{
			name:   "from nil bytes",
			create: func() (lib.InputConverter, error) { return NewGeoLite2ASNCSVInFromBytes(lib.ActionAdd, nil) },
			want: with(lib.ActionAdd, func(g *geolite2_asn_csv_in) {
				defaults(g)
				g.Want = map[string][]string{}
			}),
		},
		{
			name: "from full config with number list",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2ASNCSVInFromBytes(lib.ActionRemove, []byte(`{
					"ipv4": " v4.csv ",
					"ipv6": " v6.csv ",
					"wantedList": [13335, 15169],
					"onlyIPType": "ipv4"
				}`))
			},
			want: with(lib.ActionRemove, func(g *geolite2_asn_csv_in) {
				g.IPv4File = "v4.csv"
				g.IPv6File = "v6.csv"
				g.Want = map[string][]string{"13335": {"AS13335"}, "15169": {"AS15169"}}
				g.OnlyIPType = lib.IPv4
			}),
		},
		{
			name: "from config with string list",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2ASNCSVInFromBytes(lib.ActionAdd, []byte(`{"wantedList": ["AS13335", "15169"]}`))
			},
			want: with(lib.ActionAdd, func(g *geolite2_asn_csv_in) {
				defaults(g)
				g.Want = map[string][]string{"13335": {"AS13335"}, "15169": {"AS15169"}}
			}),
		},
		{
			name: "from config with number map",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2ASNCSVInFromBytes(lib.ActionAdd, []byte(`{"wantedList": {"cloudflare": [13335], "mixed": [13335, 15169]}}`))
			},
			want: with(lib.ActionAdd, func(g *geolite2_asn_csv_in) {
				defaults(g)
				g.Want = map[string][]string{"13335": {"CLOUDFLARE", "MIXED"}, "15169": {"MIXED"}}
			}),
		},
		{
			name: "from config with string map",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2ASNCSVInFromBytes(lib.ActionAdd, []byte(`{"wantedList": {"google": ["AS15169"]}}`))
			},
			want: with(lib.ActionAdd, func(g *geolite2_asn_csv_in) {
				defaults(g)
				g.Want = map[string][]string{"15169": {"GOOGLE"}}
			}),
		},
		{
			name: "from invalid json",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2ASNCSVInFromBytes(lib.ActionAdd, []byte(`{"ipv4":`))
			},
			wantErr: "[type maxmindGeoLite2ASNCSV | action add]",
		},
		{
			name: "from config with invalid wanted list",
			create: func() (lib.InputConverter, error) {
				return NewGeoLite2ASNCSVInFromBytes(lib.ActionAdd, []byte(`{"wantedList": "AS13335"}`))
			},
			wantErr: "[type maxmindGeoLite2ASNCSV | action add] invalid JSON config for `wantedList`: \"AS13335\"",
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
			if got.GetType() != TypeGeoLite2ASNCSVIn || got.GetAction() != tt.want.Action || got.GetDescription() != DescGeoLite2ASNCSVIn {
				t.Fatalf("unexpected getters: type %q, action %q, description %q", got.GetType(), got.GetAction(), got.GetDescription())
			}
		})
	}
}

func TestGeoLite2ASNCSVWantedListUnmarshalJSON(t *testing.T) {
	// Stale data which must be reset by every unmarshalling.
	stale := func() GeoLite2ASNCSVWantedList {
		return GeoLite2ASNCSVWantedList{
			TypeSliceNum: []uint{1},
			TypeSliceStr: []string{"AS1"},
			TypeMapNum:   map[string][]uint{"stale": {1}},
			TypeMapStr:   map[string][]string{"stale": {"AS1"}},
		}
	}
	empty := func(modify func(*GeoLite2ASNCSVWantedList)) GeoLite2ASNCSVWantedList {
		w := GeoLite2ASNCSVWantedList{
			TypeSliceNum: []uint{},
			TypeSliceStr: []string{},
			TypeMapNum:   map[string][]uint{},
			TypeMapStr:   map[string][]string{},
		}
		if modify != nil {
			modify(&w)
		}
		return w
	}

	tests := []struct {
		name    string
		data    string
		want    GeoLite2ASNCSVWantedList
		wantErr string
	}{
		{name: "empty data", data: "", want: empty(nil)},
		{name: "blank data", data: " \n\t ", want: empty(nil)},
		{
			name: "number slice", data: ` [13335, 15169] `,
			want: empty(func(w *GeoLite2ASNCSVWantedList) { w.TypeSliceNum = []uint{13335, 15169} }),
		},
		{
			name: "empty slice", data: `[]`,
			want: empty(func(w *GeoLite2ASNCSVWantedList) { w.TypeSliceNum = []uint{} }),
		},
		{
			name: "null", data: `null`,
			want: empty(func(w *GeoLite2ASNCSVWantedList) { w.TypeSliceNum = nil }),
		},
		{
			name: "string slice", data: `["AS13335", "15169"]`,
			want: empty(func(w *GeoLite2ASNCSVWantedList) { w.TypeSliceStr = []string{"AS13335", "15169"} }),
		},
		{
			name: "number map", data: `{"cloudflare": [13335], "google": [15169, 396982]}`,
			want: empty(func(w *GeoLite2ASNCSVWantedList) {
				w.TypeMapNum = map[string][]uint{"cloudflare": {13335}, "google": {15169, 396982}}
			}),
		},
		{
			name: "empty map", data: `{}`,
			want: empty(func(w *GeoLite2ASNCSVWantedList) { w.TypeMapNum = map[string][]uint{} }),
		},
		{
			name: "string map", data: `{"cloudflare": ["AS13335"], "google": ["15169"]}`,
			want: empty(func(w *GeoLite2ASNCSVWantedList) {
				w.TypeMapStr = map[string][]string{"cloudflare": {"AS13335"}, "google": {"15169"}}
			}),
		},
		{name: "string", data: `"AS13335"`, wantErr: "invalid JSON config for `wantedList`: \"AS13335\""},
		{name: "number", data: `13335`, wantErr: "invalid JSON config for `wantedList`: 13335"},
		{name: "negative number slice", data: `[-1]`, wantErr: "invalid JSON config for `wantedList`: [-1]"},
		{name: "mixed slice", data: `[13335, "AS15169"]`, wantErr: "invalid JSON config for `wantedList`"},
		{name: "mixed map", data: `{"a": [13335, "AS15169"]}`, wantErr: "invalid JSON config for `wantedList`"},
		{name: "map of scalars", data: `{"a": 13335}`, wantErr: "invalid JSON config for `wantedList`"},
		{name: "malformed json", data: `[13335`, wantErr: "invalid JSON config for `wantedList`: [13335"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stale()
			err := got.UnmarshalJSON([]byte(tt.data))
			if assertError(t, err, tt.wantErr) {
				// Stale data must be reset even on error.
				if want := empty(nil); !reflect.DeepEqual(got, want) {
					t.Fatalf("wanted list mismatch on error:\n got: %#v\nwant: %#v", got, want)
				}
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("wanted list mismatch:\n got: %#v\nwant: %#v", got, tt.want)
			}
		})
	}

	t.Run("via json.Unmarshal", func(t *testing.T) {
		var got struct {
			Want GeoLite2ASNCSVWantedList `json:"wantedList"`
		}
		if err := json.Unmarshal([]byte(`{"wantedList": ["AS13335"]}`), &got); err != nil {
			t.Fatal(err)
		}
		want := empty(func(w *GeoLite2ASNCSVWantedList) { w.TypeSliceStr = []string{"AS13335"} })
		if !reflect.DeepEqual(got.Want, want) {
			t.Fatalf("wanted list mismatch:\n got: %#v\nwant: %#v", got.Want, want)
		}
	})
}

func TestWithGeoLite2ASNCSVWantedList(t *testing.T) {
	tests := []struct {
		name string
		opt  lib.InputOption
		want map[string][]string
	}{
		{"uint", WithGeoLite2ASNCSVWantedList(uint(13335)), map[string][]string{"13335": {"AS13335"}}},
		{
			"uint slice with duplicates", WithGeoLite2ASNCSVWantedList([]uint{13335, 15169, 13335}),
			map[string][]string{"13335": {"AS13335"}, "15169": {"AS15169"}},
		},
		{"nil uint slice", WithGeoLite2ASNCSVWantedList([]uint(nil)), map[string][]string{}},
		{"string number", WithGeoLite2ASNCSVWantedList("13335"), map[string][]string{"13335": {"AS13335"}}},
		{"string with prefix", WithGeoLite2ASNCSVWantedList("AS13335"), map[string][]string{"13335": {"AS13335"}}},
		{"string with lowercase prefix and spaces", WithGeoLite2ASNCSVWantedList("  as13335 "), map[string][]string{"13335": {"AS13335"}}},
		{"empty string", WithGeoLite2ASNCSVWantedList(""), map[string][]string{}},
		{"blank string", WithGeoLite2ASNCSVWantedList("   "), map[string][]string{}},
		{"prefix only", WithGeoLite2ASNCSVWantedList("AS"), map[string][]string{}},
		{
			"string slice", WithGeoLite2ASNCSVWantedList([]string{"AS13335", "15169", "as13335", "", " "}),
			map[string][]string{"13335": {"AS13335"}, "15169": {"AS15169"}},
		},
		{
			"uint map", WithGeoLite2ASNCSVWantedList(map[string][]uint{
				"cloudflare": {13335, 13335},
				" Mixed ":    {13335, 15169},
				"":           {396982},
			}),
			map[string][]string{"13335": {"CLOUDFLARE", "MIXED"}, "15169": {"MIXED"}},
		},
		{
			"string map", WithGeoLite2ASNCSVWantedList(map[string][]string{
				"google": {"AS15169", " as396982 ", ""},
				"mixed":  {"15169"},
				"  ":     {"13335"},
			}),
			map[string][]string{"15169": {"GOOGLE", "MIXED"}, "396982": {"GOOGLE"}},
		},
		{
			"parsed wanted list", WithGeoLite2ASNCSVWantedList(GeoLite2ASNCSVWantedList{
				TypeSliceNum: []uint{13335},
				TypeSliceStr: []string{"AS15169", "as13335"},
				TypeMapNum:   map[string][]uint{"cloudflare": {13335}},
				TypeMapStr:   map[string][]string{"google": {"AS15169"}, "cloudflare": {"13335"}},
			}),
			map[string][]string{"13335": {"AS13335", "CLOUDFLARE"}, "15169": {"AS15169", "GOOGLE"}},
		},
		{"zero wanted list", WithGeoLite2ASNCSVWantedList(GeoLite2ASNCSVWantedList{}), map[string][]string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_asn_csv_in{Want: map[string][]string{"stale": {"STALE"}}}
			tt.opt(g)
			if len(g.Want) != len(tt.want) || !reflect.DeepEqual(g.Want, tt.want) {
				t.Fatalf("wanted list mismatch:\n got: %v\nwant: %v", g.Want, tt.want)
			}
		})
	}
}

func TestASNCSVInInput(t *testing.T) {
	const errPrefix = "[type maxmindGeoLite2ASNCSV | action add] "

	tests := []struct {
		name string
		// A nil file content means the corresponding file is not specified.
		ipv4      *string
		ipv6      *string
		action    lib.Action
		opts      []lib.InputOption
		container map[string][]string
		want      map[string][]string
		wantErr   string
	}{
		{
			name: "add ipv4 and ipv6", ipv4: new(asnIPv4CSV), ipv6: new(asnIPv6CSV), action: lib.ActionAdd,
			want: asnCSVEntries,
		},
		{
			name: "add ipv4 file only", ipv4: new(asnIPv4CSV), action: lib.ActionAdd,
			want: asnCSVIPv4Entries,
		},
		{
			name: "add ipv6 file only", ipv6: new(asnIPv6CSV), action: lib.ActionAdd,
			want: asnCSVIPv6Entries,
		},
		{
			name: "add only ipv4", ipv4: new(asnIPv4CSV), ipv6: new(asnIPv6CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputOnlyIPType(lib.IPv4)},
			want: asnCSVIPv4Entries,
		},
		{
			name: "add only ipv6", ipv4: new(asnIPv4CSV), ipv6: new(asnIPv6CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithInputOnlyIPType(lib.IPv6)},
			want: asnCSVIPv6Entries,
		},
		{
			name: "add wanted ASNs", ipv4: new(asnIPv4CSV), ipv6: new(asnIPv6CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithGeoLite2ASNCSVWantedList([]string{"AS13335", "64512"})},
			want: map[string][]string{
				"AS13335": {"1.0.0.0/24", "1.1.1.0/24", "2606:4700::/32"},
			},
		},
		{
			name: "add customized lists", ipv4: new(asnIPv4CSV), ipv6: new(asnIPv6CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithGeoLite2ASNCSVWantedList(map[string][]uint{
				"cloudflare": {13335},
				"bigtech":    {13335, 15169},
			})},
			want: map[string][]string{
				"CLOUDFLARE": {"1.0.0.0/24", "1.1.1.0/24", "2606:4700::/32"},
				"BIGTECH":    {"1.0.0.0/24", "1.1.1.0/24", "8.8.8.0/24", "2001:4860::/32", "2606:4700::/32"},
			},
		},
		{
			name: "add merges into existing entries", ipv4: new(asnIPv4CSV), action: lib.ActionAdd,
			opts: []lib.InputOption{WithGeoLite2ASNCSVWantedList(uint(13335))},
			container: map[string][]string{
				"AS13335": {"1.0.1.0/24"},
				"OTHER":   {"192.0.2.0/24"},
			},
			want: map[string][]string{
				"AS13335": {"1.0.0.0/23", "1.1.1.0/24"},
				"OTHER":   {"192.0.2.0/24"},
			},
		},
		{
			name: "remove", ipv4: new(asnIPv4CSV), ipv6: new(asnIPv6CSV), action: lib.ActionRemove,
			opts: []lib.InputOption{WithGeoLite2ASNCSVWantedList([]uint{13335, 15169})},
			container: map[string][]string{
				"AS13335": {"1.0.0.0/23", "2606:4700::/32", "2606:4701::/32"},
				"AS15169": {"8.8.4.0/24", "8.8.8.0/24"},
				"OTHER":   {"1.0.0.0/24"},
			},
			want: map[string][]string{
				"AS13335": {"1.0.1.0/24", "2606:4701::/32"},
				"AS15169": {"8.8.4.0/24"},
				"OTHER":   {"1.0.0.0/24"},
			},
		},
		{
			name: "remove only ipv4", ipv4: new(asnIPv4CSV), ipv6: new(asnIPv6CSV), action: lib.ActionRemove,
			opts: []lib.InputOption{WithGeoLite2ASNCSVWantedList("AS13335"), WithInputOnlyIPType(lib.IPv4)},
			container: map[string][]string{
				"AS13335": {"1.0.0.0/23", "2606:4700::/32"},
			},
			want: map[string][]string{
				"AS13335": {"1.0.1.0/24", "2606:4700::/32"},
			},
		},
		{
			name: "remove from missing entry", ipv4: new(asnIPv4CSV), action: lib.ActionRemove,
			opts:    []lib.InputOption{WithGeoLite2ASNCSVWantedList("AS13335")},
			wantErr: "[type maxmindGeoLite2ASNCSV | action remove] entry AS13335 not found",
		},
		{
			name: "unknown action", ipv4: new(asnIPv4CSV), action: lib.Action("unknown"),
			wantErr: "[type maxmindGeoLite2ASNCSV | action unknown] " + lib.ErrUnknownAction.Error(),
		},
		{
			name: "no entry is generated", ipv4: new(asnIPv4CSV), ipv6: new(asnIPv6CSV), action: lib.ActionAdd,
			opts:    []lib.InputOption{WithGeoLite2ASNCSVWantedList("AS64512")},
			wantErr: errPrefix + "no entry is generated",
		},
		{
			name: "files with header only", ipv4: new("network,autonomous_system_number\n"), ipv6: new("network,autonomous_system_number\n"), action: lib.ActionAdd,
			wantErr: errPrefix + "no entry is generated",
		},
		{
			name: "empty ipv4 file", ipv4: new(""), ipv6: new(asnIPv6CSV), action: lib.ActionAdd,
			wantErr: errPrefix + "failed to read ASN CSV header: EOF",
		},
		{
			name: "empty ipv6 file", ipv4: new(asnIPv4CSV), ipv6: new(""), action: lib.ActionAdd,
			wantErr: errPrefix + "failed to read ASN CSV header: EOF",
		},
		{
			name: "malformed ipv4 file", ipv4: new("network,autonomous_system_number\n1.0.0.0/24,13335,CLOUDFLARENET\n"), action: lib.ActionAdd,
			wantErr: errPrefix + "record on line 2: wrong number of fields",
		},
		{
			name: "ipv4 file with too few fields", ipv4: new("network\n1.0.0.0/24\n"), action: lib.ActionAdd,
			wantErr: errPrefix + "invalid record: [1.0.0.0/24]",
		},
		{
			name: "invalid CIDR", ipv4: new("network,autonomous_system_number\n1.0.0.0/33,13335\n"), action: lib.ActionAdd,
			wantErr: errPrefix + lib.ErrInvalidCIDR.Error(),
		},
		{
			name: "invalid CIDR of wanted ASN", ipv4: new(asnIPv4CSV), ipv6: new("network,autonomous_system_number\nnot-an-ip,13335\n"), action: lib.ActionAdd,
			opts:    []lib.InputOption{WithGeoLite2ASNCSVWantedList(uint(13335))},
			wantErr: errPrefix + lib.ErrInvalidIP.Error(),
		},
		{
			name: "invalid CIDR of unwanted ASN is ignored", ipv4: new(asnIPv4CSV + "not-an-ip,64512,PRIVATE\n"), action: lib.ActionAdd,
			opts: []lib.InputOption{WithGeoLite2ASNCSVWantedList(uint(15169))},
			want: map[string][]string{"AS15169": {"8.8.8.0/24"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts []lib.InputOption
			if tt.ipv4 != nil {
				opts = append(opts, WithIPv4File(writeTempFile(t, "v4.csv", []byte(*tt.ipv4))))
			}
			if tt.ipv6 != nil {
				opts = append(opts, WithIPv6File(writeTempFile(t, "v6.csv", []byte(*tt.ipv6))))
			}

			converter, err := NewGeoLite2ASNCSVIn(tt.action, append(opts, tt.opts...)...)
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

func TestASNCSVInInputContainerErrors(t *testing.T) {
	ipv4File := writeTempFile(t, "v4.csv", []byte(asnIPv4CSV))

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
			converter, err := NewGeoLite2ASNCSVIn(tt.action, WithIPv4File(ipv4File))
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
			assertError(t, err, "[type maxmindGeoLite2ASNCSV | action "+string(tt.action)+"]")
		})
	}
}

func TestASNCSVInInputFileLocations(t *testing.T) {
	baseURL := newFileServer(t, map[string][]byte{
		"/v4.csv": []byte(asnIPv4CSV),
		"/v6.csv": []byte(asnIPv6CSV),
	})
	upperURL := strings.Replace(baseURL, "http://", "HTTP://", 1)
	localV4 := writeTempFile(t, "v4.csv", []byte(asnIPv4CSV))
	localV6 := writeTempFile(t, "v6.csv", []byte(asnIPv6CSV))

	tests := []struct {
		name    string
		ipv4    string
		ipv6    string
		wantErr string
	}{
		{name: "all local", ipv4: localV4, ipv6: localV6},
		{name: "all remote", ipv4: baseURL + "/v4.csv", ipv6: baseURL + "/v6.csv"},
		{name: "remote with uppercase scheme", ipv4: upperURL + "/v4.csv", ipv6: upperURL + "/v6.csv"},
		{name: "missing local ipv4 file", ipv4: missingFile(t), ipv6: localV6, wantErr: "[type maxmindGeoLite2ASNCSV | action add]"},
		{name: "missing local ipv6 file", ipv4: localV4, ipv6: missingFile(t), wantErr: "[type maxmindGeoLite2ASNCSV | action add]"},
		{name: "missing remote ipv4 file", ipv4: baseURL + "/missing.csv", ipv6: localV6, wantErr: "failed to get remote content"},
		{name: "missing remote ipv6 file", ipv4: localV4, ipv6: baseURL + "/missing.csv", wantErr: "failed to get remote content"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			converter, err := NewGeoLite2ASNCSVIn(lib.ActionAdd, WithIPv4File(tt.ipv4), WithIPv6File(tt.ipv6))
			if err != nil {
				t.Fatal(err)
			}
			got, err := converter.Input(lib.NewContainer())
			if assertError(t, err, tt.wantErr) {
				return
			}
			assertContainer(t, got, asnCSVEntries)
		})
	}
}

func TestASNCSVInProcess(t *testing.T) {
	ipv4File := writeTempFile(t, "v4.csv", []byte(asnIPv4CSV))

	tests := []struct {
		name    string
		entries map[string]lib.Entry
		want    map[string][]string
	}{
		{name: "nil entries"},
		{name: "fresh entries", entries: map[string]lib.Entry{}, want: asnCSVIPv4Entries},
		{
			name:    "existing entries",
			entries: map[string]lib.Entry{"AS13335": newEntryWith(t, "AS13335", "1.0.1.0/24")},
			want: map[string][]string{
				"AS13335": {"1.0.0.0/23", "1.1.1.0/24"},
				"AS38803": {"1.0.4.0/22"},
				"AS15169": {"8.8.8.0/24"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &geolite2_asn_csv_in{}
			if err := g.process(ipv4File, tt.entries); err != nil {
				t.Fatal(err)
			}
			assertEntries(t, tt.entries, tt.want)
		})
	}
}
