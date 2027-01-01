package main

import (
	"context"
	"strings"
	"testing"
)

const priceGroup = `{"@type":"ProductGroup","hasVariant":[
 {"@type":"Product","sku":"PACK-1","offers":{"url":"/products/x?variant=1","price":"44.99","priceCurrency":"USD","availability":"InStock"}},
 {"@type":"Product","sku":"PACK-3","offers":{"url":"/products/x?variant=3","price":"99.99","priceCurrency":"USD","availability":"InStock"}}]}`
const pricePlugin = `{"@type":"Product","sku":"PACK-3","offers":{"url":"/products/x?variant=3","price":"44.99","priceCurrency":"USD","availability":"InStock"}}`

func runPriceAudit(t *testing.T, page, sku string, prev *Report) *Report {
	t.Helper()
	price := int64(9999)
	o := Offer{ID: "pack", SKU: sku, GTIN: "4006381333931", Link: "https://tea.example/products/x?variant=3", Base: &price, Currency: "USD", Stock: "in_stock"}
	c := defaults()
	c.Mode, c.Hosts, c.Currency = "web", []string{"tea.example"}, "USD"
	s := &Snapshot{Config: c, Offers: []Offer{o}}
	w := newCrawler(context.Background(), c)
	w.rules["tea.example"] = policy{}
	w.client.Transport = &shopTransport{page: page}
	r := w.audit(begin(s), s, prev, nil)
	if r.Status != "completed" || len(r.Results) != 1 {
		t.Fatalf("incomplete audit: %+v", r.Head)
	}
	return r
}

func TestSchemaPriceConflict(t *testing.T) {
	const code = "SCHEMA_PRICE_CONFLICT"
	group, plugin := jsonLD(priceGroup), jsonLD(pricePlugin)
	for _, sku := range []string{"PACK-3", ""} {
		t.Run("SKU="+sku, func(t *testing.T) {
			bad := runPriceAudit(t, group+plugin, sku, nil)
			r := bad.Results[0]
			checkSelection(t, r, "exact", "UNKNOWN")
			if bad.Summary.Failed != 1 || bad.Summary.FailedIDs != 1 || bad.Summary.Unknown != 0 || bad.Summary.PriceDiff != 0 || bad.Summary.Compared != 0 || r.StockState != "PASS" {
				t.Fatal(bad.Summary, r.Findings)
			}
			if len(r.Findings) != 2 || r.Checks["PRICE_UNKNOWN"] != "UNKNOWN" || r.Checks[code] != "FAIL" || r.Checks["PRICE_DIFF"] != "" {
				t.Fatal(r.Findings)
			}
			for _, f := range r.Findings {
				if f.Rule == code && (f.Title != "Две цены одного варианта" || f.Owner != "SEO" || f.Priority != "P2" || f.Outcome != "FAIL" || f.Expected != "Одна цена варианта" || f.Actual != "44,99 USD и 99,99 USD" || f.Action != "Оставьте в разметке один источник цены или выводите в обоих блоках цену выбранного варианта") {
					t.Fatal(f)
				}
			}
			for _, fixedPage := range []string{group + strings.Replace(plugin, "44.99", "99.99", 1), group} {
				fixed := runPriceAudit(t, fixedPage, sku, bad)
				x := fixed.Results[0]
				checkSelection(t, x, "exact", "PASS")
				if len(x.Findings) != 0 || x.Checks[code] != "PASS" || state(fixed, "pack", code) != "fixed" || fixed.Summary.Clean != 1 {
					t.Fatal(x.Findings, x.Checks, fixed.Events)
				}
			}
			inconclusive := runPriceAudit(t, group+strings.Replace(plugin, "44.99", "bad", 1), sku, bad)
			if state(inconclusive, "pack", code) != "unconfirmed" {
				t.Fatal(inconclusive.Events)
			}
		})
	}
}

