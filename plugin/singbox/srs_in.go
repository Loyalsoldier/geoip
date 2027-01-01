package singbox

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/sagernet/sing-box/common/srs"
)

const (
	TypeSRSIn = "singboxSRS"
	DescSRSIn = "Convert sing-box SRS data to other formats"
)

var entryNameRegexp = regexp.MustCompile(`^[a-zA-Z0-9_.\-]+$`)

func init() {
	lib.RegisterInputConfigCreator(TypeSRSIn, func(action lib.Action, data json.RawMessage) (lib.InputConverter, error) {
		return NewSRSInFromBytes(action, data)
	})
	lib.RegisterInputConverter(TypeSRSIn, &srs_in{
		Description: DescSRSIn,
	})
}

type srs_in struct {
	Type        string
	Action      lib.Action
	Description string
	Name        string
	URI         string
	InputDir    string
	Want        map[string]bool
	OnlyIPType  lib.IPType
}

func NewSRSIn(action lib.Action, opts ...lib.InputOption) (lib.InputConverter, error) {
	s := &srs_in{
		Type:        TypeSRSIn,
		Action:      action,
		Description: DescSRSIn,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}

	if s.Name == "" && s.URI == "" && s.InputDir == "" {
		return nil, fmt.Errorf("❌ [type %s | action %s] missing name or uri or inputDir", s.Type, s.Action)
	}
	if s.InputDir != "" && (s.Name != "" || s.URI != "") {
		return nil, fmt.Errorf("❌ [type %s | action %s] inputDir is not allowed to be used with name or uri", s.Type, s.Action)
	}

	if (s.Name != "" && s.URI == "") || (s.Name == "" && s.URI != "") {
		return nil, fmt.Errorf("❌ [type %s | action %s] name and uri must be specified together", s.Type, s.Action)
	}

	return s, nil
}

func WithNameAndURI(name, uri string) lib.InputOption {
	return func(s lib.InputConverter) {
		s.(*srs_in).Name = strings.TrimSpace(name)
		s.(*srs_in).URI = strings.TrimSpace(uri)
	}
}

func WithInputDir(dir string) lib.InputOption {
	return func(s lib.InputConverter) {
		s.(*srs_in).InputDir = strings.TrimSpace(dir)
	}
}

func WithInputWantedList(lists []string) lib.InputOption {
	return func(s lib.InputConverter) {
		wantList := make(map[string]bool)
		for _, want := range lists {
			if want = strings.ToUpper(strings.TrimSpace(want)); want != "" {
				wantList[want] = true
			}
		}

		s.(*srs_in).Want = wantList
	}
}

func WithInputOnlyIPType(onlyIPType lib.IPType) lib.InputOption {
	return func(s lib.InputConverter) {
		s.(*srs_in).OnlyIPType = onlyIPType
	}
}

func NewSRSInFromBytes(action lib.Action, data []byte) (lib.InputConverter, error) {
	var tmp struct {
		Name       string     `json:"name"`
		URI        string     `json:"uri"`
		InputDir   string     `json:"inputDir"`
		Want       []string   `json:"wantedList"`
		OnlyIPType lib.IPType `json:"onlyIPType"`
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &tmp); err != nil {
			return nil, fmt.Errorf("❌ [type %s | action %s] %w", TypeSRSIn, action, err)
		}
	}

	return NewSRSIn(
		action,
		WithNameAndURI(tmp.Name, tmp.URI),
		WithInputDir(tmp.InputDir),
		WithInputWantedList(tmp.Want),
		WithInputOnlyIPType(tmp.OnlyIPType),
	)
}

func (s *srs_in) GetType() string {
	return s.Type
}

func (s *srs_in) GetAction() lib.Action {
	return s.Action
}

func (s *srs_in) GetDescription() string {
	return s.Description
}

