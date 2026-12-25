package plaintext

import (
	"fmt"
	"io"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

const (
	benchListCount       = 20   // number of lists
	benchPrefixesPerList = 5000 // number of networks of every list, half IPv4 and half IPv6
)

// benchSilenceLog discards the progress logs of the converters during a benchmark.
func benchSilenceLog(tb testing.TB) {
	tb.Helper()
	writer := log.Writer()
	log.SetOutput(io.Discard)
	tb.Cleanup(func() { log.SetOutput(writer) })
}

// benchPrefix returns the i-th network. The networks are never adjacent to each other,
// so that they cannot be merged into larger ones.
func benchPrefix(i int) netip.Prefix {
	n := uint32(i / 2)
	if i%2 == 0 {
		v := uint32(1)<<24 + n<<9
		return netip.PrefixFrom(netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}), 24)
	}
	n <<= 1
	return netip.PrefixFrom(netip.AddrFrom16([16]byte{0x24, 0x00, byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}), 48)
}

func benchContainer(tb testing.TB) lib.Container {
	tb.Helper()
	container := lib.NewContainer()
	for i := range benchListCount {
		entry := lib.NewEntry(fmt.Sprintf("L%02d", i))
		for j := range benchPrefixesPerList {
			if err := entry.AddPrefix(benchPrefix(i*benchPrefixesPerList + j)); err != nil {
				tb.Fatal(err)
			}
		}
		if err := container.Add(entry); err != nil {
			tb.Fatal(err)
		}
	}
	return container
}

// benchInput benchmarks an input converter and checks the number of generated lists.
func benchInput(b *testing.B, in lib.InputConverter, err error) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		container, err := in.Input(lib.NewContainer())
		if err != nil {
			b.Fatal(err)
		}
		if container.Len() != benchListCount {
			b.Fatalf("got %d entries, want %d", container.Len(), benchListCount)
		}
	}
}

// benchOutput benchmarks an output converter.
func benchOutput(b *testing.B, container lib.Container, out lib.OutputConverter, err error) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := out.Output(container); err != nil {
			b.Fatal(err)
		}
	}
}

var benchOutTypes = []struct {
	name   string
	newOut func(lib.Action, ...lib.OutputOption) (lib.OutputConverter, error)
	newIn  func(lib.Action, ...lib.InputOption) (lib.InputConverter, error)
	out    []lib.OutputOption
	in     []lib.InputOption
}{
	{name: "Text", newOut: NewTextOut, newIn: NewTextIn},
	{
		name: "Text_with_prefix_and_suffix", newOut: NewTextOut, newIn: NewTextIn,
		out: []lib.OutputOption{WithAddPrefixInLine("HOST,"), WithAddSuffixInLine(",reject")},
		in:  []lib.InputOption{WithRemovePrefixesInLine([]string{"Host,"}), WithRemoveSuffixesInLine([]string{",Reject"})},
	},
	{name: "ClashRuleSetClassical", newOut: NewClashRuleSetClassicalOut, newIn: NewClashRuleSetClassicalIn},
	{name: "ClashRuleSetIPCIDR", newOut: NewClashRuleSetIPCIDROut, newIn: NewClashRuleSetIPCIDRIn},
	{
		name: "SurgeRuleSet", newOut: NewSurgeRuleSetOut, newIn: NewSurgeRuleSetIn,
		out: []lib.OutputOption{WithAddSuffixInLine(",no-resolve")},
	},
}

func BenchmarkTextOut_Output(b *testing.B) {
	benchSilenceLog(b)
	container := benchContainer(b)
	for _, tt := range benchOutTypes {
		b.Run(tt.name, func(b *testing.B) {
			out, err := tt.newOut(lib.ActionOutput, append(tt.out, WithOutputDir(b.TempDir()))...)
			benchOutput(b, container, out, err)
		})
	}
}

func BenchmarkTextIn_Input(b *testing.B) {
	benchSilenceLog(b)
	container := benchContainer(b)
	for _, tt := range benchOutTypes {
		b.Run(tt.name, func(b *testing.B) {
			dir := b.TempDir()
			out, err := tt.newOut(lib.ActionOutput, append(tt.out, WithOutputDir(dir))...)
			if err != nil {
				b.Fatal(err)
			}
			if err := out.Output(container); err != nil {
				b.Fatal(err)
			}
			in, err := tt.newIn(lib.ActionAdd, append(tt.in, WithInputDir(dir))...)
			benchInput(b, in, err)
		})
	}

	b.Run("JSON", func(b *testing.B) {
		dir := b.TempDir()
		for i := range benchListCount {
			var sb strings.Builder
			sb.WriteString(`{"prefixes":[`)
			for j := range benchPrefixesPerList {
				if j > 0 {
					sb.WriteString(",")
				}
				fmt.Fprintf(&sb, `{"cidr":"%s"}`, benchPrefix(i*benchPrefixesPerList+j))
			}
			sb.WriteString("]}")
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("l%02d.json", i)), []byte(sb.String()), 0644); err != nil {
				b.Fatal(err)
			}
		}
		in, err := NewJSONIn(lib.ActionAdd, WithInputDir(dir), WithJSONPath([]string{"prefixes.#.cidr"}))
		benchInput(b, in, err)
	})
}
