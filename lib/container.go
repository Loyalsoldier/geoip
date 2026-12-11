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
	entries          map[string]Entry
	hasCustomEntries bool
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

func (c *container) Add(e Entry, opts ...IgnoreIPOption) error {
	if isNilEntry(e) {
		return ErrInvalidEntry
	}
	name := normalizeEntryName(e.GetName())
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
		if err := originalEntry.AddPrefixesFromEntry(e, opts...); err != nil {
			return err
		}
		c.entries[name] = originalEntry

	case false:
		switch ignoreIPType {
		case IPv4:
			e.SetIPv4Builder(nil)
		case IPv6:
			e.SetIPv6Builder(nil)
		}

		if e.HasIPv4Builder() || e.HasIPv6Builder() {
			c.entries[name] = e
			if _, builtIn := e.(*entry); !builtIn {
				c.hasCustomEntries = true
			}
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

	result := make([]string, 0, 8)
	match := func(name string, entry Entry) error {
		var ipset *netipx.IPSet
		var err error
		switch iptype {
		case IPv4:
			if !entry.HasIPv4Builder() {
				return nil
			}
			ipset, err = entry.GetIPv4Set()
		case IPv6:
			if !entry.HasIPv6Builder() {
				return nil
			}
			ipset, err = entry.GetIPv6Set()
		}

		if err != nil {
			return err
		}

		switch addrOrPrefix := addrOrPrefix.(type) {
		case netip.Prefix:
			if ipset.ContainsPrefix(addrOrPrefix) {
				result = append(result, name)
			}
		case netip.Addr:
			if ipset.Contains(addrOrPrefix) {
				result = append(result, name)
			}
		}
		return nil
	}

	if !c.hasCustomEntries && len(searchMap) > 0 && len(searchMap) < len(c.entries) {
		for name := range searchMap {
			if entry, ok := c.entries[name]; ok {
				if err := match(name, entry); err != nil {
					return nil, false, err
				}
			}
		}
	} else {
		for name, entry := range c.entries {
			// A custom entry can change its name after insertion.
			if c.hasCustomEntries {
				name = normalizeEntryName(entry.GetName())
			}
			if len(searchMap) > 0 && !searchMap[name] {
				continue
			}
			if err := match(name, entry); err != nil {
				return nil, false, err
			}
		}
	}

	return result, len(result) > 0, nil
}
