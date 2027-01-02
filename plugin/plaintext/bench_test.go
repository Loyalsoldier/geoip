package plaintext

import (
	"bytes"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

const benchPrefixes = 20000

func BenchmarkTextOut(b *testing.B) {
	for _, iType := range []string{TypeTextOut, TypeClashRuleSetClassicalOut, TypeClashRuleSetIPCIDROut, TypeSurgeRuleSetOut} {
		b.Run(iType, func(b *testing.B) {
			entry := benchdata.Entry(b, 0, 1, benchPrefixes)
			out := &text_out{Type: iType}
			if _, err := out.marshalBytes(entry); err != nil { // finalize the entry
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := out.marshalBytes(entry); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkTextIn(b *testing.B) {
	for _, tt := range []struct {
		name string
		in   *text_in
		out  string
	}{
		{"Text", &text_in{Type: TypeTextIn}, TypeTextOut},
		{"TextWithAffixes", &text_in{Type: TypeTextIn, RemovePrefixesInLine: []string{"Host,", " IP-CIDR,"}, RemoveSuffixesInLine: []string{",No-Resolve", ";"}}, TypeTextOut},
		{"Surge", &text_in{Type: TypeSurgeRuleSetIn}, TypeSurgeRuleSetOut},
		{"ClashClassical", &text_in{Type: TypeClashRuleSetClassicalIn}, TypeClashRuleSetClassicalOut},
	} {
		b.Run(tt.name, func(b *testing.B) {
			data, err := (&text_out{Type: tt.out}).marshalBytes(benchdata.Entry(b, 0, 1, benchPrefixes))
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := tt.in.scanFile(bytes.NewReader(data), lib.NewEntry("bench")); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
