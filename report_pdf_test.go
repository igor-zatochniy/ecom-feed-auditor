package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite docs/sample-report-*.pdf")

// sampleStore is a made-up store with 240 products: 10 wrong prices, 5 wrong
// statuses and 3 products with two prices in the markup.
func sampleStore(t *testing.T, lang string) *Report {
	t.Helper()
	names := []string{"Улун Те Гуань Інь", "Пуер шу 2018", "Пуер шен Біндао", "Сенча Фукамуші", "Матча церемоніальна", "Ґьокуро", "Білий чай Бай Му Дань", "Жасминові перлини", "Чорний чай Дянь Хун", "Лапсанг Сушонг", "Ройбуш ванільний", "Чебрець гірський", "М’ята", "Каркаде", "Мате", "Шипшина"}
	store, pack := "Чайна полиця (приклад)", "%s, %d г"
	if lang == "en" {
		names = []string{"Tie Guan Yin oolong", "Shou pu-erh 2018", "Sheng pu-erh Bingdao", "Fukamushi sencha", "Ceremonial matcha", "Gyokuro", "Bai Mu Dan white tea", "Jasmine pearls", "Dian Hong black tea", "Lapsang souchong", "Vanilla rooibos", "Mountain thyme", "Mint", "Hibiscus", "Mate", "Rosehip"}
		store, pack = "Tea Shelf (sample)", "%s, %d g"
	}
	var feed bytes.Buffer
	w := csv.NewWriter(&feed)
	_ = w.Write([]string{"id", "title", "link", "image link", "price", "availability", "brand"})
	pages := map[string]Page{}
	for i := range 240 {
		id := fmt.Sprintf("TS-%04d", i+1)
		grams := []int{25, 50, 75, 100, 125, 150, 200, 250, 300, 350, 400, 500, 600, 750, 1000}[i/16]
		price := int64(grams*(2+i%7)/2+60) * 100
		link := "https://shop.example/p/" + strings.ToLower(id)
		_ = w.Write([]string{id, fmt.Sprintf(pack, names[(i*5+i/16*3)%16], grams), link, link + ".jpg", fmt.Sprintf("%d.00 UAH", price/100), "in_stock", ""})
		shown, state, conflict := price, "in_stock", ""
		switch {
		case i%24 == 7:
			shown = price * []int64{110, 120, 85, 115, 90}[i/24%5] / 10000 * 100
		case i%48 == 21:
			state = "out_of_stock"
		case i%80 == 42:
			conflict = money(price, "UAH") + " и " + money(price*3/2/100*100, "UAH")
		}
		pages[id] = Page{Status: 200, URL: link, Source: "json-ld", SKU: id, Price: &shown, Currency: "UAH", Stock: state, priceConflict: conflict}
	}
	w.Flush()
	c := defaults()
	c.Source, c.Mode, c.IDasSKU, c.At = store, "pages", true, "2027-01-02T10:00:00Z"
	s, err := readFeed(feed.Bytes(), c)
	if err != nil {
		t.Fatal(err)
	}
	s.Pages = pages
	h := begin(s)
	h.Started = c.At
	r := audit(context.Background(), h, s, nil, nil)
	r.Language, r.Author, r.Contact = lang, "Igor Zatochniy", "t.me/zatochniy, igor.zatochniy@gmail.com"
	return r
}

// pdfStreams unpacks the file, because another version of Go may pack it in another way.
func pdfStreams(t *testing.T, file []byte) []string {
	t.Helper()
	var all []string
	for _, at := range regexp.MustCompile(`/Length (\d+)>>\nstream\n`).FindAllSubmatchIndex(file, -1) {
		size, _ := strconv.Atoi(string(file[at[2]:at[3]]))
		r, err := zlib.NewReader(bytes.NewReader(file[at[1] : at[1]+size]))
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, string(b))
	}
	return all
}

// pdfWords reads the texts of the pages back through the letters of the font.
func pdfWords(t *testing.T, file []byte) []string {
	t.Helper()
	if !bytes.HasPrefix(file, []byte("%PDF-1.7")) || !bytes.HasSuffix(file, []byte("%%EOF\n")) {
		t.Fatal("not a PDF")
	}
	letters := map[string]rune{}
	for letter, glyph := range reportFonts().text.glyphs {
		letters[fmt.Sprintf("%04X", glyph)] = letter
	}
	var pages []string
	for _, stream := range pdfStreams(t, file) {
		if !strings.Contains(stream, " Tj ET\n") {
			continue
		}
		var page strings.Builder
		for _, line := range regexp.MustCompile(`<([0-9A-F]+)> Tj`).FindAllStringSubmatch(stream, -1) {
			for i := 0; i+4 <= len(line[1]); i += 4 {
				page.WriteRune(letters[line[1][i:i+4]])
			}
			page.WriteByte('\n')
		}
		pages = append(pages, strings.ReplaceAll(page.String(), "\u00a0", " "))
	}
	return pages
}

