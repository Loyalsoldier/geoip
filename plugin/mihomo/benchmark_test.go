package mihomo

import (
	"bytes"
	"fmt"
	"io"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

// benchEntry returns an entry of n IPv4 and n IPv6 prefixes which can't be merged.
func benchEntry(b *testing.B, n int) lib.Entry {
	b.Helper()
	entry := lib.NewEntry("bench")
	for i := range n {
		if err := entry.AddPrefix(fmt.Sprintf("%d.%d.%d.0/25", 1+i>>16, byte(i>>8), byte(i))); err != nil {
			b.Fatal(err)
		}
		if err := entry.AddPrefix(fmt.Sprintf("2001:%x:%x::/49", i>>16, i&0xffff)); err != nil {
			b.Fatal(err)
		}
	}
	return entry
}

func BenchmarkMRSOutConvert(b *testing.B) {
	ipRanges, err := benchEntry(b, 20000).MarshalIPRange()
	if err != nil {
		b.Fatal(err)
	}
	m := &mrs_out{}

	b.ReportAllocs()
	for b.Loop() {
		if err := m.convertToMrs(ipRanges, io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMRSInParse(b *testing.B) {
	ipRanges, err := benchEntry(b, 20000).MarshalIPRange()
	if err != nil {
		b.Fatal(err)
	}
	var buf bytes.Buffer
	if err := (&mrs_out{}).convertToMrs(ipRanges, &buf); err != nil {
		b.Fatal(err)
	}
	m := &mrs_in{}

	b.ReportAllocs()
	for b.Loop() {
		if err := m.parseMRS(buf.Bytes(), lib.NewEntry("bench")); err != nil {
			b.Fatal(err)
		}
	}
}
