package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var cyrillic = regexp.MustCompile(`\p{Cyrillic}`)

type texts map[string][]string

func readTexts(t *testing.T) map[string]texts {
	t.Helper()
	b, err := os.ReadFile("web/lang.js")
	if err != nil {
		t.Fatal(err)
	}
	_, dictionary, _ := bytes.Cut(b, []byte("window.TEXTS = "))
	all := map[string]texts{}
	if err := json.Unmarshal(bytes.TrimSuffix(bytes.TrimSpace(dictionary), []byte(";")), &all); err != nil {
		t.Fatal(err)
	}
	return all
}

func TestTranslationsAreComplete(t *testing.T) {
	all := readTexts(t)
	for group, rows := range all {
		for text, row := range rows {
			if len(row) != 2 || strings.TrimSpace(row[0]) == "" || strings.TrimSpace(row[1]) == "" {
				t.Errorf("%s: %q needs a Ukrainian and an English text", group, text)
				continue
			}
			for _, v := range row {
				if strings.Count(v, "{}") != strings.Count(text, "{}") {
					t.Errorf("%s: %q has another number of {}", group, v)
				}
			}
			if strings.ContainsAny(row[0], "ыэъёЫЭЪЁ") {
				t.Errorf("%s: %q is not Ukrainian", group, row[0])
			}
			if cyrillic.MatchString(row[1]) {
				t.Errorf("%s: %q is not English", group, row[1])
			}
		}
	}

	// The interface: every text stands in double quotes. Two are names of languages, two join amounts of money.
	plain := map[string]bool{"Українська": true, "Русский": true, " и ": true, " і ": true}
	code, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, quoted := range regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"`).FindAllString(string(code), -1) {
		text, err := strconv.Unquote(quoted)
		if err != nil || !cyrillic.MatchString(text) || plain[text] {
			continue
		}
		if all["interface"][text] == nil {
			t.Errorf("web/app.js: no translation of %q", text)
		}
	}

	// Messages of the checks. The command line stays in Russian.
	skip := map[string]bool{}
	for _, text := range []string{
		"Магазин", " и ", " і ", // has its own place in the interface, join amounts of money
		"web/lang.js: нет таблицы переводов", moneyRx.String(), russianRx.String(),
		"название", "ГРН.", "ГРН", "вналичии", "внаявності", "нетвналичии", "немаєвнаявності", "предзаказ",
		"нет", "немає", "подзаказ", "підзамовлення", // words of a feed
		"неверная сумма", "валюта", "формат цены", "цифры", "некорректная дата RFC3339", // become another message
		"лишний объект в хранилище", "содержимое отчёта не соответствует запуску",
	} {
		skip[text] = true
	}
	verb := regexp.MustCompile(`%[a-z]`)
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if name == "main.go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			literal, ok := n.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(literal.Value)
			if err != nil || !cyrillic.MatchString(text) || skip[text] {
				return true
			}
			// Texts of a client report may come from the panel as well.
			if name == "report_pdf.go" || name == "phrases.go" {
				if all["report"][text] == nil && all["interface"][text] == nil && all["messages"][text] == nil {
					t.Errorf("%s: no translation of %q", name, text)
				}
				return true
			}
			text = verb.ReplaceAllString(text, "{}")
			if all["messages"][text] == nil && all["messages"][text+"{}"] == nil {
				t.Errorf("%s: no translation of %q", name, text)
			}
			return true
		})
	}

	// The demo shop.
	feed, err := os.Open("fixtures/feed.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer feed.Close()
	rows, err := csv.NewReader(feed).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	demoTexts := []string{}
	for _, row := range rows[1:] {
		demoTexts = append(demoTexts, row...)
	}
	for _, page := range demo().Pages {
		demoTexts = append(demoTexts, page.Note)
	}
	for _, text := range demoTexts {
		if cyrillic.MatchString(text) && all["demo"][text] == nil {
			t.Errorf("fixtures: no translation of %q", text)
		}
	}
}

func TestHTMLCopyKeepsTheLanguage(t *testing.T) {
	s := demo()
	r := audit(context.Background(), begin(s), s, nil, nil)
	for language, want := range map[string]string{"": "uk", "uk": "uk", "en": "en", "ru": "ru"} {
		r.Language = language
		var out bytes.Buffer
		if err := export(&out, r, "html"); err != nil {
			t.Fatal(err)
		}
		page := out.String()
		if !strings.Contains(page, `<html lang="`+want+`">`) {
			t.Errorf("language %q: the copy does not open in %q", language, want)
		}
		if !strings.Contains(page, "window.TEXTS = {") || strings.Contains(page, `src="/`) {
			t.Errorf("language %q: the copy needs files of the server", language)
		}
	}
}
