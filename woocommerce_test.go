package main

import (
	"strings"
	"testing"
)

const blockForm = `<form data-wp-interactive="woocommerce/add-to-cart-with-options">
	<div data-block-name="woocommerce/add-to-cart-with-options-variation-selector"></div>
	<input type="hidden" name="variation_id">
</form>`

const blockData = `<script type="application/json" id="wp-script-module-data-@wordpress/interactivity">
{"state":{"woocommerce/products":{
	"productId":5,"variationId":null,
	"products":{"5":{"id":5,"type":"variable","variations":[{"id":6},{"id":7}]},
		"8":{"id":8,"type":"variable","variations":[{"id":9}]}},
	"productVariations":{
		"6":{"id":6,"parent":5,"type":"variation","sku":"T100","permalink":"/oolong?attribute_pa_weight=100g",
			"prices":{"price":"14900","currency_minor_unit":2,"currency_code":"UAH"},"is_in_stock":false},
		"7":{"id":7,"parent":5,"type":"variation","sku":"T250","permalink":"https://tea.example/oolong?attribute_pa_weight=250g",
			"prices":{"price":"32900","currency_minor_unit":2,"currency_code":"UAH"},"is_in_stock":true,
			"is_on_backorder":false,"add_to_cart":{"minimum":1}},
		"9":{"id":9,"parent":8,"type":"variation","sku":"OTHER","permalink":"/oolong?attribute_pa_weight=250g"}
	}
}}}</script>`

func TestWooBlocks(t *testing.T) {
	parent := jsonLD(`{"@type":"Product","sku":"5","offers":{"@type":"Offer","price":"199","priceCurrency":"UAH","availability":"OutOfStock"}}`)
	page := parent + blockForm + blockData
	const chosen = "?attribute_pa_weight=250g"
	change := func(from, to string) string { return strings.Replace(page, from, to, 1) }
	for _, tc := range []struct {
		name, html, query, redirect string
		variant, price, stock       string
	}{
		{"ParentOnly", page, "", "", "unknown", "SKIPPED", "SKIPPED"},
		{"OneSizeStillUnselected", change(`[{"id":6},{"id":7}]`, `[{"id":7}]`), "", "", "unknown", "SKIPPED", "SKIPPED"},
		{"Chosen", page, chosen + "&utm_source=ad", "", "exact", "PASS", "PASS"},
		{"WithoutSchema", blockForm + blockData, chosen, "", "exact", "PASS", "PASS"},
		{"RedirectLostChoice", page, chosen, "/oolong", "unknown", "SKIPPED", "SKIPPED"},
		{"RedirectChangedChoice", page, chosen, "/oolong?attribute_pa_weight=100g", "wrong", "SKIPPED", "SKIPPED"},
		{"MissingState", parent + blockForm, chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"RepeatedState", page + blockData, chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"RepeatedForm", page + blockForm, chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"DuplicateKeys", change(`"productId":5`, `"productId":1,"productId":5`), chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"DuplicateLink", change("100g", "250g"), chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"RepeatedID", change(`[{"id":6}`, `[{"id":6},{"id":6}`), chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"BrokenLink", change("?attribute_pa_weight=100g", ""), chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"MissingVariation", change(`[{"id":6}`, `[{"id":404}`), chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"DuplicateAttribute", change("250g", "250g&attribute_pa_weight=250g"), chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"WrongParent", change(`"7":{"id":7,"parent":5`, `"7":{"id":7,"parent":8`), chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"InvalidID", change(`"variationId":null`, `"variationId":6`), chosen, "", "unknown", "SKIPPED", "SKIPPED"},
		{"InvalidSize", page, "?attribute_pa_weight=999g", "", "unknown", "SKIPPED", "SKIPPED"},
		{"ExcessParameter", page, chosen + "&attribute_color=red", "", "unknown", "SKIPPED", "SKIPPED"},
		{"RepeatedSize", page, chosen + "&attribute_pa_weight=100g", "", "unknown", "SKIPPED", "SKIPPED"},
		{"PriceChanged", change("32900", "34900"), chosen, "", "exact", "FAIL", "PASS"},
		{"Unavailable", change(`"is_in_stock":true`, `"is_in_stock":false`), chosen, "", "exact", "PASS", "FAIL"},
		{"Backorder", change(`"is_on_backorder":false`, `"is_on_backorder":true`), chosen, "", "exact", "PASS", "FAIL"},
		{"MissingPrice", change(`"32900"`, `null`), chosen, "", "exact", "UNKNOWN", "PASS"},
		{"MinimumQuantity", change(`"minimum":1`, `"minimum":2`), chosen, "", "", "SKIPPED", "SKIPPED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := teaOffer()
			o.Link += tc.query
			r := compareShopPage(o, tc.html, tc.redirect, true)
			if r.Page.Source != wooBlocksSource || r.Variant != tc.variant || r.PriceState != tc.price || r.StockState != tc.stock {
				t.Fatalf("got %s, %s, %s: %+v %+v", r.Variant, r.PriceState, r.StockState, r.Page, r.Findings)
			}
			if tc.variant == "unknown" && (r.Page.SKU != "" || r.Page.Price != nil || r.Page.Stock != "" || r.Checks["VARIANT_UNKNOWN"] != "UNKNOWN") {
				t.Fatal("used parent data", r.Page, r.Findings)
			}
			if tc.name == "ParentOnly" && !strings.Contains(r.Page.Note, "2") {
				t.Fatal(r.Page.Note)
			}
			if tc.variant == "exact" && r.Page.SKU != "T250" {
				t.Fatal(r.Page.SKU)
			}
		})
	}
}

