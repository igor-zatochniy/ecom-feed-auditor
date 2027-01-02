package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Google feeds allow minute precision and compact UTC offsets. Normalize
// only these two forms, then use the same strict date and offset checks.
func saleTime(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if len(v) > 16 && (v[16] == '+' || v[16] == '-' || v[16] == 'Z') {
		v = v[:16] + ":00" + v[16:]
	}
	if n := len(v); n >= 24 && (v[n-5] == '+' || v[n-5] == '-') {
		v = v[:n-2] + ":" + v[n-2:]
	}
	return timestamp(v)
}

func interval(v string) (time.Time, time.Time, bool) {
	a, b, found := strings.Cut(v, "/")
	start, x := saleTime(a)
	end, y := saleTime(b)
	return start, end, found && x == nil && y == nil && end.After(start)
}
func effective(o Offer, t time.Time) *int64 {
	if o.Sale == nil {
		return o.Base
	}
	if o.Interval == "" {
		return o.Sale
	}
	a, b, ok := interval(o.Interval)
	if !ok {
		return nil
	}
	if !t.Before(a) && t.Before(b) {
		return o.Sale
	}
	return o.Base
}

var advice = map[string][4]string{
	"ID_DUP":            {"ID повторяется", "Каталог", "P1", "Разделите записи или устраните повтор. Сохраните стабильный ID каждого предложения."},
	"SKU_REVIEW":        {"Общий SKU у разных ID", "Каталог", "P3", "Сверьте упаковку, набор и смысл SKU в этом источнике."},
	"FIELD_INVALID":     {"Ошибка в полях фида", "Интеграция", "P1", "Исправьте исходные значения или привязку колонок. Загрузите фид заново."},
	"GTIN_REVIEW":       {"Не указан GTIN", "Каталог", "P3", "Уточните, присвоен ли код этой упаковке. Не создавайте произвольный GTIN."},
	"GTIN_INVALID":      {"Некорректный GTIN", "Каталог", "P2", "Проверьте длину, ведущие нули и контрольную цифру по данным производителя."},
	"MPN_REVIEW":        {"Нет GTIN и MPN", "Каталог", "P3", "Уточните у производителя, есть ли у этой упаковки штрихкод или артикул. Не придумывайте код."},
	"PAGE_GONE":         {"Страница удалена", "Витрина", "P1", "Повторно откройте URL после выгрузки. Проверьте замену адреса или снятие товара."},
	"PAGE_UNKNOWN":      {"Страница не проверена", "Витрина", "P2", "Проверьте доступ, лимиты и снимок. Не считайте страницу удалённой."},
	"VARIANT_WRONG":     {"Открыт другой вариант", "Витрина", "P1", "Проверьте, сохраняется ли параметр варианта при переходах. В чистой сессии должен открыться SKU из фида."},
	"VARIANT_UNKNOWN":   {"Вариант не определён", "Витрина", "P2", "Проверьте активный вариант в основном блоке покупки и готовность шаблона."},
	"MARKET_DIFF":       {"Другой рынок", "Витрина", "P1", "Проверьте регион доставки и перенаправления для целевого рынка."},
	"LANG_REVIEW":       {"Отличается язык", "SEO", "P3", "Сверьте язык страницы с целевой локалью и настройками ссылок."},
	"CONTEXT_UNKNOWN":   {"Нет данных о регионе или партии", "Витрина", "P2", "Подтвердите доступность для заданного региона, упаковки и минимальной партии."},
	"PRICE_DIFF":        {"Цена отличается", "Ценообразование", "P1", "Сверьте прайс, срок акции, кеш витрины и время экспорта. Повторите проверку того же варианта."},
	"PRICE_UNKNOWN":     {"Цена не определена", "Витрина", "P2", "Уточните публичную цену и валюту в активной форме покупки."},
	"CURRENCY_DIFF":     {"Валюта отличается", "Интеграция", "P1", "Проверьте целевую валюту, регион и правила конвертации. Суммы не сопоставлялись."},
	"STOCK_DIFF":        {"Наличие отличается", "Склад", "P1", "Сверьте остаток и возможность заказа выбранного варианта с доставкой в этот регион."},
	"STOCK_UNKNOWN":     {"Наличие не определено", "Витрина", "P2", "Проверьте статус кнопки и доступность для выбранного региона."},
	"BRAND_DIFF":        {"Бренд отличается", "Каталог", "P2", "Проверьте производителя и варианты написания названия."},
	"SCHEMA_PRICE_DIFF": {"Цена в JSON-LD отличается", "SEO", "P2", "Синхронизируйте публичную цену и разметку Offer для активного SKU."},
	"SCHEMA_STOCK_DIFF": {"Наличие в JSON-LD отличается", "SEO", "P2", "Обновите availability связанного Offer."},
	"SCHEMA_REVIEW":     {"Проверьте разметку Offer", "SEO", "P3", "Проверьте связь Product и Offer, валюту и единственность предложения."},
	"IMAGE_GONE":        {"Изображение удалено", "Контент", "P2", "Обновите URL основного фото и проверьте повторно."},
	"IMAGE_UNKNOWN":     {"Фото не проверено", "Контент", "P3", "Проверьте доступность хоста, формат файла и разрешения."},
	"NOINDEX":           {"Страница закрыта от индексации", "SEO", "P3", "Сверьте noindex со стратегией индексации вариантов."},

	"SCHEMA_PRICE_CONFLICT": {"Две цены одного варианта", "SEO", "P2", "Оставьте в разметке один источник цены или выводите в обоих блоках цену выбранного варианта"},
}

