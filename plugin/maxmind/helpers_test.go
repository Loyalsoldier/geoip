package maxmind

import (
	"bytes"
	"errors"
	"io"
	"log"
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

var errMock = errors.New("mock error")

func TestMain(m *testing.M) {
	// Keep the test output clean from the progress logs of the converters.
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// mockContainer wraps a real container and allows injecting errors.
type mockContainer struct {
	lib.Container
	addErr    error
	removeErr error
}

func (m *mockContainer) Add(entry lib.Entry, opts ...lib.IgnoreIPOption) error {
	if m.addErr != nil {
		return m.addErr
	}
	return m.Container.Add(entry, opts...)
}

func (m *mockContainer) Remove(entry lib.Entry, rCase lib.CaseRemove, opts ...lib.IgnoreIPOption) error {
	if m.removeErr != nil {
		return m.removeErr
	}
	return m.Container.Remove(entry, rCase, opts...)
}

// newEntryWith builds an entry with the given CIDRs.
func newEntryWith(t *testing.T, name string, cidrs ...string) lib.Entry {
	t.Helper()
	entry := lib.NewEntry(name)
	for _, cidr := range cidrs {
		if err := entry.AddPrefix(cidr); err != nil {
			t.Fatalf("AddPrefix(%q) failed: %v", cidr, err)
		}
	}
	return entry
}

// newContainerWith builds a container with entries named by keys and CIDRs as values.
func newContainerWith(t *testing.T, data map[string][]string) lib.Container {
	t.Helper()
	c := lib.NewContainer()
	for name, cidrs := range data {
		if err := c.Add(newEntryWith(t, name, cidrs...)); err != nil {
			t.Fatalf("Add(%q) failed: %v", name, err)
		}
	}
	return c
}

// assertCIDRs compares both the length and the exact content of CIDRs.
func assertCIDRs(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: CIDR length mismatch: got %d (%v), want %d (%v)", name, len(got), got, len(want), want)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s: CIDR content mismatch: got %v, want %v", name, got, want)
	}
}

// assertContainer checks that the container holds exactly the wanted entries,
// and that every entry holds exactly the wanted CIDRs.
func assertContainer(t *testing.T, c lib.Container, want map[string][]string) {
	t.Helper()
	got := make(map[string][]string, c.Len())
	names := make([]string, 0, c.Len())
	for entry := range c.Loop() {
		cidrs, err := entry.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%q): %v", entry.GetName(), err)
		}
		got[entry.GetName()] = cidrs
		names = append(names, entry.GetName())
	}
	slices.Sort(names)

	wantNames := make([]string, 0, len(want))
	for name := range want {
		wantNames = append(wantNames, name)
	}
	slices.Sort(wantNames)

	if len(names) != len(wantNames) || !slices.Equal(names, wantNames) {
		t.Fatalf("entry names mismatch: got %v, want %v", names, wantNames)
	}
	for _, name := range wantNames {
		assertCIDRs(t, name, got[name], want[name])
	}
}

// assertError checks err against the wanted error substring.
// An empty wantErr means no error is expected.
// It reports whether an error is expected.
func assertError(t *testing.T, err error, wantErr string) bool {
	t.Helper()
	if wantErr == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return false
	}
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", wantErr)
	}
	if !strings.Contains(err.Error(), wantErr) {
		t.Fatalf("error = %q, want it to contain %q", err.Error(), wantErr)
	}
	return true
}

// writeTempFile writes content to a new file in a temporary directory and returns its path.
func writeTempFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// missingFile returns the path of a file which does not exist.
func missingFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "not-exist")
}

