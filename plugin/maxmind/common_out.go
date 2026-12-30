package maxmind

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/geoip2-golang/v2"
	"github.com/oschwald/maxminddb-golang/v2"
)

var (
	defaultGeoLite2CountryMMDBOutputName = "Country.mmdb"

	defaultMaxmindOutputDir = filepath.Join("./", "output", "maxmind")
	defaultDBIPOutputDir    = filepath.Join("./", "output", "db-ip")
	defaultIPInfoOutputDir  = filepath.Join("./", "output", "ipinfo")
)

// Reference: https://github.com/oschwald/geoip2-golang/blob/v2.5.0/models.go
var (
	zeroDBIPLanguageNames      dbipLanguageNames
	zeroDBIPContinent          dbipContinent
	zeroDBIPCountryRecord      dbipCountryRecord
	zeroDBIPRepresentedCountry dbipRepresentedCountry
)

// Reference: https://ipinfo.io/lite
type ipInfoLite struct {
	ASN           string `maxminddb:"asn"`
	ASName        string `maxminddb:"as_name"`
	ASDomain      string `maxminddb:"as_domain"`
	Continent     string `maxminddb:"continent"`
	ContinentCode string `maxminddb:"continent_code"`
	Country       string `maxminddb:"country"`
	CountryCode   string `maxminddb:"country_code"`
}

// The DB-IP types below are deliberately flat and must NOT embed any geoip2 types.
// The geoip2 types implement custom MaxMind DB unmarshalers, which are promoted
// to the outer type when embedded, making the decoder ignore the fields of the outer type.
//
// Reference: https://github.com/oschwald/geoip2-golang/blob/v2.5.0/models.go
type dbipLanguageNames struct {
	German              string `json:"de,omitzero"    maxminddb:"de,maxsize:1024"`
	English             string `json:"en,omitzero"    maxminddb:"en,maxsize:1024"`
	Spanish             string `json:"es,omitzero"    maxminddb:"es,maxsize:1024"`
	Persian             string `json:"fa,omitzero"    maxminddb:"fa,maxsize:1024"`
	French              string `json:"fr,omitzero"    maxminddb:"fr,maxsize:1024"`
	Japanese            string `json:"ja,omitzero"    maxminddb:"ja,maxsize:1024"`
	Korean              string `json:"ko,omitzero"    maxminddb:"ko,maxsize:1024"`
	BrazilianPortuguese string `json:"pt-BR,omitzero" maxminddb:"pt-BR,maxsize:1024"`
	Russian             string `json:"ru,omitzero"    maxminddb:"ru,maxsize:1024"`
	SimplifiedChinese   string `json:"zh-CN,omitzero" maxminddb:"zh-CN,maxsize:1024"`
}

func (d dbipLanguageNames) HasData() bool {
	return d != zeroDBIPLanguageNames
}

// Reference: https://github.com/oschwald/geoip2-golang/blob/v2.5.0/models.go
type dbipContinent struct {
	Names     dbipLanguageNames `json:"names,omitzero"      maxminddb:"names"`
	Code      string            `json:"code,omitzero"       maxminddb:"code,maxsize:16"`
	GeoNameID uint              `json:"geoname_id,omitzero" maxminddb:"geoname_id"`
}

func (d dbipContinent) HasData() bool {
	return d != zeroDBIPContinent
}

// Reference: https://github.com/oschwald/geoip2-golang/blob/v2.5.0/models.go
type dbipCountryRecord struct {
	Names             dbipLanguageNames `json:"names,omitzero"                maxminddb:"names"`
	ISOCode           string            `json:"iso_code,omitzero"             maxminddb:"iso_code,maxsize:16"`
	GeoNameID         uint              `json:"geoname_id,omitzero"           maxminddb:"geoname_id"`
	IsInEuropeanUnion bool              `json:"is_in_european_union,omitzero" maxminddb:"is_in_european_union"`
}

