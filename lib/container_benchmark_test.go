package lib

import (
	"fmt"
	"net/netip"
	"testing"
)

func BenchmarkContainerLookup(b *testing.B) {
	for _, lists := range []int{1, 256} {
		b.Run(fmt.Sprintf("lists=%d", lists), func(b *testing.B) {
			// Interleave lists so each retains 1,024 disjoint ranges per family.
			c := NewContainer()
			for i := range lists {
				e := NewEntry(fmt.Sprintf("LIST%03d", i))
				for j := range 1024 {
					v4 := netip.AddrFrom4([4]byte{10 + byte(j>>8), byte(j), byte(i), 0})
					v6 := netip.AddrFrom16([16]byte{0x20, 1, 0xd, 0xb8, byte(j >> 8), byte(j), byte(i)})
					if err := e.AddPrefix(netip.PrefixFrom(v4, 24)); err != nil {
						b.Fatal(err)
					}
					if err := e.AddPrefix(netip.PrefixFrom(v6, 56)); err != nil {
						b.Fatal(err)
					}
				}
				// Measure queries against a loaded database, not lazy set construction.
				if _, err := e.GetIPv4Set(); err != nil {
					b.Fatal(err)
				}
				if err := c.Add(e); err != nil {
					b.Fatal(err)
				}
			}

			for _, tc := range []struct {
				name   string
				query  string
				search []string
				hit    bool
			}{
				{"IPv4", "13.255.0.42", nil, true},
				{"IPv6", "2001:db8:3ff::1", nil, true},
				{"IPv4/one", "13.255.0.42", []string{"list000"}, true},
				{"IPv6/several", "2001:db8:3ff::1", []string{"LIST123", " list000 ", "LIST000", "LIST200"}, true},
				{"IPv4/unknown", "13.255.0.42", []string{"UNKNOWN"}, false},
				{"CIDRv4/first", "10.0.0.0/24", nil, true},
				{"CIDRv4/last", "13.255.0.42/26", nil, true},
				{"CIDRv4/miss", "192.0.2.0/24", nil, false},
				{"CIDRv6/last", "2001:db8:3ff::/64", nil, true},
				{"CIDRv6/miss", "2001:db8:400::/48", nil, false},
				{"MappedHost", "::ffff:13.255.0.42/128", nil, true},
			} {
				b.Run(tc.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						got, found, err := c.Lookup(tc.query, tc.search...)
						if err != nil || found != tc.hit || (found && (len(got) != 1 || got[0] != "LIST000")) {
							b.Fatalf("Lookup = %v, %v, %v", got, found, err)
						}
					}
				})
			}
		})
	}
}
