package plaintext

import (
	"encoding/json"
	"fmt"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
)

var (
	defaultOutputExt = ".txt"

	defaultOutputDirForTextOut                  = filepath.Join("./", "output", "text")
	defaultOutputDirForClashRuleSetClassicalOut = filepath.Join("./", "output", "clash", "classical")
	defaultOutputDirForClashRuleSetIPCIDROut    = filepath.Join("./", "output", "clash", "ipcidr")
	defaultOutputDirForSurgeRuleSetOut          = filepath.Join("./", "output", "surge")
)

type text_out struct {
	Type        string
	Action      lib.Action
	Description string
	OutputDir   string
	OutputExt   string
	Want        []string
	Exclude     []string
	OnlyIPType  lib.IPType

	AddPrefixInLine string
	AddSuffixInLine string
}

func newTextOut(iType string, iDesc string, action lib.Action, opts ...lib.OutputOption) (lib.OutputConverter, error) {
	t := &text_out{
		Type:        iType,
		Action:      action,
		Description: iDesc,
		OutputDir:   getDefaultOutputDir(iType),
		OutputExt:   defaultOutputExt,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(t)
		}
	}

	return t, nil
}

func newTextOutFromBytes(iType string, iDesc string, action lib.Action, data []byte) (lib.OutputConverter, error) {
	var tmp struct {
		OutputDir  string     `json:"outputDir"`
		OutputExt  string     `json:"outputExtension"`
		Want       []string   `json:"wantedList"`
		Exclude    []string   `json:"excludedList"`
		OnlyIPType lib.IPType `json:"onlyIPType"`

		AddPrefixInLine string `json:"addPrefixInLine"`
		AddSuffixInLine string `json:"addSuffixInLine"`
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &tmp); err != nil {
			return nil, fmt.Errorf("❌ [type %s | action %s] %w", iType, action, err)
		}
	}

	return newTextOut(
		iType,
		iDesc,
		action,
		WithOutputDir(tmp.OutputDir),
		WithOutputExtension(tmp.OutputExt),
		WithOutputWantedList(tmp.Want),
		WithOutputExcludedList(tmp.Exclude),
		WithOutputOnlyIPType(tmp.OnlyIPType),
		WithAddPrefixInLine(tmp.AddPrefixInLine),
		WithAddSuffixInLine(tmp.AddSuffixInLine),
	)
}

func getDefaultOutputDir(iType string) string {
	switch iType {
	case TypeClashRuleSetClassicalOut:
		return defaultOutputDirForClashRuleSetClassicalOut
	case TypeClashRuleSetIPCIDROut:
		return defaultOutputDirForClashRuleSetIPCIDROut
	case TypeSurgeRuleSetOut:
		return defaultOutputDirForSurgeRuleSetOut
	default:
		return defaultOutputDirForTextOut
	}
}

// WithOutputDir sets the output directory. An empty dir means the default
// output directory of the corresponding output format.
func WithOutputDir(dir string) lib.OutputOption {
	dir = strings.TrimSpace(dir)
	return func(t lib.OutputConverter) {
		outputDir := dir
		if outputDir == "" {
			outputDir = getDefaultOutputDir(t.(*text_out).Type)
		}

		t.(*text_out).OutputDir = outputDir
	}
}

func WithOutputExtension(ext string) lib.OutputOption {
	return func(t lib.OutputConverter) {
		ext = strings.TrimSpace(ext)
		if ext == "" {
			ext = defaultOutputExt
		}

		t.(*text_out).OutputExt = ext
	}
}

func WithOutputWantedList(lists []string) lib.OutputOption {
	return func(t lib.OutputConverter) {
		t.(*text_out).Want = lists
	}
}

func WithOutputExcludedList(lists []string) lib.OutputOption {
	return func(t lib.OutputConverter) {
		t.(*text_out).Exclude = lists
	}
}

func WithOutputOnlyIPType(onlyIPType lib.IPType) lib.OutputOption {
	return func(t lib.OutputConverter) {
		t.(*text_out).OnlyIPType = onlyIPType
	}
}

func WithAddPrefixInLine(prefix string) lib.OutputOption {
	return func(t lib.OutputConverter) {
		t.(*text_out).AddPrefixInLine = prefix
	}
}

func WithAddSuffixInLine(suffix string) lib.OutputOption {
	return func(t lib.OutputConverter) {
		t.(*text_out).AddSuffixInLine = suffix
	}
}

func (t *text_out) marshalPrefixes(prefixes []netip.Prefix) ([]byte, error) {
	var header, ipv4Prefix, ipv6Prefix, suffix string
	switch t.Type {
	case TypeTextOut:
		ipv4Prefix, ipv6Prefix, suffix = t.AddPrefixInLine, t.AddPrefixInLine, t.AddSuffixInLine
	case TypeClashRuleSetClassicalOut:
		header, ipv4Prefix, ipv6Prefix = "payload:\n", "  - IP-CIDR,", "  - IP-CIDR6,"
	case TypeClashRuleSetIPCIDROut:
		header, ipv4Prefix, ipv6Prefix, suffix = "payload:\n", "  - '", "  - '", "'"
	case TypeSurgeRuleSetOut:
		ipv4Prefix, ipv6Prefix, suffix = "IP-CIDR,", "IP-CIDR6,", t.AddSuffixInLine
	default:
		return nil, lib.ErrNotSupportedFormat
	}

	const typicalCIDRLen = len("255.255.255.255/32\n")
	data := make([]byte, 0, len(header)+len(prefixes)*(len(ipv6Prefix)+typicalCIDRLen+len(suffix)))

	data = append(data, header...)
	for _, prefix := range prefixes {
		if prefix.Addr().Is4() {
			data = append(data, ipv4Prefix...)
		} else {
			data = append(data, ipv6Prefix...)
		}
		data = prefix.AppendTo(data)
		data = append(data, suffix...)
		data = append(data, '\n')
	}

	return data, nil
}

func (t *text_out) writeFile(filename string, data []byte) error {
	if err := os.MkdirAll(t.OutputDir, 0755); err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(t.OutputDir, filename), data, 0644); err != nil {
		return err
	}

	log.Printf("✅ [%s] %s --> %s", t.Type, filename, t.OutputDir)

	return nil
}
