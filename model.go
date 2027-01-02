package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const version = "1.8.0"
const maxFile = 32 << 20
const maxRows = 100000

type Config struct {
	Source    string            `json:"source"`
	Market    string            `json:"market"`
	Locale    string            `json:"locale"`
	Currency  string            `json:"currency"`
	Channel   string            `json:"channel"`
	Kind      string            `json:"kind"`
	Mode      string            `json:"mode"`
	Format    string            `json:"format"`
	Encoding  string            `json:"encoding"`
	Decimal   string            `json:"decimal"`
	Delimiter string            `json:"delimiter"`
	Fields    map[string]string `json:"fields,omitempty"`
	Hosts     []string          `json:"hosts,omitempty"`
	Limit     int               `json:"limit"`
	Images    bool              `json:"images"`
	At        string            `json:"at,omitempty"`
	IDasSKU   bool              `json:"id_as_sku"`
}

func defaults() Config {
	return Config{Source: "Магазин", Market: "UA", Locale: "uk-UA", Currency: "UAH", Channel: "Google", Kind: "full", Mode: "file", Format: "auto", Encoding: "auto", Decimal: ".", Limit: 50}
}
func (c Config) scope() string {
	b, _ := json.Marshal([]any{c.Source, c.Market, c.Locale, c.Currency, c.Channel, c.Mode, c.IDasSKU, c.Fields, c.Format, c.Decimal})
	return string(b)
}

var marketRx = regexp.MustCompile("^[A-Z]{2}$")
var localeRx = regexp.MustCompile("^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8})*$")
var currencyRx = regexp.MustCompile("^[A-Z]{3}$")

func (c Config) validate() error {
	if c.Encoding != "" && c.Encoding != "auto" && c.Encoding != "utf-8" && c.Encoding != "windows-1251" {
		return fmt.Errorf("выберите кодировку UTF-8 или Windows-1251")
	}
	if len(strings.TrimSpace(c.Source)) == 0 || len(c.Source) > 200 || !marketRx.MatchString(c.Market) || !localeRx.MatchString(c.Locale) || !currencyRx.MatchString(c.Currency) || c.Channel == "" {
		return fmt.Errorf("проверьте название, рынок, язык и валюту")
	}
	if c.Kind != "full" && c.Kind != "delta" || c.Mode != "file" && c.Mode != "pages" && c.Mode != "web" || c.Decimal != "." && c.Decimal != "," {
		return fmt.Errorf("неверный режим импорта")
	}
	if c.Mode == "web" && (len(c.Hosts) == 0 || c.Limit < 1 || c.Limit > 5000) {
		return fmt.Errorf("для обхода задайте разрешённые домены и лимит от 1 до 5000")
	}
	if c.At != "" {
		if _, e := timestamp(c.At); e != nil {
			return fmt.Errorf("укажите время с часовым поясом в формате RFC3339")
		}
	}
	return nil
}