func (r *Result) add(code, state, a, b string) {
	d := advice[code]
	r.Findings = append(r.Findings, Finding{Rule: code, Outcome: state, Title: d[0], Owner: d[1], Priority: d[2], Action: d[3], Expected: a, Actual: b})
	r.Checks[code] = state
}
func (r *Result) pass(codes ...string) {
	for _, code := range codes {
		r.Checks[code] = "PASS"
	}
}
func (r *Result) compare(p Page, c Config, uniqueGTIN bool) {
	o := r.Offer
	p = cleanPage(p)
	r.Page = &p
	if p.Observed != "" && c.At == "" {
		if t, e := timestamp(p.Observed); e == nil {
			r.ComparisonAt = p.Observed
			if r.Price != nil {
				r.Price = effective(o, t)
			}
		}
	}
	switch {
	case p.ImageStatus == 404 || p.ImageStatus == 410:
		r.add("IMAGE_GONE", "FAIL", o.Image, fmt.Sprint("HTTP ", p.ImageStatus))
	case p.ImageNote != "" || p.ImageStatus >= 400:
		r.add("IMAGE_UNKNOWN", "UNKNOWN", o.Image, fmt.Sprintf("%d %s", p.ImageStatus, p.ImageNote))
	case p.ImageStatus == 200:
		r.pass("IMAGE_GONE", "IMAGE_UNKNOWN")
	}
	switch {
	case p.Status == 404 || p.Status == 410:
		r.add("PAGE_GONE", "FAIL", "HTTP 200", fmt.Sprint("HTTP ", p.Status))
		return
	case p.Status != 200:
		actual := "Нет снимка"
		if p.Status != 0 {
			actual = fmt.Sprint("HTTP ", p.Status)
		}
		if p.Note != "" {
			actual = p.Note
		}
		r.add("PAGE_UNKNOWN", "UNKNOWN", "Доступная страница", actual)
		return
	}
	r.pass("PAGE_GONE", "PAGE_UNKNOWN")
	if p.NoIndex {
		r.add("NOINDEX", "REVIEW", "Индексируемая страница", "noindex")
	} else if p.NoIndexKnown {
		r.pass("NOINDEX")
	}
	if p.Locale != "" && !strings.EqualFold(strings.Split(p.Locale, "-")[0], strings.Split(c.Locale, "-")[0]) {
		r.add("LANG_REVIEW", "REVIEW", c.Locale, p.Locale)
	} else if p.Locale != "" {
		r.pass("LANG_REVIEW")
	}
	if p.Unready {
		r.Variant = "unknown"
		msg := p.Note
		if msg == "" {
			msg = "Блок покупки не готов"
		}
		r.add("VARIANT_UNKNOWN", "UNKNOWN", o.SKU, msg)
		return
	}
	if p.Market != "" && !strings.EqualFold(c.Market, p.Market) {
		r.add("MARKET_DIFF", "FAIL", c.Market, p.Market)
		return
	}
	if p.Market != "" {
		r.pass("MARKET_DIFF")
	}
	if p.RegionRequired || p.MinQty > 1 || p.Market == "" && !p.standard() {
		r.add("CONTEXT_UNKNOWN", "UNKNOWN", "Подтверждённый рынок, одна упаковка", fmt.Sprintf("Рынок %s, выбор региона %t, мин. %d", p.Market, p.RegionRequired, p.MinQty))
		return
	}
	if p.Market != "" {
		r.pass("CONTEXT_UNKNOWN")
	}
	if p.SKU == "" && len(p.Candidates) == 1 {
		p.SKU = p.Candidates[0]
		r.Page = &p
	}
	expected, selected := o.SKU, p.SKU
	missingSKU := expected == "" || selected == ""
	bothGTIN := gtinOK(o.GTIN) && gtinOK(p.GTIN)
	sameGTIN := bothGTIN && gtinKey(o.GTIN) == gtinKey(p.GTIN)
	conflict := bothGTIN && !missingSKU && sameGTIN != (expected == selected)
	matchByURL := missingSKU && p.standard() && p.urlMatched
	if p.configurable && !(missingSKU && uniqueGTIN && sameGTIN || !missingSKU && expected == selected) {
		p.Note = "В разметке только общая цена товара с вариантами"
		r.Variant = "unknown"
		r.add("VARIANT_UNKNOWN", "UNKNOWN", expected, p.Note)
		return
	}
	if missingSKU && p.standard() && p.sharedOffers > 1 && !p.variantNamed && !(uniqueGTIN && bothGTIN) {
		p.Note = fmt.Sprintf("Эту страницу используют предложения фида с разными ценами или наличием: %d. Разметка не называет выбранный вариант. Укажите в профиле поле с артикулом", p.sharedOffers)
		r.Variant = "unknown"
		r.add("VARIANT_UNKNOWN", "UNKNOWN", expected, p.Note)
		return
	}
	if missingSKU && bothGTIN {
		if !uniqueGTIN && !(matchByURL && sameGTIN) {
			r.Variant = "ambiguous"
			r.add("VARIANT_UNKNOWN", "UNKNOWN", "Уникальный GTIN упаковки", "Уникальность GTIN не подтверждена в полном фиде")
			return
		}
		expected, selected = gtinKey(o.GTIN), gtinKey(p.GTIN)
		missingSKU = false
	}
	if len(p.Candidates) > 1 || len(p.Candidates) == 1 && p.Candidates[0] != p.SKU || missingSKU && !matchByURL || conflict {
		r.Variant = "unknown"
		msg := p.Note
		if len(p.Candidates) > 1 || conflict {
			r.Variant = "ambiguous"
			msg = "Противоречивые ключи: " + strings.Join(p.Candidates, ", ")
			if conflict {
				msg = "SKU и GTIN дают разные результаты"
			}
		}
		if msg == "" {
			msg = "Недостаточно данных о выбранном SKU"
		}
		r.add("VARIANT_UNKNOWN", "UNKNOWN", expected, msg)
		return
	}
	r.pass("VARIANT_UNKNOWN")
	if !missingSKU && expected != selected {
		r.Variant = "wrong"
		r.add("VARIANT_WRONG", "FAIL", expected, selected)
		return
	}
	r.Variant = "exact"
	r.pass("VARIANT_WRONG")
	if p.Brand != "" && o.Brand != "" {
		if !strings.EqualFold(p.Brand, o.Brand) {
			r.add("BRAND_DIFF", "REVIEW", o.Brand, p.Brand)
		} else {
			r.pass("BRAND_DIFF")
		}
	}
	if r.Price == nil || o.Currency != c.Currency {
		r.PriceState = "SKIPPED"
	} else if p.PriceNote != "" {
		r.PriceState = "UNKNOWN"
		r.add("PRICE_UNKNOWN", "UNKNOWN", "Однозначная цена и валюта", p.PriceNote)
	} else if p.Currency != "" && p.Currency != o.Currency {
		r.add("CURRENCY_DIFF", "FAIL", c.Currency, fmt.Sprintf("Фид %s · сайт %s", o.Currency, p.Currency))
	} else if p.Price == nil || p.Currency == "" {
		r.PriceState = "UNKNOWN"
		r.add("PRICE_UNKNOWN", "UNKNOWN", "Цена и валюта", "Нет публичной цены или валюты")
	} else {
		r.pass("PRICE_UNKNOWN", "CURRENCY_DIFF")
		// A promotion on a marketplace does not oblige the shop to lower its own price.
		if o.Promo && o.Base != nil && *o.Base == *p.Price {
			r.Price = o.Base
		}
		if *r.Price != *p.Price {
			r.PriceState = "FAIL"
			r.add("PRICE_DIFF", "FAIL", money(*r.Price, o.Currency), money(*p.Price, p.Currency))
		} else {
			r.PriceState = "PASS"
			r.pass("PRICE_DIFF")
		}
	}
	if p.priceConflict != "" {
		r.add("SCHEMA_PRICE_CONFLICT", "FAIL", "Одна цена варианта", p.priceConflict)
	} else if p.standard() && p.Price != nil && p.PriceNote == "" && currencyRx.MatchString(p.Currency) {
		r.pass("SCHEMA_PRICE_CONFLICT")
	}
	ss := stock(p.Stock)
	if o.Stock == "" {
		r.StockState = "SKIPPED"
	} else if ss == "" || p.StockNote != "" {
		r.StockState = "UNKNOWN"
		msg := p.StockNote
		if msg == "" {
			msg = "Не определено"
		}
		r.add("STOCK_UNKNOWN", "UNKNOWN", o.Stock, msg)
	} else {
		r.pass("STOCK_UNKNOWN")
		if ss != o.Stock && !(c.Format == "hotline" && o.Stock == "backorder" && ss == "preorder") {
			r.StockState = "FAIL"
			r.add("STOCK_DIFF", "FAIL", o.Stock, ss)
		} else {
			r.StockState = "PASS"
			r.pass("STOCK_DIFF")
		}
	}
	if p.SchemaNote != "" {
		r.add("SCHEMA_REVIEW", "REVIEW", "Однозначный Offer", p.SchemaNote)
		return
	}
	if p.standard() {
		return
	}
	if p.SchemaPrice != nil && p.Price != nil && p.PriceNote == "" {
		if p.SchemaCurrency != "" && p.Currency != "" && p.SchemaCurrency == p.Currency {
			r.pass("SCHEMA_REVIEW")
			if *p.SchemaPrice != *p.Price {
				r.add("SCHEMA_PRICE_DIFF", "FAIL", money(*p.Price, p.Currency), money(*p.SchemaPrice, p.SchemaCurrency))
			} else {
				r.pass("SCHEMA_PRICE_DIFF")
			}
		} else {
			r.add("SCHEMA_REVIEW", "REVIEW", p.Currency, p.SchemaCurrency)
		}
	}
	if s := stock(p.SchemaStock); s != "" && ss != "" && p.StockNote == "" {
		if s != ss {
			r.add("SCHEMA_STOCK_DIFF", "FAIL", ss, s)
		} else {
			r.pass("SCHEMA_STOCK_DIFF")
		}
	}
}
func begin(s *Snapshot) Head {
	return Head{ID: uid(), Snapshot: s.ID, Created: now(), Started: now(), Status: "queued", Config: s.Config, Version: version, Demo: s.Demo, Summary: Summary{Total: len(s.Offers)}}
}
func audit(ctx context.Context, h Head, s *Snapshot, prev *Report, progress func(int)) *Report {
	return newCrawler(ctx, h.Config).audit(h, s, prev, progress)
}

