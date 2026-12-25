package lib

import (
	"encoding/binary"
	"math/bits"
	"net/netip"
	"slices"
	"sort"

	"go4.org/netipx"
)

// uint128 is an IP address as a number. IPv4 addresses only use lo.
// It holds no pointer, so that slices of it are cheap to sort and
// are not scanned by the garbage collector.
type uint128 struct {
	hi, lo uint64
}

func (u uint128) cmp(v uint128) int {
	switch {
	case u.hi < v.hi:
		return -1
	case u.hi > v.hi:
		return 1
	case u.lo < v.lo:
		return -1
	case u.lo > v.lo:
		return 1
	default:
		return 0
	}
}

// next returns u+1. The caller must make sure that it doesn't overflow.
func (u uint128) next() uint128 {
	u.lo++
	if u.lo == 0 {
		u.hi++
	}
	return u
}

// prev returns u-1. The caller must make sure that it doesn't underflow.
func (u uint128) prev() uint128 {
	if u.lo == 0 {
		u.hi--
	}
	u.lo--
	return u
}

// add returns u+v, wrapping around on overflow.
func (u uint128) add(v uint128) uint128 {
	lo, carry := bits.Add64(u.lo, v.lo, 0)
	hi, _ := bits.Add64(u.hi, v.hi, carry)
	return uint128{hi: hi, lo: lo}
}

// sub returns u-v, wrapping around on underflow.
func (u uint128) sub(v uint128) uint128 {
	lo, borrow := bits.Sub64(u.lo, v.lo, 0)
	hi, _ := bits.Sub64(u.hi, v.hi, borrow)
	return uint128{hi: hi, lo: lo}
}

func (u uint128) trailingZeros() int {
	if u.lo != 0 {
		return bits.TrailingZeros64(u.lo)
	}
	return 64 + bits.TrailingZeros64(u.hi)
}

// bitLen returns the minimum number of bits required to represent u.
func (u uint128) bitLen() int {
	if u.hi != 0 {
		return 64 + bits.Len64(u.hi)
	}
	return bits.Len64(u.lo)
}

// ipRange is an inclusive range of IP addresses of the same IP type.
type ipRange struct {
	from, to uint128
}

func compareIPRange(a, b ipRange) int {
	if c := a.from.cmp(b.from); c != 0 {
		return c
	}
	return a.to.cmp(b.to)
}

func uint128FromAddr(addr netip.Addr) uint128 {
	if addr.Is4() {
		a4 := addr.As4()
		return uint128{lo: uint64(binary.BigEndian.Uint32(a4[:]))}
	}
	a16 := addr.As16()
	return uint128{
		hi: binary.BigEndian.Uint64(a16[:8]),
		lo: binary.BigEndian.Uint64(a16[8:]),
	}
}

func (u uint128) addr(iptype IPType) netip.Addr {
	if iptype == IPv4 {
		var a4 [4]byte
		binary.BigEndian.PutUint32(a4[:], uint32(u.lo))
		return netip.AddrFrom4(a4)
	}
	var a16 [16]byte
	binary.BigEndian.PutUint64(a16[:8], u.hi)
	binary.BigEndian.PutUint64(a16[8:], u.lo)
	return netip.AddrFrom16(a16)
}

// ipRangeFromPrefix returns the range of IP addresses covered by a valid
// IPv4 or IPv6 (not IPv4-mapped IPv6) prefix, just like netipx.RangeOfPrefix.
func ipRangeFromPrefix(prefix netip.Prefix) ipRange {
	from := uint128FromAddr(prefix.Addr())
	bits := prefix.Bits()

	// Shifting by 64 or more bits results in 0 in Go.
	var hostMask uint128
	if prefix.Addr().Is4() {
		hostMask.lo = uint64(^uint32(0) >> bits)
	} else if bits <= 64 {
		hostMask.hi = ^uint64(0) >> bits
		hostMask.lo = ^uint64(0)
	} else {
		hostMask.lo = ^uint64(0) >> (bits - 64)
	}

	from.hi &^= hostMask.hi
	from.lo &^= hostMask.lo
	return ipRange{
		from: from,
		to:   uint128{hi: from.hi | hostMask.hi, lo: from.lo | hostMask.lo},
	}
}

func ipRangeFromNetipx(r netipx.IPRange) ipRange {
	return ipRange{from: uint128FromAddr(r.From()), to: uint128FromAddr(r.To())}
}

func (r ipRange) netipx(iptype IPType) netipx.IPRange {
	return netipx.IPRangeFrom(r.from.addr(iptype), r.to.addr(iptype))
}

