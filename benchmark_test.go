package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"go4.org/netipx"
)

// The benchmarks convert generated data shaped like the data of a release: a few very large lists
// and many small ones, whose networks alternate so that they cannot be merged. They only use the
// configuration format, so they can be run against any version of the code. For example:
//
//	go test -run '^$' -bench . -benchmem -count 5 .
const (
	benchLists        = 250
	benchIPv4Prefixes = 120_000
	benchIPv6Prefixes = 60_000
)

type benchNetwork struct {
	prefix netip.Prefix
	list   int
}

type benchData struct {
	dir      string
	networks []benchNetwork
}

func benchListName(list int) string {
	return fmt.Sprintf("L%03d", list)
}

// newBenchData generates the networks and writes them in the format of every input converter.
func newBenchData(b *testing.B) *benchData {
	b.Helper()

	log.SetOutput(io.Discard)
	b.Cleanup(func() { log.SetOutput(os.Stderr) })

	rng := rand.New(rand.NewPCG(1, 2))
	zipf := rand.NewZipf(rng, 1.3, 4, benchLists-1)
	data := &benchData{dir: b.TempDir()}

	generate := func(start string, count, minBits, maxBits int) {
		addr := netip.MustParseAddr(start)
		for range count {
			prefix := netip.PrefixFrom(addr, minBits+rng.IntN(maxBits-minBits+1)).Masked()
			if prefix.Addr().Less(addr) { // the address is inside of the previous network
				prefix = netip.PrefixFrom(addr, maxBits).Masked()
			}
			data.networks = append(data.networks, benchNetwork{prefix: prefix, list: int(zipf.Uint64())})
			addr = netipx.PrefixLastIP(prefix).Next()
		}
	}
	generate("1.0.0.0", benchIPv4Prefixes, 19, 24)
	generate("2400::", benchIPv6Prefixes, 32, 48)

	data.writeCSV(b)
	data.writeMMDB(b)
	data.runOutput(b, data.container(b),
		fmt.Sprintf(`{"type": "text", "action": "output", "args": {"outputDir": %q}}`, data.path("text")),
		fmt.Sprintf(`{"type": "v2rayGeoIPDat", "action": "output", "args": {"outputDir": %q, "outputName": "source.dat"}}`, data.dir),
		fmt.Sprintf(`{"type": "singboxSRS", "action": "output", "args": {"outputDir": %q}}`, data.path("srs")),
		fmt.Sprintf(`{"type": "mihomoMRS", "action": "output", "args": {"outputDir": %q}}`, data.path("mrs")),
	)

	return data
}

func (d *benchData) path(name string) string {
	return filepath.Join(d.dir, name)
}

func (d *benchData) writeCSV(b *testing.B) {
	b.Helper()

	write := func(name string, fill func(w *bufio.Writer)) {
		f, err := os.Create(d.path(name))
		if err != nil {
			b.Fatal(err)
		}
		defer f.Close()

		w := bufio.NewWriter(f)
		fill(w)
		if err := w.Flush(); err != nil {
			b.Fatal(err)
		}
	}

	write("locations.csv", func(w *bufio.Writer) {
		fmt.Fprintln(w, "geoname_id,locale_code,continent_code,continent_name,country_iso_code,country_name,is_in_european_union")
		for list := range benchLists {
			fmt.Fprintf(w, "%d,en,AS,Asia,%s,\"Country %d\",0\n", 1000000+list, benchListName(list), list)
		}
	})

	for _, family := range []struct {
		name string
		is4  bool
	}{{"ipv4", true}, {"ipv6", false}} {
		write("country-"+family.name+".csv", func(w *bufio.Writer) {
			fmt.Fprintln(w, "network,geoname_id,registered_country_geoname_id,represented_country_geoname_id,is_anonymous_proxy,is_satellite_provider,is_anycast")
			for _, network := range d.networks {
				if network.prefix.Addr().Is4() == family.is4 {
					fmt.Fprintf(w, "%s,%d,%d,,0,0,\n", network.prefix, 1000000+network.list, 1000000+network.list)
				}
			}
		})
		write("asn-"+family.name+".csv", func(w *bufio.Writer) {
			fmt.Fprintln(w, "network,autonomous_system_number,autonomous_system_organization")
			for _, network := range d.networks {
				if network.prefix.Addr().Is4() == family.is4 {
					fmt.Fprintf(w, "%s,%d,\"Organization %d\"\n", network.prefix, 1000+network.list, network.list)
				}
			}
		})
	}
}

