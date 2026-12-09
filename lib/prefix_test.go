package lib

import (
	"math/rand"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"go4.org/netipx"
)

// randomAddr returns a random IP address, which is likely to be
// at the beginning or at the end of a network.
func randomAddr(rnd *rand.Rand, ipv6 bool) netip.Addr {
	ip := make([]byte, 4)
	if ipv6 {
		ip = make([]byte, 16)
	}
	rnd.Read(ip)

	switch n := rnd.Intn(len(ip) + 1); rnd.Intn(4) {
	case 0: // host bits cleared
		clear(ip[n:])
	case 1: // host bits set
		for i := n; i < len(ip); i++ {
			ip[i] = 0xff
		}
	case 2: // network bits cleared
		clear(ip[:n])
	}

	addr, _ := netip.AddrFromSlice(ip)
	return addr
}

func TestAppendIPRangePrefixes(t *testing.T) {
	tests := []struct {
		name     string
		from, to string
		want     []string
	}{
		{"single ipv4", "1.2.3.4", "1.2.3.4", []string{"1.2.3.4/32"}},
		{"ipv4 network", "10.0.0.0", "10.255.255.255", []string{"10.0.0.0/8"}},
		{"ipv4 not aligned", "10.0.0.1", "10.0.0.6", []string{"10.0.0.1/32", "10.0.0.2/31", "10.0.0.4/31", "10.0.0.6/32"}},
		{"ipv4 across networks", "10.0.0.128", "10.0.2.127", []string{"10.0.0.128/25", "10.0.1.0/24", "10.0.2.0/25"}},
		{"first half of ipv4", "0.0.0.0", "127.255.255.255", []string{"0.0.0.0/1"}},
		{"second half of ipv4", "128.0.0.0", "255.255.255.255", []string{"128.0.0.0/1"}},
		{"whole ipv4", "0.0.0.0", "255.255.255.255", []string{"0.0.0.0/0"}},
		{"end of ipv4", "255.255.255.254", "255.255.255.255", []string{"255.255.255.254/31"}},
		{"last ipv4", "255.255.255.255", "255.255.255.255", []string{"255.255.255.255/32"}},
		{"ipv4 without the first and the last", "0.0.0.1", "255.255.255.254", []string{
			"0.0.0.1/32", "0.0.0.2/31", "0.0.0.4/30", "0.0.0.8/29", "0.0.0.16/28", "0.0.0.32/27", "0.0.0.64/26", "0.0.0.128/25",
			"0.0.1.0/24", "0.0.2.0/23", "0.0.4.0/22", "0.0.8.0/21", "0.0.16.0/20", "0.0.32.0/19", "0.0.64.0/18", "0.0.128.0/17",
			"0.1.0.0/16", "0.2.0.0/15", "0.4.0.0/14", "0.8.0.0/13", "0.16.0.0/12", "0.32.0.0/11", "0.64.0.0/10", "0.128.0.0/9",
			"1.0.0.0/8", "2.0.0.0/7", "4.0.0.0/6", "8.0.0.0/5", "16.0.0.0/4", "32.0.0.0/3", "64.0.0.0/2",
			"128.0.0.0/2", "192.0.0.0/3", "224.0.0.0/4", "240.0.0.0/5", "248.0.0.0/6", "252.0.0.0/7", "254.0.0.0/8",
			"255.0.0.0/9", "255.128.0.0/10", "255.192.0.0/11", "255.224.0.0/12", "255.240.0.0/13", "255.248.0.0/14", "255.252.0.0/15", "255.254.0.0/16",
			"255.255.0.0/17", "255.255.128.0/18", "255.255.192.0/19", "255.255.224.0/20", "255.255.240.0/21", "255.255.248.0/22", "255.255.252.0/23", "255.255.254.0/24",
			"255.255.255.0/25", "255.255.255.128/26", "255.255.255.192/27", "255.255.255.224/28", "255.255.255.240/29", "255.255.255.248/30", "255.255.255.252/31", "255.255.255.254/32",
		}},

		{"single ipv6", "2001:db8::1", "2001:db8::1", []string{"2001:db8::1/128"}},
		{"ipv6 network", "2001:db8::", "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff", []string{"2001:db8::/32"}},
		{"ipv6 network of 64 bits", "2001:db8::", "2001:db8::ffff:ffff:ffff:ffff", []string{"2001:db8::/64"}},
		{"ipv6 network of 65 bits", "2001:db8::", "2001:db8::7fff:ffff:ffff:ffff", []string{"2001:db8::/65"}},
		{"ipv6 network of 63 bits", "2001:db8::", "2001:db8:0:1:ffff:ffff:ffff:ffff", []string{"2001:db8::/63"}},
		{"ipv6 not aligned", "2001:db8::1", "2001:db8::4", []string{"2001:db8::1/128", "2001:db8::2/127", "2001:db8::4/128"}},
		{"ipv6 across 64 bits", "2001:db8::ffff:ffff:ffff:ffff", "2001:db8:0:1::", []string{"2001:db8::ffff:ffff:ffff:ffff/128", "2001:db8:0:1::/128"}},
		{"ipv6 across 64 bits not aligned", "2001:db8::8000:0:0:0", "2001:db8:0:1:7fff:ffff:ffff:ffff", []string{"2001:db8:0:0:8000::/65", "2001:db8:0:1::/65"}},
		{"first half of ipv6", "::", "7fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", []string{"::/1"}},
		{"second half of ipv6", "8000::", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", []string{"8000::/1"}},
		{"whole ipv6", "::", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", []string{"::/0"}},
		{"end of ipv6", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:fffe", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", []string{"ffff:ffff:ffff:ffff:ffff:ffff:ffff:fffe/127"}},
		{"last ipv6", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", []string{"ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128"}},
		{"first ipv6", "::", "::", []string{"::/128"}},
		{"ipv4-mapped ipv6", "::ffff:1.2.3.0", "::ffff:1.2.3.255", []string{"::ffff:1.2.3.0/120"}},

		{"zero range", "", "", nil},
		{"from after to", "10.0.0.2", "10.0.0.1", nil},
		{"mixed ip types", "10.0.0.1", "2001:db8::1", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ipRange netipx.IPRange
			if tt.from != "" {
				ipRange = netipx.IPRangeFrom(netip.MustParseAddr(tt.from), netip.MustParseAddr(tt.to))
			}

			// The prefixes are appended to what is already in the slice.
			existing := netip.MustParsePrefix("192.0.2.0/24")
			prefixes := appendIPRangePrefixes([]netip.Prefix{existing}, ipRange)
			if len(prefixes) == 0 || prefixes[0] != existing {
				t.Fatalf("the existing prefix is gone: %v", prefixes)
			}
			prefixes = prefixes[1:]

			got := make([]string, 0, len(prefixes))
			for _, prefix := range prefixes {
				got = append(got, prefix.String())
			}
			assertStrings(t, got, tt.want)

			// The prefixes must be identical to the ones of netipx, not just look the same.
			if want := ipRange.Prefixes(); !slices.Equal(prefixes, want) {
				t.Fatalf("prefixes = %v, want %v", prefixes, want)
			}
		})
	}
}

func TestAppendIPRangePrefixesRandom(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))

	for range 20000 {
		ipv6 := rnd.Intn(2) == 0
		from, to := randomAddr(rnd, ipv6), randomAddr(rnd, ipv6)
		if to.Less(from) {
			from, to = to, from
		}

		ipRange := netipx.IPRangeFrom(from, to)
		if got, want := appendIPRangePrefixes(nil, ipRange), ipRange.Prefixes(); !slices.Equal(got, want) {
			t.Fatalf("prefixes of %s = %v, want %v", ipRange, got, want)
		}
	}
}

