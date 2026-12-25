package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/spf13/cobra"
)

type testRecord struct {
	network string
	value   mmdbtype.DataType
}

func writeTestMMDB(t *testing.T, name string, ipVersion int, records ...testRecord) string {
	t.Helper()
	tree, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            name,
		IPVersion:               ipVersion,
		IncludeReservedNetworks: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		_, network, err := net.ParseCIDR(r.network)
		if err != nil {
			t.Fatal(err)
		}
		if err := tree.Insert(network, r.value); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := tree.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name+".mmdb")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadMMDBSchema(t *testing.T) {
	// Non-map records are valid. Bytes and uint128 are scalars, not arrays
	// of bytes or the implementation details of a Go big.Int.
	scalars := mmdbtype.Slice{
		mmdbtype.Bool(false), mmdbtype.Bytes{}, mmdbtype.String(""),
		mmdbtype.Float32(1), mmdbtype.Float64(1), mmdbtype.Int32(-1),
		mmdbtype.Uint16(1), mmdbtype.Uint32(1), mmdbtype.Uint64(1),
		(*mmdbtype.Uint128)(big.NewInt(1)),
	}
	path := writeTestMMDB(t, "types", 6,
		testRecord{"192.0.2.0/24", scalars},
		testRecord{"198.51.100.0/24", scalars}, // shared record offset
		testRecord{"2001:db8::/32", mmdbtype.Map{"": mmdbtype.Map{}, "[]": mmdbtype.Slice{}}},
		testRecord{"3000::/16", mmdbtype.String("")},
	)
	got, err := readMMDBSchema(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"$: array", "$: map", "$: string", `$[""]: map`, `$["[]"]: array`,
		"$[]: bool", "$[]: bytes", "$[]: float32", "$[]: float64", "$[]: int32",
		"$[]: string", "$[]: uint128", "$[]: uint16", "$[]: uint32", "$[]: uint64",
	}
	if entries := slices.Sorted(maps.Keys(got)); !slices.Equal(entries, want) {
		t.Errorf("schema:\n%q\nwant:\n%q", entries, want)
	}
}

func TestCompareIgnoresValuesAndRecordBoundaries(t *testing.T) {
	first := writeTestMMDB(t, "old", 4,
		testRecord{"192.0.2.0/25", mmdbtype.Map{
			"tags": mmdbtype.Slice{mmdbtype.Map{"name": mmdbtype.String("A")}, mmdbtype.Bool(true)},
		}},
		testRecord{"192.0.2.128/25", mmdbtype.Map{
			"tags": mmdbtype.Slice{mmdbtype.Map{"id": mmdbtype.Uint32(1)}},
			"late": mmdbtype.String(""),
		}},
	)
	second := writeTestMMDB(t, "new", 6,
		testRecord{"2001:db8::/32", mmdbtype.Map{
			"late": mmdbtype.String("present"),
			"tags": mmdbtype.Slice{
				mmdbtype.Bool(false), mmdbtype.Bool(true),
				mmdbtype.Map{"id": mmdbtype.Uint32(42), "name": mmdbtype.String("B")},
			},
		}},
	)
	res := runMain(t, "", "compare", first, second)
	if res.exitCode != 0 || res.stdout != "MMDB record structures are identical\n" || res.stderr != "" {
		t.Errorf("unexpected compare result: %+v", res)
	}
}

