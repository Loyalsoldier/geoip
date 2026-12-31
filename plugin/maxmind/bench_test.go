package maxmind

import (
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

var benchmarkMMDBFormats = []struct {
	name      string
	newOutput func(lib.Action, ...lib.OutputOption) (lib.OutputConverter, error)
	newInput  func(lib.Action, ...lib.InputOption) (lib.InputConverter, error)
}{
	{TypeGeoLite2CountryMMDBOut, NewGeoLite2CountryMMDBOut, NewGeoLite2CountryMMDBIn},
	{TypeDBIPCountryMMDBOut, NewDBIPCountryMMDBOut, NewDBIPCountryMMDBIn},
	{TypeIPInfoCountryMMDBOut, NewIPInfoCountryMMDBOut, NewIPInfoCountryMMDBIn},
}

// Write all the lists to an MMDB file.
func BenchmarkMMDBOut(b *testing.B) {
	for _, format := range benchmarkMMDBFormats {
		b.Run(format.name, func(b *testing.B) {
			dir := b.TempDir()
			benchdata.Output(b, func() (lib.OutputConverter, error) {
				return format.newOutput(lib.ActionOutput, WithOutputDir(dir))
			})
		})

		// Take the extra info of the lists from an MMDB file of the same format,
		// and write the three largest lists at last, the way the lists to overwrite are written.
		b.Run(format.name+"/source", func(b *testing.B) {
			dir := b.TempDir()
			benchdata.Generate(b, func() (lib.OutputConverter, error) {
				return format.newOutput(lib.ActionOutput, WithOutputDir(dir), WithOutputName("source.mmdb"))
			})
			benchdata.Output(b, func() (lib.OutputConverter, error) {
				return format.newOutput(
					lib.ActionOutput,
					WithOutputDir(dir),
					WithSourceMMDBURI(filepath.Join(dir, "source.mmdb")),
					WithOverwriteList([]string{benchdata.Name(2), benchdata.Name(1), benchdata.Name(0)}),
				)
			})
		})
	}
}

// Read all the lists from the MMDB file written by the output converter of the same format.
func BenchmarkMMDBIn(b *testing.B) {
	for _, format := range benchmarkMMDBFormats {
		b.Run(format.name, func(b *testing.B) {
			dir := b.TempDir()
			benchdata.Generate(b, func() (lib.OutputConverter, error) {
				return format.newOutput(lib.ActionOutput, WithOutputDir(dir), WithOutputName("source.mmdb"))
			})
			benchdata.Input(b, func() (lib.InputConverter, error) {
				return format.newInput(lib.ActionAdd, WithURI(filepath.Join(dir, "source.mmdb")))
			})
		})
	}
}

// Read all the lists from GeoLite2 country CSV files.
func BenchmarkGeoLite2CountryCSVIn(b *testing.B) {
	countryFile, ipv4File, ipv6File := benchdata.CountryCSV(b, b.TempDir())

	b.Run("all", func(b *testing.B) {
		benchdata.Input(b, func() (lib.InputConverter, error) {
			return NewGeoLite2CountryCSVIn(lib.ActionAdd, WithCountryCodeFile(countryFile), WithIPv4File(ipv4File), WithIPv6File(ipv6File))
		})
	})

	b.Run("wantedList", func(b *testing.B) {
		benchdata.Input(b, func() (lib.InputConverter, error) {
			return NewGeoLite2CountryCSVIn(
				lib.ActionAdd,
				WithCountryCodeFile(countryFile), WithIPv4File(ipv4File), WithIPv6File(ipv6File),
				WithInputWantedList([]string{benchdata.Name(1), benchdata.Name(10)}),
			)
		})
	})
}

// Read the lists from GeoLite2 ASN CSV files, in which every list is an autonomous system.
func BenchmarkGeoLite2ASNCSVIn(b *testing.B) {
	ipv4File, ipv6File := benchdata.ASNCSV(b, b.TempDir())

	b.Run("all", func(b *testing.B) {
		benchdata.Input(b, func() (lib.InputConverter, error) {
			return NewGeoLite2ASNCSVIn(lib.ActionAdd, WithIPv4File(ipv4File), WithIPv6File(ipv6File))
		})
	})

	// Put some of the autonomous systems together into lists, the way the lists of companies are made.
	b.Run("wantedList", func(b *testing.B) {
		wanted := map[string][]uint{
			"first":  {benchdata.ASN(3), benchdata.ASN(20), benchdata.ASN(21), benchdata.ASN(22)},
			"second": {benchdata.ASN(5), benchdata.ASN(30), benchdata.ASN(31)},
			"third":  {benchdata.ASN(40), benchdata.ASN(41), benchdata.ASN(42), benchdata.ASN(43), benchdata.ASN(44)},
		}
		benchdata.Input(b, func() (lib.InputConverter, error) {
			return NewGeoLite2ASNCSVIn(lib.ActionAdd, WithIPv4File(ipv4File), WithIPv6File(ipv6File), WithGeoLite2ASNCSVWantedList(wanted))
		})
	})
}
