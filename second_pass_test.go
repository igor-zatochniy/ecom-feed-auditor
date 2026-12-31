package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompatibleDashboardVersions(t *testing.T) {
	previous := Head{Version: "1.1.0", Config: Config{Source: "Demo", Currency: "UAH"}}
	current := previous
	current.Version = "1.2.0"
	if !comparableRuns(previous, current) || !comparableRuns(current, previous) {
		t.Fatal("presentation changes should preserve audit history")
	}
	other := previous
	other.Version = "1.0.0"
	if comparableRuns(current, other) {
		t.Fatal("mixed rule versions")
	}
	other = previous
	other.Config.Currency = "EUR"
	if comparableRuns(current, other) {
		t.Fatal("mixed currencies")
	}
	other = previous
	other.Demo = true
	if comparableRuns(current, other) {
		t.Fatal("mixed demo and imported reports")
	}
}

func TestPortableDashboard(t *testing.T) {
	var out bytes.Buffer
	if err := export(&out, runDemo(demo(), nil), "html"); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if strings.Count(html, "data:font/woff2;base64,") != 2 || strings.Contains(html, "/onest-") || !strings.Contains(html, "SIL OPEN FONT LICENSE") {
		t.Fatal("expected two embedded fonts with the license")
	}
	if !strings.Contains(html, "window.REPORT=") || strings.Contains(html, `src="/app.js"`) || strings.Contains(html, `href="/style.css"`) || strings.Contains(html, `href="/logo.svg"`) {
		t.Fatal("offline report depends on external assets")
	}
}

