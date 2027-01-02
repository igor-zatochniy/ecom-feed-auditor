package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
)

func runDemo(s *Snapshot, b *Report) *Report { return audit(context.Background(), begin(s), s, b, nil) }
func TestAcceptance(t *testing.T) {
	s := demo()
	r := runDemo(s, nil)
	want := []string{"VARIANT_WRONG", "PRICE_DIFF", "", "", "STOCK_DIFF", "CURRENCY_DIFF", "PAGE_GONE", "PAGE_UNKNOWN", "PAGE_UNKNOWN", "GTIN_INVALID", "GTIN_REVIEW", "IMAGE_GONE", "SCHEMA_PRICE_DIFF", "VARIANT_UNKNOWN", "ID_DUP", "ID_DUP", "SKU_REVIEW", "SKU_REVIEW"}
	if r.Summary.Total != 18 || r.Summary.Issues != 15 || r.Summary.Notes != 1 || r.Summary.Clean != 3 || r.Summary.FailedIDs != 9 || r.Summary.Compared != 10 || r.Summary.Stock != 11 {
		t.Fatal(r.Summary)
	}
	for i, x := range r.Results {
		var rules []string
		for _, f := range x.Findings {
			rules = append(rules, f.Rule)
		}
		if strings.Join(rules, ",") != want[i] {
			t.Errorf("%d %s: %v", i, x.Offer.ID, rules)
		}
	}
	if r.Results[0].PriceState != "SKIPPED" || r.Results[0].StockState != "SKIPPED" || r.Results[5].PriceState != "SKIPPED" {
		t.Fatal("dependent checks")
	}
}
func TestDiscount(t *testing.T) {
	s := demo()
	for at, price := range map[string]int64{"2026-12-01T00:00:00Z": 48900, "2026-12-14T23:59:59Z": 48900, "2026-12-15T02:00:00+02:00": 59900} {
		tm, _ := timestamp(at)
		if *effective(s.Offers[3], tm) != price {
			t.Error(at)
		}
	}
	if _, _, ok := interval("2026-12-01/2026-12-10"); ok {
		t.Fatal("missing timezone")
	}
	for _, v := range []string{"1,299", "1e5", "-10", "0.001", "10.", "99999999999999", ".99"} {
		if _, _, e := amount(v, "."); e == nil {
			t.Error(v)
		}
	}
	if x, c, e := amount("329,00 UAH", ","); e != nil || *x != 32900 || c != "UAH" {
		t.Fatal("decimal comma")
	}
}
func TestGTIN(t *testing.T) {
	for _, v := range []string{"4006381333931", "96385074", "036000291452", "00012345600012"} {
		if !gtinOK(v) {
			t.Error(v)
		}
	}
	for _, v := range []string{"4006381333932", "00000000", "7a333333", "", "9638507"} {
		if gtinOK(v) {
			t.Error(v)
		}
	}
}
func TestHistory(t *testing.T) {
	s := demo()
	r := runDemo(s, nil)
	p := s.Pages["T250C"]
	v := int64(32900)
	p.Price = &v
	s.Pages["T250C"] = p
	next := runDemo(s, r)
	if next.Results[1].Findings[0].Rule != "SCHEMA_PRICE_DIFF" || len(next.Closed) != 1 || next.Closed[0].Rule != "PRICE_DIFF" {
		t.Fatal(next.Events)
	}
	again := runDemo(demo(), next)
	if again.Results[1].Findings[0].Change != "returned" {
		t.Fatal(again.Events)
	}
	delete(s.Pages, "T250C")
	u := runDemo(s, r)
	if len(u.Closed) != 0 {
		t.Fatal("unknown closed an incident")
	}
	s.Offers = s.Offers[2:]
	v2 := runDemo(s, r)
	if len(v2.Closed) != 0 {
		t.Fatal("missing row closed an incident")
	}
}
func TestFeeds(t *testing.T) {
	c := defaults()
	csv := "id,sku,title,link,price,availability,image_link\r\n001,002,\"Tea, green\nline 2\",https://shop.example/1,1.20,in stock,https://shop.example/1.jpg"
	s, e := readFeed([]byte(csv), c)
	if e != nil || s.Offers[0].ID != "001" || s.Offers[0].SKU != "002" || *s.Offers[0].Base != 120 || len(s.Offers[0].Invalid) > 0 {
		t.Fatal(s, e)
	}
	tsv := "id\ttitle\tprice\n0001\tTea\t1.20 PLN"
	s, e = readFeed([]byte(tsv), c)
	if e != nil || s.Config.Format != "tsv" || s.Offers[0].Currency != "PLN" || s.Offers[0].SKU != "" {
		t.Fatal(s, e)
	}
	s, e = readFeed([]byte(`<rss xmlns:p="http://base.google.com/ns/1.0" xmlns:wrong="urn:bad"><channel><item><wrong:id>wrong</wrong:id><p:id>001</p:id><p:price>12 UAH</p:price><p:price>20 UAH</p:price></item></channel></rss>`), c)
	if e != nil || s.Offers[0].ID != "001" || s.Offers[0].Raw["price#2"] != "20 UAH" {
		t.Fatal(s, e)
	}
	s, e = readFeed([]byte(`<yml_catalog><shop><offers><offer id="01" available="true"><price>289</price><oldprice>329</oldprice><currencyId>RUR</currencyId><vendorCode>A</vendorCode></offer></offers></shop></yml_catalog>`), c)
	if e != nil || s.Offers[0].ID != "01" || s.Offers[0].Currency != "RUB" || *s.Offers[0].Base != 28900 || s.Offers[0].SKU != "" || s.Offers[0].Stock != "in_stock" {
		t.Fatal(s, e)
	}
	c.Fields = map[string]string{"id": "Код", "price": "Цена"}
	c.Decimal = ","
	s, e = readFeed([]byte("Код;Цена\n001;1,20"), c)
	if e != nil || *s.Offers[0].Base != 120 {
		t.Fatal(e)
	}
	for _, bad := range []string{"", "id,id\n1,1", "id,title\n1", "<rss><channel><item><id>X</id></item>", "<!DOCTYPE rss><rss/>", "<rss/><rss/>"} {
		if _, err := readFeed([]byte(bad), defaults()); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

const product = `<section data-product data-market="UA" data-currency="UAH" data-variant-ready="true">
<button data-variant aria-pressed="true" data-sku="T250C"></button>
<span hidden data-price-role="current" data-value="329"></span>
<span data-price-role="current" data-value="349.00">349 UAH</span><button data-order-state="in_stock"></button></section>`

func TestAdapter(t *testing.T) {
	var p Page
	extractHTML([]byte(`<html lang="uk-UA"><main>`+product+`</main>
 <script type="application/ld+json">{"@graph":[{"@type":"Product","sku":"other","offers":{"@type":"Offer","price":"1"}},
 {"@type":["Thing","Product"],"sku":"T250C","offers":{"@id":"#b"}},{"@type":"Offer","@id":"#b","priceCurrency":"UAH","price":349.00}]}</script></html>`), &p)
	if p.SKU != "T250C" || p.Price == nil || *p.Price != 34900 || p.SchemaPrice == nil || *p.SchemaPrice != 34900 || p.Stock != "in_stock" {
		t.Fatal(p)
	}
	for _, html := range []string{product + product, strings.Replace(product, "ready=\"true", "ready=\"false", 1)} {
		var p Page
		extractHTML([]byte("<main>"+html+"</main>"), &p)
		if !p.Unready {
			t.Fatal(p)
		}
	}
}
func TestContext(t *testing.T) {
	for _, edit := range []func(*Page){func(p *Page) { p.RegionRequired = true }, func(p *Page) { p.Market = "PL" }, func(p *Page) { p.Market = "" }, func(p *Page) { p.MinQty = 3 }} {
		s := demo()
		p := s.Pages["T250C"]
		edit(&p)
		s.Pages["T250C"] = p
		r := runDemo(s, nil)
		if r.Results[1].PriceState != "SKIPPED" {
			t.Fatal(p)
		}
	}
}
func TestBoundsAndExport(t *testing.T) {
	for _, v := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "::1", "::ffff:192.168.1.5", "100.64.0.2", "2001:db8::1"} {
		if publicIP(netip.MustParseAddr(v)) {
			t.Error(v)
		}
	}
	c := defaults()
	c.Hosts = []string{"shop.example"}
	w := newCrawler(context.Background(), c)
	for _, v := range []string{"http://shop.example", "https://shop.example:4000", "https://shop.example.bad", "https://a@shop.example"} {
		u, _ := url.Parse(v)
		if w.allow(u) {
			t.Error(v)
		}
	}
	if cell("  =cmd()")[0] != '\'' || cell("+x")[0] != '\'' {
		t.Fatal("CSV quoting")
	}
	s := demo()
	s.Offers[0].Title = "</script><script>alert(1)</script>"
	s.Offers[0].Link += "&token=do-not-share"
	r := runDemo(s, nil)
	var buf bytes.Buffer
	checkErr := export(&buf, r, "html")
	if checkErr != nil || strings.Contains(buf.String(), "do-not-share") || strings.Contains(buf.String(), s.Offers[0].Title) {
		t.Fatal("unsafe HTML")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if audit(ctx, begin(s), s, nil, nil).Status != "cancelled" {
		t.Fatal("cancel")
	}
}
func TestServer(t *testing.T) {
	st, e := openStore(t.TempDir(), os.Getenv("TEST_FEED_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	a, e := newApp(st)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { close(a.jobs); <-a.done }()
	h := a.handler("localhost")
	req := func(method, path, body string, auth bool) *httptest.ResponseRecorder {
		q := httptest.NewRequest(method, "http://localhost"+api+path, strings.NewReader(body))
		if auth {
			q.Header.Set("X-Feed-Auditor", "1")
			q.Header.Set("Idempotency-Key", "client-1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, q)
		return rec
	}
	if req("POST", "audits", "{}", false).Code != 403 {
		t.Fatal("CSRF")
	}
	heads, _ := st.heads()
	base := "audits/" + heads[0].ID
	res := req(http.MethodGet, base+"/issues?rule=ID_DUP&size=1", "", false)
	if res.Code != 200 || !strings.Contains(res.Body.String(), `"total":2`) {
		t.Fatal(res.Body.String())
	}
	var ids []string
	for range 2 {
		rec := req("POST", base+"/recheck", "{}", true)
		var v Head
		if rec.Code != 202 || json.Unmarshal(rec.Body.Bytes(), &v) != nil {
			t.Fatal(rec.Body.String())
		}
		ids = append(ids, v.ID)
	}
	if ids[0] != ids[1] || ids[0] == "" || req("POST", "audits", `{"demo":true}`, true).Code != 409 {
		t.Fatal(ids)
	}
	var copy Report
	if e := st.get("audit_reports", heads[0].ID, &copy); e != nil || !reflect.DeepEqual(copy.Summary, heads[0].Summary) {
		t.Fatal(fmt.Sprint(e))
	}
}

func TestNotesKeepOfferClean(t *testing.T) {
	for _, c := range []struct{ gtin, mpn, rule string }{{"", "", "MPN_REVIEW"}, {"", "A-1", "GTIN_REVIEW"}, {"4006381333931", "", ""}} {
		config := defaults()
		feed := "id,title,link,image_link,price,availability,gtin,mpn\n1,Tea,https://tea.example/1,https://tea.example/1.jpg,100 UAH,in_stock," + c.gtin + "," + c.mpn
		s, err := readFeed([]byte(feed), config)
		if err != nil {
			t.Fatal(err)
		}
		r := audit(context.Background(), begin(s), s, nil, nil)
		next := audit(context.Background(), begin(s), s, r, nil)
		found := ""
		for _, f := range r.Results[0].Findings {
			found += f.Rule
		}
		notes := 1
		if c.rule == "" {
			notes = 0
		}
		if z := r.Summary; found != c.rule || z.Notes != notes || z.Issues != 0 || z.Clean != 1 || len(r.Events)+len(next.Events) != 0 {
			t.Errorf("%+v: %s %+v, events %d and %d", c, found, z, len(r.Events), len(next.Events))
		}
	}
}
