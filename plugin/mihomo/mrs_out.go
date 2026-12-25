package mihomo

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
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
	// All the files are compressed by one and the same encoder.
	encoder := new(mrsEncoder)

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

func (m *mrs_out) generate(entry lib.Entry, encoder *mrsEncoder) error {
	ipRanges, err := entry.MarshalIPRange(lib.GetIgnoreIPType(m.OnlyIPType))
	if err != nil {
		return err
	}

	if len(ipRanges) == 0 {
		return fmt.Errorf("entry %s has no CIDR", entry.GetName())
	}

	filename := strings.ToLower(entry.GetName()) + ".mrs"
	if err := m.writeFile(filename, ipRanges, encoder); err != nil {
		return err
	}

	return nil
}

func (m *mrs_out) writeFile(filename string, ipRanges []netipx.IPRange, encoder *mrsEncoder) error {
	if err := os.MkdirAll(m.OutputDir, 0755); err != nil {
		return err
	}

	f, err := os.Create(filepath.Join(m.OutputDir, filename))
	if err != nil {
		return err
	}
	defer f.Close()

	err = encoder.encode(ipRanges, f)
	if err != nil {
		return err
	}

	log.Printf("✅ [%s] %s --> %s", m.Type, filename, m.OutputDir)

	return nil
}

func (m *mrs_out) convertToMrs(ipRanges []netipx.IPRange, w io.Writer) (err error) {
	return new(mrsEncoder).encode(ipRanges, w)
}

// mrsEncoder converts IP ranges to MRS format.
//
// Creating a zstd encoder is costly, as it allocates and clears tens of megabytes
// of memory, which takes much more time than compressing a small file. So the zstd
// encoder is created only once, and reset to be reused for the next file, which makes
// it compress the next file as a new and independent stream, just as a new one does.
type mrsEncoder struct {
	zstd *zstd.Encoder
}

// reset returns the zstd encoder that compresses a new stream to w.
func (e *mrsEncoder) reset(w io.Writer) (*zstd.Encoder, error) {
	if e.zstd == nil {
		encoder, err := zstd.NewWriter(w)
		if err != nil {
			return nil, err
		}
		e.zstd = encoder
		return encoder, nil
	}

	e.zstd.Reset(w)
	return e.zstd, nil
}

// encode converts ipRanges to MRS format and writes the result to w.
func (e *mrsEncoder) encode(ipRanges []netipx.IPRange, w io.Writer) (err error) {
	encoder, err := e.reset(w)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := encoder.Close(); err == nil {
			err = closeErr
		}
	}()

	// The uncompressed data is assembled in memory and handed over to the encoder
	// in one go, rather than in hundreds of thousands of tiny writes. The encoder
	// splits its input into blocks of a fixed size by itself, so the compressed
	// data does not depend on how the input is passed to it.
	const headerSize = len(mrsMagicBytes) + 1 + 8 + 8 + 1 + 8
	const rangeSize = 16 + 16

	data := make([]byte, 0, headerSize+len(ipRanges)*rangeSize)

	// header
	data = append(data, mrsMagicBytes[:]...)

	// behavior
	data = append(data, 1) // RuleBehavior IPCIDR = 1

	// count
	data = binary.BigEndian.AppendUint64(data, uint64(len(ipRanges)))

	// extra (reserved for future using)
	data = binary.BigEndian.AppendUint64(data, 0)

	//
	// rule
	//
	// version
	data = append(data, 1)

	// rule length
	data = binary.BigEndian.AppendUint64(data, uint64(len(ipRanges)))

	for _, ipRange := range ipRanges {
		from := ipRange.From().As16()
		data = append(data, from[:]...)

		to := ipRange.To().As16()
		data = append(data, to[:]...)
	}

	_, err = encoder.Write(data)
	return err
}