func TestSecondPass(t *testing.T) {
	t.Run("ContradictoryVisiblePrice", func(t *testing.T) {
		s := only(demo(), "T250C")
		p := Page{Status: 200}
		extractHTML([]byte(`<main><div data-product data-market="UA" data-variant-ready="true" data-currency="UAH"><button data-variant aria-pressed="true" data-sku="T250C"></button><span data-price-role="current" data-value="329.00">349,00 грн</span><button data-order-state="in_stock"></button></div></main>`), &p)
		s.Pages["T250C"] = p
		x := runDemo(s, nil).Results[0]
		if x.PriceState != "UNKNOWN" || x.StockState != "PASS" {
			t.Fatalf("conflicting text and data-value: price=%s stock=%s", x.PriceState, x.StockState)
		}
	})
	t.Run("ContradictionInOfferCurrency", func(t *testing.T) {
		p := Page{SKU: "T100"}
		schema([]string{`{"@type":"Product","sku":"T100","offers":{"@type":"Offer","price":"149.00 PLN","priceCurrency":"UAH"}}`}, &p)
		if p.SchemaPrice != nil || p.SchemaNote == "" {
			t.Fatal("accepted an Offer with two currencies")
		}
	})
	t.Run("ConflictingGraphReferences", func(t *testing.T) {
		p := Page{SKU: "T100"}
		schema([]string{`{"@graph":[{"@type":"Product","sku":"T100","offers":{"@id":"#p"}},{"@type":"Offer","@id":"#p","price":"149","priceCurrency":"UAH"},{"@type":"Offer","@id":"#p","price":"159","priceCurrency":"UAH"}]}`}, &p)
		if p.SchemaPrice != nil || p.SchemaNote == "" {
			t.Fatal("silently accepted last conflicting @id")
		}
	})
	t.Run("TimestampOrder", func(t *testing.T) {
		st, e := openStore(t.TempDir(), "")
		if e != nil {
			t.Fatal(e)
		}
		first := runDemo(demo(), nil)
		first.Created = "2026-12-01T00:00:00Z"
		second := runDemo(demo(), nil)
		second.Created = "2026-12-01T00:00:00.9Z"
		for _, r := range []*Report{first, second} {
			if e = st.put("audit_runs", r.ID, r.Head); e != nil {
				t.Fatal(e)
			}
			if e = st.put("audit_reports", r.ID, r); e != nil {
				t.Fatal(e)
			}
		}
		heads, e := st.heads()
		if e != nil {
			t.Fatal(e)
		}
		previous, err := st.previous(second.Head)
		if err != nil {
			t.Fatal(err)
		}
		if heads[0].ID != second.ID || previous == nil || previous.ID != first.ID {
			t.Fatal("newer fractional timestamp sorted before start of second")
		}
	})
	t.Run("VersionIsolation", func(t *testing.T) {
		st, e := openStore(t.TempDir(), "")
		if e != nil {
			t.Fatal(e)
		}
		first := runDemo(demo(), nil)
		first.Created = "2026-12-01T00:00:00Z"
		first.Version = "1.0.0"
		second := runDemo(demo(), nil)
		second.Created = "2026-12-02T00:00:00Z"
		if e = st.put("audit_runs", first.ID, first.Head); e != nil {
			t.Fatal(e)
		}
		if e = st.put("audit_reports", first.ID, first); e != nil {
			t.Fatal(e)
		}
		previous, err := st.previous(second.Head)
		if err != nil {
			t.Fatal(err)
		}
		if previous != nil {
			t.Fatal("old rule version treated as same baseline")
		}
	})
	t.Run("InvalidPageStatus", func(t *testing.T) {
		for _, s := range []string{`{"A":{"status":5}}`, `{"A":{"status":200,"min_qty":-2}}`, `{"A":{"status":200,"image_status":900}}`, `{"A":{"status":200,"price_minor":9007199254740993}}`} {
			if _, e := parsePages([]byte(s)); e == nil {
				t.Error("accepted", s)
			}
		}
	})
	t.Run("RepeatedGTINBlocksFallback", func(t *testing.T) {
		c := defaults()
		c.Mode = "pages"
		raw := `<rss xmlns:g="http://base.google.com/ns/1.0"><channel><item><g:id>A</g:id><g:link>https://tea.example/a</g:link><g:price>149 UAH</g:price><g:availability>in_stock</g:availability><g:gtin>4006381333931</g:gtin><g:gtin>96385074</g:gtin></item></channel></rss>`
		s, e := readFeed([]byte(raw), c)
		if e != nil {
			return
		}
		v := int64(14900)
		s.Pages = map[string]Page{"A": {Status: 200, Market: "UA", GTIN: "4006381333931", Price: &v, Currency: "UAH", Stock: "in_stock"}}
		if runDemo(s, nil).Summary.Matched > 0 {
			t.Fatal("two GTINs treated as one unambiguous ID")
		}
	})
	t.Run("InvalidQuantityHTML", func(t *testing.T) {
		p := Page{Status: 200}
		extractHTML([]byte("<main>"+strings.Replace(product, "data-product", `data-product data-min-qty="invalid"`, 1)+"</main>"), &p)
		s := only(demo(), "T250C")
		s.Pages["T250C"] = p
		if runDemo(s, nil).Summary.Compared != 0 {
			t.Fatal("invalid order minimum silently defaults to one")
		}
	})
	t.Run("RejectTrailingRequest", func(t *testing.T) {
		st, e := openStore(t.TempDir(), "")
		if e != nil {
			t.Fatal(e)
		}
		a, e := newApp(st)
		if e != nil {
			t.Fatal(e)
		}
		defer func() { close(a.jobs); <-a.done }()
		q := httptest.NewRequest("POST", "http://localhost"+api+"audits", strings.NewReader(`{"demo":true} garbage`))
		q.Header.Set("X-Feed-Auditor", "1")
		rec := httptest.NewRecorder()
		a.handler("localhost").ServeHTTP(rec, q)
		if rec.Code != 400 {
			t.Fatal("accepted trailing garbage", rec.Code)
		}
	})
	t.Run("NoindexExplicitFalseSurvivesStorage", func(t *testing.T) {
		s := only(demo(), "T100")
		p := s.Pages["T100"]
		p.NoIndex = true
		s.Pages["T100"] = p
		old := runDemo(s, nil)
		pp, e := parsePages([]byte(`{"T100":{"status":200,"noindex":false}}`))
		if e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(pp)
		s.Pages = nil
		if err := json.Unmarshal(b, &s.Pages); err != nil {
			t.Fatal(err)
		}
		if state(runDemo(s, old), "T100", "NOINDEX") != "fixed" {
			t.Fatal("lost explicit false")
		}
	})
	t.Run("CoverageAfterPartialRun", func(t *testing.T) {
		s := only(demo(), "T100", "T250C")
		s.Config.Mode = "web"
		s.Config.Hosts = []string{"unused.example"}
		s.Config.Limit = 1
		r := audit(context.Background(), begin(s), s, nil, nil)
		if r.Status != "partial" || r.Results[1].PriceState != "SKIPPED" || r.Summary.Clean != 0 {
			t.Fatal(r.Summary)
		}
	})
	t.Run("CSVExportColumns", func(t *testing.T) {
		r := runDemo(demo(), nil)
		var b bytes.Buffer
		if err := export(&b, r, "csv"); err != nil {
			t.Fatal(err)
		}
		cr := csv.NewReader(strings.NewReader(strings.TrimPrefix(b.String(), "\ufeff")))
		cr.Comma = ';'
		rows, e := cr.ReadAll()
		if e != nil || len(rows) != 17 || len(rows[0]) != 18 {
			t.Fatal(e, len(rows))
		}
		var numbers []string
		for _, row := range rows {
			if row[10] == "ID_DUP" {
				numbers = append(numbers, row[6])
			}
		}
		if strings.Join(numbers, ",") != "15,16" {
			t.Fatal(numbers)
		}
	})
}
