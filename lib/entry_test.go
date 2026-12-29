package lib

import (
	"net"
	"net/netip"
	"slices"
	"testing"

	"go4.org/netipx"
)

// newTestEntry returns the concrete entry so that tests can reach its internals.
func newTestEntry(name string) *entry {
	return NewEntry(name).(*entry)
}

func TestNewEntry(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"cn", "CN"},
		{"  Private \t", "PRIVATE"},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			e := newTestEntry(tt.input)
			if got := e.GetName(); got != tt.want {
				t.Errorf("GetName() = %q, want %q", got, tt.want)
			}
			if e.HasIPv4Builder() || e.HasIPv6Builder() || e.hasIPv4Set() || e.hasIPv6Set() || e.IsFinalized() {
				t.Error("new entry should be empty")
			}
		})
	}
}

func TestEntryProcessPrefix(t *testing.T) {
	v4 := netip.MustParseAddr("1.2.3.4")
	v6 := netip.MustParseAddr("2001:db8::1")
	mapped := netip.MustParseAddr("::ffff:1.2.3.4")

	tests := []struct {
		name     string
		input    any
		want     string
		wantType IPType
		wantErr  error
	}{
		// string: IPv4
		{"string ipv4", "1.2.3.4", "1.2.3.4/32", IPv4, nil},
		{"string ipv4 cidr masked", "1.2.3.4/24", "1.2.3.0/24", IPv4, nil},
		{"string ipv4 /0", "1.2.3.4/0", "0.0.0.0/0", IPv4, nil},
		{"string ipv4 /32", "1.2.3.4/32", "1.2.3.4/32", IPv4, nil},
		{"string ipv4 with spaces and comment", "  1.2.3.4  # comment", "1.2.3.4/32", IPv4, nil},
		{"string ipv4 cidr with // comment", "10.0.0.0/8 // private", "10.0.0.0/8", IPv4, nil},
		{"string ipv4 with /* comment", "10.0.0.1 /* c */", "10.0.0.1/32", IPv4, nil},
		{"string ipv4 bits too large", "1.2.3.4/33", "", "", ErrInvalidCIDR},
		{"string ipv4 negative bits", "1.2.3.4/-1", "", "", ErrInvalidCIDR},
		{"string ipv4 non-numeric bits", "1.2.3.4/abc", "", "", ErrInvalidCIDR},
		{"string malformed ipv4", "1.2.3", "", "", ErrInvalidIP},
		{"string malformed ipv4 octet", "256.1.1.1", "", "", ErrInvalidIP},
		{"string malformed ipv4 cidr", "256.1.1.1/24", "", "", ErrInvalidCIDR},
		// string: IPv6
		{"string ipv6", "2001:db8::1", "2001:db8::1/128", IPv6, nil},
		{"string ipv6 cidr masked", "2001:db8::1/32", "2001:db8::/32", IPv6, nil},
		{"string ipv6 /0", "2001:db8::1/0", "::/0", IPv6, nil},
		{"string ipv6 bits too large", "2001:db8::/129", "", "", ErrInvalidCIDR},
		{"string malformed ipv6", "2001:db8:::1", "", "", ErrInvalidIP},
		{"string malformed ipv6 cidr", "2001:zz8::/32", "", "", ErrInvalidCIDR},
		// string: IPv4-mapped IPv6
		{"string mapped ip", "::ffff:1.2.3.4", "1.2.3.4/32", IPv4, nil},
		{"string mapped ip hex form", "::ffff:102:304", "1.2.3.4/32", IPv4, nil},
		{"string mapped cidr /128", "::ffff:1.2.3.4/128", "1.2.3.4/32", IPv4, nil},
		{"string mapped cidr /120", "::ffff:1.2.3.4/120", "1.2.3.0/24", IPv4, nil},
		{"string mapped cidr /104", "::ffff:1.2.3.4/104", "1.0.0.0/8", IPv4, nil},
		{"string mapped cidr /96", "::ffff:1.2.3.4/96", "0.0.0.0/0", IPv4, nil},
		{"string mapped cidr /95 too small", "::ffff:1.2.3.4/95", "", "", ErrInvalidPrefix},
		{"string mapped cidr /0 too small", "::ffff:1.2.3.4/0", "", "", ErrInvalidPrefix},
		{"string mapped cidr /129 too large", "::ffff:1.2.3.4/129", "", "", ErrInvalidCIDR},
		{"string malformed mapped ip", "::ffff:1.2.3", "", "", ErrInvalidIP},
		{"string malformed mapped ip octet", "::ffff:1.2.3.256", "", "", ErrInvalidIP},
		{"string malformed mapped cidr", "::ffff:1.2.3/120", "", "", ErrInvalidCIDR},
		// string: comment lines
		{"string empty", "", "", "", ErrCommentLine},
		{"string spaces", "   ", "", "", ErrCommentLine},
		{"string hash comment", "# 1.1.1.1", "", "", ErrCommentLine},
		{"string slash comment", "// 1.1.1.1", "", "", ErrCommentLine},
		{"string block comment", "/* 1.1.1.1 */", "", "", ErrCommentLine},
		// *string
		{"*string valid", new("::ffff:10.0.0.1/104"), "10.0.0.0/8", IPv4, nil},
		{"*string nil", (*string)(nil), "", "", ErrInvalidPrefixType},
		// net.IP
		{"net.IP ipv4 4-byte", net.IPv4(1, 2, 3, 4).To4(), "1.2.3.4/32", IPv4, nil},
		{"net.IP ipv4 16-byte mapped", net.ParseIP("1.2.3.4"), "1.2.3.4/32", IPv4, nil},
		{"net.IP explicit mapped", net.ParseIP("::ffff:5.6.7.8"), "5.6.7.8/32", IPv4, nil},
		{"net.IP ipv6", net.ParseIP("2001:db8::1"), "2001:db8::1/128", IPv6, nil},
		{"net.IP malformed length", net.IP{1, 2, 3}, "", "", ErrInvalidIP},
		{"net.IP nil", net.IP(nil), "", "", ErrInvalidIP},
		{"*net.IP valid", new(net.ParseIP("2001:db8::2")), "2001:db8::2/128", IPv6, nil},
		{"*net.IP nil", (*net.IP)(nil), "", "", ErrInvalidPrefixType},
		// net.IPNet
		{"net.IPNet ipv4", net.IPNet{IP: net.IP{1, 2, 3, 4}, Mask: net.CIDRMask(24, 32)}, "1.2.3.0/24", IPv4, nil},
		{"net.IPNet ipv4 16-byte ip 32-bit mask", net.IPNet{IP: net.ParseIP("1.2.3.4"), Mask: net.CIDRMask(16, 32)}, "1.2.0.0/16", IPv4, nil},
		{"net.IPNet mapped /120", net.IPNet{IP: net.ParseIP("::ffff:1.2.3.4"), Mask: net.CIDRMask(120, 128)}, "1.2.3.0/24", IPv4, nil},
		{"net.IPNet mapped /96", net.IPNet{IP: net.ParseIP("::ffff:1.2.3.4"), Mask: net.CIDRMask(96, 128)}, "0.0.0.0/0", IPv4, nil},
		{"net.IPNet mapped /95 too small", net.IPNet{IP: net.ParseIP("::ffff:1.2.3.4"), Mask: net.CIDRMask(95, 128)}, "", "", ErrInvalidPrefix},
		{"net.IPNet mapped /0 too small", net.IPNet{IP: net.ParseIP("::ffff:1.2.3.4"), Mask: net.CIDRMask(0, 128)}, "", "", ErrInvalidPrefix},
		{"net.IPNet ipv6", net.IPNet{IP: net.ParseIP("2001:db8::1"), Mask: net.CIDRMask(48, 128)}, "2001:db8::/48", IPv6, nil},
		{"net.IPNet ipv4 ip with 128-bit mask", net.IPNet{IP: net.IP{1, 2, 3, 4}, Mask: net.CIDRMask(64, 128)}, "", "", ErrInvalidIPNet},
		{"net.IPNet ipv6 ip with 32-bit mask", net.IPNet{IP: net.ParseIP("2001:db8::1"), Mask: net.CIDRMask(24, 32)}, "", "", ErrInvalidIPNet},
		{"net.IPNet non-canonical mask", net.IPNet{IP: net.IP{1, 2, 3, 4}, Mask: net.IPMask{255, 0, 255, 0}}, "", "", ErrInvalidIPNet},
		{"net.IPNet malformed ip", net.IPNet{IP: net.IP{1, 2}, Mask: net.CIDRMask(8, 32)}, "", "", ErrInvalidIPNet},
		{"*net.IPNet valid", &net.IPNet{IP: net.IP{10, 1, 2, 3}, Mask: net.CIDRMask(8, 32)}, "10.0.0.0/8", IPv4, nil},
		{"*net.IPNet nil", (*net.IPNet)(nil), "", "", ErrInvalidPrefixType},
		// netip.Addr
		{"netip.Addr ipv4", v4, "1.2.3.4/32", IPv4, nil},
		{"netip.Addr ipv6", v6, "2001:db8::1/128", IPv6, nil},
		{"netip.Addr mapped", mapped, "1.2.3.4/32", IPv4, nil},
		{"netip.Addr zero", netip.Addr{}, "", "", ErrInvalidIPType},
		{"*netip.Addr valid", &v6, "2001:db8::1/128", IPv6, nil},
		{"*netip.Addr nil", (*netip.Addr)(nil), "", "", ErrInvalidPrefixType},
		// netip.Prefix
		{"netip.Prefix ipv4", netip.PrefixFrom(v4, 16), "1.2.0.0/16", IPv4, nil},
		{"netip.Prefix ipv4 invalid bits", netip.PrefixFrom(v4, 33), "", "", ErrInvalidPrefix},
		{"netip.Prefix ipv6", netip.PrefixFrom(v6, 64), "2001:db8::/64", IPv6, nil},
		{"netip.Prefix ipv6 invalid bits", netip.PrefixFrom(v6, 129), "", "", ErrInvalidPrefix},
		{"netip.Prefix mapped /128", netip.PrefixFrom(mapped, 128), "1.2.3.4/32", IPv4, nil},
		{"netip.Prefix mapped /112", netip.PrefixFrom(mapped, 112), "1.2.0.0/16", IPv4, nil},
		{"netip.Prefix mapped /96", netip.PrefixFrom(mapped, 96), "0.0.0.0/0", IPv4, nil},
		{"netip.Prefix mapped /95 too small", netip.PrefixFrom(mapped, 95), "", "", ErrInvalidPrefix},
		{"netip.Prefix mapped invalid bits", netip.PrefixFrom(mapped, 129), "", "", ErrInvalidPrefix},
		{"netip.Prefix zero", netip.Prefix{}, "", "", ErrInvalidIPType},
		{"*netip.Prefix valid", new(netip.MustParsePrefix("::ffff:192.168.1.1/120")), "192.168.1.0/24", IPv4, nil},
		{"*netip.Prefix nil", (*netip.Prefix)(nil), "", "", ErrInvalidPrefixType},
		// unsupported
		{"unsupported int", 123, "", "", ErrInvalidPrefixType},
		{"unsupported nil", nil, "", "", ErrInvalidPrefixType},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			got, gotType, err := e.processPrefix(tt.input)
			assertErr(t, err, tt.wantErr, tt.wantErr != nil)
			if tt.wantErr != nil {
				if got != nil || gotType != "" {
					t.Fatalf("expected nil prefix and empty type on error, got %v %q", got, gotType)
				}
				return
			}
			if got.String() != tt.want {
				t.Errorf("prefix = %s, want %s", got, tt.want)
			}
			if gotType != tt.wantType {
				t.Errorf("type = %q, want %q", gotType, tt.wantType)
			}
		})
	}
}

