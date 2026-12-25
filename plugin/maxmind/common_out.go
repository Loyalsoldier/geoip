package maxmind

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Loyalsoldier/geoip/lib"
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

func (g *geolite2_country_mmdb_out) GetExtraInfo() (map[string]any, error) {
	if strings.TrimSpace(g.SourceMMDBURI) == "" {
		return nil, nil
	}

	var content []byte
	var err error
	switch {
	case strings.HasPrefix(strings.ToLower(g.SourceMMDBURI), "http://"), strings.HasPrefix(strings.ToLower(g.SourceMMDBURI), "https://"):
		content, err = lib.GetRemoteURLContent(g.SourceMMDBURI)
	default:
		content, err = os.ReadFile(g.SourceMMDBURI)
	}
	if err != nil {
		return nil, err
	}

	// The same source MMDB file is usually read by several outputs in a row.
	// The extra info only depends on the output format and the content of
	// the file, so the one of the last file is kept to be used again.
	source := extraInfoSource{outputType: g.Type, hash: sha256.Sum256(content)}
	if infoList, found := lastExtraInfo.load(source); found {
		return infoList, nil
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

	// A data record is shared by all the networks that belong to the same country,
	// and decoding a record always gives the same result. As only the first network
	// of each country is used, a data record that has already been decoded
	// has nothing new to offer and can be skipped.
	decodedOffsets := make(map[uintptr]struct{})

	infoList := make(map[string]any)
	for network := range db.Networks() {
		if network.Found() {
			offset := network.Offset()
			if _, decoded := decodedOffsets[offset]; decoded {
				continue
			}
			decodedOffsets[offset] = struct{}{}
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

	lastExtraInfo.store(source, infoList)

	return infoList, nil
}

// extraInfoSource identifies what the extra info is generated from.
type extraInfoSource struct {
	outputType string
	hash       [sha256.Size]byte
}

// lastExtraInfo is the extra info generated from the last source MMDB file.
var lastExtraInfo extraInfoCache

type extraInfoCache struct {
	mu       sync.Mutex
	source   extraInfoSource
	infoList map[string]any
}

// load returns a copy of the extra info, if it is generated from source.
func (c *extraInfoCache) load(source extraInfoSource) (map[string]any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.infoList == nil || c.source != source {
		return nil, false
	}
	return maps.Clone(c.infoList), true
}

// store keeps a copy of the extra info generated from source.
func (c *extraInfoCache) store(source extraInfoSource, infoList map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.source, c.infoList = source, maps.Clone(infoList)
}
