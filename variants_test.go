package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func checkSelection(t *testing.T, r Result, variant, price string) {
	t.Helper()
	if r.Variant != variant || r.PriceState != price {
		t.Fatalf("want %s/%s, got %s/%s: %+v", variant, price, r.Variant, r.PriceState, r.Findings)
	}
	if variant == "unknown" && (r.StockState != "SKIPPED" || r.Checks["VARIANT_UNKNOWN"] != "UNKNOWN" || r.Checks["VARIANT_WRONG"] != "") {
		t.Fatalf("compared an uncertain choice: %+v", r)
	}
}

func TestVariantRulesHistory(t *testing.T) {
	current := begin(demo())
	previous := current
	previous.Version = "1.4.0"
	if comparableRuns(previous, current) || comparableRuns(current, previous) {
		t.Fatal("changed variant rules must start a new comparison history")
	}
	if !comparableRuns(current, begin(demo())) {
		t.Fatal("same version and scope should remain comparable")
	}
}

func TestSharedFeedPage(t *testing.T) {
	const plain = `{"@type":"Product","offers":{"@type":"Offer","price":"160","priceCurrency":"UAH","availability":"InStock"}}`
	const choices = `{"@type":"Product","offers":[
 {"url":"?variant=1","price":"160","priceCurrency":"UAH","availability":"InStock"},
 {"url":"?variant=2","price":"300","priceCurrency":"UAH","availability":"InStock"},
 {"url":"?variant=3","price":"560","priceCurrency":"UAH","availability":"InStock"}]}`
	for _, mode := range []string{
		"Different", "Same", "Stock", "Currency", "Discount", "Tracking", "Token",
		"Variant", "GenericOffer", "OnlyProductURL", "OnlyTracking",
		"GTIN", "RepeatedGTIN", "SKU", "Woo", "Blocks", "Limit",
	} {
		t.Run(mode, func(t *testing.T) {
			c := defaults()
			c.Mode = "web"
			c.Hosts = []string{"tea.example"}
			c.At = "2026-12-24T12:00:00Z"
			s := &Snapshot{Config: c}
			page := jsonLD(plain)
			want, price := "unknown", "SKIPPED"
			for i, n := range []int64{16000, 30000, 56000} {
				o := teaOffer()
				o.ID = fmt.Sprint(i + 1)
				o.SKU = ""
				o.Base = &n
				switch mode {
				case "Same", "Stock", "Currency", "Discount":
					n = 16000
					if mode == "Same" {
						want, price = "exact", "PASS"
					}
					if i == 2 {
						switch mode {
						case "Stock":
							o.Stock = "out_of_stock"
						case "Currency":
							o.Currency = "EUR"
						case "Discount":
							sale := int64(10000)
							o.Sale = &sale
							o.Interval = "2026-12-01T00:00:00Z/2027-01-01T00:00:00Z"
						}
					}
				case "Tracking":
					o.Link += []string{"?utm_medium=x", "/?fbclid=1&variant=9", "?attribute_size=x&gclid=z&srsltid=1"}[i]
				case "Token":
					o.Link += "?pack=" + o.ID
					want, price = "exact", "PASS"
				case "Variant", "GenericOffer", "OnlyProductURL", "OnlyTracking":
					o.Link += "?variant=" + o.ID
					switch mode {
					case "Variant":
						page = jsonLD(choices)
						want, price = "exact", "PASS"
					case "OnlyProductURL":
						page = jsonLD(strings.Replace(plain, `"offers":`, `"url":"?variant=1","offers":`, 1))
					case "OnlyTracking":
						page = jsonLD(strings.Replace(plain, `"price":`, `"url":"?utm_medium=c","price":`, 1))
					}
				case "GTIN", "RepeatedGTIN":
					o.GTIN = []string{"4006381333931", "96385074", "036000291452"}[i]
					if mode == "RepeatedGTIN" {
						o.GTIN = "4006381333931"
					}
					page = jsonLD(strings.Replace(plain, `"offers":`, `"gtin":"4006381333931","offers":`, 1))
				case "SKU":
					o.SKU = "T" + o.ID
					page = jsonLD(strings.Replace(plain, `"offers":`, `"sku":"T1","offers":`, 1))
				case "Woo", "Blocks":
					if i == 2 {
						continue
					}
					n = []int64{14900, 32900}[i]
					o.Link += "?attribute_pa_weight=" + []string{"100g", "250g"}[i]
					page = jsonLD(wooRange) + wooForm
					if mode == "Blocks" {
						page = blockForm + blockData
					}
					want, price = "exact", "PASS"
				case "Limit":
					s.Config.Limit = 1
				}
				s.Offers = append(s.Offers, o)
			}
			w := newCrawler(context.Background(), s.Config)
			w.client.Transport = &shopTransport{page: page}
			w.rules["tea.example"] = policy{}
			report := w.audit(begin(s), s, nil, nil)
			if len(report.Results) != len(s.Offers) {
				t.Fatal(report.Status)
			}
			for i, r := range report.Results {
				if mode == "Limit" && i > 0 {
					if report.Status != "partial" || r.Page != nil {
						t.Fatal(report.Status, r.Page)
					}
					continue
				}
				if mode == "SKU" || mode == "GTIN" {
					want, price = "exact", "PASS"
					if i != 0 {
						want, price = "wrong", "SKIPPED"
					}
				}
				if mode == "Token" && i != 0 {
					price = "FAIL"
				}
				checkSelection(t, r, want, price)
				if mode == "Different" && !strings.Contains(r.Page.Note, "разными ценами или наличием: 3") {
					t.Fatal(r.Page.Note)
				}
			}
		})
	}
}

