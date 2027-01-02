package main

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

var commaRx = regexp.MustCompile(`^(\d+),(\d{1,2})$`)

func readFeed(b []byte, c Config) (*Snapshot, error) {
	c.Encoding = strings.ToLower(strings.TrimSpace(c.Encoding))
	c.At = strings.TrimSpace(c.At)
	if err := c.validate(); err != nil {
		return nil, err
	}
	if len(b) > maxFile {
		return nil, fmt.Errorf("размер файла превышает 32 МиБ")
	}
	if c.Encoding == "" || c.Encoding == "auto" {
		c.Encoding = detectEncoding(b)
	}
	s := &Snapshot{ID: uid(), Created: now(), Size: len(b)}
	if c.Encoding == "windows-1251" {
		b, _ = charmap.Windows1251.NewDecoder().Bytes(b)
	}
	b = bytes.TrimPrefix(b, utf8BOM)
	if !utf8.Valid(b) || bytes.ContainsRune(b, 0) {
		return nil, fmt.Errorf("проверьте кодировку (UTF-8 или Windows-1251)")
	}
	first := bytes.TrimSpace(b)
	if len(first) == 0 {
		return nil, fmt.Errorf("пустой файл")
	}
	autoFormat := c.Format == "auto"
	if autoFormat {
		if first[0] == '<' {
			c.Format = "xml"
		} else {
			c.Format = "csv"
		}
	}
	if c.Format == "csv" && c.Delimiter == "" {
		best := 0
		for _, sep := range []rune{',', ';', '\t', '|'} {
			reader := csv.NewReader(bytes.NewReader(b))
			reader.Comma = sep
			if h, e := reader.Read(); e == nil && len(h) > best {
				best = len(h)
				c.Delimiter = string(sep)
			}
		}
		if c.Delimiter == "\t" {
			c.Delimiter = "tab"
			if autoFormat {
				c.Format = "tsv"
			}
		}
	}
	s.Config = c
	var err error
	switch c.Format {
	case "csv", "tsv":
		err = s.table(b)
	case "xml", "rss", "yml", "hotline":
		err = s.xmlFeed(b)
	default:
		err = fmt.Errorf("формат не поддерживается")
	}
	if err != nil {
		return nil, err
	}
	if len(s.Offers) == 0 {
		return nil, fmt.Errorf("файл не содержит предложений")
	}
	hasID := false
	for _, o := range s.Offers {
		if o.ID != "" {
			hasID = true
			break
		}
	}
	if !hasID {
		return s, fmt.Errorf("не найдены ID предложений. Укажите колонку id")
	}
	return s, nil
}
func (s *Snapshot) table(b []byte) error {
	r := csv.NewReader(bytes.NewReader(b))
	switch s.Config.Delimiter {
	case "tab":
		r.Comma = '\t'
	case ";":
		r.Comma = ';'
	case "|":
		r.Comma = '|'
	case ",", "":
	default:
		return fmt.Errorf("неподдерживаемый разделитель")
	}
	if s.Config.Format == "tsv" {
		r.Comma = '\t'
	}
	h, e := r.Read()
	if e != nil || len(h) > 128 {
		return fmt.Errorf("ошибка заголовка или больше 128 колонок")
	}
	seen := map[string]bool{}
	for i, v := range h {
		k := attributeName(v)
		if seen[k] || k == "" || len(k) > 256 {
			return fmt.Errorf("пустое, длинное или повторное имя колонки %d", i+1)
		}
		seen[k] = true
		h[i] = strings.TrimSpace(v)
	}
	s.Headers = h
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("CSV, запись %d: %w", len(s.Offers)+1, err)
		}
		m := map[string]string{}
		for i, v := range row {
			m[h[i]] = v
		}
		if err = s.add(m); err != nil {
			return err
		}
	}
	return nil
}

// Google's tab-delimited feeds spell attributes with spaces: "sale price".
// Columns that the auditor does not read keep their own names.
func attributeName(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	switch name := strings.Join(strings.Fields(v), "_"); name {
	case "image_link", "item_group_id", "sale_price", "sale_price_effective_date", "product_type",
		"offer_id", "group_id", "price_minor", "sale_minor", "sale_interval":
		return name
	}
	return v
}