func TestAppendIPSetPrefixes(t *testing.T) {
	rnd := rand.New(rand.NewSource(2))

	for range 200 {
		var builder netipx.IPSetBuilder
		for range rnd.Intn(50) {
			ipv6 := rnd.Intn(2) == 0
			from, to := randomAddr(rnd, ipv6), randomAddr(rnd, ipv6)
			if to.Less(from) {
				from, to = to, from
			}
			if rnd.Intn(4) == 0 {
				builder.RemoveRange(netipx.IPRangeFrom(from, to))
			} else {
				builder.AddRange(netipx.IPRangeFrom(from, to))
			}
		}
		set, err := builder.IPSet()
		if err != nil {
			t.Fatal(err)
		}

		if got, want := appendIPSetPrefixes(nil, set), set.Prefixes(); !slices.Equal(got, want) {
			t.Fatalf("prefixes of %v = %v, want %v", set.Ranges(), got, want)
		}
	}

	if got := appendIPSetPrefixes(nil, new(netipx.IPSet)); len(got) != 0 {
		t.Fatalf("prefixes of an empty set = %v", got)
	}
}

func TestMarshalPrefixesText(t *testing.T) {
	prefixes := []netip.Prefix{
		netip.MustParsePrefix("1.2.3.4/32"),
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("255.255.255.255/32"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("::/0"),
		netip.MustParsePrefix("ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128"),
		netip.MustParsePrefix("2001:db8:0:1:2:3:4:5/128"),
		netip.MustParsePrefix("::ffff:1.2.3.4/128"),
		// The zone of the address is dropped by a prefix.
		netip.PrefixFrom(netip.MustParseAddr("fe80::1%eth0"), 64),
		// The ones that are not valid are marshalled the same way as netip.Prefix.String does.
		{},
		netip.PrefixFrom(netip.MustParseAddr("1.2.3.4"), 33),
		netip.PrefixFrom(netip.Addr{}, 8),
	}

	want := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		want = append(want, prefix.String())
	}
	assertStrings(t, marshalPrefixesText(prefixes), want)

	if got := marshalPrefixesText(nil); got != nil {
		t.Fatalf("text of no prefix = %v, want nil", got)
	}
}

