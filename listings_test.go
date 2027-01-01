package main

import (
	"context"
	"strings"
	"testing"
)

// Use the complete web audit with a local transport so feed grouping, price
// currency and the evidence collected before URL redaction are all exercised.
func auditMarkup(t *testing.T, page string, offers ...Offer) []Result {
	t.Helper()
	c := defaults()
	c.Mode, c.Hosts, c.Currency = "web", []string{"tea.example"}, offers[0].Currency
	s := &Snapshot{Config: c, Offers: offers}
	w := newCrawler(context.Background(), c)
	w.rules["tea.example"] = policy{}
	w.client.Transport = &shopTransport{page: page}
	r := w.audit(begin(s), s, nil, nil)
	if r.Status != "completed" || len(r.Results) != len(offers) {
		t.Fatalf("incomplete audit: %+v", r.Head)
	}
	return r.Results
}

func TestCrossBlockPrices(t *testing.T) {
	const group = `{"@type":"ProductGroup","hasVariant":[
 {"@type":"Product","sku":"PACK-1","offers":{"@type":"Offer","price":"44.99","priceCurrency":"USD","availability":"InStock","url":"/products/x?variant=1"}},
 {"@type":"Product","sku":"PACK-3","offers":{"@type":"Offer","price":"99.99","priceCurrency":"USD","availability":"InStock","url":"/products/x?variant=3"}}]}`
	const plugin = `{"@type":"Product","sku":"PACK-3","offers":{"@type":"Offer","price":"44.99","priceCurrency":"USD","availability":"InStock","url":"/products/x?variant=3"}}`
	theme := jsonLD(group)
	app := jsonLD(plugin)
	for _, tc := range []struct{ name, page, sku, variant, price string }{
		{"Conflict", theme + app, "PACK-3", "exact", "UNKNOWN"},
		{"FeedWithoutSKU", theme + app, "", "exact", "UNKNOWN"},
		{"AppFirst", app + theme, "PACK-3", "exact", "UNKNOWN"},
		{"AppWithoutSKU", theme + strings.Replace(app, `"sku":"PACK-3",`, "", 1), "PACK-3", "exact", "UNKNOWN"},
		{"NoAppURL", theme + strings.Replace(app, `,"url":"/products/x?variant=3"`, "", 1), "PACK-3", "exact", "UNKNOWN"},
		{"SamePrice", theme + strings.Replace(app, "44.99", "99.99", 1), "PACK-3", "exact", "PASS"},
		{"RepeatedGroup", theme + theme, "PACK-3", "exact", "PASS"},
		{"ConflictingSKU", theme + strings.Replace(app, "PACK-3", "OTHER", 1), "PACK-3", "unknown", "SKIPPED"},
		{"DifferentAddress", theme + strings.Replace(app, "variant=3", "variant=2", 1), "PACK-3", "exact", "PASS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			price := int64(9999)
			o := Offer{ID: "pack", Link: "https://tea.example/products/x?variant=3", SKU: tc.sku, Base: &price, Currency: "USD", Stock: "in_stock"}
			r := auditMarkup(t, tc.page, o)[0]
			checkSelection(t, r, tc.variant, tc.price)
			if tc.price == "UNKNOWN" {
				if r.Page.Price != nil || r.StockState != "PASS" || r.Checks["PRICE_UNKNOWN"] != "UNKNOWN" || !strings.Contains(r.Page.PriceNote, "44,99 USD и 99,99 USD") {
					t.Fatalf("lost conflicting prices or availability: %+v, %+v", r.Page, r.Findings)
				}
			}
		})
	}
}

func TestListingBlockBoundaries(t *testing.T) {
	const small = `{"@type":"Product","sku":"T250","offers":{"url":"?variant=1","price":149,"priceCurrency":"UAH"}}`
	const large = `{"@type":"Product","sku":"T250","offers":{"url":"?variant=2","price":329,"priceCurrency":"UAH"}}`
	group := func(items string) string { return jsonLD(`{"@type":"ProductGroup","hasVariant":[` + items + `]}`) }
	products := group(small + "," + large)
	repeated := jsonLD(`{"@type":"Product","sku":"T250","offers":[
 {"url":"?variant=1","price":149,"priceCurrency":"UAH"},
 {"url":"?variant=2","price":329,"priceCurrency":"UAH"},
 {"url":"?variant=3","price":599,"priceCurrency":"UAH"}]}`)
	review := jsonLD(`{"@type":"Product","sku":"T250","name":"Reviews"}`)
	unlinked := strings.Replace(large, `"url":"?variant=2",`, "", 1)
	noURL := group(unlinked)
	referenced := jsonLD(`[{"@type":"ProductGroup","hasVariant":[{"@id":"#a"},{"@id":"#b"}]},` +
		strings.Replace(large, "{", `{"@id":"#a",`, 1) + "," + strings.Replace(large, "{", `{"@id":"#b",`, 1) + "]")
	for _, tc := range []struct{ name, page, query, variant, price string }{
		{"RepeatedOffers", repeated + repeated, "?variant=2", "exact", "PASS"},
		{"SharedSKU", products, "?variant=2", "exact", "PASS"},
		{"SharedSKURepeated", products + products, "?variant=2", "exact", "PASS"},
		{"OneBlockTwoMatches", group(large+","+large) + jsonLD(large), "?variant=2", "unknown", "SKIPPED"},
		{"AmbiguousPartialSibling", group(large+","+unlinked) + products, "?variant=2", "unknown", "SKIPPED"},
		{"AmbiguousPartialSiblingLast", products + group(large+","+unlinked), "?variant=2", "unknown", "SKIPPED"},
		{"ReferenceSiblings", referenced, "?variant=2", "unknown", "SKIPPED"},
		{"RepeatedReferences", jsonLD(shopGroup) + jsonLD(shopGroup), "?variant=2", "exact", "PASS"},
		{"DifferentSKUsWithAnonymousCopy", jsonLD(large) + jsonLD(strings.Replace(large, "T250", "OTHER", 1)) + jsonLD(strings.Replace(large, `"sku":"T250",`, "", 1)), "?variant=2", "unknown", "SKIPPED"},
		{"ReferenceAndPlugin", jsonLD(shopGroup) + jsonLD(`{"@type":"Product","sku":"T250","offers":{"url":"/products/oolong?variant=2","price":349,"priceCurrency":"UAH"}}`), "?variant=2", "exact", "UNKNOWN"},
		{"Review", noURL + review, "", "exact", "PASS"},
		{"ReviewFirst", review + noURL, "", "exact", "PASS"},
		{"AmbiguousReview", products + review, "?variant=2", "exact", "PASS"},
		{"SimpleDifferentURLs", jsonLD(small) + jsonLD(large), "?variant=2", "exact", "PASS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := teaOffer()
			o.Link += tc.query
			r := compareShopPage(o, tc.page, "", true)
			checkSelection(t, r, tc.variant, tc.price)
		})
	}
}

