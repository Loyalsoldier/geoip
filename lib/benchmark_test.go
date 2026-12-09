package lib

import (
	"fmt"
	"math/rand"
	"net/netip"
	"testing"
)

// The benchmarks in this file cover the hot paths of the core library:
// parsing and adding prefixes, building IP sets, marshalling entries,
// merging entries in a container and looking up IPs.
//
// Run them with:
//
//	go test -run '^$' -bench . -benchmem ./lib/

const (
	benchIPv4Count = 20000
	benchIPv6Count = 20000
)

// benchPrefixes returns deterministic pseudo-random IPv4 and IPv6 prefixes.
func benchPrefixes(seed int64, ipv4Count, ipv6Count int) (ipv4, ipv6 []netip.Prefix) {
	r := rand.New(rand.NewSource(seed))

	ipv4 = make([]netip.Prefix, 0, ipv4Count)
	for range ipv4Count {
		addr := netip.AddrFrom4([4]byte{byte(1 + r.Intn(222)), byte(r.Intn(256)), byte(r.Intn(256)), 0})
		ipv4 = append(ipv4, netip.PrefixFrom(addr, 20+r.Intn(5)).Masked())
	}

	ipv6 = make([]netip.Prefix, 0, ipv6Count)
	for range ipv6Count {
		var a16 [16]byte
		a16[0], a16[1] = 0x20, byte(r.Intn(16))
		for i := 2; i < 6; i++ {
			a16[i] = byte(r.Intn(256))
		}
		ipv6 = append(ipv6, netip.PrefixFrom(netip.AddrFrom16(a16), 40+r.Intn(9)).Masked())
	}

	return ipv4, ipv6
}

func benchPrefixStrings(prefixes []netip.Prefix) []string {
	list := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		list = append(list, prefix.String())
	}
	return list
}

// benchEntry returns a non-finalized entry holding the given prefixes.
func benchEntry(b *testing.B, name string, prefixes ...[]netip.Prefix) Entry {
	b.Helper()
	e := NewEntry(name)
	for _, list := range prefixes {
		for _, prefix := range list {
			if err := e.AddPrefix(prefix); err != nil {
				b.Fatal(err)
			}
		}
	}
	return e
}

// benchContainer returns a container with the given number of entries,
// each of which holds a few IPv4 and IPv6 prefixes.
func benchContainer(b *testing.B, entryCount int) Container {
	b.Helper()
	c := NewContainer()
	for i := range entryCount {
		ipv4, ipv6 := benchPrefixes(int64(i), 64, 64)
		if err := c.Add(benchEntry(b, fmt.Sprintf("AS%d", i), ipv4, ipv6)); err != nil {
			b.Fatal(err)
		}
	}
	return c
}

