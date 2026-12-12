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
	// Only built-in entries guarantee that GetName stays equal to the map key.
	// Once a custom entry is added, keep checking names during lookup.
	checkNames bool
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
			if _, builtin := e.(*entry); !builtin {
				c.checkNames = true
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
	var prefix netip.Prefix
	var err error

	if strings.Contains(ipOrCidr, "/") { // CIDR
		prefix, err = netip.ParsePrefix(ipOrCidr)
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
	} else { // IP
		addr, err = netip.ParseAddr(ipOrCidr)
		if err != nil {
			return nil, false, err
		}
		addr = addr.Unmap()
	}

	return c.lookup(addr, prefix, searchList)
}

func (c *container) lookup(addr netip.Addr, prefix netip.Prefix, searchList []string) ([]string, bool, error) {
	selected := make(map[string]Entry)
	for _, name := range searchList {
		if name = normalizeEntryName(name); name != "" {
			selected[name] = c.entries[name]
		}
	}
	entries := c.entries
	if len(selected) > 0 && !c.checkNames {
		entries = selected
	}

	checkPrefix := prefix.IsValid() && !prefix.IsSingleIP()
	result := make([]string, 0, 8)
	for name, entry := range entries {
		if entry == nil { // requested name not in the container
			continue
		}
		if c.checkNames {
			name = normalizeEntryName(entry.GetName())
			if _, ok := selected[name]; len(selected) > 0 && !ok {
				continue
			}
		}

		var ipset *netipx.IPSet
		var err error
		if addr.Is4() {
			if !entry.HasIPv4Builder() {
				continue
			}
			ipset, err = entry.GetIPv4Set()
		} else {
			if !entry.HasIPv6Builder() {
				continue
			}
			ipset, err = entry.GetIPv6Set()
		}

		if err != nil {
			return nil, false, err
		}

		// Contains uses binary search. A missing address rules out the entire
		// prefix, but a hit still needs full coverage for non-host prefixes.
		if ipset.Contains(addr) && (!checkPrefix || ipset.ContainsPrefix(prefix)) {
			result = append(result, name)
		}
	}

	return result, len(result) > 0, nil
}
