package main

import (
	"context"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func to1251(t *testing.T, s string) []byte {
	t.Helper()
	b, err := charmap.Windows1251.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func oneOffer(t *testing.T, b []byte, c Config) (Offer, *Snapshot) {
	t.Helper()
	s, err := readFeed(b, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Offers) != 1 {
		t.Fatalf("offers: %d", len(s.Offers))
	}
	return s.Offers[0], s
}

// Compares one offer with a page that has the given price and availability.
func comparePage(o Offer, format, price, state string) Result {
	c := defaults()
	c.Mode, c.Format = "pages", format
	value, _, _ := amount(price, ".")
	s := &Snapshot{Config: c, Offers: []Offer{o}, Pages: map[string]Page{o.ID: {Status: 200, Market: "UA", SKU: o.SKU, GTIN: o.GTIN, Price: value, Currency: "UAH", Stock: state}}}
	return audit(context.Background(), begin(s), s, nil, nil).Results[0]
}

func TestHeadersWithSpaces(t *testing.T) {
	const values = "T250,T250,Oolong,https://tea.example/oolong,https://tea.example/a.jpg,399 UAH,329 UAH,in_stock,2026-01-01T00:00Z/2036-01-01T00:00Z,tea,Tea > Oolong"
	for _, header := range []string{
		"id,sku,title,link,image link,price,sale price,availability,sale price effective date,item group id,product type",
		"ID,SKU,Title,Link,Image Link,Price,Sale  Price,Availability,Sale Price Effective Date,Item Group ID,Product Type",
		"id,sku,title,link,image_link,price,sale_price,availability,sale_price_effective_date,item_group_id,product_type",
	} {
		for _, format := range []string{"csv", "tsv"} {
			t.Run(format+" "+header, func(t *testing.T) {
				file := header + "\n" + values
				if format == "tsv" {
					file = strings.ReplaceAll(file, ",", "\t")
				}
				o, s := oneOffer(t, []byte(file), defaults())
				if s.Config.Format != format || len(o.Invalid) != 0 || o.Sale == nil || *o.Sale != 32900 || o.Interval == "" || o.Image == "" || o.Group != "tea" || o.Category != "Tea > Oolong" {
					t.Fatalf("%+v", o)
				}
				r := comparePage(o, format, "329.00", "in_stock")
				if r.PriceState != "PASS" || *r.Price != 32900 {
					t.Fatal(r.PriceState, r.Findings)
				}
				if s.Headers[6] != strings.Split(header, ",")[6] {
					t.Fatal("the column lost its own name", s.Headers)
				}
			})
		}
	}
	t.Run("MappedByItsOwnName", func(t *testing.T) {
		c := defaults()
		c.Fields = map[string]string{"price": "sale price"}
		o, _ := oneOffer(t, []byte("id,title,link,image link,price,sale price,availability\n1,Tea,https://tea.example/x,https://tea.example/a.jpg,399,329,in_stock"), c)
		if *o.Base != 32900 {
			t.Fatal(*o.Base)
		}
	})
	t.Run("SameFieldTwice", func(t *testing.T) {
		if _, err := readFeed([]byte("id,sale price,sale_price\n1,329,349"), defaults()); err == nil {
			t.Fatal("two columns of one field were accepted")
		}
	})
	t.Run("OwnColumnsMayDiffer", func(t *testing.T) {
		if _, err := readFeed([]byte("id,my note,my_note\n1,a,b"), defaults()); err != nil {
			t.Fatal(err)
		}
	})
}

// The structure and the values of stock follow hotline.ua/ua/about/pricelists_specs.
const hotlineFeed = `<?xml version="1.0" encoding="UTF-8"?>
<price>
 <date>2027-01-02 12:00</date><firmName>Чайна</firmName><firmId>1234</firmId><rate>41.5</rate>
 <categories><category><id>1</id><name>Чай</name></category><category><id>2</id><parentId>1</parentId><name>Улун</name></category></categories>
 <items><item>
  <id>T250</id><categoryId>2</categoryId><code>OOL-250</code><barcode>4006381333931</barcode><vendor>Tea Atelier</vendor>
  <name>Улун 250 г</name><url>https://tea.example/oolong?sku=T250</url>
  <priceRUAH>329.00</priceRUAH><priceRUSD>7.93</priceRUSD><stock>В наявності</stock><shipping>1</shipping>
  <param name="Країна виготовлення">Тайвань</param><param name="Вага">250 г</param>
 </item></items>
</price>`

func TestHotlineFeed(t *testing.T) {
	c := defaults()
	o, s := oneOffer(t, []byte(hotlineFeed), c)
	if s.Config.Format != "hotline" || len(o.Invalid) != 0 {
		t.Fatalf("%s %+v", s.Config.Format, o)
	}
	if o.ID != "T250" || o.Title != "Улун 250 г" || o.MPN != "OOL-250" || o.GTIN != "4006381333931" || o.Brand != "Tea Atelier" || o.Category != "2" || o.Link != "https://tea.example/oolong?sku=T250" || *o.Base != 32900 || o.Currency != "UAH" || o.Stock != "in_stock" || o.Raw["param:Вага"] != "250 г" {
		t.Fatalf("%+v", o)
	}
	if r := comparePage(o, "hotline", "329.00", "in_stock"); r.PriceState != "PASS" || r.StockState != "PASS" {
		t.Fatal(r.Findings)
	}
	if r := comparePage(o, "hotline", "349.00", "out_of_stock"); r.PriceState != "FAIL" || r.StockState != "FAIL" {
		t.Fatal(r.Findings)
	}

	for text, want := range map[string]string{"Під замовлення": "backorder", "Под заказ": "backorder", "Немає": "out_of_stock", "В наличии": "in_stock"} {
		o, _ := oneOffer(t, []byte(strings.Replace(hotlineFeed, "В наявності", text, 1)), c)
		if o.Stock != want || len(o.Invalid) != 0 {
			t.Errorf("stock %q: %q %v", text, o.Stock, o.Invalid)
		}
	}
	// Hotline has one status for both kinds of an order in advance.
	order, _ := oneOffer(t, []byte(strings.Replace(hotlineFeed, "В наявності", "Під замовлення", 1)), c)
	for state, want := range map[string]string{"preorder": "PASS", "backorder": "PASS", "in_stock": "FAIL", "out_of_stock": "FAIL"} {
		if r := comparePage(order, "hotline", "329.00", state); r.StockState != want {
			t.Errorf("page %s: %s", state, r.StockState)
		}
	}

	without := func(tag string) Offer {
		start, end := strings.Index(hotlineFeed, "<"+tag+">"), strings.Index(hotlineFeed, "</"+tag+">")
		o, _ := oneOffer(t, []byte(hotlineFeed[:start]+hotlineFeed[end+len(tag)+3:]), c)
		return o
	}
	if o := without("stock"); o.Stock != "" || len(o.Invalid) != 0 {
		t.Error("an optional stock is reported", o.Invalid)
	}
	if o := without("priceRUAH"); *o.Base != 793 || o.Currency != "USD" {
		t.Error("dollar price", *o.Base, o.Currency)
	}
	if o, _ := oneOffer(t, []byte(strings.Replace(hotlineFeed, "В наявності", "скоро", 1)), c); strings.Join(o.Invalid, ",") != "availability" {
		t.Error("an unknown stock passed", o.Invalid)
	}
	if o, _ := oneOffer(t, []byte(strings.Replace(hotlineFeed, "<stock>", "<priceRUAH>349</priceRUAH><stock>", 1)), c); !strings.Contains(strings.Join(o.Invalid, ","), "priceruah#2") || comparePage(o, "hotline", "329.00", "in_stock").PriceState != "SKIPPED" {
		t.Error("two prices of one item", o.Invalid)
	}

	c.Format = "yml"
	if _, err := readFeed([]byte(hotlineFeed), c); err == nil {
		t.Error("a Hotline file was read as YML")
	}
}

// Elements follow sellerhelp.rozetka.com.ua/p185-pricelist-requirements.html.
const rozetkaFeed = `<?xml version="1.0" encoding="UTF-8"?>
<yml_catalog date="2027-01-02 12:00"><shop><currencies><currency id="UAH" rate="1"/></currencies><offers>
<offer id="T250" available="true"><price>399</price><price_old>450</price_old><price_promo>329</price_promo><currencyId>UAH</currencyId>
<stock_quantity>100</stock_quantity><url>https://tea.example/oolong?sku=T250</url><picture>https://tea.example/a.jpg</picture><name>Улун 250 г</name><vendor>Tea</vendor><barcode>4006381333931</barcode></offer>
</offers></shop></yml_catalog>`

func TestRozetkaPromo(t *testing.T) {
	c := defaults()
	for _, tag := range []string{"price_promo", "promo_price"} {
		o, _ := oneOffer(t, []byte(strings.ReplaceAll(rozetkaFeed, "price_promo", tag)), c)
		if len(o.Invalid) != 0 || *o.Base != 39900 || o.Sale == nil || *o.Sale != 32900 || !o.Promo {
			t.Fatalf("%s: %+v", tag, o)
		}
		// The shop may show the price of the promotion or keep its own one.
		for price, want := range map[string]string{"329.00": "PASS", "399.00": "PASS", "349.00": "FAIL", "450.00": "FAIL"} {
			r := comparePage(o, "yml", price, "in_stock")
			if r.PriceState != want {
				t.Errorf("%s, page %s: %s", tag, price, r.PriceState)
			}
			if want == "FAIL" && r.Findings[len(r.Findings)-1].Expected != "329,00 UAH" {
				t.Errorf("%s, page %s: %+v", tag, price, r.Findings)
			}
		}
	}
	plain, _ := oneOffer(t, []byte(strings.Replace(rozetkaFeed, "<price_promo>329</price_promo>", "", 1)), c)
	if plain.Sale != nil || plain.Promo || comparePage(plain, "yml", "329.00", "in_stock").PriceState != "FAIL" {
		t.Errorf("%+v", plain)
	}
	if o, _ := oneOffer(t, []byte(strings.Replace(rozetkaFeed, "<price_promo>329", "<price_promo>499", 1)), c); strings.Join(o.Invalid, ",") != "sale_price" {
		t.Error("a promo price above the price passed", o.Invalid)
	}
	c.Fields = map[string]string{"sale_price": "-"}
	if o, _ := oneOffer(t, []byte(rozetkaFeed), c); o.Sale != nil {
		t.Error("the field was switched off in the profile")
	}
	t.Run("CommaInPrice", func(t *testing.T) {
		feed := strings.NewReplacer("<price>399<", "<price>399,50<", "promo>329<", "promo>329,9<").Replace(rozetkaFeed)
		if o, _ := oneOffer(t, []byte(feed), defaults()); len(o.Invalid) != 0 || *o.Base != 39950 || *o.Sale != 32990 {
			t.Errorf("%+v", o)
		}
		if o, _ := oneOffer(t, []byte(strings.Replace(rozetkaFeed, "<price>399<", "<price>1,399<", 1)), defaults()); len(o.Invalid) == 0 {
			t.Error("a thousands group was read as a fraction")
		}
	})
	t.Run("Quantity", func(t *testing.T) {
		for quantity, want := range map[string]string{"100": "in_stock", "0": "out_of_stock"} {
			feed := strings.Replace(strings.Replace(rozetkaFeed, ` available="true"`, "", 1), ">100<", ">"+quantity+"<", 1)
			if o, _ := oneOffer(t, []byte(feed), defaults()); o.Stock != want || len(o.Invalid) != 0 {
				t.Errorf("%s: %q %v", quantity, o.Stock, o.Invalid)
			}
		}
	})
	t.Run("SurvivesStorage", func(t *testing.T) {
		st, err := openStore(t.TempDir(), "")
		if err != nil {
			t.Fatal(err)
		}
		s, err := readFeed([]byte(rozetkaFeed), defaults())
		if err != nil {
			t.Fatal(err)
		}
		var saved Snapshot
		if err := st.put("feed_snapshots", s.ID, s); err != nil {
			t.Fatal(err)
		}
		if err := st.get("feed_snapshots", s.ID, &saved); err != nil || !saved.Offers[0].Promo {
			t.Fatal(err, saved.Offers)
		}
	})
}

func TestEncodingDetection(t *testing.T) {
	const table = "id;title;link;price;availability\nT1;Чай улун молочний;https://tea.example/a;329;в наявності\nT2;Їжачок і ґава «Ранок» — 50 г;https://tea.example/b;99;немає в наявності\n"
	xml1251 := strings.Replace(hotlineFeed, `encoding="UTF-8"`, `encoding="windows-1251"`, 1)
	for _, tc := range []struct {
		name string
		file []byte
		want string
	}{
		{"CSV UTF-8", []byte(table), "utf-8"},
		{"CSV UTF-8 with BOM", append([]byte{0xef, 0xbb, 0xbf}, table...), "utf-8"},
		{"CSV Windows-1251", to1251(t, table), "windows-1251"},
		{"CSV Latin only", []byte("id;title;price\n1;Tea;329\n"), "utf-8"},
		{"XML UTF-8", []byte(hotlineFeed), "utf-8"},
		{"XML Windows-1251", to1251(t, xml1251), "windows-1251"},
		{"XML cp1251", to1251(t, strings.Replace(xml1251, "windows-1251", "CP1251", 1)), "windows-1251"},
		{"YML Windows-1251", to1251(t, strings.Replace(rozetkaFeed, "UTF-8", "windows-1251", 1)), "windows-1251"},
		{"XML Windows-1251 in Latin", []byte(`<?xml version='1.0' encoding='windows-1251'?><price><items><item><id>1</id><name>Tea</name></item></items></price>`), "windows-1251"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := readFeed(tc.file, defaults())
			if err != nil || s.Config.Encoding != tc.want {
				t.Fatal(s, err)
			}
			if title := s.Offers[0].Title; title != "Tea" && !strings.Contains(strings.ToLower(title), "улун") {
				t.Fatal(title)
			}
		})
	}
	utf := []byte(table)
	for name, file := range map[string][]byte{
		"damaged UTF-8":         append(append([]byte{}, utf[:45]...), utf[46:]...),
		"German Windows-1252":   []byte("id;title;price\n1;Gr\xfcner Tee f\xfcr G\xe4ste, hei\xdf;329\n"),
		"UTF-16":                []byte("\xff\xfei\x00d\x00;\x00"),
		"declared 1251, UTF-8":  []byte(xml1251),
		"declared UTF-8, 1251":  to1251(t, hotlineFeed),
		"declared another code": []byte(strings.Replace(hotlineFeed, "UTF-8", "koi8-u", 1)),
	} {
		if s, err := readFeed(file, defaults()); err == nil {
			t.Errorf("%s was read as %s: %q", name, s.Config.Encoding, s.Offers[0].Title)
		}
	}
	// A choice made by hand still wins over a wrong header.
	c := defaults()
	c.Encoding = "windows-1251"
	if o, _ := oneOffer(t, to1251(t, hotlineFeed), c); o.Title != "Улун 250 г" {
		t.Error(o.Title)
	}
}