// appendPrefixes appends the prefixes which cover exactly r to dst, in
// ascending order, just like netipx.IPRange.AppendPrefixes but without recursion.
func (r ipRange) appendPrefixes(dst []netip.Prefix, iptype IPType) []netip.Prefix {
	width := 128
	if iptype == IPv4 {
		width = 32
	}

	from := r.from
	for {
		// The next prefix is the largest block of addresses which starts at
		// from: its size, 2^hostBits, is limited by the alignment of from
		// and by the number of the remaining addresses.
		hostBits := min(from.trailingZeros(), width)
		if remaining := r.to.sub(from).next(); remaining != (uint128{}) {
			hostBits = min(hostBits, remaining.bitLen()-1)
		}
		dst = append(dst, netip.PrefixFrom(from.addr(iptype), width-hostBits))

		if hostBits == 128 {
			return dst
		}
		size := uint128{lo: 1 << hostBits}
		if hostBits >= 64 {
			size = uint128{hi: 1 << (hostBits - 64)}
		}
		last := from.add(size).prev()
		if last == r.to {
			return dst
		}
		from = last.next()
	}
}

// rangeSet is a set of IP addresses of the same IP type.
//
// It does what netipx.IPSetBuilder does for the operations entry needs,
// but much cheaper: adding is a plain append of a pointer-free value,
// the ranges are sorted without reflection, and removing ranges does not
// require sorting all the ranges again.
type rangeSet struct {
	ranges []ipRange
	// dirty reports whether ranges may be unsorted, overlapping or adjacent.
	dirty bool
}

func (s *rangeSet) add(r ipRange) {
	if n := len(s.ranges); n > 0 && !s.dirty {
		// Sorted input, which is the common case, keeps the set normalized.
		last := s.ranges[n-1].to
		if r.from.cmp(last) <= 0 || last.next() == r.from {
			s.dirty = true
		}
	}
	s.ranges = append(s.ranges, r)
}

func (s *rangeSet) addNetipxRanges(ranges []netipx.IPRange) {
	s.ranges = slices.Grow(s.ranges, len(ranges))
	for _, r := range ranges {
		s.add(ipRangeFromNetipx(r))
	}
}

// normalize sorts the ranges, and merges the overlapping and adjacent ones.
func (s *rangeSet) normalize() {
	if !s.dirty {
		return
	}
	s.dirty = false

	slices.SortFunc(s.ranges, compareIPRange)

	merged := s.ranges[:1]
	for _, r := range s.ranges[1:] {
		last := &merged[len(merged)-1]
		switch {
		case r.from.cmp(last.to) <= 0: // overlapping
			if r.to.cmp(last.to) > 0 {
				last.to = r.to
			}
		case last.to.next() == r.from: // adjacent
			last.to = r.to
		default:
			merged = append(merged, r)
		}
	}
	s.ranges = merged
}

// remove removes all the IP addresses of r from the set.
func (s *rangeSet) remove(r ipRange) {
	s.normalize()

	// The ranges in [start, end) overlap with r.
	start := sort.Search(len(s.ranges), func(i int) bool {
		return s.ranges[i].to.cmp(r.from) >= 0
	})
	end := start

	var remnants [2]ipRange
	n := 0
	for ; end < len(s.ranges) && s.ranges[end].from.cmp(r.to) <= 0; end++ {
		x := s.ranges[end]
		if x.from.cmp(r.from) < 0 {
			remnants[n] = ipRange{from: x.from, to: r.from.prev()}
			n++
		}
		if x.to.cmp(r.to) > 0 {
			remnants[n] = ipRange{from: r.to.next(), to: x.to}
			n++
		}
	}

	if start == end {
		return
	}
	s.ranges = slices.Replace(s.ranges, start, end, remnants[:n]...)
}

// removeNetipxRanges removes all the IP addresses of the given ranges,
// which must be sorted and must not overlap, from the set.
func (s *rangeSet) removeNetipxRanges(ranges []netipx.IPRange) {
	if len(ranges) == 0 || len(s.ranges) == 0 {
		return
	}
	s.normalize()

	removal := make([]ipRange, 0, len(ranges))
	for _, r := range ranges {
		removal = append(removal, ipRangeFromNetipx(r))
	}

	result := make([]ipRange, 0, len(s.ranges))
	j := 0
	for _, x := range s.ranges {
		for j < len(removal) && removal[j].to.cmp(x.from) < 0 {
			j++
		}

		alive := true
		for k := j; k < len(removal) && removal[k].from.cmp(x.to) <= 0; k++ {
			if removal[k].from.cmp(x.from) > 0 {
				result = append(result, ipRange{from: x.from, to: removal[k].from.prev()})
			}
			if removal[k].to.cmp(x.to) >= 0 {
				alive = false
				break
			}
			x.from = removal[k].to.next()
		}
		if alive {
			result = append(result, x)
		}
	}
	s.ranges = result
}

// containsIPRange reports whether one of the given ranges, which must be
// sorted and must neither overlap nor be adjacent, covers [from, to].
func containsIPRange(ranges []netipx.IPRange, from, to netip.Addr) bool {
	i := sort.Search(len(ranges), func(i int) bool {
		return ranges[i].To().Compare(from) >= 0
	})
	return i < len(ranges) && ranges[i].From().Compare(from) <= 0 && to.Compare(ranges[i].To()) <= 0
}
