package lib

import (
	"math/rand"
	"net/netip"
	"slices"
	"testing"

	"go4.org/netipx"
)

// randomTestPrefix returns a prefix from a small address space, so that
// random prefixes often overlap, are adjacent to or contain each other.
// It also returns prefixes at the boundaries of the address space.
func randomTestPrefix(r *rand.Rand, ipv6 bool) netip.Prefix {
	if !ipv6 {
		switch r.Intn(40) {
		case 0:
			return netip.MustParsePrefix("255.255.255.255/32")
		case 1:
			return netip.MustParsePrefix("0.0.0.0/32")
		case 2:
			return netip.MustParsePrefix("0.0.0.0/0")
		}
		addr := netip.AddrFrom4([4]byte{byte(r.Intn(256) & 0xc1), byte(r.Intn(4)), byte(r.Intn(256)), byte(r.Intn(256))})
		return netip.PrefixFrom(addr, 6+r.Intn(27)).Masked()
	}

	switch r.Intn(40) {
	case 0:
		return netip.MustParsePrefix("ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128")
	case 1:
		return netip.MustParsePrefix("::/128")
	case 2:
		return netip.MustParsePrefix("::/0")
	}
	var a16 [16]byte
	a16[0] = byte(r.Intn(256) & 0xc1)
	for _, i := range []int{6, 7, 8, 9, 15} {
		a16[i] = byte(r.Intn(256))
	}
	return netip.PrefixFrom(netip.AddrFrom16(a16), 4+r.Intn(125)).Masked()
}

func TestIPRangeFromPrefix(t *testing.T) {
	r := rand.New(rand.NewSource(1))

	prefixes := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("1.2.3.4/32"),
		netip.MustParsePrefix("1.2.3.4/24"), // not masked
		netip.MustParsePrefix("::/0"),
		netip.MustParsePrefix("2001:db8::/63"),
		netip.MustParsePrefix("2001:db8::/64"),
		netip.MustParsePrefix("2001:db8::/65"),
		netip.MustParsePrefix("2001:db8::1/128"),
		netip.MustParsePrefix("2001:db8:1:2:3:4:5:6/40"), // not masked
	}
	for range 2000 {
		prefixes = append(prefixes, randomTestPrefix(r, false), randomTestPrefix(r, true))
	}

	for _, prefix := range prefixes {
		iptype := IPv6
		if prefix.Addr().Is4() {
			iptype = IPv4
		}
		want := netipx.RangeOfPrefix(prefix)
		got := ipRangeFromPrefix(prefix)
		if got.netipx(iptype) != want {
			t.Fatalf("ipRangeFromPrefix(%s) = %s, want %s", prefix, got.netipx(iptype), want)
		}
		if ipRangeFromNetipx(want) != got {
			t.Fatalf("ipRangeFromNetipx(%s) != ipRangeFromPrefix(%s)", want, prefix)
		}
	}
}

// referenceEntry does what entry did before it collected the prefixes
// itself: every operation is applied directly to netipx.IPSetBuilder.
type referenceEntry struct {
	builders [2]*netipx.IPSetBuilder
}

func (e *referenceEntry) index(prefix netip.Prefix) int {
	if prefix.Addr().Is4() {
		return 0
	}
	return 1
}

func (e *referenceEntry) add(prefix netip.Prefix) {
	i := e.index(prefix)
	if e.builders[i] == nil {
		e.builders[i] = new(netipx.IPSetBuilder)
	}
	e.builders[i].AddPrefix(prefix)
}

func (e *referenceEntry) remove(prefix netip.Prefix) {
	if b := e.builders[e.index(prefix)]; b != nil {
		b.RemovePrefix(prefix)
	}
}

func (e *referenceEntry) addEntry(e2 *referenceEntry) {
	for i, b2 := range e2.builders {
		if b2 == nil {
			continue
		}
		if e.builders[i] == nil {
			e.builders[i] = new(netipx.IPSetBuilder)
		}
		set, _ := b2.IPSet()
		e.builders[i].AddSet(set)
	}
}

func (e *referenceEntry) removeEntry(e2 *referenceEntry) {
	for i, b2 := range e2.builders {
		if b2 == nil || e.builders[i] == nil {
			continue
		}
		set, _ := b2.IPSet()
		e.builders[i].RemoveSet(set)
	}
}

func (e *referenceEntry) sets(t *testing.T) (sets [2]*netipx.IPSet) {
	t.Helper()
	for i, b := range e.builders {
		if b != nil {
			set, err := b.IPSet()
			if err != nil {
				t.Fatal(err)
			}
			sets[i] = set
		}
	}
	return sets
}

