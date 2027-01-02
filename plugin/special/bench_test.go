package special

import (
	"os"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
)

func BenchmarkStdoutOutput(b *testing.B) {
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = devNull
	defer func() {
		os.Stdout = old
		devNull.Close()
	}()

	container := benchdata.Container(b, 50, 400)
	out, err := NewStdout(lib.ActionOutput)
	if err != nil {
		b.Fatal(err)
	}
	if err := out.Output(container); err != nil { // finalize the entries
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := out.Output(container); err != nil {
			b.Fatal(err)
		}
	}
}