func TestTrimComment(t *testing.T) {
	// The comment is cut off the way it used to be: at "#", then at "//", then at "/*".
	reference := func(s string) string {
		s, _, _ = strings.Cut(s, "#")
		s, _, _ = strings.Cut(s, "//")
		s, _, _ = strings.Cut(s, "/*")
		return s
	}

	tests := []struct {
		input string
		want  string
	}{
		{"", ""},
		{"1.1.1.1", "1.1.1.1"},
		{"1.1.1.0/24", "1.1.1.0/24"},
		{"1.1.1.0/24 # comment", "1.1.1.0/24 "},
		{"1.1.1.0/24 // comment", "1.1.1.0/24 "},
		{"1.1.1.0/24 /* comment */", "1.1.1.0/24 "},
		{"1.1.1.0/24#//", "1.1.1.0/24"},
		{"1.1.1.0/24//#", "1.1.1.0/24"},
		{"1.1.1.0/24/*#//", "1.1.1.0/24"},
		{"#", ""},
		{"//", ""},
		{"/*", ""},
		{"/", "/"},
		{"*/", "*/"},
		{"1.1.1.0/", "1.1.1.0/"},
		{"2001:db8::/32 // comment", "2001:db8::/32 "},
	}
	for _, tt := range tests {
		if got := trimComment(tt.input); got != tt.want || got != reference(tt.input) {
			t.Errorf("trimComment(%q) = %q, want %q, used to be %q", tt.input, got, tt.want, reference(tt.input))
		}
	}

	// All the strings of up to 7 characters that are made up of the characters that matter.
	const alphabet = "#/*1 "
	var check func(s string)
	check = func(s string) {
		if got, want := trimComment(s), reference(s); got != want {
			t.Fatalf("trimComment(%q) = %q, want %q", s, got, want)
		}
		if len(s) < 7 {
			for _, c := range alphabet {
				check(s + string(c))
			}
		}
	}
	check("")
}

// The slices returned by the entry are owned by the caller,
// who is free to modify them without affecting the entry.
func TestEntryMarshalReturnsCopy(t *testing.T) {
	e := newTestEntry("test")
	for _, cidr := range []string{"1.1.1.0/24", "2.2.2.0/24", "2001:db8::/32"} {
		if err := e.AddPrefix(cidr); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"1.1.1.0/24", "2.2.2.0/24", "2001:db8::/32"}

	for range 2 {
		text, err := e.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		assertStrings(t, text, want)
		for i := range text {
			text[i] = "modified"
		}
		_ = append(text[:1], "appended")

		prefixes, err := e.MarshalPrefix()
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(prefixes))
		for _, prefix := range prefixes {
			got = append(got, prefix.String())
		}
		assertStrings(t, got, want)
		for i := range prefixes {
			prefixes[i] = netip.Prefix{}
		}
		_ = append(prefixes[:1], netip.MustParsePrefix("9.9.9.9/32"))

		ranges, err := e.MarshalIPRange()
		if err != nil {
			t.Fatal(err)
		}
		if len(ranges) != len(want) {
			t.Fatalf("got %d ranges, want %d", len(ranges), len(want))
		}
		for i := range ranges {
			ranges[i] = netipx.IPRange{}
		}
	}
}

