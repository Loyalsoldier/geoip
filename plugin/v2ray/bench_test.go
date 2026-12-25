package v2ray

import (
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

// Write all the lists to dat files.
func BenchmarkGeoIPDatOut(b *testing.B) {
	b.Run("oneFile", func(b *testing.B) {
		dir := b.TempDir()
		benchdata.Output(b, func() (lib.OutputConverter, error) {
			return NewGeoIPDatOut(lib.ActionOutput, WithOutputDir(dir))
		})
	})

	b.Run("oneFilePerList", func(b *testing.B) {
		dir := b.TempDir()
		benchdata.Output(b, func() (lib.OutputConverter, error) {
			return NewGeoIPDatOut(lib.ActionOutput, WithOutputDir(dir), WithOneFilePerList(true))
		})
	})
}

// Read all the lists from the dat file written by the output converter.
func BenchmarkGeoIPDatIn(b *testing.B) {
	dir := b.TempDir()
	benchdata.Generate(b, func() (lib.OutputConverter, error) {
		return NewGeoIPDatOut(lib.ActionOutput, WithOutputDir(dir), WithOutputName("geoip.dat"))
	})
	benchdata.Input(b, func() (lib.InputConverter, error) {
		return NewGeoIPDatIn(lib.ActionAdd, WithURI(filepath.Join(dir, "geoip.dat")))
	})
}