func TestEntryAddRemovePrefixMergeSplit(t *testing.T) {
	tests := []struct {
		name   string
		add    []any
		remove []string
		want   []string
	}{
		{
			name: "ipv4 merge two /24 into /23",
			add:  []any{"192.168.0.3/24", "192.168.1.5/24"},
			want: []string{"192.168.0.0/23"},
		},
		{
			name:   "ipv4 split /23 into /24",
			add:    []any{"192.168.0.0/23"},
			remove: []string{"192.168.1.5/24"},
			want:   []string{"192.168.0.0/24"},
		},
		{
			name:   "ipv4 split /23 into multiple prefixes",
			add:    []any{"192.168.0.0/23"},
			remove: []string{"192.168.0.128/25"},
			want:   []string{"192.168.0.0/25", "192.168.1.0/24"},
		},
		{
			name:   "ipv4 remove single ip",
			add:    []any{"10.0.0.0/30"},
			remove: []string{"10.0.0.0"},
			want:   []string{"10.0.0.1/32", "10.0.0.2/31"},
		},
		{
			name: "ipv4 merge four /26 and duplicates",
			add:  []any{"10.0.0.0/26", "10.0.0.64/26", "10.0.0.128/26", "10.0.0.192/26", "10.0.0.5"},
			want: []string{"10.0.0.0/24"},
		},
		{
			name: "ipv4 non adjacent stay separate",
			add:  []any{"192.168.1.0/24", "192.168.2.0/24"},
			want: []string{"192.168.1.0/24", "192.168.2.0/24"},
		},
		{
			name: "ipv4 mapped ipv6 merges with ipv4",
			add:  []any{"::ffff:192.168.0.3/120", netip.MustParsePrefix("192.168.1.5/24")},
			want: []string{"192.168.0.0/23"},
		},
		{
			name:   "ipv4 mapped ipv6 removal splits ipv4",
			add:    []any{"192.168.0.0/23"},
			remove: []string{"::ffff:192.168.1.0/120"},
			want:   []string{"192.168.0.0/24"},
		},
		{
			name: "ipv6 merge two /33 into /32",
			add:  []any{"2001:db8::1/33", "2001:db8:8000::1/33"},
			want: []string{"2001:db8::/32"},
		},
		{
			name:   "ipv6 split /32 into /33",
			add:    []any{"2001:db8::/32"},
			remove: []string{"2001:db8:8000::/33"},
			want:   []string{"2001:db8::/33"},
		},
		{
			name:   "ipv6 split /32 into multiple prefixes",
			add:    []any{"2001:db8::/32"},
			remove: []string{"2001:db8::/34"},
			want:   []string{"2001:db8:4000::/34", "2001:db8:8000::/33"},
		},
		{
			name: "mixed ipv4 and ipv6, ipv4 first",
			add:  []any{"2001:db8::/32", "1.0.0.0/24", "1.0.1.0/24"},
			want: []string{"1.0.0.0/23", "2001:db8::/32"},
		},
		{
			name:   "remove all",
			add:    []any{"1.1.1.1", "2001:db8::1"},
			remove: []string{"1.1.1.1/32", "2001:db8::1/128"},
			want:   []string{},
		},
		{
			name:   "remove from entry without builders is no-op",
			remove: []string{"1.1.1.1", "2001:db8::1"},
			want:   []string{},
		},
		{
			name:   "comment lines ignored",
			add:    []any{"# comment", "1.1.1.1", ""},
			remove: []string{"// comment"},
			want:   []string{"1.1.1.1/32"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			for _, p := range tt.add {
				if err := e.AddPrefix(p); err != nil {
					t.Fatalf("AddPrefix(%v) error: %v", p, err)
				}
			}
			for _, p := range tt.remove {
				if err := e.RemovePrefix(p); err != nil {
					t.Fatalf("RemovePrefix(%v) error: %v", p, err)
				}
			}
			got, err := e.MarshalText()
			if len(tt.want) == 0 {
				if err == nil {
					t.Fatalf("expected error for empty entry, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, got, tt.want)
		})
	}
}

func TestEntryAddRemovePrefixErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{"malformed ip", "1.1.1", ErrInvalidIP},
		{"malformed cidr", "1.1.1.1/40", ErrInvalidCIDR},
		{"mapped prefix bits too small", "::ffff:1.1.1.1/64", ErrInvalidPrefix},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			assertErr(t, e.AddPrefix(tt.input), tt.wantErr, true)
			assertErr(t, e.RemovePrefix(tt.input), tt.wantErr, true)
			if e.HasIPv4Builder() || e.HasIPv6Builder() {
				t.Error("builders should not be created on error")
			}
		})
	}
	t.Run("unsupported type", func(t *testing.T) {
		assertErr(t, newTestEntry("t").AddPrefix(1), ErrInvalidPrefixType, true)
	})
}

