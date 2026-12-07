package maxmind

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/maxminddb-golang/v2"
)

func writeDBIPSourceMMDB(t *testing.T, path string) {
	t.Helper()

	writer, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType: "DBIP-Country-Lite",
		Description:  map[string]string{"en": "test"},
		Languages:    []string{"en"},
		RecordSize:   24,
	})
	if err != nil {
		t.Fatal(err)
	}

	names := func(prefix string) mmdbtype.Map {
		return mmdbtype.Map{
			"de":    mmdbtype.String(prefix + "-de"),
			"en":    mmdbtype.String(prefix + "-en"),
			"fa":    mmdbtype.String(prefix + "-fa"),
			"ko":    mmdbtype.String(prefix + "-ko"),
			"zh-CN": mmdbtype.String(prefix + "-zh-CN"),
			"xx":    mmdbtype.String(prefix + "-xx"), // Language unknown to this project
		}
	}

	records := map[string]mmdbtype.Map{
		"1.0.0.0/24": {
			"continent": mmdbtype.Map{
				"code":       mmdbtype.String("AS"),
				"geoname_id": mmdbtype.Uint32(6255147),
				"names":      names("Asia"),
			},
			"country": mmdbtype.Map{
				"iso_code":             mmdbtype.String("ir"),
				"geoname_id":           mmdbtype.Uint32(130758),
				"is_in_european_union": mmdbtype.Bool(false),
				"names":                names("Iran"),
			},
		},
		"2.0.0.0/24": {
			"represented_country": mmdbtype.Map{
				"iso_code":   mmdbtype.String("KR"),
				"geoname_id": mmdbtype.Uint32(1835841),
				"type":       mmdbtype.String("military"),
				"names":      names("Korea"),
			},
		},
	}
	for cidr, record := range records {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Fatal(err)
		}
		if err := writer.Insert(network, record); err != nil {
			t.Fatal(err)
		}
	}

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := writer.WriteTo(f); err != nil {
		t.Fatal(err)
	}
}

func TestDBIPCountryMMDBOutExtraInfo(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.mmdb")
	writeDBIPSourceMMDB(t, source)

	container := lib.NewContainer()
	for name, cidr := range map[string]string{"IR": "10.0.0.0/8", "KR": "11.0.0.0/8", "ZZ": "12.0.0.0/8"} {
		entry := lib.NewEntry(name)
		if err := entry.AddPrefix(cidr); err != nil {
			t.Fatal(err)
		}
		if err := container.Add(entry); err != nil {
			t.Fatal(err)
		}
	}

	out, err := NewDBIPCountryMMDBOut(lib.ActionOutput, WithOutputDir(dir), WithOutputName("out.mmdb"), WithSourceMMDBURI(source))
	if err != nil {
		t.Fatal(err)
	}
	if err := out.Output(container); err != nil {
		t.Fatal(err)
	}

	db, err := maxminddb.Open(filepath.Join(dir, "out.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	lookup := func(ip string) map[string]any {
		t.Helper()
		var record map[string]any
		if err := db.Lookup(netip.MustParseAddr(ip)).Decode(&record); err != nil {
			t.Fatal(err)
		}
		return record
	}

	// Country with continent
	ir := lookup("10.1.2.3")
	country := ir["country"].(map[string]any)
	if country["iso_code"] != "IR" || country["geoname_id"] != uint64(130758) || country["is_in_european_union"] != false {
		t.Errorf("unexpected country: %v", country)
	}
	for _, lang := range []string{"de", "en", "fa", "ko", "zh-CN", "xx"} {
		if got := country["names"].(map[string]any)[lang]; got != "Iran-"+lang {
			t.Errorf("country name %s: got %v", lang, got)
		}
	}
	continent := ir["continent"].(map[string]any)
	if continent["code"] != "AS" || continent["geoname_id"] != uint64(6255147) {
		t.Errorf("unexpected continent: %v", continent)
	}
	for _, lang := range []string{"de", "en", "fa", "ko", "zh-CN", "xx"} {
		if got := continent["names"].(map[string]any)[lang]; got != "Asia-"+lang {
			t.Errorf("continent name %s: got %v", lang, got)
		}
	}

	// Represented country without continent
	kr := lookup("11.1.2.3")
	if _, found := kr["continent"]; found {
		t.Errorf("unexpected continent: %v", kr["continent"])
	}
	country = kr["country"].(map[string]any)
	if country["iso_code"] != "KR" || country["names"].(map[string]any)["ko"] != "Korea-ko" {
		t.Errorf("unexpected country: %v", country)
	}
	if _, found := country["type"]; found {
		t.Errorf("unexpected type in country: %v", country)
	}

	// List without extra info
	zz := lookup("12.1.2.3")
	if len(zz) != 1 || zz["country"].(map[string]any)["iso_code"] != "ZZ" {
		t.Errorf("unexpected record: %v", zz)
	}
}
