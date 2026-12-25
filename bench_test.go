package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Loyalsoldier/geoip/internal/benchdata"
	"github.com/Loyalsoldier/geoip/lib"
	"github.com/Loyalsoldier/geoip/plugin/maxmind"
)

// Convert the data from GeoLite2 CSV files to all the formats, with the same
// steps as the ones in config.json, which is what this project is run for.
func BenchmarkConvert(b *testing.B) {
	benchdata.Silence(b)

	inputDir, outputDir := b.TempDir(), b.TempDir()
	countryFile, ipv4File, ipv6File := benchdata.CountryCSV(b, inputDir)
	asnIPv4File, asnIPv6File := benchdata.ASNCSV(b, inputDir)

	// The second largest list is replaced by the one from a text file, as the list CN is.
	replaced := benchdata.Lists()[1]
	cidrs := make([]string, 0, len(replaced.Prefixes))
	for _, prefix := range replaced.Prefixes {
		cidrs = append(cidrs, prefix.String())
	}
	textFile := filepath.Join(inputDir, "replaced.txt")
	if err := os.WriteFile(textFile, []byte(strings.Join(cidrs, "\n")+"\n"), 0644); err != nil {
		b.Fatal(err)
	}

	// The MMDB file that the extra info of the lists is taken from.
	sourceMMDB := filepath.Join(inputDir, "source.mmdb")
	benchdata.Generate(b, func() (lib.OutputConverter, error) {
		return maxmind.NewGeoLite2CountryMMDBOut(lib.ActionOutput, maxmind.WithOutputDir(inputDir), maxmind.WithOutputName("source.mmdb"))
	})

	// Some of the autonomous systems are put together into lists, as the lists of companies are.
	companies := map[string][]uint{
		"first":  {benchdata.ASN(3), benchdata.ASN(20), benchdata.ASN(21), benchdata.ASN(22)},
		"second": {benchdata.ASN(5), benchdata.ASN(30), benchdata.ASN(31)},
		"third":  {benchdata.ASN(40), benchdata.ASN(41), benchdata.ASN(42), benchdata.ASN(43), benchdata.ASN(44)},
	}
	companyLists := []string{"first", "second", "third"}
	replacedLists := []string{replaced.Name, "private"}

	type step struct {
		Type   string         `json:"type"`
		Action string         `json:"action"`
		Args   map[string]any `json:"args,omitempty"`
	}
	output := func(typ string, args map[string]any) step {
		return step{Type: typ, Action: "output", Args: args}
	}
	config, err := json.Marshal(map[string][]step{
		"input": {
			{"maxmindGeoLite2CountryCSV", "add", map[string]any{"country": countryFile, "ipv4": ipv4File, "ipv6": ipv6File}},
			{"cutter", "remove", map[string]any{"wantedList": []string{replaced.Name}}},
			{"text", "add", map[string]any{"name": replaced.Name, "uri": textFile}},
			{"maxmindGeoLite2ASNCSV", "add", map[string]any{"ipv4": asnIPv4File, "ipv6": asnIPv6File, "wantedList": companies}},
			{"private", "add", nil},
		},
		"output": {
			output("v2rayGeoIPDat", map[string]any{"outputDir": outputDir, "outputName": "geoip.dat"}),
			output("v2rayGeoIPDat", map[string]any{"outputDir": outputDir, "outputName": "geoip-only-replaced.dat", "wantedList": replacedLists}),
			output("v2rayGeoIPDat", map[string]any{"outputDir": outputDir, "outputName": "geoip-asn.dat", "wantedList": companyLists}),
			output("v2rayGeoIPDat", map[string]any{"outputDir": outputDir, "oneFilePerList": true, "wantedList": replacedLists}),
			output("v2rayGeoIPDat", map[string]any{"outputDir": filepath.Join(outputDir, "dat"), "oneFilePerList": true}),
			output("maxmindMMDB", map[string]any{
				"outputDir": outputDir, "outputName": "Country.mmdb", "sourceMMDBURI": sourceMMDB,
				"overwriteList": append([]string{replaced.Name}, append(companyLists, "private")...),
			}),
			output("maxmindMMDB", map[string]any{
				"outputDir": outputDir, "outputName": "Country-without-asn.mmdb", "sourceMMDBURI": sourceMMDB,
				"overwriteList": replacedLists, "excludedList": companyLists,
			}),
			output("maxmindMMDB", map[string]any{
				"outputDir": outputDir, "outputName": "Country-only-replaced.mmdb", "sourceMMDBURI": sourceMMDB,
				"wantedList": replacedLists,
			}),
			output("maxmindMMDB", map[string]any{"outputDir": outputDir, "outputName": "Country-asn.mmdb", "wantedList": companyLists}),
			output("singboxSRS", map[string]any{"outputDir": filepath.Join(outputDir, "srs")}),
			output("mihomoMRS", map[string]any{"outputDir": filepath.Join(outputDir, "mrs")}),
			output("text", map[string]any{"outputDir": filepath.Join(outputDir, "text")}),
			output("text", map[string]any{
				"outputDir": filepath.Join(outputDir, "nginx", "allow"), "outputExtension": ".conf",
				"addPrefixInLine": "allow ", "addSuffixInLine": ";",
			}),
			output("text", map[string]any{
				"outputDir": filepath.Join(outputDir, "nginx", "deny"), "outputExtension": ".conf",
				"addPrefixInLine": "deny ", "addSuffixInLine": ";",
			}),
			output("clashRuleSetClassical", map[string]any{"outputDir": filepath.Join(outputDir, "clash", "classical")}),
			output("clashRuleSet", map[string]any{"outputDir": filepath.Join(outputDir, "clash", "ipcidr")}),
			output("surgeRuleSet", map[string]any{"outputDir": filepath.Join(outputDir, "surge")}),
		},
	})
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		instance, err := lib.NewInstance()
		if err != nil {
			b.Fatal(err)
		}
		if err := instance.InitConfigFromBytes(config); err != nil {
			b.Fatal(err)
		}
		if err := instance.Run(); err != nil {
			b.Fatal(err)
		}
	}
}
