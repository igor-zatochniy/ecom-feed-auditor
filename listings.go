package main

import (
	"net/url"
	"strings"
)

// Normalize product and offer links without leaving the document.
func listingAddress(base, raw string) (pageKey, bool) {
	if raw == "" {
		return pageKey{}, false
	}
	u, err := url.Parse(base)
	if err != nil {
		return pageKey{}, false
	}
	ref, err := u.Parse(raw)
	if err != nil || ref.Opaque != "" {
		return pageKey{}, false
	}
	q := productQuery(ref)
	if q == nil {
		return pageKey{}, false
	}
	return pageKey{strings.ToLower(ref.Host), productPath(ref), q.Encode()}, true
}

// Dropping an unpriced product can leave just a recommendation. Treat a
// different destination as evidence against selecting that card by default.
func pointsElsewhere(p *Page, items []listing) bool {
	final, okFinal := listingAddress(p.URL, p.URL)
	canonical, okCanonical := listingAddress(p.URL, p.Canonical)
	samePage := func(a, b pageKey) bool { return a.host == b.host && a.path == b.path }
	finalQuery, _ := url.ParseQuery(final.query)
	for _, l := range items {
		raw := firstField("url", l.offer, l.product)
		if raw == "" {
			continue
		}
		addr, ok := listingAddress(p.URL, raw)
		if !ok || !(okFinal && samePage(addr, final) || okCanonical && samePage(addr, canonical)) {
			return true
		}
		// A single product may advertise its default variant only in the
		// markup. A canonical URL must not mask two different explicit IDs.
		cardQuery, _ := url.ParseQuery(addr.query)
		a, b := cardQuery["variant"], finalQuery["variant"]
		if len(a) > 0 && len(b) > 0 && (len(a) != 1 || len(b) != 1 || a[0] == "" || a[0] != b[0]) {
			return true
		}
	}
	return false
}

type listingKey struct {
	sku     string
	address pageKey
}

// A missing SKU or address can only be filled from an unambiguous pair.
// Never let a partial record bridge distinct URLs or conflicting SKUs.
type counterpart[T comparable] struct {
	value     T
	ambiguous bool
}

func (c counterpart[T]) add(value T) counterpart[T] {
	var zero T
	if c.value != zero && c.value != value {
		c.ambiguous = true
	}
	c.value = value
	return c
}

func groupListings(base string, items []listing) [][]listing {
	if len(items) == 1 {
		return [][]listing{items}
	}
	keys := make([]listingKey, len(items))
	byAddress := make(map[pageKey]counterpart[string])
	bySKU := make(map[string]counterpart[pageKey])
	for i, l := range items {
		sku, ok := l.sku()
		if !ok {
			continue
		}
		var addr pageKey
		if raw := firstField("url", l.offer, l.product); raw != "" && (l.offer != nil || sku == "") {
			addr, ok = listingAddress(base, raw)
			if !ok {
				continue
			}
			if sku != "" {
				byAddress[addr] = byAddress[addr].add(sku)
				bySKU[sku] = bySKU[sku].add(addr)
			}
		}
		keys[i] = listingKey{sku, addr}
	}

	// At most one candidate per block may participate. Count all candidates
	// before merging so the outcome does not depend on script order.
	type blockKey struct {
		block int
		key   listingKey
	}
	seen := make(map[blockKey]int)
	ambiguous := make(map[listingKey]bool)
	for i, key := range keys {
		if key == (listingKey{}) {
			continue
		}
		if key.sku == "" {
			match := byAddress[key.address]
			if match.ambiguous {
				ambiguous[key] = true
			} else {
				key.sku = match.value
			}
		} else if key.address == (pageKey{}) {
			match := bySKU[key.sku]
			if match.ambiguous {
				ambiguous[key] = true
			} else {
				key.address = match.value
			}
		}
		keys[i] = key
		member := blockKey{items[i].block, key}
		if slot, exists := seen[member]; exists && (slot == 0 || slot != items[i].refSlot) {
			ambiguous[key] = true
		}
		seen[member] = items[i].refSlot
	}
	// A partial sibling may match several destinations. It must still
	// count as an alternative to the fully specified row in its own block.
	for member := range seen {
		key := member.key
		if key.sku == "" || key.address == (pageKey{}) {
			continue
		}
		_, skuOnly := seen[blockKey{member.block, listingKey{sku: key.sku}}]
		_, urlOnly := seen[blockKey{member.block, listingKey{address: key.address}}]
		if skuOnly || urlOnly {
			ambiguous[key] = true
		}
	}

	var groups [][]listing
	indexes := make(map[listingKey]int)
	for i, l := range items {
		key := keys[i]
		if key != (listingKey{}) && !ambiguous[key] {
			if j, exists := indexes[key]; exists {
				groups[j] = append(groups[j], l)
				continue
			}
			indexes[key] = len(groups)
		}
		groups = append(groups, []listing{l})
	}
	return groups
}

// Some themes omit the main item's URL, then emit linked recommendations.
// Only the first item qualifies and every other item must point elsewhere.
func firstIsMain(p *Page, items []listing) bool {
	if len(items) < 2 || items[0].alternative() || items[0].offer == nil || firstField("url", items[0].offer, items[0].product) != "" {
		return false
	}
	final, ok := resolvedPath(p.URL, p.URL)
	if !ok {
		return false
	}
	canonical, hasCanonical := resolvedPath(p.URL, p.Canonical)
	for _, l := range items[1:] {
		path, ok := resolvedPath(p.URL, firstField("url", l.offer, l.product))
		if l.alternative() || !ok || path == final || hasCanonical && path == canonical {
			return false
		}
	}
	return true
}
