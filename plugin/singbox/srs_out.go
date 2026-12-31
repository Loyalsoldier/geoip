package singbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/sagernet/sing-box/common/srs"
	"github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

const (
	TypeSRSOut = "singboxSRS"
	DescSRSOut = "Convert data to sing-box SRS format"
)

var (
	defaultOutputDir = filepath.Join("./", "output", "srs")
)

func init() {
	lib.RegisterOutputConfigCreator(TypeSRSOut, func(action lib.Action, data json.RawMessage) (lib.OutputConverter, error) {
		return NewSRSOutFromBytes(action, data)
	})
	lib.RegisterOutputConverter(TypeSRSOut, &srs_out{
		Description: DescSRSOut,
	})
}

type srs_out struct {
	Type        string
	Action      lib.Action
	Description string
	OutputDir   string
	Want        []string
	Exclude     []string
	OnlyIPType  lib.IPType
}

func NewSRSOut(action lib.Action, opts ...lib.OutputOption) (lib.OutputConverter, error) {
	s := &srs_out{
		Type:        TypeSRSOut,
		Action:      action,
		Description: DescSRSOut,
		OutputDir:   defaultOutputDir,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}

	return s, nil
}

func WithOutputDir(dir string) lib.OutputOption {
	return func(s lib.OutputConverter) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			dir = defaultOutputDir
		}

		s.(*srs_out).OutputDir = dir
	}
}

func WithOutputWantedList(lists []string) lib.OutputOption {
	return func(s lib.OutputConverter) {
		s.(*srs_out).Want = lists
	}
}

func WithOutputExcludedList(lists []string) lib.OutputOption {
	return func(s lib.OutputConverter) {
		s.(*srs_out).Exclude = lists
	}
}

func WithOutputOnlyIPType(onlyIPType lib.IPType) lib.OutputOption {
	return func(s lib.OutputConverter) {
		s.(*srs_out).OnlyIPType = onlyIPType
	}
}

func NewSRSOutFromBytes(action lib.Action, data []byte) (lib.OutputConverter, error) {
	var tmp struct {
		OutputDir  string     `json:"outputDir"`
		Want       []string   `json:"wantedList"`
		Exclude    []string   `json:"excludedList"`
		OnlyIPType lib.IPType `json:"onlyIPType"`
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &tmp); err != nil {
			return nil, fmt.Errorf("❌ [type %s | action %s] %w", TypeSRSOut, action, err)
		}
	}

	return NewSRSOut(
		action,
		WithOutputDir(tmp.OutputDir),
		WithOutputWantedList(tmp.Want),
		WithOutputExcludedList(tmp.Exclude),
		WithOutputOnlyIPType(tmp.OnlyIPType),
	)
}

func (s *srs_out) GetType() string {
	return s.Type
}

func (s *srs_out) GetAction() lib.Action {
	return s.Action
}

func (s *srs_out) GetDescription() string {
	return s.Description
}

func (s *srs_out) Output(container lib.Container) error {
	names := s.filterAndSortList(container)

	// Compressing the rule sets takes almost all the time of generating SRS files,
	// so the rule sets are encoded concurrently in memory, while the entries are
	// still handled one by one in the order of the list.
	//
	// Everything that can be observed stays the same as generating the files
	// one after another: the entries are marshalled, the files are written and
	// the logs are printed in the order of the list, and nothing is written
	// or printed for the entries that come after a failed one.
	encoder := newSRSEncoder(len(names))
	defer encoder.stop()

	steps := make([]srsStep, 0, len(names))
	for _, name := range names {
		entry, found := container.GetEntry(name)
		if !found {
			steps = append(steps, srsStep{missing: name})
			continue
		}

		ruleset, err := s.marshalRuleSet(entry)
		if err != nil {
			steps = append(steps, srsStep{err: err})
			break
		}

		file := &srsFile{
			name:    strings.ToLower(entry.GetName()) + ".srs",
			ruleset: ruleset,
			encoded: make(chan struct{}),
		}
		encoder.encode(file)
		steps = append(steps, srsStep{file: file})
	}
	encoder.close()

	for _, step := range steps {
		switch {
		case step.file != nil:
			if err := s.writeFile(step.file); err != nil {
				return fmt.Errorf("❌ [type %s | action %s] %w", s.Type, s.Action, err)
			}

		case step.err != nil:
			return fmt.Errorf("❌ [type %s | action %s] %w", s.Type, s.Action, step.err)

		default:
			log.Printf("❌ entry %s not found\n", step.missing)
		}
	}

	return nil
}

