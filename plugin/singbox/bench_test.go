package singbox

import (
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

// Write all the lists to SRS files, one file per list.
func BenchmarkSRSOut(b *testing.B) {
	dir := b.TempDir()
	benchdata.Output(b, func() (lib.OutputConverter, error) {
		return NewSRSOut(lib.ActionOutput, WithOutputDir(dir))
	})
}

// Read all the lists from the SRS files written by the output converter.
func BenchmarkSRSIn(b *testing.B) {
	dir := b.TempDir()
	benchdata.Generate(b, func() (lib.OutputConverter, error) {
		return NewSRSOut(lib.ActionOutput, WithOutputDir(dir))
	})
	benchdata.Input(b, func() (lib.InputConverter, error) {
		return NewSRSIn(lib.ActionAdd, WithInputDir(dir))
	})
}
