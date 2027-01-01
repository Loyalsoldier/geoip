package lib

import (
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"testing"
)

const benchPrefixCount = 50000

// benchIPv4Prefix returns the i-th of a series of non-adjacent IPv4 /24 prefixes,
// so that the prefixes are never merged with each other.
func benchIPv4Prefix(i int) netip.Prefix {
	var a [4]byte
	binary.BigEndian.PutUint32(a[:], 1<<24+uint32(i)<<9)
	return netip.PrefixFrom(netip.AddrFrom4(a), 24)
}

// benchIPv6Prefix returns the i-th of a series of non-adjacent IPv6 /48 prefixes.
func benchIPv6Prefix(i int) netip.Prefix {
	a := [16]byte{0x20, 0x01}
	binary.BigEndian.PutUint32(a[2:], uint32(i)<<1)
	return netip.PrefixFrom(netip.AddrFrom16(a), 48)
}

// benchPrefixes returns n prefixes, half of them IPv4 and half of them IPv6.
func benchPrefixes(n int) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, n)
	for i := range n / 2 {
		prefixes = append(prefixes, benchIPv4Prefix(i))
	}
	for i := range n - n/2 {
		prefixes = append(prefixes, benchIPv6Prefix(i))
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

// benchContainer returns a container holding entryCount finalized entries
// with prefixesPerEntry prefixes each.
func benchContainer(b *testing.B, entryCount, prefixesPerEntry int) Container {
	b.Helper()
	container := NewContainer()
	for i := range entryCount {
		prefixes := make([]netip.Prefix, 0, prefixesPerEntry)
		for j := range prefixesPerEntry / 2 {
			prefixes = append(prefixes, benchIPv4Prefix(i*prefixesPerEntry+j))
		}
		for j := range prefixesPerEntry - prefixesPerEntry/2 {
			prefixes = append(prefixes, benchIPv6Prefix(i*prefixesPerEntry+j))
		}
		entry := benchEntry(b, fmt.Sprintf("LIST%04d", i), prefixes)
		if _, err := entry.MarshalPrefix(); err != nil {
			b.Fatal(err)
		}
		if err := container.Add(entry); err != nil {
			b.Fatal(err)
		}
	}
	return container
}

// BenchmarkEntry_AddPrefix measures adding prefixes of every supported type to an entry.
// One iteration adds benchPrefixCount prefixes.
func BenchmarkEntry_AddPrefix(b *testing.B) {
	prefixes := benchPrefixes(benchPrefixCount)

	inputs := map[string][]any{}
	for _, prefix := range prefixes {
		ipnet := &net.IPNet{IP: prefix.Addr().AsSlice(), Mask: net.CIDRMask(prefix.Bits(), prefix.Addr().BitLen())}
		inputs["string_cidr"] = append(inputs["string_cidr"], prefix.String())
		inputs["string_ip"] = append(inputs["string_ip"], prefix.Addr().String())
		inputs["string_with_comment"] = append(inputs["string_with_comment"], "  "+prefix.String()+"  # comment")
		inputs["netip.Prefix"] = append(inputs["netip.Prefix"], prefix)
		inputs["*netip.Prefix"] = append(inputs["*netip.Prefix"], &prefix)
		inputs["netip.Addr"] = append(inputs["netip.Addr"], prefix.Addr())
		inputs["net.IP"] = append(inputs["net.IP"], net.IP(prefix.Addr().AsSlice()))
		inputs["*net.IPNet"] = append(inputs["*net.IPNet"], ipnet)
	}

	for _, name := range []string{
		"string_cidr", "string_ip", "string_with_comment",
		"netip.Prefix", "*netip.Prefix", "netip.Addr", "net.IP", "*net.IPNet",
	} {
		input := inputs[name]
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				entry := NewEntry("bench")
				for _, cidr := range input {
					if err := entry.AddPrefix(cidr); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

// BenchmarkEntry_RemovePrefix measures removing every second prefix from an entry.
func BenchmarkEntry_RemovePrefix(b *testing.B) {
	prefixes := benchPrefixes(benchPrefixCount)

	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		entry := benchEntry(b, "bench", prefixes)
		b.StartTimer()

		for i := 0; i < len(prefixes); i += 2 {
			if err := entry.RemovePrefix(prefixes[i]); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkEntry_Build measures building the IP sets of an entry from its builders,
// which happens the first time the entry is read.
func BenchmarkEntry_Build(b *testing.B) {
	prefixes := benchPrefixes(benchPrefixCount)

	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		entry := benchEntry(b, "bench", prefixes)
		b.StartTimer()

		if _, err := entry.GetIPv4Set(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkEntry_Marshal measures marshaling a finalized entry.
func BenchmarkEntry_Marshal(b *testing.B) {
	entry := benchEntry(b, "bench", benchPrefixes(benchPrefixCount))
	if _, err := entry.MarshalPrefix(); err != nil {
		b.Fatal(err)
	}

	b.Run("MarshalPrefix", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := entry.MarshalPrefix(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("MarshalIPRange", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := entry.MarshalIPRange(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("MarshalText", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := entry.MarshalText(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("MarshalText_IgnoreIPv6", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := entry.MarshalText(IgnoreIPv6); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkEntry_AddPrefixesFromEntry measures merging one entry into another.
func BenchmarkEntry_AddPrefixesFromEntry(b *testing.B) {
	source := benchEntry(b, "bench", benchPrefixes(benchPrefixCount))
	if _, err := source.MarshalPrefix(); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		entry := NewEntry("bench")
		if err := entry.AddPrefixesFromEntry(source); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkContainer_Add measures adding entries to a container, both
// as new entries and merged into the existing entries of the same names.
func BenchmarkContainer_Add(b *testing.B) {
	const entryCount, prefixesPerEntry = 250, 200

	newEntries := func(b *testing.B) []Entry {
		entries := make([]Entry, 0, entryCount)
		for i := range entryCount {
			prefixes := make([]netip.Prefix, 0, prefixesPerEntry)
			for j := range prefixesPerEntry {
				prefixes = append(prefixes, benchIPv4Prefix(i*prefixesPerEntry+j))
			}
			entries = append(entries, benchEntry(b, fmt.Sprintf("LIST%04d", i), prefixes))
		}
		return entries
	}

	for _, merge := range []bool{false, true} {
		name := "new_entries"
		if merge {
			name = "merge_entries"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				container := NewContainer()
				if merge {
					for _, entry := range newEntries(b) {
						if err := container.Add(entry); err != nil {
							b.Fatal(err)
						}
					}
				}
				entries := newEntries(b)
				b.StartTimer()

				for _, entry := range entries {
					if err := container.Add(entry); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

// BenchmarkContainer_GetEntry measures getting an entry by name.
func BenchmarkContainer_GetEntry(b *testing.B) {
	container := benchContainer(b, 250, 2)

	for _, name := range []string{"LIST0123", "  list0123  "} {
		b.Run(fmt.Sprintf("%q", name), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, found := container.GetEntry(name); !found {
					b.Fatal("entry not found")
				}
			}
		})
	}
}

// BenchmarkContainer_Loop measures iterating all the entries of a container.
func BenchmarkContainer_Loop(b *testing.B) {
	container := benchContainer(b, 250, 2)

	b.ReportAllocs()
	for b.Loop() {
		count := 0
		for range container.Loop() {
			count++
		}
		if count != container.Len() {
			b.Fatalf("got %d entries, want %d", count, container.Len())
		}
	}
}

// BenchmarkContainer_Lookup measures looking up an IP address or a CIDR
// in a container of finalized entries.
func BenchmarkContainer_Lookup(b *testing.B) {
	const entryCount, prefixesPerEntry = 250, 400
	container := benchContainer(b, entryCount, prefixesPerEntry)

	ipv4 := benchIPv4Prefix(123*prefixesPerEntry + 45)
	ipv6 := benchIPv6Prefix(123*prefixesPerEntry + 45)

	tests := []struct {
		name       string
		ipOrCidr   string
		searchList []string
	}{
		{"ipv4_address", ipv4.Addr().String(), nil},
		{"ipv4_cidr", ipv4.String(), nil},
		{"ipv6_address", ipv6.Addr().String(), nil},
		{"ipv6_cidr", ipv6.String(), nil},
		{"ipv4_address_not_found", "0.0.0.1", nil},
		{"ipv4_address_search_list", ipv4.Addr().String(), []string{"list0000", "list0123", "list0249"}},
	}
	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := container.Lookup(tt.ipOrCidr, tt.searchList...); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
