# E-commerce Feed Auditor

[![CI](https://github.com/igor-zatochniy/ecom-feed-auditor/actions/workflows/ci.yml/badge.svg)](https://github.com/igor-zatochniy/ecom-feed-auditor/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/igor-zatochniy/ecom-feed-auditor)](https://github.com/igor-zatochniy/ecom-feed-auditor/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-265343)](LICENSE)

**English** · [Українська](README.uk.md) · [Русский](README.ru.md)

**Checks a product feed against the page that the buyer will open.**

Feed Auditor finds out why a store's feed and its product pages disagree. A link can open a different pack size. Comparing the two prices would then hide the real error, so the auditor confirms the variant first and only then compares price and availability.

[Download for Windows x64](https://github.com/igor-zatochniy/ecom-feed-auditor/releases/latest/download/Feed-Auditor.exe) · [Live demo](https://igor-zatochniy.github.io/ecom-feed-auditor/?lang=en) · [Case study: two prices in one product markup](https://igor-zatochniy.github.io/portfolio/feed-auditor/en/) · [Changes](CHANGELOG.md) (in Russian)

![Audit summary of the made-up Tea Atelier catalogue](docs/dashboard.png)

## Two cases from one shelf

The demo uses a made-up tea store. Open the first two rows of "Top issues" in the [interactive report](https://igor-zatochniy.github.io/ecom-feed-auditor/?lang=en). Press **Ctrl+K** or **⌘K** to find any product.

| Offer | In the feed | On the page | What the auditor says |
| --- | --- | --- | --- |
| **T250C** | Milk oolong, 250 g, 329 UAH | The same SKU, 349 UAH | `PRICE_DIFF`. The page is 20 UAH, or 6.08%, more expensive. |
| **T250** | Oolong, 250 g, 329 UAH | T100 opened, 100 g, 149 UAH | `VARIANT_WRONG`. The link lost its SKU parameter. Price and availability are skipped. |

Each issue shows the original feed fields, the selected variant, the page data, the Offer markup and a task for the person who should fix it.

<details>
<summary>See the details of a price difference</summary>

![Feed price compared with the page](docs/incident.png)

</details>

## Which feeds it reads

| Feed | What is supported |
| --- | --- |
| **Google Merchant Center** | CSV, TSV and RSS 2.0. Column names work with underscores and with spaces (`sale_price` and `sale price`). Sale dates are read to the minute. |
| **Meta catalogue** | CSV and RSS with the same fields. |
| **Hotline** | XML with `priceRUAH` and the statuses "В наявності", "Під замовлення" and "Немає". |
| **Rozetka, Prom** | YML, including Rozetka's `price_promo` and `stock_quantity`. |

UTF-8 and Windows-1251 are detected automatically. If a column has a name of its own, map it in the import form.

With `price_promo`, the store page may show either the promo price or the regular one: the promotion runs on Rozetka and does not oblige the store to lower its own price. Any other price is reported.

## What it checks

- **File.** Repeated IDs, one SKU shared by several IDs, GTIN length and check digit, missing or broken fields. Leading zeros and both rows of a repeated ID are kept.
- **Purchase terms.** Market, variant, currency, regular and sale price, sale dates, availability. Money is stored as whole cents.
- **Site.** Redirects, HTTP status, product variant, price and availability from the page template, JSON-LD or microdata, the main image and noindex.
- **Repeated runs.** New, persisting, unconfirmed, fixed and returned issues. Without enough data an issue stays open.

The same issue on many products is one row, so ten wrong prices stay in sight in a catalogue of thousands. Missing GTIN and MPN codes are notes: they are listed apart and the product stays among those without issues.

## The client report

**Export → Client report (PDF)** makes a file to send to the store owner. Page one has the store name, the main numbers and what to fix, in the order a buyer would notice it. The next pages list the products with the amounts from the feed and from the page. Your name and contacts are on every page. See a [sample for a made-up store of 240 products](https://igor-zatochniy.github.io/ecom-feed-auditor/sample-report-en.pdf).

The interface and the reports work in English, Ukrainian and Russian. An HTML report is one file that opens without a server. CSV and JSON exports are there for further work.

## How it finds the product

The auditor looks for a `data-product` block with `data-market` or `data-variant-ready` inside `main`. Without one it reads `Product` and `ProductGroup` from JSON-LD, then microdata.

- **Several pack sizes on one page.** Tea in 50, 100 and 200 g packs costs 160, 300 and 560 UAH, all rows link to one page and the markup shows only 160. Without a SKU, a unique GTIN or a confirmed variant the comparison is skipped for all three rows. [Tests](variants_test.go).
- **Shopify and WooCommerce.** `?variant=2` selects the Shopify variant with ID 2, `?attribute_pa_weight=250g` selects a pack from the WooCommerce form. [WooCommerce Blocks](woocommerce_test.go) are supported. If a redirect loses the choice, the result is `VARIANT_UNKNOWN` and the price is not compared.
- **Two prices for one variant.** The theme says 99.99 USD and a plugin says 44.99 USD for the same pack: the offer gets `SCHEMA_PRICE_CONFLICT` with both amounts and a task for SEO. [Tests](price_conflict_test.go).

On ordinary pages the auditor compares the **price in the markup**. A match does not prove which price the buyer sees. The [full guide](USAGE.md) with all the rules and the API is in Russian.

## Run it

**Windows.** Download `Feed-Auditor.exe` from the [latest release](https://github.com/igor-zatochniy/ecom-feed-auditor/releases/latest), put it in a folder where it can write and double-click it. The [local panel](http://127.0.0.1:8787/) opens in your browser. Choose **New audit**, pick a file and look at the preview. Press Ctrl+C in the server window to stop.

**From source.** You need Go 1.24 or newer. The interface and the examples are built in.

```sh
go test ./...
go run . serve
```

Reports from the command line, without the panel:

```sh
go run . demo -format html -lang en -out report.html
go run . audit -feed fixtures/feed.csv -pages fixtures/pages.json -at 2026-12-10T10:00:00Z -format html -lang en -out report.html
go run . audit -feed fixtures/feed.csv -pages fixtures/pages.json -at 2026-12-10T10:00:00Z -format pdf -lang en -store "Tea Atelier" -author "Your name" -contact "t.me/name, name@example.com" -out report.pdf
```

`-lang` sets the language of an HTML or PDF report. Command line messages and its CSV and JSON exports are in Russian. To get them in English, export from the panel.

## Check the result yourself

The example has **18 rows, 15 findings, 1 note and 3 rows without issues**. Prices were compared for 10 rows and availability for 11.

1. Copy `fixtures/pages.json` and change only `price_minor` of T250C from 34900 to 32900.
2. Run the `audit` command again with your copy and the same time.
3. `PRICE_DIFF` disappears for T250C. `SCHEMA_PRICE_DIFF` appears while `schema_price_minor` is still 34900.

The [tests](scale_test.go) also import 48,250 made-up rows without the network. Accuracy on a real store has to be judged separately.

## Project structure

| Part | Files |
| --- | --- |
| Import and clean-up | [feed.go](feed.go), [encoding.go](encoding.go), [model.go](model.go) |
| Page loading, template, JSON-LD and microdata | [crawler.go](crawler.go), [html.go](html.go), [standard.go](standard.go) |
| Rules and history of changes | [rules.go](rules.go) |
| Client report in PDF | [report_pdf.go](report_pdf.go), [pdf.go](pdf.go), [pdf_font.go](pdf_font.go), [phrases.go](phrases.go) |
| HTTP API, command line and storage | [api.go](api.go), [main.go](main.go), [store.go](store.go) |
| Panel in HTML, CSS and JavaScript, translations | [web/](web/), [web/lang.js](web/lang.js) |
| PostgreSQL | [migrations/001.sql](migrations/001.sql) |

## Limits

One run covers one store and one market. By default only the file is checked, offline. The network mode is switched on by hand and works with a list of allowed HTTPS domains. The program reads the original HTML and does not run the store's JavaScript. Variants that appear only after a script can be checked with prepared JSON snapshots.

It does not sync with Merchant Center, send notifications or run on a schedule, and it never changes products or ads. Its findings are not an official approval status.

## License

[MIT](LICENSE). The Onest font is distributed under the [SIL Open Font License 1.1](web/Onest-OFL.txt).

**Author** [@igor-zatochniy](https://github.com/igor-zatochniy) · [Portfolio and contacts](https://igor-zatochniy.github.io/portfolio/)
