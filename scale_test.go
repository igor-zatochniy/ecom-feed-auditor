package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLargeFile(t *testing.T) {
	if testing.Short() {
		t.Skip("large catalog")
	}
	const n = 48250
	var csv strings.Builder
	csv.WriteString("id,sku,title,link,image_link,price,availability,gtin\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&csv, "%08d,T%d,Tea,https://tea.example/p/%d,https://tea.example/t.jpg,329 UAH,in_stock,4006381333931\n", i, i, i)
	}
	data := []byte(csv.String())
	start := time.Now()
	s, e := readFeed(data, defaults())
	if e != nil {
		t.Fatal(e)
	}
	r := runDemo(s, nil)
	if r.Done != n || r.Summary.Clean != n || r.Summary.Compared != 0 || r.Results[0].Offer.ID != "00000000" {
		t.Fatal(r.Summary)
	}
	t.Logf("%d synthetic rows, file checks only, import + rules %v", n, time.Since(start))
}
func TestTemplateMatrix(t *testing.T) {
	for i := 0; i < 100; i++ {
		sku := fmt.Sprintf("SKU-%03d", i)
		b := strings.ReplaceAll(product, "T250C", sku)
		q := strings.ReplaceAll(b, "349.00", fmt.Sprintf("%d.75", i+1))
		var conflicting Page
		extractHTML([]byte("<main>"+q+"</main>"), &conflicting)
		if conflicting.Price != nil || conflicting.PriceNote == "" {
			t.Errorf("row %d accepted stale text", i)
		}
		q = strings.ReplaceAll(q, "349 UAH", fmt.Sprintf("%d,75 UAH", i+1))
		var p Page
		extractHTML([]byte("<main>"+q+"</main>"), &p)
		if p.SKU != sku || p.Price == nil || *p.Price != int64(100*(i+1)+75) || p.Unready {
			t.Errorf("row %d: %+v", i, p)
		}
	}
}
