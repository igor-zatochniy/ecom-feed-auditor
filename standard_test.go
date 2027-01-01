package main

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const shopURL = "https://tea.example/oolong"

type shopTransport struct {
	page, redirect string
}

func (s *shopTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/html"}},
		Body:       io.NopCloser(strings.NewReader(s.page)),
		Request:    req,
	}
	if s.redirect != "" {
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", s.redirect)
		s.redirect = ""
	}
	return resp, nil
}

// Run through the real redirect handling and URL redaction without network I/O.
func compareShopPage(o Offer, page, redirect string, unique bool) Result {
	c := defaults()
	c.Mode = "web"
	c.Hosts = []string{"tea.example"}
	w := newCrawler(context.Background(), c)
	w.rules["tea.example"] = policy{}
	w.client.Transport = &shopTransport{page, redirect}
	p := w.observe(o)
	r := Result{Offer: cleanOffer(o), Price: o.Base, Checks: map[string]string{}, PriceState: "SKIPPED", StockState: "SKIPPED"}
	r.compare(p, c, unique)
	return r
}

func teaOffer() Offer {
	price := int64(32900)
	return Offer{ID: "tea", SKU: "T250", Link: shopURL, Base: &price, Currency: "UAH", Stock: "in_stock"}
}

func jsonLD(s string) string {
	return `<script type="application/ld+json">` + s + `</script>`
}

const wooGraph = `{"@context":"https://schema.org","@graph":[
	{"@type":"BreadcrumbList","itemListElement":[{"@type":"ListItem","position":1}]},
	{"@type":"Product","sku":"T250","offers":[{"@type":"Offer","price":"329.00",
	"priceCurrency":"UAH","availability":"https://schema.org/InStock"}]}]}`

const wooRange = `{"@type":"Product","sku":"PARENT","offers":{"@type":"AggregateOffer",
	"lowPrice":149,"highPrice":599,"priceCurrency":"UAH"}}`

const wooForm = `<form class="cart variations_form" data-product_variations='[
	{"sku":"T100","display_price":149,"is_in_stock":false,"attributes":{"attribute_pa_weight":"100g"}},
	{"sku":"T250","display_price":329,"is_in_stock":true,"attributes":{"attribute_pa_weight":"250g"}}
]'></form>`

const shopGroup = `[{"@type":"ProductGroup","sku":"PARENT","hasVariant":[
	{"@type":"Product","sku":"T100","offers":{"@type":"Offer","url":"/oolong?variant=1","price":149,"priceCurrency":"UAH","availability":"OutOfStock"}},
	{"@id":"#large"}]},
	{"@id":"#large","@type":["Thing","https://schema.org/Product"],"sku":"T250","offers":[{"@id":"#o"}]},
	{"@id":"#o","@type":"Offer","url":"https://tea.example/products/oolong?variant=2","price":329,"priceCurrency":"UAH","availability":"InStock"}]`

const microTea = `<div itemscope itemtype="https://schema.org/Product">
	<span itemprop="sku"><b>T250</b></span>
	<div itemprop="offers" itemscope itemtype="http://schema.org/Offer">
		<meta itemprop="priceCurrency" content="UAH">
		<data itemprop="price" value="329.00">329 грн</data>
		<link itemprop="availability" href="https://schema.org/InStock">
	</div>
</div>`