// What the entry marshals always reflects the current content of it,
// no matter what has been marshalled before.
func TestEntryMarshalAfterChange(t *testing.T) {
	marshal := func(t *testing.T, e *entry, opts ...IgnoreIPOption) (text, prefixes []string) {
		t.Helper()
		text, err := e.MarshalText(opts...)
		if err != nil {
			t.Fatal(err)
		}
		marshalled, err := e.MarshalPrefix(opts...)
		if err != nil {
			t.Fatal(err)
		}
		for _, prefix := range marshalled {
			prefixes = append(prefixes, prefix.String())
		}
		return text, prefixes
	}
	assertMarshal := func(t *testing.T, e *entry, want []string, opts ...IgnoreIPOption) {
		t.Helper()
		// Marshal twice, as the second time takes what is left by the first time.
		for range 2 {
			text, prefixes := marshal(t, e, opts...)
			assertStrings(t, text, want)
			assertStrings(t, prefixes, want)
		}
	}
	builderOf := func(cidrs ...string) *netipx.IPSetBuilder {
		b := new(netipx.IPSetBuilder)
		for _, cidr := range cidrs {
			b.AddPrefix(netip.MustParsePrefix(cidr))
		}
		return b
	}
	newEntry := func(t *testing.T) *entry {
		t.Helper()
		e := newTestEntry("test")
		for _, cidr := range []string{"1.1.1.0/24", "2001:db8::/32"} {
			if err := e.AddPrefix(cidr); err != nil {
				t.Fatal(err)
			}
		}
		return e
	}

	t.Run("ip types", func(t *testing.T) {
		e := newEntry(t)
		assertMarshal(t, e, []string{"1.1.1.0/24"}, IgnoreIPv6)
		assertMarshal(t, e, []string{"2001:db8::/32"}, IgnoreIPv4)
		assertMarshal(t, e, []string{"1.1.1.0/24", "2001:db8::/32"})
		assertMarshal(t, e, []string{"1.1.1.0/24"}, IgnoreIPv6)
	})

	t.Run("replace builder", func(t *testing.T) {
		e := newEntry(t)
		assertMarshal(t, e, []string{"1.1.1.0/24", "2001:db8::/32"})

		e.SetIPv4Builder(builderOf("10.0.0.0/8", "11.0.0.0/8"))
		assertMarshal(t, e, []string{"10.0.0.0/7", "2001:db8::/32"})

		e.SetIPv6Builder(builderOf("2001:db9::/32"))
		assertMarshal(t, e, []string{"10.0.0.0/7", "2001:db9::/32"})
	})

	t.Run("remove builder", func(t *testing.T) {
		e := newEntry(t)
		assertMarshal(t, e, []string{"1.1.1.0/24", "2001:db8::/32"})

		e.SetIPv4Builder(nil)
		assertMarshal(t, e, []string{"2001:db8::/32"})

		e.SetIPv4Builder(builderOf("10.0.0.0/8"))
		assertMarshal(t, e, []string{"10.0.0.0/8", "2001:db8::/32"})
	})

	t.Run("add and remove prefixes", func(t *testing.T) {
		e := newEntry(t)
		assertMarshal(t, e, []string{"1.1.1.0/24", "2001:db8::/32"})

		// Make the finalized entry modifiable again, with the same content.
		e.SetIPv4Builder(builderOf("1.1.1.0/24"))
		e.SetIPv6Builder(builderOf("2001:db8::/32"))
		if err := e.AddPrefix("1.1.0.0/24"); err != nil {
			t.Fatal(err)
		}
		if err := e.RemovePrefix("2001:db8:8000::/33"); err != nil {
			t.Fatal(err)
		}
		assertMarshal(t, e, []string{"1.1.0.0/23", "2001:db8::/33"})
	})

	t.Run("add and remove prefixes from entry", func(t *testing.T) {
		c := NewContainer()
		if err := c.Add(newEntry(t)); err != nil {
			t.Fatal(err)
		}
		assertStrings(t, entryText(t, c, "test"), []string{"1.1.1.0/24", "2001:db8::/32"})

		// The entry in the container is finalized by now, and gets modifiable again by its builders.
		e, _ := c.GetEntry("test")
		e.SetIPv4Builder(builderOf("1.1.1.0/24"))
		e.SetIPv6Builder(builderOf("2001:db8::/32"))

		if err := c.Add(newEntryWith(t, "test", "1.1.0.0/24", "2001:db9::/32")); err != nil {
			t.Fatal(err)
		}
		assertStrings(t, entryText(t, c, "test"), []string{"1.1.0.0/23", "2001:db8::/31"})

		e.SetIPv4Builder(builderOf("1.1.0.0/23"))
		e.SetIPv6Builder(builderOf("2001:db8::/31"))
		if err := c.Remove(newEntryWith(t, "test", "1.1.1.0/24"), CaseRemovePrefix); err != nil {
			t.Fatal(err)
		}
		assertStrings(t, entryText(t, c, "test"), []string{"1.1.0.0/24", "2001:db8::/31"})
	})
}

