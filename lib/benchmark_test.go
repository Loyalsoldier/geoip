package lib

import (
	"net/netip"
	"testing"
)

func newBenchEntry(b *testing.B) Entry {
	b.Helper()
	e := NewEntry("bench")
	for i := range 20_000 {
		for _, prefix := range []netip.Prefix{
			netip.PrefixFrom(netip.AddrFrom4([4]byte{1, byte(i >> 7), byte(i << 1), 0}), 24),
			netip.PrefixFrom(netip.AddrFrom16([16]byte{0x24, 0x00, byte(i >> 7), byte(i << 1)}), 32),
		} {
			if err := e.AddPrefix(prefix); err != nil {
				b.Fatal(err)
			}
		}
	}
	return e
}

// Every output converter marshals the same entries, so only the first call has to
// calculate the prefixes.
func BenchmarkEntryMarshal(b *testing.B) {
	b.Run("MarshalPrefix/first", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			b.StopTimer()
			e := newBenchEntry(b)
			b.StartTimer()
			if _, err := e.MarshalPrefix(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("MarshalPrefix/repeated", func(b *testing.B) {
		e := newBenchEntry(b)
		if _, err := e.MarshalPrefix(); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		for b.Loop() {
			if _, err := e.MarshalPrefix(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("MarshalText/repeated", func(b *testing.B) {
		e := newBenchEntry(b)
		if _, err := e.MarshalPrefix(); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		for b.Loop() {
			if _, err := e.MarshalText(); err != nil {
				b.Fatal(err)
			}
		}
	})
}