func TestEntryFinalized(t *testing.T) {
	finalizers := []struct {
		name     string
		finalize func(*entry) error
	}{
		{"GetIPv4Set", func(e *entry) error { _, err := e.GetIPv4Set(); return err }},
		{"GetIPv6Set", func(e *entry) error { _, err := e.GetIPv6Set(); return err }},
		{"MarshalPrefix", func(e *entry) error { _, err := e.MarshalPrefix(); return err }},
		{"MarshalIPRange", func(e *entry) error { _, err := e.MarshalIPRange(); return err }},
		{"MarshalText", func(e *entry) error { _, err := e.MarshalText(); return err }},
	}
	for _, tt := range finalizers {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			_ = e.AddPrefix("1.1.1.0/24")
			_ = e.AddPrefix("2001:db8::/32")
			if e.IsFinalized() {
				t.Fatal("entry should not be finalized before its sets are built")
			}
			if err := tt.finalize(e); err != nil {
				t.Fatal(err)
			}
			if !e.IsFinalized() || !e.hasIPv4Set() || !e.hasIPv6Set() {
				t.Fatal("entry should be finalized with both sets built")
			}

			other := newTestEntry("test")
			_ = other.AddPrefix("1.1.2.0/24")
			_ = other.AddPrefix("2001:db8::/33")

			assertErr(t, e.AddPrefix("1.1.2.0/24"), ErrFinalEntry, true)
			assertErr(t, e.RemovePrefix("2001:db8::/33"), ErrFinalEntry, true)
			assertErr(t, e.AddPrefixesFromEntry(other), ErrFinalEntry, true)
			assertErr(t, e.RemovePrefixesFromEntry(other), ErrFinalEntry, true)
			assertErr(t, e.AddPrefixesFromEntry(e), ErrFinalEntry, true)
			assertErr(t, e.RemovePrefixesFromEntry(e), ErrFinalEntry, true)

			got, err := e.MarshalText()
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, got, []string{"1.1.1.0/24", "2001:db8::/32"})
		})
	}
}