func (s *srs_in) Input(container lib.Container) (lib.Container, error) {
	entries := make(map[string]lib.Entry)
	var err error

	switch {
	case s.InputDir != "":
		err = s.walkDir(s.InputDir, entries)
	case s.Name != "" && s.URI != "":
		switch {
		case strings.HasPrefix(strings.ToLower(s.URI), "http://"), strings.HasPrefix(strings.ToLower(s.URI), "https://"):
			err = s.walkRemoteFile(s.URI, s.Name, entries)
		default:
			err = s.walkLocalFile(s.URI, s.Name, entries)
		}
	default:
		return nil, fmt.Errorf("❌ [type %s | action %s] config missing argument inputDir or name or uri", s.Type, s.Action)
	}

	if err != nil {
		return nil, fmt.Errorf("❌ [type %s | action %s] %w", s.Type, s.Action, err)
	}

	if len(entries) == 0 {
		return nil, fmt.Errorf("❌ [type %s | action %s] no entry is generated", s.Type, s.Action)
	}

	ignoreIPType := lib.GetIgnoreIPType(s.OnlyIPType)

	for _, entry := range entries {
		switch s.Action {
		case lib.ActionAdd:
			if err := container.Add(entry, ignoreIPType); err != nil {
				return nil, fmt.Errorf("❌ [type %s | action %s] %w", s.Type, s.Action, err)
			}
		case lib.ActionRemove:
			if err := container.Remove(entry, lib.CaseRemovePrefix, ignoreIPType); err != nil {
				return nil, fmt.Errorf("❌ [type %s | action %s] %w", s.Type, s.Action, err)
			}
		default:
			return nil, fmt.Errorf("❌ [type %s | action %s] %w", s.Type, s.Action, lib.ErrUnknownAction)
		}
	}

	return container, nil
}

func (s *srs_in) walkDir(dir string, entries map[string]lib.Entry) error {
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		if err := s.walkLocalFile(path, "", entries); err != nil {
			return err
		}

		return nil
	})

	return err
}

func (s *srs_in) walkLocalFile(path, name string, entries map[string]lib.Entry) error {
	entryName := ""
	name = strings.TrimSpace(name)
	if name != "" {
		entryName = name
	} else {
		entryName = filepath.Base(path)

		// check filename
		if !entryNameRegexp.MatchString(entryName) {
			return fmt.Errorf("filename %s cannot be entry name, please remove special characters in it", entryName)
		}

		// remove file extension but not hidden files of which filename starts with "."
		dotIndex := strings.LastIndex(entryName, ".")
		if dotIndex > 0 {
			entryName = entryName[:dotIndex]
		}
	}

	entryName = strings.ToUpper(entryName)
	if _, found := entries[entryName]; found {
		return fmt.Errorf("found duplicated list %s", entryName)
	}

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	if err := s.generateEntries(entryName, file, entries); err != nil {
		return err
	}

	return nil
}

func (s *srs_in) walkRemoteFile(url, name string, entries map[string]lib.Entry) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("failed to get remote file %s, http status code %d", url, resp.StatusCode)
	}

	if err := s.generateEntries(name, resp.Body, entries); err != nil {
		return err
	}

	return nil
}

func (s *srs_in) generateEntries(name string, reader io.Reader, entries map[string]lib.Entry) error {
	name = strings.ToUpper(name)

	if len(s.Want) > 0 && !s.Want[name] {
		return nil
	}

	entry, found := entries[name]
	if !found {
		entry = lib.NewEntry(name)
	}

	plainRuleSet, err := srs.Read(reader, false)
	if err != nil {
		return err
	}

	for _, rule := range plainRuleSet.Options.Rules {
		if rule.DefaultOptions.IPSet == nil {
			continue
		}
		for _, prefix := range rule.DefaultOptions.IPSet.Prefixes() {
			if err := entry.AddPrefix(prefix); err != nil {
				return err
			}
		}
	}

	entries[name] = entry
	return nil
}
