package main

import (
	"net/url"
	"strings"
)

// For a theme and a plug-in to share an anonymous offer, both must name
// the same destination. A missing or malformed URL supplies no identity.
func listingAddress(base string, l listing) (pageKey, bool) {
	raw := firstField("url", l.offer, l.product)
	if raw == "" || l.offer == nil {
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

func groupListings(base string, items []listing) [][]listing {
	if len(items) == 1 {
		return [][]listing{items}
	}
	// Collect all nonempty SKUs before merging. An anonymous record must
	// never bridge two distinct SKUs just because it was encountered first.
	type identity struct {
		sku     string
		address pageKey
	}
	keys := make([]identity, len(items))
	byAddress := make(map[pageKey]string)
	conflicts := make(map[pageKey]bool)
	for i, l := range items {
		if l.separate {
			continue
		}
		sku, ok := l.sku()
		if !ok {
			continue
		}
		keys[i].sku = sku
		if addr, ok := listingAddress(base, l); ok {
			keys[i].address = addr
			if sku != "" {
				if other := byAddress[addr]; other != "" && other != sku {
					conflicts[addr] = true
				}
				byAddress[addr] = sku
			}
		}
	}
	var groups [][]listing
	indexes := make(map[identity]int)
	for i, l := range items {
		key := keys[i]
		if key.sku == "" && key.address != (pageKey{}) {
			if conflicts[key.address] {
				key = identity{}
			} else {
				key.sku = byAddress[key.address]
			}
		}
		if key.sku != "" {
			key.address = pageKey{}
		}
		if j, exists := indexes[key]; exists {
			groups[j] = append(groups[j], l)
			continue
		}
		if key != (identity{}) {
			indexes[key] = len(groups)
		}
		groups = append(groups, []listing{l})
	}
	return groups
}

// Some themes omit the main item's URL, then emit linked recommendations.
// Only the first item qualifies and every other item must point elsewhere.
func firstIsMain(p *Page, items []listing) bool {
	if len(items) < 2 || items[0].separate || items[0].offer == nil || firstField("url", items[0].offer, items[0].product) != "" {
		return false
	}
	final, ok := resolvedPath(p.URL, p.URL)
	if !ok {
		return false
	}
	canonical, hasCanonical := resolvedPath(p.URL, p.Canonical)
	for _, l := range items[1:] {
		path, ok := resolvedPath(p.URL, firstField("url", l.offer, l.product))
		if l.separate || !ok || path == final || hasCanonical && path == canonical {
			return false
		}
	}
	return true
}
