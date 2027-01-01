package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"github.com/temoto/robotstxt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const userAgent = "FeedAuditor"

type policy struct {
	group *robotstxt.Group
	wait  time.Duration
	err   error
}
type crawler struct {
	ctx     context.Context
	config  Config
	client  *http.Client
	hosts   map[string]bool
	rules   map[string]policy
	next    map[string]time.Time
	blocked map[string]bool
	images  map[string]Page
}

var denied = func() []netip.Prefix {
	var p []netip.Prefix
	for _, s := range strings.Fields("0.0.0.0/8 100.64.0.0/10 169.254.0.0/16 192.0.0.0/24 192.0.2.0/24 192.88.99.0/24 198.18.0.0/15 198.51.100.0/24 203.0.113.0/24 240.0.0.0/4 2001::/23 2001:db8::/32 2002::/16 3fff::/20") {
		p = append(p, netip.MustParsePrefix(s))
	}
	return p
}()

func publicIP(a netip.Addr) bool {
	a = a.Unmap()
	if a.Zone() != "" || !a.IsGlobalUnicast() || a.IsPrivate() || a.Is6() && !netip.MustParsePrefix("2000::/3").Contains(a) {
		return false
	}
	for _, p := range denied {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
func newCrawler(ctx context.Context, c Config) *crawler {
	w := &crawler{ctx: ctx, config: c, hosts: map[string]bool{}, rules: map[string]policy{}, next: map[string]time.Time{}, blocked: map[string]bool{}, images: map[string]Page{}}
	for _, h := range c.Hosts {
		w.hosts[strings.ToLower(strings.TrimSpace(h))] = true
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, MaxResponseHeaderBytes: 65536}
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil || !w.hosts[strings.ToLower(host)] || port != "443" {
			return nil, errors.New("host denied")
		}
		addrs, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if e != nil || len(addrs) == 0 {
			return nil, errors.New("DNS")
		}
		for _, a := range addrs {
			if !publicIP(a) {
				return nil, errors.New("private address")
			}
		}
		d := net.Dialer{Timeout: 5 * time.Second}
		var conn net.Conn
		for _, a := range addrs {
			conn, e = d.DialContext(ctx, "tcp", net.JoinHostPort(a.String(), port))
			if e == nil {
				return conn, nil
			}
		}
		return nil, e
	}
	w.client = &http.Client{Timeout: 12 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return w
}
func (w *crawler) allow(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && u.User == nil && w.hosts[h] && h != "" && !strings.ContainsAny(h, "%[]:") && (u.Port() == "" || u.Port() == "443") && net.ParseIP(h) == nil && !strings.ContainsAny(u.Host, "\\")
}

type response struct {
	data    []byte
	status  int
	headers http.Header
	chain   []string
	final   string
}

func (w *crawler) request(u *url.URL, max int64, delay time.Duration) (response, error) {
	var out response
	if !w.allow(u) {
		return out, errors.New("требуется разрешённый HTTPS-домен")
	}
	host := strings.ToLower(u.Hostname())
	if w.blocked[host] {
		return out, errors.New("обход домена остановлен после ответа 429 или 503")
	}
	if pause := time.Until(w.next[host]); pause > 0 {
		select {
		case <-w.ctx.Done():
			return out, w.ctx.Err()
		case <-time.After(pause):
		}
	}
	req, e := http.NewRequestWithContext(w.ctx, "GET", u.String(), nil)
	if e != nil {
		return out, errors.New("некорректный URL")
	}
	req.Header.Set("User-Agent", userAgent+"/"+version)
	req.Header.Set("Accept-Language", w.config.Locale)
	w.next[host] = time.Now().Add(delay)
	r, e := w.client.Do(req)
	if e != nil {
		return out, errors.New("запрос отклонён, ошибка TLS, DNS или тайм-аут")
	}
	defer r.Body.Close()
	out.status = r.StatusCode
	out.headers = r.Header
	if r.StatusCode == 429 || r.StatusCode == 503 {
		w.blocked[host] = true
	}
	if r.StatusCode == 200 {
		out.data, e = io.ReadAll(io.LimitReader(r.Body, max+1))
		if e != nil || int64(len(out.data)) > max {
			return out, errors.New("ошибка чтения или превышен лимит ответа")
		}
	}
	return out, nil
}
func (w *crawler) robots(u *url.URL) policy {
	host := strings.ToLower(u.Hostname())
	if p, ok := w.rules[host]; ok {
		return p
	}
	p := policy{wait: time.Second}
	res, e := w.request(&url.URL{Scheme: "https", Host: u.Host, Path: "/robots.txt"}, 512<<10, p.wait)
	if e != nil || res.status != 404 && res.status != 410 && res.status != 200 {
		p.err = errors.New("нет доступа к robots.txt")
	} else if res.status == 200 {
		data, err := robotstxt.FromBytes(res.data)
		if err != nil || data == nil {
			p.err = errors.New("ошибка robots.txt")
		} else {
			p.group = data.FindGroup(userAgent)
			if p.group != nil && p.group.CrawlDelay > p.wait {
				p.wait = p.group.CrawlDelay
				w.next[host] = time.Now().Add(p.wait)
			}
			if p.wait > time.Minute {
				p.err = errors.New("пауза robots.txt превышает лимит")
			}
		}
	}
	w.rules[host] = p
	return p
}
func (w *crawler) fetch(v string, max int64) (response, error) {
	var r response
	var chain []string
	u, e := url.Parse(v)
	for i := 0; i < 6; i++ {
		if e != nil || !w.allow(u) {
			return r, errors.New("домен вне списка или не HTTPS")
		}
		p := w.robots(u)
		if p.err != nil {
			return r, p.err
		}
		if p.group != nil && !p.group.Test(u.RequestURI()) {
			return r, errors.New("путь запрещён в robots.txt")
		}
		chain = append(chain, safeURL(u.String()))
		r, e = w.request(u, max, p.wait)
		r.final = u.String()
		r.chain = chain
		if e != nil {
			return r, e
		}
		switch r.status {
		case 301, 302, 303, 307, 308:
			loc := r.headers.Get("Location")
			if loc == "" {
				return r, errors.New("пустой Location")
			}
			u, e = u.Parse(loc)
		default:
			return r, nil
		}
	}
	return r, errors.New("слишком много переходов")
}
func (w *crawler) observe(o Offer) Page {
	r, e := w.fetch(o.Link, 3<<20)
	p := Page{Status: r.status, URL: r.final, Chain: r.chain, Observed: now()}
	if e != nil {
		p.Status = 0
		p.Note = e.Error()
	} else if r.status == 200 {
		if !strings.Contains(strings.ToLower(r.headers.Get("Content-Type")), "html") {
			p.Status = 0
			p.Note = "Ожидался HTML"
		} else {
			extractHTML(r.data, &p)
			if p.standard() && !p.Unready {
				p.urlMatched = sameDestination(o.Link, r.final) ||
					p.offerVariant != "" && variantID(o.Link) == p.offerVariant
			}
			for _, value := range r.headers.Values("X-Robots-Tag") {
				p.NoIndex = p.NoIndex || noIndexDirective(value)
			}
		}
	}
	p.URL = safeURL(p.URL)
	if w.config.Images && o.Image != "" {
		img, ok := w.images[o.Image]
		if !ok {
			x, err := w.fetch(o.Image, 8<<20)
			img.ImageStatus = x.status
			if err != nil {
				img.ImageNote = err.Error()
			} else if x.status == 200 {
				cfg, format, err := image.DecodeConfig(bytes.NewReader(x.data))
				if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 20000 || cfg.Height > 20000 || cfg.Height*cfg.Width > 50000000 || !strings.HasPrefix(x.headers.Get("Content-Type"), "image/") {
					img.ImageNote = "Неподдерживаемый формат, размер или ответ вместо фото"
				} else {
					img.ImageInfo = fmt.Sprintf("%s · %d × %d", format, cfg.Width, cfg.Height)
				}
			}
			w.images[o.Image] = img
		}
		p.ImageStatus = img.ImageStatus
		p.ImageInfo = img.ImageInfo
		p.ImageNote = img.ImageNote
	}
	return p
}