func (s *srs_out) filterAndSortList(container lib.Container) []string {
	excludeMap := make(map[string]bool)
	for _, exclude := range s.Exclude {
		if exclude = strings.ToUpper(strings.TrimSpace(exclude)); exclude != "" {
			excludeMap[exclude] = true
		}
	}

	hasWantedList := false
	wantList := make([]string, 0, len(s.Want))
	for _, want := range s.Want {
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

func (s *srs_out) marshalRuleSet(entry lib.Entry) (*option.PlainRuleSet, error) {
	entryCidr, err := entry.MarshalText(lib.GetIgnoreIPType(s.OnlyIPType))
	if err != nil {
		return nil, err
	}

	var headlessRule option.DefaultHeadlessRule
	headlessRule.IPCIDR = entryCidr

	var plainRuleSet option.PlainRuleSet
	plainRuleSet.Rules = []option.HeadlessRule{
		{
			Type:           constant.RuleTypeDefault,
			DefaultOptions: headlessRule,
		},
	}

	if len(headlessRule.IPCIDR) > 0 {
		return &plainRuleSet, nil
	}

	return nil, fmt.Errorf("entry %s has no CIDR", entry.GetName())
}

func (s *srs_out) writeFile(file *srsFile) error {
	if err := os.MkdirAll(s.OutputDir, 0755); err != nil {
		return err
	}

	f, err := os.Create(filepath.Join(s.OutputDir, file.name))
	if err != nil {
		return err
	}
	defer f.Close()

	// Wait for the rule set to be encoded. Whatever has been encoded is written
	// to the file, even if the rule set fails to be encoded halfway.
	<-file.encoded
	if _, err := f.Write(file.data.Bytes()); err != nil {
		return err
	}
	if file.err != nil {
		return file.err
	}

	log.Printf("✅ [%s] %s --> %s", s.Type, file.name, s.OutputDir)

	return nil
}

// srsStep is what to do for a name of the list:
// writing a file, returning an error, or reporting a missing entry.
type srsStep struct {
	file    *srsFile
	err     error
	missing string
}

// srsFile is a SRS file to generate.
type srsFile struct {
	name    string
	ruleset *option.PlainRuleSet

	// encoded is closed once the rule set is encoded,
	// which makes data and err ready to be read.
	encoded chan struct{}
	data    bytes.Buffer
	err     error
}

// srsEncoder encodes the rule sets of SRS files concurrently.
type srsEncoder struct {
	files   chan *srsFile
	closed  sync.Once
	stopped atomic.Bool
	workers sync.WaitGroup
}

// newSRSEncoder creates an encoder for at most size files.
func newSRSEncoder(size int) *srsEncoder {
	e := &srsEncoder{
		files: make(chan *srsFile, size),
	}

	for range min(size, runtime.GOMAXPROCS(0)) {
		e.workers.Go(func() {
			for file := range e.files {
				if !e.stopped.Load() {
					file.err = srs.Write(&file.data, *file.ruleset, constant.RuleSetVersion1)
				}
				close(file.encoded)
			}
		})
	}

	return e
}

// encode encodes the rule set of file in the background.
func (e *srsEncoder) encode(file *srsFile) {
	e.files <- file
}

// close tells the encoder that there are no more files to encode.
func (e *srsEncoder) close() {
	e.closed.Do(func() {
		close(e.files)
	})
}

// stop gives up the files that are not being encoded yet,
// and waits for the ones being encoded to be done.
func (e *srsEncoder) stop() {
	e.stopped.Store(true)
	e.close()
	e.workers.Wait()
}
