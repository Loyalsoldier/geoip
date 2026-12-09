package plaintext

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

// benchLines returns n IPv4 and n IPv6 CIDRs which can't be merged.
func benchLines(n int) []string {
	lines := make([]string, 0, 2*n)
	for i := range n {
		lines = append(lines,
			fmt.Sprintf("%d.%d.%d.0/25", 1+i>>16, byte(i>>8), byte(i)),
			fmt.Sprintf("2001:%x:%x::/49", i>>16, i&0xffff),
		)
	}
	return lines
}

func BenchmarkTextInScan(b *testing.B) {
	lines := benchLines(20000)

	surge := make([]string, 0, len(lines))
	decorated := make([]string, 0, len(lines))
	for _, line := range lines {
		rule := "IP-CIDR,"
		if strings.Contains(line, ":") {
			rule = "IP-CIDR6,"
		}
		surge = append(surge, rule+line+",no-resolve")
		decorated = append(decorated, "allow "+line+" ; # comment")
	}

	benchmarks := []struct {
		name string
		in   *text_in
		data string
	}{
		{"Text", &text_in{Type: TypeTextIn}, strings.Join(lines, "\n")},
		{"TextRemovePrefixSuffix", &text_in{
			Type:                 TypeTextIn,
			RemovePrefixesInLine: []string{" Allow ", "deny"},
			RemoveSuffixesInLine: []string{" ; ", ","},
		}, strings.Join(decorated, "\n")},
		{"SurgeRuleSet", &text_in{Type: TypeSurgeRuleSetIn}, strings.Join(surge, "\n")},
		{"ClashRuleSetIPCIDR", &text_in{Type: TypeClashRuleSetIPCIDRIn}, "payload:\n  - '" + strings.Join(lines, "'\n  - '") + "'\n"},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			b.SetBytes(int64(len(bm.data)))
			b.ReportAllocs()
			for b.Loop() {
				if err := bm.in.scanFile(strings.NewReader(bm.data), lib.NewEntry("bench")); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkTextOutMarshalBytes(b *testing.B) {
	entry := lib.NewEntry("bench")
	for _, line := range benchLines(20000) {
		if err := entry.AddPrefix(line); err != nil {
			b.Fatal(err)
		}
	}

	benchmarks := []struct {
		name string
		out  *text_out
	}{
		{"Text", &text_out{Type: TypeTextOut}},
		{"TextAddPrefixSuffix", &text_out{Type: TypeTextOut, AddPrefixInLine: "allow ", AddSuffixInLine: ";"}},
		{"ClashRuleSetClassical", &text_out{Type: TypeClashRuleSetClassicalOut}},
		{"ClashRuleSetIPCIDR", &text_out{Type: TypeClashRuleSetIPCIDROut}},
		{"SurgeRuleSet", &text_out{Type: TypeSurgeRuleSetOut, AddSuffixInLine: ",no-resolve"}},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := bm.out.marshalBytes(entry); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