func (w *crawler) audit(h Head, s *Snapshot, prev *Report, progress func(int)) *Report {
	ctx := w.ctx
	out := &Report{Head: h}
	out.Status = "completed"
	c := h.Config
	when := h.Started
	if c.Mode != "web" && s.Created != "" {
		when = s.Created
	}
	if c.At != "" {
		when = c.At
	}
	at, _ := timestamp(when)
	ids := map[string]int{}
	gtins := map[string]int{}
	skus := map[string]map[string]bool{}
	var pages []*feedPage
	if c.Mode == "web" {
		pages = groupFeedPages(s.Offers, at)
	}
	for _, o := range s.Offers {
		ids[o.ID]++
		if k := gtinKey(o.GTIN); k != "" {
			gtins[k]++
		}
		if skus[o.SKU] == nil {
			skus[o.SKU] = map[string]bool{}
		}
		skus[o.SKU][o.ID] = true
	}
	used := 0
	failedIDs := map[string]bool{}
	for i, src := range s.Offers {
		if ctx.Err() != nil {
			out.Status = "cancelled"
			out.Reason = "Проверка остановлена"
			break
		}
		o := cleanOffer(src)
		r := Result{Offer: o, Findings: []Finding{}, Checks: map[string]string{}, Price: effective(o, at), Variant: "skipped", PriceState: "SKIPPED", StockState: "SKIPPED"}
		r.ComparisonAt = when
		uniqueGTIN := c.Kind == "full" && gtins[gtinKey(o.GTIN)] == 1
		if currencyRx.MatchString(o.Currency) && o.Currency != c.Currency {
			r.add("CURRENCY_DIFF", "FAIL", c.Currency, o.Currency)
		} else if c.Mode == "file" && o.Currency == c.Currency {
			r.pass("CURRENCY_DIFF")
		}
		if o.GTIN == "" {
			// Many shops sell goods without a code. One note is enough, and it is not an error of the offer.
			if o.MPN == "" {
				r.add("MPN_REVIEW", "NOTE", "GTIN или MPN производителя", "Не указаны")
				r.Checks["GTIN_REVIEW"] = "NOTE"
			} else {
				r.add("GTIN_REVIEW", "NOTE", "GTIN упаковки", "Не указан")
			}
		} else if !gtinOK(o.GTIN) {
			r.add("GTIN_INVALID", "FAIL", "GTIN с контрольной цифрой", o.GTIN)
		} else {
			r.pass("GTIN_INVALID", "GTIN_REVIEW")
		}
		if o.MPN != "" || gtinOK(o.GTIN) {
			r.pass("MPN_REVIEW")
		}
		if o.SKU != "" && len(skus[o.SKU]) > 1 {
			r.add("SKU_REVIEW", "REVIEW", "Один SKU на ID", o.SKU)
		} else if o.SKU != "" && c.Kind == "full" {
			r.pass("SKU_REVIEW")
		}
		block := false
		if len(o.Invalid) > 0 {
			r.add("FIELD_INVALID", "FAIL", "Корректные поля", strings.Join(o.Invalid, ", "))
			for _, field := range o.Invalid {
				switch field {
				case "image_link", "title":
					// Missing descriptive fields do not invalidate a stable variant.
				case "price", "currency", "sale_price", "sale_interval", "price#2", "price_minor#2", "priceruah#2", "price_promo#2", "promo_price#2", "sale_price#2", "sale_minor#2", "currencyid#2", "currency#2", "sale_price_effective_date#2", "sale_interval#2":
					r.Price = nil
				case "gtin#2", "barcode#2":
					uniqueGTIN = false
				case "availability", "availability#2", "stock#2":
					r.Offer.Stock = ""
				default:
					block = true
				}
			}
		} else {
			r.pass("FIELD_INVALID")
		}
		if o.ID != "" && ids[o.ID] > 1 {
			r.add("ID_DUP", "FAIL", "Уникальный ID", fmt.Sprintf("%s × %d", o.ID, ids[o.ID]))
		} else if !block {
			if c.Kind == "full" {
				r.pass("ID_DUP")
			}
			switch c.Mode {
			case "pages":
				r.compare(s.Pages[o.ID], c, uniqueGTIN)
			case "web":
				if used >= c.Limit {
					out.Status = "partial"
					out.Reason = "Достигнут лимит обхода. Оставшиеся страницы пропущены."
				} else {
					used++
					p := w.observe(src)
					if group := pages[i]; group != nil && group.different {
						p.sharedOffers = group.count
					}
					if ctx.Err() != nil {
						out.Status = "cancelled"
						out.Reason = "Проверка остановлена"
						break
					}
					r.compare(p, c, uniqueGTIN)
				}
			}
		}
		if out.Status == "cancelled" {
			break
		}
		z := &out.Summary
		if r.Page != nil && (r.Page.Status == 200 || r.Page.Status == 404 || r.Page.Status == 410) {
			z.Pages++
		}
		if r.Variant == "exact" {
			z.Matched++
		}
		if r.PriceState == "PASS" || r.PriceState == "FAIL" {
			z.Compared++
		}
		if r.StockState == "PASS" || r.StockState == "FAIL" {
			z.Stock++
		}
		if r.PriceState == "FAIL" {
			z.PriceDiff++
		}
		if r.StockState == "FAIL" {
			z.StockDiff++
		}
		if r.Checks["PAGE_GONE"] == "FAIL" {
			z.Gone++
		}
		severity := map[string]bool{}
		for _, f := range r.Findings {
			severity[f.Outcome] = true
			if f.Outcome == "NOTE" {
				z.Notes++
			} else {
				z.Issues++
			}
		}
		switch {
		case severity["FAIL"]:
			z.Failed++
			if o.ID != "" {
				failedIDs[o.ID] = true
			}
		case severity["UNKNOWN"] || c.Mode == "web" && r.Page == nil:
			z.Unknown++
		case severity["REVIEW"]:
			z.Review++
		default:
			z.Clean++
		}
		out.Results = append(out.Results, r)
		out.Done = i + 1
		if progress != nil && (c.Mode == "web" || i%100 == 0) {
			progress(i + 1)
		}
	}
	out.Summary.FailedIDs = len(failedIDs)
	diff(out, prev)
	return out
}
func diff(r, prev *Report) {
	type key struct{ id, rule string }
	pending := map[key]Event{}
	closed := map[key]Event{}
	nowOpen := map[key]bool{}
	passed := map[key]bool{}
	if prev != nil {
		r.Baseline = prev.ID
		for _, v := range prev.Open {
			pending[key{v.ID, v.Rule}] = v
		}
		for _, v := range prev.Closed {
			closed[key{v.ID, v.Rule}] = v
		}
	}
	for _, x := range r.Results {
		id := x.Offer.ID
		for code, state := range x.Checks {
			if state == "PASS" && id != "" && x.Checks["ID_DUP"] != "FAIL" {
				passed[key{id, code}] = true
			}
		}
		for i, f := range x.Findings {
			if f.Outcome == "NOTE" {
				continue
			}
			k := key{id, f.Rule}
			change := "new"
			if _, ok := pending[k]; ok {
				change = "persistent"
			} else if _, ok := closed[k]; ok {
				change = "returned"
			} else if prev == nil && r.HistoryWarning != "" {
				change = "not_compared"
			} else if prev == nil {
				change = "first"
			}
			x.Findings[i].Change = change
			if nowOpen[k] {
				continue
			}
			nowOpen[k] = true
			delete(closed, k)
			v := Event{id, f.Rule, change}
			r.Open = append(r.Open, v)
			r.Events = append(r.Events, v)
		}
	}
	for k, v := range pending {
		if !nowOpen[k] {
			v.Change = "unconfirmed"
			if passed[k] && r.Status == "completed" {
				v.Change = "fixed"
				closed[k] = v
			} else {
				r.Open = append(r.Open, v)
			}
			r.Events = append(r.Events, v)
		}
	}
	for _, v := range closed {
		r.Closed = append(r.Closed, v)
	}
	sort.Slice(r.Events, func(i, j int) bool {
		a, b := r.Events[i], r.Events[j]
		if a.ID == b.ID {
			return a.Rule < b.Rule
		}
		return a.ID < b.ID
	})
}
