package main

import (
	"bytes"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

type testRecord struct {
	cidr string
	data mmdbtype.DataType
}

// writeTestMMDB writes an MMDB file containing the given records and returns its path.
func writeTestMMDB(t *testing.T, dir, name string, records []testRecord) string {
	t.Helper()
	tree, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            "Test",
		IncludeReservedNetworks: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		_, ipNet, err := net.ParseCIDR(r.cidr)
		if err != nil {
			t.Fatal(err)
		}
		if err := tree.Insert(ipNet, r.data); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := tree.WriteTo(f); err != nil {
		t.Fatal(err)
	}
	return path
}

func countryRecord(iso string, extra mmdbtype.Map) mmdbtype.Map {
	m := mmdbtype.Map{
		"country": mmdbtype.Map{
			"iso_code": mmdbtype.String(iso),
			"names":    mmdbtype.Map{"en": mmdbtype.String(iso)},
		},
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestWalkStructure(t *testing.T) {
	s := make(mmdbStructure)
	walkStructure(s, "", map[string]any{
		"a":    map[string]any{"b": "x", "c": uint64(1)},
		"list": []any{map[string]any{"d": true}, map[string]any{"e": 1.5}},
		"f":    []any{},
	})
	want := map[string]string{
		"a":         "map",
		"a.b":       "string",
		"a.c":       "uint64",
		"list":      "array",
		"list.[]":   "map",
		"list.[].d": "bool",
		"list.[].e": "float64",
		"f":         "array",
	}
	if len(s) != len(want) {
		t.Fatalf("got %d paths %v, want %d", len(s), s, len(want))
	}
	for p, typ := range want {
		if got := s.types(p); got != typ {
			t.Errorf("types(%q) = %q, want %q", p, got, typ)
		}
	}

	// Non-map root record and mixed types at the same path.
	s = make(mmdbStructure)
	walkStructure(s, "", "root")
	walkStructure(s, "", uint32(1))
	if got := s.types(""); got != "string|uint32" {
		t.Errorf("root types = %q", got)
	}
}

func TestCompareStructures(t *testing.T) {
	s1 := mmdbStructure{}
	s1.add("same", "string")
	s1.add("only1", "string")
	s1.add("diff", "string")
	s2 := mmdbStructure{}
	s2.add("same", "string")
	s2.add("only2", "map")
	s2.add("diff", "uint32")

	got := compareStructures(s1, s2)
	want := structureDiff{
		OnlyInFirst:    []string{"only1"},
		OnlyInSecond:   []string{"only2"},
		TypeMismatches: []string{"diff"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("compareStructures = %+v, want %+v", got, want)
	}
	if got.empty() {
		t.Error("diff should not be empty")
	}
	if !compareStructures(s1, s1).empty() {
		t.Error("diff of identical structures should be empty")
	}
}

func TestExtractMMDBStructure(t *testing.T) {
	dir := t.TempDir()
	// Keys absent from some records must still be collected; records sharing
	// data must be handled once.
	shared := countryRecord("CN", nil)
	file := writeTestMMDB(t, dir, "a.mmdb", []testRecord{
		{"1.0.0.0/24", shared},
		{"2.0.0.0/24", shared},
		{"3.0.0.0/24", countryRecord("US", mmdbtype.Map{
			"subdivisions": mmdbtype.Slice{mmdbtype.Map{"iso_code": mmdbtype.String("CA")}},
		})},
		{"2001:db8::/32", countryRecord("JP", mmdbtype.Map{"is_anycast": mmdbtype.Bool(true)})},
	})

	s, err := extractMMDBStructure(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"country", "country.iso_code", "country.names", "country.names.en", "subdivisions", "subdivisions.[]", "subdivisions.[].iso_code", "is_anycast"} {
		if _, ok := s[p]; !ok {
			t.Errorf("missing path %q in %v", p, s)
		}
	}
	if len(s) != 8 {
		t.Errorf("got %d paths, want 8: %v", len(s), s)
	}
}

func TestExtractMMDBStructureErrors(t *testing.T) {
	dir := t.TempDir()

	if _, err := extractMMDBStructure(filepath.Join(dir, "missing.mmdb")); err == nil || !strings.Contains(err.Error(), "failed to open") {
		t.Errorf("missing file: err = %v", err)
	}

	bad := filepath.Join(dir, "bad.mmdb")
	if err := os.WriteFile(bad, []byte("not a mmdb"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := extractMMDBStructure(bad); err == nil || !strings.Contains(err.Error(), "failed to open") {
		t.Errorf("invalid file: err = %v", err)
	}

	// Corrupt the data section so that decoding a record fails.
	good := writeTestMMDB(t, dir, "good.mmdb", []testRecord{
		{"1.0.0.0/24", mmdbtype.Map{"k": mmdbtype.String("v")}},
	})
	raw, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	marker := []byte("\xab\xcd\xefMaxMind.com")
	idx := bytes.Index(raw, marker)
	sep := bytes.Index(raw, make([]byte, 16)) // data section separator
	if idx < 0 || sep < 0 {
		t.Fatal("unexpected mmdb layout")
	}
	corrupt := append([]byte{}, raw...)
	for i := sep + 16; i < idx; i++ {
		corrupt[i] = 0xff
	}
	corruptFile := filepath.Join(dir, "corrupt.mmdb")
	if err := os.WriteFile(corruptFile, corrupt, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := extractMMDBStructure(corruptFile); err == nil || !strings.Contains(err.Error(), "failed to decode") {
		t.Errorf("corrupt data: err = %v", err)
	}

	// Corrupt the search tree so that network traversal fails.
	corrupt = append([]byte{}, raw...)
	for i := 0; i < sep; i++ {
		corrupt[i] = 0xff
	}
	corruptTree := filepath.Join(dir, "corrupt_tree.mmdb")
	if err := os.WriteFile(corruptTree, corrupt, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := extractMMDBStructure(corruptTree); err == nil || !strings.Contains(err.Error(), "failed to read") {
		t.Errorf("corrupt tree: err = %v", err)
	}
}

func TestCompareMMDBFiles(t *testing.T) {
	dir := t.TempDir()
	a := writeTestMMDB(t, dir, "a.mmdb", []testRecord{
		{"1.0.0.0/24", countryRecord("CN", nil)},
		{"2.0.0.0/24", countryRecord("US", mmdbtype.Map{"extra": mmdbtype.Uint32(1)})},
	})
	same := writeTestMMDB(t, dir, "same.mmdb", []testRecord{
		{"8.0.0.0/24", countryRecord("JP", mmdbtype.Map{"extra": mmdbtype.Uint32(2)})},
	})
	diff := writeTestMMDB(t, dir, "diff.mmdb", []testRecord{
		{"1.0.0.0/24", countryRecord("CN", mmdbtype.Map{
			"extra": mmdbtype.String("x"),
			"other": mmdbtype.Bool(false),
		})},
	})
	missing := filepath.Join(dir, "missing.mmdb")

	t.Run("same", func(t *testing.T) {
		var out bytes.Buffer
		if err := compareMMDBFiles(&out, a, same); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "are the same (5 key paths)") {
			t.Errorf("output = %q", out.String())
		}
	})

	t.Run("different", func(t *testing.T) {
		var out bytes.Buffer
		err := compareMMDBFiles(&out, diff, a)
		if !errors.Is(err, errStructureMismatch) {
			t.Fatalf("err = %v", err)
		}
		want := "only in " + diff + ": other (bool)\n" +
			"type mismatch: extra (string vs uint64)\n"
		if out.String() != want {
			t.Errorf("output = %q, want %q", out.String(), want)
		}

		out.Reset()
		_ = compareMMDBFiles(&out, a, diff)
		if !strings.Contains(out.String(), "only in "+diff+": other (bool)") {
			t.Errorf("output = %q", out.String())
		}
	})

	t.Run("open errors", func(t *testing.T) {
		if err := compareMMDBFiles(&bytes.Buffer{}, missing, a); err == nil {
			t.Error("expected error for first file")
		}
		if err := compareMMDBFiles(&bytes.Buffer{}, a, missing); err == nil {
			t.Error("expected error for second file")
		}
	})
}

func TestCompareCommand(t *testing.T) {
	dir := t.TempDir()
	a := writeTestMMDB(t, dir, "a.mmdb", []testRecord{{"1.0.0.0/24", countryRecord("CN", nil)}})
	b := writeTestMMDB(t, dir, "b.mmdb", []testRecord{{"1.0.0.0/24", mmdbtype.Map{"x": mmdbtype.String("y")}}})

	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		compareCmd.SetOut(&out)
		defer compareCmd.SetOut(nil)
		if err := compareCmd.Args(compareCmd, args); err != nil {
			return "", err
		}
		err := compareCmd.RunE(compareCmd, args)
		return out.String(), err
	}

	if out, err := run(a, a); err != nil || !strings.Contains(out, "are the same") {
		t.Errorf("same: out=%q err=%v", out, err)
	}
	if _, err := run(a, b); !errors.Is(err, errStructureMismatch) {
		t.Errorf("different: err=%v", err)
	}
	if _, err := run(a); err == nil {
		t.Error("expected error for wrong arg count")
	}
}