func report(t *testing.T, r *Report) []string {
	t.Helper()
	b, err := clientReport(r)
	if err != nil {
		t.Fatal(err)
	}
	return pdfWords(t, b)
}

func TestSampleReport(t *testing.T) {
	for _, lang := range []string{"uk", "en"} {
		r := sampleStore(t, lang)
		z := r.Summary
		if z.Total != 240 || z.PriceDiff != 10 || z.StockDiff != 5 || z.Issues != 18 || z.Notes != 240 || z.Clean != 222 || z.Failed != 18 {
			t.Fatalf("%+v", z)
		}
		b, err := clientReport(r)
		if err != nil {
			t.Fatal(err)
		}
		name := "docs/sample-report-" + lang + ".pdf"
		if *update {
			if err := os.WriteFile(name, b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		saved, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(pdfStreams(t, b), pdfStreams(t, saved)) {
			t.Errorf("%s is out of date: go test -run TestSampleReport -update", name)
		}
	}
}

func TestClientReport(t *testing.T) {
	pages := report(t, sampleStore(t, "uk"))
	all := strings.Join(pages, "")
	first := []string{"Перевірка товарного фіду\n", "2 січня 2027\n", "Чайна полиця (приклад)\n", "Підготував: Igor Zatochniy\n", "240\nТоварів перевірено\n", "18\nЗ помилками\n", "10\nЦіна відрізняється\n", "Що виправити\n", "Дві ціни одного варіанта\n"}
	for _, text := range first {
		if !strings.Contains(pages[0], text) {
			t.Errorf("page 1 has no %q:\n%s", text, pages[0])
		}
	}
	for _, text := range []string{"10 товарів\n", "5 товарів\n", "3 товари\n", "Немає в наявності\n", "Немає GTIN і MPN · 240 товарів\n", "Запитання щодо звіту\n"} {
		if !strings.Contains(all, text) {
			t.Errorf("no %q", text)
		}
	}
	// All 18 errors are there, unlike on the printed tab, and the 222 good products are not.
	if n := len(regexp.MustCompile(`(?m)^TS-\d{4}$`).FindAllString(all, -1)); n != 18 {
		t.Errorf("products listed: %d", n)
	}
	for i, page := range pages {
		for _, text := range []string{"Igor Zatochniy\n", "t.me/zatochniy\n", "igor.zatochniy@gmail.com\n", fmt.Sprintf("%d / %d\n", i+1, len(pages))} {
			if !strings.Contains(page, text) {
				t.Errorf("page %d has no %q", i+1, text)
			}
		}
	}
	for lang, text := range map[string]string{"ru": "Что исправить\n", "en": "What to fix\n", "": "Що виправити\n"} {
		r := sampleStore(t, "uk")
		r.Language = lang
		if page := report(t, r)[0]; !strings.Contains(page, text) {
			t.Errorf("language %q: no %q", lang, text)
		}
	}
}

func TestClientReportCorners(t *testing.T) {
	t.Run("OnlyTheFile", func(t *testing.T) {
		r := sampleStore(t, "uk")
		c := defaults()
		c.Source = "茶 Чай"
		s, err := readFeed([]byte("id,title,link,image_link,price,availability\n1,茶,https://tea.example/1,https://tea.example/1.jpg,100 UAH,in_stock"), c)
		if err != nil {
			t.Fatal(err)
		}
		r = audit(context.Background(), begin(s), s, nil, nil)
		pages := report(t, r)
		if len(pages) != 1 || !strings.Contains(pages[0], "помилок немає") || !strings.Contains(pages[0], "Перевірено лише файл") || strings.Contains(pages[0], "Ціна відрізняється") {
			t.Error(pages)
		}
		if strings.Contains(pages[0], "Запитання щодо звіту") || strings.Contains(pages[0], "Підготував") {
			t.Error("an empty contact is shown")
		}
		if !strings.Contains(pages[0], "Чай\n") || strings.Contains(pages[0], "\x00") {
			t.Errorf("letters without a picture: %q", pages[0])
		}
	})
	t.Run("LongListsAndTexts", func(t *testing.T) {
		r := sampleStore(t, "uk")
		bad := r.Results[7]
		bad.Offer.Title = strings.Repeat("Дуже довга назва товару ", 30) + strings.Repeat("Ж", 400)
		for i := range 1000 {
			bad.Offer.Row = 300 + i
			r.Results = append(r.Results, bad)
		}
		all := strings.Join(report(t, r), "")
		if !strings.Contains(all, "І ще 710 товарів. Повний список є в таблиці CSV.") {
			t.Error("the list is not cut")
		}
	})
	t.Run("EarlierVersion", func(t *testing.T) {
		r := sampleStore(t, "uk")
		for i := range r.Results {
			for n := range r.Results[i].Findings {
				if f := &r.Results[i].Findings[n]; f.Outcome == "NOTE" {
					f.Outcome = "REVIEW"
					second := *f
					second.Rule, second.Title = "GTIN_REVIEW", "Не указан GTIN"
					r.Results[i].Findings = append(r.Results[i].Findings, second)
				}
			}
		}
		all := strings.Join(report(t, r), "")
		if strings.Contains(all, "Варто переглянути самим") || strings.Contains(all, "Не вказано GTIN ·") || !strings.Contains(all, "Немає GTIN і MPN · 240 товарів\n") {
			t.Error("old notes are shown as issues")
		}
	})
	t.Run("Contacts", func(t *testing.T) {
		got := contactParts("@zatochniy, t.me/zatochniy; igor.zatochniy@gmail.com · +380 44 123-45-67, https://igor.example/, javascript:alert(1), Igor")
		want := []contactPart{{"@zatochniy", "https://t.me/zatochniy"}, {"t.me/zatochniy", "https://t.me/zatochniy"}, {"igor.zatochniy@gmail.com", "mailto:igor.zatochniy@gmail.com"}, {"+380 44 123-45-67", ""}, {"igor.example", "https://igor.example/"}, {"javascript:alert(1)", ""}, {"Igor", ""}}
		if !slices.Equal(got, want) {
			t.Errorf("%q", got)
		}
	})
	t.Run("Words", func(t *testing.T) {
		for lang, want := range map[string]string{"uk": "1 товар, 3 товари, 11 товарів, 21 товар, 1 240 товарів", "ru": "1 товар, 3 товара, 11 товаров, 21 товар, 1 240 товаров", "en": "1 product, 3 products, 11 products, 21 products, 1,240 products"} {
			p, err := speak(lang, false)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, n := range []int{1, 3, 11, 21, 1240} {
				got = append(got, strings.ReplaceAll(p.count(n, "товар|товара|товаров"), "\u00a0", " "))
			}
			if strings.Join(got, ", ") != want {
				t.Errorf("%s: %s", lang, got)
			}
		}
		p, _ := speak("en", false)
		if got := p.said("44,99 USD и 99,99 USD"); got != "44.99 USD and 99.99 USD" {
			t.Error(got)
		}
		if got := p.said("Связанных Offer для SKU T1: 2"); strings.Contains(got, "{}") || !strings.Contains(got, "T1") || russianRx.MatchString(got) {
			t.Error(got)
		}
		if got := p.date(time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)); got != "2 January 2027" {
			t.Error(got)
		}
	})
}

func TestClientReportOverAPI(t *testing.T) {
	st, err := openStore(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := newApp(st)
	if err != nil {
		t.Fatal(err)
	}
	r := sampleStore(t, "uk")
	if err := st.put("audit_reports", r.ID, r); err != nil {
		t.Fatal(err)
	}
	get := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787"+api+"audits/"+r.ID+"/export?format=pdf"+query, nil)
		a.handler("127.0.0.1:8787").ServeHTTP(w, q)
		return w
	}
	w := get("&lang=en&store=Tea+Shelf&author=Igor&contact=t.me/igor")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" {
		t.Fatal(w.Code, w.Header())
	}
	if page := pdfWords(t, w.Body.Bytes())[0]; !strings.Contains(page, "Tea Shelf\nPrepared by Igor\n") {
		t.Error(page)
	}
	if w := get("&author=" + strings.Repeat("a", 81)); w.Code != 400 {
		t.Error("a long name passed", w.Code)
	}
}