func TestStandardPages(t *testing.T) {
	woo := jsonLD(wooGraph)
	variations := jsonLD(wooRange) + wooForm
	shop := jsonLD(shopGroup)
	high := strings.Replace(woo, `"329.00"`, "349", 1)
	sale := strings.Replace(woo, `"price":"329.00"`, `"priceSpecification":[
		{"price":399,"priceType":"https://schema.org/ListPrice"},
		{"price":329,"priceType":"https://schema.org/SalePrice"}]`, 1)
	neighbors := jsonLD(`{"@type":"ItemList","itemListElement":[{"@type":"Product","sku":"other"}]}`) +
		jsonLD(`{"@type":`) + strings.Replace(woo, `"sku":"T250"`, `"sku":"T250","isRelatedTo":{"@type":"Product","sku":"other"}`, 1)
	encode := func(s string) string { return url.QueryEscape(url.QueryEscape(s)) }
	cyrillic := strings.NewReplacer("pa_weight", url.QueryEscape("вага"), "250g", url.QueryEscape("велика")).Replace(variations)
	cyrillicQuery := "?attribute_" + encode("вага") + "=" + encode("велика")
	const (
		pass = "PASS"
		skip = "SKIPPED"
	)
	for _, tc := range []struct {
		name, html, query, redirect            string
		noSKU                                  bool
		source, variant, price, stock, finding string
	}{
		{"Woo329", woo, "", "", false, "json-ld", "exact", pass, pass, ""},
		{"Woo349", high, "", "", false, "json-ld", "exact", "FAIL", pass, "PRICE_DIFF"},
		{"WooOutOfStock", strings.Replace(woo, "InStock", "OutOfStock", 1), "", "", false, "json-ld", "exact", pass, "FAIL", "STOCK_DIFF"},
		{"WooSale", sale, "", "", false, "json-ld", "exact", pass, pass, ""},
		{"Woo250g", variations, "?attribute_pa_weight=250g", "", false, "json-ld", "exact", pass, pass, ""},
		{"Woo100g", variations, "?attribute_pa_weight=100g", "", false, "json-ld", "wrong", skip, skip, "VARIANT_WRONG"},
		{"WooMissingAttribute", variations, "", "", false, "json-ld", "unknown", skip, skip, "VARIANT_UNKNOWN"},
		{"WooCyrillic", cyrillic, cyrillicQuery, "", false, "json-ld", "exact", pass, pass, ""},
		{"WooAggregate", jsonLD(wooRange), "", "", false, "json-ld", "unknown", skip, skip, "VARIANT_UNKNOWN"},
		{"Shopify2", shop, "?variant=2", "", false, "json-ld", "exact", pass, pass, ""},
		{"ShopifyWithoutSKU", shop, "?variant=2", "", true, "json-ld", "exact", pass, pass, ""},
		{"ShopifyLostVariant", shop, "?variant=2", "/oolong", false, "json-ld", "unknown", skip, skip, "VARIANT_UNKNOWN"},
		{"Shopify1", shop, "?variant=1", "", false, "json-ld", "wrong", skip, skip, "VARIANT_WRONG"},
		{"Microdata", microTea, "", "", false, "microdata", "exact", pass, pass, ""},
		{"HiddenMicrodata", "<div hidden>" + microTea + "</div>", "", "", false, "microdata", "exact", pass, pass, ""},
		{"RelatedAndBroken", neighbors, "", "", false, "json-ld", "exact", pass, pass, "SCHEMA_REVIEW"},
		{"SamePrice", woo + woo, "", "", false, "json-ld", "exact", pass, pass, ""},
		{"DifferentPrices", woo + high, "", "", false, "json-ld", "exact", "UNKNOWN", pass, "PRICE_UNKNOWN"},
		{"MissingProduct", "<main>Loading</main>", "", "", false, "", "unknown", skip, skip, "VARIANT_UNKNOWN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := teaOffer()
			o.Link += tc.query
			if tc.noSKU {
				o.SKU = ""
			}
			r := compareShopPage(o, tc.html, tc.redirect, true)
			p := r.Page
			t.Logf("%s %s price=%s stock=%s %v", p.Source, r.Variant, r.PriceState, r.StockState, r.Findings)
			if p.Source != tc.source || r.Variant != tc.variant || r.PriceState != tc.price || r.StockState != tc.stock {
				t.Fatalf("unexpected result: %+v page: %+v", r, p)
			}
			if tc.name == "DifferentPrices" {
				if len(r.Findings) != 2 || r.Checks[tc.finding] != "UNKNOWN" || r.Checks["SCHEMA_PRICE_CONFLICT"] != "FAIL" {
					t.Fatalf("expected unknown price and a markup conflict, got %+v", r.Findings)
				}
			} else if tc.finding == "" && len(r.Findings) != 0 || tc.finding != "" && (len(r.Findings) != 1 || r.Findings[0].Rule != tc.finding) {
				t.Fatalf("expected %q, got %+v", tc.finding, r.Findings)
			}
			if p.SchemaPrice != nil || r.Checks["SCHEMA_PRICE_DIFF"] != "" || r.Checks["MARKET_DIFF"] != "" || r.Checks["CONTEXT_UNKNOWN"] != "" {
				t.Fatalf("unobserved checks: %v", r.Checks)
			}
			if tc.variant == "exact" && p.SKU != "T250" || tc.variant == "wrong" && p.SKU != "T100" {
				t.Fatalf("selected %q", p.SKU)
			}
			switch tc.name {
			case "DifferentPrices":
				if !strings.Contains(p.PriceNote, "329") || !strings.Contains(p.PriceNote, "349") || p.Price != nil {
					t.Fatal(p)
				}
			case "Woo250g":
				if !strings.Contains(p.URL, "attribute_pa_weight=250g") {
					t.Fatal(p.URL)
				}
			case "MissingProduct":
				if !strings.HasPrefix(p.Note, "Товар не найден") {
					t.Fatal(p.Note)
				}
			case "WooMissingAttribute", "ShopifyLostVariant":
				if !strings.Contains(p.Note, "2") || p.Price != nil {
					t.Fatal(p)
				}
			}
		})
	}
}

