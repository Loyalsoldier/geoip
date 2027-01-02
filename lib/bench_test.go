package lib_test

import (
	"fmt"
	"net/netip"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

const (
	benchLists    = 250
	benchPrefixes = 400
	benchLarge    = 20000
)

func BenchmarkEntryAddPrefix(b *testing.B) {
	prefixes := benchdata.Prefixes(0, 1, benchLarge)
	texts := make([]string, len(prefixes))
	for i, prefix := range prefixes {
		texts[i] = prefix.String()
	}

	b.Run("Prefix", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			entry := lib.NewEntry("bench")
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
			entry := lib.NewEntry("bench")
			for _, text := range texts {
				if err := entry.AddPrefix(text); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
}

// "First" includes building the IP sets, "Repeated" is the cost of every
// further output converter working on the same container.
func BenchmarkEntryMarshal(b *testing.B) {
	marshalers := []struct {
		name string
		fn   func(lib.Entry) error
	}{
		{"Prefix", func(e lib.Entry) error { _, err := e.MarshalPrefix(); return err }},
		{"IPRange", func(e lib.Entry) error { _, err := e.MarshalIPRange(); return err }},
		{"Text", func(e lib.Entry) error { _, err := e.MarshalText(); return err }},
	}
	for _, m := range marshalers {
		b.Run(m.name+"/First", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				entry := benchdata.Entry(b, 0, 1, benchLarge)
				b.StartTimer()
				if err := m.fn(entry); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(m.name+"/Repeated", func(b *testing.B) {
			entry := benchdata.Entry(b, 0, 1, benchLarge)
			if err := m.fn(entry); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := m.fn(entry); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkContainerLookup(b *testing.B) {
	for _, size := range []int{benchPrefixes, benchLarge / 4} {
		container := benchdata.Container(b, benchLists, size)
		hit := benchdata.Prefixes(benchLists/2, benchLists, size)[size/2].Masked()
		queries := []struct{ name, query string }{
			{"IP", hit.Addr().String()},
			{"CIDR", hit.String()},
			{"CIDRMiss", netip.MustParsePrefix("223.255.255.0/24").String()},
		}
		for _, q := range queries {
			b.Run(fmt.Sprintf("%s/%dx%d", q.name, benchLists, size), func(b *testing.B) {
				if _, _, err := container.Lookup(q.query); err != nil { // finalize the entries
					b.Fatal(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					if _, _, err := container.Lookup(q.query); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