func (d dbipCountryRecord) HasData() bool {
	return d != zeroDBIPCountryRecord
}

// Reference: https://github.com/oschwald/geoip2-golang/blob/v2.5.0/models.go
type dbipRepresentedCountry struct {
	Names             dbipLanguageNames `json:"names,omitzero"                maxminddb:"names"`
	ISOCode           string            `json:"iso_code,omitzero"             maxminddb:"iso_code,maxsize:16"`
	Type              string            `json:"type,omitzero"                 maxminddb:"type,maxsize:128"`
	GeoNameID         uint              `json:"geoname_id,omitzero"           maxminddb:"geoname_id"`
	IsInEuropeanUnion bool              `json:"is_in_european_union,omitzero" maxminddb:"is_in_european_union"`
}

func (d dbipRepresentedCountry) HasData() bool {
	return d != zeroDBIPRepresentedCountry
}

// Reference: https://github.com/oschwald/geoip2-golang/blob/v2.5.0/models.go
type dbipCountry struct {
	Traits             geoip2.CountryTraits   `json:"traits,omitzero"              maxminddb:"traits"`
	Continent          dbipContinent          `json:"continent,omitzero"           maxminddb:"continent"`
	RepresentedCountry dbipRepresentedCountry `json:"represented_country,omitzero" maxminddb:"represented_country"`
	Country            dbipCountryRecord      `json:"country,omitzero"             maxminddb:"country"`
	RegisteredCountry  dbipCountryRecord      `json:"registered_country,omitzero"  maxminddb:"registered_country"`
}

func (d dbipCountry) HasData() bool {
	return d.Continent.HasData() || d.RepresentedCountry.HasData() ||
		d.Country.HasData() || d.RegisteredCountry.HasData() || d.Traits.HasData()
}

func newGeoLite2CountryMMDBOut(iType string, iDesc string, action lib.Action, opts ...lib.OutputOption) (lib.OutputConverter, error) {
	g := &geolite2_country_mmdb_out{
		Type:        iType,
		Action:      action,
		Description: iDesc,
		OutputName:  defaultGeoLite2CountryMMDBOutputName,
		OutputDir:   getDefaultMMDBOutputDir(iType),
	}

	for _, opt := range opts {
		if opt != nil {
			opt(g)
		}
	}

	return g, nil
}

func newGeoLite2CountryMMDBOutFromBytes(iType string, iDesc string, action lib.Action, data []byte) (lib.OutputConverter, error) {
	var tmp struct {
		OutputName string     `json:"outputName"`
		OutputDir  string     `json:"outputDir"`
		Want       []string   `json:"wantedList"`
		Overwrite  []string   `json:"overwriteList"`
		Exclude    []string   `json:"excludedList"`
		OnlyIPType lib.IPType `json:"onlyIPType"`

		SourceMMDBURI string `json:"sourceMMDBURI"`
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &tmp); err != nil {
			return nil, fmt.Errorf("❌ [type %s | action %s] %w", iType, action, err)
		}
	}

	return newGeoLite2CountryMMDBOut(
		iType,
		iDesc,
		action,
		WithOutputName(tmp.OutputName),
		WithOutputDir(tmp.OutputDir),
		WithOutputWantedList(tmp.Want),
		WithOverwriteList(tmp.Overwrite),
		WithOutputExcludedList(tmp.Exclude),
		WithOutputOnlyIPType(tmp.OnlyIPType),
		WithSourceMMDBURI(tmp.SourceMMDBURI),
	)
}

func getDefaultMMDBOutputDir(iType string) string {
	switch iType {
	case TypeDBIPCountryMMDBOut:
		return defaultDBIPOutputDir
	case TypeIPInfoCountryMMDBOut:
		return defaultIPInfoOutputDir
	default:
		return defaultMaxmindOutputDir
	}
}

func WithOutputName(name string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		name = strings.TrimSpace(name)
		if name == "" {
			name = defaultGeoLite2CountryMMDBOutputName
		}

		g.(*geolite2_country_mmdb_out).OutputName = name
	}
}