func TestEntrySetBuilder(t *testing.T) {
	newFull := func() *entry {
		e := newTestEntry("test")
		_ = e.AddPrefix("1.1.1.0/24")
		_ = e.AddPrefix("2001:db8::/32")
		return e
	}
	builderOf := func(prefix string) *netipx.IPSetBuilder {
		b := new(netipx.IPSetBuilder)
		b.AddPrefix(netip.MustParsePrefix(prefix))
		return b
	}
	tests := []struct {
		name      string
		finalize  bool
		set       func(*entry)
		want      []string
		wantFinal bool
	}{
		{"nil ipv4", false, func(e *entry) { e.SetIPv4Builder(nil) }, []string{"2001:db8::/32"}, false},
		{"nil ipv6", false, func(e *entry) { e.SetIPv6Builder(nil) }, []string{"1.1.1.0/24"}, false},
		{"nil ipv4 on finalized entry", true, func(e *entry) { e.SetIPv4Builder(nil) }, []string{"2001:db8::/32"}, true},
		{"nil ipv6 on finalized entry", true, func(e *entry) { e.SetIPv6Builder(nil) }, []string{"1.1.1.0/24"}, true},
		{"replace ipv4", false, func(e *entry) { e.SetIPv4Builder(builderOf("10.0.0.0/8")) }, []string{"10.0.0.0/8", "2001:db8::/32"}, false},
		{"replace ipv6", false, func(e *entry) { e.SetIPv6Builder(builderOf("2001:db9::/32")) }, []string{"1.1.1.0/24", "2001:db9::/32"}, false},
		{"replace ipv4 on finalized entry", true, func(e *entry) { e.SetIPv4Builder(builderOf("10.0.0.0/8")) }, []string{"10.0.0.0/8", "2001:db8::/32"}, false},
		{"replace ipv6 on finalized entry", true, func(e *entry) { e.SetIPv6Builder(builderOf("2001:db9::/32")) }, []string{"1.1.1.0/24", "2001:db9::/32"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newFull()
			if tt.finalize {
				if _, err := e.MarshalText(); err != nil {
					t.Fatal(err)
				}
			}
			tt.set(e)
			if e.IsFinalized() != tt.wantFinal {
				t.Fatalf("IsFinalized() = %v, want %v", e.IsFinalized(), tt.wantFinal)
			}
			got, err := e.MarshalText()
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, got, tt.want)
		})
	}
}

