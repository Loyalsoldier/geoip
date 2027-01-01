package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/Loyalsoldier/geoip/plugin/maxmind"
	"github.com/Loyalsoldier/geoip/plugin/mihomo"
	"github.com/Loyalsoldier/geoip/plugin/plaintext"
	"github.com/Loyalsoldier/geoip/plugin/singbox"
	"github.com/Loyalsoldier/geoip/plugin/special"
	"github.com/Loyalsoldier/geoip/plugin/v2ray"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"go4.org/netipx"
)

const (
	benchLists   = 200
	benchPerList = 250 // per IP family
)

// benchNetwork is a network which belongs to the list of the given index.
type benchNetwork struct {
	list   int
	prefix netip.Prefix
}

// benchNetworks returns deterministic networks interleaved among the lists,
// like the networks of countries in a real database.
func benchNetworks() []benchNetwork {
	total := benchLists * benchPerList
	networks := make([]benchNetwork, 0, total*2)
	for i := range total {
		var a4 [4]byte
		binary.BigEndian.PutUint32(a4[:], 11<<24+uint32(i)<<8)
		networks = append(networks, benchNetwork{i % benchLists, netip.PrefixFrom(netip.AddrFrom4(a4), 24)})
	}
	for i := range total {
		var a16 [16]byte
		binary.BigEndian.PutUint64(a16[:], 0x2400<<48+uint64(i)<<16)
		networks = append(networks, benchNetwork{i % benchLists, netip.PrefixFrom(netip.AddrFrom16(a16), 48)})
	}
	return networks
}

// benchListName returns two-letter names like country codes.
func benchListName(i int) string {
	return string([]byte{'A' + byte(i/26), 'A' + byte(i%26)})
}

func benchContainer(b *testing.B) lib.Container {
	b.Helper()
	entries := make([]lib.Entry, benchLists)
	for i := range entries {
		entries[i] = lib.NewEntry(benchListName(i))
	}
	for _, network := range benchNetworks() {
		if err := entries[network.list].AddPrefix(network.prefix); err != nil {
			b.Fatal(err)
		}
	}
	container := lib.NewContainer()
	for _, entry := range entries {
		if err := container.Add(entry); err != nil {
			b.Fatal(err)
		}
	}
	return container
}

func benchWriteFile(b *testing.B, name string, content []byte) string {
	b.Helper()
	path := filepath.Join(b.TempDir(), name)
	if err := os.WriteFile(path, content, 0644); err != nil {
		b.Fatal(err)
	}
	return path
}

func benchSilence(b *testing.B) {
	b.Helper()
	log.SetOutput(io.Discard)
	b.Cleanup(func() { log.SetOutput(os.Stderr) })
}

func benchCheck[T any](v T, err error) func(b *testing.B) T {
	return func(b *testing.B) T {
		b.Helper()
		if err != nil {
			b.Fatal(err)
		}
		return v
	}
}

// benchCountryRecord has the same schema as the records of GeoLite2-Country.
func benchCountryRecord(list int) mmdbtype.Map {
	names := func(name string) mmdbtype.Map {
		m := mmdbtype.Map{}
		for _, lang := range []string{"de", "en", "es", "fr", "ja", "pt-BR", "ru", "zh-CN"} {
			m[mmdbtype.String(lang)] = mmdbtype.String(name + " in " + lang)
		}
		return m
	}
	country := mmdbtype.Map{
		"geoname_id": mmdbtype.Uint32(1000 + list),
		"iso_code":   mmdbtype.String(benchListName(list)),
		"names":      names(fmt.Sprintf("Country %d", list)),
	}
	return mmdbtype.Map{
		"continent": mmdbtype.Map{
			"code":       mmdbtype.String("AS"),
			"geoname_id": mmdbtype.Uint32(1),
			"names":      names("Continent"),
		},
		"country":            country,
		"registered_country": country,
	}
}