// MarshalText is the text form of MarshalPrefix.
func TestEntryMarshalTextMatchesPrefix(t *testing.T) {
	rnd := rand.New(rand.NewSource(3))

	for range 100 {
		e := newTestEntry("test")
		for range 1 + rnd.Intn(100) {
			ipv6 := rnd.Intn(2) == 0
			addr := randomAddr(rnd, ipv6)
			if err := e.AddPrefix(netip.PrefixFrom(addr, rnd.Intn(addr.BitLen()+1))); err != nil {
				t.Fatal(err)
			}
		}

		for _, opts := range [][]IgnoreIPOption{nil, {IgnoreIPv4}, {IgnoreIPv6}} {
			prefixes, prefixErr := e.MarshalPrefix(opts...)
			text, textErr := e.MarshalText(opts...)
			if (prefixErr == nil) != (textErr == nil) || (prefixErr != nil && prefixErr.Error() != textErr.Error()) {
				t.Fatalf("MarshalText error = %v, MarshalPrefix error = %v", textErr, prefixErr)
			}

			want := make([]string, 0, len(prefixes))
			for _, prefix := range prefixes {
				want = append(want, prefix.String())
			}
			assertStrings(t, text, want)
		}
	}
}

// Looking up a CIDR gives the lists of which the IP sets contain the CIDR.
func TestContainerLookupMatchesIPSet(t *testing.T) {
	rnd := rand.New(rand.NewSource(4))

	c := NewContainer()
	names := []string{"A", "B", "C", "D", "E", "F"}
	for _, name := range names {
		e := NewEntry(name)
		for range 1 + rnd.Intn(40) {
			ipv6 := rnd.Intn(2) == 0
			addr := randomAddr(rnd, ipv6)
			// Large networks make the lists overlap each other.
			bits := 8 + rnd.Intn(addr.BitLen()-7)
			if rnd.Intn(8) == 0 {
				bits = 3 + rnd.Intn(5)
			}
			if err := e.AddPrefix(netip.PrefixFrom(addr, bits)); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.Add(e); err != nil {
			t.Fatal(err)
		}
	}

	found := 0
	for range 5000 {
		ipv6 := rnd.Intn(2) == 0
		addr := randomAddr(rnd, ipv6)
		// The address of the CIDR to look up may have host bits set.
		prefix := netip.PrefixFrom(addr, rnd.Intn(addr.BitLen()+1))

		var want []string
		for _, name := range names {
			e, _ := c.GetEntry(name)
			set, err := e.GetIPv4Set()
			if ipv6 {
				set, err = e.GetIPv6Set()
			}
			if err == nil && set.ContainsPrefix(prefix) {
				want = append(want, name)
			}
		}

		got, ok, err := c.Lookup(prefix.String())
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		if ok != (len(want) > 0) || !slices.Equal(got, want) {
			t.Fatalf("Lookup(%s) = %v, %v, want %v", prefix, got, ok, want)
		}
		if ok {
			found++
		}
	}

	// Make sure that both of the results are well covered.
	if found < 500 || found > 4500 {
		t.Fatalf("%d of 5000 CIDRs are found", found)
	}
}
