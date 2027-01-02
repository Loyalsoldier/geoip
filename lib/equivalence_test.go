package lib

import (
	"fmt"
	"math/rand/v2"
	"net/netip"
	"slices"
	"sync"
	"testing"

	"go4.org/netipx"
)

// randomPrefixes returns overlapping and adjacent prefixes of both families.
func randomPrefixes(rnd *rand.Rand, n int) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, n)
	for range n {
		if rnd.IntN(3) == 0 {
			a16 := [16]byte{0: 0x24, 4: byte(rnd.IntN(4)), 5: byte(rnd.IntN(256)), 15: byte(rnd.IntN(256))}
			prefixes = append(prefixes, netip.PrefixFrom(netip.AddrFrom16(a16), 44+rnd.IntN(85)).Masked())
			continue
		}
		a4 := [4]byte{10, byte(rnd.IntN(4)), byte(rnd.IntN(256)), byte(rnd.IntN(256))}
		prefixes = append(prefixes, netip.PrefixFrom(netip.AddrFrom4(a4), 20+rnd.IntN(13)).Masked())
	}
	return prefixes
}

func TestMarshalMatchesIPSet(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	for round := range 50 {
		entry := NewEntry("TEST")
		for _, prefix := range randomPrefixes(rnd, 200) {
			if err := entry.AddPrefix(prefix); err != nil {
				t.Fatal(err)
			}
		}

		for _, opt := range []IgnoreIPOption{nil, IgnoreIPv4, IgnoreIPv6} {
			var wantPrefixes []netip.Prefix
			var wantRanges []netipx.IPRange
			for _, family := range []struct {
				ignored bool
				get     func() (*netipx.IPSet, error)
			}{
				{opt != nil && opt() == IPv4, entry.GetIPv4Set},
				{opt != nil && opt() == IPv6, entry.GetIPv6Set},
			} {
				ipset, err := family.get()
				if err != nil {
					t.Fatal(err)
				}
				if !family.ignored {
					wantPrefixes = append(wantPrefixes, ipset.Prefixes()...)
					wantRanges = append(wantRanges, ipset.Ranges()...)
				}
			}
			wantText := make([]string, 0, len(wantPrefixes))
			for _, prefix := range wantPrefixes {
				wantText = append(wantText, prefix.String())
			}

			for range 2 { // not cached, cached
				prefixes, err := entry.MarshalPrefix(opt)
				if err != nil || !slices.Equal(prefixes, wantPrefixes) {
					t.Fatalf("round %d: MarshalPrefix differs, err %v", round, err)
				}
				ranges, err := entry.MarshalIPRange(opt)
				if err != nil || !slices.Equal(ranges, wantRanges) {
					t.Fatalf("round %d: MarshalIPRange differs, err %v", round, err)
				}
				text, err := entry.MarshalText(opt)
				if err != nil || !slices.Equal(text, wantText) {
					t.Fatalf("round %d: MarshalText differs, err %v", round, err)
				}

				// The results belong to the caller.
				clear(prefixes)
				clear(ranges)
				clear(text)
			}
		}
	}
}

func TestMarshalPrefixAfterChange(t *testing.T) {
	entry := NewEntry("TEST")
	marshal := func() string {
		t.Helper()
		prefixes, err := entry.MarshalPrefix()
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(prefixes)
	}
	if err := entry.AddPrefix("1.0.0.0/24"); err != nil {
		t.Fatal(err)
	}
	if got, want := marshal(), "[1.0.0.0/24]"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}

	// Setting a builder makes a finalized entry modifiable again.
	builder := new(netipx.IPSetBuilder)
	builder.AddPrefix(netip.MustParsePrefix("2.0.0.0/24"))
	entry.SetIPv4Builder(builder)
	if err := entry.AddPrefix("2001:db8::/32"); err != nil {
		t.Fatal(err)
	}
	if got, want := marshal(), "[2.0.0.0/24 2001:db8::/32]"; got != want {
		t.Fatalf("after SetIPv4Builder: got %s, want %s", got, want)
	}

	entry.SetIPv6Builder(nil)
	if got, want := marshal(), "[2.0.0.0/24]"; got != want {
		t.Fatalf("after SetIPv6Builder: got %s, want %s", got, want)
	}
}

func TestMarshalPrefixConcurrently(t *testing.T) {
	entry := NewEntry("TEST")
	for _, prefix := range randomPrefixes(rand.New(rand.NewPCG(3, 4)), 200) {
		if err := entry.AddPrefix(prefix); err != nil {
			t.Fatal(err)
		}
	}
	// Build the sets first, which has never been safe for concurrent use.
	if _, err := entry.GetIPv4Set(); err != nil {
		t.Fatal(err)
	}
	if _, err := entry.GetIPv6Set(); err != nil {
		t.Fatal(err)
	}

	results := make([][]netip.Prefix, 8)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() { results[i], _ = entry.MarshalPrefix() })
	}
	wg.Wait()
	for _, result := range results {
		if len(result) == 0 || !slices.Equal(result, results[0]) {
			t.Fatal("results differ")
		}
	}
}

func TestLookupCIDRMatchesContainsPrefix(t *testing.T) {
	rnd := rand.New(rand.NewPCG(5, 6))
	container := NewContainer()
	for i := range 10 {
		entry := NewEntry(fmt.Sprintf("LIST%d", i))
		for _, prefix := range randomPrefixes(rnd, 60) {
			if err := entry.AddPrefix(prefix); err != nil {
				t.Fatal(err)
			}
		}
		if err := container.Add(entry); err != nil {
			t.Fatal(err)
		}
	}

	hits := 0
	for _, prefix := range randomPrefixes(rnd, 3000) {
		if rnd.IntN(2) == 0 { // not masked
			prefix = netip.PrefixFrom(netipx.PrefixLastIP(prefix), prefix.Bits())
		}

		var want []string
		for entry := range container.Loop() {
			get := entry.GetIPv4Set
			if prefix.Addr().Is6() {
				get = entry.GetIPv6Set
			}
			ipset, err := get()
			if err != nil {
				t.Fatal(err)
			}
			if ipset.ContainsPrefix(prefix) {
				want = append(want, entry.GetName())
			}
		}

		got, found, err := container.Lookup(prefix.String())
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		slices.Sort(want)
		if found != (len(want) > 0) || !slices.Equal(got, want) {
			t.Fatalf("Lookup(%s) = %v, want %v", prefix, got, want)
		}
		if found {
			hits++
		}
	}
	if hits == 0 || hits == 3000 {
		t.Fatalf("%d hits do not cover both outcomes", hits)
	}
}