func TestEntryAddRemovePrefixesFromEntry(t *testing.T) {
	base := []string{"192.168.0.0/24", "2001:db8::/33"}
	other := []string{"192.168.1.0/24", "2001:db8:8000::/33"}
	tests := []struct {
		name   string
		base   []string
		other  []string
		remove bool
		opts   []IgnoreIPOption
		want   []string
	}{
		{"add both", base, other, false, nil, []string{"192.168.0.0/23", "2001:db8::/32"}},
		{"add nil option", base, other, false, []IgnoreIPOption{nil}, []string{"192.168.0.0/23", "2001:db8::/32"}},
		{"add ignore ipv4", base, other, false, []IgnoreIPOption{IgnoreIPv4}, []string{"192.168.0.0/24", "2001:db8::/32"}},
		{"add ignore ipv6", base, other, false, []IgnoreIPOption{IgnoreIPv6}, []string{"192.168.0.0/23", "2001:db8::/33"}},
		{"add into empty entry", nil, other, false, nil, other},
		{"add empty entry", base, nil, false, nil, base},
		{"remove both", []string{"192.168.0.0/23", "2001:db8::/32"}, other, true, nil, base},
		{"remove ignore ipv4", []string{"192.168.0.0/23", "2001:db8::/32"}, other, true, []IgnoreIPOption{IgnoreIPv4}, []string{"192.168.0.0/23", "2001:db8::/33"}},
		{"remove ignore ipv6", []string{"192.168.0.0/23", "2001:db8::/32"}, other, true, []IgnoreIPOption{IgnoreIPv6}, []string{"192.168.0.0/24", "2001:db8::/32"}},
		{"remove from empty entry", nil, other, true, nil, nil},
		{"remove empty entry", base, nil, true, nil, base},
	}
	fill := func(name string, prefixes []string) *entry {
		e := newTestEntry(name)
		for _, p := range prefixes {
			if err := e.AddPrefix(p); err != nil {
				t.Fatal(err)
			}
		}
		return e
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := fill("test", tt.base)
			e2 := fill(" Test ", tt.other)
			var err error
			if tt.remove {
				err = e.RemovePrefixesFromEntry(e2, tt.opts...)
			} else {
				err = e.AddPrefixesFromEntry(e2, tt.opts...)
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := e.MarshalText()
			if len(tt.want) == 0 {
				if err == nil {
					t.Fatalf("expected error for empty entry, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, got, tt.want)
		})
	}
}

type embeddedEntry struct{ Entry }

func TestEntryAddRemovePrefixesFromEntryErrors(t *testing.T) {
	tests := []struct {
		name    string
		other   func() Entry
		wantErr error
	}{
		{"nil entry", func() Entry { return nil }, ErrInvalidEntry},
		{"typed-nil entry", func() Entry { return (*embeddedEntry)(nil) }, ErrInvalidEntry},
		{"empty name", func() Entry { return NewEntry(" ") }, ErrInvalidEntryName},
		{"name mismatch", func() Entry { return NewEntry("other") }, nil},
		{"broken ipv4 builder", func() Entry {
			e := NewEntry("test")
			e.SetIPv4Builder(brokenBuilder())
			return e
		}, nil},
		{"broken ipv6 builder", func() Entry {
			e := NewEntry("test")
			e.SetIPv6Builder(brokenBuilder())
			return e
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			_ = e.AddPrefix("1.1.1.1")
			assertErr(t, e.AddPrefixesFromEntry(tt.other()), tt.wantErr, true)
			assertErr(t, e.RemovePrefixesFromEntry(tt.other()), tt.wantErr, true)
			got, err := e.MarshalText()
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, got, []string{"1.1.1.1/32"})
		})
	}
}

func TestEntryGetIPSet(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*entry)
		want4 []string
		want6 []string
		err4  bool
		err6  bool
	}{
		{"empty", func(*entry) {}, nil, nil, true, true},
		{"ipv4 only", func(e *entry) { _ = e.AddPrefix("1.1.1.1/24") }, []string{"1.1.1.0/24"}, nil, false, true},
		{"ipv6 only", func(e *entry) { _ = e.AddPrefix("2001:db8::1/64") }, nil, []string{"2001:db8::/64"}, true, false},
		{"both", func(e *entry) {
			_ = e.AddPrefix("::ffff:1.1.1.1")
			_ = e.AddPrefix("2001:db8::1")
		}, []string{"1.1.1.1/32"}, []string{"2001:db8::1/128"}, false, false},
		{"broken ipv4 builder", func(e *entry) { e.ipv4Builder = brokenBuilder() }, nil, nil, true, true},
		{"broken ipv6 builder", func(e *entry) { e.ipv6Builder = brokenBuilder() }, nil, nil, true, true},
	}
	toStrings := func(s *netipx.IPSet) []string {
		out := []string{}
		for _, p := range s.Prefixes() {
			out = append(out, p.String())
		}
		return out
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			tt.setup(e)
			s4, err := e.GetIPv4Set()
			assertErr(t, err, nil, tt.err4)
			if !tt.err4 {
				assertStrings(t, toStrings(s4), tt.want4)
			}
			// IPSetBuilder errors are consumed by IPSet(), so rebuild the entry.
			e = newTestEntry("test")
			tt.setup(e)
			s6, err := e.GetIPv6Set()
			assertErr(t, err, nil, tt.err6)
			if !tt.err6 {
				assertStrings(t, toStrings(s6), tt.want6)
			}
		})
	}
}

