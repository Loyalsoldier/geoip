package lib

import (
	"encoding/binary"
	"math/bits"
	"net/netip"

	"go4.org/netipx"
)

// appendIPSetPrefixes appends the prefixes of set to dst, and returns the extended slice.
// The appended prefixes are the same as the ones returned by set.Prefixes().
func appendIPSetPrefixes(dst []netip.Prefix, set *netipx.IPSet) []netip.Prefix {
	for _, ipRange := range set.Ranges() {
		dst = appendIPRangePrefixes(dst, ipRange)
	}

	return dst
}

// appendIPRangePrefixes appends the prefixes that cover ipRange exactly to dst,
// in ascending order, and returns the extended slice. The appended prefixes are
// the same as the ones returned by ipRange.Prefixes().
//
// An IP range is covered by taking the largest prefix that begins at the first IP
// of the range and does not go beyond the last IP of the range, and repeating it
// for the rest of the range. There is only one way to cover a range with the fewest
// prefixes, so the result does not depend on how it is worked out.
//
// Unlike ipRange.Prefixes(), no memory is allocated for each range.
func appendIPRangePrefixes(dst []netip.Prefix, ipRange netipx.IPRange) []netip.Prefix {
	if !ipRange.IsValid() {
		return dst
	}

	if ipRange.From().Is4() {
		from := ipRange.From().As4()
		to := ipRange.To().As4()
		return appendIPv4RangePrefixes(dst, binary.BigEndian.Uint32(from[:]), binary.BigEndian.Uint32(to[:]))
	}

	from := ipRange.From().As16()
	to := ipRange.To().As16()
	return appendIPv6RangePrefixes(
		dst,
		binary.BigEndian.Uint64(from[:8]), binary.BigEndian.Uint64(from[8:]),
		binary.BigEndian.Uint64(to[:8]), binary.BigEndian.Uint64(to[8:]),
	)
}

func appendIPv4RangePrefixes(dst []netip.Prefix, from, to uint32) []netip.Prefix {
	// 64-bit integers are used so that neither the size of
	// the range nor the next IP overflows.
	next, last := uint64(from), uint64(to)
	for next <= last {
		// The number of host bits is limited by the alignment of the first IP,
		// and by the number of IPs left in the range.
		hostBits := min(32, bits.TrailingZeros64(next))
		hostBits = min(hostBits, bits.Len64(last-next+1)-1)

		var ip [4]byte
		binary.BigEndian.PutUint32(ip[:], uint32(next))
		dst = append(dst, netip.PrefixFrom(netip.AddrFrom4(ip), 32-hostBits))

		next += 1 << hostBits
	}

	return dst
}

func appendIPv6RangePrefixes(dst []netip.Prefix, fromHi, fromLo, toHi, toLo uint64) []netip.Prefix {
	nextHi, nextLo := fromHi, fromLo
	for {
		// The number of host bits allowed by the alignment of the first IP.
		hostBits := 128
		switch {
		case nextLo != 0:
			hostBits = bits.TrailingZeros64(nextLo)
		case nextHi != 0:
			hostBits = 64 + bits.TrailingZeros64(nextHi)
		}

		// The number of host bits allowed by the number of IPs left in the range,
		// which is one more than the difference between the last IP and the first IP.
		// The whole IPv6 address space is the only range of which the number
		// of IPs does not fit in 128 bits.
		diffLo, borrow := bits.Sub64(toLo, nextLo, 0)
		diffHi, _ := bits.Sub64(toHi, nextHi, borrow)
		sizeLo, carry := bits.Add64(diffLo, 1, 0)
		sizeHi, carry := bits.Add64(diffHi, 0, carry)
		if carry == 0 {
			if sizeHi != 0 {
				hostBits = min(hostBits, 64+bits.Len64(sizeHi)-1)
			} else {
				hostBits = min(hostBits, bits.Len64(sizeLo)-1)
			}
		}

		var ip [16]byte
		binary.BigEndian.PutUint64(ip[:8], nextHi)
		binary.BigEndian.PutUint64(ip[8:], nextLo)
		dst = append(dst, netip.PrefixFrom(netip.AddrFrom16(ip), 128-hostBits))

		// Move on to the IP that follows the last IP of the prefix.
		var blockHi, blockLo uint64
		switch {
		case hostBits >= 128:
			return dst
		case hostBits >= 64:
			blockHi = 1 << (hostBits - 64)
		default:
			blockLo = 1 << hostBits
		}
		nextLo, carry = bits.Add64(nextLo, blockLo, 0)
		nextHi, carry = bits.Add64(nextHi, blockHi, carry)
		if carry != 0 {
			// The prefix ends at the last IP of the IPv6 address space.
			return dst
		}
		if nextHi > toHi || (nextHi == toHi && nextLo > toLo) {
			return dst
		}
	}
}
