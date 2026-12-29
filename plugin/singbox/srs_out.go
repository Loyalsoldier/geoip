package singbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"iter"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	return lib.RunOutputSteps(s.OutputSteps(container))
}

func (s *srs_out) OutputSteps(container lib.Container) iter.Seq[lib.OutputStep] {
	return lib.OutputStepsPerList(s, container, s.filterAndSortList(container),
		func(entry lib.Entry) ([]netip.Prefix, error) {
			return entry.MarshalPrefix(lib.GetIgnoreIPType(s.OnlyIPType))
		},
		s.marshalRuleSet,
		func(name string, data []byte) error {
			return s.writeFile(strings.ToLower(name)+".srs", data)
		},
	)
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

func (s *srs_out) marshalRuleSet(name string, prefixes []netip.Prefix) ([]byte, error) {
	if len(prefixes) == 0 {
		return nil, fmt.Errorf("entry %s has no CIDR", name)
	}

	var headlessRule option.DefaultHeadlessRule
	headlessRule.IPCIDR = make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		headlessRule.IPCIDR = append(headlessRule.IPCIDR, prefix.String())
	}

	var plainRuleSet option.PlainRuleSet
	plainRuleSet.Rules = []option.HeadlessRule{
		{
			Type:           constant.RuleTypeDefault,
			DefaultOptions: headlessRule,
		},
	}

	var buf bytes.Buffer
	if err := srs.Write(&buf, plainRuleSet, constant.RuleSetVersion1); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func (s *srs_out) writeFile(filename string, data []byte) error {
	if err := os.MkdirAll(s.OutputDir, 0755); err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(s.OutputDir, filename), data, 0666); err != nil {
		return err
	}

	log.Printf("✅ [%s] %s --> %s", s.Type, filename, s.OutputDir)

	return nil
}
