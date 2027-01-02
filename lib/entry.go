package lib

import (
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"

	"go4.org/netipx"
)

type Entry interface {
	GetName() string
	GetIPv4Set() (*netipx.IPSet, error)
	GetIPv6Set() (*netipx.IPSet, error)
	IsFinalized() bool
	HasIPv4Builder() bool
	HasIPv6Builder() bool
	SetIPv4Builder(builder *netipx.IPSetBuilder)
	SetIPv6Builder(builder *netipx.IPSetBuilder)
	AddPrefix(cidr any) error
	RemovePrefix(cidr any) error
	AddPrefixesFromEntry(e2 Entry, opts ...IgnoreIPOption) error
	RemovePrefixesFromEntry(e2 Entry, opts ...IgnoreIPOption) error
	MarshalIPRange(opts ...IgnoreIPOption) ([]netipx.IPRange, error)
	MarshalPrefix(opts ...IgnoreIPOption) ([]netip.Prefix, error)
	MarshalText(opts ...IgnoreIPOption) ([]string, error)
}

type entry struct {
	name        string
	isFinal     bool
	ipv4Builder *netipx.IPSetBuilder
	ipv6Builder *netipx.IPSetBuilder
	ipv4Set     *netipx.IPSet
	ipv6Set     *netipx.IPSet

	ipv4Prefixes prefixCache
	ipv6Prefixes prefixCache
}

// prefixCache keeps the prefixes of the last IP set it was asked for, since
// every output converter marshals the same finalized entries. IP sets are
// immutable, so a cached value is valid for as long as the set is the same.
type prefixCache struct {
	cached atomic.Pointer[cachedPrefixes]
}

type cachedPrefixes struct {
	ipset    *netipx.IPSet
	prefixes []netip.Prefix
}

// get returns the prefixes of ipset, which must not be modified.
func (c *prefixCache) get(ipset *netipx.IPSet) []netip.Prefix {
	if cached := c.cached.Load(); cached != nil && cached.ipset == ipset {
		return cached.prefixes
	}

	ranges := ipset.Ranges()
	prefixes := make([]netip.Prefix, 0, len(ranges))
	for _, r := range ranges {
		prefixes = r.AppendPrefixes(prefixes)
	}
	c.cached.Store(&cachedPrefixes{ipset: ipset, prefixes: prefixes})
	return prefixes
}

func NewEntry(name string) Entry {
	return &entry{
		name: normalizeEntryName(name),
	}
}

func normalizeEntryName(name string) string {
	return strings.ToUpper(strings.TrimSpace(name))
}

