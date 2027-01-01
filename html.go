package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}
func has(n *html.Node, k string) bool {
	for _, a := range n.Attr {
		if a.Key == k {
			return true
		}
	}
	return false
}
func walk(n *html.Node, f func(*html.Node) bool) {
	if n.Type == html.ElementNode && !f(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, f)
	}
}
func visible(n *html.Node) bool {
	style := strings.ToLower(strings.Join(strings.Fields(attr(n, "style")), ""))
	return !has(n, "hidden") && !strings.EqualFold(attr(n, "aria-hidden"), "true") && !strings.Contains(style, "display:none") && !strings.Contains(style, "visibility:hidden") && n.Data != "template" && n.Data != "noscript"
}
func noIndexDirective(content string) bool {
	content = strings.ReplaceAll(content, ":", " ")
	for _, token := range strings.Fields(strings.ReplaceAll(content, ",", " ")) {
		if strings.EqualFold(token, "noindex") || strings.EqualFold(token, "none") {
			return true
		}
	}
	return false
}
func visibleText(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
			b.WriteByte(' ')
			return
		}
		if x.Type != html.ElementNode || !visible(x) || x.Data == "script" || x.Data == "style" {
			return
		}
		for child := x.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// Only interpret a single unambiguous public price in this template.
func priceText(s string) (*int64, string, error) {
	v := strings.ToUpper(strings.TrimSpace(s))
	for _, symbol := range []struct{ suffix, code string }{{"ГРН.", "UAH"}, {"ГРН", "UAH"}, {"₴", "UAH"}, {"ZŁ", "PLN"}, {"€", "EUR"}, {"₽", "RUB"}} {
		if strings.HasSuffix(v, symbol.suffix) {
			v = strings.TrimSpace(strings.TrimSuffix(v, symbol.suffix)) + " " + symbol.code
			break
		}
	}
	return amount(strings.ReplaceAll(v, ",", "."), ".")
}
func templateProduct(n *html.Node) bool {
	return has(n, "data-product") && (has(n, "data-market") || has(n, "data-variant-ready"))
}

func extractHTML(b []byte, p *Page) {
	root, e := html.Parse(bytes.NewReader(b))
	if e != nil {
		p.Note = "Ошибка HTML"
		p.Unready = true
		return
	}
	var roots []*html.Node
	p.NoIndexKnown = true
	var blocks []string
	walk(root, func(n *html.Node) bool {
		if !visible(n) {
			return false
		}
		switch n.Data {
		case "html":
			p.Locale = attr(n, "lang")
		case "meta":
			if strings.EqualFold(attr(n, "name"), "robots") && noIndexDirective(attr(n, "content")) {
				p.NoIndex = true
			}
		case "link":
			if strings.EqualFold(attr(n, "rel"), "canonical") {
				p.Canonical = attr(n, "href")
			}
		case "script":
			if strings.EqualFold(attr(n, "type"), "application/ld+json") && n.FirstChild != nil {
				blocks = append(blocks, n.FirstChild.Data)
			}
		}
		if templateProduct(n) {
			for a := n.Parent; a != nil; a = a.Parent {
				if a.Data == "main" {
					roots = append(roots, n)
					break
				}
			}
		}
		return true
	})
	if len(roots) == 0 {
		extractStandard(root, p)
		return
	}
	if len(roots) != 1 {
		p.Note = fmt.Sprintf("Блоков main [data-product]: %d", len(roots))
		p.Unready = true
		return
	}
	n := roots[0]
	p.Market = attr(n, "data-market")
	p.Currency = strings.ToUpper(attr(n, "data-currency"))
	p.Brand = attr(n, "data-brand")
	if has(n, "data-min-qty") {
		qty, err := strconv.Atoi(attr(n, "data-min-qty"))
		if err != nil || qty < 1 {
			p.Note = "Не удалось установить минимальное количество товара"
			p.Unready = true
			return
		}
		p.MinQty = qty
	}
	p.RegionRequired = attr(n, "data-region-required") == "true"
	p.Unready = attr(n, "data-variant-ready") != "true"
	if p.Unready {
		p.Note = "Блок покупки не готов. Для JS-страницы загрузите снимок."
	}
	prices, stocks := 0, 0
	walk(n, func(x *html.Node) bool {
		if !visible(x) {
			return false
		}
		if has(x, "data-variant") && attr(x, "aria-pressed") == "true" {
			p.Candidates = append(p.Candidates, attr(x, "data-sku"))
			p.GTIN = attr(x, "data-gtin")
		}
		if attr(x, "data-price-role") == "current" {
			prices++
			v := attr(x, "data-value")
			if strings.Contains(v, ",") {
				v = strings.ReplaceAll(v, ",", ".")
			}
			a, cur, e := amount(v, ".")
			if e == nil {
				p.Price = a
			}
			shownCurrency := ""
			if text := visibleText(x); text != "" {
				shown, code, err := priceText(text)
				shownCurrency = code
				if err != nil {
					p.PriceNote = "Не удалось однозначно разобрать текст публичной цены"
				} else if a != nil && *shown != *a {
					p.PriceNote = "Цена в тексте карточки расходится с data-value"
				}
			}
			for _, code := range []string{cur, strings.ToUpper(attr(x, "data-currency")), shownCurrency} {
				if code == "" {
					continue
				}
				if p.Currency != "" && p.Currency != code {
					p.PriceNote = fmt.Sprintf("Конфликт валют на странице: %s и %s", p.Currency, code)
				} else {
					p.Currency = code
				}
			}
		}
		if has(x, "data-order-state") {
			stocks++
			p.Stock = stock(attr(x, "data-order-state"))
			shown := stock(visibleText(x))
			if shown != "" && shown != p.Stock || (p.Stock == "in_stock" && (has(x, "disabled") || attr(x, "aria-disabled") == "true")) {
				p.StockNote = "Статус заказа противоречит тексту или доступности кнопки"
				p.Stock = ""
			}
		}
		return true
	})
	if len(p.Candidates) == 1 {
		p.SKU = p.Candidates[0]
	}
	if prices != 1 || p.PriceNote != "" {
		p.Price = nil
		p.Currency = ""
		if prices > 1 {
			p.PriceNote = "Найдено несколько активных цен"
		}
	}
	if stocks != 1 {
		p.Stock = ""
	}
	if p.SKU != "" {
		schema(blocks, p)
	}
}