// benchIPInfoRecord has the same schema as the records of IPInfo Lite.
// The records of one country are split further by ASN.
func benchIPInfoRecord(list, asn int) mmdbtype.Map {
	return mmdbtype.Map{
		"as_domain":      mmdbtype.String(fmt.Sprintf("as%d.example", asn)),
		"as_name":        mmdbtype.String(fmt.Sprintf("Autonomous System %d", asn)),
		"asn":            mmdbtype.String(fmt.Sprintf("AS%d", asn)),
		"continent":      mmdbtype.String("Asia"),
		"continent_code": mmdbtype.String("AS"),
		"country":        mmdbtype.String(fmt.Sprintf("Country %d", list)),
		"country_code":   mmdbtype.String(benchListName(list)),
	}
}

func benchMMDBFile(b *testing.B, record func(i int, network benchNetwork) mmdbtype.Map) string {
	b.Helper()
	writer, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType: "Benchmark",
		Description:  map[string]string{"en": "Benchmark"},
		RecordSize:   24,
	})
	if err != nil {
		b.Fatal(err)
	}
	for i, network := range benchNetworks() {
		if err := writer.Insert(netipx.PrefixIPNet(network.prefix), record(i, network)); err != nil {
			b.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := writer.WriteTo(&buf); err != nil {
		b.Fatal(err)
	}
	return benchWriteFile(b, "source.mmdb", buf.Bytes())
}

func benchCountryMMDBFile(b *testing.B) string {
	return benchMMDBFile(b, func(_ int, network benchNetwork) mmdbtype.Map {
		return benchCountryRecord(network.list)
	})
}

func benchIPInfoMMDBFile(b *testing.B) string {
	return benchMMDBFile(b, func(i int, network benchNetwork) mmdbtype.Map {
		return benchIPInfoRecord(network.list, i%(benchLists*50))
	})
}

func benchRunInput(b *testing.B, input lib.InputConverter) {
	b.Helper()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := input.Input(lib.NewContainer()); err != nil {
			b.Fatal(err)
		}
	}
}

