package main

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	_ "github.com/lib/pq"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

//go:embed migrations/001.sql
var migration string

type store struct {
	dir string
	db  *sql.DB
}

var keyRx = regexp.MustCompile("^[0-9a-f]{24,64}$")

func openStore(dir, dsn string) (*store, error) {
	st := &store{dir: dir}
	if dsn != "" {
		db, e := sql.Open("postgres", dsn)
		if e != nil {
			return nil, e
		}
		if _, e = db.Exec(migration); e != nil {
			return nil, e
		}
		st.db = db
	} else {
		for _, t := range []string{"feed_snapshots", "audit_runs", "audit_reports", "audit_requests"} {
			if e := os.MkdirAll(filepath.Join(dir, t), 0700); e != nil {
				return nil, e
			}
		}
	}
	return st, nil
}
func (s *store) put(t, id string, v any) error {
	if !keyRx.MatchString(id) {
		return fmt.Errorf("неверный идентификатор")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if s.db != nil {
		_, err = s.db.Exec("INSERT INTO "+t+" (id,data) VALUES ($1,$2) ON CONFLICT (id) DO UPDATE SET data=EXCLUDED.data", id, string(b))
		return err
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err = z.Write(b); err != nil {
		return err
	}
	if err = z.Close(); err != nil {
		return err
	}
	path := filepath.Join(s.dir, t, id+".gz")
	tmp := path + ".tmp-" + uid()
	if err = os.WriteFile(tmp, buf.Bytes(), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
func (s *store) get(t, id string, v any) error {
	if !keyRx.MatchString(id) {
		return fmt.Errorf("неверный идентификатор")
	}
	if s.db != nil {
		var b []byte
		if err := s.db.QueryRow("SELECT data FROM "+t+" WHERE id=$1", id).Scan(&b); err != nil {
			return err
		}
		return json.Unmarshal(b, v)
	}
	f, e := os.Open(filepath.Join(s.dir, t, id+".gz"))
	if e != nil {
		return e
	}
	defer f.Close()
	z, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer z.Close()
	return json.NewDecoder(z).Decode(v)
}
func (s *store) heads() ([]Head, error) {
	var heads []Head
	if s.db != nil {
		rows, err := s.db.Query("SELECT data FROM audit_runs")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var b []byte
			var h Head
			if e := rows.Scan(&b); e != nil {
				return nil, e
			}
			if e := json.Unmarshal(b, &h); e != nil {
				return nil, e
			}
			heads = append(heads, h)
		}
		if e := rows.Err(); e != nil {
			return nil, e
		}
	} else {
		names, err := filepath.Glob(filepath.Join(s.dir, "audit_runs", "*.gz"))
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			var h Head
			id := filepath.Base(n)
			if e := s.get("audit_runs", id[:len(id)-3], &h); e != nil {
				return nil, e
			}
			heads = append(heads, h)
		}
	}
	sort.Slice(heads, func(i, j int) bool { return after(heads[i], heads[j]) })
	return heads, nil
}
func after(a, b Head) bool {
	// RFC3339Nano omits trailing zeros, so lexicographic order is not chronological.
	x, xe := timestamp(a.Created)
	y, ye := timestamp(b.Created)
	if xe != nil || ye != nil {
		return a.Created > b.Created
	}
	return x.After(y)
}
func comparableRuns(a, b Head) bool {
	// The 1.2 release changes the presentation only. It shares 1.1 audit rules.
	rules := func(v string) string {
		if v == "1.2.0" {
			return "1.1.0"
		}
		return v
	}
	return rules(a.Version) == rules(b.Version) && a.Demo == b.Demo && a.Config.scope() == b.Config.scope()
}
func (s *store) previous(h Head) *Report {
	heads, _ := s.heads()
	for _, old := range heads {
		if old.ID == h.ID || !after(h, old) || !comparableRuns(h, old) || old.Status != "completed" && old.Status != "partial" {
			continue
		}
		var r Report
		if s.get("audit_reports", old.ID, &r) == nil {
			return &r
		}
	}
	return nil
}
