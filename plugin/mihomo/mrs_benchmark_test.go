package mihomo

import (
	"fmt"
	"io"
	"log"
	"net/netip"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

func mrsOutputContainer(t testing.TB, lists, ranges int) lib.Container {
	t.Helper()
	c := lib.NewContainer()
	for i := range lists {
		e := lib.NewEntry(fmt.Sprintf("LIST%03d", i))
		for j := range ranges {
			addr := netip.AddrFrom4([4]byte{10, byte(j >> 8), byte(j), byte(i)})
			if j%2 != 0 {
				addr = netip.AddrFrom16([16]byte{0x20, 1, 0xd, 0xb8, byte(j >> 8), byte(j), byte(i)})
			}
			if err := e.AddPrefix(addr); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := e.GetIPv4Set(); err != nil {
			t.Fatal(err)
		}
		if err := c.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func BenchmarkMRSOutput(b *testing.B) {
	prev := log.Writer()
	log.SetOutput(io.Discard)
	b.Cleanup(func() { log.SetOutput(prev) })

	for _, tc := range []struct{ lists, ranges int }{
		{1, 64},
		{1, 16384},
		{64, 64},
		{64, 1024},
	} {
		b.Run(fmt.Sprintf("lists=%d/ranges=%d", tc.lists, tc.ranges), func(b *testing.B) {
			c := mrsOutputContainer(b, tc.lists, tc.ranges)
			out := mrs_out{Type: TypeMRSOut, Action: lib.ActionOutput, OutputDir: b.TempDir()}
			b.ReportAllocs()
			for b.Loop() {
				if err := out.Output(c); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
