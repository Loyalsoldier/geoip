package v2ray

import (
	"bytes"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
	"google.golang.org/protobuf/proto"
)

func BenchmarkDat(b *testing.B) {
	benchdata.DiscardLog(b)
	container := benchdata.Container(b, 250, 400)
	out := &geoip_dat_out{Type: TypeGeoIPDatOut, OutputDir: b.TempDir(), OutputName: "geoip.dat"}

	list := new(GeoIPList)
	for _, name := range out.filterAndSortList(container) {
		entry, _ := container.GetEntry(name)
		geoIP, err := out.generateGeoIP(entry)
		if err != nil {
			b.Fatal(err)
		}
		list.Entry = append(list.Entry, geoIP)
	}
	data, err := proto.Marshal(list)
	if err != nil {
		b.Fatal(err)
	}

	b.Run("GenerateGeoIP", func(b *testing.B) {
		entry, _ := container.GetEntry("AA")
		b.ReportAllocs()
		for b.Loop() {
			if _, err := out.generateGeoIP(entry); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Output", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := out.Output(container); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Input", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := (&geoip_dat_in{}).generateEntries(bytes.NewReader(data), make(map[string]lib.Entry)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
