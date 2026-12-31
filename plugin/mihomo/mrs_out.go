package mihomo

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/klauspost/compress/zstd"
	"go4.org/netipx"
)

const (
	TypeMRSOut = "mihomoMRS"
	DescMRSOut = "Convert data to mihomo MRS format"
)

var (
	defaultOutputDir = filepath.Join("./", "output", "mrs")
)

func init() {
	lib.RegisterOutputConfigCreator(TypeMRSOut, func(action lib.Action, data json.RawMessage) (lib.OutputConverter, error) {
		return NewMRSOutFromBytes(action, data)
	})
	lib.RegisterOutputConverter(TypeMRSOut, &mrs_out{
		Description: DescMRSOut,
	})
}

type mrs_out struct {
	Type        string
	Action      lib.Action
	Description string
	OutputDir   string
	Want        []string
	Exclude     []string
	OnlyIPType  lib.IPType
}

func NewMRSOut(action lib.Action, opts ...lib.OutputOption) (lib.OutputConverter, error) {
	m := &mrs_out{
		Type:        TypeMRSOut,
		Action:      action,
		Description: DescMRSOut,
		OutputDir:   defaultOutputDir,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(m)
		}
	}

	return m, nil
}

func WithOutputDir(dir string) lib.OutputOption {
	return func(m lib.OutputConverter) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			dir = defaultOutputDir
		}

		m.(*mrs_out).OutputDir = dir
	}
}

func WithOutputWantedList(lists []string) lib.OutputOption {
	return func(m lib.OutputConverter) {
		m.(*mrs_out).Want = lists
	}
}

func WithOutputExcludedList(lists []string) lib.OutputOption {
	return func(m lib.OutputConverter) {
		m.(*mrs_out).Exclude = lists
	}
}

func WithOutputOnlyIPType(onlyIPType lib.IPType) lib.OutputOption {
	return func(m lib.OutputConverter) {
		m.(*mrs_out).OnlyIPType = onlyIPType
	}
}

func NewMRSOutFromBytes(action lib.Action, data []byte) (lib.OutputConverter, error) {
	var tmp struct {
		OutputDir  string     `json:"outputDir"`
		Want       []string   `json:"wantedList"`
		Exclude    []string   `json:"excludedList"`
		OnlyIPType lib.IPType `json:"onlyIPType"`
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &tmp); err != nil {
			return nil, fmt.Errorf("❌ [type %s | action %s] %w", TypeMRSOut, action, err)
		}
	}

	return NewMRSOut(
		action,
		WithOutputDir(tmp.OutputDir),
		WithOutputWantedList(tmp.Want),
		WithOutputExcludedList(tmp.Exclude),
		WithOutputOnlyIPType(tmp.OnlyIPType),
	)
}

func (m *mrs_out) GetType() string {
	return m.Type
}

func (m *mrs_out) GetAction() lib.Action {
	return m.Action
}

func (m *mrs_out) GetDescription() string {
	return m.Description
}

func (m *mrs_out) Output(container lib.Container) error {
	encoder, err := zstd.NewWriter(nil)
	if err != nil {
		return fmt.Errorf("❌ [type %s | action %s] %w", m.Type, m.Action, err)
	}

	for _, name := range m.filterAndSortList(container) {
		entry, found := container.GetEntry(name)
		if !found {
			log.Printf("❌ entry %s not found\n", name)
			continue
		}

		if err := m.generate(entry, encoder); err != nil {
			return fmt.Errorf("❌ [type %s | action %s] %w", m.Type, m.Action, err)
		}
	}

	return nil
}

func (m *mrs_out) filterAndSortList(container lib.Container) []string {
	excludeMap := make(map[string]bool)
	for _, exclude := range m.Exclude {
		if exclude = strings.ToUpper(strings.TrimSpace(exclude)); exclude != "" {
			excludeMap[exclude] = true
		}
	}

	hasWantedList := false
	wantList := make([]string, 0, len(m.Want))
	for _, want := range m.Want {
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

func (m *mrs_out) generate(entry lib.Entry, encoder *zstd.Encoder) error {
	ipRanges, err := entry.MarshalIPRange(lib.GetIgnoreIPType(m.OnlyIPType))
	if err != nil {
		return err
	}

	if len(ipRanges) == 0 {
		return fmt.Errorf("entry %s has no CIDR", entry.GetName())
	}

	filename := strings.ToLower(entry.GetName()) + ".mrs"
	return m.writeFile(filename, ipRanges, encoder)
}

func (m *mrs_out) writeFile(filename string, ipRanges []netipx.IPRange, encoder *zstd.Encoder) error {
	if err := os.MkdirAll(m.OutputDir, 0755); err != nil {
		return err
	}

	f, err := os.Create(filepath.Join(m.OutputDir, filename))
	if err != nil {
		return err
	}
	defer f.Close()

	// Start an independent stream per file, reusing the encoder's buffers.
	encoder.Reset(f)
	if err := convertToMrs(ipRanges, encoder); err != nil {
		return err
	}

	log.Printf("✅ [%s] %s --> %s", m.Type, filename, m.OutputDir)

	return nil
}

func convertToMrs(ipRanges []netipx.IPRange, encoder *zstd.Encoder) (err error) {
	defer func() {
		if closeErr := encoder.Close(); err == nil {
			err = closeErr
		}
	}()

	// header
	_, err = encoder.Write(mrsMagicBytes[:])
	if err != nil {
		return err
	}

	// behavior
	_, err = encoder.Write([]byte{1}) // RuleBehavior IPCIDR = 1
	if err != nil {
		return err
	}

	// count
	count := int64(len(ipRanges))
	err = binary.Write(encoder, binary.BigEndian, count)
	if err != nil {
		return err
	}

	// extra (reserved for future using)
	var extra []byte
	err = binary.Write(encoder, binary.BigEndian, int64(len(extra)))
	if err != nil {
		return err
	}
	_, err = encoder.Write(extra)
	if err != nil {
		return err
	}

	//
	// rule
	//
	// version
	_, err = encoder.Write([]byte{1})
	if err != nil {
		return err
	}

	// rule length
	err = binary.Write(encoder, binary.BigEndian, int64(len(ipRanges)))
	if err != nil {
		return err
	}

	// As16 already returns the address bytes in network order.
	var addr [16]byte
	for _, ipRange := range ipRanges {
		addr = ipRange.From().As16()
		if _, err := encoder.Write(addr[:]); err != nil {
			return err
		}

		addr = ipRange.To().As16()
		if _, err := encoder.Write(addr[:]); err != nil {
			return err
		}
	}

	return nil
}
