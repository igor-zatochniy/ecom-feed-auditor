package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTableCurrency(t *testing.T) {
	const input = "id\tsku\tlink\tprice\tavailability\nA\tA\thttps://shop.example/a\t12.99\tin_stock\n"
	for _, format := range []string{"auto", "tsv", "csv"} {
		c := defaults()
		c.Format = format
		c.Channel = "Store"
		s, err := readFeed([]byte(input), c)
		if err != nil {
			t.Fatal(err)
		}
		o := s.Offers[0]
		if o.Currency != c.Currency || len(o.Invalid) != 0 {
			t.Errorf("%s: currency=%q invalid=%v", format, o.Currency, o.Invalid)
		}
	}
}

func TestYMLIdentity(t *testing.T) {
	wrap := func(item string) []byte {
		return []byte("<yml_catalog><shop><offers>" + item + "</offers></shop></yml_catalog>")
	}
	c := defaults()
	c.Channel = "YML"
	t.Run("DuplicateAttribute", func(t *testing.T) {
		if s, err := readFeed(wrap(`<offer id="X" id="Y"/>`), c); err == nil {
			t.Fatalf("chose %q", s.Offers[0].ID)
		}
	})
	t.Run("Whitespace", func(t *testing.T) {
		s, err := readFeed(wrap(`<offer id=" 001 "/><offer id="001"/>`), c)
		if err != nil {
			t.Fatal(err)
		}
		if s.Offers[0].ID != "001" || runDemo(s, nil).Results[0].Checks["ID_DUP"] != "FAIL" {
			t.Fatal("whitespace hid duplicate ID")
		}
	})
	t.Run("RepeatedURL", func(t *testing.T) {
		c.Mode = "pages"
		s, err := readFeed(wrap(`<offer id="A" available="true"><sku>A</sku><price>100</price><currencyId>UAH</currencyId><url>https://shop.example/a</url><url>https://shop.example/b</url></offer>`), c)
		if err != nil {
			t.Fatal(err)
		}
		s.Pages = map[string]Page{"A": {Status: 404}}
		x := runDemo(s, nil).Results[0]
		if x.Checks["FIELD_INVALID"] != "FAIL" || x.Page != nil {
			t.Fatalf("chose one of two URLs: %v", x.Checks)
		}
	})
}

func TestEvidence(t *testing.T) {
	t.Run("RobotsHeader", func(t *testing.T) {
		if !noIndexDirective("googlebot:noindex, follow") || !noIndexDirective("NONE") || noIndexDirective("index, follow") {
			t.Fatal("incorrect robots directive")
		}
	})
	t.Run("AmbiguousStock", func(t *testing.T) {
		if stock("out_of_stock / in_stock") != "" || stock("https://schema.org/InStock") != "in_stock" {
			t.Fatal("ambiguous stock should not be normalized to in_stock")
		}
	})
	t.Run("MixedCaseNoIndex", func(t *testing.T) {
		p := Page{}
		extractHTML([]byte(`<html><head><meta name="ROBOTS" content="NOINDEX, FOLLOW"></head></html>`), &p)
		if !p.NoIndexKnown || !p.NoIndex {
			t.Fatal("uppercase directive incorrectly marked as indexable")
		}
	})
	t.Run("NoIndexToken", func(t *testing.T) {
		p := Page{}
		extractHTML([]byte(`<meta name="robots" content="noindexing">`), &p)
		if p.NoIndex {
			t.Fatal("partial match on unrelated token")
		}
	})
	t.Run("HiddenPrice", func(t *testing.T) {
		p := Page{}
		extractHTML([]byte("<main><div data-product data-variant-ready='true'><span data-price-role='current' data-value='20' style='display:\n none'></span><span data-price-role='current' data-value='30'></span></div></main>"), &p)
		if p.Price == nil || *p.Price != 3000 {
			t.Fatal("a hidden price blocked the only visible price")
		}
	})
	t.Run("DuplicateJSONLDPrice", func(t *testing.T) {
		p := Page{SKU: "A"}
		schema([]string{`{"@type":"Product","sku":"A","offers":{"@type":"Offer","price":"560","price":"40","priceCurrency":"UAH"}}`}, &p)
		if p.SchemaPrice != nil || p.SchemaNote == "" {
			t.Fatal("accepted last price from a conflicting pair")
		}
	})
	t.Run("ConflictingSchemaEvidence", func(t *testing.T) {
		s := only(demo(), "T100")
		p := s.Pages["T100"]
		v := int64(100)
		p.SchemaPrice = &v
		p.SchemaCurrency = "UAH"
		p.SchemaStock = "out_of_stock"
		p.SchemaNote = "Multiple offers for this variant"
		s.Pages["T100"] = p
		x := runDemo(s, nil).Results[0]
		if x.Checks["SCHEMA_REVIEW"] != "REVIEW" || x.Checks["SCHEMA_PRICE_DIFF"] != "" || x.Checks["SCHEMA_STOCK_DIFF"] != "" {
			t.Fatalf("ambiguous Offer used as proof: %v", x.Checks)
		}
	})
}

