package maxmind

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/geoip2-golang/v2"
	"github.com/oschwald/maxminddb-golang/v2"
	"github.com/oschwald/maxminddb-golang/v2/mmdbdata"
)

var (
	defaultGeoLite2CountryMMDBOutputName = "Country.mmdb"

	defaultMaxmindOutputDir = filepath.Join("./", "output", "maxmind")
	defaultDBIPOutputDir    = filepath.Join("./", "output", "db-ip")
	defaultIPInfoOutputDir  = filepath.Join("./", "output", "ipinfo")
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

// mmdbValue decodes any MMDB value into its mmdbwriter counterpart as is,
// keeping all the keys and the original data types.
type mmdbValue struct {
	Data mmdbtype.DataType
}

func (m *mmdbValue) UnmarshalMaxMindDB(d *mmdbdata.Decoder) error {
	data, err := decodeMMDBValue(d)
	if err != nil {
		return err
	}
	m.Data = data
	return nil
}

func decodeMMDBValue(d *mmdbdata.Decoder) (mmdbtype.DataType, error) {
	kind, err := d.PeekKind()
	if err != nil {
		return nil, err
	}

	switch kind {
	case mmdbdata.KindMap:
		iter, size, err := d.ReadMap()
		if err != nil {
			return nil, err
		}
		result := make(mmdbtype.Map, size)
		for key, err := range iter {
			if err != nil {
				return nil, err
			}
			name := mmdbtype.String(key)
			value, err := decodeMMDBValue(d)
			if err != nil {
				return nil, err
			}
			result[name] = value
		}
		return result, nil

	case mmdbdata.KindSlice:
		iter, size, err := d.ReadSlice()
		if err != nil {
			return nil, err
		}
		result := make(mmdbtype.Slice, 0, size)
		for err := range iter {
			if err != nil {
				return nil, err
			}
			value, err := decodeMMDBValue(d)
			if err != nil {
				return nil, err
			}
			result = append(result, value)
		}
		return result, nil

	case mmdbdata.KindString:
		v, err := d.ReadString()
		return mmdbtype.String(v), err

	case mmdbdata.KindBytes:
		v, err := d.ReadBytes()
		return mmdbtype.Bytes(bytes.Clone(v)), err

	case mmdbdata.KindBool:
		v, err := d.ReadBool()
		return mmdbtype.Bool(v), err

	case mmdbdata.KindFloat32:
		v, err := d.ReadFloat32()
		return mmdbtype.Float32(v), err

	case mmdbdata.KindFloat64:
		v, err := d.ReadFloat64()
		return mmdbtype.Float64(v), err

	case mmdbdata.KindInt32:
		v, err := d.ReadInt32()
		return mmdbtype.Int32(v), err

	case mmdbdata.KindUint16:
		v, err := d.ReadUint16()
		return mmdbtype.Uint16(v), err

	case mmdbdata.KindUint32:
		v, err := d.ReadUint32()
		return mmdbtype.Uint32(v), err

	case mmdbdata.KindUint64:
		v, err := d.ReadUint64()
		return mmdbtype.Uint64(v), err

	case mmdbdata.KindUint128:
		hi, lo, err := d.ReadUint128()
		if err != nil {
			return nil, err
		}
		v := new(big.Int).SetUint64(hi)
		v.Lsh(v, 64).Or(v, new(big.Int).SetUint64(lo))
		return (*mmdbtype.Uint128)(v), nil

	default:
		return nil, fmt.Errorf("unsupported MMDB data type: %v", kind)
	}
}

// getDBIPCountryInfo picks the country related info from a DB-IP record.
// The data is passed through as is, so all the languages of the localized names
// in the source MMDB file are kept.
func getDBIPCountryInfo(record mmdbtype.Map) (string, mmdbtype.Map) {
	for _, key := range []mmdbtype.String{"country", "registered_country", "represented_country"} {
		country, ok := record[key].(mmdbtype.Map)
		if !ok {
			continue
		}
		isoCode, _ := country["iso_code"].(mmdbtype.String)
		countryCode := strings.ToUpper(strings.TrimSpace(string(isoCode)))
		if countryCode == "" {
			continue
		}

		if key == "represented_country" {
			country = maps.Clone(country)
			delete(country, "type")
		}

		info := mmdbtype.Map{"country": country}
		if continent, ok := record["continent"].(mmdbtype.Map); ok && len(continent) > 0 {
			info["continent"] = continent
		}
		return countryCode, info
	}

	return "", nil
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

	db, err := maxminddb.OpenBytes(content)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	err = db.Verify()
	if err != nil {
		return nil, err
	}

	infoList := make(map[string]any)
	seenOffsets := make(map[uintptr]bool)
	for network := range db.Networks() {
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
			// Many networks share the same data record, decode each of them only once
			if seenOffsets[network.Offset()] {
				continue
			}
			seenOffsets[network.Offset()] = true

			var record mmdbValue
			err := network.Decode(&record)
			if err != nil {
				return nil, err
			}

			recordMap, ok := record.Data.(mmdbtype.Map)
			if !ok {
				continue
			}
			countryCode, info := getDBIPCountryInfo(recordMap)
			if countryCode == "" {
				continue
			}
			if _, found := infoList[countryCode]; !found {
				infoList[countryCode] = info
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
