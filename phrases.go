package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The code holds Russian texts, web/lang.js has the Ukrainian and the English
// ones. The panel reads that file in the browser, a client report reads it here.
var translations = sync.OnceValues(func() (map[string]map[string][2]string, error) {
	b, err := files.ReadFile("web/lang.js")
	if err != nil {
		return nil, err
	}
	_, table, found := bytes.Cut(b, []byte("window.TEXTS = "))
	all := map[string]map[string][2]string{}
	if !found {
		return nil, fmt.Errorf("web/lang.js: нет таблицы переводов")
	}
	return all, json.Unmarshal(bytes.TrimSuffix(bytes.TrimSpace(table), []byte(";")), &all)
})

type messagePattern struct {
	rx  *regexp.Regexp
	row [2]string
}

type phrases struct {
	lang     string
	demo     bool
	texts    map[string]map[string][2]string
	patterns []messagePattern
}

func speak(lang string, demo bool) (*phrases, error) {
	texts, err := translations()
	if err != nil {
		return nil, err
	}
	p := &phrases{lang: lang, demo: demo, texts: texts}
	var long []string
	for text := range texts["messages"] {
		if strings.Contains(text, "{}") {
			long = append(long, text)
		}
	}
	slices.SortFunc(long, func(a, b string) int { return len(b) - len(a) })
	for _, text := range long {
		parts := strings.Split(text, "{}")
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		p.patterns = append(p.patterns, messagePattern{regexp.MustCompile("(?s)^" + strings.Join(parts, "(.+)") + "$"), texts["messages"][text]})
	}
	return p, nil
}

func (p *phrases) own(row [2]string) string {
	if p.lang == "en" {
		return row[1]
	}
	return row[0]
}

func fill(text string, values ...string) string {
	for _, v := range values {
		text = strings.Replace(text, "{}", v, 1)
	}
	return text
}

// t gives a text of the report or, if it is there already, of the panel.
func (p *phrases) t(text string, values ...string) string {
	if p.lang != "ru" {
		for _, group := range []string{"report", "interface"} {
			if row, found := p.texts[group][text]; found {
				text = p.own(row)
				break
			}
		}
	}
	return fill(text, values...)
}

// count picks the form for a number: "товар|товара|товаров".
func (p *phrases) count(n int, forms string) string {
	form := strings.Split(p.t(forms), "|")
	i := 2
	if p.lang == "en" {
		if n == 1 {
			i = 0
		}
	} else if ten, hundred := n%10, n%100; ten == 1 && hundred != 11 {
		i = 0
	} else if ten >= 2 && ten <= 4 && (hundred < 12 || hundred > 14) {
		i = 1
	}
	return p.number(n) + " " + form[i]
}

var moneyRx = regexp.MustCompile(`^\d+,\d\d [A-Z]{3}( и \d+,\d\d [A-Z]{3})*$`)
var russianRx = regexp.MustCompile(`[А-Яа-яЁё]`)

// said translates a message of a check. Data from the feed stays as it came.
func (p *phrases) said(text string) string {
	if p.lang == "ru" || text == "" {
		return text
	}
	if moneyRx.MatchString(text) {
		if p.lang == "en" {
			return strings.ReplaceAll(strings.ReplaceAll(text, ",", "."), " и ", " and ")
		}
		return strings.ReplaceAll(text, " и ", " і ")
	}
	if !russianRx.MatchString(text) {
		return text
	}
	if row, found := p.texts["messages"][text]; found {
		return p.own(row)
	}
	for _, pattern := range p.patterns {
		if found := pattern.rx.FindStringSubmatch(text); found != nil {
			for i, v := range found[1:] {
				found[i+1] = p.said(v)
			}
			return fill(p.own(pattern.row), found[1:]...)
		}
	}
	return text
}

// named gives a product of the demo shop its name in the language of the report.
func (p *phrases) named(text string) string {
	if row, found := p.texts["demo"][text]; found && p.demo && p.lang != "ru" {
		return p.own(row)
	}
	return text
}

func (p *phrases) number(n int) string {
	digits := strconv.Itoa(n)
	separator := "\u00a0"
	if p.lang == "en" {
		separator = ","
	}
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + separator + digits[i:]
	}
	return digits
}

func (p *phrases) money(v int64) string {
	point := ","
	if p.lang == "en" {
		point = "."
	}
	return p.number(int(v/100)) + fmt.Sprintf("%s%02d", point, v%100)
}

func (p *phrases) date(at time.Time) string {
	months := "января|февраля|марта|апреля|мая|июня|июля|августа|сентября|октября|ноября|декабря"
	return fmt.Sprintf("%d %s %d", at.Day(), strings.Split(p.t(months), "|")[at.Month()-1], at.Year())
}
