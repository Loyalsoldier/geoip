package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/maxminddb-golang/v2"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(compareCmd)
	compareCmd.Flags().StringArrayP("exclude", "x", nil, `Exclude a schema path and its descendants, e.g. '$["country"]["names"]' (repeatable)`)
	compareCmd.Flags().BoolP("full", "f", false, "Print the complete structure of one input, or include unchanged entries in a two-input diff")
}

var compareCmd = &cobra.Command{
	Use:   "compare <first> [second]",
	Short: "Compare the record structures of two MMDB files",
	Long: `Each input can be a local MMDB file or an HTTP(S) URL.
Compare all observed record keys and MMDB types, including nested maps and array
elements. Values, IP networks, and database metadata are not compared. If the
structures differ, print the differences and exit with a nonzero status.
With --full, the second input is optional.`,
	Args: func(cmd *cobra.Command, args []string) error {
		if full, _ := cmd.Flags().GetBool("full"); full {
			return cobra.RangeArgs(1, 2)(cmd, args)
		}
		return cobra.ExactArgs(2)(cmd, args)
	},
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		paths, _ := cmd.Flags().GetStringArray("exclude")
		excluded := make(map[string]struct{}, len(paths))
		for _, path := range paths {
			excluded[path] = struct{}{}
		}
		first, err := readMMDBSchema(args[0], excluded)
		if err != nil {
			return fmt.Errorf("reading %q: %w", args[0], err)
		}
		out := cmd.OutOrStdout()
		w := bufio.NewWriter(out)
		if len(args) == 1 {
			for _, entry := range slices.Sorted(maps.Keys(first)) {
				fmt.Fprintln(w, entry)
			}
			return w.Flush()
		}
		second, err := readMMDBSchema(args[1], excluded)
		if err != nil {
			return fmt.Errorf("reading %q: %w", args[1], err)
		}
		full, _ := cmd.Flags().GetBool("full")
		identical := maps.Equal(first, second)
		if identical && !full {
			_, err := fmt.Fprintln(out, "MMDB record structures are identical.")
			return err
		}

		fmt.Fprintf(w, "--- %s\n+++ %s\n", args[0], args[1])
		writeSchemaDiff(w, first, second, full)
		if err := w.Flush(); err != nil {
			return err
		}
		if !identical {
			return errors.New("MMDB record structures differ")
		}
		return nil
	},
}

// A schema is the union of (path, MMDB type) pairs across all records.
// Quoted map keys cannot collide with array steps, which have no index.
type mmdbSchema map[string]struct{}

func (s mmdbSchema) observe(path string, value mmdbtype.DataType, excluded map[string]struct{}) {
	if _, skip := excluded[path]; skip {
		return
	}
	kind := strings.ToLower(reflect.Indirect(reflect.ValueOf(value)).Type().Name())
	switch v := value.(type) {
	case mmdbtype.Map:
		for k, child := range v {
			s.observe(path+"["+strconv.Quote(string(k))+"]", child, excluded)
		}
	case mmdbtype.Slice:
		kind = "array"
		for _, child := range v {
			s.observe(path+"[]", child, excluded)
		}
	}
	s[path+": "+kind] = struct{}{}
}

func writeSchemaDiff(w io.Writer, first, second mmdbSchema, full bool) {
	right := slices.Sorted(maps.Keys(second))
	for _, entry := range slices.Sorted(maps.Keys(first)) {
		if _, shared := second[entry]; !shared {
			fmt.Fprintln(w, "-", entry)
		} else if full {
			// Shared entries occur in the same order on both sides. Emit
			// additions up to this common line, after any preceding removals.
			for right[0] != entry {
				fmt.Fprintln(w, "+", right[0])
				right = right[1:]
			}
			fmt.Fprintln(w, entry)
			right = right[1:]
		}
	}
	for _, entry := range right {
		if _, shared := first[entry]; !shared {
			fmt.Fprintln(w, "+", entry)
		}
	}
}

func openMMDB(source string) (*maxminddb.Reader, error) {
	lower := strings.ToLower(source)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		data, err := lib.GetRemoteURLContent(source)
		if err != nil {
			return nil, err
		}
		return maxminddb.OpenBytes(data)
	}
	return maxminddb.Open(source)
}

func readMMDBSchema(source string, excluded map[string]struct{}) (mmdbSchema, error) {
	db, err := openMMDB(source)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	schema := make(mmdbSchema)
	seen := make(map[uintptr]struct{})
	for record := range db.Networks() {
		if err := record.Err(); err != nil {
			return nil, err
		}
		if _, ok := seen[record.Offset()]; ok {
			continue
		}
		value, err := decodeMMDBRecord(record)
		if err != nil {
			return nil, fmt.Errorf("decoding %s: %w", record.Prefix(), err)
		}
		schema.observe("$", value, excluded)
		seen[record.Offset()] = struct{}{}
	}
	return schema, nil
}

func decodeMMDBRecord(record maxminddb.Result) (mmdbtype.DataType, error) {
	// Validate this record with the reader's depth and expansion limits before
	// custom decoding. A full db.Verify() would also require optional metadata.
	if err := record.Decode(new(any)); err != nil {
		return nil, err
	}
	// Decoding into any widens uint16 and uint32 fields to uint64. Recover
	// their MMDB types rather than comparing those normalized Go values.
	var value mmdbtype.Unmarshaler
	err := record.Decode(&value)
	return value.Result(), err
}