func TestSchemaPriceEvidence(t *testing.T) {
	group := jsonLD(priceGroup)
	plugin := func(value string) string { return jsonLD(strings.Replace(pricePlugin, `"price":"44.99"`, value, 1)) }
	for _, tc := range []struct{ name, page, note string }{
		{"TwoInOne", plugin(`"price":[44.99,99.99]`), "Разные действующие цены"},
		{"Tiers", plugin(`"priceSpecification":[{"price":44.99},{"price":99.99}]`), "Разные действующие цены"},
		{"MultipleAndSingle", group + plugin(`"price":[44.99,49.99]`), "Разные действующие цены"},
		{"TwoDefinitionsOneReference", jsonLD(`[{"@type":"Product","sku":"PACK-3","offers":{"@id":"#price"}},
   {"@id":"#price","price":44.99,"priceCurrency":"USD","availability":"InStock"},
   {"@id":"#price","price":99.99,"priceCurrency":"USD","availability":"InStock"}]`), "Разные действующие цены"},
		{"MixedCurrencies", group + jsonLD(strings.NewReplacer("44.99", "89.99", "USD", "EUR").Replace(pricePlugin)), "Разные валюты у одного варианта"},
		{"InvalidPrice", group + plugin(`"price":"44.990"`), "Не удалось разобрать цену в разметке"},
		{"ThirdInvalid", group + jsonLD(pricePlugin) + plugin(`"price":"bad"`), "Не удалось разобрать цену в разметке"},
		{"MissingCurrency", group + jsonLD(strings.Replace(pricePlugin, `,"priceCurrency":"USD"`, "", 1)), "Разные действующие цены"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := runPriceAudit(t, tc.page, "PACK-3", nil)
			r := report.Results[0]
			checkSelection(t, r, "exact", "UNKNOWN")
			if len(r.Findings) != 1 || r.Findings[0].Rule != "PRICE_UNKNOWN" || !strings.HasPrefix(r.Findings[0].Actual, tc.note) || r.Checks["SCHEMA_PRICE_CONFLICT"] != "" || report.Summary.Failed != 0 || report.Summary.Unknown != 1 {
				t.Fatal(r.Findings, r.Checks, report.Summary)
			}
		})
	}
	t.Run("UnmatchedVariant", func(t *testing.T) {
		r := runPriceAudit(t, group+jsonLD(pricePlugin), "PACK-1", nil).Results[0]
		checkSelection(t, r, "wrong", "SKIPPED")
		if r.Checks["SCHEMA_PRICE_CONFLICT"] != "" {
			t.Fatal(r.Findings)
		}
	})
	t.Run("SaleSpecification", func(t *testing.T) {
		r := runPriceAudit(t, group+plugin(`"priceSpecification":[{"price":110,"priceType":"ListPrice"},{"price":44.99,"priceType":"SalePrice"}]`), "PACK-3", nil).Results[0]
		if r.Checks["SCHEMA_PRICE_CONFLICT"] != "FAIL" {
			t.Fatal(r.Findings)
		}
	})
}

func TestReviewCardVariant(t *testing.T) {
	widget := jsonLD(`{"@type":"Product","name":"Reviews"}`)
	for _, tc := range []struct{ name, link, card, variant, price string }{
		{"Implicit", "/products/x", "/products/x?variant=2", "exact", "PASS"},
		{"Different", "/products/x?variant=3", "/products/x?variant=2", "unknown", "SKIPPED"},
		{"DifferentHost", "/products/x", "https://other.example/products/x?variant=2", "unknown", "SKIPPED"},
		{"OnlyFeed", "/products/x?variant=2", "/products/x/", "exact", "PASS"},
		{"OtherParameters", "/products/x?variant=2&ref=ad", "/products/x/?variant=2&lang=en", "exact", "PASS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := teaOffer()
			o.Link = "https://tea.example" + tc.link
			page := widget + jsonLD(strings.Replace(wooGraph, `"price":`, `"url":"`+tc.card+`","price":`, 1))
			checkSelection(t, compareShopPage(o, page, "", true), tc.variant, tc.price)
		})
	}
}

func TestPriceConflictHistoryVersion(t *testing.T) {
	current := begin(demo())
	previous := current
	previous.Version = "1.5.1"
	if comparableRuns(current, previous) || comparableRuns(previous, current) {
		t.Fatal("different price rules share a baseline")
	}
}
