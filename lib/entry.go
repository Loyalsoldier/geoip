package lib

import (
	"fmt"
	"net"
	"net/netip"
	"strings"

	"go4.org/netipx"
)

type Entry interface {
	GetName() string
	GetIPv4Set() (*netipx.IPSet, error)
	GetIPv6Set() (*netipx.IPSet, error)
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
}

func NewEntry(name string) Entry {
	return &entry{
		name: strings.ToUpper(strings.TrimSpace(name)),
	}
}

func (e *entry) GetName() string {
	return e.name
}

func (e *entry) isFinalized() bool {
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
	if e.isFinalized() {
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

func (e *entry) getPrefixFromIP(src net.IP) (*netip.Prefix, IPType, error) {
	ip, ok := netip.AddrFromSlice(src)
	if !ok {
		return nil, "", ErrInvalidIP
	}

	ip = ip.Unmap()
	switch {
	case ip.Is4():
		prefix := netip.PrefixFrom(ip, 32)
		return &prefix, IPv4, nil

	case ip.Is6():
		prefix := netip.PrefixFrom(ip, 128)
		return &prefix, IPv6, nil

	default:
		return nil, "", ErrInvalidIP
	}
}

func (e *entry) getPrefixFromIPNet(src net.IPNet) (*netip.Prefix, IPType, error) {
	ip, ok := netip.AddrFromSlice(src.IP)
	if !ok {
		return nil, "", ErrInvalidIPNet
	}

	ones, bits := src.Mask.Size()
	switch {
	case bits == 32 && ip.Unmap().Is4():
		prefix, err := ip.Unmap().Prefix(ones)
		if err != nil {
			return nil, "", ErrInvalidPrefix
		}
		return &prefix, IPv4, nil

	case bits == 128 && ip.Is4In6():
		if ones < 96 {
			return nil, "", ErrInvalidPrefix
		}
		prefix, err := ip.Unmap().Prefix(ones - 96)
		if err != nil {
			return nil, "", ErrInvalidPrefix
		}
		return &prefix, IPv4, nil

	case bits == 128 && ip.Is6():
		prefix, err := ip.Prefix(ones)
		if err != nil {
			return nil, "", ErrInvalidPrefix
		}
		return &prefix, IPv6, nil

	default:
		return nil, "", ErrInvalidIPNet
	}
}

func (e *entry) getPrefixFromAddr(src netip.Addr) (*netip.Prefix, IPType, error) {
	src = src.Unmap()
	switch {
	case src.Is4():
		prefix := netip.PrefixFrom(src, 32)
		return &prefix, IPv4, nil

	case src.Is6():
		prefix := netip.PrefixFrom(src, 128)
		return &prefix, IPv6, nil

	default:
		return nil, "", ErrInvalidIPType
	}
}

func (e *entry) getPrefixFromPrefix(src netip.Prefix) (*netip.Prefix, IPType, error) {
	ip := src.Addr()
	switch {
	case ip.Is4():
		prefix, err := ip.Prefix(src.Bits())
		if err != nil {
			return nil, "", ErrInvalidPrefix
		}
		return &prefix, IPv4, nil

	case ip.Is4In6():
		ip = ip.Unmap()
		bits := src.Bits()
		if bits < 96 {
			return nil, "", ErrInvalidPrefix
		}
		prefix, err := ip.Prefix(bits - 96)
		if err != nil {
			return nil, "", ErrInvalidPrefix
		}
		return &prefix, IPv4, nil

	case ip.Is6():
		prefix, err := ip.Prefix(src.Bits())
		if err != nil {
			return nil, "", ErrInvalidPrefix
		}
		return &prefix, IPv6, nil

	default:
		return nil, "", ErrInvalidIPType
	}
}

func (e *entry) getPrefixFromString(src string) (*netip.Prefix, IPType, error) {
	src, _, _ = strings.Cut(src, "#")
	src, _, _ = strings.Cut(src, "//")
	src, _, _ = strings.Cut(src, "/*")
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, "", ErrCommentLine
	}

	switch strings.Contains(src, "/") {
	case true: // src is CIDR notation
		prefix, err := netip.ParsePrefix(src)
		if err != nil {
			return nil, "", ErrInvalidCIDR
		}

		return e.getPrefixFromPrefix(prefix)

	case false: // src is IP address
		ip, err := netip.ParseAddr(src)
		if err != nil {
			return nil, "", ErrInvalidIP
		}

		return e.getPrefixFromAddr(ip)
	}

	return nil, "", ErrInvalidIPType
}

func (e *entry) processPrefix(src any) (*netip.Prefix, IPType, error) {
	switch src := src.(type) {
	case net.IP:
		return e.getPrefixFromIP(src)

	case *net.IP:
		if src == nil {
			return nil, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromIP(*src)

	case net.IPNet:
		return e.getPrefixFromIPNet(src)

	case *net.IPNet:
		if src == nil {
			return nil, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromIPNet(*src)

	case netip.Addr:
		return e.getPrefixFromAddr(src)

	case *netip.Addr:
		if src == nil {
			return nil, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromAddr(*src)

	case netip.Prefix:
		return e.getPrefixFromPrefix(src)

	case *netip.Prefix:
		if src == nil {
			return nil, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromPrefix(*src)

	case string:
		return e.getPrefixFromString(src)

	case *string:
		if src == nil {
			return nil, "", ErrInvalidPrefixType
		}
		return e.getPrefixFromString(*src)

	default:
		return nil, "", ErrInvalidPrefixType
	}
}

func (e *entry) AddPrefix(cidr any) error {
	if e.isFinalized() {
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
		e.ipv4Builder.AddPrefix(*prefix)

	case IPv6:
		if !e.HasIPv6Builder() {
			e.ipv6Builder = new(netipx.IPSetBuilder)
		}
		e.ipv6Builder.AddPrefix(*prefix)

	default:
		return ErrInvalidIPType
	}

	return nil
}

func (e *entry) RemovePrefix(cidr any) error {
	if e.isFinalized() {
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
			e.ipv4Builder.RemovePrefix(*prefix)
		}

	case IPv6:
		if e.HasIPv6Builder() {
			e.ipv6Builder.RemovePrefix(*prefix)
		}

	default:
		return ErrInvalidIPType
	}

	return nil
}

func (e *entry) addIPv4Set(ipv4set *netipx.IPSet) error {
	if e.isFinalized() {
		return ErrFinalEntry
	}
	if ipv4set == nil {
		return nil
	}

	if !e.HasIPv4Builder() {
		e.ipv4Builder = new(netipx.IPSetBuilder)
	}

	e.ipv4Builder.AddSet(ipv4set)
	return nil
}

func (e *entry) removeIPv4Set(ipv4set *netipx.IPSet) error {
	if e.isFinalized() {
		return ErrFinalEntry
	}
	if ipv4set == nil {
		return nil
	}

	if !e.HasIPv4Builder() {
		e.ipv4Builder = new(netipx.IPSetBuilder)
	}

	e.ipv4Builder.RemoveSet(ipv4set)
	return nil
}

func (e *entry) addIPv6Set(ipv6set *netipx.IPSet) error {
	if e.isFinalized() {
		return ErrFinalEntry
	}

	if ipv6set == nil {
		return nil
	}

	if !e.HasIPv6Builder() {
		e.ipv6Builder = new(netipx.IPSetBuilder)
	}

	e.ipv6Builder.AddSet(ipv6set)
	return nil
}

func (e *entry) removeIPv6Set(ipv6set *netipx.IPSet) error {
	if e.isFinalized() {
		return ErrFinalEntry
	}

	if ipv6set == nil {
		return nil
	}

	if !e.HasIPv6Builder() {
		e.ipv6Builder = new(netipx.IPSetBuilder)
	}

	e.ipv6Builder.RemoveSet(ipv6set)
	return nil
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

func (e *entry) AddPrefixesFromEntry(e2 Entry, opts ...IgnoreIPOption) error {
	if e.isFinalized() {
		return ErrFinalEntry
	}

	if e2 == nil {
		return ErrInvalidEntry
	}
	if e2.GetName() == "" {
		return ErrInvalidEntryName
	}
	if e.GetName() != e2.GetName() {
		return fmt.Errorf("entry name mismatch, expected `%s`, got `%s`", e.GetName(), e2.GetName())
	}

	var ipv4set, ipv6set *netipx.IPSet
	var err error
	if e2.HasIPv4Builder() {
		ipv4set, err = e2.GetIPv4Set()
		if err != nil {
			return err
		}
	}
	if e2.HasIPv6Builder() {
		ipv6set, err = e2.GetIPv6Set()
		if err != nil {
			return err
		}
	}

	disableIPv4, disableIPv6 := e.getDisabledIPTypes(opts...)
	switch {
	case disableIPv4:
		if err := e.addIPv6Set(ipv6set); err != nil {
			return err
		}

	case disableIPv6:
		if err := e.addIPv4Set(ipv4set); err != nil {
			return err
		}

	default:
		if err := e.addIPv4Set(ipv4set); err != nil {
			return err
		}
		if err := e.addIPv6Set(ipv6set); err != nil {
			return err
		}
	}

	return nil
}

func (e *entry) RemovePrefixesFromEntry(e2 Entry, opts ...IgnoreIPOption) error {
	if e.isFinalized() {
		return ErrFinalEntry
	}

	if e2 == nil {
		return ErrInvalidEntry
	}
	if e2.GetName() == "" {
		return ErrInvalidEntryName
	}
	if e.GetName() != e2.GetName() {
		return fmt.Errorf("entry name mismatch, expected `%s`, got `%s`", e.GetName(), e2.GetName())
	}

	var ipv4set, ipv6set *netipx.IPSet
	var err error
	if e2.HasIPv4Builder() {
		ipv4set, err = e2.GetIPv4Set()
		if err != nil {
			return err
		}
	}
	if e2.HasIPv6Builder() {
		ipv6set, err = e2.GetIPv6Set()
		if err != nil {
			return err
		}
	}

	disableIPv4, disableIPv6 := e.getDisabledIPTypes(opts...)
	switch {
	case disableIPv4:
		if err := e.removeIPv6Set(ipv6set); err != nil {
			return err
		}

	case disableIPv6:
		if err := e.removeIPv4Set(ipv4set); err != nil {
			return err
		}

	default:
		if err := e.removeIPv4Set(ipv4set); err != nil {
			return err
		}
		if err := e.removeIPv6Set(ipv6set); err != nil {
			return err
		}
	}

	return nil
}

func (e *entry) MarshalPrefix(opts ...IgnoreIPOption) ([]netip.Prefix, error) {
	disableIPv4, disableIPv6 := e.getDisabledIPTypes(opts...)

	if err := e.buildIPSet(); err != nil {
		return nil, err
	}

	var ipv4Prefixes, ipv6Prefixes []netip.Prefix
	if !disableIPv4 && e.hasIPv4Set() {
		ipv4Prefixes = e.ipv4Set.Prefixes()
	}
	if !disableIPv6 && e.hasIPv6Set() {
		ipv6Prefixes = e.ipv6Set.Prefixes()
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

	return nil, fmt.Errorf("entry %s has no prefix", e.GetName())
}

func (e *entry) MarshalText(opts ...IgnoreIPOption) ([]string, error) {
	prefixes, err := e.MarshalPrefix(opts...)
	if err != nil {
		return nil, err
	}

	cidrList := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		cidrList = append(cidrList, prefix.String())
	}

	if len(cidrList) > 0 {
		return cidrList, nil
	}

	return nil, fmt.Errorf("entry %s has no prefix", e.GetName())
}
