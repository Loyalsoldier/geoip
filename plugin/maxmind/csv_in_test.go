package maxmind

import (
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
)

func TestBlocksCSVHeaderErrors(t *testing.T) {
	for _, tt := range []struct {
		name    string
		content string
		wantErr error
	}{
		{"missing header", "", io.EOF},
		{"malformed header", `"unterminated`, csv.ErrQuote},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "blocks.csv")
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}

			entries := make(map[string]lib.Entry)
			asn := &geolite2_asn_csv_in{}
			if err := asn.process(path, entries); !errors.Is(err, tt.wantErr) {
				t.Errorf("ASN blocks: got %v, want %v", err, tt.wantErr)
			}
			country := &geolite2_country_csv_in{}
			if err := country.process(path, map[string]string{"1": "US"}, entries); !errors.Is(err, tt.wantErr) {
				t.Errorf("country blocks: got %v, want %v", err, tt.wantErr)
			}
		})
	}
}