func TestCompareRemoteSources(t *testing.T) {
	local := writeTestMMDB(t, "Country", 4, testRecord{"192.0.2.0/24", mmdbtype.String("GB")})
	empty := writeTestMMDB(t, "empty", 4)
	writeFile(t, filepath.Dir(local), "bad.mmdb", "not an MMDB")
	files := http.FileServer(http.Dir(filepath.Dir(local)))
	plain := httptest.NewServer(files)
	t.Cleanup(plain.Close)
	secure := httptest.NewTLSServer(files)
	t.Cleanup(secure.Close)

	// Trust the test server's certificate for the http.Get used by GetRemoteURLContent.
	oldClient := http.DefaultClient
	http.DefaultClient = secure.Client()
	t.Cleanup(func() { http.DefaultClient = oldClient })

	httpURL := "HTTP" + strings.TrimPrefix(plain.URL, "http") + "/Country.mmdb?version=1"
	httpsURL := secure.URL + "/Country.mmdb"
	const identical = "MMDB record structures are identical\n"
	for _, tc := range []struct {
		name, first, second, wantOutput, wantErr string
	}{
		{"HTTP and local", httpURL, local, identical, ""},
		{"local and HTTPS", local, httpsURL, identical, ""},
		{"two URLs", httpsURL, httpURL, identical, ""},
		{"different structures", empty, httpsURL, "--- " + empty + "\n+++ " + httpsURL + "\n+ $: string\n", "structures differ"},
		{"HTTP error", plain.URL + "/missing.mmdb", local, "", "404 Not Found"},
		{"invalid remote content", local, secure.URL + "/bad.mmdb", "", "invalid MaxMind DB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetOut(&out)
			err := compareCmd.RunE(cmd, []string{tc.first, tc.second})
			if (err == nil) != (tc.wantErr == "") || (err != nil && !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("error = %v, want %q", err, tc.wantErr)
			}
			if got := out.String(); got != tc.wantOutput {
				t.Errorf("output = %q, want %q", got, tc.wantOutput)
			}
		})
	}
}

func TestCompareReportsDifferences(t *testing.T) {
	first := writeTestMMDB(t, "first", 4,
		testRecord{"192.0.2.0/24", mmdbtype.Map{
			"a.b": mmdbtype.String("literal key"),
			"id":  mmdbtype.Uint16(1),
		}},
		testRecord{"198.51.100.0/24", mmdbtype.Map{
			"rows": mmdbtype.Slice{mmdbtype.Slice{mmdbtype.Map{}, mmdbtype.Map{"rare": mmdbtype.Bool(true)}}},
		}},
	)
	second := writeTestMMDB(t, "second", 4,
		testRecord{"192.0.2.0/24", mmdbtype.Map{
			"a":     mmdbtype.Map{"b": mmdbtype.String("nested key")},
			"id":    mmdbtype.Uint32(1),
			"odd\n": mmdbtype.String("escaped key"),
			"rows":  mmdbtype.Slice{mmdbtype.Slice{mmdbtype.Map{}}},
		}},
	)
	res := runMain(t, "", "compare", first, second)
	want := fmt.Sprintf("--- %s\n+++ %s\n", first, second) + `- $["a.b"]: string
- $["id"]: uint16
- $["rows"][][]["rare"]: bool
+ $["a"]: map
+ $["a"]["b"]: string
+ $["id"]: uint32
+ $["odd\n"]: string
`
	// The diff is the only output: a difference is neither a usage error nor
	// reported twice.
	if res.exitCode != 1 || res.stdout != want ||
		!strings.HasSuffix(res.stderr, " MMDB record structures differ\n") || strings.Count(res.stderr, "\n") != 1 {
		t.Errorf("unexpected compare result: %+v\nwant diff:\n%s", res, want)
	}
}

func TestCompareEmptyDatabases(t *testing.T) {
	empty := writeTestMMDB(t, "empty", 4)
	withEmptyMap := writeTestMMDB(t, "map", 4, testRecord{"192.0.2.0/24", mmdbtype.Map{}})
	if res := runMain(t, "", "compare", empty, empty); res.exitCode != 0 {
		t.Errorf("two empty schemas should match: %+v", res)
	}
	if res := runMain(t, "", "compare", empty, withEmptyMap); res.exitCode != 1 || !strings.Contains(res.stdout, "+ $: map\n") {
		t.Errorf("no records should differ from an empty map record: %+v", res)
	}
}