// newFileServer starts an HTTP server serving the given files by URL path.
// It returns the base URL of the server. Unknown paths respond with 404.
func newFileServer(t *testing.T, files map[string][]byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, found := files[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(content)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// mmdbRecord is a network and its data to be inserted into a MMDB fixture.
type mmdbRecord struct {
	cidr string
	data mmdbtype.DataType
}

// verifyMMDB opens the MMDB content, verifies it and returns the reader.
func verifyMMDB(t *testing.T, content []byte) *maxminddb.Reader {
	t.Helper()
	db, err := maxminddb.OpenBytes(content)
	if err != nil {
		t.Fatalf("failed to open MMDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Verify(); err != nil {
		t.Fatalf("failed to verify MMDB: %v", err)
	}
	return db
}

// buildMMDB generates a MMDB fixture containing the given records in order,
// and verifies the generated database.
func buildMMDB(t *testing.T, dbType string, records ...mmdbRecord) []byte {
	t.Helper()
	writer, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            dbType,
		Description:             map[string]string{"en": "Test fixture of " + dbType},
		RecordSize:              24,
		IncludeReservedNetworks: true,
	})
	if err != nil {
		t.Fatalf("failed to create MMDB writer: %v", err)
	}
	for _, record := range records {
		_, network, err := net.ParseCIDR(record.cidr)
		if err != nil {
			t.Fatalf("invalid CIDR %q: %v", record.cidr, err)
		}
		if err := writer.Insert(network, record.data); err != nil {
			t.Fatalf("failed to insert %q: %v", record.cidr, err)
		}
	}
	var buf bytes.Buffer
	if _, err := writer.WriteTo(&buf); err != nil {
		t.Fatalf("failed to write MMDB: %v", err)
	}
	verifyMMDB(t, buf.Bytes())
	return buf.Bytes()
}

// corruptMMDB returns a copy of a valid MMDB which can still be opened,
// but fails to be verified due to a broken data section separator.
func corruptMMDB(t *testing.T, content []byte) []byte {
	t.Helper()
	db := verifyMMDB(t, content)
	searchTreeSize := int(db.Metadata.NodeCount) * int(db.Metadata.RecordSize) / 4

	corrupted := slices.Clone(content)
	corrupted[searchTreeSize] = 0xff

	broken, err := maxminddb.OpenBytes(corrupted)
	if err != nil {
		t.Fatalf("corrupted MMDB is expected to be opened: %v", err)
	}
	defer broken.Close()
	if err := broken.Verify(); err == nil {
		t.Fatal("corrupted MMDB is expected to fail the verification")
	}
	return corrupted
}

// readMMDB verifies the MMDB file and returns its metadata
// and all the networks with their decoded records.
func readMMDB(t *testing.T, path string) (maxminddb.Metadata, map[string]any) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	db := verifyMMDB(t, content)

	networks := make(map[string]any)
	for network := range db.Networks() {
		var record any
		if err := network.Decode(&record); err != nil {
			t.Fatalf("failed to decode %s: %v", network.Prefix(), err)
		}
		networks[network.Prefix().String()] = record
	}
	return db.Metadata, networks
}

// assertMMDBNetworks compares both the length and the exact content
// of the networks and the records of a MMDB file.
func assertMMDBNetworks(t *testing.T, got, want map[string]any) {
	t.Helper()
	gotCIDRs := make([]string, 0, len(got))
	for cidr := range got {
		gotCIDRs = append(gotCIDRs, cidr)
	}
	slices.Sort(gotCIDRs)
	wantCIDRs := make([]string, 0, len(want))
	for cidr := range want {
		wantCIDRs = append(wantCIDRs, cidr)
	}
	slices.Sort(wantCIDRs)

	assertCIDRs(t, "MMDB networks", gotCIDRs, wantCIDRs)
	for _, cidr := range wantCIDRs {
		if !reflect.DeepEqual(got[cidr], want[cidr]) {
			t.Errorf("record of %s mismatch:\n got: %#v\nwant: %#v", cidr, got[cidr], want[cidr])
		}
	}
}

// Fixture records in the schemas of the supported MMDB databases.

func mmdbNames(names map[string]string) mmdbtype.Map {
	m := mmdbtype.Map{}
	for lang, name := range names {
		m[mmdbtype.String(lang)] = mmdbtype.String(name)
	}
	return m
}

func mmdbCountry(isoCode string) mmdbtype.Map {
	return mmdbtype.Map{"country": mmdbtype.Map{"iso_code": mmdbtype.String(isoCode)}}
}

func mmdbRegisteredCountry(isoCode string) mmdbtype.Map {
	return mmdbtype.Map{"registered_country": mmdbtype.Map{"iso_code": mmdbtype.String(isoCode)}}
}

func mmdbRepresentedCountry(isoCode string) mmdbtype.Map {
	return mmdbtype.Map{"represented_country": mmdbtype.Map{"iso_code": mmdbtype.String(isoCode)}}
}

func mmdbIPInfo(countryCode string) mmdbtype.Map {
	return mmdbtype.Map{"country_code": mmdbtype.String(countryCode)}
}

// assertEntries checks that entries hold exactly the wanted names,
// and that every entry holds exactly the wanted CIDRs.
func assertEntries(t *testing.T, entries map[string]lib.Entry, want map[string][]string) {
	t.Helper()
	container := lib.NewContainer()
	for name, entry := range entries {
		if name != entry.GetName() {
			t.Fatalf("entry %q is stored under the key %q", entry.GetName(), name)
		}
		if err := container.Add(entry); err != nil {
			t.Fatalf("Add(%q) failed: %v", name, err)
		}
	}
	assertContainer(t, container, want)
}
