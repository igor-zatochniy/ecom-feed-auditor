package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed web/* fixtures/feed.csv fixtures/pages.json
var files embed.FS

const demoTime = "2026-12-10T10:00:00Z"

func demo() *Snapshot {
	c := defaults()
	c.Source = "Tea Atelier"
	c.Mode = "pages"
	c.At = demoTime
	b, _ := files.ReadFile("fixtures/feed.csv")
	p, _ := files.ReadFile("fixtures/pages.json")
	s, e := readFeed(b, c)
	if e != nil {
		panic(e)
	}
	s.Pages, e = parsePages(p)
	if e != nil {
		panic(e)
	}
	s.Demo = true
	return s
}
func main() {
	log.SetFlags(0)
	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = args[0]
		args = args[1:]
	}
	f := flag.NewFlagSet(cmd, flag.ExitOnError)
	switch cmd {
	case "serve":
		port := f.Int("port", 8787, "локальный порт")
		data := f.String("data", "feed-data", "хранилище")
		open := f.Bool("open", true, "открыть браузер")
		f.Parse(args)
		addr := "127.0.0.1:" + strconv.Itoa(*port)
		l, e := net.Listen("tcp", addr)
		if e != nil {
			log.Fatal("Порт занят. Откройте уже запущенный аудитор или задайте -port. ", e)
		}
		st, e := openStore(*data, os.Getenv("FEED_AUDITOR_DSN"))
		if e != nil {
			log.Fatal(e)
		}
		app, e := newApp(st)
		if e != nil {
			log.Fatal(e)
		}
		addr = l.Addr().String()
		url := "http://" + addr + "/"
		fmt.Println("Feed Auditor · " + url + "\nCtrl+C · стоп / stop")
		if *open {
			var x *exec.Cmd
			switch runtime.GOOS {
			case "windows":
				x = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
			case "darwin":
				x = exec.Command("open", url)
			default:
				x = exec.Command("xdg-open", url)
			}
			_ = x.Start()
		}
		srv := &http.Server{Handler: app.handler(addr), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
		log.Fatal(srv.Serve(l))
	case "audit", "demo", "showcase":
		feed := f.String("feed", "", "файл CSV, TSV, YML, RSS или Hotline XML")
		pages := f.String("pages", "", "снимки страниц JSON")
		at := f.String("at", "", "время RFC3339")
		profile := f.String("config", "", "профиль JSON")
		format := f.String("format", "json", "json, html, csv, pdf")
		out := f.String("out", "", "файл отчёта")
		lang := f.String("lang", "", "язык отчёта HTML или PDF: uk, en, ru")
		store := f.String("store", "", "название магазина в PDF")
		author := f.String("author", "", "кто подготовил отчёт PDF")
		contact := f.String("contact", "", "контакты в PDF через запятую")
		f.Parse(args)
		if cmd == "showcase" && *format != "pdf" {
			*format = "html"
		}
		if *format != "csv" && *format != "json" && *format != "html" && *format != "pdf" {
			log.Fatal("выберите csv, json, html или pdf")
		}
		if *format == "pdf" && *out == "" {
			log.Fatal("укажите файл для PDF в -out")
		}
		if *lang != "" && *lang != "uk" && *lang != "en" && *lang != "ru" {
			log.Fatal("выберите язык отчёта: uk, en или ru")
		}
		if *out != "" {
			check(checkOutput(*out, *feed, *pages, *profile))
		}
		var s *Snapshot
		var e error
		if cmd == "demo" || cmd == "showcase" {
			s = demo()
			if *at != "" {
				s.Config.At = *at
			}
		} else {
			c := defaults()
			if *profile != "" {
				b, err := os.ReadFile(*profile)
				check(err)
				check(decodeProfile(b, &c))
			}
			if *pages != "" {
				c.Mode = "pages"
			}
			if *at != "" {
				c.At = *at
			}
			b, err := readLocal(*feed)
			check(err)
			s, e = readFeed(b, c)
			check(e)
			if c.Mode == "pages" {
				p, err := readLocal(*pages)
				check(err)
				s.Pages, e = parsePages(p)
				check(e)
			}
		}
		check(s.Config.validate())
		h := begin(s)
		if cmd == "showcase" {
			h.ID = "demo-12"
			h.Snapshot = "demo-feed"
			h.Started = demoTime
			h.Created = demoTime
		}
		report := audit(context.Background(), h, s, nil, nil)
		report.Language, report.Store, report.Author, report.Contact = *lang, *store, *author, *contact
		if *out == "" {
			check(export(os.Stdout, report, *format))
		} else {
			check(exportFile(*out, report, *format))
		}
	default:
		log.Fatal("Команды: serve | audit | demo | showcase. Используйте -help после команды.")
	}
}
func checkOutput(path string, inputs ...string) error {
	dst, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !dst.Mode().IsRegular() {
		return fmt.Errorf("для отчёта выберите обычный файл")
	}
	for _, name := range inputs {
		if name == "" {
			continue
		}
		src, err := os.Stat(name)
		if err != nil {
			return err
		}
		if os.SameFile(src, dst) {
			return fmt.Errorf("файл отчёта совпадает с исходным файлом %q", name)
		}
	}
	return nil
}

// Keep the previous report intact until the complete replacement is closed.
func exportFile(path string, r *Report, format string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".feed-report-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	writeErr := export(tmp, r, format)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func readLocal(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, maxFile+1))
	if len(b) > maxFile {
		return nil, fmt.Errorf("файл больше 32 МиБ")
	}
	return b, e
}
func cell(s string) string {
	t := strings.TrimSpace(s)
	if t != "" && strings.ContainsAny(t[:1], "=+-@") || strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || strings.HasPrefix(s, "\n") {
		return "'" + s
	}
	return s
}
func export(w io.Writer, r *Report, format string) error {
	switch format {
	case "json":
		return json.NewEncoder(w).Encode(r)
	case "csv":
		if _, err := io.WriteString(w, "\uFEFF"); err != nil {
			return err
		}
		c := csv.NewWriter(w)
		c.Comma = ';'
		c.UseCRLF = true
		_ = c.Write(strings.Fields("run_id version source market observed_at comparison_at row offer_id sku url rule outcome priority expected actual owner action change"))
		for _, x := range r.Results {
			for _, f := range x.Findings {
				observed := ""
				if x.Page != nil {
					observed = x.Page.Observed
				}
				at := x.ComparisonAt
				if at == "" {
					at = r.Config.At
					if at == "" {
						at = observed
					}
					if at == "" {
						at = r.Started
					}
				}
				row := []string{r.ID, r.Version, r.Config.Source, r.Config.Market, observed, at, strconv.Itoa(x.Offer.Row), x.Offer.ID, x.Offer.SKU, x.Offer.Link, f.Rule, f.Outcome, f.Priority, f.Expected, f.Actual, f.Owner, f.Action, f.Change}
				for i, v := range row {
					row[i] = cell(v)
				}
				if e := c.Write(row); e != nil {
					return e
				}
			}
		}
		c.Flush()
		return c.Error()
	case "pdf":
		b, err := clientReport(r)
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	case "html":
		body, _ := files.ReadFile("web/index.html")
		css, _ := files.ReadFile("web/style.css")
		js, _ := files.ReadFile("web/app.js")
		texts, _ := files.ReadFile("web/lang.js")
		b, e := json.Marshal(r)
		if e != nil {
			return e
		}
		logo, err := files.ReadFile("web/logo.svg")
		if err != nil {
			return err
		}
		style := string(css)
		for _, font := range []string{"onest-latin.woff2", "onest-cyrillic.woff2"} {
			data, err := files.ReadFile("web/" + font)
			if err != nil {
				return err
			}
			style = strings.ReplaceAll(style, "/"+font, "data:font/woff2;base64,"+base64.StdEncoding.EncodeToString(data))
		}
		license, err := files.ReadFile("web/Onest-OFL.txt")
		if err != nil {
			return err
		}
		html := strings.Replace(string(body), `<link rel="stylesheet" href="/style.css">`, "<style>/*\n"+string(license)+"\n*/\n"+style+"</style>", 1)
		html = strings.Replace(html, `href="/logo.svg"`, `href="data:image/svg+xml;base64,`+base64.StdEncoding.EncodeToString(logo)+`"`, 1)
		html = strings.Replace(html, `<script src="/lang.js"></script>`, "<script>"+string(texts)+"</script>", 1)
		html = strings.Replace(html, `<script src="/app.js"></script>`, "<script>window.REPORT="+string(b)+";\n"+string(js)+"</script>", 1)
		if r.Language != "" {
			html = strings.Replace(html, `<html lang="uk">`, `<html lang="`+r.Language+`">`, 1)
		}
		_, e = io.WriteString(w, html)
		return e
	}
	return fmt.Errorf("выберите csv, json, html или pdf")
}