func TestCompareFullAndExclude(t *testing.T) {
	left := writeTestMMDB(t, "left", 4,
		testRecord{"192.0.2.0/24", mmdbtype.Map{"code": mmdbtype.Uint32(1), "rows": mmdbtype.Slice{}}},
		testRecord{"198.51.100.0/24", mmdbtype.Map{
			"code": mmdbtype.String("GB"), "rows.extra": mmdbtype.Bool(true),
			"rows": mmdbtype.Slice{mmdbtype.Map{"x,y": mmdbtype.Int32(1)}},
		}},
	)
	right := writeTestMMDB(t, "right", 4,
		testRecord{"192.0.2.0/24", mmdbtype.Map{"code": mmdbtype.Uint16(1)}},
		testRecord{"198.51.100.0/24", mmdbtype.Map{
			"code": mmdbtype.String("US"), "rows.extra": mmdbtype.Bool(false),
			"rows": mmdbtype.Slice{mmdbtype.Map{"x,y": mmdbtype.Map{"new": mmdbtype.String("value")}}},
		}},
	)
	const (
		root    = "$: map\n"
		code    = `$["code"]: string` + "\n"
		oldType = `$["code"]: uint32` + "\n"
		newType = `$["code"]: uint16` + "\n"
		rows    = `$["rows"]: array` + "\n" + `$["rows"][]: map` + "\n"
		field   = `$["rows"][]["x,y"]`
		sibling = `$["rows.extra"]: bool` + "\n"
		listing = root + code + oldType + rows + field + ": int32\n" + sibling
	)
	header := fmt.Sprintf("--- %s\n+++ %s\n", left, right)
	for _, tc := range []struct {
		name string
		args []string
		want string
		exit int
	}{
		{"list one", []string{"--full", left}, listing, 0},
		{"list identical", []string{"-f", left, left}, fmt.Sprintf("--- %s\n+++ %s\n", left, left) + listing, 0},
		{"full diff", []string{"--full", left, right}, header + root + code + "- " + oldType + "+ " + newType + rows +
			"- " + field + ": int32\n+ " + field + ": map\n+ " + field + `["new"]: string` + "\n" + sibling, 1},
		{"exclude subtree", []string{"--full", "-x", field, left, right}, header + root + code + "- " + oldType + "+ " + newType + rows + sibling, 1},
		{"exclude escaped key", []string{"--full", "-x", `$["rows"][]["x\u002cy"]`, left, right}, header + root + code + "- " + oldType + "+ " + newType + rows + sibling, 1},
		{"repeat exclusions", []string{"--exclude", `$["code"]`, "--exclude", field, left, right}, "MMDB record structures are identical\n", 0},
		{"exclude array elements", []string{"--full", "-x", `$["rows"][]`, left}, root + code + oldType + `$["rows"]: array` + "\n" + sibling, 0},
		{"exclude exact path", []string{"--full", "-x", `$["rows"]`, "-x", `$["absent"]`, left}, root + code + oldType + sibling, 0},
		{"exclude root", []string{"--full", "-x", "$", left}, "", 0},
		{"exclude root on both sides", []string{"--full", "-x", "$", left, right}, header, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := runMain(t, "", append([]string{"compare"}, tc.args...)...)
			if res.exitCode != tc.exit || res.stdout != tc.want {
				t.Errorf("exit %d, want %d; stderr: %s\nstdout:\n%swant:\n%s", res.exitCode, tc.exit, res.stderr, res.stdout, tc.want)
			}
		})
	}
}

func TestCanonicalSchemaPath(t *testing.T) {
	for path, want := range map[string]string{
		"$":                        "$",
		"$[]":                      "$[]",
		`$["a]b"][]["c\"d"][][]`:   `$["a]b"][]["c\"d"][][]`,
		`$["caf\u00e9"]["\x41\t"]`: `$["café"]["A\t"]`,
		// Malformed paths, including what remains after a shell strips the quotes.
		"": "", "rows": "", "$.rows": "", "$[rows]": "", "$[0]": "", "$['rows']": "", "$[`rows`]": "", "$[": "", `$["`: "",
		`$["rows"`: "", `$["rows"]x`: "", `$["rows"] []`: "", `$["rows"]: array`: "", `$["bad\q"]`: "",
	} {
		got, err := canonicalSchemaPath(path)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("canonicalSchemaPath(%q) = %q, %v; want %q", path, got, err, want)
		}
	}
}

