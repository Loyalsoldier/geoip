package maxmind

import (
	"bytes"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/maxminddb-golang/v2"
)

var errTestContainer = errors.New("test container error")

// failingContainer is a container whose Add and Remove always fail.
type failingContainer struct {
	lib.Container
}

func (failingContainer) Add(lib.Entry, ...lib.IgnoreIPOption) error {
	return errTestContainer
}

func (failingContainer) Remove(lib.Entry, lib.CaseRemove, ...lib.IgnoreIPOption) error {
	return errTestContainer
}

// mmdbRecord is a network and its data to be inserted into a test MMDB database.
type mmdbRecord struct {
	cidr string
	data mmdbtype.DataType
}

// buildMMDB generates the content of a MMDB database containing the given records.
func buildMMDB(t *testing.T, dbType string, records []mmdbRecord) []byte {
	t.Helper()

	writer, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            dbType,
		Description:             map[string]string{"en": "test database"},
		Languages:               []string{"en"},
		RecordSize:              24,
		IncludeReservedNetworks: true,
	})
	if err != nil {
		t.Fatalf("mmdbwriter.New: %v", err)
	}

	for _, record := range records {
		_, network, err := net.ParseCIDR(record.cidr)
		if err != nil {
			t.Fatalf("ParseCIDR(%s): %v", record.cidr, err)
		}
		if err := writer.Insert(network, record.data); err != nil {
			t.Fatalf("Insert(%s): %v", record.cidr, err)
		}
	}

	var buf bytes.Buffer
	if _, err := writer.WriteTo(&buf); err != nil {
		t.Fatalf("WriteTo: %v", err)
	}
	return buf.Bytes()
}

// writeTestFile writes content to a file in a temporary directory and returns its path.
func writeTestFile(t *testing.T, name string, content []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// newTestServer serves the given files by path, and responds 404 to anything else.
func newTestServer(t *testing.T, files map[string][]byte) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, found := files[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Write(content)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestEntry(t *testing.T, name string, cidrs ...string) lib.Entry {
	t.Helper()

	entry := lib.NewEntry(name)
	for _, cidr := range cidrs {
		if err := entry.AddPrefix(cidr); err != nil {
			t.Fatalf("AddPrefix(%s): %v", cidr, err)
		}
	}
	return entry
}

func newTestContainer(t *testing.T, data map[string][]string) lib.Container {
	t.Helper()

	container := lib.NewContainer()
	for name, cidrs := range data {
		if err := container.Add(newTestEntry(t, name, cidrs...)); err != nil {
			t.Fatalf("Add(%s): %v", name, err)
		}
	}
	return container
}

// assertCIDRs compares both the length and the exact content of two CIDR lists.
func assertCIDRs(t *testing.T, name string, got, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("%s: got %d CIDRs %v, want %d CIDRs %v", name, len(got), got, len(want), want)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s: got CIDRs %v, want %v", name, got, want)
	}
}

// assertEntries checks that entries contain exactly the wanted lists and CIDRs.
func assertEntries(t *testing.T, entries map[string]lib.Entry, want map[string][]string) {
	t.Helper()

	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d", len(entries), len(want))
	}
	for name, wantCIDRs := range want {
		entry, found := entries[name]
		if !found {
			t.Fatalf("entry %s not found", name)
		}
		got, err := entry.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%s): %v", name, err)
		}
		assertCIDRs(t, name, got, wantCIDRs)
	}
}

// assertContainer checks that the container contains exactly the wanted lists and CIDRs.
func assertContainer(t *testing.T, container lib.Container, want map[string][]string) {
	t.Helper()

	entries := make(map[string]lib.Entry, container.Len())
	for entry := range container.Loop() {
		entries[entry.GetName()] = entry
	}
	assertEntries(t, entries, want)
}

// assertErr checks the presence of an error and, when wantErr is not empty,
// that the error message contains it.
func assertErr(t *testing.T, err error, wantErr string) {
	t.Helper()

	switch {
	case wantErr == "" && err != nil:
		t.Fatalf("unexpected error: %v", err)
	case wantErr != "" && err == nil:
		t.Fatalf("got nil error, want error containing %q", wantErr)
	case wantErr != "" && !strings.Contains(err.Error(), wantErr):
		t.Fatalf("got error %q, want error containing %q", err, wantErr)
	}
}

// readMMDB reads a MMDB file and returns its metadata and all of its networks with decoded records.
func readMMDB(t *testing.T, path string) (maxminddb.Metadata, map[string]any) {
	t.Helper()

	db, err := maxminddb.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer db.Close()

	if err := db.Verify(); err != nil {
		t.Fatalf("verify %s: %v", path, err)
	}

	records := make(map[string]any)
	for network := range db.Networks() {
		var record any
		if err := network.Decode(&record); err != nil {
			t.Fatalf("decode %s: %v", network.Prefix(), err)
		}
		records[network.Prefix().String()] = record
	}
	return db.Metadata, records
}

// assertMMDBRecords compares both the length and the exact content of networks and their records.
func assertMMDBRecords(t *testing.T, got, want map[string]any) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("got %d networks %v, want %d networks %v", len(got), got, len(want), want)
	}
	for cidr, wantRecord := range want {
		gotRecord, found := got[cidr]
		if !found {
			t.Fatalf("network %s not found in %v", cidr, got)
		}
		if !reflect.DeepEqual(gotRecord, wantRecord) {
			t.Fatalf("network %s: got record %#v, want %#v", cidr, gotRecord, wantRecord)
		}
	}
}

// Records used to build test MMDB databases.

func geoCountry(key, code string) mmdbtype.Map {
	return mmdbtype.Map{
		mmdbtype.String(key): mmdbtype.Map{"iso_code": mmdbtype.String(code)},
	}
}

func ipinfoCountry(code string) mmdbtype.Map {
	return mmdbtype.Map{"country_code": mmdbtype.String(code)}
}
