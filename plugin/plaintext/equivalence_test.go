package plaintext

import (
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
)

func TestMarshalBytesMatchesPrefixStrings(t *testing.T) {
	entry := benchdata.Entry(t, 0, 3, 500)
	prefixes, err := entry.MarshalPrefix()
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		iType, header, before4, before6, after string
	}{
		{TypeTextOut, "", "<", "<", ">"},
		{TypeClashRuleSetClassicalOut, "payload:\n", "  - IP-CIDR,", "  - IP-CIDR6,", ""},
		{TypeClashRuleSetIPCIDROut, "payload:\n", "  - '", "  - '", "'"},
		{TypeSurgeRuleSetOut, "", "IP-CIDR,", "IP-CIDR6,", ">"},
	} {
		t.Run(tt.iType, func(t *testing.T) {
			var want strings.Builder
			want.WriteString(tt.header)
			for _, prefix := range prefixes {
				before := tt.before4
				if prefix.Addr().Is6() {
					before = tt.before6
				}
				want.WriteString(before + prefix.String() + tt.after + "\n")
			}

			got, err := (&text_out{Type: tt.iType, AddPrefixInLine: "<", AddSuffixInLine: ">"}).marshalBytes(entry)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want.String() {
				t.Fatal("output differs")
			}
		})
	}
}
