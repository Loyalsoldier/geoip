package lib

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"testing"
)

const benchPrefixesPerFamily = 10000

// benchPrefixes returns n non-adjacent IPv4 /24 and n IPv6 /48 prefixes,
// so that none of them can be merged with another.
func benchPrefixes(n int) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, n*2)
	for i := range n {
		var a4 [4]byte
		binary.BigEndian.PutUint32(a4[:], 1<<24+uint32(i)<<9)
		prefixes = append(prefixes, netip.PrefixFrom(netip.AddrFrom4(a4), 24))

		var a16 [16]byte
		binary.BigEndian.PutUint64(a16[:], 0x2400<<48+uint64(i)<<17)
		prefixes = append(prefixes, netip.PrefixFrom(netip.AddrFrom16(a16), 48))
	}
	return prefixes
}

func benchEntry(b *testing.B, name string, prefixes []netip.Prefix) Entry {
	b.Helper()
	entry := NewEntry(name)
	for _, prefix := range prefixes {
		if err := entry.AddPrefix(prefix); err != nil {
			b.Fatal(err)
		}
	}
	return entry
}

func BenchmarkEntryAddPrefix(b *testing.B) {
	prefixes := benchPrefixes(benchPrefixesPerFamily)
	cidrs := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		cidrs = append(cidrs, prefix.String())
	}

	b.Run("Prefix", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			entry := NewEntry("test")
			for _, prefix := range prefixes {
				if err := entry.AddPrefix(prefix); err != nil {
					b.Fatal(err)
				}
			}
		}
	})

	b.Run("String", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			entry := NewEntry("test")
			for _, cidr := range cidrs {
				if err := entry.AddPrefix(cidr); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
}

func BenchmarkEntryMarshal(b *testing.B) {
	entry := benchEntry(b, "test", benchPrefixes(benchPrefixesPerFamily))

	b.Run("Prefix", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := entry.MarshalPrefix(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("IPRange", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := entry.MarshalIPRange(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Text", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := entry.MarshalText(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkContainerAddAndRemove(b *testing.B) {
	prefixes := benchPrefixes(benchPrefixesPerFamily)
	half := benchEntry(b, "test", prefixes[:len(prefixes)/2])

	b.ReportAllocs()
	for b.Loop() {
		c := NewContainer()
		if err := c.Add(benchEntry(b, "test", prefixes)); err != nil {
			b.Fatal(err)
		}
		if err := c.Add(half); err != nil {
			b.Fatal(err)
		}
		if err := c.Remove(half, CaseRemovePrefix); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkContainerLookup(b *testing.B) {
	const lists = 200
	const perList = 1000 // per IP family

	prefixes := benchPrefixes(lists * perList)
	c := NewContainer()
	for i := range lists {
		// Interleave the lists like the countries of a real database.
		entry := NewEntry(fmt.Sprintf("list%d", i))
		for j := i; j < lists*perList; j += lists {
			for _, prefix := range prefixes[j*2 : j*2+2] {
				if err := entry.AddPrefix(prefix); err != nil {
					b.Fatal(err)
				}
			}
		}
		if err := c.Add(entry); err != nil {
			b.Fatal(err)
		}
	}

	middle := lists * perList / 2 * 2
	for _, bm := range []struct {
		name   string
		search string
		found  bool
	}{
		{"IPv4Addr", prefixes[middle].Addr().String(), true},
		{"IPv4CIDR", prefixes[middle].String(), true},
		{"IPv4CIDRNotFound", "223.255.255.0/24", false},
		{"IPv6Addr", prefixes[middle+1].Addr().String(), true},
		{"IPv6CIDR", prefixes[middle+1].String(), true},
		{"IPv6CIDRNotFound", "3fff::/32", false},
	} {
		b.Run(bm.name, func(b *testing.B) {
			// Build the IP sets outside of the measurement.
			if _, _, err := c.Lookup(bm.search); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, found, err := c.Lookup(bm.search); err != nil || found != bm.found {
					b.Fatalf("found = %v, err = %v", found, err)
				}
			}
		})
	}
}
