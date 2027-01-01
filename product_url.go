package main

import (
	"net/url"
	"strings"
	"time"
)

// Path is already percent-decoded by net/url. Do not unescape it twice.
func productPath(u *url.URL) string {
	return strings.TrimSuffix(u.Path, "/")
}

func resolvedPath(base, raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", false
	}
	ref, err := u.Parse(raw)
	if err != nil || ref.Opaque != "" {
		return "", false
	}
	return productPath(ref), true
}

type pageKey struct {
	host, path, query string
}

func feedPageKey(raw string) (pageKey, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return pageKey{}, false
	}
	q := productQuery(u)
	if q == nil {
		return pageKey{}, false
	}
	for name := range q {
		if name == "variant" || strings.HasPrefix(strings.ToLower(name), "attribute_") {
			q.Del(name)
		}
	}
	return pageKey{strings.ToLower(u.Hostname()), productPath(u), q.Encode()}, true
}

type feedPage struct {
	count           int
	price           *int64
	currency, stock string
	different       bool
}

// Include rows beyond the crawl limit: the first visited URL can also be
// used by a later row. Compare amounts by value, including active discounts.
func groupFeedPages(offers []Offer, at time.Time) []*feedPage {
	byPage := make(map[pageKey]*feedPage)
	rows := make([]*feedPage, len(offers))
	for i, o := range offers {
		key, ok := feedPageKey(o.Link)
		if !ok {
			continue
		}
		group := byPage[key]
		price := effective(o, at)
		if group == nil {
			group = &feedPage{price: price, currency: o.Currency, stock: o.Stock}
			byPage[key] = group
		} else if group.currency != o.Currency || group.stock != o.Stock || !equalPrice(group.price, price) {
			group.different = true
		}
		group.count++
		rows[i] = group
	}
	return rows
}

func equalPrice(a, b *int64) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func variantID(raw string) string {
	u, err := url.Parse(raw)
	if err == nil {
		if ids := productQuery(u)["variant"]; len(ids) == 1 {
			return ids[0]
		}
	}
	return ""
}

// The caller supplies the selected Offer URL, falling back only to the URL
// of an explicit hasVariant child. A standalone product names just a page.
func (p *Page) confirmOffer(raw string) {
	if raw == "" || !matchesOfferURL(p.URL, raw) {
		return
	}
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	q := productQuery(u)
	if len(q) == 0 {
		return
	}
	for _, values := range q {
		if len(values) != 1 || values[0] == "" {
			return
		}
	}
	p.variantNamed = true
	if id := q.Get("variant"); id != "" {
		p.offerVariant = id
	}
}
