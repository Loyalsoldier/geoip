package v2ray

import (
	"encoding/json"
	"fmt"
	"iter"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
	"google.golang.org/protobuf/proto"
)

const (
	TypeGeoIPDatOut = "v2rayGeoIPDat"
	DescGeoIPDatOut = "Convert data to V2Ray GeoIP dat format"
)

var (
	defaultOutputName = "geoip.dat"
	defaultOutputDir  = filepath.Join("./", "output", "dat")
)

func init() {
	lib.RegisterOutputConfigCreator(TypeGeoIPDatOut, func(action lib.Action, data json.RawMessage) (lib.OutputConverter, error) {
		return NewGeoIPDatOutFromBytes(action, data)
	})
	lib.RegisterOutputConverter(TypeGeoIPDatOut, &geoip_dat_out{
		Description: DescGeoIPDatOut,
	})
}

type geoip_dat_out struct {
	Type           string
	Action         lib.Action
	Description    string
	OutputName     string
	OutputDir      string
	Want           []string
	Exclude        []string
	OneFilePerList bool
	OnlyIPType     lib.IPType
}

func NewGeoIPDatOut(action lib.Action, opts ...lib.OutputOption) (lib.OutputConverter, error) {
	g := &geoip_dat_out{
		Type:        TypeGeoIPDatOut,
		Action:      action,
		Description: DescGeoIPDatOut,
		OutputName:  defaultOutputName,
		OutputDir:   defaultOutputDir,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(g)
		}
	}

	return g, nil
}

func WithOutputName(name string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		name = strings.TrimSpace(name)
		if name == "" {
			name = defaultOutputName
		}

		g.(*geoip_dat_out).OutputName = name
	}
}

func WithOutputDir(dir string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			dir = defaultOutputDir
		}

		g.(*geoip_dat_out).OutputDir = dir
	}
}

func WithOutputWantedList(lists []string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geoip_dat_out).Want = lists
	}
}

func WithOutputExcludedList(lists []string) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geoip_dat_out).Exclude = lists
	}
}

func WithOneFilePerList(oneFilePerList bool) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geoip_dat_out).OneFilePerList = oneFilePerList
	}
}

func WithOutputOnlyIPType(onlyIPType lib.IPType) lib.OutputOption {
	return func(g lib.OutputConverter) {
		g.(*geoip_dat_out).OnlyIPType = onlyIPType
	}
}

func NewGeoIPDatOutFromBytes(action lib.Action, data []byte) (lib.OutputConverter, error) {
	var tmp struct {
		OutputName     string     `json:"outputName"`
		OutputDir      string     `json:"outputDir"`
		Want           []string   `json:"wantedList"`
		Exclude        []string   `json:"excludedList"`
		OneFilePerList bool       `json:"oneFilePerList"`
		OnlyIPType     lib.IPType `json:"onlyIPType"`
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &tmp); err != nil {
			return nil, fmt.Errorf("❌ [type %s | action %s] %w", TypeGeoIPDatOut, action, err)
		}
	}

	return NewGeoIPDatOut(
		action,
		WithOutputName(tmp.OutputName),
		WithOutputDir(tmp.OutputDir),
		WithOutputWantedList(tmp.Want),
		WithOutputExcludedList(tmp.Exclude),
		WithOneFilePerList(tmp.OneFilePerList),
		WithOutputOnlyIPType(tmp.OnlyIPType),
	)
}

func (g *geoip_dat_out) GetType() string {
	return g.Type
}

func (g *geoip_dat_out) GetAction() lib.Action {
	return g.Action
}

func (g *geoip_dat_out) GetDescription() string {
	return g.Description
}

func (g *geoip_dat_out) Output(container lib.Container) error {
	return lib.RunOutputSteps(g.OutputSteps(container))
}

