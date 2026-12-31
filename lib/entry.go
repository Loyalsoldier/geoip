package lib

import (
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"strings"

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

	// The marshalled forms of ipv4Set and ipv6Set, which are generated
	// on demand and reused as long as the sets remain the same.
	ipv4Marshalled marshalledIPSet
	ipv6Marshalled marshalledIPSet
}

// marshalledIPSet caches the marshalled forms of an IP set.
//
// An IP set is immutable, so its marshalled forms never change. Marshalling
// is expensive for large sets, and a set is usually marshalled many times,
// once by every output format.
//
// The cached slices are never handed out, callers always get their own copy.
type marshalledIPSet struct {
	// set is the IP set that the cached forms are generated from.
	// The cache is invalid for any other set.
	set *netipx.IPSet

	prefixes []netip.Prefix
	text     []string
	hasText  bool
}

// prefixesOf returns the prefixes of set.
// The returned slice is shared and must not be modified.
func (m *marshalledIPSet) prefixesOf(set *netipx.IPSet) []netip.Prefix {
	if m.set != set {
		*m = marshalledIPSet{set: set, prefixes: appendIPSetPrefixes(nil, set)}
	}
	return m.prefixes
}

// textOf returns the prefixes of set in CIDR notation.
// The returned slice is shared and must not be modified.
func (m *marshalledIPSet) textOf(set *netipx.IPSet) []string {
	prefixes := m.prefixesOf(set)
	if !m.hasText {
		m.text = marshalPrefixesText(prefixes)
		m.hasText = true
	}
	return m.text
}

// marshalPrefixesText returns the string forms of prefixes, which are
// the same as the ones returned by netip.Prefix.String.
//
// All the strings share one block of memory, so that only a few allocations
// are needed no matter how many prefixes there are.
func marshalPrefixesText(prefixes []netip.Prefix) []string {
	if len(prefixes) == 0 {
		return nil
	}

	// "255.255.255.255/32" is the longest IPv4 prefix, and an IPv6 prefix
	// seldom needs more than this as it is usually written in compressed form.
	buf := make([]byte, 0, len(prefixes)*len("255.255.255.255/32"))
	ends := make([]int, len(prefixes))
	for i, prefix := range prefixes {
		if prefix.IsValid() {
			buf = prefix.AppendTo(buf)
		} else {
			buf = append(buf, prefix.String()...)
		}
		ends[i] = len(buf)
	}

	all := string(buf)
	text := make([]string, len(prefixes))
	start := 0
	for i, end := range ends {
		text[i] = all[start:end]
		start = end
	}

	return text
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

// processPrefix converts src to a prefix and reports its IP type.
func (e *entry) processPrefix(src any) (*netip.Prefix, IPType, error) {
	prefix, ipType, err := parsePrefix(src)
	if err != nil {
		return nil, "", err
	}

	return &prefix, ipType, nil
}

func prefixFromAddr(src netip.Addr) (netip.Prefix, IPType, error) {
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

func prefixFromIP(src net.IP) (netip.Prefix, IPType, error) {
	ip, ok := netip.AddrFromSlice(src)
	if !ok {
		return netip.Prefix{}, "", ErrInvalidIP
	}

	return prefixFromAddr(ip)
}

func prefixFromIPNet(src net.IPNet) (netip.Prefix, IPType, error) {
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

func prefixFromPrefix(src netip.Prefix) (netip.Prefix, IPType, error) {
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

// trimComment returns s without the comment in it, which starts with
// the first one of "#", "//" and "/*", and continues to the end of s.
func trimComment(s string) string {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '#':
			return s[:i]
		case '/':
			if i+1 < len(s) && (s[i+1] == '/' || s[i+1] == '*') {
				return s[:i]
			}
		}
	}

	return s
}

func prefixFromString(src string) (netip.Prefix, IPType, error) {
	src = strings.TrimSpace(trimComment(src))
	if src == "" {
		return netip.Prefix{}, "", ErrCommentLine
	}

	if strings.Contains(src, "/") { // src is CIDR notation
		prefix, err := netip.ParsePrefix(src)
		if err != nil {
			return netip.Prefix{}, "", ErrInvalidCIDR
		}

		return prefixFromPrefix(prefix)
	}

	// src is IP address
	ip, err := netip.ParseAddr(src)
	if err != nil {
		return netip.Prefix{}, "", ErrInvalidIP
	}

	return prefixFromAddr(ip)
}

// parsePrefix converts src to a prefix and reports its IP type.
func parsePrefix(src any) (netip.Prefix, IPType, error) {
	switch src := src.(type) {
	case net.IP:
		return prefixFromIP(src)

	case *net.IP:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return prefixFromIP(*src)

	case net.IPNet:
		return prefixFromIPNet(src)

	case *net.IPNet:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return prefixFromIPNet(*src)

	case netip.Addr:
		return prefixFromAddr(src)

	case *netip.Addr:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return prefixFromAddr(*src)

	case netip.Prefix:
		return prefixFromPrefix(src)

	case *netip.Prefix:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return prefixFromPrefix(*src)

	case string:
		return prefixFromString(src)

	case *string:
		if src == nil {
			return netip.Prefix{}, "", ErrInvalidPrefixType
		}
		return prefixFromString(*src)

	default:
		return netip.Prefix{}, "", ErrInvalidPrefixType
	}
}

func (e *entry) AddPrefix(cidr any) error {
	if e.IsFinalized() {
		return ErrFinalEntry
	}

	prefix, ipType, err := parsePrefix(cidr)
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

	prefix, ipType, err := parsePrefix(cidr)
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
		ipv4Prefixes = e.ipv4Marshalled.prefixesOf(e.ipv4Set)
	}
	if !disableIPv6 && e.hasIPv6Set() {
		ipv6Prefixes = e.ipv6Marshalled.prefixesOf(e.ipv6Set)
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

	ipranges := make([]netipx.IPRange, 0, len(ipv4Ranges)+len(ipv6Ranges))
	ipranges = append(ipranges, ipv4Ranges...)
	ipranges = append(ipranges, ipv6Ranges...)

	if len(ipranges) > 0 {
		return ipranges, nil
	}

	return nil, fmt.Errorf("entry %s has no IP range", e.GetName())
}

func (e *entry) MarshalText(opts ...IgnoreIPOption) ([]string, error) {
	disableIPv4, disableIPv6 := e.getDisabledIPTypes(opts...)

	if err := e.buildIPSet(); err != nil {
		return nil, err
	}

	var ipv4Text, ipv6Text []string
	if !disableIPv4 && e.hasIPv4Set() {
		ipv4Text = e.ipv4Marshalled.textOf(e.ipv4Set)
	}
	if !disableIPv6 && e.hasIPv6Set() {
		ipv6Text = e.ipv6Marshalled.textOf(e.ipv6Set)
	}

	cidrList := make([]string, 0, len(ipv4Text)+len(ipv6Text))
	cidrList = append(cidrList, ipv4Text...)
	cidrList = append(cidrList, ipv6Text...)

	if len(cidrList) > 0 {
		return cidrList, nil
	}

	return nil, fmt.Errorf("entry %s has no prefix", e.GetName())
}