func TestSkippedProduct(t *testing.T) {
	widget := jsonLD(`{"@type":"Product","name":"Unpriced"}`)
	microWidget := `<div itemscope itemtype="https://schema.org/Product"><span itemprop="name">Unpriced</span></div>`
	other := jsonLD(`{"@type":"Product","url":"/other","sku":"OTHER","offers":{"price":149,"priceCurrency":"UAH","availability":"InStock"}}`)
	microOther := strings.Replace(strings.Replace(microTea, "T250", "OTHER", 1), `<span itemprop="sku">`, `<link itemprop="url" href="/other"><span itemprop="sku">`, 1)
	microOther = strings.ReplaceAll(microOther, "329", "149")
	for _, tc := range []struct{ name, page, variant, price string }{
		{"JSON", widget + other, "unknown", "SKIPPED"},
		{"BareID", jsonLD(`{"@type":"Product","@id":"#unpriced"}`) + other, "unknown", "SKIPPED"},
		{"OtherHost", widget + strings.Replace(other, "/other", "https://other.example/oolong", 1), "unknown", "SKIPPED"},
		{"Microdata", microWidget + microOther, "unknown", "SKIPPED"},
		{"NoFirstFallback", microWidget + microTea + microOther, "unknown", "SKIPPED"},
		{"NoURL", widget + jsonLD(wooGraph), "exact", "PASS"},
		{"SameURL", widget + jsonLD(strings.Replace(wooGraph, `"price":`, `"url":"/oolong/","price":`, 1)), "exact", "PASS"},
		{"Canonical", `<link rel="canonical" href="/canonical/">` + widget + jsonLD(strings.Replace(wooGraph, `"price":`, `"url":"/canonical","price":`, 1)), "exact", "PASS"},
	} {
		for _, sku := range []string{"T250", ""} {
			t.Run(tc.name+"/"+sku, func(t *testing.T) {
				o := teaOffer()
				o.SKU = sku
				checkSelection(t, compareShopPage(o, tc.page, "", true), tc.variant, tc.price)
			})
		}
	}
}

func TestProductVariantURLs(t *testing.T) {
	const variants = `[{"@type":"ProductGroup","hasVariant":[{"@id":"#one"},
 {"@type":"Product","url":"?variant=2","offers":{"price":329,"priceCurrency":"UAH","availability":"InStock"}}]},
 {"@id":"#one","@type":"Product","url":"?variant=1","offers":{"price":149,"priceCurrency":"UAH","availability":"InStock"}}]`
	one, two := teaOffer(), teaOffer()
	one.ID, two.ID, one.SKU, two.SKU = "1", "2", "", ""
	one.Link += "?variant=1"
	two.Link += "?variant=2"
	*one.Base = 14900
	for _, r := range auditMarkup(t, jsonLD(variants), one, two) {
		checkSelection(t, r, "exact", "PASS")
	}
}

func TestScriptCDATA(t *testing.T) {
	for _, wrap := range [][2]string{{"//<![CDATA[", "//]]>"}, {"/*<![CDATA[*/", "/*]]>*/"}} {
		page := jsonLD("  " + wrap[0] + "\n" + wooGraph + "\n" + wrap[1] + "  ")
		t.Run(wrap[0], func(t *testing.T) { checkSelection(t, compareShopPage(teaOffer(), page, "", true), "exact", "PASS") })
	}
}

func TestListingHistory(t *testing.T) {
	current := begin(demo())
	previous := current
	previous.Version = "1.5.0"
	if comparableRuns(previous, current) || comparableRuns(current, previous) {
		t.Fatal("listing selection changed since 1.5.0")
	}
}
