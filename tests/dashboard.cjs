// Run with Node.js and Playwright's Chromium. Does not connect to a store.
const assert = require("node:assert/strict");
const path = require("node:path");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright");

async function testDashboard() {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_PATH || undefined });
  try {
    const page = await browser.newPage({ viewport: { width: 1366, height: 840 }, locale: "ru-RU" });
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    page.setDefaultTimeout(10000);
    await page.goto(pathToFileURL(path.resolve(__dirname, "../docs/index.html")).href);
    await page.waitForSelector(".hero");
    const act = (name) => page.click('[data-act="' + name + '"]:visible');
    await page.evaluate(() => {
      const r = window.REPORT;
      const clean = r.results.find((x) => x.offer.id === "T100");
      r.results = Array.from({ length: 36 }, (_, index) => {
        const copy = structuredClone(clean);
        const n = index + 1;
        Object.assign(copy.offer, {
          row: n,
          id: n === 36 ? "CODE" : "CODE-" + n,
          sku: "PRODUCT-" + n,
          brand: n % 2 === 0 ? "2026" : "file",
          category: n % 2 === 0 ? "0" : "2",
        });
        copy.page.sku = copy.offer.sku;
        return copy;
      });
      r.done = 36;
      r.summary = {
        ...r.summary,
        total: 36,
        failed: 0,
        review: 0,
        clean: 36,
        unknown: 0,
        issues: 0,
        price_diff: 0,
        matched: 36,
        compared: 36,
        pages: 36,
        stock: 36,
      };
      Object.assign(r.results[0].page, {
        schema_note: "Multiple offers",
        schema_price_minor: 5000,
        schema_currency: "UAH",
      });
    });
    await act("tab-overview");
    await act("tab-offers");
    const read = (name) => page.inputValue('select[name="' + name + '"]');
    assert.equal(await read("brand"), "");
    assert.equal(await read("category"), "");
    assert.equal(await page.innerText("select[name=brand] option[value=file]"), "file");
    await page.selectOption("select[name=category]", "0");
    assert.equal(await page.locator("#rows tbody tr").count(), 18);
    await act("reset");
    await act("next");
    assert.equal(await page.locator("#rows tbody tr").count(), 6);
    await page.keyboard.press("Control+k");
    await page.fill("#find", "CODE");
    await page.press("#find", "Enter");
    assert.match(await page.innerText("dialog h2"), /^CODE ·/);
    await act("close");
    await act("tab-overview");
    await act("metric-prices");
    assert.equal(await read("rule"), "PRICE_DIFF");
    assert.equal(await page.locator("#rows tbody tr").count(), 0);
    await act("tab-offers");
    await page.click('tr[data-row="1"]');
    assert.doesNotMatch(await page.innerText(".priceCompare"), /JSON-LD/);
    assert.match(await page.innerText("dialog"), /Multiple offers/);
    await act("close");
    for (const width of [1440, 1024, 830, 390, 360]) {
      await page.setViewportSize({ width, height: 844 });
      assert.ok(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1),
        "Overflow at " + width,
      );
    }
    assert.deepEqual(errors, []);
    console.log("Dashboard checks passed");
  } finally {
    await browser.close();
  }
}
testDashboard().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
