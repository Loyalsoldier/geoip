package lib

import (
	"fmt"
	"net/netip"
	"testing"
)

func BenchmarkContainerLookup(b *testing.B) {
	for _, lists := range []int{8, 256, 4096} {
		b.Run(fmt.Sprintf("lists=%d", lists), func(b *testing.B) {
			c := NewContainer()
			names := make([]string, lists)
			for i := range names {
				names[i] = fmt.Sprintf("LIST-%04d", i)
				e := NewEntry(names[i])
				for j := range 16 {
					v4 := netip.AddrFrom4([4]byte{10, byte(i >> 4), byte(i<<4) | byte(j), 0})
					v6 := netip.AddrFrom16([16]byte{0x20, 1, 0x0d, 0xb8, byte(i >> 8), byte(i), byte(2 * j)})
					if err := e.AddPrefix(netip.PrefixFrom(v4, 25)); err != nil {
						b.Fatal(err)
					}
					if err := e.AddPrefix(netip.PrefixFrom(v6, 56)); err != nil {
						b.Fatal(err)
					}
				}
				if err := c.Add(e); err != nil {
					b.Fatal(err)
				}
			}
			// Finalize the entries before measuring repeated queries.
			if _, found, err := c.Lookup("10.0.0.1"); err != nil || !found {
				b.Fatalf("warm-up lookup: found=%v err=%v", found, err)
			}

			for _, tt := range []struct {
				name, query string
				filter      []string
				hit         bool
			}{
				{"one-ipv4", "10.0.0.1", []string{" list-0000 "}, true},
				{"three-ipv6-cidr", "2001:db8:0::/56", []string{names[0], names[1], names[2]}, true},
				{"missing-name", "10.0.0.1", []string{"MISSING"}, false},
				{"all-named", "10.0.0.1", names, true},
				{"unfiltered", "10.0.0.1", nil, true},
			} {
				b.Run(tt.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						got, found, err := c.Lookup(tt.query, tt.filter...)
						if err != nil || found != tt.hit || (tt.hit && (len(got) != 1 || got[0] != names[0])) {
							b.Fatalf("Lookup: got=%v found=%v err=%v", got, found, err)
						}
					}
				})
			}
		})
	}
}