type object = map[string]any

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}
func list(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return []any{v}
}
func typed(o object, t string) bool {
	for _, x := range list(o["@type"]) {
		v := str(x)
		if v == t || strings.HasSuffix(v, "/"+t) {
			return true
		}
	}
	return false
}

// Decode JSON-LD without silently replacing repeated properties at any nesting level.
func schemaValue(d *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, fmt.Errorf("превышена глубина JSON-LD")
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		obj := object{}
		for d.More() {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok {
				return nil, fmt.Errorf("неверный ключ JSON-LD")
			}
			if _, dup := obj[name]; dup {
				return nil, fmt.Errorf("повторное поле JSON-LD")
			}
			value, err := schemaValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			obj[name] = value
		}
		_, err = d.Token()
		return obj, err
	case json.Delim('['):
		var values []any
		for d.More() {
			value, err := schemaValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		_, err = d.Token()
		return values, err
	default:
		return t, nil
	}
}

func schema(blocks []string, p *Page) {
	refs := map[string]object{}
	ambiguous := map[string]bool{}
	var products []object
	var offers []object
	var scan func(any, int)
	scan = func(v any, depth int) {
		if depth > 64 {
			return
		}
		switch o := v.(type) {
		case []any:
			for _, x := range o {
				scan(x, depth+1)
			}
		case object:
			if id := str(o["@id"]); id != "" && len(o) > 1 {
				if _, ok := refs[id]; ok {
					ambiguous[id] = true
				}
				refs[id] = o
			}
			if typed(o, "Product") && str(o["sku"]) == p.SKU {
				products = append(products, o)
			}
			for _, x := range o {
				scan(x, depth+1)
			}
		}
	}
	for _, block := range blocks {
		d := json.NewDecoder(strings.NewReader(block))
		d.UseNumber()
		v, err := schemaValue(d, 0)
		if err != nil {
			p.SchemaNote = "Некорректный блок JSON-LD или повторяющиеся поля"
			return
		}
		if _, err = d.Token(); err != io.EOF {
			p.SchemaNote = "Есть лишние данные после блока JSON-LD"
			return
		}
		scan(v, 0)
	}
	for _, prod := range products {
		for _, v := range list(prod["offers"]) {
			o, ok := v.(object)
			if !ok {
				continue
			}
			if ambiguous[str(o["@id"])] {
				p.SchemaNote = "Несколько определений одного @id в JSON-LD"
				return
			}
			if ref := refs[str(o["@id"])]; ref != nil {
				o = ref
			}
			if typed(o, "Offer") && (str(o["sku"]) == "" || str(o["sku"]) == p.SKU) {
				offers = append(offers, o)
			}
		}
	}
	if len(offers) != 1 {
		p.SchemaNote = fmt.Sprintf("Связанных Offer для SKU %s: %d", p.SKU, len(offers))
		return
	}
	o := offers[0]
	p.SchemaPath = "Product[sku=" + p.SKU + "].offers"
	p.SchemaStock = stock(str(o["availability"]))
	p.SchemaCurrency = strings.ToUpper(strings.TrimSpace(str(o["priceCurrency"])))
	a, code, err := amount(str(o["price"]), ".")
	if code != "" && p.SchemaCurrency != "" && code != p.SchemaCurrency {
		p.SchemaNote = "Поля price и priceCurrency в Offer указывают разные валюты"
		return
	}
	if err == nil {
		p.SchemaPrice = a
	} else {
		p.SchemaNote = "У Offer нет однозначной цены"
	}
}
