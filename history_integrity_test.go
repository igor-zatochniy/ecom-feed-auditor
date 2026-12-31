package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoryDirectory(t *testing.T) {
	st, err := openStore(filepath.Join(t.TempDir(), "[UA] shop"), "")
	if err != nil {
		t.Fatal(err)
	}
	first := runDemo(only(demo(), "T100"), nil)
	if err = st.put("audit_runs", first.ID, first.Head); err != nil {
		t.Fatal(err)
	}
	heads, err := st.heads()
	if err != nil || len(heads) != 1 || heads[0].ID != first.ID {
		t.Fatalf("history lost in a bracketed folder: heads=%d err=%v", len(heads), err)
	}
}

func TestDamagedStoredReport(t *testing.T) {
	st, err := openStore(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	r := runDemo(only(demo(), "T100"), nil)
	file := filepath.Join(st.dir, "audit_reports", r.ID+".gz")
	for _, tc := range []string{"BadCRC", "Truncated", "SecondObject"} {
		t.Run(tc, func(t *testing.T) {
			if err := st.put("audit_reports", r.ID, r); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			switch tc {
			case "BadCRC":
				b[len(b)-8] ^= 1
			case "Truncated":
				b = b[:len(b)-2]
			case "SecondObject":
				var extra strings.Builder
				z := gzip.NewWriter(&extra)
				if err := json.NewEncoder(z).Encode(r); err != nil {
					t.Fatal(err)
				}
				if err := z.Close(); err != nil {
					t.Fatal(err)
				}
				b = append(b, extra.String()...)
			}
			if err := os.WriteFile(file, b, 0600); err != nil {
				t.Fatal(err)
			}
			var got Report
			if err := st.get("audit_reports", r.ID, &got); err == nil {
				t.Fatal("corrupted or concatenated report was accepted")
			}
			req := httptest.NewRequest("GET", "http://localhost"+api+"audits/"+r.ID+"/report", nil)
			rec := httptest.NewRecorder()
			(&app{st: st}).handler("localhost").ServeHTTP(rec, req)
			if rec.Code != 500 {
				t.Fatalf("storage error misreported as HTTP %d", rec.Code)
			}
		})
	}
}

func TestDiffBaseline(t *testing.T) {
	st, err := openStore(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	makeReport := func(date, status string) *Report {
		r := runDemo(only(demo(), "T250C"), nil)
		r.Created = date
		r.Status = status
		if e := st.put("audit_reports", r.ID, r); e != nil {
			t.Fatal(e)
		}
		return r
	}
	before := makeReport("2026-10-01T00:00:00Z", "completed")
	current := makeReport("2026-10-02T00:00:00Z", "completed")
	newer := makeReport("2026-10-03T00:00:00Z", "completed")
	cancelled := makeReport("2026-10-01T10:00:00Z", "cancelled")
	h := (&app{st: st}).handler("localhost")
	for _, test := range []struct {
		name   string
		base   *Report
		status int
	}{
		{"Earlier", before, 200}, {"Same", current, 409}, {"Later", newer, 409}, {"Cancelled", cancelled, 409},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://localhost"+api+"audits/"+current.ID+"/diff?baseline="+test.base.ID, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != test.status {
				t.Fatalf("got HTTP %d, want %d", rec.Code, test.status)
			}
		})
	}
}

func TestMissingBaselineWarning(t *testing.T) {
	st, err := openStore(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	s := only(demo(), "T250C")
	if err = st.put("feed_snapshots", s.ID, s); err != nil {
		t.Fatal(err)
	}
	old := runDemo(s, nil)
	old.Created = "2026-01-01T00:00:00Z"
	old.Version = "1.2.1"
	if err = st.put("audit_reports", old.ID, old); err != nil {
		t.Fatal(err)
	}
	if err = st.put("audit_runs", old.ID, old.Head); err != nil {
		t.Fatal(err)
	}
	h := begin(s)
	h.Created = "2026-03-01T00:00:00Z"
	base, err := st.previous(h)
	if err != nil || base == nil || base.ID != old.ID {
		t.Fatalf("lost previous compatible version: %v", err)
	}
	// The newer run is present in the index but its report cannot be read.
	missing := old.Head
	missing.ID = uid()
	missing.Created = "2026-02-01T00:00:00Z"
	if err = st.put("audit_runs", missing.ID, missing); err != nil {
		t.Fatal(err)
	}
	if err = st.put("audit_runs", h.ID, h); err != nil {
		t.Fatal(err)
	}
	a := &app{st: st, running: map[string]context.CancelFunc{h.ID: nil}}
	a.work(h.ID)
	var r Report
	if err = st.get("audit_reports", h.ID, &r); err != nil {
		t.Fatal(err)
	}
	if r.Status != "completed" || r.Baseline != "" || r.HistoryWarning == "" || state(&r, "T250C", "PRICE_DIFF") != "not_compared" {
		t.Fatalf("invalid comparison after missing report: %+v, %v", r.Head, r.Events)
	}
}

func TestImportBoundaries(t *testing.T) {
	t.Run("ProfileBOM", func(t *testing.T) {
		c := defaults()
		if err := decodeProfile([]byte("\xef\xbb\xbf"+`{"currency":"EUR","encoding":"UTF-8"}`), &c); err != nil {
			t.Fatal(err)
		}
		s, err := readFeed([]byte("id,price\n001,10"), c)
		if err != nil || s.Offers[0].Currency != "EUR" {
			t.Fatalf("failed to preserve profile: %v", err)
		}
	})
	t.Run("UnknownEncoding", func(t *testing.T) {
		c := defaults()
		c.Encoding = "utf-16"
		if _, err := readFeed([]byte("id,price\nA,10"), c); err == nil {
			t.Fatal("unsupported encoding accepted as UTF-8")
		}
	})
	t.Run("BadOffset", func(t *testing.T) {
		for _, ts := range []string{"2026-11-01T12:00:00+24:00", "2026-11-01T12:00:00+03:60", "2026-11-01T1:00:00Z"} {
			if _, err := timestamp(ts); err == nil {
				t.Errorf("accepted %q", ts)
			}
			if _, err := parsePages([]byte(`{"A":{"observed_at":"` + ts + `"}}`)); err == nil {
				t.Errorf("accepted observation %q", ts)
			}
			if _, _, ok := interval(ts + "/2026-11-06T00:00:00Z"); ok {
				t.Errorf("accepted sale boundary %q", ts)
			}
		}
		if _, err := timestamp("2026-11-01T12:00:00.012345678+05:30"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("BOMInSnapshots", func(t *testing.T) {
		pages, err := parsePages([]byte("\xef\xbb\xbf" + `{"SKU1":{"status":200}}`))
		if err != nil || pages["SKU1"].Status != 200 {
			t.Fatalf("could not read UTF-8 with BOM: %v", err)
		}
	})
	t.Run("InvalidSnapshotUTF8", func(t *testing.T) {
		if _, err := parsePages([]byte("{\"A\":{\"sku\":\"\xff\"}}")); err == nil {
			t.Fatal("corrupted SKU silently replaced")
		}
	})
	t.Run("NullAvailability", func(t *testing.T) {
		pages, err := parsePages([]byte(`{"T100":{"status":200,"market":"UA","sku":"T100","availability":null}}`))
		if err != nil {
			t.Fatal(err)
		}
		s := only(demo(), "T100")
		s.Pages = pages
		if got := runDemo(s, nil).Results[0].StockState; got != "UNKNOWN" {
			t.Fatal(got)
		}
	})
}
