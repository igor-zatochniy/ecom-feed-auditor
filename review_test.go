package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func only(s *Snapshot, ids ...string) *Snapshot {
	var selected []Offer
	for _, id := range ids {
		for _, o := range s.Offers {
			if o.ID == id {
				selected = append(selected, o)
				break
			}
		}
	}
	s.Offers = selected
	return s
}
func state(rep *Report, id, rule string) string {
	for _, v := range rep.Events {
		if v.Rule == rule && v.ID == id {
			return v.Change
		}
	}
	return "none"
}
func TestReview(t *testing.T) {
	t.Run("01_DeltaCannotProveGlobalUniqueness", func(t *testing.T) {
		s := demo()
		old := runDemo(s, nil)
		d := only(demo(), "DUP", "M700")
		d.Config.Kind = "delta"
		if d.Config.scope() != s.Config.scope() {
			return
		}
		r := runDemo(d, old)
		a, b := state(r, "DUP", "ID_DUP"), state(r, "M700", "SKU_REVIEW")
		if a == "fixed" || b == "fixed" {
			t.Errorf("DUP/ID_DUP=%s M700/SKU_REVIEW=%s, M701 absent from delta", a, b)
		}
	})
	t.Run("02_MissingStockCannotHidePriceError", func(t *testing.T) {
		s := only(demo(), "T250C")
		s.Offers[0].Stock = ""
		s.Offers[0].Invalid = []string{"availability"}
		r := runDemo(s, nil)
		x := r.Results[0]
		if x.PriceState != "FAIL" {
			t.Errorf("32900 vs 34900 UAH; price=%s, page checked=%t, findings=%v", x.PriceState, x.Page != nil, x.Checks)
		}
	})
	t.Run("03_MissingPriceCannotHideRemovedPage", func(t *testing.T) {
		s := only(demo(), "T800")
		s.Offers[0].Base = nil
		s.Offers[0].Invalid = []string{"price"}
		r := runDemo(s, nil)
		x := r.Results[0]
		if s.Pages["T800"].Status != 404 {
			t.Fatal("unexpected fixture")
		}
		if x.Checks["PAGE_GONE"] != "FAIL" {
			t.Errorf("HTTP 404; page checked=%t, findings=%v", x.Page != nil, x.Checks)
		}
	})
	t.Run("04_ResolvedLanguageAndSchema", func(t *testing.T) {
		s := only(demo(), "T100")
		p := s.Pages["T100"]
		p.Locale = "pl-PL"
		p.SchemaCurrency = "PLN"
		s.Pages["T100"] = p
		old := runDemo(s, nil)
		newer := only(demo(), "T100")
		r := runDemo(newer, old)
		a, b := state(r, "T100", "LANG_REVIEW"), state(r, "T100", "SCHEMA_REVIEW")
		if a != "fixed" || b != "fixed" {
			t.Errorf("valid uk-UA and schema UAH, current issues=%d, history LANG_REVIEW=%s SCHEMA_REVIEW=%s", r.Summary.Issues, a, b)
		}
	})
	t.Run("05_NoindexMustBeObserved", func(t *testing.T) {
		s := only(demo(), "T100")
		p := s.Pages["T100"]
		p.NoIndex = true
		s.Pages["T100"] = p
		old := runDemo(s, nil)
		next := only(demo(), "T100")
		var e error
		next.Pages, e = parsePages([]byte(`{"T100":{"status":200,"market":"UA","sku":"T100","price_minor":14900,"currency":"UAH","availability":"in_stock"}}`))
		if e != nil {
			t.Fatal(e)
		}
		n := runDemo(next, old)
		if state(n, "T100", "NOINDEX") == "fixed" {
			t.Error("JSON did not include noindex, previous NOINDEX marked fixed")
		}
	})
	t.Run("06_DuplicatePageKeys", func(t *testing.T) {
		b := []byte(`{"T100":{"status":200,"market":"UA","sku":"T100","price_minor":14900,"currency":"UAH","availability":"in_stock"},"T100":{"status":404}}`)
		p, e := parsePages(b)
		if e == nil {
			t.Errorf("two T100 observations with HTTP 200 and 404 accepted, resulting HTTP %d", p["T100"].Status)
		}
	})
	t.Run("07_NonUniqueGTIN", func(t *testing.T) {
		s := only(demo(), "T100", "T250C")
		gtin := s.Offers[0].GTIN
		s.Offers[1].GTIN = gtin
		for i, o := range s.Offers {
			s.Offers[i].SKU = ""
			p := s.Pages[o.ID]
			p.SKU = ""
			p.GTIN = gtin
			s.Pages[o.ID] = p
		}
		n := runDemo(s, nil)
		if n.Summary.Matched > 0 {
			t.Errorf("same GTIN %s, no active SKU, exact=%d, compared=%d, PRICE_DIFF=%d", gtin, n.Summary.Matched, n.Summary.Compared, n.Summary.PriceDiff)
		}
	})
	t.Run("08_StoredSnapshotTime", func(t *testing.T) {
		s := only(demo(), "T500")
		s.Config.At = ""
		s.Created = "2026-12-10T10:00:00Z"
		h := begin(s)
		h.Started = s.Created
		old := audit(context.Background(), h, s, nil, nil)
		h = begin(s)
		h.Started = "2026-12-16T10:00:00Z"
		n := audit(context.Background(), h, s, old, nil)
		if n.Summary.PriceDiff != old.Summary.PriceDiff {
			t.Errorf("same snapshot, same page with no observed_at, %s (%d) changed to %s (%d)", old.Results[0].PriceState, *old.Results[0].Price, n.Results[0].PriceState, *n.Results[0].Price)
		}
	})
	t.Run("09_MissingProductDiagnosis", func(t *testing.T) {
		s := only(demo(), "T100")
		p := Page{Status: 200}
		extractHTML([]byte("<main>Loading</main>"), &p)
		s.Pages["T100"] = p
		r := runDemo(s, nil)
		if r.Results[0].Checks["CONTEXT_UNKNOWN"] == "UNKNOWN" && strings.Contains(p.Note, "data-product") {
			t.Errorf("missing template diagnosed as delivery region: %v, HTML note=%s", r.Results[0].Checks, p.Note)
		}
	})
	t.Run("10_ConflictingPriceCurrencies", func(t *testing.T) {
		s := only(demo(), "T250C")
		p := Page{Status: 200}
		page := `<main><div data-product data-market="UA" data-variant-ready="true"><button data-variant aria-pressed="true" data-sku="T250C"></button><span data-price-role="current" data-value="349.00 PLN" data-currency="UAH">349 PLN</span><button data-order-state="in_stock"></button></div></main>`
		extractHTML([]byte(page), &p)
		s.Pages["T250C"] = p
		r := runDemo(s, nil)
		if r.Summary.PriceDiff == 1 {
			t.Errorf("PLN in data-value vs UAH attribute becomes confirmed PRICE_DIFF, actual=%s", r.Results[0].Findings[0].Actual)
		}
	})
	t.Run("11_DuplicateFieldCase", func(t *testing.T) {
		raw := []byte(`<rss xmlns:g="http://base.google.com/ns/1.0"><channel><item><g:id>1</g:id><g:price>329 UAH</g:price><g:Price>349 UAH</g:Price></item></channel></rss>`)
		values := map[int64]int{}
		for i := 0; i < 150; i++ {
			s, e := readFeed(raw, defaults())
			if e != nil {
				return
			}
			o := s.Offers[0]
			if o.Base != nil {
				values[*o.Base]++
			}
		}
		if len(values) > 1 {
			t.Errorf("identical RSS, multiple prices over 150 reads: %v", values)
		}
	})
	t.Run("12_AmbiguousStock", func(t *testing.T) {
		s := only(demo(), "T100")
		p := Page{Status: 200}
		page := `<main><div data-product data-market="UA" data-variant-ready="true" data-currency="UAH"><button data-variant aria-pressed="true" data-sku="T100"></button><span data-price-role="current" data-value="149.00">149 UAH</span><button disabled data-order-state="in_stock">Нет в наличии</button></div></main>`
		extractHTML([]byte(page), &p)
		s.Pages["T100"] = p
		n := runDemo(s, nil)
		if n.Results[0].StockState == "PASS" {
			t.Errorf("button disabled, visible text out of stock, metadata in_stock. stock=%s", n.Results[0].StockState)
		}
	})
	t.Run("13_ExpiredSaleCSVTime", func(t *testing.T) {
		s := only(demo(), "T500")
		s.Config.At = "2026-12-16T10:00:00Z"
		p := s.Pages["T500"]
		p.Observed = demoTime
		s.Pages["T500"] = p
		n := runDemo(s, nil)
		var b strings.Builder
		if e := export(&b, n, "csv"); e != nil {
			t.Fatal(e)
		}
		if n.Summary.PriceDiff == 1 && !strings.Contains(b.String(), s.Config.At) {
			t.Errorf("comparison time %s not exported, CSV observed_at %s and expected %s", s.Config.At, p.Observed, n.Results[0].Findings[0].Expected)
		}
	})
	t.Run("14_DecimalDelimiter", func(t *testing.T) {
		c := defaults()
		c.Format = "csv"
		c.Delimiter = ""
		s, err := readFeed([]byte("id;price;currency\n001;12.00;UAH"), c)
		if err != nil || s.Offers[0].ID != "001" {
			t.Errorf("CSV format + Auto delimiter: %v", err)
		}
	})
	t.Run("15_WrongFeedCurrency", func(t *testing.T) {
		s := only(demo(), "T100")
		s.Config.Mode = "file"
		s.Offers[0].Currency = "PLN"
		s.Offers[0].Raw["currency"] = "PLN"
		n := runDemo(s, nil)
		if n.Summary.Clean == 1 {
			t.Errorf("profile %s, offer %s, clean=%d", s.Config.Currency, s.Offers[0].Currency, n.Summary.Clean)
		}
	})
	t.Run("16_UnknownLanguage", func(t *testing.T) {
		s := only(demo(), "T100")
		p := s.Pages["T100"]
		p.Locale = "uk-PL"
		p.Market = "PL"
		s.Pages["T100"] = p
		n := runDemo(s, nil)
		if n.Summary.Compared != 0 {
			t.Fatal(fmt.Sprint(n.Summary))
		}
	})
}