func TestReadMMDBSchemaRejectsOversizedRecords(t *testing.T) {
	elements := make(mmdbtype.Slice, 40000)
	for i := range elements {
		elements[i] = mmdbtype.Bool(true)
	}
	entries := make(mmdbtype.Map, 2000)
	for i := range 2000 {
		entries[mmdbtype.String(fmt.Sprint(i))] = mmdbtype.Bool(true)
	}
	for _, tc := range []struct {
		name     string
		record   mmdbtype.DataType
		tooLarge bool
	}{
		// More array elements than the reader decodes for a single record.
		{"reader limit", elements, false},
		// Within the reader's limits, but 2,000 paths each repeat the 64 KiB key.
		{"repeated long key", mmdbtype.Slice{mmdbtype.Map{mmdbtype.String(strings.Repeat("k", 64<<10)): entries}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTestMMDB(t, "oversized", 4, testRecord{"192.0.2.0/24", tc.record})
			_, err := readMMDBSchema(path, nil)
			if err == nil || !strings.Contains(err.Error(), "failed to decode 192.0.2.0/24") || errors.Is(err, errSchemaTooLarge) != tc.tooLarge {
				t.Errorf("readMMDBSchema error = %v, want structure too large: %t", err, tc.tooLarge)
			}
		})
	}
}

func TestCompareErrors(t *testing.T) {
	valid := writeTestMMDB(t, "valid", 4, testRecord{"192.0.2.0/24", mmdbtype.String("data")})
	missing := filepath.Join(t.TempDir(), "missing.mmdb")
	invalid := writeFile(t, t.TempDir(), "invalid.mmdb", "not a database")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no arguments", nil, "accepts 2 arg(s)"},
		{"one argument", []string{valid}, "accepts 2 arg(s)"},
		{"too many arguments", []string{valid, valid, valid}, "accepts 2 arg(s)"},
		{"full without input", []string{"--full"}, "accepts between 1 and 2 arg(s)"},
		{"full with extra input", []string{"--full", valid, valid, valid}, "accepts between 1 and 2 arg(s)"},
		{"malformed exclusion", []string{"-x", "$[rows]", missing, valid}, `invalid --exclude path "$[rows]"`},
		{"missing first file", []string{missing, valid}, missing},
		{"invalid second file", []string{valid, invalid}, "invalid MaxMind DB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := runMain(t, "", append([]string{"compare"}, tc.args...)...)
			if res.exitCode != 1 || res.stdout != "" || !strings.Contains(res.stderr, tc.want) {
				t.Errorf("unexpected compare result: %+v", res)
			}
		})
	}
}

func TestCompareRejectsDamagedRecords(t *testing.T) {
	const payload = "unique record payload"
	valid := writeTestMMDB(t, "source", 4, testRecord{"192.0.2.0/24", mmdbtype.String(payload)})
	data, err := os.ReadFile(valid)
	if err != nil {
		t.Fatal(err)
	}
	before, after, ok := bytes.Cut(data, []byte(payload))
	if !ok || len(before) == 0 {
		t.Fatal("missing fixture record")
	}
	// Leave the tree and metadata intact. Removing the string payload leaves
	// an undecodable record; removing its header too leaves a dangling tree
	// pointer, which fails before anything is decoded.
	for _, tc := range []struct {
		name       string
		headerTrim int
		decoded    bool
	}{
		{"truncated record", 0, true},
		{"missing record", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			damaged := slices.Concat(before[:len(before)-tc.headerTrim], after)
			path := writeFile(t, t.TempDir(), "damaged.mmdb", string(damaged))
			// The file still opens, so the failure comes from its record.
			db, err := openMMDB(path)
			if err != nil {
				t.Fatal(err)
			}
			db.Close()
			res := runMain(t, "", "compare", valid, path)
			if res.exitCode != 1 || res.stdout != "" || !strings.Contains(res.stderr, "damaged.mmdb") ||
				strings.Contains(res.stderr, "failed to decode 192.0.2.0/24") != tc.decoded {
				t.Errorf("unexpected compare result: %+v", res)
			}
		})
	}
}

func TestCompareWriteError(t *testing.T) {
	left := writeTestMMDB(t, "left", 4)
	right := writeTestMMDB(t, "right", 4, testRecord{"192.0.2.0/24", mmdbtype.String("test")})
	cmd := &cobra.Command{}
	reader, out := io.Pipe()
	reader.Close()
	defer out.Close()
	cmd.SetOut(out)
	for _, second := range []string{left, right} {
		if err := compareCmd.RunE(cmd, []string{left, second}); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("writing report: got %v, want closed pipe error", err)
		}
	}
	if err := compareCmd.RunE(cmd, []string{right}); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("writing full structure: got %v, want closed pipe error", err)
	}
}