func TestConfigurablePrice(t *testing.T) {
	for _, tc := range []struct{ name, sku, gtin, want, price string }{
		{"ParentSKU", "OTHER", "", "unknown", "SKIPPED"}, {"NoSKU", "", "", "unknown", "SKIPPED"},
		{"SameSKU", "T250", "", "exact", "PASS"}, {"GTIN", "", "4006381333931", "exact", "PASS"},
		{"DifferentGTIN", "", "96385074", "unknown", "SKIPPED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := teaOffer()
			o.SKU, o.GTIN = tc.sku, tc.gtin
			page := `<body class="catalog-product-view page-product-configurable theme">` + jsonLD(strings.Replace(wooGraph, `"sku":`, `"gtin":"4006381333931","sku":`, 1))
			r := compareShopPage(o, page, "", true)
			checkSelection(t, r, tc.want, tc.price)
			if tc.want == "unknown" && !strings.Contains(r.Page.Note, "только общая цена товара с вариантами") {
				t.Fatal(r.Page.Note)
			}
		})
	}
	o := teaOffer()
	o.SKU = ""
	checkSelection(t, compareShopPage(o, `<input name="super_attribute[123]">`+jsonLD(wooGraph), "", true), "exact", "PASS")
}

func TestFormOwnership(t *testing.T) {
	foreign := `<form class="variations_form" data-product_id="91" action="/other" data-product_variations='[{"sku":"OTHER","display_price":200,"is_in_stock":false}]'></form>`
	for _, sku := range []string{"", "T250"} {
		o := teaOffer()
		o.SKU = sku
		checkSelection(t, compareShopPage(o, `<body class="single postid-9">`+jsonLD(wooGraph)+foreign, "", true), "exact", "PASS")
	}
	for _, tc := range []struct{ name, head, attrs string }{
		{"ID", `<body class="type postid-9 foo">`, `data-product_id="9" action="/other"`},
		{"Path", "", `data-product_id="8" action="/oolong/?ref=cart"`},
		{"Canonical", `<link rel="canonical" href="https://tea.example/tea/">`, `action="/tea"`},
		{"JSONProduct", "", `action="/product"`},
		{"Unmarked", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			own := strings.Replace(wooForm, "<form ", "<form "+tc.attrs+" ", 1)
			page := tc.head + jsonLD(strings.Replace(wooRange, `"sku":`, `"url":"/product/","sku":`, 1)) + own + own + foreign
			o := teaOffer()
			o.Link += "?attribute_pa_weight=250g"
			checkSelection(t, compareShopPage(o, page, "", true), "exact", "PASS")
		})
	}
}

func TestNormalizedProductLinks(t *testing.T) {
	for _, tc := range []struct{ name, path, redirect, page, want, price string }{
		{"Slash", "/oolong", "/oolong/", jsonLD(wooGraph), "exact", "PASS"},
		{"UTF8", "/%d1%87", "/%D1%87/", jsonLD(wooGraph), "exact", "PASS"},
		{"Blocks", "/%d1%87?attribute_pa_weight=250g", "/%D1%87/?attribute_pa_weight=250g", blockForm + strings.ReplaceAll(blockData, "/oolong", "/%d1%87"), "exact", "PASS"},
		{"Locale", "/products/x?variant=2", "/uk/products/x?variant=2", jsonLD(shopGroup), "exact", "PASS"},
		{"NoConfirmation", "/old?variant=2", "/new?variant=2", jsonLD(strings.Replace(wooGraph, `"price":`, `"url":"?variant=999","price":`, 1)), "unknown", "SKIPPED"},
		{"OtherID", "/old?variant=1", "/new?variant=2", jsonLD(shopGroup), "unknown", "SKIPPED"},
		{"Repeated", "/old?variant=2&variant=2", "/new?variant=2", jsonLD(shopGroup), "unknown", "SKIPPED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := teaOffer()
			o.SKU = ""
			o.Link = "https://tea.example" + tc.path
			checkSelection(t, compareShopPage(o, tc.page, tc.redirect, true), tc.want, tc.price)
		})
	}
}