func isNilEntry(e Entry) bool {
	v := reflect.ValueOf(e)
	switch v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

func (e *entry) GetName() string {
	return e.name
}

func (e *entry) IsFinalized() bool {
	return e.isFinal
}

func (e *entry) HasIPv4Builder() bool {
	return e.ipv4Builder != nil
}

func (e *entry) HasIPv6Builder() bool {
	return e.ipv6Builder != nil
}

func (e *entry) hasIPv4Set() bool {
	return e.ipv4Set != nil
}

func (e *entry) hasIPv6Set() bool {
	return e.ipv6Set != nil
}

// SetIPv4Builder replaces the IPv4 builder of the entry and drops the
// IPv4 set built from the previous builder. Setting a non-nil builder
// on a finalized entry makes the entry modifiable again.
func (e *entry) SetIPv4Builder(builder *netipx.IPSetBuilder) {
	e.ipv4Builder = builder
	e.ipv4Set = nil
	if builder != nil {
		e.isFinal = false
	}
}

// SetIPv6Builder replaces the IPv6 builder of the entry and drops the
// IPv6 set built from the previous builder. Setting a non-nil builder
// on a finalized entry makes the entry modifiable again.
func (e *entry) SetIPv6Builder(builder *netipx.IPSetBuilder) {
	e.ipv6Builder = builder
	e.ipv6Set = nil
	if builder != nil {
		e.isFinal = false
	}
}

func (e *entry) buildIPSet() error {
	if e.IsFinalized() {
		return nil
	}

	if e.HasIPv4Builder() {
		ipv4set, err := e.ipv4Builder.IPSet()
		if err != nil {
			return err
		}
		e.ipv4Set = ipv4set
	}

	if e.HasIPv6Builder() {
		ipv6set, err := e.ipv6Builder.IPSet()
		if err != nil {
			return err
		}
		e.ipv6Set = ipv6set
	}

	e.isFinal = true
	return nil
}

func (e *entry) GetIPv4Set() (*netipx.IPSet, error) {
	if err := e.buildIPSet(); err != nil {
		return nil, err
	}

	if e.hasIPv4Set() {
		return e.ipv4Set, nil
	}

	return nil, fmt.Errorf("entry %s has no ipv4 set", e.GetName())
}

func (e *entry) GetIPv6Set() (*netipx.IPSet, error) {
	if err := e.buildIPSet(); err != nil {
		return nil, err
	}

	if e.hasIPv6Set() {
		return e.ipv6Set, nil
	}

	return nil, fmt.Errorf("entry %s has no ipv6 set", e.GetName())
}

func (e *entry) getPrefixFromAddr(src netip.Addr) (netip.Prefix, IPType, error) {
	src = src.Unmap()
	switch {
	case src.Is4():
		return netip.PrefixFrom(src, 32), IPv4, nil

	case src.Is6():
		return netip.PrefixFrom(src, 128), IPv6, nil

	default:
		return netip.Prefix{}, "", ErrInvalidIPType
	}
}

func (e *entry) getPrefixFromIP(src net.IP) (netip.Prefix, IPType, error) {
	ip, ok := netip.AddrFromSlice(src)
	if !ok {
		return netip.Prefix{}, "", ErrInvalidIP
	}

	return e.getPrefixFromAddr(ip)
}

func (e *entry) getPrefixFromIPNet(src net.IPNet) (netip.Prefix, IPType, error) {
	ip, ok := netip.AddrFromSlice(src.IP)
	if !ok {
		return netip.Prefix{}, "", ErrInvalidIPNet
	}

	ones, bits := src.Mask.Size()
	switch {
	case bits == 32 && ip.Unmap().Is4():
		return netip.PrefixFrom(ip.Unmap(), ones).Masked(), IPv4, nil

	case bits == 128 && ip.Is4In6():
		if ones < 96 {
			return netip.Prefix{}, "", ErrInvalidPrefix
		}
		return netip.PrefixFrom(ip.Unmap(), ones-96).Masked(), IPv4, nil

	case bits == 128 && ip.Is6():
		return netip.PrefixFrom(ip, ones).Masked(), IPv6, nil

	default:
		return netip.Prefix{}, "", ErrInvalidIPNet
	}
}

func (e *entry) getPrefixFromPrefix(src netip.Prefix) (netip.Prefix, IPType, error) {
	ip := src.Addr()
	switch {
	case ip.Is4():
		prefix, err := ip.Prefix(src.Bits())
		if err != nil {
			return netip.Prefix{}, "", ErrInvalidPrefix
		}
		return prefix, IPv4, nil

	case ip.Is4In6():
		ip = ip.Unmap()
		bits := src.Bits()
		if bits < 96 {
			return netip.Prefix{}, "", ErrInvalidPrefix
		}
		return netip.PrefixFrom(ip, bits-96).Masked(), IPv4, nil

	case ip.Is6():
		prefix, err := ip.Prefix(src.Bits())
		if err != nil {
			return netip.Prefix{}, "", ErrInvalidPrefix
		}
		return prefix, IPv6, nil

	default:
		return netip.Prefix{}, "", ErrInvalidIPType
	}
}

func (e *entry) getPrefixFromString(src string) (netip.Prefix, IPType, error) {
	src, _, _ = strings.Cut(src, "#")
	src, _, _ = strings.Cut(src, "//")
	src, _, _ = strings.Cut(src, "/*")
	src = strings.TrimSpace(src)
	if src == "" {
		return netip.Prefix{}, "", ErrCommentLine
	}

	if strings.Contains(src, "/") { // src is CIDR notation
		prefix, err := netip.ParsePrefix(src)
		if err != nil {
			return netip.Prefix{}, "", ErrInvalidCIDR
		}

		return e.getPrefixFromPrefix(prefix)
	}

	// src is IP address
	ip, err := netip.ParseAddr(src)
	if err != nil {
		return netip.Prefix{}, "", ErrInvalidIP
	}

	return e.getPrefixFromAddr(ip)
}

func (e *entry) processPrefix(src any) (netip.Prefix, IPType, error) {
	switch src := src.(type) {
	case net.IP:
		return e.getPrefixFromIP(src)

	case *net.IP:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromIP(*src)

	case net.IPNet:
		return e.getPrefixFromIPNet(src)

	case *net.IPNet:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromIPNet(*src)

	case netip.Addr:
		return e.getPrefixFromAddr(src)

	case *netip.Addr:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromAddr(*src)

	case netip.Prefix:
		return e.getPrefixFromPrefix(src)

	case *netip.Prefix:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromPrefix(*src)

	case string:
		return e.getPrefixFromString(src)

	case *string:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromString(*src)

	default:
		return netip.Prefix{}, "", ErrInvalidPrefixType
	}
}

func (e *entry) AddPrefix(cidr any) error {
	if e.IsFinalized() {
		return ErrFinalEntry
	}

	prefix, ipType, err := e.processPrefix(cidr)
	if err == ErrCommentLine {
		return nil
	}
	if err != nil {
		return err
	}

	switch ipType {
	case IPv4:
		if !e.HasIPv4Builder() {
			e.ipv4Builder = new(netipx.IPSetBuilder)
		}
		e.ipv4Builder.AddPrefix(prefix)

	case IPv6:
		if !e.HasIPv6Builder() {
			e.ipv6Builder = new(netipx.IPSetBuilder)
		}
		e.ipv6Builder.AddPrefix(prefix)
	}

	return nil
}

func (e *entry) RemovePrefix(cidr any) error {
	if e.IsFinalized() {
		return ErrFinalEntry
	}

	prefix, ipType, err := e.processPrefix(cidr)
	if err == ErrCommentLine {
		return nil
	}
	if err != nil {
		return err
	}

	switch ipType {
	case IPv4:
		if e.HasIPv4Builder() {
			e.ipv4Builder.RemovePrefix(prefix)
		}

	case IPv6:
		if e.HasIPv6Builder() {
			e.ipv6Builder.RemovePrefix(prefix)
		}
	}

	return nil
}

func (e *entry) addIPv4Set(ipv4set *netipx.IPSet) {
	if ipv4set == nil {
		return
	}
	if !e.HasIPv4Builder() {
		e.ipv4Builder = new(netipx.IPSetBuilder)
	}
	e.ipv4Builder.AddSet(ipv4set)
}

func (e *entry) addIPv6Set(ipv6set *netipx.IPSet) {
	if ipv6set == nil {
		return
	}
	if !e.HasIPv6Builder() {
		e.ipv6Builder = new(netipx.IPSetBuilder)
	}
	e.ipv6Builder.AddSet(ipv6set)
}

func (e *entry) removeIPv4Set(ipv4set *netipx.IPSet) {
	if ipv4set == nil || !e.HasIPv4Builder() {
		return
	}
	e.ipv4Builder.RemoveSet(ipv4set)
}

func (e *entry) removeIPv6Set(ipv6set *netipx.IPSet) {
	if ipv6set == nil || !e.HasIPv6Builder() {
		return
	}
	e.ipv6Builder.RemoveSet(ipv6set)
}

func (e *entry) getDisabledIPTypes(opts ...IgnoreIPOption) (disableIPv4, disableIPv6 bool) {
	var ignoreIPType IPType
	for _, opt := range opts {
		if opt != nil {
			ignoreIPType = opt()
		}
	}

	switch ignoreIPType {
	case IPv4:
		disableIPv4 = true
	case IPv6:
		disableIPv6 = true
	}

	return
}

// checkEntry reports whether the prefixes of e2 can be merged into
// or removed from the entry.
func (e *entry) checkEntry(e2 Entry) error {
	if e.IsFinalized() {
		return ErrFinalEntry
	}
	if isNilEntry(e2) {
		return ErrInvalidEntry
	}

	name1 := normalizeEntryName(e.GetName())
	name2 := normalizeEntryName(e2.GetName())
	if name1 == "" || name2 == "" {
		return ErrInvalidEntryName
	}
	if name1 != name2 {
		return fmt.Errorf("entry name mismatch, expected `%s`, got `%s`", name1, name2)
	}

	return nil
}

// getIPSetsFromEntry reads the IP sets of e2. If e2 wraps or otherwise
// aliases the entry, reading its sets finalizes the entry; in that case the
// finalization is undone and aliased is reported as true.
func (e *entry) getIPSetsFromEntry(e2 Entry, opts ...IgnoreIPOption) (ipv4set, ipv6set *netipx.IPSet, aliased bool, err error) {
	defer func() {
		if e.isFinal {
			aliased = true
			e.isFinal = false
			e.ipv4Set = nil
			e.ipv6Set = nil
		}
	}()

	disableIPv4, disableIPv6 := e.getDisabledIPTypes(opts...)

	if !disableIPv4 && e2.HasIPv4Builder() {
		ipv4set, err = e2.GetIPv4Set()
		if err != nil {
			return nil, nil, false, err
		}
	}
	if !disableIPv6 && e2.HasIPv6Builder() {
		ipv6set, err = e2.GetIPv6Set()
		if err != nil {
			return nil, nil, false, err
		}
	}

	return ipv4set, ipv6set, false, nil
}

func (e *entry) AddPrefixesFromEntry(e2 Entry, opts ...IgnoreIPOption) error {
	if err := e.checkEntry(e2); err != nil {
		return err
	}

	// Adding an entry to itself changes nothing, and must not finalize it.
	if e2 == Entry(e) {
		return nil
	}

	ipv4set, ipv6set, aliased, err := e.getIPSetsFromEntry(e2, opts...)
	if err != nil || aliased {
		return err
	}

	e.addIPv4Set(ipv4set)
	e.addIPv6Set(ipv6set)
	return nil
}

func (e *entry) RemovePrefixesFromEntry(e2 Entry, opts ...IgnoreIPOption) error {
	if err := e.checkEntry(e2); err != nil {
		return err
	}

	// Removing an entry from itself empties it, and must not finalize it.
	if e2 == Entry(e) {
		disableIPv4, disableIPv6 := e.getDisabledIPTypes(opts...)
		if !disableIPv4 {
			e.SetIPv4Builder(nil)
		}
		if !disableIPv6 {
			e.SetIPv6Builder(nil)
		}
		return nil
	}

	ipv4set, ipv6set, aliased, err := e.getIPSetsFromEntry(e2, opts...)
	if err != nil {
		return err
	}

	if aliased {
		if ipv4set != nil {
			e.SetIPv4Builder(nil)
		}
		if ipv6set != nil {
			e.SetIPv6Builder(nil)
		}
		return nil
	}

	e.removeIPv4Set(ipv4set)
	e.removeIPv6Set(ipv6set)
	return nil
}

func (e *entry) MarshalPrefix(opts ...IgnoreIPOption) ([]netip.Prefix, error) {
	disableIPv4, disableIPv6 := e.getDisabledIPTypes(opts...)

	if err := e.buildIPSet(); err != nil {
		return nil, err
	}

	var ipv4Prefixes, ipv6Prefixes []netip.Prefix
	if !disableIPv4 && e.hasIPv4Set() {
		ipv4Prefixes = e.ipv4Prefixes.get(e.ipv4Set)
	}
	if !disableIPv6 && e.hasIPv6Set() {
		ipv6Prefixes = e.ipv6Prefixes.get(e.ipv6Set)
	}

	prefixes := make([]netip.Prefix, 0, len(ipv4Prefixes)+len(ipv6Prefixes))
	prefixes = append(prefixes, ipv4Prefixes...)
	prefixes = append(prefixes, ipv6Prefixes...)

	if len(prefixes) > 0 {
		return prefixes, nil
	}

	return nil, fmt.Errorf("entry %s has no prefix", e.GetName())
}

func (e *entry) MarshalIPRange(opts ...IgnoreIPOption) ([]netipx.IPRange, error) {
	disableIPv4, disableIPv6 := e.getDisabledIPTypes(opts...)

	if err := e.buildIPSet(); err != nil {
		return nil, err
	}

	var ipv4Ranges, ipv6Ranges []netipx.IPRange
	if !disableIPv4 && e.hasIPv4Set() {
		ipv4Ranges = e.ipv4Set.Ranges()
	}
	if !disableIPv6 && e.hasIPv6Set() {
		ipv6Ranges = e.ipv6Set.Ranges()
	}

	// Ranges returns a copy, which can be handed out as is.
	ipranges := ipv4Ranges
	if len(ipranges) == 0 {
		ipranges = ipv6Ranges
	} else if len(ipv6Ranges) > 0 {
		ipranges = slices.Concat(ipv4Ranges, ipv6Ranges)
	}

	if len(ipranges) > 0 {
		return ipranges, nil
	}

	return nil, fmt.Errorf("entry %s has no IP range", e.GetName())
}

func (e *entry) MarshalText(opts ...IgnoreIPOption) ([]string, error) {
	prefixes, err := e.MarshalPrefix(opts...)
	if err != nil {
		return nil, err
	}

	// All strings share one backing string instead of being allocated one by one.
	buf := make([]byte, 0, len(prefixes)*len("255.255.255.255/32"))
	ends := make([]int, len(prefixes))
	for i, prefix := range prefixes {
		buf = prefix.AppendTo(buf)
		ends[i] = len(buf)
	}

	text := string(buf)
	cidrList := make([]string, len(prefixes))
	start := 0
	for i, end := range ends {
		cidrList[i] = text[start:end]
		start = end
	}

	return cidrList, nil
}
