package maxmind

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

func TestGetExtraInfoDBIP(t *testing.T) {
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
		m := mmdbtype.Map{}
		for _, lang := range []string{"de", "en", "es", "fa", "fr", "ja", "ko", "pt-BR", "ru", "zh-CN"} {
			m[mmdbtype.String(lang)] = mmdbtype.String(prefix + "-" + lang)
		}
		return m
	}

	_, network, _ := net.ParseCIDR("1.0.0.0/24")
	err = writer.Insert(network, mmdbtype.Map{
		"continent": mmdbtype.Map{
			"code":       mmdbtype.String("OC"),
			"geoname_id": mmdbtype.Uint32(6255151),
			"names":      names("continent"),
		},
		"country": mmdbtype.Map{
			"iso_code":             mmdbtype.String("AU"),
			"geoname_id":           mmdbtype.Uint32(2077456),
			"is_in_european_union": mmdbtype.Bool(true),
			"names":                names("country"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, network, _ = net.ParseCIDR("2.0.0.0/24")
	err = writer.Insert(network, mmdbtype.Map{
		"represented_country": mmdbtype.Map{
			"iso_code":   mmdbtype.String("US"),
			"geoname_id": mmdbtype.Uint32(6252001),
			"type":       mmdbtype.String("military"),
			"names":      names("represented"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "dbip.mmdb")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteTo(f); err != nil {
		t.Fatal(err)
	}
	f.Close()

	g := &geolite2_country_mmdb_out{
		Type:          TypeDBIPCountryMMDBOut,
		Action:        lib.ActionOutput,
		SourceMMDBURI: path,
	}
	infoList, err := g.GetExtraInfo()
	if err != nil {
		t.Fatal(err)
	}

	wantNames := func(prefix string) dbipLanguageNames {
		return dbipLanguageNames{
			German:              prefix + "-de",
			English:             prefix + "-en",
			Spanish:             prefix + "-es",
			Persian:             prefix + "-fa",
			French:              prefix + "-fr",
			Japanese:            prefix + "-ja",
			Korean:              prefix + "-ko",
			BrazilianPortuguese: prefix + "-pt-BR",
			Russian:             prefix + "-ru",
			SimplifiedChinese:   prefix + "-zh-CN",
		}
	}

	au, ok := infoList["AU"].(dbipCountry)
	if !ok {
		t.Fatalf("AU not found or of unexpected type: %#v", infoList["AU"])
	}
	wantAU := dbipCountry{
		Continent: dbipContinent{Names: wantNames("continent"), Code: "OC", GeoNameID: 6255151},
		Country:   dbipCountryRecord{Names: wantNames("country"), ISOCode: "AU", GeoNameID: 2077456, IsInEuropeanUnion: true},
	}
	if au != wantAU {
		t.Errorf("AU:\n got %+v\nwant %+v", au, wantAU)
	}

	us, ok := infoList["US"].(dbipCountry)
	if !ok {
		t.Fatalf("US not found or of unexpected type: %#v", infoList["US"])
	}
	wantUS := dbipCountry{
		Country: dbipCountryRecord{Names: wantNames("represented"), ISOCode: "US", GeoNameID: 6252001},
	}
	if us != wantUS {
		t.Errorf("US:\n got %+v\nwant %+v", us, wantUS)
	}
}
