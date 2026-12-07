package maxmind

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

// captureStdout runs fn and returns everything it writes to os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	orig := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = orig }()
	fn()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestRegisteredConfigCreators(t *testing.T) {
	type converter struct {
		Type   string         `json:"type"`
		Action string         `json:"action"`
		Args   map[string]any `json:"args"`
	}

	geoip2DB := writeTempFile(t, "geoip2.mmdb", buildMMDB(t, "GeoLite2-Country", geoip2Records...))
	ipinfoDB := writeTempFile(t, "ipinfo.mmdb", buildMMDB(t, "IPInfo-Lite", ipinfoRecords...))
	outputDir := t.TempDir()

	outputTypes := []string{TypeGeoLite2CountryMMDBOut, TypeDBIPCountryMMDBOut, TypeIPInfoCountryMMDBOut}
	outputs := make([]converter, 0, len(outputTypes))
	for _, typ := range outputTypes {
		outputs = append(outputs, converter{Type: typ, Action: "output", Args: map[string]any{
			"outputDir":  filepath.Join(outputDir, typ),
			"outputName": "out.mmdb",
			"wantedList": []string{"cn"},
		}})
	}

	config, err := json.Marshal(map[string][]converter{
		"input": {
			{Type: TypeGeoLite2CountryMMDBIn, Action: "add", Args: map[string]any{"uri": geoip2DB, "wantedList": []string{"cn"}}},
			{Type: TypeDBIPCountryMMDBIn, Action: "add", Args: map[string]any{"uri": geoip2DB, "onlyIPType": "ipv4"}},
			{Type: TypeIPInfoCountryMMDBIn, Action: "add", Args: map[string]any{"uri": ipinfoDB}},
			{Type: TypeGeoLite2CountryCSVIn, Action: "add", Args: map[string]any{
				"country": writeTempFile(t, "country.csv", []byte(countryCodeCSV)),
				"ipv4":    writeTempFile(t, "ipv4.csv", []byte(countryIPv4CSV)),
				"ipv6":    writeTempFile(t, "ipv6.csv", []byte(countryIPv6CSV)),
			}},
			{Type: TypeGeoLite2ASNCSVIn, Action: "add", Args: map[string]any{
				"ipv4":       writeTempFile(t, "ipv4.csv", []byte(asnIPv4CSV)),
				"ipv6":       writeTempFile(t, "ipv6.csv", []byte(asnIPv6CSV)),
				"wantedList": map[string][]string{"cloudflare": {"13335"}},
			}},
		},
		"output": outputs,
	})
	if err != nil {
		t.Fatal(err)
	}

	instance, err := lib.NewInstance()
	if err != nil {
		t.Fatal(err)
	}
	if err := instance.InitConfigFromBytes(config); err != nil {
		t.Fatal(err)
	}
	if err := instance.Run(); err != nil {
		t.Fatal(err)
	}

	wantRecords := map[string]map[string]any{
		TypeGeoLite2CountryMMDBOut: wantCountryRecord("CN"),
		TypeDBIPCountryMMDBOut:     wantCountryRecord("CN"),
		TypeIPInfoCountryMMDBOut:   wantIPInfoRecord("CN"),
	}
	for _, typ := range outputTypes {
		t.Run(typ, func(t *testing.T) {
			_, networks := readMMDB(t, filepath.Join(outputDir, typ, "out.mmdb"))
			assertMMDBNetworks(t, networks, map[string]any{
				"1.0.0.0/24":    wantRecords[typ],
				"1.0.2.0/23":    wantRecords[typ],
				"2001:db8::/32": wantRecords[typ],
			})
		})
	}
}

func TestRegisteredConverterListings(t *testing.T) {
	tests := []struct {
		name    string
		list    func()
		formats map[string]string
	}{
		{"input", lib.ListInputConverter, map[string]string{
			TypeGeoLite2CountryMMDBIn: DescGeoLite2CountryMMDBIn,
			TypeDBIPCountryMMDBIn:     DescDBIPCountryMMDBIn,
			TypeIPInfoCountryMMDBIn:   DescIPInfoCountryMMDBIn,
			TypeGeoLite2CountryCSVIn:  DescGeoLite2CountryCSVIn,
			TypeGeoLite2ASNCSVIn:      DescGeoLite2ASNCSVIn,
		}},
		{"output", lib.ListOutputConverter, map[string]string{
			TypeGeoLite2CountryMMDBOut: DescGeoLite2CountryMMDBOut,
			TypeDBIPCountryMMDBOut:     DescDBIPCountryMMDBOut,
			TypeIPInfoCountryMMDBOut:   DescIPInfoCountryMMDBOut,
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := captureStdout(t, tt.list)
			for name, desc := range tt.formats {
				if !strings.Contains(out, "  - "+name+" ("+desc+")\n") {
					t.Errorf("missing %s format %q (%s) in listing:\n%s", tt.name, name, desc, out)
				}
			}
		})
	}
}
