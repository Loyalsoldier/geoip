package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/oschwald/maxminddb-golang/v2"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(compareCmd)
}

var compareCmd = &cobra.Command{
	Use:     "compare <mmdb_file_1> <mmdb_file_2>",
	Aliases: []string{"c", "cmp"},
	Short:   "Compare the complete record structures of two MaxMind MMDB files",
	Long: "Compare the complete record structures of two MaxMind MMDB files.\n" +
		"All records of each file are scanned to collect every key path with its data type,\n" +
		"so keys absent from some records are still found. The command fails if structures differ.",
	Args:          cobra.ExactArgs(2),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		return compareMMDBFiles(cmd.OutOrStdout(), args[0], args[1])
	},
}

// errStructureMismatch is returned when two MMDB structures are different.
var errStructureMismatch = errors.New("structures of the two MMDB files are different")

// mmdbStructure maps a key path (e.g. "country.names.en", "subdivisions.[].iso_code")
// to the set of data types found at that path.
type mmdbStructure map[string]map[string]struct{}

func (s mmdbStructure) add(path, typ string) {
	if s[path] == nil {
		s[path] = make(map[string]struct{})
	}
	s[path][typ] = struct{}{}
}

func (s mmdbStructure) types(path string) string {
	return strings.Join(slices.Sorted(maps.Keys(s[path])), "|")
}

// structureDiff describes the differences between two structures.
type structureDiff struct {
	OnlyInFirst    []string
	OnlyInSecond   []string
	TypeMismatches []string
}

func (d structureDiff) empty() bool {
	return len(d.OnlyInFirst) == 0 && len(d.OnlyInSecond) == 0 && len(d.TypeMismatches) == 0
}

func compareMMDBFiles(w io.Writer, file1, file2 string) error {
	s1, err := extractMMDBStructure(file1)
	if err != nil {
		return err
	}
	s2, err := extractMMDBStructure(file2)
	if err != nil {
		return err
	}

	diff := compareStructures(s1, s2)
	if diff.empty() {
		fmt.Fprintf(w, "Structures of %s and %s are the same (%d key paths)\n", file1, file2, len(s1))
		return nil
	}

	for _, p := range diff.OnlyInFirst {
		fmt.Fprintf(w, "only in %s: %s (%s)\n", file1, p, s1.types(p))
	}
	for _, p := range diff.OnlyInSecond {
		fmt.Fprintf(w, "only in %s: %s (%s)\n", file2, p, s2.types(p))
	}
	for _, p := range diff.TypeMismatches {
		fmt.Fprintf(w, "type mismatch: %s (%s vs %s)\n", p, s1.types(p), s2.types(p))
	}
	return errStructureMismatch
}

// extractMMDBStructure scans every record of an MMDB file and returns the union of their structures.
func extractMMDBStructure(file string) (mmdbStructure, error) {
	reader, err := maxminddb.Open(file)
	if err != nil {
		return nil, fmt.Errorf("failed to open %s: %w", file, err)
	}
	defer reader.Close()

	structure := make(mmdbStructure)
	seen := make(map[uintptr]struct{})
	for result := range reader.Networks() {
		if err := result.Err(); err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", file, err)
		}
		// Many networks share the same record; decode each record only once.
		offset := result.Offset()
		if _, ok := seen[offset]; ok {
			continue
		}
		seen[offset] = struct{}{}

		var record any
		if err := result.Decode(&record); err != nil {
			return nil, fmt.Errorf("failed to decode record of %s in %s: %w", result.Prefix(), file, err)
		}
		walkStructure(structure, "", record)
	}
	return structure, nil
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// walkStructure records the type of v at path, then recurses into maps and slices.
// Elements of slices are recorded under the "[]" path segment.
func walkStructure(s mmdbStructure, path string, v any) {
	switch val := v.(type) {
	case map[string]any:
		if path != "" {
			s.add(path, "map")
		}
		for k, child := range val {
			walkStructure(s, joinPath(path, k), child)
		}
	case []any:
		s.add(path, "array")
		for _, child := range val {
			walkStructure(s, joinPath(path, "[]"), child)
		}
	default:
		s.add(path, fmt.Sprintf("%T", v))
	}
}

func compareStructures(s1, s2 mmdbStructure) structureDiff {
	var diff structureDiff
	for _, p := range slices.Sorted(maps.Keys(s1)) {
		if _, ok := s2[p]; !ok {
			diff.OnlyInFirst = append(diff.OnlyInFirst, p)
		} else if s1.types(p) != s2.types(p) {
			diff.TypeMismatches = append(diff.TypeMismatches, p)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(s2)) {
		if _, ok := s1[p]; !ok {
			diff.OnlyInSecond = append(diff.OnlyInSecond, p)
		}
	}
	return diff
}
