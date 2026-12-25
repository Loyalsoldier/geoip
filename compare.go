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
	Use:     "compare <first> [second]",
	Aliases: []string{"cmp"},
	Short:   "Compare the record structures of two MMDB files",
	Long: `Compare the record structures of two MMDB files.

Each input is a local file path or an HTTP(S) URL. Every distinct record is
scanned, so keys that occur only in some records or array elements are found.
Values, array lengths, IP networks, and database metadata are not compared.

A structure is a sorted list of paths with the MMDB type observed at each, such
as '$["subdivisions"][]["iso_code"]: string'. '$' is the record itself,
'["key"]' is a map key, and '[]' is any element of an array.

If the structures are identical, print a confirmation and exit with status 0.
Otherwise print the differences and exit with a nonzero status: "-" marks an
entry found only in the first input, "+" one found only in the second.
With --full, the second input is optional.`,
	Example: `  # Compare a local file with a remote one
  geoip compare old.mmdb https://example.com/new.mmdb

  # Print the complete structure of a single file
  geoip compare --full Country.mmdb

  # Ignore localized names when comparing
  geoip compare -x '$["country"]["names"]' -x '$["subdivisions"][]["names"]' old.mmdb new.mmdb`,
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
			canonical, err := canonicalSchemaPath(path)
			if err != nil {
				return err
			}
			excluded[canonical] = struct{}{}
		}
		first, err := readMMDBSchema(args[0], excluded)
		if err != nil {
			return fmt.Errorf("failed to read %q: %w", args[0], err)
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
			return fmt.Errorf("failed to read %q: %w", args[1], err)
		}
		full, _ := cmd.Flags().GetBool("full")
		identical := maps.Equal(first, second)
		if identical && !full {
			_, err := fmt.Fprintln(out, "MMDB record structures are identical")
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

// mmdbSchema is the set of "path: type" entries observed across all records.
// Quoted map keys cannot collide with array steps, which have no index.
type mmdbSchema map[string]struct{}

// maxSchemaBytes limits the total length of the entries collected from one
// input. The reader's limits bound a record but not the paths built from it:
// a long key above a wide map is repeated in the path of every entry below it.
const maxSchemaBytes = 64 << 20

var errSchemaTooLarge = fmt.Errorf("record structure exceeds %d MiB of paths", maxSchemaBytes>>20)

// observe records the type of value at path, then descends into map entries
// and array elements. An excluded path is skipped along with its descendants.
// Each new entry is charged to budget, which starts at maxSchemaBytes.
func (s mmdbSchema) observe(path string, value mmdbtype.DataType, excluded map[string]struct{}, budget *int) error {
	if _, skip := excluded[path]; skip {
		return nil
	}
	kind := strings.ToLower(reflect.Indirect(reflect.ValueOf(value)).Type().Name())
	switch v := value.(type) {
	case mmdbtype.Map:
		for k, child := range v {
			if err := s.observe(path+"["+strconv.Quote(string(k))+"]", child, excluded, budget); err != nil {
				return err
			}
		}
	case mmdbtype.Slice:
		kind = "array"
		for _, child := range v {
			if err := s.observe(path+"[]", child, excluded, budget); err != nil {
				return err
			}
		}
	}
	entry := path + ": " + kind
	if _, seen := s[entry]; !seen {
		if *budget -= len(entry); *budget < 0 {
			return errSchemaTooLarge
		}
		s[entry] = struct{}{}
	}
	return nil
}

// canonicalSchemaPath validates a path given to --exclude and returns it as
// observe writes it. A malformed path could never match, so the exclusion
// would silently have no effect; shells that strip the inner double quotes
// make that an easy mistake.
func canonicalSchemaPath(path string) (string, error) {
	invalid := fmt.Errorf(`invalid --exclude path %q: expected $ followed by ["key"] or [] steps, such as $["country"]["names"]`, path)
	rest, ok := strings.CutPrefix(path, "$")
	if !ok {
		return "", invalid
	}
	canonical := "$"
	for rest != "" {
		if after, ok := strings.CutPrefix(rest, "[]"); ok {
			canonical, rest = canonical+"[]", after
			continue
		}
		if !strings.HasPrefix(rest, `["`) {
			return "", invalid
		}
		quoted, err := strconv.QuotedPrefix(rest[1:])
		if err != nil || !strings.HasPrefix(rest[1+len(quoted):], "]") {
			return "", invalid
		}
		key, _ := strconv.Unquote(quoted)
		canonical += "[" + strconv.Quote(key) + "]"
		rest = rest[len(quoted)+2:]
	}
	return canonical, nil
}

// writeSchemaDiff prints entries found only in first with "-" and entries
// found only in second with "+", each group sorted, removals first. With full,
// entries found in both are printed without a prefix and the changes are
// placed between them in sorted order.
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

// openMMDB opens a local file, or downloads an HTTP(S) URL into memory.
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

// readMMDBSchema collects the schema of every record reachable from the search
// tree. Networks that share a data record are decoded only once. The reader
// walks tree paths rather than nodes, so a crafted tree that reuses nodes can
// still take exponential time to traverse.
func readMMDBSchema(source string, excluded map[string]struct{}) (mmdbSchema, error) {
	db, err := openMMDB(source)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	schema := make(mmdbSchema)
	budget := maxSchemaBytes
	seen := make(map[uintptr]struct{})
	for record := range db.Networks() {
		if err := record.Err(); err != nil {
			return nil, err
		}
		if _, ok := seen[record.Offset()]; ok {
			continue
		}
		value, err := decodeMMDBRecord(record)
		if err == nil {
			err = schema.observe("$", value, excluded, &budget)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to decode %s: %w", record.Prefix(), err)
		}
		seen[record.Offset()] = struct{}{}
	}
	return schema, nil
}

// decodeMMDBRecord returns a record with its exact MMDB types.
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