func (g *geoip_dat_out) OutputSteps(container lib.Container) iter.Seq[lib.OutputStep] {
	names := g.filterAndSortList(container)
	read := func(entry lib.Entry) ([]netip.Prefix, error) {
		return entry.MarshalPrefix(lib.GetIgnoreIPType(g.OnlyIPType))
	}

	if g.OneFilePerList {
		return lib.OutputStepsPerList(g, container, names, read,
			func(name string, prefixes []netip.Prefix) ([]byte, error) {
				geoIP, err := g.generateGeoIP(name, prefixes)
				if err != nil {
					return nil, err
				}
				return proto.Marshal(&GeoIPList{Entry: []*GeoIP{geoIP}})
			},
			func(name string, data []byte) error {
				return g.writeFile(strings.ToLower(name)+".dat", data)
			},
		)
	}

	return func(yield func(lib.OutputStep) bool) {
		type list struct {
			name     string
			prefixes []netip.Prefix
		}

		// Lists after the first one that fails are never reached
		lists := make([]list, 0, len(names))
		var missing []string
		var err error
		for _, name := range names {
			entry, found := container.GetEntry(name)
			if !found {
				missing = append(missing, name)
				continue
			}

			var prefixes []netip.Prefix
			prefixes, err = read(entry)
			if err != nil {
				break
			}
			lists = append(lists, list{name: entry.GetName(), prefixes: prefixes})
		}

		var data []byte
		yield(lib.OutputStep{
			Work: func() {
				if err != nil || len(lists) == 0 {
					return
				}

				geoIPList := &GeoIPList{Entry: make([]*GeoIP, 0, len(lists))}
				for _, list := range lists {
					var geoIP *GeoIP
					geoIP, err = g.generateGeoIP(list.name, list.prefixes)
					if err != nil {
						return
					}
					geoIPList.Entry = append(geoIPList.Entry, geoIP)
				}

				// Sort to make reproducible builds
				g.sort(geoIPList)
				data, err = proto.Marshal(geoIPList)
			},
			Commit: func() error {
				for _, name := range missing {
					log.Printf("❌ entry %s not found\n", name)
				}
				if err == nil && len(lists) > 0 {
					err = g.writeFile(g.OutputName, data)
				}
				if err != nil {
					return fmt.Errorf("❌ [type %s | action %s] %w", g.Type, g.Action, err)
				}
				return nil
			},
		})
	}
}

func (g *geoip_dat_out) filterAndSortList(container lib.Container) []string {
	excludeMap := make(map[string]bool)
	for _, exclude := range g.Exclude {
		if exclude = strings.ToUpper(strings.TrimSpace(exclude)); exclude != "" {
			excludeMap[exclude] = true
		}
	}

	hasWantedList := false
	wantList := make([]string, 0, len(g.Want))
	for _, want := range g.Want {
		if want = strings.ToUpper(strings.TrimSpace(want)); want != "" {
			hasWantedList = true
			if !excludeMap[want] {
				wantList = append(wantList, want)
			}
		}
	}

	if hasWantedList {
		if len(wantList) == 0 {
			return []string{}
		}

		// Sort the list
		slices.Sort(wantList)
		return wantList
	}

	list := make([]string, 0, container.Len())
	for entry := range container.Loop() {
		name := entry.GetName()
		if excludeMap[name] {
			continue
		}
		list = append(list, name)
	}

	// Sort the list
	slices.Sort(list)

	return list
}

func (g *geoip_dat_out) generateGeoIP(name string, prefixes []netip.Prefix) (*GeoIP, error) {
	if len(prefixes) == 0 {
		return nil, fmt.Errorf("entry %s has no CIDR", name)
	}

	// Allocate all messages and all addresses at once instead of one by one
	cidrs := make([]CIDR, len(prefixes))
	ips := make([]byte, 0, len(prefixes)*net.IPv6len)

	v2rayCIDR := make([]*CIDR, 0, len(prefixes))
	for i, prefix := range prefixes {
		start := len(ips)
		if addr := prefix.Addr(); addr.Is4() {
			ip := addr.As4()
			ips = append(ips, ip[:]...)
		} else {
			ip := addr.As16()
			ips = append(ips, ip[:]...)
		}

		cidr := &cidrs[i]
		cidr.Ip = ips[start:len(ips):len(ips)]
		cidr.Prefix = uint32(prefix.Bits())
		v2rayCIDR = append(v2rayCIDR, cidr)
	}

	return &GeoIP{
		CountryCode: name,
		Cidr:        v2rayCIDR,
	}, nil
}

// Sort by country code to make reproducible builds
func (g *geoip_dat_out) sort(list *GeoIPList) {
	sort.SliceStable(list.Entry, func(i, j int) bool {
		return list.Entry[i].CountryCode < list.Entry[j].CountryCode
	})
}

func (g *geoip_dat_out) writeFile(filename string, geoIPBytes []byte) error {
	if err := os.MkdirAll(g.OutputDir, 0755); err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(g.OutputDir, filename), geoIPBytes, 0644); err != nil {
		return err
	}

	log.Printf("✅ [%s] %s --> %s", g.Type, filename, g.OutputDir)

	return nil
}
