package lib

import (
	"fmt"
	"testing"
)

func BenchmarkContainerLookup(b *testing.B) {
	for _, size := range []struct{ lists, ranges int }{{1, 1}, {1, 1024}, {16, 1024}} {
		b.Run(fmt.Sprintf("%dx%d", size.lists, size.ranges), func(b *testing.B) {
			c := NewContainer()
			for list := range size.lists {
				e := NewEntry(fmt.Sprintf("LIST%d", list))
				for i := range size.ranges {
					subnet := i*size.lists + list
					if err := e.AddPrefix(fmt.Sprintf("10.%d.%d.0/25", subnet>>8, subnet&255)); err != nil {
						b.Fatal(err)
					}
					if err := e.AddPrefix(fmt.Sprintf("2001:db8:0:%x::/65", subnet)); err != nil {
						b.Fatal(err)
					}
				}
				if err := c.Add(e); err != nil {
					b.Fatal(err)
				}
				// Time steady-state lookups, not the first IPSet build.
				if _, err := e.GetIPv4Set(); err != nil {
					b.Fatal(err)
				}
			}

			last := size.lists*size.ranges - 1
			v4 := fmt.Sprintf("10.%d.%d.1", last>>8, last&255)
			v6 := fmt.Sprintf("2001:db8:0:%x::1", last)
			for _, q := range []struct {
				name, query string
				want        int
			}{
				{"IPv4-address", v4, 1},
				{"IPv4-host-CIDR", v4 + "/32", 1},
				{"IPv4-first-subnet-hit", "10.0.0.1/26", 1},
				{"IPv4-last-subnet-hit", v4 + "/26", 1},
				{"IPv4-partial-overlap", v4 + "/24", 0},
				{"IPv4-subnet-miss", "192.0.2.0/24", 0},
				{"IPv6-address", v6, 1},
				{"IPv6-host-CIDR", v6 + "/128", 1},
				{"IPv6-first-subnet-hit", "2001:db8::1/80", 1},
				{"IPv6-last-subnet-hit", v6 + "/80", 1},
				{"IPv6-subnet-miss", "2001:db9::/64", 0},
			} {
				b.Run(q.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						got, found, err := c.Lookup(q.query)
						if err != nil || len(got) != q.want || found != (q.want != 0) {
							b.Fatalf("Lookup(%q) = %v, %v, %v", q.query, got, found, err)
						}
					}
				})
			}
		})
	}
}