type Offer struct {
	Row      int               `json:"row"`
	ID       string            `json:"id"`
	SKU      string            `json:"sku"`
	Title    string            `json:"title"`
	Group    string            `json:"group,omitempty"`
	Category string            `json:"category,omitempty"`
	Link     string            `json:"link"`
	Image    string            `json:"image"`
	GTIN     string            `json:"gtin"`
	Brand    string            `json:"brand"`
	MPN      string            `json:"mpn"`
	Base     *int64            `json:"price_minor"`
	Sale     *int64            `json:"sale_minor,omitempty"`
	Promo    bool              `json:"promo,omitempty"` // The sale is for a marketplace campaign, the shop may keep the base price.
	Interval string            `json:"sale_interval,omitempty"`
	Currency string            `json:"currency"`
	Stock    string            `json:"availability"`
	Raw      map[string]string `json:"raw"`
	Invalid  []string          `json:"invalid,omitempty"`
}
type Page struct {
	Status         int      `json:"status"`
	Source         string   `json:"source,omitempty"`
	urlMatched     bool     // Computed before URL redaction, never accepted from a snapshot.
	offerVariant   string   // Shopify variant confirmed by the selected markup and final URL.
	variantNamed   bool     // Explicit variant parameters or matched WooCommerce attributes.
	configurable   bool     // A configurable Magento product with only one listing.
	sharedOffers   int      // Feed rows with differing terms on the same product page.
	priceConflict  string   // Amounts from independent markup blocks, never supplied by a snapshot.
	Chain          []string `json:"chain,omitempty"`
	URL            string   `json:"url,omitempty"`
	Observed       string   `json:"observed_at,omitempty"`
	Market         string   `json:"market,omitempty"`
	Locale         string   `json:"locale,omitempty"`
	SKU            string   `json:"sku,omitempty"`
	GTIN           string   `json:"gtin,omitempty"`
	Candidates     []string `json:"candidates,omitempty"`
	Price          *int64   `json:"price_minor,omitempty"`
	Currency       string   `json:"currency,omitempty"`
	Stock          string   `json:"availability,omitempty"`
	Brand          string   `json:"brand,omitempty"`
	SchemaPrice    *int64   `json:"schema_price_minor,omitempty"`
	SchemaCurrency string   `json:"schema_currency,omitempty"`
	SchemaStock    string   `json:"schema_availability,omitempty"`
	SchemaPath     string   `json:"schema_path,omitempty"`
	Canonical      string   `json:"canonical,omitempty"`
	NoIndex        bool     `json:"noindex,omitempty"`
	NoIndexKnown   bool     `json:"noindex_observed,omitempty"`
	PriceNote      string   `json:"price_note,omitempty"`
	StockNote      string   `json:"stock_note,omitempty"`
	ImageStatus    int      `json:"image_status,omitempty"`
	ImageInfo      string   `json:"image_info,omitempty"`
	Note           string   `json:"note,omitempty"`
	ImageNote      string   `json:"image_note,omitempty"`
	RegionRequired bool     `json:"region_required,omitempty"`
	Unready        bool     `json:"unready,omitempty"`
	MinQty         int      `json:"min_qty,omitempty"`
	SchemaNote     string   `json:"schema_note,omitempty"`
}
type Snapshot struct {
	ID      string          `json:"id"`
	Created string          `json:"created"`
	Config  Config          `json:"config"`
	Size    int             `json:"size"`
	Headers []string        `json:"headers"`
	Offers  []Offer         `json:"offers"`
	Pages   map[string]Page `json:"pages,omitempty"`
	Demo    bool            `json:"demo,omitempty"`
}
type Finding struct {
	Rule     string `json:"rule"`
	Outcome  string `json:"outcome"`
	Priority string `json:"priority"`
	Title    string `json:"title"`
	Owner    string `json:"owner"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Action   string `json:"action"`
	Change   string `json:"change,omitempty"`
}
type Result struct {
	ComparisonAt string            `json:"comparison_at"`
	Offer        Offer             `json:"offer"`
	Page         *Page             `json:"page,omitempty"`
	Variant      string            `json:"variant"`
	Price        *int64            `json:"effective_minor"`
	PriceState   string            `json:"price_state"`
	StockState   string            `json:"stock_state"`
	Checks       map[string]string `json:"checks"`
	Findings     []Finding         `json:"findings"`
}
type Summary struct {
	Total     int `json:"total"`
	Clean     int `json:"clean"`
	Failed    int `json:"failed"`
	FailedIDs int `json:"failed_ids"`
	Review    int `json:"review"`
	Unknown   int `json:"unknown"`
	Issues    int `json:"issues"`
	Notes     int `json:"notes"` // Advice about the catalogue, which does not change the status of an offer.
	Compared  int `json:"compared"`
	Stock     int `json:"stock"`
	Pages     int `json:"pages"`
	Matched   int `json:"matched"`
	PriceDiff int `json:"price_diff"`
	StockDiff int `json:"stock_diff"`
	Gone      int `json:"gone"`
}
type Event struct {
	ID     string `json:"id"`
	Rule   string `json:"rule"`
	Change string `json:"change"`
}
type Head struct {
	ID             string  `json:"run_id"`
	Snapshot       string  `json:"snapshot_id"`
	Created        string  `json:"created"`
	Started        string  `json:"started"`
	Version        string  `json:"version"`
	Config         Config  `json:"config"`
	Status         string  `json:"status"`
	Summary        Summary `json:"summary"`
	Demo           bool    `json:"demo"`
	Done           int     `json:"done"`
	Reason         string  `json:"reason,omitempty"`
	Baseline       string  `json:"baseline,omitempty"`
	HistoryWarning string  `json:"history_warning,omitempty"`
}
type Report struct {
	Head
	Language string   `json:"-"` // of an HTML copy or a client report, chosen by its author
	Store    string   `json:"-"` // these three stand in a client report only
	Author   string   `json:"-"`
	Contact  string   `json:"-"`
	Results  []Result `json:"results"`
	Events   []Event  `json:"events"`
	Open     []Event  `json:"open,omitempty"`
	Closed   []Event  `json:"closed,omitempty"`
}

func uid() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// time.Parse accepts single-digit hours and normalizes out-of-range UTC offsets.
var timestampRx = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

func timestamp(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if !timestampRx.MatchString(v) {
		return time.Time{}, fmt.Errorf("некорректная дата RFC3339")
	}
	return time.Parse(time.RFC3339, v)
}
func money(n int64, cur string) string { return fmt.Sprintf("%d,%02d %s", n/100, n%100, cur) }
func amount(s, decimal string) (*int64, string, error) {
	f := strings.Fields(s)
	if len(f) < 1 || len(f) > 2 {
		return nil, "", fmt.Errorf("неверная сумма")
	}
	cur := ""
	if len(f) == 2 {
		cur = strings.ToUpper(f[1])
		if !currencyRx.MatchString(cur) {
			return nil, "", fmt.Errorf("валюта")
		}
	}
	t := strings.Split(f[0], decimal)
	if len(t) > 2 || len(t[0]) > 13 || len(t[0]) == 0 || len(t) == 2 && (len(t[1]) == 0 || len(t[1]) > 2) {
		return nil, "", fmt.Errorf("формат цены")
	}
	cents := "00"
	if len(t) == 2 {
		cents = (t[1] + "00")[:2]
	}
	digits := t[0] + cents
	for _, r := range digits {
		if r < '0' || r > '9' {
			return nil, "", fmt.Errorf("цифры")
		}
	}
	n, e := strconv.ParseInt(digits, 10, 64)
	return &n, cur, e
}
func stock(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	// Only strip a known vocabulary prefix, never part of a mixed status.
	for _, prefix := range []string{"https://schema.org/", "http://schema.org/", "schema.org/"} {
		if strings.HasPrefix(v, prefix) {
			v = strings.TrimPrefix(v, prefix)
			break
		}
	}
	switch strings.NewReplacer("_", "", " ", "", "-", "").Replace(v) {
	case "true", "instock", "limitedavailability", "onlineonly", "вналичии", "внаявності", "1":
		return "in_stock"
	case "false", "outofstock", "soldout", "discontinued", "instoreonly", "нетвналичии", "немаєвнаявності", "нет", "немає", "0":
		return "out_of_stock"
	case "presale", "preorder", "предзаказ":
		return "preorder"
	case "backorder", "подзаказ", "підзамовлення":
		return "backorder"
	}
	return ""
}
func gtinOK(v string) bool {
	if len(v) != 8 && len(v) != 12 && len(v) != 13 && len(v) != 14 {
		return false
	}
	sum := 0
	weight := 1
	for i := len(v) - 1; i >= 0; i-- {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
		sum += int(v[i]-'0') * weight
		weight = 4 - weight
	}
	return sum > 0 && sum%10 == 0
}
func gtinKey(v string) string {
	if !gtinOK(v) {
		return ""
	}
	return strings.Repeat("0", 14-len(v)) + v
}

func jsonBytes(b []byte) ([]byte, error) {
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("ожидается JSON в кодировке UTF-8")
	}
	return b, nil
}
func decodeProfile(b []byte, c *Config) error {
	data, err := jsonBytes(b)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, c)
}

// Read keys in source order. A map decoder alone silently keeps the last duplicate.
func parsePages(b []byte) (map[string]Page, error) {
	b, err := jsonBytes(b)
	if err != nil {
		return nil, err
	}
	m := make(map[string]Page)
	d := json.NewDecoder(bytes.NewReader(b))
	if tok, e := d.Token(); e != nil || tok != json.Delim('{') || !json.Valid(b) {
		return nil, fmt.Errorf("ожидается JSON-объект со снимками по ID, см. пример pages.json")
	}
	for d.More() {
		tok, e := d.Token()
		k, ok := tok.(string)
		if e != nil || !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("некорректный ID снимка")
		}
		if _, dup := m[k]; dup {
			return nil, fmt.Errorf("в файле снимков повторяется ID %q", k)
		}
		var raw json.RawMessage
		if e = d.Decode(&raw); e != nil || len(raw) == 0 || raw[0] != '{' {
			return nil, fmt.Errorf("ожидается объект для %s", k)
		}
		scan := json.NewDecoder(bytes.NewReader(raw))
		scan.Token()
		keys := map[string]bool{}
		for scan.More() {
			t, _ := scan.Token()
			key := strings.ToLower(t.(string))
			if _, found := keys[key]; found {
				return nil, fmt.Errorf("снимок %s: повторяется поле %s", k, key)
			}
			var value json.RawMessage
			if e = scan.Decode(&value); e != nil {
				return nil, e
			}
			keys[key] = string(value) != "null"
		}
		var p Page
		if _, found := keys["source"]; found {
			return nil, fmt.Errorf("снимок %s: поле source определяет только проверка сайта", k)
		}
		item := json.NewDecoder(bytes.NewReader(raw))
		item.DisallowUnknownFields()
		if e = item.Decode(&p); e != nil {
			return nil, fmt.Errorf("снимок %s: %w", k, e)
		}
		p.NoIndexKnown = keys["noindex"]
		p.Observed = strings.TrimSpace(p.Observed)
		p.Currency = strings.ToUpper(strings.TrimSpace(p.Currency))
		p.SchemaCurrency = strings.ToUpper(strings.TrimSpace(p.SchemaCurrency))
		statusOK := func(n int) bool { return n == 0 || n >= 100 && n <= 599 }
		moneyOK := func(n *int64) bool { return n == nil || *n >= 0 && *n <= 999999999999999 }
		if !statusOK(p.Status) || !statusOK(p.ImageStatus) || p.MinQty < 0 || !moneyOK(p.Price) || !moneyOK(p.SchemaPrice) {
			return nil, fmt.Errorf("снимок %s: проверьте HTTP-статус, минимальное количество и сумму в сотых долях", k)
		}
		m[k] = p
		if p.Observed != "" {
			if _, err := timestamp(p.Observed); err != nil {
				return nil, fmt.Errorf("ошибка observed_at для %s", k)
			}
		}
	}
	return m, nil
}
func safeURL(s string) string {
	if s == "" {
		return ""
	}
	u, e := url.Parse(s)
	if e != nil {
		return "[некорректный URL]"
	}
	u.User = nil
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		switch strings.ToLower(k) {
		case "sku", "id", "variant", "size", "color", "material", "binding mount", "product_id", "lang", "currency":
		default:
			if !strings.HasPrefix(strings.ToLower(k), "attribute_") {
				q.Del(k)
			}
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}
func cleanPage(p Page) Page {
	p.Chain = append([]string(nil), p.Chain...)
	for i, v := range p.Chain {
		p.Chain[i] = safeURL(v)
	}
	p.URL = safeURL(p.URL)
	p.Canonical = safeURL(p.Canonical)
	return p
}
func cleanOffer(o Offer) Offer {
	o.Image = safeURL(o.Image)
	o.Link = safeURL(o.Link)
	raw := map[string]string{}
	for k, v := range o.Raw {
		if strings.Contains(v, "://") {
			v = safeURL(v)
		} else if strings.Contains(v, "?") && strings.Contains(v, "=") {
			v = "[скрыто]"
		}
		l := strings.ToLower(k)
		for _, part := range []string{"secret", "token", "password", "api_key", "authorization", "cookie"} {
			if strings.Contains(l, part) {
				v = "[скрыто]"
			}
		}
		raw[k] = v
	}
	o.Raw = raw
	return o
}