func (d *benchData) writeMMDB(b *testing.B) {
	b.Helper()

	writer, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            "GeoLite2-Country",
		Description:             map[string]string{"en": "Benchmark data"},
		Languages:               []string{"en"},
		RecordSize:              24,
		IncludeReservedNetworks: true,
	})
	if err != nil {
		b.Fatal(err)
	}

	names := func(name string) mmdbtype.Map {
		m := make(mmdbtype.Map)
		for _, language := range []string{"de", "en", "es", "fr", "ja", "pt-BR", "ru", "zh-CN"} {
			m[mmdbtype.String(language)] = mmdbtype.String(name + " " + language)
		}
		return m
	}
	asia := names("Asia")
	for _, network := range d.networks {
		name := benchListName(network.list)
		country := mmdbtype.Map{
			"geoname_id": mmdbtype.Uint32(1000000 + network.list),
			"iso_code":   mmdbtype.String(name),
			"names":      names(name),
		}
		err := writer.Insert(netipx.PrefixIPNet(network.prefix), mmdbtype.Map{
			"continent": mmdbtype.Map{
				"code":       mmdbtype.String("AS"),
				"geoname_id": mmdbtype.Uint32(6255147),
				"names":      asia,
			},
			"country":            country,
			"registered_country": country,
		})
		if err != nil {
			b.Fatal(err)
		}
	}

	f, err := os.Create(d.path("source.mmdb"))
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()
	if _, err := writer.WriteTo(f); err != nil {
		b.Fatal(err)
	}
}