// WithOutputDir sets the output directory. An empty dir means the default
// output directory of the corresponding output format.
func WithOutputDir(dir string) lib.OutputOption {
	dir = strings.TrimSpace(dir)
	return func(g lib.OutputConverter) {
		outputDir := dir
		if outputDir == "" {
			outputDir = getDefaultMMDBOutputDir(g.(*geolite2_country_mmdb_out).Type)
		}

		g.(*geolite2_country_mmdb_out).OutputDir = outputDir
	}
}

func WithOutputWantedList(lists []string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geolite2_country_mmdb_out).Want = lists
	}
}

func WithOverwriteList(lists []string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geolite2_country_mmdb_out).Overwrite = lists
	}
}

func WithOutputExcludedList(lists []string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geolite2_country_mmdb_out).Exclude = lists
	}
}

func WithOutputOnlyIPType(onlyIPType lib.IPType) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geolite2_country_mmdb_out).OnlyIPType = onlyIPType
	}
}

func WithSourceMMDBURI(uri string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geolite2_country_mmdb_out).SourceMMDBURI = strings.TrimSpace(uri)
	}
}

// entryNameKeyGenerator generates keys for the records built by marshalData.
//
// Every record contains the name of its entry, and an entry has exactly one record per database,
// so the name identifies the record. This is much cheaper than the default key generator, which
// serializes and hashes the whole record for every single node inserted into the tree.
type entryNameKeyGenerator struct {
	key []byte
}

func (e *entryNameKeyGenerator) Key(record mmdbtype.DataType) ([]byte, error) {
	if record, ok := record.(mmdbtype.Map); ok {
		name, ok := record["country_code"].(mmdbtype.String)
		if !ok {
			if country, isMap := record["country"].(mmdbtype.Map); isMap {
				name, ok = country["iso_code"].(mmdbtype.String)
			}
		}
		if ok {
			e.key = append(e.key[:0], name...)
			return e.key, nil
		}
	}

	return nil, fmt.Errorf("record has no entry name: %v", record)
}

func (g *geolite2_country_mmdb_out) isSourceRemote() bool {
	uri := strings.ToLower(g.SourceMMDBURI)
	return strings.HasPrefix(uri, "http://") || strings.HasPrefix(uri, "https://")
}

// isSourceRereadable reports whether reading the source more than once is cheap and harmless,
// which is not the case for remote files and for special files such as pipes.
func (g *geolite2_country_mmdb_out) isSourceRereadable() bool {
	if strings.TrimSpace(g.SourceMMDBURI) == "" {
		return true
	}
	if g.isSourceRemote() {
		return false
	}
	info, err := os.Stat(g.SourceMMDBURI)
	return err == nil && info.Mode().IsRegular()
}

func (g *geolite2_country_mmdb_out) readSource() ([]byte, error) {
	switch {
	case strings.TrimSpace(g.SourceMMDBURI) == "":
		return nil, nil
	case g.isSourceRemote():
		return lib.GetRemoteURLContent(g.SourceMMDBURI)
	default:
		return os.ReadFile(g.SourceMMDBURI)
	}
}

