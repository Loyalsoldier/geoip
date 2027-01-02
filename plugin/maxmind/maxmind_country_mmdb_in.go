package maxmind

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/oschwald/geoip2-golang/v2"
	"github.com/oschwald/maxminddb-golang/v2"
)

const (
	TypeGeoLite2CountryMMDBIn = "maxmindMMDB"
	DescGeoLite2CountryMMDBIn = "Convert MaxMind mmdb database to other formats"
)

func init() {
	lib.RegisterInputConfigCreator(TypeGeoLite2CountryMMDBIn, func(action lib.Action, data json.RawMessage) (lib.InputConverter, error) {
		return NewGeoLite2CountryMMDBInFromBytes(action, data)
	})
	lib.RegisterInputConverter(TypeGeoLite2CountryMMDBIn, &geolite2_country_mmdb_in{
		Description: DescGeoLite2CountryMMDBIn,
	})
}

type geolite2_country_mmdb_in struct {
	Type        string
	Action      lib.Action
	Description string
	URI         string
	Want        map[string]bool
	OnlyIPType  lib.IPType
}

func NewGeoLite2CountryMMDBIn(action lib.Action, opts ...lib.InputOption) (lib.InputConverter, error) {
	return newGeoLite2CountryMMDBIn(TypeGeoLite2CountryMMDBIn, DescGeoLite2CountryMMDBIn, action, opts...)
}

func NewGeoLite2CountryMMDBInFromBytes(action lib.Action, data []byte) (lib.InputConverter, error) {
	return newGeoLite2CountryMMDBInFromBytes(TypeGeoLite2CountryMMDBIn, DescGeoLite2CountryMMDBIn, action, data)
}

func (g *geolite2_country_mmdb_in) GetType() string {
	return g.Type
}

func (g *geolite2_country_mmdb_in) GetAction() lib.Action {
	return g.Action
}

func (g *geolite2_country_mmdb_in) GetDescription() string {
	return g.Description
}

func (g *geolite2_country_mmdb_in) Input(container lib.Container) (lib.Container, error) {
	var content []byte
	var err error
	switch {
	case strings.HasPrefix(strings.ToLower(g.URI), "http://"), strings.HasPrefix(strings.ToLower(g.URI), "https://"):
		content, err = lib.GetRemoteURLContent(g.URI)
	default:
		content, err = os.ReadFile(g.URI)
	}
	if err != nil {
		return nil, fmt.Errorf("❌ [type %s | action %s] %w", g.Type, g.Action, err)
	}

	entries := make(map[string]lib.Entry)
	err = g.generateEntries(content, entries)
	if err != nil {
		return nil, fmt.Errorf("❌ [type %s | action %s] %w", g.Type, g.Action, err)
	}

	if len(entries) == 0 {
		return nil, fmt.Errorf("❌ [type %s | action %s] no entry is generated", g.Type, g.Action)
	}

	ignoreIPType := lib.GetIgnoreIPType(g.OnlyIPType)

	for _, entry := range entries {
		switch g.Action {
		case lib.ActionAdd:
			if err := container.Add(entry, ignoreIPType); err != nil {
				return nil, fmt.Errorf("❌ [type %s | action %s] %w", g.Type, g.Action, err)
			}
		case lib.ActionRemove:
			if err := container.Remove(entry, lib.CaseRemovePrefix, ignoreIPType); err != nil {
				return nil, fmt.Errorf("❌ [type %s | action %s] %w", g.Type, g.Action, err)
			}
		default:
			return nil, fmt.Errorf("❌ [type %s | action %s] %w", g.Type, g.Action, lib.ErrUnknownAction)
		}
	}

	return container, nil
}

func (g *geolite2_country_mmdb_in) generateEntries(content []byte, entries map[string]lib.Entry) error {
	db, err := maxminddb.OpenBytes(content)
	if err != nil {
		return err
	}
	defer db.Close()

	err = db.Verify()
	if err != nil {
		return err
	}

	// Many networks share the same data record, which needs to be decoded only once.
	names := make(map[uintptr]string)
	var prefix netip.Prefix // passed by pointer to avoid an allocation per network
	for network := range db.Networks() {
		name, decoded := "", false
		if network.Found() {
			name, decoded = names[network.Offset()]
		}
		if !decoded {
			name, err = g.decodeName(network)
			if err != nil {
				return err
			}
			if network.Found() {
				names[network.Offset()] = name
			}
		}

		if name == "" || !network.Found() {
			continue
		}

		if len(g.Want) > 0 && !g.Want[name] {
			continue
		}

		entry, found := entries[name]
		if !found {
			entry = lib.NewEntry(name)
		}

		prefix = network.Prefix()
		if err := entry.AddPrefix(&prefix); err != nil {
			return err
		}

		if !found {
			entries[name] = entry
		}
	}

	return nil
}

// decodeName returns the list name of the network, which is empty if the
// network does not belong to any country.
func (g *geolite2_country_mmdb_in) decodeName(network maxminddb.Result) (string, error) {
	switch g.Type {
	case TypeGeoLite2CountryMMDBIn, TypeDBIPCountryMMDBIn:
		var record geoip2.Country
		if err := network.Decode(&record); err != nil {
			return "", err
		}

		for _, isoCode := range []string{
			record.Country.ISOCode,
			record.RegisteredCountry.ISOCode,
			record.RepresentedCountry.ISOCode,
		} {
			if isoCode = strings.TrimSpace(isoCode); isoCode != "" {
				return strings.ToUpper(isoCode), nil
			}
		}
		return "", nil

	case TypeIPInfoCountryMMDBIn:
		var record ipInfoLite
		if err := network.Decode(&record); err != nil {
			return "", err
		}
		return strings.ToUpper(strings.TrimSpace(record.CountryCode)), nil

	default:
		return "", lib.ErrNotSupportedFormat
	}
}
