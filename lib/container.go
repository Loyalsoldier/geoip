package lib

import (
	"fmt"
	"net/netip"
	"strings"

	"go4.org/netipx"
)

type Container interface {
	GetEntry(name string) (Entry, bool)
	Len() int
	Add(entry Entry, opts ...IgnoreIPOption) error
	Remove(entry Entry, rCase CaseRemove, opts ...IgnoreIPOption) error
	Loop() <-chan Entry
	Lookup(ipOrCidr string, searchList ...string) ([]string, bool, error)
}

type container struct {
	entries map[string]Entry
}

func NewContainer() Container {
	return &container{
		entries: make(map[string]Entry),
	}
}

func (c *container) isValid() bool {
	return c.entries != nil
}

func (c *container) GetEntry(name string) (Entry, bool) {
	if !c.isValid() {
		return nil, false
	}

	name = normalizeEntryName(name)
	if name == "" {
		return nil, false
	}

	val, ok := c.entries[name]
	if !ok {
		return nil, false
	}
	return val, true
}

func (c *container) Len() int {
	if !c.isValid() {
		return 0
	}
	return len(c.entries)
}

func (c *container) Loop() <-chan Entry {
	ch := make(chan Entry, c.Len())
	for _, val := range c.entries {
		ch <- val
	}
	close(ch)
	return ch
}

func (c *container) Add(entry Entry, opts ...IgnoreIPOption) error {
	if isNilEntry(entry) {
		return ErrInvalidEntry
	}
	name := normalizeEntryName(entry.GetName())
	if name == "" {
		return ErrInvalidEntryName
	}
	originalEntry, found := c.GetEntry(name)

	var ignoreIPType IPType
	for _, opt := range opts {
		if opt != nil {
			ignoreIPType = opt()
		}
	}

	switch found {
	case true:
		if err := originalEntry.AddPrefixesFromEntry(entry, opts...); err != nil {
			return err
		}
		c.entries[name] = originalEntry

	case false:
		switch ignoreIPType {
		case IPv4:
			entry.SetIPv4Builder(nil)
		case IPv6:
			entry.SetIPv6Builder(nil)
		}

		if entry.HasIPv4Builder() || entry.HasIPv6Builder() {
			c.entries[name] = entry
		}
	}

	return nil
}

func (c *container) Remove(entry Entry, rCase CaseRemove, opts ...IgnoreIPOption) error {
	if isNilEntry(entry) {
		return ErrInvalidEntry
	}
	name := normalizeEntryName(entry.GetName())
	if name == "" {
		return ErrInvalidEntryName
	}
	originalEntry, found := c.GetEntry(name)
	if !found {
		return fmt.Errorf("entry %s not found", name)
	}

	var ignoreIPType IPType
	for _, opt := range opts {
		if opt != nil {
			ignoreIPType = opt()
		}
	}

	switch rCase {
	case CaseRemovePrefix:
		if err := originalEntry.RemovePrefixesFromEntry(entry, opts...); err != nil {
			return err
		}
		if !originalEntry.HasIPv4Builder() && !originalEntry.HasIPv6Builder() {
			delete(c.entries, name)
		} else {
			c.entries[name] = originalEntry
		}

	case CaseRemoveEntry:
		switch ignoreIPType {
		case IPv4:
			if originalEntry.HasIPv4Builder() {
				originalEntry.SetIPv6Builder(nil)
				c.entries[name] = originalEntry
			} else {
				delete(c.entries, name)
			}

		case IPv6:
			if originalEntry.HasIPv6Builder() {
				originalEntry.SetIPv4Builder(nil)
				c.entries[name] = originalEntry
			} else {
				delete(c.entries, name)
			}

		default:
			delete(c.entries, name)
		}

	default:
		return fmt.Errorf("unknown remove case %d", rCase)
	}

	return nil
}

func (c *container) Lookup(ipOrCidr string, searchList ...string) ([]string, bool, error) {
	var addr netip.Addr
	var addrOrPrefix any

	if strings.Contains(ipOrCidr, "/") { // CIDR
		prefix, err := netip.ParsePrefix(ipOrCidr)
		if err != nil {
			return nil, false, err
		}
		addr = prefix.Addr()
		if addr.Is4In6() { // IPv4-mapped IPv6 CIDR
			if prefix.Bits() < 96 {
				return nil, false, ErrInvalidCIDR
			}
			addr = addr.Unmap()
			prefix = netip.PrefixFrom(addr, prefix.Bits()-96)
		}
		addrOrPrefix = prefix
	} else { // IP
		var err error
		addr, err = netip.ParseAddr(ipOrCidr)
		if err != nil {
			return nil, false, err
		}
		addr = addr.Unmap()
		addrOrPrefix = addr
	}

	if addr.Is4() {
		return c.lookup(addrOrPrefix, IPv4, searchList...)
	}
	return c.lookup(addrOrPrefix, IPv6, searchList...)
}

func (c *container) lookup(addrOrPrefix any, iptype IPType, searchList ...string) ([]string, bool, error) {
	searchMap := make(map[string]bool)
	for _, name := range searchList {
		if name = normalizeEntryName(name); name != "" {
			searchMap[name] = true
		}
	}

	var first, last netip.Addr
	if prefix, ok := addrOrPrefix.(netip.Prefix); ok {
		ipRange := netipx.RangeOfPrefix(prefix)
		first, last = ipRange.From(), ipRange.To()
	}

	isfound := false
	result := make([]string, 0, 8)

	for _, entry := range c.entries {
		name := normalizeEntryName(entry.GetName())
		if len(searchMap) > 0 && !searchMap[name] {
			continue
		}

		var ipset *netipx.IPSet
		var err error
		switch iptype {
		case IPv4:
			if !entry.HasIPv4Builder() {
				continue
			}
			ipset, err = entry.GetIPv4Set()
		case IPv6:
			if !entry.HasIPv6Builder() {
				continue
			}
			ipset, err = entry.GetIPv6Set()
		}

		if err != nil {
			return nil, false, err
		}

		switch addrOrPrefix := addrOrPrefix.(type) {
		case netip.Prefix:
			// ContainsPrefix scans all ranges of the set. Rule out most sets
			// with two binary searches first.
			if ipset.Contains(first) && ipset.Contains(last) && ipset.ContainsPrefix(addrOrPrefix) {
				isfound = true
				result = append(result, name)
			}
		case netip.Addr:
			if found := ipset.Contains(addrOrPrefix); found {
				isfound = true
				result = append(result, name)
			}
		}
	}

	return result, isfound, nil
}