func (g *geolite2_country_mmdb_out) parseExtraInfo(content []byte) (map[string]any, error) {
	if strings.TrimSpace(g.SourceMMDBURI) == "" {
		return nil, nil
	}

	db, err := maxminddb.OpenBytes(content)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	err = db.Verify()
	if err != nil {
		return nil, err
	}

	// Many networks share the same data record, and only the first record of each country is kept,
	// so decode each distinct record only once.
	// Reference: https://pkg.go.dev/github.com/oschwald/maxminddb-golang/v2#Result.Offset
	decoded := make(map[uintptr]struct{})

	infoList := make(map[string]any)
	for network := range db.Networks() {
		if network.Found() {
			if _, found := decoded[network.Offset()]; found {
				continue
			}
			decoded[network.Offset()] = struct{}{}
		}

		switch g.Type {
		case TypeGeoLite2CountryMMDBOut:
			var record geoip2.Country
			err := network.Decode(&record)
			if err != nil {
				return nil, err
			}

			switch {
			case strings.TrimSpace(record.Country.ISOCode) != "":
				countryCode := strings.ToUpper(strings.TrimSpace(record.Country.ISOCode))
				if _, found := infoList[countryCode]; !found {
					infoList[countryCode] = geoip2.Country{
						Continent: record.Continent,
						Country:   record.Country,
					}
				}

			case strings.TrimSpace(record.RegisteredCountry.ISOCode) != "":
				countryCode := strings.ToUpper(strings.TrimSpace(record.RegisteredCountry.ISOCode))
				if _, found := infoList[countryCode]; !found {
					infoList[countryCode] = geoip2.Country{
						Continent: record.Continent,
						Country:   record.RegisteredCountry,
					}
				}

			case strings.TrimSpace(record.RepresentedCountry.ISOCode) != "":
				countryCode := strings.ToUpper(strings.TrimSpace(record.RepresentedCountry.ISOCode))
				if _, found := infoList[countryCode]; !found {
					infoList[countryCode] = geoip2.Country{
						Continent: record.Continent,
						Country: geoip2.CountryRecord{
							Names:             record.RepresentedCountry.Names,
							ISOCode:           record.RepresentedCountry.ISOCode,
							GeoNameID:         record.RepresentedCountry.GeoNameID,
							IsInEuropeanUnion: record.RepresentedCountry.IsInEuropeanUnion,
						},
					}
				}
			}

		case TypeDBIPCountryMMDBOut:
			var record dbipCountry
			err := network.Decode(&record)
			if err != nil {
				return nil, err
			}

			switch {
			case strings.TrimSpace(record.Country.ISOCode) != "":
				countryCode := strings.ToUpper(strings.TrimSpace(record.Country.ISOCode))
				if _, found := infoList[countryCode]; !found {
					infoList[countryCode] = dbipCountry{
						Continent: record.Continent,
						Country:   record.Country,
					}
				}

			case strings.TrimSpace(record.RegisteredCountry.ISOCode) != "":
				countryCode := strings.ToUpper(strings.TrimSpace(record.RegisteredCountry.ISOCode))
				if _, found := infoList[countryCode]; !found {
					infoList[countryCode] = dbipCountry{
						Continent: record.Continent,
						Country:   record.RegisteredCountry,
					}
				}

			case strings.TrimSpace(record.RepresentedCountry.ISOCode) != "":
				countryCode := strings.ToUpper(strings.TrimSpace(record.RepresentedCountry.ISOCode))
				if _, found := infoList[countryCode]; !found {
					infoList[countryCode] = dbipCountry{
						Continent: record.Continent,
						Country: dbipCountryRecord{
							Names:             record.RepresentedCountry.Names,
							ISOCode:           record.RepresentedCountry.ISOCode,
							GeoNameID:         record.RepresentedCountry.GeoNameID,
							IsInEuropeanUnion: record.RepresentedCountry.IsInEuropeanUnion,
						},
					}
				}
			}

		case TypeIPInfoCountryMMDBOut:
			var record ipInfoLite
			err := network.Decode(&record)
			if err != nil {
				return nil, err
			}
			countryCode := strings.ToUpper(strings.TrimSpace(record.CountryCode))
			if countryCode == "" {
				continue
			}
			if _, found := infoList[countryCode]; !found {
				record.ASN = ""
				record.ASName = ""
				record.ASDomain = ""
				infoList[countryCode] = record
			}

		default:
			return nil, lib.ErrNotSupportedFormat
		}

	}

	if len(infoList) == 0 {
		return nil, fmt.Errorf("no extra info found in the source MMDB file: %s", g.SourceMMDBURI)
	}

	return infoList, nil
}
