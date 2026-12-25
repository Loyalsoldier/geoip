package plaintext

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

var benchmarkFormats = []struct {
	name      string
	newOutput func(lib.Action, ...lib.OutputOption) (lib.OutputConverter, error)
	newInput  func(lib.Action, ...lib.InputOption) (lib.InputConverter, error)
}{
	{TypeTextOut, NewTextOut, NewTextIn},
	{TypeClashRuleSetClassicalOut, NewClashRuleSetClassicalOut, NewClashRuleSetClassicalIn},
	{TypeClashRuleSetIPCIDROut, NewClashRuleSetIPCIDROut, NewClashRuleSetIPCIDRIn},
	{TypeSurgeRuleSetOut, NewSurgeRuleSetOut, NewSurgeRuleSetIn},
}

// Write all the lists to files, one file per list.
func BenchmarkTextOut(b *testing.B) {
	for _, format := range benchmarkFormats {
		b.Run(format.name, func(b *testing.B) {
			dir := b.TempDir()
			benchdata.Output(b, func() (lib.OutputConverter, error) {
				return format.newOutput(lib.ActionOutput, WithOutputDir(dir))
			})
		})
	}

	b.Run(TypeTextOut+"/prefixAndSuffix", func(b *testing.B) {
		dir := b.TempDir()
		benchdata.Output(b, func() (lib.OutputConverter, error) {
			return NewTextOut(lib.ActionOutput, WithOutputDir(dir), WithAddPrefixInLine("allow "), WithAddSuffixInLine(";"))
		})
	})

	b.Run(TypeTextOut+"/onlyIPv4", func(b *testing.B) {
		dir := b.TempDir()
		benchdata.Output(b, func() (lib.OutputConverter, error) {
			return NewTextOut(lib.ActionOutput, WithOutputDir(dir), WithOutputOnlyIPType(lib.IPv4))
		})
	})
}

// Read all the lists from the files written by the output converter of the same format.
func BenchmarkTextIn(b *testing.B) {
	for _, format := range benchmarkFormats {
		b.Run(format.name, func(b *testing.B) {
			dir := b.TempDir()
			benchdata.Generate(b, func() (lib.OutputConverter, error) {
				return format.newOutput(lib.ActionOutput, WithOutputDir(dir))
			})
			benchdata.Input(b, func() (lib.InputConverter, error) {
				return format.newInput(lib.ActionAdd, WithInputDir(dir))
			})
		})
	}
}

// Read the largest list from a JSON file.
func BenchmarkJSONIn(b *testing.B) {
	path := filepath.Join(b.TempDir(), "list.json")
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	w := bufio.NewWriter(f)
	fmt.Fprint(w, `{"syncToken":"1","prefixes":[`)
	for i, prefix := range benchdata.Lists()[0].Prefixes {
		if i > 0 {
			fmt.Fprint(w, ",")
		}
		if prefix.Addr().Is4() {
			fmt.Fprintf(w, `{"ipv4Prefix":"%s","service":"A","scope":"global"}`, prefix)
		} else {
			fmt.Fprintf(w, `{"ipv6Prefix":"%s","service":"B","scope":"global"}`, prefix)
		}
	}
	fmt.Fprint(w, "]}")
	if err := w.Flush(); err != nil {
		b.Fatal(err)
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}

	benchdata.Input(b, func() (lib.InputConverter, error) {
		return NewJSONIn(
			lib.ActionAdd,
			WithNameAndURI("list", path),
			WithJSONPath([]string{"prefixes.#.ipv4Prefix", "prefixes.#.ipv6Prefix"}),
		)
	})
}
