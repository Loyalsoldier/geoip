package mihomo

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/klauspost/compress/zstd"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// TestConvertToMrsReusedEncoder makes sure that the output does not depend on
// what the encoder has been used for before.
func TestConvertToMrsReusedEncoder(t *testing.T) {
	m := &mrs_out{}
	for _, n := range []int{5000, 1, 400, 20000, 10} {
		ipRanges, err := benchdata.Entry(t, 0, 1, n).MarshalIPRange()
		if err != nil {
			t.Fatal(err)
		}
		if err := m.convertToMrs(ipRanges, failingWriter{}); err == nil {
			t.Fatal("expected a write error")
		}
		var got bytes.Buffer
		if err := m.convertToMrs(ipRanges, &got); err != nil {
			t.Fatal(err)
		}

		decoder, err := zstd.NewReader(nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := decoder.DecodeAll(got.Bytes(), nil)
		decoder.Close()
		if err != nil {
			t.Fatal(err)
		}

		var want bytes.Buffer
		encoder, err := zstd.NewWriter(&want)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := encoder.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := encoder.Close(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), want.Bytes()) {
			t.Fatalf("output of %d prefixes differs from that of a new encoder", n)
		}
	}
}
