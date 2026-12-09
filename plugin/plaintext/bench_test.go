package plaintext

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

func benchTextInput(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "IP-CIDR,%d.%d.%d.0/24,no-resolve # comment\n", 1+i/65536%200, i/256%256, i%256)
	}
	return sb.String()
}

func BenchmarkScanFileForTextInWithPrefixSuffix(b *testing.B) {
	data := benchTextInput(20000)
	in := &text_in{
		Type:                 TypeTextIn,
		RemovePrefixesInLine: []string{"  IP-CIDR, ", "IP-CIDR6,", "HOST,", "DOMAIN,"},
		RemoveSuffixesInLine: []string{",NO-RESOLVE", ",DIRECT ", ",PROXY"},
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := in.scanFile(strings.NewReader(data), lib.NewEntry("bench")); err != nil {
			b.Fatal(err)
		}
	}
}