func TestWooBlocksPrecedence(t *testing.T) {
	selected := jsonLD(strings.Replace(wooGraph, `"sku":"T250"`, `"sku":"T250","inProductGroupWithID":"5"`, 1))
	simple := `<form data-wp-interactive="woocommerce/add-to-cart-with-options"></form>`
	for _, page := range []string{selected + blockForm + blockData, jsonLD(wooGraph) + simple + blockData, microTea + simple + blockData} {
		r := compareShopPage(teaOffer(), page, "", true)
		if r.Page.Source == wooBlocksSource || r.Variant != "exact" || r.PriceState != "PASS" || r.StockState != "PASS" {
			t.Fatal(r.Page, r.Findings)
		}
	}
	o := teaOffer()
	o.SKU = ""
	r := compareShopPage(o, jsonLD(wooGraph)+blockForm+blockData, "", true)
	if r.Variant != "unknown" {
		t.Fatal("matched an unselected size by URL", r.Page)
	}
	if _, err := parsePages([]byte(`{"id":{"status":200,"source":"woocommerce-blocks"}}`)); err == nil {
		t.Fatal("snapshot supplied the source")
	}
}

func TestWooBlocksHistory(t *testing.T) {
	current := begin(demo())
	previous := current
	previous.Version = "1.3.0"
	if comparableRuns(current, previous) || comparableRuns(previous, current) {
		t.Fatal("a change in variant detection must not count as a fix to a feed")
	}
}

func TestWooPrice(t *testing.T) {
	for _, tc := range []struct {
		price, unit string
		want        int64
	}{
		{"329", "0", 32900}, {"9", "1", 90}, {"32900", "2", 32900}, {"0", "2", 0},
		{"329000", "3", 32900}, {"329001", "3", -1}, {"-10", "2", -1}, {"1.00", "2", -1},
		{"219", "", -1}, {"100", "-1", -1}, {"999999999999999999999", "2", -1},
	} {
		got := wooPrice(object{"price": tc.price, "currency_minor_unit": tc.unit})
		if got == nil && tc.want >= 0 || got != nil && *got != tc.want {
			t.Errorf("%q unit %q: got %v, want %d", tc.price, tc.unit, got, tc.want)
		}
	}
}