func TestEntryMarshal(t *testing.T) {
	full := func(e *entry) {
		for _, p := range []string{"192.168.0.3/24", "192.168.1.5/24", "10.0.0.1", "2001:db8::/33", "2001:db8:8000::/33"} {
			_ = e.AddPrefix(p)
		}
	}
	tests := []struct {
		name       string
		setup      func(*entry)
		opts       []IgnoreIPOption
		wantText   []string
		wantRanges []string
		wantErr    bool
	}{
		{
			name:       "all",
			setup:      full,
			wantText:   []string{"10.0.0.1/32", "192.168.0.0/23", "2001:db8::/32"},
			wantRanges: []string{"10.0.0.1-10.0.0.1", "192.168.0.0-192.168.1.255", "2001:db8::-2001:db8:ffff:ffff:ffff:ffff:ffff:ffff"},
		},
		{
			name:       "nil option ignored",
			setup:      full,
			opts:       []IgnoreIPOption{nil},
			wantText:   []string{"10.0.0.1/32", "192.168.0.0/23", "2001:db8::/32"},
			wantRanges: []string{"10.0.0.1-10.0.0.1", "192.168.0.0-192.168.1.255", "2001:db8::-2001:db8:ffff:ffff:ffff:ffff:ffff:ffff"},
		},
		{
			name:       "ignore ipv4",
			setup:      full,
			opts:       []IgnoreIPOption{IgnoreIPv4},
			wantText:   []string{"2001:db8::/32"},
			wantRanges: []string{"2001:db8::-2001:db8:ffff:ffff:ffff:ffff:ffff:ffff"},
		},
		{
			name:       "ignore ipv6",
			setup:      full,
			opts:       []IgnoreIPOption{IgnoreIPv4, IgnoreIPv6},
			wantText:   []string{"10.0.0.1/32", "192.168.0.0/23"},
			wantRanges: []string{"10.0.0.1-10.0.0.1", "192.168.0.0-192.168.1.255"},
		},
		{name: "empty entry", setup: func(*entry) {}, wantErr: true},
		{name: "ignore only present type", setup: func(e *entry) { _ = e.AddPrefix("1.1.1.1") }, opts: []IgnoreIPOption{IgnoreIPv4}, wantErr: true},
		{name: "broken builder", setup: func(e *entry) { e.ipv4Builder = brokenBuilder() }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			tt.setup(e)

			text, err := e.MarshalText(tt.opts...)
			assertErr(t, err, nil, tt.wantErr)
			if !tt.wantErr {
				assertStrings(t, text, tt.wantText)
			}

			// IPSetBuilder errors are consumed by IPSet(), so rebuild the entry.
			e = newTestEntry("test")
			tt.setup(e)
			prefixes, err := e.MarshalPrefix(tt.opts...)
			assertErr(t, err, nil, tt.wantErr)
			if !tt.wantErr {
				got := make([]string, 0, len(prefixes))
				for _, p := range prefixes {
					got = append(got, p.String())
				}
				assertStrings(t, got, tt.wantText)
			}

			e = newTestEntry("test")
			tt.setup(e)
			ranges, err := e.MarshalIPRange(tt.opts...)
			assertErr(t, err, nil, tt.wantErr)
			if !tt.wantErr {
				got := make([]string, 0, len(ranges))
				for _, r := range ranges {
					got = append(got, r.String())
				}
				assertStrings(t, got, tt.wantRanges)
			}
		})
	}
}

