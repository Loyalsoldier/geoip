// Package benchdata generates the deterministic datasets shared by the
// benchmarks and the output equivalence tests.
package benchdata

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net/netip"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

// Name returns the name of the i-th list, e.g. "AA", "AB".
func Name(i int) string {
	if i >= 26*26 {
		return fmt.Sprintf("LIST%d", i)
	}
	return string([]byte{byte('A' + i/26), byte('A' + i%26)})
}

// Prefixes returns n prefixes of the list-th of lists lists. Four fifths of them
// are IPv4. Prefixes of different lists are interleaved and never overlap, and
// a quarter of the IPv4 ones form ranges which are not aligned to a single CIDR.
func Prefixes(list, lists, n int) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, n)
	for j := 0; len(prefixes) < n; j++ {
		slot := uint32(list + j*lists)
		if j%4 == 3 {
			var a16 [16]byte
			a16[0] = 0x24
			binary.BigEndian.PutUint32(a16[2:], slot*2)
			prefixes = append(prefixes, netip.PrefixFrom(netip.AddrFrom16(a16), 48))
			continue
		}

		var a4 [4]byte
		binary.BigEndian.PutUint32(a4[:], 1<<24+slot*1024)
		prefixes = append(prefixes, netip.PrefixFrom(netip.AddrFrom4(a4), 24))
		if j%4 == 0 && len(prefixes) < n {
			// Adjacent to the former one: x.x.0.0-x.x.1.127
			a4[2]++
			prefixes = append(prefixes, netip.PrefixFrom(netip.AddrFrom4(a4), 25))
		}
	}
	return prefixes
}

// Entry returns a new entry which is not finalized.
func Entry(tb testing.TB, list, lists, n int) lib.Entry {
	tb.Helper()
	entry := lib.NewEntry(Name(list))
	for _, prefix := range Prefixes(list, lists, n) {
		if err := entry.AddPrefix(prefix); err != nil {
			tb.Fatal(err)
		}
	}
	return entry
}

// Container returns a container of lists entries with n prefixes each.
func Container(tb testing.TB, lists, n int) lib.Container {
	tb.Helper()
	container := lib.NewContainer()
	for i := range lists {
		if err := container.Add(Entry(tb, i, lists, n)); err != nil {
			tb.Fatal(err)
		}
	}
	return container
}

// DiscardLog silences the progress logs until the end of the test.
func DiscardLog(tb testing.TB) {
	tb.Helper()
	old := log.Writer()
	log.SetOutput(io.Discard)
	tb.Cleanup(func() { log.SetOutput(old) })
}
