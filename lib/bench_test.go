package lib

import (
	"fmt"
	"net/netip"
	"testing"
)

const benchEntries = 250

func benchCIDRs(n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, fmt.Sprintf("%d.%d.%d.0/24", 1+i/65536%200, i/256%256, i%256))
	}
	return out
}

func newBenchContainer(b *testing.B) Container {
	b.Helper()
	c := NewContainer()
	for i := 0; i < benchEntries; i++ {
		e := NewEntry(fmt.Sprintf("E%03d", i))
		for j := 0; j < 40; j++ {
			if err := e.AddPrefix(netip.PrefixFrom(netip.AddrFrom4([4]byte{byte(1 + i%200), byte(i / 200), byte(j), 0}), 24)); err != nil {
				b.Fatal(err)
			}
			if err := e.AddPrefix(netip.PrefixFrom(netip.AddrFrom16([16]byte{0x20, 0x01, byte(i), byte(j)}), 32)); err != nil {
				b.Fatal(err)
			}
		}
		if err := c.Add(e); err != nil {
			b.Fatal(err)
		}
	}
	// Build all sets once so that benchmarks measure lookups only.
	if _, _, err := c.Lookup("1.0.0.1"); err != nil {
		b.Fatal(err)
	}
	if _, _, err := c.Lookup("2001::1"); err != nil {
		b.Fatal(err)
	}
	return c
}

func BenchmarkEntryAddPrefixString(b *testing.B) {
	cidrs := benchCIDRs(10000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e := NewEntry("bench")
		for _, s := range cidrs {
			if err := e.AddPrefix(s); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkEntryMarshalText(b *testing.B) {
	cidrs := benchCIDRs(10000)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		e := NewEntry("bench")
		for _, s := range cidrs {
			_ = e.AddPrefix(s)
		}
		b.StartTimer()
		if _, err := e.MarshalText(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkContainerLookupAll(b *testing.B) {
	c := newBenchContainer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := c.Lookup("1.0.5.9"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkContainerLookupSearchList(b *testing.B) {
	c := newBenchContainer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := c.Lookup("1.0.5.9", "e000", "E100"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkContainerLookupSearchListCIDRv6(b *testing.B) {
	c := newBenchContainer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := c.Lookup("2001:0:5::/48", "E000"); err != nil {
			b.Fatal(err)
		}
	}
}
