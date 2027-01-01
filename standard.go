package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

func (p Page) standard() bool {
	return p.Source == "json-ld" || p.Source == "microdata" || p.Source == wooBlocksSource
}

func decodeBlock(s string) (any, bool) {
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	v, err := schemaValue(d, 0)
	if err != nil {
		return nil, false
	}
	_, err = d.Token()
	return v, err == io.EOF
}

func unwrapJSONLD(s string) string {
	s = strings.TrimSpace(s)
	for _, pair := range [][2]string{
		{"<!--", "-->"}, {"<![CDATA[", "]]>"},
		{"//<![CDATA[", "//]]>"}, {"/*<![CDATA[*/", "/*]]>*/"},
	} {
		if strings.HasPrefix(s, pair[0]) && strings.HasSuffix(s, pair[1]) {
			return strings.TrimSuffix(strings.TrimPrefix(s, pair[0]), pair[1])
		}
	}
	return s
}

func extractStandard(root *html.Node, p *Page) {
	var blocks []any
	var forms []*html.Node
	var bodyClasses []string
	var woo wooBlocks
	walk(root, func(n *html.Node) bool {
		// A hidden template still has precedence, but cannot provide a public price.
		if templateProduct(n) {
			for a := n.Parent; a != nil; a = a.Parent {
				if a.Data == "main" {
					p.Unready = true
					p.Note = "Блоков main [data-product]: 0"
					return false
				}
			}
		}
		switch n.Data {
		case "body":
			bodyClasses = strings.Fields(attr(n, "class"))
			p.configurable = slices.Contains(bodyClasses, "page-product-configurable")
		case "script":
			mime, _, _ := strings.Cut(attr(n, "type"), ";")
			if strings.EqualFold(strings.TrimSpace(mime), "application/json") && attr(n, "id") == "wp-script-module-data-@wordpress/interactivity" && n.FirstChild != nil {
				woo.scripts = append(woo.scripts, n.FirstChild.Data)
			}
			if strings.EqualFold(strings.TrimSpace(mime), "application/ld+json") && n.FirstChild != nil {
				if v, ok := decodeBlock(unwrapJSONLD(n.FirstChild.Data)); ok {
					blocks = append(blocks, v)
				} else {
					p.SchemaNote = "Пропущен некорректный блок JSON-LD или блок с повторяющимися полями"
				}
			}
		case "form":
			if slices.Contains(strings.Fields(attr(n, "class")), "variations_form") && has(n, "data-product_variations") {
				forms = append(forms, n)
			}
			if wooVariationForm(n) {
				woo.forms++
			}
		}
		return true
	})
	if p.Unready {
		return
	}
	g := readGraph(blocks)
	if g.found() {
		p.Source = "json-ld"
	} else {
		g = readGraph(microdata(root))
		if !g.found() && woo.forms == 0 {
			p.Unready = true
			p.Note = "Товар не найден: на странице нет Product в JSON-LD, microdata и шаблоне main [data-product]"
			if p.SchemaNote != "" {
				p.Note += ". " + p.SchemaNote
			}
			return
		}
		p.Source = "microdata"
	}
	g.selectVariant(p, productForms(forms, bodyClasses, p, g.products), woo)
	if g.remaining < 0 {
		p.Unready = true
		p.Note = "Слишком много повторных ссылок в разметке товара"
		p.SKU, p.GTIN, p.Stock, p.Price = "", "", "", nil
	}
}

