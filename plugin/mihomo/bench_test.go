package mihomo

import (
	"bytes"
	"io"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

func BenchmarkMRS(b *testing.B) {
	for _, size := range []struct {
		name string
		n    int
	}{{"Small", 100}, {"Large", 20000}} {
		ranges, err := benchdata.Entry(b, 0, 1, size.n).MarshalIPRange()
		if err != nil {
			b.Fatal(err)
		}
		var buf bytes.Buffer
		if err := (&mrs_out{}).convertToMrs(ranges, &buf); err != nil {
			b.Fatal(err)
		}

		b.Run("Write/"+size.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := (&mrs_out{}).convertToMrs(ranges, io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("Read/"+size.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := (&mrs_in{}).parseMRS(buf.Bytes(), lib.NewEntry("bench")); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