func TestStandardHistory(t *testing.T) {
	current := begin(demo())
	for _, v := range []string{"1.2.1", "1.2.2"} {
		old := current
		old.Version = v
		if comparableRuns(current, old) || comparableRuns(old, current) {
			t.Fatalf("mixed audit rules %s and %s", v, current.Version)
		}
	}
}

// Hydrogen can distinguish offers by option names, without a SKU or variant ID.
// The URL shown in a report must still open the same offer after redaction.
func TestHydrogenReportLinks(t *testing.T) {
	const base = "/board?Color=Blue&Size=154cm"
	const carbon = base + "&Binding+mount=Nested&Material=Carbon-fiber"
	const glass = base + "&Binding+mount=Nested&Material=Fiberglass"
	const otherMount = base + "&Binding+mount=Optimistic&Material=Carbon-fiber"
	page := jsonLD(`{"@type":"Product","offers":[
		{"@type":"Offer","url":"` + carbon + `","price":329,"priceCurrency":"UAH","availability":"InStock"},
		{"@type":"Offer","url":"` + glass + `","price":329,"priceCurrency":"UAH","availability":"InStock"},
		{"@type":"Offer","url":"` + otherMount + `","price":329,"priceCurrency":"UAH","availability":"InStock"}
	]}`)
	for _, path := range []string{carbon, glass, otherMount} {
		o := teaOffer()
		o.SKU = ""
		o.Link = "https://tea.example" + path + "&utm_source=test"
		o.Raw = map[string]string{"link": o.Link}
		r := compareShopPage(o, page, "", false)
		if r.Variant != "exact" || r.PriceState != "PASS" || len(r.Page.Chain) != 1 {
			t.Fatal(r, r.Page)
		}
		for _, link := range []string{r.Offer.Link, r.Offer.Raw["link"], r.Page.URL, r.Page.Chain[0]} {
			if strings.Contains(link, "utm_source") || !sameDestination(o.Link, link) {
				t.Errorf("lost variant or retained tracking: %s -> %s", path, link)
			}
		}
		o.Link = r.Offer.Link
		if replay := compareShopPage(o, page, "", false); replay.Variant != "exact" {
			t.Errorf("reopening %s: %s", o.Link, replay.Variant)
		}
	}
	if got := safeURL("https://tea.example/board?Material=Wood&token=secret&Binding%20mount=Nested&private=secret#secret"); got != "https://tea.example/board?Binding+mount=Nested&Material=Wood" {
		t.Fatal(got)
	}
}

func TestStandardIdentifiers(t *testing.T) {
	noSKU := jsonLD(strings.Replace(wooGraph, `"sku":"T250",`, "", 1))
	gtin := strings.Replace(noSKU, `"offers":`, `"gtin":"123","gtin13":"4006381333931","offers":`, 1)
	for _, tc := range []struct {
		name, html, query, redirect, feedGTIN, variant string
	}{
		{"MissingPageSKU", noSKU, "", "", "", "exact"},
		{"TrackingOnly", noSKU, "?x=1&utm_source=test&gclid=3", "/oolong?fbclid=1&x=1&srsltid=2", "", "exact"},
		{"ChangedHiddenParameter", noSKU, "?pack=250", "/oolong?pack=100", "", "unknown"},
		{"ChangedPath", noSKU, "", "/other", "", "unknown"},
		{"GTINBeforeURL", gtin, "", "", "96385074", "wrong"},
		{"GTINAfterRedirect", gtin, "", "/other", "04006381333931", "exact"},
		{"ConflictingGTINFields", strings.Replace(gtin, `"gtin":"123"`, `"gtin8":"96385074"`, 1), "", "", "4006381333931", "unknown"},
		{"SameGTINDifferentLength", strings.Replace(gtin, `"gtin":"123"`, `"gtin14":"04006381333931"`, 1), "", "", "4006381333931", "exact"},
		{"ConflictingSKU", strings.Replace(microTea, `<span itemprop="sku">`, `<meta itemprop="sku" content="T100"><span itemprop="sku">`, 1), "", "", "", "unknown"},
		{"RepeatedSKU", strings.Replace(microTea, `<span itemprop="sku">`, `<meta itemprop="sku" content="T250"><span itemprop="sku">`, 1), "", "/other", "", "exact"},
		{"SKUAndGTINConflict", strings.Replace(gtin, `"gtin":`, `"sku":"T250","gtin":`, 1), "", "", "96385074", "ambiguous"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := teaOffer()
			o.Link += tc.query
			o.GTIN = tc.feedGTIN
			r := compareShopPage(o, tc.html, tc.redirect, true)
			if r.Variant != tc.variant || (r.PriceState == "PASS") != (tc.variant == "exact") {
				t.Fatal(r.Variant, r.PriceState, r.Findings)
			}
			if strings.Contains(r.Page.URL+strings.Join(r.Page.Chain, ""), "?") {
				t.Fatal("unredacted URL", r.Page)
			}
		})
	}
}