func TestEntryGetDisabledIPTypes(t *testing.T) {
	tests := []struct {
		name  string
		opts  []IgnoreIPOption
		want4 bool
		want6 bool
	}{
		{"no options", nil, false, false},
		{"nil option", []IgnoreIPOption{nil}, false, false},
		{"ignore ipv4", []IgnoreIPOption{IgnoreIPv4}, true, false},
		{"ignore ipv6", []IgnoreIPOption{IgnoreIPv6}, false, true},
		{"last option wins", []IgnoreIPOption{IgnoreIPv6, IgnoreIPv4}, true, false},
		{"nil does not override", []IgnoreIPOption{IgnoreIPv6, nil}, false, true},
		{"unknown type", []IgnoreIPOption{func() IPType { return "bad" }}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got4, got6 := newTestEntry("test").getDisabledIPTypes(tt.opts...)
			if got4 != tt.want4 || got6 != tt.want6 {
				t.Errorf("got (%v, %v), want (%v, %v)", got4, got6, tt.want4, tt.want6)
			}
		})
	}
}

func TestEntryAddRemovePrefixesFromItself(t *testing.T) {
	all := []string{"1.1.1.0/24", "2001:db8::/32"}
	tests := []struct {
		name   string
		remove bool
		opts   []IgnoreIPOption
		want   []string
	}{
		{"add", false, nil, all},
		{"add ignore ipv4", false, []IgnoreIPOption{IgnoreIPv4}, all},
		{"add ignore ipv6", false, []IgnoreIPOption{IgnoreIPv6}, all},
		{"remove", true, nil, nil},
		{"remove ignore ipv4", true, []IgnoreIPOption{IgnoreIPv4}, []string{"1.1.1.0/24"}},
		{"remove ignore ipv6", true, []IgnoreIPOption{IgnoreIPv6}, []string{"2001:db8::/32"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			for _, p := range all {
				if err := e.AddPrefix(p); err != nil {
					t.Fatal(err)
				}
			}

			var err error
			if tt.remove {
				err = e.RemovePrefixesFromEntry(e, tt.opts...)
			} else {
				err = e.AddPrefixesFromEntry(e, tt.opts...)
			}
			if err != nil {
				t.Fatal(err)
			}
			if e.IsFinalized() {
				t.Fatal("entry should stay modifiable")
			}

			got, err := e.MarshalText()
			if len(tt.want) == 0 {
				if err == nil {
					t.Fatalf("expected error for empty entry, got %v", got)
				}
				if e.HasIPv4Builder() || e.HasIPv6Builder() {
					t.Fatal("emptied entry should have no builders")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, got, tt.want)
		})
	}
}

func TestEntryRemoveKeepsMissingBuilders(t *testing.T) {
	other := newTestEntry("test")
	_ = other.AddPrefix("1.1.1.0/24")
	_ = other.AddPrefix("2001:db8::/32")

	e := newTestEntry("test")
	if err := e.RemovePrefixesFromEntry(other); err != nil {
		t.Fatal(err)
	}
	if e.HasIPv4Builder() || e.HasIPv6Builder() {
		t.Fatal("removing prefixes should not create builders")
	}
}

func TestEntryPrefixFromIPNetAndPrefix(t *testing.T) {
	tests := []struct {
		name    string
		src     any
		want    string
		wantErr error
	}{
		{"ipv4 net is masked", net.IPNet{IP: net.IP{192, 168, 1, 77}, Mask: net.CIDRMask(24, 32)}, "192.168.1.0/24", nil},
		{"ipv4-mapped net with ipv4 mask", net.IPNet{IP: net.ParseIP("192.168.1.77"), Mask: net.CIDRMask(24, 32)}, "192.168.1.0/24", nil},
		{"ipv4-mapped net with ipv6 mask", net.IPNet{IP: net.ParseIP("192.168.1.77"), Mask: net.CIDRMask(120, 128)}, "192.168.1.0/24", nil},
		{"ipv4-mapped net with short ipv6 mask", net.IPNet{IP: net.ParseIP("192.168.1.77"), Mask: net.CIDRMask(64, 128)}, "", ErrInvalidPrefix},
		{"ipv6 net is masked", net.IPNet{IP: net.ParseIP("2001:db8::1"), Mask: net.CIDRMask(32, 128)}, "2001:db8::/32", nil},
		{"ipv6 net with ipv4 mask", net.IPNet{IP: net.ParseIP("2001:db8::1"), Mask: net.CIDRMask(24, 32)}, "", ErrInvalidIPNet},
		{"ipv4 net with ipv6 mask", net.IPNet{IP: net.IP{192, 168, 1, 77}, Mask: net.CIDRMask(120, 128)}, "", ErrInvalidIPNet},
		{"net with non-canonical mask", net.IPNet{IP: net.IP{192, 168, 1, 77}, Mask: net.IPMask{255, 0, 255, 0}}, "", ErrInvalidIPNet},
		{"net with invalid ip", net.IPNet{IP: net.IP{1, 2, 3}, Mask: net.CIDRMask(24, 32)}, "", ErrInvalidIPNet},
		{"ipv4-mapped prefix is masked", netip.MustParsePrefix("::ffff:192.168.1.77/120"), "192.168.1.0/24", nil},
		{"ipv4-mapped prefix with short bits", netip.MustParsePrefix("::ffff:192.168.1.77/64"), "", ErrInvalidPrefix},
		{"ipv4 prefix with invalid bits", netip.PrefixFrom(netip.MustParseAddr("1.1.1.1"), 33), "", ErrInvalidPrefix},
		{"ipv6 prefix with invalid bits", netip.PrefixFrom(netip.MustParseAddr("2001:db8::1"), 129), "", ErrInvalidPrefix},
		{"invalid ip", net.IP{1, 2, 3}, "", ErrInvalidIP},
		{"ipv4-mapped ip", net.ParseIP("1.1.1.1"), "1.1.1.1/32", nil},
		{"ipv6 ip", net.ParseIP("2001:db8::1"), "2001:db8::1/128", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEntry("test")
			err := e.AddPrefix(tt.src)
			assertErr(t, err, tt.wantErr, tt.wantErr != nil)
			if tt.wantErr != nil {
				return
			}
			got, err := e.MarshalText()
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, got, []string{tt.want})
		})
	}
}

