package singbox

import (
	"bytes"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
	"github.com/sagernet/sing-box/common/srs"
	"github.com/sagernet/sing-box/constant"
)

func BenchmarkSRS(b *testing.B) {
	entry := benchdata.Entry(b, 0, 1, 20000)
	out := &srs_out{}
	ruleSet, err := out.marshalRuleSet(entry)
	if err != nil {
		b.Fatal(err)
	}
	var buf bytes.Buffer
	if err := srs.Write(&buf, *ruleSet, constant.RuleSetVersion1); err != nil {
		b.Fatal(err)
	}

	b.Run("MarshalRuleSet", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := out.marshalRuleSet(entry); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Read", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := (&srs_in{}).generateEntries("bench", bytes.NewReader(buf.Bytes()), make(map[string]lib.Entry)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