func TestStandardSelection(t *testing.T) {
	woo := jsonLD(wooGraph)
	single := jsonLD(wooRange) + `<form class="variations_form" data-product_variations='[
		{"sku":"T250","display_price":329,"is_in_stock":true,"attributes":{"attribute_pa_weight":"250g"}}
	]'></form>`
	lazy := `<form class="variations_form" data-product_variations="false"></form>`
	wildcard := jsonLD(wooRange) + strings.Replace(wooForm, "250g", "", 1)
	pathOffers := jsonLD(`{"@type":"Product","offers":{"@type":"AggregateOffer","priceCurrency":"UAH","offers":[
		{"@type":"Offer","sku":"T100","url":"/tea?pack=small","price":149},
		{"@type":"Offer","sku":"T250","url":"/oolong?pack=large&x=1","price":329}
	]}}`)
	another := jsonLD(`{"@type":"Product","sku":"T100","offers":{"price":99,"priceCurrency":"UAH"}}`)
	for _, tc := range []struct {
		name, page, query, variant, price string
	}{
		{"TemplateFirst", "<main>" + product + "</main>" + woo, "", "wrong", "SKIPPED"},
		{"MultipleTemplates", "<main>" + product + product + "</main>" + woo, "", "unknown", "SKIPPED"},
		{"HiddenTemplate", "<main hidden>" + product + "</main>" + woo, "", "unknown", "SKIPPED"},
		{"JSONFirst", another + microTea, "", "wrong", "SKIPPED"},
		{"MalformedJSONFallback", jsonLD(`{} trailing`) + microTea, "", "exact", "PASS"},
		{"WooLazy", woo + lazy, "", "unknown", "SKIPPED"},
		{"WooSingleDefault", single, "", "exact", "PASS"},
		{"WooSingleWrongAttribute", single, "?attribute_pa_weight=100g", "unknown", "SKIPPED"},
		{"WooSingleDuplicateAttribute", single, "?attribute_pa_weight=100g&attribute_pa_weight=250g", "unknown", "SKIPPED"},
		{"WooSelected", strings.Replace(woo, `"sku":`, `"inProductGroupWithID":"group","sku":`, 1) + lazy, "", "exact", "PASS"},
		{"WooWildcard", wildcard, "?attribute_pa_weight=500g", "exact", "PASS"},
		{"WooOverlap", wildcard, "?attribute_pa_weight=100g", "unknown", "SKIPPED"},
		{"OfferPath", pathOffers, "?x=1&utm_medium=feed&pack=large", "exact", "PASS"},
		{"NoMatchingPath", pathOffers, "?pack=large", "unknown", "SKIPPED"},
		{"DuplicateVariant", jsonLD(shopGroup), "?variant=1&variant=2", "unknown", "SKIPPED"},
		{"MalformedVariant", jsonLD(shopGroup), "?variant=2&variant=%zz", "unknown", "SKIPPED"},
		{"MissingOfferRef", jsonLD(`{"@type":"Product","offers":[{"@id":"#missing"},{"@type":"Offer","sku":"T250","url":"?variant=2","price":329,"priceCurrency":"UAH"}]}`), "?variant=1", "unknown", "SKIPPED"},
		{"MissingOnlyVariant", jsonLD(`{"@type":"ProductGroup","hasVariant":{"@id":"#missing"}}`), "", "unknown", "SKIPPED"},
		{"MissingOnlyAggregateChild", jsonLD(`{"@type":"Product","offers":{"@type":"AggregateOffer","offers":{"@id":"#missing"}}}`), "", "unknown", "SKIPPED"},
		{"ResolvedSibling", jsonLD(`{"@type":"Product","offers":[{"@id":"#missing"},{"@type":"Offer","sku":"T250","url":"?variant=2","price":329,"priceCurrency":"UAH"}]}`), "?variant=2", "exact", "PASS"},
		{"WooExtraAttribute", single, "?attribute_pa_weight=250g&attribute_pack=box", "unknown", "SKIPPED"},
		{"TypedOfferRef", jsonLD(strings.Replace(shopGroup, `[{"@id":"#o"}]`, `[{"@id":"#o","@type":"Offer"}]`, 1)), "?variant=2", "exact", "PASS"},
		{"RelatedRef", strings.Replace(woo, `"sku":`, `"isSimilarTo":{"@id":"#other"},"sku":`, 1) + jsonLD(`{"@type":"Product","@id":"#other","sku":"other"}`), "", "exact", "PASS"},
		{"ReviewOfMainProduct", strings.Replace(woo, `"sku":`, `"@id":"#tea","review":{"itemReviewed":{"@id":"#tea"}},"sku":`, 1), "", "exact", "PASS"},
		{"BrokenVariantRef", jsonLD(`{"@type":"ProductGroup","hasVariant":[{"@id":"#missing"},{"@type":"Product","sku":"T250"}]}`), "", "unknown", "SKIPPED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := teaOffer()
			o.Link += tc.query
			r := compareShopPage(o, tc.page, "", true)
			if r.Variant != tc.variant || r.PriceState != tc.price {
				t.Fatal(r, r.Page)
			}
		})
	}
	if _, err := parsePages([]byte(`{"id":{"status":200,"source":"json-ld"}}`)); err == nil {
		t.Fatal("a snapshot cannot enable web-only comparisons")
	}
}