func TestExportFilePreservesPreviousReport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "results.csv")
	if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	r := runDemo(demo(), nil)
	if err := exportFile(path, r, "unsupported"); err == nil {
		t.Fatal("expected export failure")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "previous" {
		t.Fatal("lost previous report")
	}
	if err := exportFile(path, r, "csv"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || len(b) < 100 {
		t.Fatal("missing replacement")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal("unexpected temporary files")
	}
}

func TestDuplicateIDCannotProveFix(t *testing.T) {
	s := only(demo(), "M100")
	prev := runDemo(s, nil)
	if state(prev, "M100", "GTIN_INVALID") != "first" {
		t.Fatal("expected invalid GTIN")
	}
	s.Offers[0].GTIN = "4006381333931"
	s.Offers = append(s.Offers, s.Offers[0])
	s.Offers[1].Row = 2
	s.Offers[1].GTIN = ""
	next := runDemo(s, prev)
	if got := state(next, "M100", "GTIN_INVALID"); got != "unconfirmed" {
		t.Fatalf("duplicate reported as %s", got)
	}
	s.Offers = s.Offers[:1]
	if got := state(runDemo(s, next), "M100", "GTIN_INVALID"); got != "fixed" {
		t.Fatalf("valid unique offer reported as %s", got)
	}
}

func TestCancelUnknownRun(t *testing.T) {
	st, err := openStore(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := newApp(st)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { close(a.jobs); <-a.done }()
	req := httptest.NewRequest("POST", "http://localhost"+api+"audits/"+uid()+"/cancel", nil)
	req.Header.Set("X-Feed-Auditor", "1")
	res := httptest.NewRecorder()
	a.handler("localhost").ServeHTTP(res, req)
	if res.Code != 404 {
		t.Errorf("cancel for absent run returned %d", res.Code)
	}
}

// Run the real CLI in a subprocess so log.Fatal cannot terminate the test runner.
func TestCLIOutput(t *testing.T) {
	if os.Getenv("FEED_AUDITOR_CLI_TEST") == "1" {
		os.Args = append([]string{"feed-auditor"}, os.Args[3:]...)
		main()
		return
	}
	for _, tc := range []struct {
		name, format   string
		overwriteInput bool
	}{
		{"InvalidFormat", "xlsx", false},
		{"SameFile", "json", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "feed.csv"), filepath.Join(dir, "report.txt")
			if tc.overwriteInput {
				dst = src
			}
			const data = "id,price\nA,20\n"
			for _, name := range []string{src, dst} {
				if err := os.WriteFile(name, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestCLIOutput$", "--", "audit", "-feed", src, "-format", tc.format, "-out", dst)
			cmd.Env = append(os.Environ(), "FEED_AUDITOR_CLI_TEST=1")
			output, err := cmd.CombinedOutput()
			if err == nil {
				t.Error("expected CLI to reject invalid output")
			}
			b, readErr := os.ReadFile(dst)
			if readErr != nil || string(b) != data {
				t.Errorf("file was altered, error=%v, command output=%s", readErr, output)
			}
		})
	}
}