func TestEntryMarshalPrefixRepeatedly(t *testing.T) {
	marshal := func(t *testing.T, e *entry) []netip.Prefix {
		t.Helper()
		prefixes, err := e.MarshalPrefix()
		if err != nil {
			t.Fatal(err)
		}
		return prefixes
	}
	builderOf := func(cidr string) *netipx.IPSetBuilder {
		b := new(netipx.IPSetBuilder)
		b.AddPrefix(netip.MustParsePrefix(cidr))
		return b
	}
	parse := func(cidrs ...string) []netip.Prefix {
		var prefixes []netip.Prefix
		for _, cidr := range cidrs {
			prefixes = append(prefixes, netip.MustParsePrefix(cidr))
		}
		return prefixes
	}

	e := newTestEntry("test")
	e.SetIPv4Builder(builderOf("1.0.0.0/24"))
	e.SetIPv6Builder(builderOf("2400::/32"))
	want := parse("1.0.0.0/24", "2400::/32")

	got := marshal(t, e)
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	clear(got)
	if got := marshal(t, e); !slices.Equal(got, want) {
		t.Fatalf("got %v after the caller modified the previous result, want %v", got, want)
	}

	e.SetIPv4Builder(builderOf("2.0.0.0/24"))
	if got, want := marshal(t, e), parse("2.0.0.0/24", "2400::/32"); !slices.Equal(got, want) {
		t.Fatalf("got %v after replacing the IPv4 builder, want %v", got, want)
	}

	e.SetIPv6Builder(builderOf("2401::/32"))
	if err := e.AddPrefix("3.0.0.0/24"); err != nil {
		t.Fatal(err)
	}
	if got, want := marshal(t, e), parse("2.0.0.0/24", "3.0.0.0/24", "2401::/32"); !slices.Equal(got, want) {
		t.Fatalf("got %v after changing the entry, want %v", got, want)
	}
}