func TestStandardPrices(t *testing.T) {
	t.Run("ExcessiveReferences", func(t *testing.T) {
		refs := strings.Repeat(`{"@id":"#o"},`, 100)
		defs := strings.Repeat(`,{"@id":"#o","price":329,"priceCurrency":"UAH"}`, 100)
		page := jsonLD(`[{"@type":"Product","sku":"T250","offers":[` + refs + `{"@id":"#o"}]}` + defs + `]`)
		r := compareShopPage(teaOffer(), page, "", true)
		if !r.Page.Unready || r.PriceState != "SKIPPED" {
			t.Fatal(r, r.Page)
		}
	})
	t.Run("ConflictingOfferReferences", func(t *testing.T) {
		page := jsonLD(`{"@type":"Product","sku":"T250","offers":{"@id":"#o"}}`) +
			jsonLD(`{"@id":"#o","@type":"Offer","price":"329","priceCurrency":"UAH"}`) +
			jsonLD(`{"@id":"#o","@type":"Offer","price":349,"priceCurrency":"UAH"}`)
		r := compareShopPage(teaOffer(), page, "", true)
		if r.PriceState != "UNKNOWN" || !strings.Contains(r.Page.PriceNote, "329") || !strings.Contains(r.Page.PriceNote, "349") {
			t.Fatal(r, r.Page)
		}
	})
	for _, tc := range []struct{ name, fields, price string }{
		{"Single", `"priceSpecification":{"price":329}`, "PASS"},
		{"Multiple", `"priceSpecification":[{"price":329},{"price":349,"priceType":"SalePrice"}]`, "UNKNOWN"},
		{"MissingPriceRef", `"priceSpecification":[{"price":329},{"@id":"#missing"}]`, "UNKNOWN"},
		{"DirectPriceFirst", `"price":329,"priceSpecification":{"price":349}`, "PASS"},
		{"UnitAndReferencePrices", `"priceSpecification":[{"price":1,"referenceQuantity":{"value":1}},
			{"price":2,"priceType":"RegularPrice"},{"price":3,"priceType":"StrikethroughPrice"},
			{"price":4,"priceType":"SRP"},{"price":5,"priceType":"MSRP"},{"price":"329.00"}]`, "PASS"},
		{"NoActivePrice", `"priceSpecification":{"price":329,"priceType":"ListPrice"}`, "UNKNOWN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := jsonLD(strings.Replace(wooGraph, `"price":"329.00"`, tc.fields, 1))
			r := compareShopPage(teaOffer(), page, "", true)
			if r.PriceState != tc.price || r.StockState != "PASS" {
				t.Fatal(r, r.Page)
			}
		})
	}
}
