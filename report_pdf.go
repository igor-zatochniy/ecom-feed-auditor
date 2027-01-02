package main

import (
	"cmp"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The report for a client: what is wrong, how many products it touches and what
// to do. It names the store and the person who made it.

var (
	reportInk   = pdfColor{0x17, 0x29, 0x29}
	reportBody  = pdfColor{0x3d, 0x4f, 0x51}
	reportMuted = pdfColor{0x62, 0x72, 0x76}
	reportLine  = pdfColor{0xdd, 0xe6, 0xe4}
	reportGreen = pdfColor{0x00, 0x78, 0x61}
	reportSoft  = pdfColor{0xe9, 0xf5, 0xf1}
	reportRed   = pdfColor{0xb5, 0x36, 0x22}
	reportRose  = pdfColor{0xfd, 0xee, 0xea}
)

const (
	reportMargin = 48.0
	reportWidth  = pdfPageWidth - 2*reportMargin
	reportRight  = reportMargin + reportWidth
	reportFoot   = pdfPageHeight - 40
	reportEnd    = reportFoot - 26 // nothing but the foot goes below

	// A longer list belongs in the CSV table, where it can be filtered.
	listedErrors = 300
	listedOthers = 40
)

// issueGroup is one rule with all products that it touches.
type issueGroup struct {
	Finding
	rows []groupRow
}
type groupRow struct {
	Result
	found Finding
}

func isNote(f Finding) bool {
	// Reports before 1.8.0 count a missing code as an issue of every product.
	return f.Outcome == "NOTE" || f.Rule == "GTIN_REVIEW" || f.Rule == "MPN_REVIEW"
}

// What the buyer notices first. The panel keeps the same order in web/app.js.
var buyerSees = []string{"PRICE_DIFF", "VARIANT_WRONG", "STOCK_DIFF", "CURRENCY_DIFF", "MARKET_DIFF", "PAGE_GONE"}

// groupIssues puts the critical ones first and, among equals, the widest.
func groupIssues(r *Report, outcome string) []issueGroup {
	places := map[string]int{}
	var list []issueGroup
	for _, x := range r.Results {
		for _, f := range x.Findings {
			kind := f.Outcome
			if isNote(f) {
				kind = "NOTE"
			}
			if kind != outcome {
				continue
			}
			place, known := places[f.Rule]
			if !known {
				place = len(list)
				places[f.Rule] = place
				list = append(list, issueGroup{Finding: f})
			}
			list[place].rows = append(list[place].rows, groupRow{x, f})
		}
	}
	slices.SortStableFunc(list, func(a, b issueGroup) int {
		return cmp.Or(strings.Compare(a.Priority, b.Priority), noticed(a.Rule)-noticed(b.Rule), len(b.rows)-len(a.rows))
	})
	return list
}

func noticed(rule string) int {
	if i := slices.Index(buyerSees, rule); i >= 0 {
		return i
	}
	return len(buyerSees)
}

type reportSheet struct {
	*pdfPage
	*phrases
	report *Report
	pages  []*pdfPage
	y      float64
	made   time.Time
}

func clientReport(r *Report) ([]byte, error) {
	language := r.Language
	if language == "" {
		language = "uk"
	}
	words, err := speak(language, r.Demo)
	if err != nil {
		return nil, err
	}
	made, err := timestamp(r.Started)
	if err != nil {
		return nil, fmt.Errorf("в отчёте нет даты запуска")
	}
	s := &reportSheet{phrases: words, report: r, made: made}
	s.next()
	s.head()
	s.figures()
	errors := groupIssues(r, "FAIL")
	s.plan(errors)
	s.coverage()
	for _, p := range errors {
		s.list(p, listedErrors)
	}
	s.section(s.t("Не удалось проверить"), s.t("Это не ошибки магазина. По этим товарам не хватило данных, и вывод по ним сделать нельзя."), groupIssues(r, "UNKNOWN"))
	s.section(s.t("Стоит посмотреть самим"), s.t("Здесь решает человек: для одних магазинов это норма, для других ошибка."), groupIssues(r, "REVIEW"))
	s.notes()
	s.contact()
	for i := range s.pages {
		s.foot(i)
	}
	title := s.t("Проверка товарного фида") + ": " + s.store()
	return pdfDocument(s.pages, title, r.Author, language, made), nil
}

func (s *reportSheet) store() string {
	return cmp.Or(reportFonts().strong.printable(cmp.Or(s.report.Store, s.report.Config.Source)), s.t("Магазин"))
}

func (s *reportSheet) next() {
	s.pdfPage = &pdfPage{}
	s.pages = append(s.pages, s.pdfPage)
	s.y = 52
	if len(s.pages) > 1 {
		fonts := reportFonts()
		date := s.date(s.made)
		s.text(fonts.text, 9.5, reportMuted, reportMargin, s.y, fonts.text.fit(s.store(), 9.5, reportWidth-140))
		s.textRight(fonts.text, 9.5, reportMuted, reportRight, s.y, date)
		s.box(reportLine, reportMargin, s.y+9, reportWidth, 0.75)
		s.y += 40
	}
}

// room starts a page when the next block does not fit on this one.
func (s *reportSheet) room(height float64) bool {
	if s.y+height <= reportEnd {
		return false
	}
	s.next()
	return true
}

// say writes a paragraph. The y is the line of its first row.
func (s *reportSheet) say(font *pdfFont, size float64, color pdfColor, x, width, step float64, text string) {
	for _, line := range font.wrap(font.printable(text), size, width) {
		s.text(font, size, color, x, s.y, line)
		s.y += step
	}
}

func (s *reportSheet) head() {
	fonts := reportFonts()
	s.text(fonts.text, 11, reportGreen, reportMargin, s.y, s.t("Проверка товарного фида"))
	s.textRight(fonts.text, 11, reportMuted, reportRight, s.y, s.date(s.made))
	s.y += 38
	s.say(fonts.strong, 27, reportInk, reportMargin, reportWidth, 32, s.store())
	s.y -= 8
	if author := fonts.text.printable(s.report.Author); author != "" {
		s.say(fonts.text, 11, reportBody, reportMargin, reportWidth, 16, s.t("Подготовил: {}", author))
	}
	s.y += 10
}

// figures are the four numbers that answer whether there is a problem at all.
func (s *reportSheet) figures() {
	fonts, r := reportFonts(), s.report
	failed := 0
	prices, stocks := 0, 0
	for _, x := range r.Results {
		if slices.ContainsFunc(x.Findings, func(f Finding) bool { return f.Outcome == "FAIL" }) {
			failed++
		}
		if x.PriceState == "FAIL" {
			prices++
		}
		if x.StockState == "FAIL" {
			stocks++
		}
	}
	type figure struct {
		n     int
		label string
		bad   bool
	}
	cards := []figure{{len(r.Results), s.t("Товаров проверено"), false}, {failed, s.t("С ошибками"), failed > 0}}
	if r.Config.Mode != "file" {
		cards = append(cards, figure{prices, s.t("Цена отличается"), prices > 0}, figure{stocks, s.t("Наличие отличается"), stocks > 0})
	}
	const gap, height = 10.0, 86.0
	width := (reportWidth - gap*float64(len(cards)-1)) / float64(len(cards))
	for i, card := range cards {
		x, back, ink := reportMargin+float64(i)*(width+gap), reportSoft, reportInk
		if card.bad {
			back, ink = reportRose, reportRed
		}
		s.roundBox(back, x, s.y, width, height, 8)
		s.text(fonts.strong, 27, ink, x+14, s.y+38, s.number(card.n))
		for line, label := range fonts.text.wrap(card.label, 10, width-20) {
			s.text(fonts.text, 10, reportBody, x+14, s.y+57+float64(line)*13, label)
		}
	}
	s.y += height + 20
	if left := r.Summary.Total - len(r.Results); left > 0 {
		s.say(fonts.text, 10.5, reportBody, reportMargin, reportWidth, 15, s.t("Проверка остановилась раньше конца фида. Не проверено: {}.", s.count(left, "товар|товара|товаров")))
		s.y += 4
	}
	s.y += 14
}

// plan is the page that the client reads first: every error and its remedy.
func (s *reportSheet) plan(errors []issueGroup) {
	fonts := reportFonts()
	s.text(fonts.strong, 16, reportInk, reportMargin, s.y, s.t("Что исправить"))
	s.y += 18
	if len(errors) == 0 {
		s.y += 4
		s.say(fonts.text, 11, reportBody, reportMargin, reportWidth, 16, s.t("В рамках выполненных проверок ошибок нет."))
		s.y += 14
		return
	}
	const column = 56.0
	width := reportWidth - column - 100
	for _, p := range errors {
		action := fonts.text.wrap(strings.TrimSuffix(fonts.text.printable(s.said(p.Action)), ".")+".", 10.5, width)
		s.room(32 + float64(len(action))*14.5)
		s.box(reportLine, reportMargin, s.y, reportWidth, 0.75)
		s.y += 21
		s.text(fonts.strong, 17, reportRed, reportMargin, s.y+1, s.number(len(p.rows)))
		s.text(fonts.strong, 12, reportInk, reportMargin+column, s.y, fonts.strong.fit(s.said(p.Title), 12, width))
		s.textRight(fonts.text, 10, reportMuted, reportRight, s.y, s.said(p.Owner))
		s.y += 15.5
		for _, line := range action {
			s.text(fonts.text, 10.5, reportBody, reportMargin+column, s.y, line)
			s.y += 14.5
		}
		s.y -= 4
	}
	s.box(reportLine, reportMargin, s.y, reportWidth, 0.75)
	s.y += 18
	note := s.t("Слева число товаров, справа отдел. Первыми стоят ошибки, которые заметит покупатель.")
	if s.report.Config.Channel == "Google" && slices.ContainsFunc(errors, func(p issueGroup) bool { return strings.Contains(p.Rule, "PRICE") }) {
		note += " " + s.t("Google сверяет цену в фиде с ценой на странице и в разметке. Если они расходятся, он может отклонить товар.")
	}
	s.room(40)
	s.say(fonts.text, 9.5, reportMuted, reportMargin, reportWidth, 13.5, note)
	s.y += 20
}

// coverage says what the numbers above rest on.
func (s *reportSheet) coverage() {
	fonts, z, total := reportFonts(), s.report.Summary, len(s.report.Results)
	remarks := []string{s.t("Отчёт показывает состояние на день проверки. В фид и на сайт изменения не вносились.")}
	if s.report.Config.Mode == "file" {
		remarks = append([]string{s.t("Проверен только файл. Страницы магазина не открывались, поэтому цены и наличие с сайтом не сверены.")}, remarks...)
	} else if slices.ContainsFunc(s.report.Results, func(x Result) bool { return x.Page != nil && x.Page.standard() }) {
		remarks = append(remarks, s.t("Цена страницы взята из разметки, которую читают поисковые системы. Совпадение не доказывает, что покупатель видит ту же цену."))
	}
	var lines []string
	for _, remark := range remarks {
		lines = append(lines, fonts.text.wrap(remark, 10, reportWidth)...)
	}
	rows := []struct {
		name string
		n    int
	}{{s.t("Страница ответила"), z.Pages}, {s.t("Вариант товара подтверждён"), z.Matched}, {s.t("Цена сверена"), z.Compared}, {s.t("Наличие сверено"), z.Stock}}
	if s.report.Config.Mode == "file" {
		rows = nil
	}
	s.room(30 + float64(len(rows))*20 + float64(len(lines))*14)
	s.text(fonts.strong, 16, reportInk, reportMargin, s.y, s.t("Что проверено"))
	s.y += 24
	for _, row := range rows {
		const bar, from = 200.0, 200.0
		s.text(fonts.text, 10.5, reportBody, reportMargin, s.y, row.name)
		s.roundBox(reportLine, reportMargin+from, s.y-7, bar, 6, 3)
		if total > 0 && row.n > 0 {
			s.roundBox(reportGreen, reportMargin+from, s.y-7, max(6, bar*float64(row.n)/float64(total)), 6, 3)
		}
		s.textRight(fonts.text, 10.5, reportBody, reportRight, s.y, s.t("{} из {}", s.number(row.n), s.number(total)))
		s.y += 20
	}
	if len(rows) > 0 {
		s.y += 4
	}
	for _, line := range lines {
		s.text(fonts.text, 10, reportMuted, reportMargin, s.y, line)
		s.y += 14
	}
	s.y += 26
}

// section groups what is not an error.
func (s *reportSheet) section(title, about string, list []issueGroup) {
	if len(list) == 0 {
		return
	}
	fonts := reportFonts()
	lines := fonts.text.wrap(about, 10.5, reportWidth)
	s.room(140 + float64(len(lines))*14.5)
	s.text(fonts.strong, 20, reportInk, reportMargin, s.y+4, title)
	s.y += 24
	for _, line := range lines {
		s.text(fonts.text, 10.5, reportBody, reportMargin, s.y, line)
		s.y += 14.5
	}
	s.y += 16
	for _, p := range list {
		s.list(p, listedOthers)
	}
}

// column is a part of a table. The cell returns its lines.
type column struct {
	name  string
	x     float64
	width float64
	right bool
	cell  func(groupRow) (lines []string, color pdfColor)
}

func (s *reportSheet) list(p issueGroup, limit int) {
	fonts := reportFonts()
	heading := func(more bool) {
		title := s.said(p.Title)
		if more {
			s.text(fonts.strong, 11, reportBody, reportMargin, s.y, title)
			s.y += 16
			return
		}
		s.text(fonts.strong, 14, reportInk, reportMargin, s.y, fonts.strong.fit(title, 14, reportWidth-110))
		s.textRight(fonts.text, 10.5, reportMuted, reportRight, s.y, s.count(len(p.rows), "товар|товара|товаров"))
		s.y += 18
	}
	columns, same := s.columns(p)
	head := func() {
		for _, c := range columns {
			name := fonts.text.fit(c.name, 9, c.width)
			if c.right {
				s.textRight(fonts.text, 9, reportMuted, c.x+c.width, s.y, name)
			} else {
				s.text(fonts.text, 9, reportMuted, c.x, s.y, name)
			}
		}
		s.y += 7
	}
	s.room(110)
	heading(false)
	if same != "" {
		s.say(fonts.text, 10.5, reportBody, reportMargin, reportWidth, 14.5, s.t("Должно быть: {}", same))
	}
	if p.Outcome != "FAIL" {
		s.say(fonts.text, 10.5, reportBody, reportMargin, reportWidth, 14.5, s.said(p.Action))
	}
	s.y += 6
	head()
	for i, row := range p.rows {
		if i == limit {
			s.room(20)
			s.box(reportLine, reportMargin, s.y, reportWidth, 0.75)
			s.y += 17
			s.text(fonts.text, 10, reportMuted, reportMargin, s.y, s.t("И ещё {}. Полный список есть в таблице CSV.", s.count(len(p.rows)-limit, "товар|товара|товаров")))
			s.y += 12
			break
		}
		cells, colors, tall := make([][]string, len(columns)), make([]pdfColor, len(columns)), 1
		for n, c := range columns {
			cells[n], colors[n] = c.cell(row)
			tall = max(tall, len(cells[n]))
		}
		height := float64(tall)*13 + 11
		if s.room(height) {
			heading(true)
			head()
		}
		s.box(reportLine, reportMargin, s.y, reportWidth, 0.75)
		for n, c := range columns {
			for at, line := range cells[n] {
				font, size, color := fonts.text, 10.5, colors[n]
				if n == 0 && at == len(cells[n])-1 {
					size, color = 9, reportMuted
				} else if n == 0 {
					font = fonts.strong
				}
				y := s.y + 16 + float64(at)*13
				if c.right {
					s.textRight(font, size, color, c.x+c.width, y, line)
				} else {
					s.text(font, size, color, c.x, y, line)
				}
			}
		}
		if link := row.Offer.Link; strings.HasPrefix(link, "https://") || strings.HasPrefix(link, "http://") {
			s.link(link, columns[0].x, s.y+4, columns[0].width, height-6)
		}
		s.y += height
	}
	s.box(reportLine, reportMargin, s.y, reportWidth, 0.75)
	s.y += 40
}

var longAmountRx = regexp.MustCompile(`\d{4,}[.,]\d\d [A-Z]{3}`)

// grouped writes 1374,00 UAH as 1 374,00 UAH, like the amounts in the price table.
func (s *reportSheet) grouped(text string) string {
	return longAmountRx.ReplaceAllStringFunc(text, func(amount string) string {
		end := strings.IndexAny(amount, ".,")
		n, err := strconv.Atoi(amount[:end])
		if err != nil {
			return amount
		}
		return s.number(n) + amount[end:]
	})
}

var stockWords = map[string]string{"in_stock": "В наличии", "out_of_stock": "Нет в наличии", "preorder": "Предзаказ", "backorder": "Под заказ"}

// columns choose the table for a rule. The second result is the expected value
// when all rows share it and it needs no column.
func (s *reportSheet) columns(p issueGroup) ([]column, string) {
	fonts := reportFonts()
	product := func(width float64) column {
		return column{s.t("Товар"), reportMargin, width, false, func(row groupRow) ([]string, pdfColor) {
			name := fonts.strong.printable(s.named(row.Offer.Title))
			code := fonts.text.printable(row.Offer.ID)
			if sku := row.Offer.SKU; sku != "" && sku != row.Offer.ID {
				code = strings.TrimPrefix(code+" · SKU "+fonts.text.printable(sku), " · ")
			}
			lines := fonts.strong.wrap(cmp.Or(name, s.t("Без названия")), 10.5, width-12)
			if len(lines) > 2 {
				lines = []string{lines[0], fonts.strong.fit(strings.Join(lines[1:], " "), 10.5, width-12)}
			}
			return append(lines, fonts.text.fit(cmp.Or(code, s.t("Строка {}", s.number(row.Offer.Row))), 9, width-12)), reportInk
		}}
	}
	if p.Rule == "PRICE_DIFF" {
		amount := func(name string, x float64, color pdfColor, value func(groupRow) *int64) column {
			return column{name, x, 82, true, func(row groupRow) ([]string, pdfColor) {
				if v := value(row); v != nil {
					return []string{s.money(*v)}, color
				}
				return []string{"–"}, color
			}}
		}
		return []column{
			product(reportWidth - 260),
			amount(s.t("В фиде, {}", p.rows[0].Offer.Currency), reportRight-260, reportInk, func(row groupRow) *int64 { return row.Price }),
			amount(s.t("На странице, {}", p.rows[0].Offer.Currency), reportRight-168, reportInk, func(row groupRow) *int64 {
				if row.Page == nil {
					return nil
				}
				return row.Page.Price
			}),
			{s.t("Разница"), reportRight - 76, 76, true, func(row groupRow) ([]string, pdfColor) {
				if row.Price == nil || row.Page == nil || row.Page.Price == nil || *row.Price == 0 {
					return []string{"–"}, reportRed
				}
				change := *row.Page.Price - *row.Price
				sign, size := "+", change
				if change < 0 {
					sign, size = "−", -change
				}
				share := strings.Replace(fmt.Sprintf("%.1f%%", float64(size)*100/float64(*row.Price)), ".", s.money(0)[1:2], 1)
				return []string{sign + s.money(size), sign + share}, reportRed
			}},
		}, ""
	}
	value := func(name string, x, width float64, color pdfColor, text func(Finding) string) column {
		return column{name, x, width, false, func(row groupRow) ([]string, pdfColor) {
			v := text(row.found)
			if word := stockWords[v]; word != "" {
				v = s.t(word)
			} else {
				v = s.grouped(s.said(v))
			}
			lines := fonts.text.wrap(cmp.Or(fonts.text.printable(v), "–"), 10.5, width)
			if len(lines) > 4 {
				lines = append(lines[:3], fonts.text.fit(strings.Join(lines[3:], " "), 10.5, width))
			}
			return lines, color
		}}
	}
	expected := func(f Finding) string { return f.Expected }
	actual := func(f Finding) string { return f.Actual }
	ink := reportInk
	if p.Outcome == "FAIL" {
		ink = reportRed
	}
	if p.Rule == "STOCK_DIFF" || p.Rule == "BRAND_DIFF" {
		return []column{
			product(reportWidth - 250),
			value(s.t("В фиде"), reportRight-250, 115, reportInk, expected),
			value(s.t("На странице"), reportRight-125, 125, ink, actual),
		}, ""
	}
	same := p.rows[0].found.Expected
	if slices.ContainsFunc(p.rows, func(row groupRow) bool { return row.found.Expected != same }) {
		return []column{
			product(reportWidth - 290),
			value(s.t("Должно быть"), reportRight-290, 120, reportInk, expected),
			value(s.t("Найдено"), reportRight-160, 160, ink, actual),
		}, ""
	}
	if same != "" {
		same = s.grouped(s.said(same))
	}
	return []column{product(reportWidth - 235), value(s.t("Найдено"), reportRight-235, 235, ink, actual)}, same
}

// notes take one line per rule: a list of all products without a code helps nobody.
func (s *reportSheet) notes() {
	list := groupIssues(s.report, "NOTE")
	if len(list) == 0 {
		return
	}
	// Both rules may stand on one product in a report of an earlier version.
	if at := slices.IndexFunc(list, func(p issueGroup) bool { return p.Rule == "MPN_REVIEW" }); at >= 0 {
		bare := map[int]bool{}
		for _, row := range list[at].rows {
			bare[row.Offer.Row] = true
		}
		for i := range list {
			if list[i].Rule == "GTIN_REVIEW" {
				list[i].rows = slices.DeleteFunc(list[i].rows, func(row groupRow) bool { return bare[row.Offer.Row] })
			}
		}
		list = slices.DeleteFunc(list, func(p issueGroup) bool { return len(p.rows) == 0 })
	}
	fonts := reportFonts()
	s.room(50 + float64(len(list))*48)
	s.text(fonts.strong, 16, reportInk, reportMargin, s.y, s.t("Примечания"))
	s.y += 22
	for _, p := range list {
		s.text(fonts.strong, 11, reportInk, reportMargin, s.y, s.said(p.Title)+" · "+s.count(len(p.rows), "товар|товара|товаров"))
		s.y += 15
		s.say(fonts.text, 10.5, reportBody, reportMargin, reportWidth, 14.5, s.said(p.Action))
		s.y += 8
	}
	s.y += 16
}

type contactPart struct{ text, address string }

// contactParts finds what a click can open: "t.me/name, name@example.com".
func contactParts(text string) []contactPart {
	var parts []contactPart
	for _, v := range strings.FieldsFunc(text, func(c rune) bool { return strings.ContainsRune(",;|·\n", c) }) {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		part := contactPart{text: v}
		switch name, host, mail := strings.Cut(v, "@"); {
		case strings.ContainsAny(v, " ()"):
		case mail && name != "" && strings.Contains(host, "."):
			part.address = "mailto:" + v
		case mail && name == "" && host != "":
			part.address = "https://t.me/" + host
		case strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://"):
			part.address = v
			part.text = strings.TrimSuffix(v[strings.Index(v, "//")+2:], "/")
		case strings.Contains(v, ".") && !strings.HasPrefix(v, "+"):
			part.address = "https://" + v
		}
		if u, err := url.Parse(part.address); err != nil || u.Scheme != "mailto" && u.Host == "" {
			part.address = ""
		}
		parts = append(parts, part)
	}
	return parts
}

// contacts writes them in a row and returns where the row ends.
func (s *reportSheet) contacts(size float64, color pdfColor, x, y, width float64) float64 {
	fonts := reportFonts()
	end := x + width
	for i, part := range contactParts(s.report.Contact) {
		text := fonts.text.printable(part.text)
		if i > 0 {
			text = "   " + text
		}
		if x+fonts.text.width(text, size) > end {
			break
		}
		from := x
		x = s.text(fonts.text, size, color, x, y, text)
		if part.address != "" {
			s.link(part.address, from, y-size, x-from, size*1.4)
		}
	}
	return x
}

func (s *reportSheet) contact() {
	fonts := reportFonts()
	author := fonts.strong.printable(s.report.Author)
	if author == "" && len(contactParts(s.report.Contact)) == 0 {
		return
	}
	const height = 82.0
	s.room(height)
	s.roundBox(reportSoft, reportMargin, s.y, reportWidth, height, 8)
	s.text(fonts.text, 10.5, reportBody, reportMargin+18, s.y+25, s.t("Вопросы по отчёту"))
	s.text(fonts.strong, 14, reportInk, reportMargin+18, s.y+45, fonts.strong.fit(author, 14, reportWidth-36))
	y := s.y + 64
	if author == "" {
		y = s.y + 47
	}
	s.contacts(11, reportGreen, reportMargin+18, y, reportWidth-36)
	s.y += height
}

func (s *reportSheet) foot(index int) {
	s.pdfPage = s.pages[index]
	fonts := reportFonts()
	s.box(reportLine, reportMargin, reportFoot-15, reportWidth, 0.75)
	x := reportMargin
	if author := fonts.text.printable(s.report.Author); author != "" {
		x = s.text(fonts.text, 9.5, reportBody, x, reportFoot, fonts.text.fit(author, 9.5, 190)) + 12
	}
	s.contacts(9.5, reportMuted, x, reportFoot, reportRight-60-x)
	s.textRight(fonts.text, 9.5, reportMuted, reportRight, reportFoot, fmt.Sprintf("%d / %d", index+1, len(s.pages)))
}