// container returns a new container with all networks. Its lists are not finalized yet,
// as it is the case when the first output converter of a configuration runs.
func (d *benchData) container(b *testing.B) lib.Container {
	b.Helper()

	entries := make([]lib.Entry, benchLists)
	for list := range entries {
		entries[list] = lib.NewEntry(benchListName(list))
	}
	for _, network := range d.networks {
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

func newBenchInstance(b *testing.B, inputs, outputs []string) lib.Instance {
	b.Helper()

	raw := func(converters []string) []json.RawMessage {
		messages := make([]json.RawMessage, 0, len(converters))
		for _, converter := range converters {
			messages = append(messages, json.RawMessage(converter))
		}
		return messages
	}
	config, err := json.Marshal(map[string]any{"input": raw(inputs), "output": raw(outputs)})
	if err != nil {
		b.Fatal(err)
	}

	instance, err := lib.NewInstance()
	if err != nil {
		b.Fatal(err)
	}
	if err := instance.InitConfigFromBytes(config); err != nil {
		b.Fatal(err)
	}
	return instance
}

func (d *benchData) runOutput(b *testing.B, container lib.Container, outputs ...string) {
	b.Helper()
	if err := newBenchInstance(b, nil, outputs).RunOutput(container); err != nil {
		b.Fatal(err)
	}
}

func (d *benchData) countryCSVInput() string {
	return fmt.Sprintf(`{"type": "maxmindGeoLite2CountryCSV", "action": "add", "args": {"country": %q, "ipv4": %q, "ipv6": %q}}`,
		d.path("locations.csv"), d.path("country-ipv4.csv"), d.path("country-ipv6.csv"))
}

func (d *benchData) asnCSVInput() string {
	return fmt.Sprintf(`{"type": "maxmindGeoLite2ASNCSV", "action": "add", "args": {"ipv4": %q, "ipv6": %q}}`,
		d.path("asn-ipv4.csv"), d.path("asn-ipv6.csv"))
}

func BenchmarkInput(b *testing.B) {
	data := newBenchData(b)

	for _, bm := range []struct {
		name  string
		input string
	}{
		{"maxmindGeoLite2CountryCSV", data.countryCSVInput()},
		{"maxmindGeoLite2ASNCSV", data.asnCSVInput()},
		{"maxmindMMDB", fmt.Sprintf(`{"type": "maxmindMMDB", "action": "add", "args": {"uri": %q}}`, data.path("source.mmdb"))},
		{"text", fmt.Sprintf(`{"type": "text", "action": "add", "args": {"inputDir": %q}}`, data.path("text"))},
		{"v2rayGeoIPDat", fmt.Sprintf(`{"type": "v2rayGeoIPDat", "action": "add", "args": {"uri": %q}}`, data.path("source.dat"))},
		{"singboxSRS", fmt.Sprintf(`{"type": "singboxSRS", "action": "add", "args": {"inputDir": %q}}`, data.path("srs"))},
		{"mihomoMRS", fmt.Sprintf(`{"type": "mihomoMRS", "action": "add", "args": {"inputDir": %q}}`, data.path("mrs"))},
	} {
		b.Run(bm.name, func(b *testing.B) {
			instance := newBenchInstance(b, []string{bm.input}, nil)
			b.ReportAllocs()
			for b.Loop() {
				container := lib.NewContainer()
				if err := instance.RunInput(container); err != nil {
					b.Fatal(err)
				}
				if container.Len() == 0 {
					b.Fatal("no list was read")
				}
			}
		})
	}
}

func BenchmarkOutput(b *testing.B) {
	data := newBenchData(b)

	for _, bm := range []struct {
		name string
		typ  string
		args string // in addition to outputDir
	}{
		{"v2rayGeoIPDat", "v2rayGeoIPDat", ``},
		{"v2rayGeoIPDat/oneFilePerList", "v2rayGeoIPDat", `, "oneFilePerList": true`},
		{"maxmindMMDB", "maxmindMMDB", ``},
		{"maxmindMMDB/sourceMMDBURI", "maxmindMMDB", fmt.Sprintf(`, "sourceMMDBURI": %q`, data.path("source.mmdb"))},
		{"dbipCountryMMDB/sourceMMDBURI", "dbipCountryMMDB", fmt.Sprintf(`, "sourceMMDBURI": %q`, data.path("source.mmdb"))},
		{"ipinfoCountryMMDB", "ipinfoCountryMMDB", ``},
		{"singboxSRS", "singboxSRS", ``},
		{"mihomoMRS", "mihomoMRS", ``},
		{"text", "text", ``},
		{"text/prefixAndSuffix", "text", `, "addPrefixInLine": "allow ", "addSuffixInLine": ";"`},
		{"clashRuleSetClassical", "clashRuleSetClassical", ``},
		{"clashRuleSet", "clashRuleSet", ``},
		{"surgeRuleSet", "surgeRuleSet", ``},
	} {
		b.Run(bm.name, func(b *testing.B) {
			instance := newBenchInstance(b, nil, []string{
				fmt.Sprintf(`{"type": %q, "action": "output", "args": {"outputDir": %q%s}}`, bm.typ, b.TempDir(), bm.args),
			})
			benchmarkOutput(b, data, instance)
		})
	}

	b.Run("stdout", func(b *testing.B) {
		null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		if err != nil {
			b.Fatal(err)
		}
		defer null.Close()

		stdout := os.Stdout
		os.Stdout = null
		defer func() { os.Stdout = stdout }()

		benchmarkOutput(b, data, newBenchInstance(b, nil, []string{`{"type": "stdout", "action": "output"}`}))
	})
}

func benchmarkOutput(b *testing.B, data *benchData, instance lib.Instance) {
	b.Helper()
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		container := data.container(b)
		b.StartTimer()

		if err := instance.RunOutput(container); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPipeline runs a whole conversion with the same kinds of inputs and outputs
// as the configuration used for the releases of this repository.
func BenchmarkPipeline(b *testing.B) {
	data := newBenchData(b)
	dir := b.TempDir()

	output := func(typ, subDir, args string) string {
		return fmt.Sprintf(`{"type": %q, "action": "output", "args": {"outputDir": %q%s}}`, typ, filepath.Join(dir, subDir), args)
	}
	source := fmt.Sprintf(`, "sourceMMDBURI": %q`, data.path("source.mmdb"))
	instance := newBenchInstance(b,
		[]string{data.countryCSVInput(), data.asnCSVInput(), `{"type": "private", "action": "add"}`},
		[]string{
			output("v2rayGeoIPDat", "dat", ``),
			output("v2rayGeoIPDat", "dat", `, "oneFilePerList": true`),
			output("maxmindMMDB", "maxmind", source+`, "overwriteList": ["L001", "private"]`),
			output("maxmindMMDB", "maxmind", source+`, "outputName": "Country-without-asn.mmdb", "overwriteList": ["L001"], "excludedList": ["AS1001"]`),
			output("maxmindMMDB", "maxmind", source+`, "outputName": "Country-only-private.mmdb", "wantedList": ["L001", "private"]`),
			output("singboxSRS", "srs", ``),
			output("mihomoMRS", "mrs", ``),
			output("text", "text", ``),
			output("text", "nginx", `, "addPrefixInLine": "allow ", "addSuffixInLine": ";"`),
			output("clashRuleSetClassical", "clash-classical", ``),
			output("clashRuleSet", "clash", ``),
			output("surgeRuleSet", "surge", ``),
		},
	)

	b.ReportAllocs()
	for b.Loop() {
		if err := instance.Run(); err != nil {
			b.Fatal(err)
		}
	}
}