func BenchmarkEntryAddPrefix(b *testing.B) {
	ipv4, ipv6 := benchPrefixes(1, benchIPv4Count, benchIPv6Count)
	ipv4Str, ipv6Str := benchPrefixStrings(ipv4), benchPrefixStrings(ipv6)

	ipv4Commented := make([]string, 0, len(ipv4Str))
	for _, cidr := range ipv4Str {
		ipv4Commented = append(ipv4Commented, "  "+cidr+"  # comment")
	}

	ipv4Addr := make([]string, 0, len(ipv4))
	for _, prefix := range ipv4 {
		ipv4Addr = append(ipv4Addr, prefix.Addr().String())
	}

	b.Run("StringIPv4CIDR", func(b *testing.B) {
		b.ReportAllocs()
		e := NewEntry("bench")
		for i := 0; b.Loop(); i++ {
			if err := e.AddPrefix(ipv4Str[i%len(ipv4Str)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("StringIPv6CIDR", func(b *testing.B) {
		b.ReportAllocs()
		e := NewEntry("bench")
		for i := 0; b.Loop(); i++ {
			if err := e.AddPrefix(ipv6Str[i%len(ipv6Str)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("StringIPv4Addr", func(b *testing.B) {
		b.ReportAllocs()
		e := NewEntry("bench")
		for i := 0; b.Loop(); i++ {
			if err := e.AddPrefix(ipv4Addr[i%len(ipv4Addr)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("StringWithComment", func(b *testing.B) {
		b.ReportAllocs()
		e := NewEntry("bench")
		for i := 0; b.Loop(); i++ {
			if err := e.AddPrefix(ipv4Commented[i%len(ipv4Commented)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("NetipPrefixIPv4", func(b *testing.B) {
		b.ReportAllocs()
		e := NewEntry("bench")
		for i := 0; b.Loop(); i++ {
			if err := e.AddPrefix(ipv4[i%len(ipv4)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("NetipPrefixIPv6", func(b *testing.B) {
		b.ReportAllocs()
		e := NewEntry("bench")
		for i := 0; b.Loop(); i++ {
			if err := e.AddPrefix(ipv6[i%len(ipv6)]); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkEntryBuild measures parsing prefixes into a new entry
// and building its IP sets.
func BenchmarkEntryBuild(b *testing.B) {
	ipv4, ipv6 := benchPrefixes(2, benchIPv4Count, benchIPv6Count)
	cidrs := append(benchPrefixStrings(ipv4), benchPrefixStrings(ipv6)...)

	b.ReportAllocs()
	for b.Loop() {
		e := NewEntry("bench")
		for _, cidr := range cidrs {
			if err := e.AddPrefix(cidr); err != nil {
				b.Fatal(err)
			}
		}
		if _, err := e.GetIPv4Set(); err != nil {
			b.Fatal(err)
		}
		if _, err := e.GetIPv6Set(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkEntryMarshal measures marshalling an entry repeatedly,
// which is what happens when a container is written to several output formats.
func BenchmarkEntryMarshal(b *testing.B) {
	ipv4, ipv6 := benchPrefixes(3, benchIPv4Count, benchIPv6Count)

	b.Run("Prefix", func(b *testing.B) {
		e := benchEntry(b, "bench", ipv4, ipv6)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := e.MarshalPrefix(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("PrefixOnlyIPv4", func(b *testing.B) {
		e := benchEntry(b, "bench", ipv4, ipv6)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := e.MarshalPrefix(IgnoreIPv6); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("IPRange", func(b *testing.B) {
		e := benchEntry(b, "bench", ipv4, ipv6)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := e.MarshalIPRange(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Text", func(b *testing.B) {
		e := benchEntry(b, "bench", ipv4, ipv6)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := e.MarshalText(); err != nil {
				b.Fatal(err)
			}
		}
	})

	// A new entry for each iteration, so that nothing can be reused.
	b.Run("TextCold", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			b.StopTimer()
			e := benchEntry(b, "bench", ipv4, ipv6)
			if _, err := e.GetIPv4Set(); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()

			if _, err := e.MarshalText(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkEntryInterleavedAddRemove measures adding and removing prefixes alternately.
func BenchmarkEntryInterleavedAddRemove(b *testing.B) {
	ipv4, _ := benchPrefixes(4, 2000, 0)

	b.ReportAllocs()
	for b.Loop() {
		e := NewEntry("bench")
		for i, prefix := range ipv4 {
			if err := e.AddPrefix(prefix); err != nil {
				b.Fatal(err)
			}
			if i%2 == 1 {
				if err := e.RemovePrefix(ipv4[i-1]); err != nil {
					b.Fatal(err)
				}
			}
		}
		if _, err := e.GetIPv4Set(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkContainerAdd measures merging an entry into an existing entry of a container.
func BenchmarkContainerAdd(b *testing.B) {
	ipv4, ipv6 := benchPrefixes(5, benchIPv4Count, benchIPv6Count)
	ipv4Other, ipv6Other := benchPrefixes(6, benchIPv4Count, benchIPv6Count)

	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		c := NewContainer()
		e1 := benchEntry(b, "bench", ipv4, ipv6)
		e2 := benchEntry(b, "bench", ipv4Other, ipv6Other)
		b.StartTimer()

		if err := c.Add(e1); err != nil {
			b.Fatal(err)
		}
		if err := c.Add(e2); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkContainerRemove measures removing the prefixes of an entry from an existing entry of a container.
func BenchmarkContainerRemove(b *testing.B) {
	ipv4, ipv6 := benchPrefixes(7, benchIPv4Count, benchIPv6Count)
	ipv4Other, ipv6Other := benchPrefixes(8, benchIPv4Count, benchIPv6Count)

	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		c := NewContainer()
		if err := c.Add(benchEntry(b, "bench", ipv4, ipv6)); err != nil {
			b.Fatal(err)
		}
		e2 := benchEntry(b, "bench", ipv4Other, ipv6Other)
		b.StartTimer()

		if err := c.Remove(e2, CaseRemovePrefix); err != nil {
			b.Fatal(err)
		}
		e, _ := c.GetEntry("bench")
		if _, err := e.GetIPv4Set(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkContainerLookup(b *testing.B) {
	const entryCount = 2000

	c := benchContainer(b, entryCount)
	ipv4, ipv6 := benchPrefixes(9, 1024, 1024)

	// Build all the IP sets in advance.
	if _, _, err := c.Lookup("1.1.1.1"); err != nil {
		b.Fatal(err)
	}
	if _, _, err := c.Lookup("2001::1"); err != nil {
		b.Fatal(err)
	}

	ipv4Addr := make([]string, 0, len(ipv4))
	for _, prefix := range ipv4 {
		ipv4Addr = append(ipv4Addr, prefix.Addr().String())
	}
	ipv6Addr := make([]string, 0, len(ipv6))
	for _, prefix := range ipv6 {
		ipv6Addr = append(ipv6Addr, prefix.Addr().String())
	}
	ipv4CIDR := benchPrefixStrings(ipv4)

	b.Run("IPv4", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			if _, _, err := c.Lookup(ipv4Addr[i%len(ipv4Addr)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("IPv6", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			if _, _, err := c.Lookup(ipv6Addr[i%len(ipv6Addr)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("IPv4CIDR", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			if _, _, err := c.Lookup(ipv4CIDR[i%len(ipv4CIDR)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("IPv4WithSearchList", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			if _, _, err := c.Lookup(ipv4Addr[i%len(ipv4Addr)], "as1", "as20", "as300", "not-exist"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
