package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

const api = "/v1/projects/local/"

type app struct {
	st      *store
	mu      sync.Mutex
	jobs    chan string
	done    chan struct{}
	running map[string]context.CancelFunc
}

func newApp(st *store) (*app, error) {
	a := &app{st: st, jobs: make(chan string, 128), done: make(chan struct{}), running: map[string]context.CancelFunc{}}
	heads, e := st.heads()
	if e != nil {
		return nil, e
	}
	for _, h := range heads {
		if h.Status == "running" || h.Status == "queued" {
			h.Status = "failed"
			h.Reason = "Сервер был остановлен. Можно запустить проверку повторно."
			if e = st.put("audit_runs", h.ID, h); e != nil {
				return nil, e
			}
		}
	}
	if len(heads) == 0 {
		s := demo()
		r := audit(context.Background(), begin(s), s, nil, nil)
		if e = st.put("feed_snapshots", s.ID, s); e != nil {
			return nil, e
		}
		if e = st.put("audit_reports", r.ID, r); e != nil {
			return nil, e
		}
		if e = st.put("audit_runs", r.ID, r.Head); e != nil {
			return nil, e
		}
	}
	go func() {
		defer close(a.done)
		for id := range a.jobs {
			a.work(id)
		}
	}()
	return a, nil
}
func (a *app) work(id string) {
	defer func() { a.mu.Lock(); delete(a.running, id); a.mu.Unlock() }()
	var h Head
	if a.st.get("audit_runs", id, &h) != nil {
		return
	}
	var s Snapshot
	if a.st.get("feed_snapshots", h.Snapshot, &s) != nil {
		h.Status = "failed"
		h.Reason = "Снимок не найден"
		_ = a.st.put("audit_runs", id, h)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.mu.Lock()
	if _, ok := a.running[id]; !ok {
		a.mu.Unlock()
		return
	}
	a.running[id] = cancel
	a.mu.Unlock()
	h.Status = "running"
	h.Started = now()
	_ = a.st.put("audit_runs", id, h)
	prev, err := a.st.previous(h)
	if err != nil {
		h.HistoryWarning = "Предыдущий сопоставимый отчёт не удалось прочитать. Проверка выполнена без сравнения с историей."
	}
	r := audit(ctx, h, &s, prev, func(n int) { h.Done = n; _ = a.st.put("audit_runs", id, h) })
	if e := a.st.put("audit_reports", id, r); e != nil {
		r.Status = "failed"
		r.Reason = "Не удалось сохранить отчёт"
	}
	_ = a.st.put("audit_runs", id, r.Head)
}
func reply(w http.ResponseWriter, n int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(n)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, n int, s string) { reply(w, n, map[string]string{"error": s}) }
func (a *app) handler(host string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	web, _ := fs.Sub(files, "web")
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	mux.HandleFunc("GET /fixtures/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		b, e := files.ReadFile("fixtures/" + name)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename="+name)
		_, _ = w.Write(b)
	})
	mux.HandleFunc("GET "+api+"audits", func(w http.ResponseWriter, r *http.Request) {
		h, e := a.st.heads()
		if e != nil {
			problem(w, 500, "Ошибка истории")
			return
		}
		reply(w, 200, h)
	})
	mux.HandleFunc("POST "+api+"sources/preview", a.importFeed)
	mux.HandleFunc("POST "+api+"snapshots", a.importFeed)
	mux.HandleFunc("POST "+api+"audits", a.start)
	mux.HandleFunc("POST "+api+"audits/{run}/recheck", a.start)
	mux.HandleFunc("POST "+api+"audits/{run}/cancel", a.stop)
	mux.HandleFunc("GET "+api+"audits/{run}", a.report)
	mux.HandleFunc("GET "+api+"audits/{run}/{view}", a.report)
	mux.HandleFunc("GET "+api+"audits/{run}/offers/{offer}", a.report)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'")
		if r.Host != host || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host || r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.Method == "POST" && r.Header.Get("X-Feed-Auditor") != "1" {
			problem(w, 403, "Только локальный доступ")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func upload(r *http.Request, k string) ([]byte, error) {
	f, _, e := r.FormFile(k)
	if e != nil {
		return nil, fmt.Errorf("выберите файл %s", k)
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, maxFile+1))
	if e != nil || len(b) > maxFile {
		return nil, fmt.Errorf("ошибка загрузки или файл больше 32 МиБ")
	}
	return b, nil
}
func (a *app) importFeed(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2*maxFile+(1<<20))
	if e := r.ParseMultipartForm(2*maxFile + 1024); e != nil {
		problem(w, 400, "Ошибка загрузки или превышен лимит")
		return
	}
	defer r.MultipartForm.RemoveAll()
	c := defaults()
	if v := r.FormValue("config"); v != "" {
		if e := decodeProfile([]byte(v), &c); e != nil {
			problem(w, 400, "Неверный профиль")
			return
		}
	}
	b, e := upload(r, "feed")
	if e != nil {
		problem(w, 400, e.Error())
		return
	}
	s, e := readFeed(b, c)
	if strings.HasSuffix(r.URL.Path, "/preview") && s != nil {
		var warning string
		if e != nil {
			warning = e.Error()
		}
		s.Offers = s.Offers[:min(20, len(s.Offers))]
		for i, o := range s.Offers {
			s.Offers[i] = cleanOffer(o)
		}
		reply(w, 200, map[string]any{"preview": s.Offers, "headers": s.Headers, "format": s.Config.Format, "encoding": s.Config.Encoding, "warning": warning})
		return
	}
	if e != nil {
		problem(w, 400, e.Error())
		return
	}
	if c.Mode == "pages" {
		p, x := upload(r, "pages")
		if x != nil {
			problem(w, 400, x.Error())
			return
		}
		s.Pages, e = parsePages(p)
		if e != nil {
			problem(w, 400, e.Error())
			return
		}
	}
	if a.st.put("feed_snapshots", s.ID, s) != nil {
		problem(w, 500, "Снимок не записан")
		return
	}
	reply(w, 201, map[string]any{"snapshot_id": s.ID, "count": len(s.Offers)})
}