// TestEntryMatchesNetipx checks that random sequences of operations on an
// entry result in exactly what netipx.IPSetBuilder results in.
func TestEntryMatchesNetipx(t *testing.T) {
	for seed := range int64(150) {
		r := rand.New(rand.NewSource(seed))
		sorted := seed%5 == 0

		e, ref := NewEntry("test"), new(referenceEntry)

		// Another pair of entries to add to and remove from the first pair.
		newOther := func() (Entry, *referenceEntry) {
			other, otherRef := NewEntry("test"), new(referenceEntry)
			for range r.Intn(30) {
				prefix := randomTestPrefix(r, r.Intn(2) == 0)
				if r.Intn(5) == 0 {
					if err := other.RemovePrefix(prefix); err != nil {
						t.Fatal(err)
					}
					otherRef.remove(prefix)
				} else {
					if err := other.AddPrefix(prefix); err != nil {
						t.Fatal(err)
					}
					otherRef.add(prefix)
				}
			}
			return other, otherRef
		}

		ops := 1 + r.Intn(300)
		prefixes := make([]netip.Prefix, 0, ops)
		for range ops {
			prefixes = append(prefixes, randomTestPrefix(r, r.Intn(2) == 0))
		}
		if sorted {
			slices.SortFunc(prefixes, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
		}

		for _, prefix := range prefixes {
			var err error
			switch op := r.Intn(100); {
			case op < 70:
				err = e.AddPrefix(prefix)
				ref.add(prefix)
			case op < 90 && !sorted:
				err = e.RemovePrefix(prefix)
				ref.remove(prefix)
			case op < 95 && !sorted:
				other, otherRef := newOther()
				err = e.AddPrefixesFromEntry(other)
				ref.addEntry(otherRef)
			case !sorted:
				other, otherRef := newOther()
				err = e.RemovePrefixesFromEntry(other)
				ref.removeEntry(otherRef)
			}
			if err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
		}

		wantSets := ref.sets(t)
		if e.HasIPv4Builder() != (wantSets[0] != nil) || e.HasIPv6Builder() != (wantSets[1] != nil) {
			t.Fatalf("seed %d: builders mismatch", seed)
		}

		var wantPrefixes []netip.Prefix
		var wantRanges []netipx.IPRange
		var wantText []string
		for i, want := range wantSets {
			if want == nil {
				continue
			}
			got, err := e.GetIPv4Set()
			if i == 1 {
				got, err = e.GetIPv6Set()
			}
			if err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
			if !slices.Equal(got.Ranges(), want.Ranges()) {
				t.Fatalf("seed %d: set %d = %v, want %v", seed, i, got.Ranges(), want.Ranges())
			}
			wantPrefixes = append(wantPrefixes, want.Prefixes()...)
			wantRanges = append(wantRanges, want.Ranges()...)

			// Lookups of prefixes must match what the IP set reports.
			c := NewContainer()
			if err := c.Add(e); err != nil {
				t.Fatal(err)
			}
			for range 50 {
				prefix := randomTestPrefix(r, i == 1)
				_, found, err := c.Lookup(prefix.String())
				if err != nil {
					t.Fatal(err)
				}
				if found != want.ContainsPrefix(prefix) {
					t.Fatalf("seed %d: Lookup(%s) = %v, want %v", seed, prefix, found, !found)
				}
			}
		}
		for _, prefix := range wantPrefixes {
			wantText = append(wantText, prefix.String())
		}

		// Marshal twice, as the second time uses what the first time cached.
		for range 2 {
			gotPrefixes, err := e.MarshalPrefix()
			if (err != nil) != (len(wantPrefixes) == 0) || !slices.Equal(gotPrefixes, wantPrefixes) {
				t.Fatalf("seed %d: MarshalPrefix() = %v, %v, want %v", seed, gotPrefixes, err, wantPrefixes)
			}
			gotRanges, err := e.MarshalIPRange()
			if (err != nil) != (len(wantRanges) == 0) || !slices.Equal(gotRanges, wantRanges) {
				t.Fatalf("seed %d: MarshalIPRange() = %v, %v, want %v", seed, gotRanges, err, wantRanges)
			}
			gotText, err := e.MarshalText()
			if (err != nil) != (len(wantText) == 0) || !slices.Equal(gotText, wantText) {
				t.Fatalf("seed %d: MarshalText() = %v, %v, want %v", seed, gotText, err, wantText)
			}

			// Callers own the returned slices: changing them must not affect the entry.
			for i := range gotPrefixes {
				gotPrefixes[i] = netip.Prefix{}
			}
			for i := range gotRanges {
				gotRanges[i] = netipx.IPRange{}
			}
			for i := range gotText {
				gotText[i] = ""
			}
		}
	}
}

func TestIPRangeAppendPrefixes(t *testing.T) {
	r := rand.New(rand.NewSource(2))

	randomAddr := func(ipv6 bool) netip.Addr {
		var a16 [16]byte
		for i := range a16 {
			// Mostly 0x00 and 0xff bytes, to get close to the boundaries.
			switch r.Intn(4) {
			case 0:
				a16[i] = 0xff
			case 1:
				a16[i] = byte(r.Intn(256))
			}
		}
		if ipv6 {
			return netip.AddrFrom16(a16)
		}
		return netip.AddrFrom4([4]byte(a16[:4]))
	}

	ranges := []netipx.IPRange{
		netipx.RangeOfPrefix(netip.MustParsePrefix("0.0.0.0/0")),
		netipx.RangeOfPrefix(netip.MustParsePrefix("::/0")),
		netipx.MustParseIPRange("0.0.0.1-255.255.255.254"),
		netipx.MustParseIPRange("::1-ffff:ffff:ffff:ffff:ffff:ffff:ffff:fffe"),
		netipx.MustParseIPRange("::-::"),
		netipx.MustParseIPRange("255.255.255.255-255.255.255.255"),
	}
	for i := range 5000 {
		from, to := randomAddr(i%2 == 0), randomAddr(i%2 == 0)
		if to.Less(from) {
			from, to = to, from
		}
		ranges = append(ranges, netipx.IPRangeFrom(from, to))
	}

	for _, ipRange := range ranges {
		iptype := IPv6
		if ipRange.From().Is4() {
			iptype = IPv4
		}
		want := ipRange.Prefixes()
		got := ipRangeFromNetipx(ipRange).appendPrefixes(nil, iptype)
		if !slices.Equal(got, want) {
			t.Fatalf("appendPrefixes(%s) = %v, want %v", ipRange, got, want)
		}
	}
}