func benchRunOutput(b *testing.B, container lib.Container, output lib.OutputConverter) {
	b.Helper()
	benchSilence(b)
	// Build the IP sets outside of the measurement.
	if err := output.Output(container); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := output.Output(container); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkInput(b *testing.B) {
	benchSilence(b)
	container := benchContainer(b)

	b.Run("maxmindMMDB", func(b *testing.B) {
		benchRunInput(b, benchCheck(maxmind.NewGeoLite2CountryMMDBIn(lib.ActionAdd, maxmind.WithURI(benchCountryMMDBFile(b))))(b))
	})
	b.Run("dbipCountryMMDB", func(b *testing.B) {
		benchRunInput(b, benchCheck(maxmind.NewDBIPCountryMMDBIn(lib.ActionAdd, maxmind.WithURI(benchCountryMMDBFile(b))))(b))
	})
	b.Run("ipinfoCountryMMDB", func(b *testing.B) {
		benchRunInput(b, benchCheck(maxmind.NewIPInfoCountryMMDBIn(lib.ActionAdd, maxmind.WithURI(benchIPInfoMMDBFile(b))))(b))
	})

	b.Run("maxmindGeoLite2CountryCSV", func(b *testing.B) {
		country := bytes.NewBufferString("geoname_id,locale_code,continent_code,continent_name,country_iso_code,country_name,is_in_european_union\n")
		for i := range benchLists {
			fmt.Fprintf(country, "%d,en,AS,Asia,%s,Country,0\n", 1000+i, benchListName(i))
		}
		blocks := bytes.NewBufferString("network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast\n")
		for _, network := range benchNetworks() {
			fmt.Fprintf(blocks, "%s,%d,%d,,0,0,\n", network.prefix, 1000+network.list, 1000+network.list)
		}
		args := benchCheck(json.Marshal(map[string]string{
			"country": benchWriteFile(b, "country.csv", country.Bytes()),
			"ipv4":    benchWriteFile(b, "blocks.csv", blocks.Bytes()),
		}))(b)
		benchRunInput(b, benchCheck(maxmind.NewGeoLite2CountryCSVInFromBytes(lib.ActionAdd, args))(b))
	})
	b.Run("maxmindGeoLite2ASNCSV", func(b *testing.B) {
		blocks := bytes.NewBufferString("network,autonomous_system_number,autonomous_system_organization\n")
		for _, network := range benchNetworks() {
			fmt.Fprintf(blocks, "%s,%d,\"Organization\"\n", network.prefix, 1000+network.list)
		}
		args := benchCheck(json.Marshal(map[string]string{
			"ipv4": benchWriteFile(b, "blocks.csv", blocks.Bytes()),
		}))(b)
		benchRunInput(b, benchCheck(maxmind.NewGeoLite2ASNCSVInFromBytes(lib.ActionAdd, args))(b))
	})

	b.Run("v2rayGeoIPDat", func(b *testing.B) {
		dir := b.TempDir()
		output := benchCheck(v2ray.NewGeoIPDatOut(lib.ActionOutput, v2ray.WithOutputDir(dir)))(b)
		if err := output.Output(container); err != nil {
			b.Fatal(err)
		}
		benchRunInput(b, benchCheck(v2ray.NewGeoIPDatIn(lib.ActionAdd, v2ray.WithURI(filepath.Join(dir, "geoip.dat"))))(b))
	})
	b.Run("mihomoMRS", func(b *testing.B) {
		dir := b.TempDir()
		output := benchCheck(mihomo.NewMRSOut(lib.ActionOutput, mihomo.WithOutputDir(dir)))(b)
		if err := output.Output(container); err != nil {
			b.Fatal(err)
		}
		benchRunInput(b, benchCheck(mihomo.NewMRSIn(lib.ActionAdd, mihomo.WithInputDir(dir)))(b))
	})
	b.Run("singboxSRS", func(b *testing.B) {
		dir := b.TempDir()
		output := benchCheck(singbox.NewSRSOut(lib.ActionOutput, singbox.WithOutputDir(dir)))(b)
		if err := output.Output(container); err != nil {
			b.Fatal(err)
		}
		benchRunInput(b, benchCheck(singbox.NewSRSIn(lib.ActionAdd, singbox.WithInputDir(dir)))(b))
	})

	for _, bm := range []struct {
		name   string
		output func(lib.Action, ...lib.OutputOption) (lib.OutputConverter, error)
		input  func(lib.Action, ...lib.InputOption) (lib.InputConverter, error)
	}{
		{"text", plaintext.NewTextOut, plaintext.NewTextIn},
		{"clashRuleSet", plaintext.NewClashRuleSetIPCIDROut, plaintext.NewClashRuleSetIPCIDRIn},
		{"clashRuleSetClassical", plaintext.NewClashRuleSetClassicalOut, plaintext.NewClashRuleSetClassicalIn},
		{"surgeRuleSet", plaintext.NewSurgeRuleSetOut, plaintext.NewSurgeRuleSetIn},
	} {
		b.Run(bm.name, func(b *testing.B) {
			dir := b.TempDir()
			output := benchCheck(bm.output(lib.ActionOutput, plaintext.WithOutputDir(dir)))(b)
			if err := output.Output(container); err != nil {
				b.Fatal(err)
			}
			benchRunInput(b, benchCheck(bm.input(lib.ActionAdd, plaintext.WithInputDir(dir)))(b))
		})
	}
	b.Run("json", func(b *testing.B) {
		cidrs := make([]string, 0)
		for _, network := range benchNetworks() {
			cidrs = append(cidrs, network.prefix.String())
		}
		content := benchCheck(json.Marshal(map[string]any{"cidrs": cidrs}))(b)
		benchRunInput(b, benchCheck(plaintext.NewJSONIn(lib.ActionAdd,
			plaintext.WithNameAndURI("test", benchWriteFile(b, "list.json", content)),
			plaintext.WithJSONPath([]string{"cidrs"}),
		))(b))
	})
	b.Run("stdin", func(b *testing.B) {
		var content bytes.Buffer
		for _, network := range benchNetworks() {
			fmt.Fprintln(&content, network.prefix)
		}
		file := benchCheck(os.Open(benchWriteFile(b, "stdin.txt", content.Bytes())))(b)
		orig := os.Stdin
		os.Stdin = file
		b.Cleanup(func() {
			os.Stdin = orig
			file.Close()
		})
		input := benchCheck(special.NewStdin(lib.ActionAdd, special.WithStdinName("test")))(b)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := file.Seek(0, io.SeekStart); err != nil {
				b.Fatal(err)
			}
			if _, err := input.Input(lib.NewContainer()); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("private", func(b *testing.B) {
		benchRunInput(b, benchCheck(special.NewPrivate(lib.ActionAdd))(b))
	})
}

func BenchmarkOutput(b *testing.B) {
	benchSilence(b)
	container := benchContainer(b)

	b.Run("maxmindMMDB", func(b *testing.B) {
		benchRunOutput(b, container, benchCheck(maxmind.NewGeoLite2CountryMMDBOut(lib.ActionOutput, maxmind.WithOutputDir(b.TempDir())))(b))
	})
	b.Run("maxmindMMDBWithSource", func(b *testing.B) {
		benchRunOutput(b, container, benchCheck(maxmind.NewGeoLite2CountryMMDBOut(lib.ActionOutput,
			maxmind.WithOutputDir(b.TempDir()), maxmind.WithSourceMMDBURI(benchCountryMMDBFile(b))))(b))
	})
	b.Run("dbipCountryMMDBWithSource", func(b *testing.B) {
		benchRunOutput(b, container, benchCheck(maxmind.NewDBIPCountryMMDBOut(lib.ActionOutput,
			maxmind.WithOutputDir(b.TempDir()), maxmind.WithSourceMMDBURI(benchCountryMMDBFile(b))))(b))
	})
	b.Run("ipinfoCountryMMDBWithSource", func(b *testing.B) {
		benchRunOutput(b, container, benchCheck(maxmind.NewIPInfoCountryMMDBOut(lib.ActionOutput,
			maxmind.WithOutputDir(b.TempDir()), maxmind.WithSourceMMDBURI(benchIPInfoMMDBFile(b))))(b))
	})

	b.Run("v2rayGeoIPDat", func(b *testing.B) {
		benchRunOutput(b, container, benchCheck(v2ray.NewGeoIPDatOut(lib.ActionOutput, v2ray.WithOutputDir(b.TempDir())))(b))
	})
	b.Run("mihomoMRS", func(b *testing.B) {
		benchRunOutput(b, container, benchCheck(mihomo.NewMRSOut(lib.ActionOutput, mihomo.WithOutputDir(b.TempDir())))(b))
	})
	b.Run("singboxSRS", func(b *testing.B) {
		benchRunOutput(b, container, benchCheck(singbox.NewSRSOut(lib.ActionOutput, singbox.WithOutputDir(b.TempDir())))(b))
	})

	for _, bm := range []struct {
		name   string
		output func(lib.Action, ...lib.OutputOption) (lib.OutputConverter, error)
	}{
		{"text", plaintext.NewTextOut},
		{"clashRuleSet", plaintext.NewClashRuleSetIPCIDROut},
		{"clashRuleSetClassical", plaintext.NewClashRuleSetClassicalOut},
		{"surgeRuleSet", plaintext.NewSurgeRuleSetOut},
	} {
		b.Run(bm.name, func(b *testing.B) {
			benchRunOutput(b, container, benchCheck(bm.output(lib.ActionOutput, plaintext.WithOutputDir(b.TempDir())))(b))
		})
	}

	b.Run("stdout", func(b *testing.B) {
		file := benchCheck(os.Create(filepath.Join(b.TempDir(), "stdout")))(b)
		output := benchCheck(special.NewStdout(lib.ActionOutput))(b)
		benchSilence(b)

		// The results of the benchmark are also printed to os.Stdout,
		// so only replace it while the converter is running.
		orig := os.Stdout
		b.Cleanup(func() {
			os.Stdout = orig
			file.Close()
		})
		b.ReportAllocs()
		for b.Loop() {
			if _, err := file.Seek(0, io.SeekStart); err != nil {
				b.Fatal(err)
			}
			os.Stdout = file
			err := output.Output(container)
			os.Stdout = orig
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