// Convert itemscope boundaries into nested objects. Hidden meta and link elements
// are valid data sources. Repeated properties have the same shape as JSON arrays.
func microdata(root *html.Node) []any {
	var items []any
	var visit func(*html.Node, object)
	visit = func(n *html.Node, parent object) {
		scope := parent
		if n.Type == html.ElementNode {
			props := strings.Fields(attr(n, "itemprop"))
			var value any
			if has(n, "itemscope") {
				var types []any
				for _, t := range strings.Fields(attr(n, "itemtype")) {
					types = append(types, strings.TrimSuffix(t, "/"))
				}
				scope = object{"@type": types}
				if id := attr(n, "itemid"); id != "" {
					scope["@id"] = id
				}
				if len(props) == 0 {
					items = append(items, scope)
				} else if parent == nil {
					items = append(items, object{props[0]: scope})
				}
				value = scope
				// Attach a nested scope just once so repeated names cannot
				// multiply its entire subtree at every nesting level.
				if len(props) > 1 {
					props = props[:1]
				}
			} else if parent != nil && len(props) > 0 {
				value = microValue(n)
			}
			if parent != nil {
				for _, key := range props {
					if old, ok := parent[key]; ok {
						parent[key] = append(list(old), value)
					} else {
						parent[key] = value
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child, scope)
		}
	}
	visit(root, nil)
	return items
}

func microValue(n *html.Node) string {
	for _, key := range []string{"content", "href", "src", "datetime", "value"} {
		if has(n, key) {
			return attr(n, key)
		}
	}
	var text strings.Builder
	for x := range n.Descendants() {
		if x.Type == html.TextNode {
			text.WriteString(x.Data)
		}
	}
	return strings.TrimSpace(text.String())
}

type productNode struct {
	item    object
	block   int  // Siblings in a ProductGroup share the same block.
	variant bool // Explicit hasVariant, including references defined elsewhere.
}

type productGraph struct {
	refs           map[string][]object
	products       []productNode
	group          bool
	skippedProduct bool
	remaining      int
}

func (g productGraph) found() bool { return g.group || len(g.products) > 0 }

// A link may repeat the type of its target without defining the item.
func schemaRef(o object) bool {
	return str(o["@id"]) != "" && (len(o) == 1 || len(o) == 2 && o["@type"] != nil)
}

// Index actual definitions only once, including variants defined separately
// from their ProductGroup. Never follow an @id out to the network.
func readGraph(values []any) productGraph {
	g := productGraph{refs: make(map[string][]object)}
	excluded := make(map[string]bool)
	// A repeated script can define the same @id again. Prefer its own
	// ProductGroup, but still resolve definitions in a separate script.
	variantRefs := make(map[string]int)
	bareProducts := make(map[string]bool)
	var localGroups map[string]int
	var nextBlock int
	var nodes []productNode
	var visit func(any, bool, int, string)
	visit = func(v any, skip bool, group int, owner string) {
		switch x := v.(type) {
		case []any:
			for _, child := range x {
				visit(child, skip, group, owner)
			}
		case object:
			// Bound expansion of shared offers and specifications by the
			// input size, including duplicate definitions of the same @id.
			g.remaining += 16
			id := str(x["@id"])
			if id != "" {
				if skip {
					if id != owner {
						excluded[id] = true
					}
				} else if !schemaRef(x) {
					g.refs[id] = append(g.refs[id], x)
				} else if group != 0 {
					variantRefs[id] = group
					localGroups[id] = group
				} else if typed(x, "Product") {
					bareProducts[id] = true
				}
			}
			block := group
			if !skip && !schemaRef(x) && (typed(x, "Product") || typed(x, "ProductGroup") || group != 0) {
				if block == 0 {
					nextBlock++
					block = nextBlock
				}
				nodes = append(nodes, productNode{item: x, block: block, variant: group != 0})
				owner = id
			}
			for k, child := range x {
				switch k {
				case "@context":
					continue
				case "isRelatedTo", "isSimilarTo", "isAccessoryOrSparePartFor", "isConsumableFor",
					"itemListElement", "review", "itemReviewed":
					visit(child, true, 0, owner)
				case "hasVariant":
					visit(child, skip, block, owner)
				default:
					visit(child, skip, 0, owner)
				}
			}
		}
	}
	for _, value := range values {
		localGroups = make(map[string]int)
		start := len(nodes)
		visit(value, false, 0, "")
		for j := start; j < len(nodes); j++ {
			node := &nodes[j]
			if block := localGroups[str(node.item["@id"])]; block != 0 && !node.variant {
				node.block, node.variant = block, true
			}
		}
	}
	for id, block := range variantRefs {
		if len(g.refs[id]) == 0 {
			// A dangling variant is still an alternative. Do not select
			// the only resolved product by default.
			nodes = append(nodes, productNode{item: object{"@id": id}, block: block, variant: true})
		}
		for _, n := range g.refs[id] {
			if !typed(n, "Product") {
				nodes = append(nodes, productNode{item: n, block: block, variant: true})
			}
		}
	}
	hasOffers := false
	for _, node := range nodes {
		n := node.item
		id := str(n["@id"])
		if excluded[id] {
			continue
		}
		if typed(n, "ProductGroup") {
			g.group = g.group || n["hasVariant"] != nil
		} else {
			if block := variantRefs[id]; block != 0 && !node.variant {
				node.block, node.variant = block, true
			}
			g.products = append(g.products, node)
			hasOffers = hasOffers || n["offers"] != nil
		}
	}
	if hasOffers {
		before := len(g.products)
		g.products = slices.DeleteFunc(g.products, func(n productNode) bool {
			// A review widget can emit a Product with just a name or rating.
			o := n.item
			return !n.variant && o["offers"] == nil && firstField("sku", o) == "" &&
				o["gtin"] == nil && o["gtin8"] == nil && o["gtin12"] == nil && o["gtin13"] == nil && o["gtin14"] == nil
		})
		g.skippedProduct = len(g.products) < before
		// A bare typed @id without a definition was skipped by schemaRef
		// before the widget filter. It could also be the unpriced main item.
		for id := range bareProducts {
			if len(g.refs[id]) == 0 && !excluded[id] && variantRefs[id] == 0 {
				g.skippedProduct = true
				break
			}
		}
	}
	return g
}

// Preserve all definitions of a reference. Picking the last one would hide
// price disagreements between a theme and a plug-in.
func (g *productGraph) objects(v any) []object {
	var out []object
	for _, raw := range list(v) {
		if g.remaining < 0 {
			return nil
		}
		o, _ := raw.(object)
		if o != nil && !schemaRef(o) {
			g.remaining--
			out = append(out, o)
		} else {
			id := schemaString(raw)
			defs := g.refs[id]
			g.remaining -= max(1, len(defs))
			if g.remaining < 0 {
				return nil
			}
			if id != "" && len(defs) == 0 {
				// Retain the missing alternative so another offer cannot
				// become the sole candidate just because a link was broken.
				out = append(out, nil)
			} else {
				out = append(out, defs...)
			}
		}
	}
	return out
}

func schemaString(v any) string {
	if o, ok := v.(object); ok {
		v = o["@id"]
	}
	return strings.TrimSpace(str(v))
}

func firstField(key string, objects ...object) string {
	for _, o := range objects {
		if s := schemaString(o[key]); s != "" {
			return s
		}
	}
	return ""
}

func (p *Page) collectGTIN(o object) bool {
	for _, key := range []string{"gtin", "gtin13", "gtin14", "gtin12", "gtin8"} {
		for _, raw := range list(o[key]) {
			if s := schemaString(raw); gtinOK(s) {
				if p.GTIN != "" && gtinKey(s) != gtinKey(p.GTIN) {
					return false
				}
				p.GTIN = s
			}
		}
	}
	return true
}

type listing struct {
	product, offer object
	currency       string
	block          int
	variant        bool
	refSlot        int // One Offer reference can have several definitions.
}

func (l listing) alternative() bool {
	return l.variant || l.product == nil || len(list(l.product["offers"])) > 1
}

// A repeated itemprop can carry either a duplicate or conflicting values.
// Only a genuinely absent SKU permits matching by URL.
func (l listing) sku() (string, bool) {
	for _, o := range []object{l.offer, l.product} {
		var sku string
		for _, raw := range list(o["sku"]) {
			s := schemaString(raw)
			if s == "" {
				continue
			}
			if sku != "" && sku != s {
				return "", false
			}
			sku = s
		}
		if sku != "" {
			return sku, true
		}
	}
	return "", true
}

func (p *Page) unknownVariants(count int) {
	p.Unready = true
	p.Note = fmt.Sprintf("Не удалось выбрать один вариант. Вариантов на странице: %d", count)
}

func (g *productGraph) selectVariant(p *Page, forms []string, woo wooBlocks) {
	var listings []listing
	selectedWoo := false
	var aggregateNote string
	for index, node := range g.products {
		product := node.item
		if schemaString(product["inProductGroupWithID"]) != "" {
			selectedWoo = true
		}
		offers := g.objects(product["offers"])
		// Different definitions of a single @id still describe the same offer.
		item := listing{product: product, block: node.block, variant: node.variant}
		if len(offers) > 1 && len(list(product["offers"])) == 1 {
			item.refSlot = index + 1
		}
		if len(offers) == 0 {
			item.currency = firstField("priceCurrency", product)
			listings = append(listings, item)
		}
		for _, offer := range offers {
			if offer == nil && len(offers) > 1 {
				listings = append(listings, listing{})
				continue
			}
			currency := firstField("priceCurrency", offer, product)
			if !typed(offer, "AggregateOffer") {
				item.offer, item.currency = offer, currency
				listings = append(listings, item)
				continue
			}
			// A range belongs to the parent. Its identifiers and prices
			// must never be treated as identifiers and prices of a child.
			before := len(listings)
			for _, o := range g.objects(offer["offers"]) {
				if o == nil {
					listings = append(listings, listing{})
				} else if typed(o, "Offer") || o["@type"] == nil {
					listings = append(listings, listing{offer: o, currency: currency, block: node.block, variant: node.variant})
				}
			}
			if len(listings) == before {
				aggregateNote = "В разметке только общая цена товара"
				low, high := schemaString(offer["lowPrice"]), schemaString(offer["highPrice"])
				if low != "" && high != "" {
					aggregateNote += ": " + strings.TrimSpace(low+"–"+high+" "+currency)
				}
				listings = append(listings, listing{currency: currency})
			}
		}
	}

	if !selectedWoo {
		if len(forms) > 0 && g.found() {
			g.selectWoo(p, forms, listings)
			return
		}
		if woo.forms > 0 {
			woo.selectVariant(p)
			return
		}
	}
	if aggregateNote != "" {
		p.Unready = true
		p.Note = aggregateNote
		return
	}

	variants := groupListings(p.URL, listings)
	if g.skippedProduct && len(variants) == 1 && pointsElsewhere(p, variants[0]) {
		p.Unready = true
		p.Note = "Товар без предложения пропущен, а оставшаяся карточка ведёт на другую страницу"
		return
	}
	var selected []listing
	for _, v := range variants {
		if len(variants) == 1 || slices.ContainsFunc(v, func(l listing) bool {
			return matchesOfferURL(p.URL, firstField("url", l.offer, l.product))
		}) {
			if selected != nil {
				p.unknownVariants(len(variants))
				return
			}
			selected = v
		}
	}
	if selected == nil && !g.skippedProduct && p.Source == "microdata" && firstIsMain(p, listings) {
		selected = variants[0]
	}
	// A dangling link can rule out a default, but cannot identify a product.
	if !slices.ContainsFunc(selected, func(l listing) bool {
		return l.offer != nil || !l.alternative() && !schemaRef(l.product)
	}) {
		p.unknownVariants(len(variants))
		return
	}
	p.configurable = p.configurable && len(variants) == 1
	g.apply(p, selected)
}

// Only an offer URL with a matching variant can confirm a localized redirect.
func matchesOfferURL(final, offer string) bool {
	if final == "" || offer == "" {
		return false
	}
	base, err := url.Parse(final)
	if err != nil {
		return false
	}
	ref, err := url.Parse(offer)
	if err != nil || ref.Path == "" && ref.RawQuery == "" {
		return false
	}
	params := productQuery(ref)
	if params == nil {
		return false
	}
	if ids, ok := params["variant"]; ok {
		actual := productQuery(base)["variant"]
		return len(ids) == 1 && ids[0] != "" && len(actual) == 1 && ids[0] == actual[0]
	}
	return sameDestination(final, base.ResolveReference(ref).String())
}

func sameDestination(a, b string) bool {
	x, e1 := url.Parse(a)
	y, e2 := url.Parse(b)
	if a == "" || b == "" || e1 != nil || e2 != nil || productPath(x) != productPath(y) {
		return false
	}
	q1, q2 := productQuery(x), productQuery(y)
	return q1 != nil && q2 != nil && q1.Encode() == q2.Encode()
}

func productQuery(u *url.URL) url.Values {
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil
	}
	out := make(url.Values)
	for key, values := range q {
		k := strings.ToLower(key)
		if strings.HasPrefix(k, "utm_") || k == "gclid" || k == "fbclid" || k == "srsltid" {
			continue
		}
		if strings.HasPrefix(k, "attribute_") {
			key = decodeAttribute(key)
			for i, value := range values {
				values[i] = decodeAttribute(value)
			}
		}
		out[key] = append(out[key], values...)
	}
	return out
}

func decodeAttribute(s string) string {
	for strings.Contains(s, "%") {
		value, err := url.PathUnescape(s)
		if err != nil || s == value {
			break
		}
		s = value
	}
	return s
}

func matchesAttributes(q url.Values, attrs object) bool {
	if len(attrs) == 0 || len(q) != len(attrs) {
		return false
	}
	for key, raw := range attrs {
		values := q[decodeAttribute(key)]
		value, ok := raw.(string)
		if !ok {
			return false
		}
		want := decodeAttribute(value)
		if len(values) != 1 || values[0] == "" || want != "" && want != values[0] {
			return false
		}
	}
	return true
}

func (g *productGraph) selectWoo(p *Page, forms []string, parents []listing) {
	var rows []any
	for _, form := range forms {
		if strings.TrimSpace(form) == "false" {
			p.Unready = true
			p.Note = "Магазин загружает варианты скриптом, в HTML их нет"
			return
		}
		v, ok := decodeBlock(form)
		items, array := v.([]any)
		if !ok || !array || len(items) == 0 {
			p.unknownVariants(0)
			return
		}
		rows = append(rows, items...)
	}
	u, err := url.Parse(p.URL)
	if err != nil {
		p.unknownVariants(len(rows))
		return
	}
	q := productQuery(u)
	if q == nil {
		p.unknownVariants(len(rows))
		return
	}
	for key := range q {
		if !strings.HasPrefix(key, "attribute_") {
			q.Del(key)
		}
	}
	// A lone variation is a default only if the URL has no explicit choice.
	requireMatch := len(rows) > 1 || len(q) > 0
	var selected object
	for _, raw := range rows {
		row, _ := raw.(object)
		attrs, _ := row["attributes"].(object)
		if row == nil || requireMatch && !matchesAttributes(q, attrs) {
			continue
		}
		if selected != nil {
			p.unknownVariants(len(rows))
			return
		}
		selected = row
	}
	if selected == nil {
		p.unknownVariants(len(rows))
		return
	}
	p.variantNamed = len(q) > 0
	var currency string
	for _, parent := range parents {
		code := parent.currency
		if code == "" {
			for _, spec := range g.objects(parent.offer["priceSpecification"]) {
				if code = firstField("priceCurrency", spec); code != "" {
					break
				}
			}
		}
		if code != "" {
			if currency != "" && !strings.EqualFold(currency, code) {
				p.PriceNote = "Несколько валют в JSON-LD"
				break
			}
			currency = code
		}
	}
	child := object{"sku": selected["sku"], "price": selected["display_price"]}
	if v, ok := selected["is_in_stock"]; ok {
		child["availability"] = fmt.Sprint(v)
	}
	g.apply(p, []listing{{offer: child, currency: currency}})
}

func (g *productGraph) apply(p *Page, items []listing) {
	var sku string
	for _, l := range items {
		value, ok := l.sku()
		if !ok || value != "" && sku != "" && value != sku {
			p.Unready = true
			p.Note = "У варианта несколько разных SKU"
			return
		}
		if value != "" {
			sku = value
		}
		raw := schemaString(l.offer["url"])
		if raw == "" && l.variant && l.offer != nil {
			raw = schemaString(l.product["url"])
		}
		p.confirmOffer(raw)
		if !p.collectGTIN(l.offer) || !p.collectGTIN(l.product) {
			p.GTIN = ""
			p.Unready = true
			p.Note = "У варианта несколько разных GTIN"
			return
		}
	}
	p.SKU = sku
	prices := markupPrices{values: make(map[int64]bool), perBlock: make(map[int]int)}
	for _, l := range items {
		if _, seen := prices.perBlock[l.block]; !seen {
			prices.perBlock[l.block] = 0
		}
		for _, raw := range list(l.offer["availability"]) {
			if state := stock(schemaString(raw)); state != "" {
				if p.Stock != "" && p.Stock != state {
					p.StockNote = "Разные статусы наличия у одного варианта"
				}
				p.Stock = state
			}
		}
		if l.offer["price"] != nil {
			prices.add(p, l.block, l.offer, l.currency)
			continue
		}
		for _, spec := range g.objects(l.offer["priceSpecification"]) {
			if spec == nil {
				p.PriceNote = "Не удалось найти цену по ссылке priceSpecification"
				continue
			}
			if _, unit := spec["referenceQuantity"]; unit {
				continue
			}
			if kind := schemaString(spec["priceType"]); spec["priceType"] != nil && kind != "SalePrice" && !strings.HasSuffix(kind, "/SalePrice") {
				continue
			}
			prices.add(p, l.block, spec, l.currency)
		}
	}
	if p.StockNote != "" {
		p.Stock = ""
	}
	if p.PriceNote == "" && len(prices.values) > 1 {
		var values []string
		for price := range prices.values {
			values = append(values, money(price, p.Currency))
		}
		slices.Sort(values)
		amounts := strings.Join(values, " и ")
		p.PriceNote = "Разные действующие цены: " + amounts
		if prices.independent() {
			p.priceConflict = amounts
		}
	}
	if p.PriceNote != "" {
		p.Price = nil
	}
}

// Some exporters pad prices with four or more decimal places. Exactly
// three digits may be a thousands group, so never shorten that form.
func markupPrice(s string) (*int64, string, error) {
	if i := strings.IndexAny(s, ".,"); i >= 0 {
		end := i + 1
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		if end-i-1 >= 4 && strings.Trim(s[i+3:end], "0") == "" {
			s = s[:i+3] + s[end:]
		}
	}
	return priceText(s)
}

// A tiered price within one block is inconclusive, not evidence that
// independent descriptions of the chosen variant disagree.
type markupPrices struct {
	values          map[int64]bool
	perBlock        map[int]int
	missingCurrency bool
}

func (prices markupPrices) independent() bool {
	if prices.missingCurrency || len(prices.perBlock) < 2 {
		return false
	}
	for _, count := range prices.perBlock {
		if count != 1 {
			return false
		}
	}
	return true
}

func (prices *markupPrices) add(p *Page, block int, o object, currency string) {
	for _, raw := range list(o["price"]) {
		if raw == nil {
			continue
		}
		value, code, err := markupPrice(schemaString(raw))
		if err != nil {
			p.PriceNote = "Не удалось разобрать цену в разметке"
			continue
		}
		hasCurrency := false
		for _, cur := range []string{currency, schemaString(o["priceCurrency"]), code} {
			if cur == "" {
				continue
			}
			if p.Currency != "" && !strings.EqualFold(p.Currency, cur) {
				p.PriceNote = "Разные валюты у одного варианта"
			}
			p.Currency = strings.ToUpper(cur)
			hasCurrency = true
		}
		if !hasCurrency || !currencyRx.MatchString(p.Currency) {
			prices.missingCurrency = true
		}
		prices.perBlock[block]++
		prices.values[*value] = true
		p.Price = value
	}
}
