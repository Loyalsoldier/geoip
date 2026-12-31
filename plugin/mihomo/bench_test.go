package mihomo

import (
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

// Write all the lists to MRS files, one file per list.
func BenchmarkMRSOut(b *testing.B) {
	dir := b.TempDir()
	benchdata.Output(b, func() (lib.OutputConverter, error) {
		return NewMRSOut(lib.ActionOutput, WithOutputDir(dir))
	})
}

// Read all the lists from the MRS files written by the output converter.
func BenchmarkMRSIn(b *testing.B) {
	dir := b.TempDir()
	benchdata.Generate(b, func() (lib.OutputConverter, error) {
		return NewMRSOut(lib.ActionOutput, WithOutputDir(dir))
	})
	benchdata.Input(b, func() (lib.InputConverter, error) {
		return NewMRSIn(lib.ActionAdd, WithInputDir(dir))
	})
}
