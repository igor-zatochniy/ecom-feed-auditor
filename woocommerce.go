package main

import (
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const wooBlocksSource = "woocommerce-blocks"

// Cart forms in related products can carry a complete but unrelated set
// of variations. Match the article ID or a known product path first.
func productForms(nodes []*html.Node, classes []string, p *Page, products []productNode) []string {
	if len(nodes) == 0 {
		return nil
	}
	ids := make(map[string]bool)
	for _, class := range classes {
		if id, ok := strings.CutPrefix(class, "postid-"); ok {
			if _, err := strconv.ParseUint(id, 10, 64); err == nil {
				ids[id] = true
			}
		}
	}
	paths := make(map[string]bool)
	for _, raw := range []string{p.URL, p.Canonical} {
		if path, ok := resolvedPath(p.URL, raw); ok {
			paths[path] = true
		}
	}
	if p.Source == "json-ld" {
		for _, product := range products {
			if path, ok := resolvedPath(p.URL, schemaString(product.item["url"])); ok {
				paths[path] = true
			}
		}
	}
	var forms []string
	seen := make(map[string]bool)
	for _, n := range nodes {
		id, action := attr(n, "data-product_id"), attr(n, "action")
		path, ok := resolvedPath(p.URL, action)
		if (id != "" || action != "") && !ids[id] && !(ok && paths[path]) {
			continue
		}
		rows := attr(n, "data-product_variations")
		if !seen[rows] {
			forms = append(forms, rows)
			seen[rows] = true
		}
	}
	return forms
}

type wooBlocks struct {
	forms   int
	scripts []string
}

// Simple products also use the Blocks cart form. Only the variation selector
// indicates that the single Offer in the parent's JSON-LD may be misleading.
func wooVariationForm(form *html.Node) bool {
	if attr(form, "data-wp-interactive") != "woocommerce/add-to-cart-with-options" {
		return false
	}
	for n := range form.Descendants() {
		if attr(n, "data-block-name") == "woocommerce/add-to-cart-with-options-variation-selector" ||
			n.Data == "input" && attr(n, "name") == "variation_id" {
			return true
		}
	}
	return false
}

// Never fetch a permalink. Compare it with the unredacted final URL, requiring
// a complete and unambiguous choice, even when only one size is available.
func wooOptionKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Path == "" {
		return ""
	}
	q := productQuery(u)
	found := false
	for key, values := range q {
		if strings.HasPrefix(key, "attribute_") {
			if len(values) != 1 || values[0] == "" {
				return ""
			}
			found = true
		}
	}
	if !found {
		return ""
	}
	return productPath(u) + "?" + q.Encode()
}

func (w wooBlocks) selectVariant(p *Page) {
	p.Source = wooBlocksSource
	child, count := w.match(p.URL)
	if child == nil {
		p.unknownVariants(count)
		if count == 0 {
			p.Note = "Не удалось прочитать варианты WooCommerce Blocks"
		}
		return
	}
	p.variantNamed = true
	p.SKU = strings.TrimSpace(str(child["sku"]))
	prices, _ := child["prices"].(object)
	p.Currency = strings.ToUpper(str(prices["currency_code"]))
	p.Price = wooPrice(prices)
	if !currencyRx.MatchString(p.Currency) || p.Price == nil {
		p.Price = nil
		p.PriceNote = "Не удалось определить цену и валюту варианта WooCommerce Blocks"
	}
	if child["is_on_backorder"] == true {
		p.Stock = "backorder"
	} else if available, ok := child["is_in_stock"].(bool); ok {
		p.Stock = stock(strconv.FormatBool(available))
	}
	cart, _ := child["add_to_cart"].(object)
	if minQty, ok := cart["minimum"]; ok {
		qty, err := strconv.Atoi(str(minQty))
		if err != nil || qty < 1 {
			p.Unready = true
			p.Note = "Не удалось установить минимальное количество товара"
			return
		}
		p.MinQty = qty
	}
}

func (w wooBlocks) match(final string) (object, int) {
	if w.forms != 1 || len(w.scripts) != 1 {
		return nil, 0
	}
	raw, ok := decodeBlock(w.scripts[0])
	root, _ := raw.(object)
	state, _ := root["state"].(object)
	data, _ := state["woocommerce/products"].(object)
	id := str(data["productId"])
	products, _ := data["products"].(object)
	parent, _ := products[id].(object)
	if !ok || id == "" || str(parent["id"]) != id || parent["type"] != "variable" {
		return nil, 0
	}
	// The same script can contain recommendations. Only inspect the
	// variations listed by the current product, never a global SKU match.
	rows, _ := parent["variations"].([]any)
	variants, _ := data["productVariations"].(object)
	key := wooOptionKey(final)
	if key == "" {
		return nil, len(rows)
	}
	var selected object
	seen := make(map[string]bool)
	for _, row := range rows {
		ref, _ := row.(object)
		childID := str(ref["id"])
		child, _ := variants[childID].(object)
		if childID == "" || seen[childID] || str(child["id"]) != childID || str(child["parent"]) != id || child["type"] != "variation" {
			return nil, len(rows)
		}
		seen[childID] = true
		option := wooOptionKey(str(child["permalink"]))
		if option == "" {
			return nil, len(rows)
		}
		if option != key {
			continue
		}
		if active := data["variationId"]; selected != nil || active != nil && str(active) != childID {
			return nil, len(rows)
		}
		selected = child
	}
	return selected, len(rows)
}

// The Store API encodes prices as integer strings in currency-specific units.
// Feed Auditor stores hundredths. Never round a price to make it comparable.
func wooPrice(prices object) *int64 {
	digits := str(prices["price"])
	unit, err := strconv.Atoi(str(prices["currency_minor_unit"]))
	if err != nil || unit < 0 || unit > 4 || digits == "" || len(digits) > 13+unit {
		return nil
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return nil
		}
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return nil
	}
	for ; unit < 2; unit++ {
		n *= 10
	}
	for ; unit > 2; unit-- {
		if n%10 != 0 {
			return nil
		}
		n /= 10
	}
	return &n
}
