package mihomo

import (
	"fmt"
	"io"
	"log"
	"net/netip"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

func BenchmarkMRSOutput(b *testing.B) {
	oldLogWriter := log.Writer()
	log.SetOutput(io.Discard)
	b.Cleanup(func() { log.SetOutput(oldLogWriter) })

	for _, tt := range []struct {
		name       string
		lists      int
		ranges     int
		largeFirst int
	}{
		{"single-small", 1, 8, 0},
		{"single-large", 1, 32768, 0},
		{"many-small", 256, 8, 0},
		{"many-mixed", 256, 8, 32768},
	} {
		b.Run(tt.name, func(b *testing.B) {
			c := lib.NewContainer()
			var totalRanges int
			for i := range tt.lists {
				e := lib.NewEntry(fmt.Sprintf("LIST-%04d", i))
				n := tt.ranges
				if i == 0 && tt.largeFirst > 0 {
					n = tt.largeFirst
				}
				for j := range n {
					offset := uint16(j / 2 * 2)
					var prefix netip.Prefix
					if j%2 == 0 {
						addr := netip.AddrFrom4([4]byte{10, byte(offset >> 8), byte(offset), 0})
						prefix = netip.PrefixFrom(addr, 24)
					} else {
						addr := netip.AddrFrom16([16]byte{0x20, 1, 0x0d, 0xb8, byte(offset >> 8), byte(offset)})
						prefix = netip.PrefixFrom(addr, 48)
					}
					if err := e.AddPrefix(prefix); err != nil {
						b.Fatal(err)
					}
				}
				if err := c.Add(e); err != nil {
					b.Fatal(err)
				}
				ranges, err := e.MarshalIPRange()
				if err != nil || len(ranges) != n {
					b.Fatalf("MarshalIPRange: got %d ranges, want %d; err=%v", len(ranges), n, err)
				}
				totalRanges += n
			}

			m := &mrs_out{Type: TypeMRSOut, Action: lib.ActionOutput, OutputDir: b.TempDir()}
			b.ReportAllocs()
			b.SetBytes(int64(totalRanges) * 32) // Two 16-byte addresses per uncompressed range.
			for b.Loop() {
				if err := m.Output(c); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