type idem struct{ Run, Target string }

func (a *app) start(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Snapshot string `json:"snapshot_id"`
		Demo     bool   `json:"demo"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4097))
	if err != nil || len(body) > 4096 || (len(body) > 0 && json.Unmarshal(body, &q) != nil) {
		problem(w, 400, "Ошибка JSON")
		return
	}
	run := r.PathValue("run")
	a.mu.Lock()
	defer a.mu.Unlock()
	k := r.Header.Get("Idempotency-Key")
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(k)))
	target := fmt.Sprintf("%s/%s/%t", run, q.Snapshot, q.Demo)
	if k != "" {
		var old idem
		err := a.st.get("audit_requests", digest, &old)
		if err == nil {
			if old.Target != target {
				problem(w, 409, "Этот ключ уже использован с другими параметрами")
				return
			}
			reply(w, 202, map[string]string{"run_id": old.Run})
			return
		}
		if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, sql.ErrNoRows) {
			problem(w, 500, "Ошибка чтения ключа")
			return
		}
	}
	if len(a.jobs) == cap(a.jobs) {
		problem(w, 429, "Очередь заполнена")
		return
	}
	var s Snapshot
	if run != "" {
		var h Head
		if a.st.get("audit_runs", run, &h) != nil {
			problem(w, 404, "Запуск не найден")
			return
		}
		q.Snapshot = h.Snapshot
		q.Demo = false
	}
	if q.Demo {
		s = *demo()
		if a.st.put("feed_snapshots", s.ID, s) != nil {
			problem(w, 500, "Ошибка записи")
			return
		}
	} else if a.st.get("feed_snapshots", q.Snapshot, &s) != nil {
		problem(w, 404, "Снимок не найден")
		return
	}
	h := begin(&s)
	if a.st.put("audit_runs", h.ID, h) != nil || k != "" && a.st.put("audit_requests", digest, idem{h.ID, target}) != nil {
		problem(w, 500, "Не удалось записать запуск")
		return
	}
	a.running[h.ID] = nil
	a.jobs <- h.ID
	reply(w, 202, h)
}
func (a *app) stop(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := r.PathValue("run")
	if cancel, ok := a.running[id]; ok {
		if cancel != nil {
			cancel()
		} else {
			var h Head
			if a.st.get("audit_runs", id, &h) != nil {
				problem(w, 500, "Не удалось прочитать запуск")
				return
			}
			h.Status = "cancelled"
			h.Reason = "Проверка остановлена до запуска"
			if a.st.put("audit_runs", id, h) != nil {
				problem(w, 500, "Не удалось записать отмену")
				return
			}
			delete(a.running, id)
		}
	} else {
		var h Head
		if err := a.st.get("audit_runs", id, &h); err != nil {
			problem(w, 404, "Запуск не найден")
			return
		}
	}
	reply(w, 202, map[string]string{"run_id": id})
}
func (a *app) report(w http.ResponseWriter, r *http.Request) {
	id, view := r.PathValue("run"), r.PathValue("view")
	if view == "" && r.PathValue("offer") == "" {
		var h Head
		if a.st.get("audit_runs", id, &h) != nil {
			problem(w, 404, "Запуск не найден")
			return
		}
		reply(w, 200, h)
		return
	}
	var rep Report
	if err := a.st.get("audit_reports", id, &rep); err != nil {
		if !keyRx.MatchString(id) || errors.Is(err, os.ErrNotExist) || errors.Is(err, sql.ErrNoRows) {
			problem(w, 404, "Отчёт не найден")
		} else {
			problem(w, 500, "Не удалось прочитать отчёт. Проверьте целостность данных.")
		}
		return
	}
	q := r.URL.Query()
	switch view {
	case "export":
		format := q.Get("format")
		mime := map[string]string{"json": "application/json", "html": "text/html", "csv": "text/csv", "pdf": "application/pdf"}[format]
		if mime == "" {
			problem(w, 400, "Недопустимый формат")
			return
		}
		if lang := q.Get("lang"); lang == "uk" || lang == "en" || lang == "ru" {
			rep.Language = lang
		}
		if format == "pdf" {
			rep.Store, rep.Author, rep.Contact = q.Get("store"), q.Get("author"), q.Get("contact")
			if utf8.RuneCountInString(rep.Store) > 120 || utf8.RuneCountInString(rep.Author) > 80 || utf8.RuneCountInString(rep.Contact) > 160 {
				problem(w, 400, "Слишком длинное название магазина, имя или контакт")
				return
			}
		} else {
			mime += "; charset=utf-8"
		}
		w.Header().Set("Content-Disposition", "attachment; filename=feed-"+rep.ID+"."+format)
		w.Header().Set("Content-Type", mime)
		_ = export(w, &rep, format)
	case "report":
		reply(w, 200, rep)
	case "diff":
		if base := q.Get("baseline"); base != "" && base != rep.Baseline {
			var b Report
			if a.st.get("audit_reports", base, &b) != nil || b.ID != base || !validBaseline(rep.Head, b.Head) {
				problem(w, 409, "Выберите более ранний сопоставимый запуск со статусом completed или partial")
				return
			}
			rep.Events = nil
			rep.Open = nil
			rep.Closed = nil
			diff(&rep, &b)
		}
		reply(w, 200, rep.Events)
	case "issues", "offers", "":
		rows := []any{}
		for _, x := range rep.Results {
			if view == "issues" {
				for _, f := range x.Findings {
					if rule := q.Get("rule"); rule == "" || rule == f.Rule {
						rows = append(rows, struct {
							ID  string `json:"offer_id"`
							Row int    `json:"row"`
							Finding
						}{x.Offer.ID, x.Offer.Row, f})
					}
				}
			} else if view == "offers" || x.Offer.ID == r.PathValue("offer") {
				rows = append(rows, x)
			}
		}
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("size"))
		page = max(1, min(page, 1000000))
		if size < 1 || size > 500 {
			size = 50
		}
		start := min(len(rows), (page-1)*size)
		reply(w, 200, map[string]any{"total": len(rows), "rows": rows[start:min(len(rows), start+size)]})
	default:
		problem(w, 404, "Нет раздела")
	}
}
