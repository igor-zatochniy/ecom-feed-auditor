package main

import (
	"strings"
	"testing"
)

func TestProductRecords(t *testing.T) {
	main := jsonLD(wooGraph)
	item := `{"@type":"Product","sku":"T250","offers":{"url":"/oolong","price":329,"priceCurrency":"UAH","availability":"InStock"}}`
	other := strings.Replace(strings.Replace(item, `"sku":"T250",`, "", 1), "/oolong", "https://tea.example/oolong/", 1)
	related := strings.Replace(microTea, `<span itemprop="sku">`, `<link itemprop="url" href="/other"><span itemprop="sku">`, 1)
	related = strings.Replace(related, "T250", "OTHER", 1)
	for _, tc := range []struct{ name, page, variant, price string }{
		{"ReviewWidget", main + jsonLD(`{"@type":"Product","name":"Stars"}`), "exact", "PASS"},
		{"ReviewOnlyID", main + jsonLD(`{"@type":"Product","@id":"#rating"}`), "exact", "PASS"},
		{"OnlyUnpricedVariant", jsonLD(`{"@type":"ProductGroup","hasVariant":{"@type":"Product","sku":"T250"}}`), "unknown", "SKIPPED"},
		{"ReviewBefore", jsonLD(`{"@type":"Product","name":"Stars"}`) + main, "exact", "PASS"},
		{"UnpricedVariant", jsonLD(`{"@type":"ProductGroup","hasVariant":[{"@type":"Product","name":"Size S"},` + strings.Replace(item, `"url":"/oolong",`, "", 1) + `]}`), "unknown", "SKIPPED"},
		{"VariantRef", jsonLD(`[{"@type":"ProductGroup","hasVariant":[{"@id":"#other"},` + strings.Replace(item, `"url":"/oolong",`, "", 1) + `]},{"@id":"#other","@type":"Product","name":"Size S"}]`), "unknown", "SKIPPED"},
		{"Duplicate", jsonLD(item) + jsonLD(other), "exact", "PASS"},
		{"DuplicateNoSKUFirst", jsonLD(other) + jsonLD(item), "exact", "PASS"},
		{"Conflict", jsonLD(item) + jsonLD(strings.Replace(other, "329", "349", 1)), "exact", "UNKNOWN"},
		{"DifferentSKU", jsonLD(item) + jsonLD(strings.Replace(item, "T250", "OTHER", 1)), "unknown", "SKIPPED"},
		{"HasVariantSameSKU", jsonLD(`{"@type":"ProductGroup","hasVariant":[` + item + "," + item + `]}`), "unknown", "SKIPPED"},
		{"SameProductOffers", jsonLD(`{"@type":"Product","sku":"T250","offers":[{"url":"/oolong","price":329},{"url":"/oolong","price":149}]}`), "unknown", "SKIPPED"},
		{"FirstIsMain", microTea + related, "exact", "PASS"},
		{"FirstIsRelated", related + microTea, "unknown", "SKIPPED"},
		{"CanonicalSibling", `<link rel="canonical" href="/other/">` + microTea + related, "unknown", "SKIPPED"},
		{"Prom", jsonLD(strings.Replace(item, "/oolong", "/canonical-product", 1)), "exact", "PASS"},
		{"PrestaShop", `<main><div data-product="{}"></div></main>` + main, "exact", "PASS"},
		{"HiddenTemplate", `<main hidden><div data-product data-market="UA"></div></main>` + main, "unknown", "SKIPPED"},
		{"HTMLComment", jsonLD("  <!-- " + wooGraph + " --> "), "exact", "PASS"},
		{"CDATA", jsonLD("<![CDATA[" + wooGraph + "]]>"), "exact", "PASS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := compareShopPage(teaOffer(), tc.page, "", true)
			checkSelection(t, r, tc.variant, tc.price)
			if strings.HasPrefix(tc.name, "Duplicate") && r.Page.SKU != "T250" {
				t.Fatal("lost SKU", r.Page)
			}
			if tc.name == "Conflict" && r.Checks["PRICE_UNKNOWN"] != "UNKNOWN" {
				t.Fatal(r.Findings)
			}
		})
	}
}

func TestMarkupAmounts(t *testing.T) {
	for _, tc := range []struct{ price, want string }{
		{"329,00", "PASS"}, {"329,00 ₴", "PASS"}, {"329 грн", "PASS"}, {"329.0000", "PASS"}, {"12.990000", "PASS"},
		{"1.290", "UNKNOWN"}, {"1,290", "UNKNOWN"}, {"329.1234", "UNKNOWN"}, {"329.0001", "UNKNOWN"},
	} {
		t.Run(tc.price, func(t *testing.T) {
			o := teaOffer()
			if tc.price == "12.990000" {
				*o.Base = 1299
			}
			r := compareShopPage(o, jsonLD(strings.Replace(wooGraph, "329.00", tc.price, 1)), "", true)
			checkSelection(t, r, "exact", tc.want)
		})
	}
}

func TestSelectionReasons(t *testing.T) {
	for _, tc := range []struct{ name, page, reason string }{
		{"BrokenJSON", jsonLD(`{"@type":`), "Пропущен некорректный блок JSON-LD"},
		{"Range", jsonLD(wooRange), "149–599 UAH"},
		{"Lazy", jsonLD(wooRange) + `<form class="variations_form" data-product_variations="false"></form>`, "Магазин загружает варианты скриптом, в HTML их нет"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := compareShopPage(teaOffer(), tc.page, "", true)
			checkSelection(t, r, "unknown", "SKIPPED")
			if !strings.Contains(r.Page.Note, tc.reason) || !strings.Contains(r.Findings[0].Actual, tc.reason) {
				t.Fatal(r.Findings)
			}
		})
	}
}
