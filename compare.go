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

	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/maxminddb-golang/v2"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(compareCmd)
}

var compareCmd = &cobra.Command{
	Use:           "compare <first.mmdb> <second.mmdb>",
	Short:         "Compare the record structures of two MMDB files",
	Long:          "Compare all observed record keys and MMDB types, including nested maps and array elements. Values, IP networks, and database metadata are not compared.",
	Args:          cobra.ExactArgs(2),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		first, err := readMMDBSchema(args[0])
		if err != nil {
			return fmt.Errorf("reading %q: %w", args[0], err)
		}
		second, err := readMMDBSchema(args[1])
		if err != nil {
			return fmt.Errorf("reading %q: %w", args[1], err)
		}
		out := cmd.OutOrStdout()
		if maps.Equal(first, second) {
			_, err := fmt.Fprintln(out, "MMDB record structures are identical.")
			return err
		}

		w := bufio.NewWriter(out)
		fmt.Fprintf(w, "--- %s\n+++ %s\n", args[0], args[1])
		first.writeOnly(w, second, "-")
		second.writeOnly(w, first, "+")
		if err := w.Flush(); err != nil {
			return err
		}
		return errors.New("MMDB record structures differ")
	},
}

// A schema is the union of (path, MMDB type) pairs across all records.
// Quoted map keys cannot collide with array steps, which have no index.
type mmdbSchema map[string]struct{}

func (s mmdbSchema) observe(path string, value mmdbtype.DataType) {
	kind := strings.ToLower(reflect.Indirect(reflect.ValueOf(value)).Type().Name())
	switch v := value.(type) {
	case mmdbtype.Map:
		for k, child := range v {
			s.observe(path+"["+strconv.Quote(string(k))+"]", child)
		}
	case mmdbtype.Slice:
		kind = "array"
		for _, child := range v {
			s.observe(path+"[]", child)
		}
	}
	s[path+": "+kind] = struct{}{}
}

func (s mmdbSchema) writeOnly(w io.Writer, other mmdbSchema, prefix string) {
	var only []string
	for entry := range s {
		if _, ok := other[entry]; !ok {
			only = append(only, entry)
		}
	}
	slices.Sort(only)
	for _, entry := range only {
		fmt.Fprintln(w, prefix, entry)
	}
}

func readMMDBSchema(path string) (mmdbSchema, error) {
	db, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	// Validate the data before using the type-preserving custom unmarshaler.
	if err := db.Verify(); err != nil {
		return nil, err
	}

	schema := make(mmdbSchema)
	seen := make(map[uintptr]struct{})
	for record := range db.Networks() {
		if err := record.Err(); err != nil {
			return nil, err
		}
		if _, ok := seen[record.Offset()]; ok {
			continue
		}
		// Decoding into any would widen uint16 and uint32 fields to uint64.
		var value mmdbtype.Unmarshaler
		if err := record.Decode(&value); err != nil {
			return nil, err
		}
		schema.observe("$", value.Result())
		seen[record.Offset()] = struct{}{}
	}
	return schema, nil
}
