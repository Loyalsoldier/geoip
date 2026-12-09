package singbox

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/sagernet/sing-box/common/srs"
)

func newTestContainer(t *testing.T, data map[string][]string) lib.Container {
	t.Helper()
	c := lib.NewContainer()
	for name, cidrs := range data {
		e := lib.NewEntry(name)
		for _, cidr := range cidrs {
			if err := e.AddPrefix(cidr); err != nil {
				t.Fatalf("AddPrefix(%s): %v", cidr, err)
			}
		}
		if err := c.Add(e); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	return c
}

func TestRegisteredViaConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		wantErr bool
	}{
		{
			name:   "valid input and output",
			config: `{"input":[{"type":"singboxSRS","action":"add","args":{"name":"cn","uri":"cn.srs"}}],"output":[{"type":"singboxSRS","action":"output","args":{"outputDir":"out"}}]}`,
		},
		{
			name:    "invalid input args",
			config:  `{"input":[{"type":"singboxSRS","action":"add","args":{}}]}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			instance, err := lib.NewInstance()
			if err != nil {
				t.Fatal(err)
			}
			err = instance.InitConfigFromBytes([]byte(tt.config))
			if (err != nil) != tt.wantErr {
				t.Fatalf("wantErr %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestNewSRSOut(t *testing.T) {
	tests := []struct {
		name string
		opts []lib.OutputOption
		want *srs_out
	}{
		{
			name: "defaults",
			opts: []lib.OutputOption{nil},
			want: &srs_out{Type: TypeSRSOut, Action: lib.ActionOutput, Description: DescSRSOut, OutputDir: defaultOutputDir},
		},
		{
			name: "empty output dir falls back to default",
			opts: []lib.OutputOption{WithOutputDir("  ")},
			want: &srs_out{Type: TypeSRSOut, Action: lib.ActionOutput, Description: DescSRSOut, OutputDir: defaultOutputDir},
		},
		{
			name: "all options",
			opts: []lib.OutputOption{
				WithOutputDir(" dir "),
				WithOutputWantedList([]string{"cn"}),
				WithOutputExcludedList([]string{"us"}),
				WithOutputOnlyIPType(lib.IPv4),
			},
			want: &srs_out{
				Type: TypeSRSOut, Action: lib.ActionOutput, Description: DescSRSOut, OutputDir: "dir",
				Want: []string{"cn"}, Exclude: []string{"us"}, OnlyIPType: lib.IPv4,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conv, err := NewSRSOut(lib.ActionOutput, tt.opts...)
			if err != nil {
				t.Fatal(err)
			}
			got := conv.(*srs_out)
			if got.Type != tt.want.Type || got.Action != tt.want.Action || got.Description != tt.want.Description ||
				got.OutputDir != tt.want.OutputDir || !slices.Equal(got.Want, tt.want.Want) ||
				!slices.Equal(got.Exclude, tt.want.Exclude) || got.OnlyIPType != tt.want.OnlyIPType {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			if got.GetType() != TypeSRSOut || got.GetAction() != lib.ActionOutput || got.GetDescription() != DescSRSOut {
				t.Fatal("unexpected getter results")
			}
		})
	}
}

func TestNewSRSOutFromBytes(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr bool
		want    *srs_out
	}{
		{name: "empty", data: "", want: &srs_out{OutputDir: defaultOutputDir}},
		{name: "invalid json", data: "{", wantErr: true},
		{
			name: "full",
			data: `{"outputDir":"dir","wantedList":["cn"],"excludedList":["us"],"onlyIPType":"ipv6"}`,
			want: &srs_out{OutputDir: "dir", Want: []string{"cn"}, Exclude: []string{"us"}, OnlyIPType: lib.IPv6},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conv, err := NewSRSOutFromBytes(lib.ActionOutput, []byte(tt.data))
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := conv.(*srs_out)
			if got.OutputDir != tt.want.OutputDir || !slices.Equal(got.Want, tt.want.Want) ||
				!slices.Equal(got.Exclude, tt.want.Exclude) || got.OnlyIPType != tt.want.OnlyIPType {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSRSOut_filterAndSortList(t *testing.T) {
	c := newTestContainer(t, map[string][]string{
		"CN": {"1.0.0.0/24"},
		"US": {"8.8.8.0/24"},
		"JP": {"2.0.0.0/24"},
	})

	tests := []struct {
		name    string
		want    []string
		exclude []string
		expect  []string
	}{
		{name: "all sorted", expect: []string{"CN", "JP", "US"}},
		{name: "exclude", exclude: []string{" us ", ""}, expect: []string{"CN", "JP"}},
		{name: "wanted sorted", want: []string{"us", " cn ", ""}, expect: []string{"CN", "US"}},
		{name: "wanted includes missing", want: []string{"xx"}, expect: []string{"XX"}},
		{name: "wanted all excluded", want: []string{"cn"}, exclude: []string{"CN"}, expect: []string{}},
		{name: "wanted only blanks", want: []string{" ", ""}, expect: []string{"CN", "JP", "US"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &srs_out{Want: tt.want, Exclude: tt.exclude}
			got := m.filterAndSortList(c)
			if len(got) != len(tt.expect) || !slices.Equal(got, tt.expect) {
				t.Fatalf("got %v, want %v", got, tt.expect)
			}
		})
	}
}

func TestSRSOut_Output(t *testing.T) {
	data := map[string][]string{
		"CN": {"1.0.0.0/24", "1.0.1.0/24", "2001:db8::/32"},
		"US": {"8.8.8.0/24"},
		"V6": {"2400::/16"},
	}

	tests := []struct {
		name       string
		out        func(dir string) *srs_out
		setup      func(t *testing.T, dir string)
		wantErr    string
		wantErrOp  string
		wantPath   string
		wantFiles  map[string][]string
		wantAbsent []string
	}{
		{
			name: "all entries",
			out:  func(dir string) *srs_out { return &srs_out{OutputDir: dir} },
			wantFiles: map[string][]string{
				"cn.srs": {"1.0.0.0/23", "2001:db8::/32"},
				"us.srs": {"8.8.8.0/24"},
				"v6.srs": {"2400::/16"},
			},
		},
		{
			name:       "wanted list with missing entry",
			out:        func(dir string) *srs_out { return &srs_out{OutputDir: dir, Want: []string{"cn", "missing"}} },
			wantFiles:  map[string][]string{"cn.srs": {"1.0.0.0/23", "2001:db8::/32"}},
			wantAbsent: []string{"us.srs", "v6.srs", "missing.srs"},
		},
		{
			name:      "only ipv4",
			out:       func(dir string) *srs_out { return &srs_out{OutputDir: dir, Want: []string{"cn"}, OnlyIPType: lib.IPv4} },
			wantFiles: map[string][]string{"cn.srs": {"1.0.0.0/23"}},
		},
		{
			name:    "entry without required ip type",
			out:     func(dir string) *srs_out { return &srs_out{OutputDir: dir, Want: []string{"v6"}, OnlyIPType: lib.IPv4} },
			wantErr: "has no prefix",
		},
		{
			name: "output dir is a file",
			out:  func(dir string) *srs_out { return &srs_out{OutputDir: filepath.Join(dir, "file")} },
			setup: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "file"), []byte("x"))
			},
			wantErrOp: "mkdir",
			wantPath:  "file",
		},
		{
			name: "output file path is a directory",
			out:  func(dir string) *srs_out { return &srs_out{OutputDir: dir, Want: []string{"cn"}} },
			setup: func(t *testing.T, dir string) {
				if err := os.MkdirAll(filepath.Join(dir, "cn.srs"), 0755); err != nil {
					t.Fatal(err)
				}
			},
			wantErrOp: "open",
			wantPath:  "cn.srs",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.setup != nil {
				tt.setup(t, dir)
			}
			m := tt.out(dir)
			m.Type, m.Action = TypeSRSOut, lib.ActionOutput
			err := m.Output(newTestContainer(t, data))
			if tt.wantErrOp != "" {
				path := filepath.Join(dir, tt.wantPath)
				if pe, ok := errors.AsType[*os.PathError](err); !ok || pe.Op != tt.wantErrOp || pe.Path != path {
					t.Fatalf("Output() error = %v, want %s error for %s", err, tt.wantErrOp, path)
				}
				return
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			for filename, want := range tt.wantFiles {
				content, err := os.ReadFile(filepath.Join(dir, filename))
				if err != nil {
					t.Fatalf("read %s: %v", filename, err)
				}
				ruleSet, err := srs.Read(bytes.NewReader(content), true)
				if err != nil {
					t.Fatalf("parse %s: %v", filename, err)
				}
				var got []string
				for _, rule := range ruleSet.Options.Rules {
					got = append(got, rule.DefaultOptions.IPCIDR...)
				}
				assertCIDRs(t, got, want)
			}
			for _, filename := range tt.wantAbsent {
				if _, err := os.Stat(filepath.Join(dir, filename)); !os.IsNotExist(err) {
					t.Fatalf("file %s should not exist", filename)
				}
			}
		})
	}
}

// The rule sets are encoded concurrently, while everything else must stay the
// same as generating the files one after another in the order of the list.
func TestSRSOut_OutputOrder(t *testing.T) {
	var logs bytes.Buffer
	writer, flags := log.Writer(), log.Flags()
	log.SetOutput(&logs)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(writer)
		log.SetFlags(flags)
	})

	// Lists of different sizes take different time to be encoded.
	data := make(map[string][]string)
	var names []string
	for i := range 40 {
		name := fmt.Sprintf("L%02d", i)
		names = append(names, name)
		for j := range 1 + (i*37)%200 {
			data[name] = append(data[name], fmt.Sprintf("%d.%d.%d.0/24", 1+i, j, (i*j)%256))
		}
		if i%3 != 0 {
			data[name] = append(data[name], fmt.Sprintf("2001:db8:%x::/48", i))
		}
	}

	t.Run("all lists", func(t *testing.T) {
		logs.Reset()
		dir := t.TempDir()
		s := &srs_out{Type: TypeSRSOut, Action: lib.ActionOutput, OutputDir: dir}
		if err := s.Output(newTestContainer(t, data)); err != nil {
			t.Fatal(err)
		}

		var wantLogs strings.Builder
		for _, name := range names {
			filename := strings.ToLower(name) + ".srs"
			fmt.Fprintf(&wantLogs, "✅ [%s] %s --> %s\n", TypeSRSOut, filename, dir)

			// The file is the same as the one encoded on its own.
			got, err := os.ReadFile(filepath.Join(dir, filename))
			if err != nil {
				t.Fatal(err)
			}
			entry, _ := newTestContainer(t, data).GetEntry(name)
			cidrs, err := entry.MarshalText()
			if err != nil {
				t.Fatal(err)
			}
			if want := buildSRS(t, cidrs...); !bytes.Equal(got, want) {
				t.Fatalf("%s differs from the one encoded on its own", filename)
			}
		}
		if logs.String() != wantLogs.String() {
			t.Fatalf("logs:\n%s\nwant:\n%s", logs.String(), wantLogs.String())
		}
	})

	t.Run("missing lists", func(t *testing.T) {
		logs.Reset()
		dir := t.TempDir()
		s := &srs_out{Type: TypeSRSOut, Action: lib.ActionOutput, OutputDir: dir, Want: []string{"l05", "aa", "l39", "l20", "zz", "l00"}}
		if err := s.Output(newTestContainer(t, data)); err != nil {
			t.Fatal(err)
		}

		want := "❌ entry AA not found\n" +
			fmt.Sprintf("✅ [%s] l00.srs --> %s\n", TypeSRSOut, dir) +
			fmt.Sprintf("✅ [%s] l05.srs --> %s\n", TypeSRSOut, dir) +
			fmt.Sprintf("✅ [%s] l20.srs --> %s\n", TypeSRSOut, dir) +
			fmt.Sprintf("✅ [%s] l39.srs --> %s\n", TypeSRSOut, dir) +
			"❌ entry ZZ not found\n"
		if logs.String() != want {
			t.Fatalf("logs:\n%s\nwant:\n%s", logs.String(), want)
		}
	})

	t.Run("failed list", func(t *testing.T) {
		// L00, L03, L06 and so on have no IPv6 address, so L03 is the first one that fails.
		logs.Reset()
		dir := t.TempDir()
		s := &srs_out{Type: TypeSRSOut, Action: lib.ActionOutput, OutputDir: dir, OnlyIPType: lib.IPv6, Want: []string{"l01", "l02", "l03", "l04", "l05", "missing"}}
		err := s.Output(newTestContainer(t, data))
		if err == nil || !strings.Contains(err.Error(), "entry L03 has no prefix") {
			t.Fatalf("error = %v, want the one of L03", err)
		}

		// The lists before the failed one are written, and nothing is done for the ones after it.
		want := fmt.Sprintf("✅ [%s] l01.srs --> %s\n", TypeSRSOut, dir) +
			fmt.Sprintf("✅ [%s] l02.srs --> %s\n", TypeSRSOut, dir)
		if logs.String() != want {
			t.Fatalf("logs:\n%s\nwant:\n%s", logs.String(), want)
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, file := range files {
			got = append(got, file.Name())
		}
		if !slices.Equal(got, []string{"l01.srs", "l02.srs"}) {
			t.Fatalf("files = %v, want l01.srs and l02.srs", got)
		}
	})

	t.Run("failed to write", func(t *testing.T) {
		// The output directory is a file, so the first list fails to be written.
		logs.Reset()
		dir := filepath.Join(t.TempDir(), "file")
		writeFile(t, dir, []byte("x"))
		s := &srs_out{Type: TypeSRSOut, Action: lib.ActionOutput, OutputDir: dir}
		if err := s.Output(newTestContainer(t, data)); err == nil {
			t.Fatal("expected an error")
		}
		if logs.Len() != 0 {
			t.Fatalf("logs:\n%s\nwant nothing", logs.String())
		}
	})

	t.Run("no list", func(t *testing.T) {
		logs.Reset()
		s := &srs_out{Type: TypeSRSOut, Action: lib.ActionOutput, OutputDir: t.TempDir()}
		if err := s.Output(lib.NewContainer()); err != nil {
			t.Fatal(err)
		}
		if logs.Len() != 0 {
			t.Fatalf("logs:\n%s\nwant nothing", logs.String())
		}
	})
}
