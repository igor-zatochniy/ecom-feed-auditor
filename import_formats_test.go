package main

import (
	"strings"
	"testing"
	"time"
)

func TestYMLDirectives(t *testing.T) {
	const doc = `<yml_catalog><shop><offers><offer id="X" available="true"><url>https://tea.example/oolong</url><price>329</price><currencyId>UAH</currencyId></offer></offers></shop></yml_catalog>`
	const dtd = `<!DOCTYPE yml_catalog SYSTEM "shops.dtd">`
	for _, tc := range []struct {
		name, xml string
		valid     bool
	}{
		{"System", `<?xml version="1.0"?>` + dtd + doc, true},
		{"Bare", "<!DOCTYPE yml_catalog>" + doc, true},
		{"Subset", `<!DOCTYPE yml_catalog [<!ENTITY size "box">]>` + doc, false},
		{"Entity", `<!ENTITY size "box">` + doc, false},
		{"Other", "<!FOO bar>" + doc, false},
		{"Repeated", dtd + dtd + doc, false},
		{"After", doc + dtd, false},
		{"Inside", strings.Replace(doc, "<shop>", dtd+"<shop>", 1), false},
		{"WrongRoot", "<!DOCTYPE rss>" + doc, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := readFeed([]byte(tc.xml), defaults())
			if !tc.valid {
				if err == nil {
					t.Fatal("unexpected XML acceptance")
				}
				return
			}
			if err != nil || len(s.Offers) != 1 || s.Offers[0].ID != "X" {
				t.Fatal(s, err)
			}
		})
	}
}

func TestGoogleSaleDates(t *testing.T) {
	for _, v := range []string{
		"2026-12-20T00:00+0200/2027-01-05T23:59+0200",
		"2026-12-20T00:00:00+0200 / 2027-01-05T23:59:00+02:00",
		"2026-12-19T22:00Z / 2027-01-05T21:59:00Z",
	} {
		t.Run(v, func(t *testing.T) {
			a, b, ok := interval(v)
			if !ok || a.UTC().Format(time.RFC3339) != "2026-12-19T22:00:00Z" || b.UTC().Format(time.RFC3339) != "2027-01-05T21:59:00Z" {
				t.Fatal(a, b, ok)
			}
			csv := "id,title,link,image_link,price,sale_price,availability,sale_price_effective_date\n1,Tea,https://tea.example/oolong,https://tea.example/a.jpg,399,329,in_stock," + v
			s, err := readFeed([]byte(csv), defaults())
			if err != nil {
				t.Fatal(err)
			}
			o := s.Offers[0]
			if len(o.Invalid) > 0 || *effective(o, a) != 32900 || *effective(o, b) != 39900 {
				t.Fatal(o)
			}
		})
	}
	for _, bad := range []string{"2026-12-20", "2026-12-20T00:00", "2026-12-20T00:00+2400", "2026-12-20T00:00+0260", "2026-12-20T00:00:00"} {
		if _, _, ok := interval(bad + "/2027-01-05T23:59Z"); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, nonRFC := range []string{"2026-12-20T00:00+0200", "2026-12-20T00:00Z", "2026-12-20T00:00:00+0200"} {
		if _, err := timestamp(nonRFC); err == nil {
			t.Error("changed timestamp", nonRFC)
		}
	}
}