func (s *Snapshot) xmlFeed(b []byte) error {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.CharsetReader = func(charset string, r io.Reader) (io.Reader, error) {
		if strings.EqualFold(charset, s.Config.Encoding) || isWindows1251(charset) && s.Config.Encoding == "windows-1251" {
			return r, nil
		}
		return nil, fmt.Errorf("в заголовке XML указана кодировка %s, а файл прочитан как %s", charset, s.Config.Encoding)
	}
	var path []string
	var fields map[string]string
	var val strings.Builder
	var key string
	roots, recordDepth := 0, 0
	var doctype string
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return fmt.Errorf("разбор XML: %w", e)
		}
		switch x := tok.(type) {
		case xml.Directive:
			// xml.Decoder never fetches the external DTD. Accept a single
			// prolog declaration, never an internal subset or nested directive.
			parts := strings.Fields(string(x))
			if roots != 0 || doctype != "" || len(parts) < 2 || parts[0] != "DOCTYPE" || bytes.ContainsAny(x, "[<") {
				return fmt.Errorf("недопустимая директива XML")
			}
			doctype = parts[1]
		case xml.StartElement:
			path = append(path, x.Name.Local)
			if len(path) > 40 || len(x.Attr) > 128 {
				return fmt.Errorf("превышено ограничение глубины или атрибутов XML")
			}
			if len(path) == 1 {
				roots++
				if doctype != "" && doctype != x.Name.Local {
					return fmt.Errorf("DOCTYPE не совпадает с корневым элементом XML")
				}
				format := map[string]string{"rss": "rss", "yml_catalog": "yml", "price": "hotline"}[x.Name.Local]
				if roots != 1 || format == "" || s.Config.Format != "xml" && format != s.Config.Format {
					return fmt.Errorf("ожидается RSS, yml_catalog или XML для Hotline")
				}
				s.Config.Format = format
			}
			p := strings.Join(path, "/")
			if p == "rss/channel/item" || p == "yml_catalog/shop/offers/offer" || p == "price/items/item" {
				recordDepth = len(path)
				fields = map[string]string{}
				for _, a := range x.Attr {
					key := "@" + a.Name.Local
					if _, exists := fields[key]; exists {
						return fmt.Errorf("запись %d: повторяется атрибут XML %s", len(s.Offers)+1, key)
					}
					fields[key] = a.Value
				}
			} else if fields != nil && len(path) == recordDepth+1 {
				key = x.Name.Local
				val.Reset()
				if s.Config.Format == "rss" && x.Name.Space != "" && strings.TrimRight(x.Name.Space, "/") != "http://base.google.com/ns/1.0" {
					key = "other:" + key
				}
				if (s.Config.Format == "yml" || s.Config.Format == "hotline") && key == "param" {
					for _, a := range x.Attr {
						if a.Name.Local == "name" {
							key = "param:" + a.Value
						}
					}
				}
			}
		case xml.CharData:
			if len(path) == 0 && len(bytes.TrimSpace(x)) > 0 {
				return fmt.Errorf("посторонний текст вне корня XML")
			}
			if fields != nil && len(path) == recordDepth+1 {
				val.Write(x)
			}
		case xml.EndElement:
			if fields != nil {
				if len(path) == recordDepth+1 {
					k := key
					for i := 2; ; i++ {
						if _, ok := fields[k]; !ok {
							break
						}
						k = key + "#" + strconv.Itoa(i)
					}
					fields[k] = val.String()
					if len(fields) > 128 {
						return fmt.Errorf("слишком много полей XML")
					}
				} else if len(path) == recordDepth {
					if e := s.add(fields); e != nil {
						return e
					}
					fields = nil
				}
			}
			path = path[:len(path)-1]
		}
	}
	return nil
}
func (s *Snapshot) add(raw map[string]string) error {
	if len(s.Offers) >= maxRows {
		return fmt.Errorf("лимит %d записей", maxRows)
	}
	m := map[string]string{}
	for k, v := range raw {
		if len(v) > 256<<10 {
			return fmt.Errorf("слишком длинное поле в записи %d", len(s.Offers)+1)
		}
		key := strings.ToLower(k)
		if _, exists := m[key]; exists {
			return fmt.Errorf("запись %d: поля совпадают без учёта регистра (%s)", len(s.Offers)+1, key)
		}
		m[key] = strings.TrimSpace(v)
	}
	if s.Config.Format == "csv" || s.Config.Format == "tsv" {
		for k, v := range m {
			m[attributeName(k)] = v
		}
	}
	hotline, yml := s.Config.Format == "hotline", s.Config.Format == "yml"
	get := func(k string, alt ...string) string {
		if name := s.Config.Fields[k]; name != "" {
			if name == "-" {
				return ""
			}
			return m[strings.ToLower(name)]
		}
		for _, name := range append([]string{k, "g:" + k}, alt...) {
			if v := m[name]; v != "" {
				return v
			}
		}
		return ""
	}
	o := Offer{Row: len(s.Offers) + 1, ID: get("id", "offer_id", "@id"), SKU: get("sku"), Title: get("title", "name", "название"), Group: get("item_group_id", "group_id", "@group_id"), Image: get("image_link", "picture", "image"), Link: get("link", "url"), Brand: get("brand", "vendor"), GTIN: get("gtin", "barcode"), MPN: get("mpn", "vendorcode"), Category: get("product_type", "category", "categoryid"), Raw: raw}
	if yml && s.Config.Fields["id"] == "" {
		if id, ok := m["@id"]; ok {
			o.ID = id
		}
	}
	if s.Config.IDasSKU && o.SKU == "" {
		o.SKU = o.ID
	}
	availability := get("availability", "@available", "stock")
	if yml && availability == "" && s.Config.Fields["availability"] == "" {
		// Rozetka requires a quantity, the available attribute is optional there.
		if n, err := strconv.Atoi(get("stock_quantity", "quantity_in_stock")); err == nil {
			availability = strconv.FormatBool(n > 0)
		}
	}
	o.Stock = stock(availability)
	o.Currency = strings.ToUpper(get("currency", "currencyid"))
	if o.Currency == "RUR" && yml {
		o.Currency = "RUB"
	}
	price, sale := get("price"), get("sale_price")
	if hotline {
		if o.MPN == "" && s.Config.Fields["mpn"] == "" {
			o.MPN = m["code"]
		}
		// The dollar price is optional and never replaces the one in hryvnias.
		for _, name := range []string{"priceruah", "pricerusd"} {
			if price == "" && s.Config.Fields["price"] == "" && m[name] != "" {
				price = m[name]
				o.Currency = map[string]string{"priceruah": "UAH", "pricerusd": "USD"}[name]
			}
		}
	}
	if yml && sale == "" && s.Config.Fields["sale_price"] == "" {
		// Rozetka: the price during a promotion of the marketplace.
		sale = get("price_promo", "promo_price")
		o.Promo = sale != ""
	}
	if yml && s.Config.Decimal == "." {
		// Rozetka accepts both separators. Three digits may be a thousands group and stay an error.
		price, sale = commaRx.ReplaceAllString(price, "$1.$2"), commaRx.ReplaceAllString(sale, "$1.$2")
	}
	parse := func(value, minor string) (*int64, bool) {
		if minor != "" {
			if value != "" {
				return nil, false
			}
			n, e := strconv.ParseInt(minor, 10, 64)
			if e != nil || n < 0 || n > 999999999999999 {
				return nil, false
			}
			return &n, true
		}
		p, cur, e := amount(value, s.Config.Decimal)
		if cur != "" && o.Currency != "" && cur != o.Currency {
			return nil, false
		}
		if cur != "" {
			o.Currency = cur
		}
		return p, e == nil
	}
	var ok bool
	o.Base, ok = parse(price, get("price_minor"))
	if !ok || o.Base == nil || *o.Base <= 0 {
		o.Invalid = append(o.Invalid, "price")
	}
	if o.Currency == "" && (s.Config.Format == "csv" || s.Config.Format == "tsv" || hotline) {
		o.Currency = s.Config.Currency
	}
	if !currencyRx.MatchString(o.Currency) {
		o.Invalid = append(o.Invalid, "currency")
	}
	if sale != "" || get("sale_minor") != "" {
		o.Sale, ok = parse(sale, get("sale_minor"))
		if !ok || o.Sale == nil || *o.Sale <= 0 || o.Base == nil || *o.Sale >= *o.Base {
			o.Invalid = append(o.Invalid, "sale_price")
		}
	}
	o.Interval = get("sale_price_effective_date", "sale_interval")
	if o.Interval != "" {
		_, _, ok := interval(o.Interval)
		if !ok || o.Sale == nil {
			o.Invalid = append(o.Invalid, "sale_interval")
		}
	}
	// Hotline does not require the stock element.
	if o.Stock == "" && (!hotline || availability != "") {
		o.Invalid = append(o.Invalid, "availability")
	}
	if o.ID == "" {
		o.Invalid = append(o.Invalid, "id")
	}
	if !validLink(o.Link) {
		o.Invalid = append(o.Invalid, "link")
	}
	if o.Image != "" && !validLink(o.Image) {
		o.Invalid = append(o.Invalid, "image_link")
	}
	if o.Image == "" && s.Config.Channel == "Google" && !hotline {
		o.Invalid = append(o.Invalid, "image_link")
	}
	if o.Title == "" && (s.Config.Channel == "Google" || hotline) {
		o.Invalid = append(o.Invalid, "title")
	}
	if s.Config.Format == "rss" || yml || hotline {
		for k := range m {
			switch k {
			case "id#2", "offer_id#2", "price#2", "price_minor#2", "priceruah#2", "price_promo#2", "promo_price#2", "sale_price#2", "sale_minor#2", "link#2", "url#2", "availability#2", "stock#2", "sku#2", "gtin#2", "barcode#2", "currencyid#2", "currency#2", "sale_price_effective_date#2", "sale_interval#2":
				o.Invalid = append(o.Invalid, k)
			}
		}
		sort.Strings(o.Invalid)
	}
	s.Offers = append(s.Offers, o)
	return nil
}
func validLink(v string) bool {
	u, e := url.Parse(v)
	return e == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http")
}
