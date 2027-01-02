// Opens the demo in every language, walks through all tabs and windows and looks for foreign words.
const assert = require("node:assert/strict");
const path = require("node:path");
const fs = require("node:fs");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright");

const demo = path.resolve(__dirname, "../docs/index.html");
const foreign = { uk: /[ыэъё]/i, en: /[а-яёіїєґ]/i };

async function words(page) {
  return page.evaluate(() => {
    const out = [document.title];
    for (const el of document.querySelectorAll("#root, #root *, dialog, dialog *")) {
      for (const name of ["aria-label", "title", "placeholder"]) {
        // A language is always named in itself.
        if (el.hasAttribute(name) && !el.dataset.act?.startsWith("speak-")) out.push(el.getAttribute(name));
      }
      for (const node of el.childNodes) if (node.nodeType === Node.TEXT_NODE) out.push(node.textContent);
    }
    return out.map((v) => v.trim()).filter(Boolean);
  });
}

async function testLanguages() {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_PATH || undefined });
  try {
    const url = pathToFileURL(demo).href;
    const open = async (locale, address = url) => {
      const context = await browser.newContext({ viewport: { width: 1366, height: 840 }, locale });
      const page = await context.newPage();
      page.setDefaultTimeout(10000);
      page.errors = [];
      page.on("pageerror", (e) => page.errors.push(e.message));
      await page.goto(address);
      await page.waitForSelector(".hero, .container");
      return page;
    };
    const language = (page) => page.evaluate(() => document.documentElement.lang);

    for (const [locale, want] of Object.entries({
      "uk-UA": "uk",
      "ru-RU": "uk",
      "en-US": "en",
      "de-DE": "en",
    })) {
      const page = await open(locale);
      assert.equal(await language(page), want, "first language for " + locale);
      await page.context().close();
    }

    for (const lang of ["uk", "en"]) {
      const page = await open("pl-PL", url + "?lang=" + lang);
      const act = (name) => page.click('[data-act="' + name + '"]:visible');
      const look = async (place) => {
        for (const text of await words(page)) {
          assert.doesNotMatch(text, foreign[lang], lang + ", " + place + ": " + text);
        }
      };
      for (const tab of ["overview", "issues", "offers", "variants", "coverage", "history", "settings"]) {
        await act("tab-" + tab);
        await look(tab);
      }
      await act("tab-offers");
      const rows = await page.locator("#rows tbody tr").count();
      assert.equal(rows, 18);
      for (let n = 1; n <= rows; n++) {
        await page.click('#rows tr[data-row="' + n + '"]');
        await look("offer " + n);
        await act("close");
      }
      for (const name of ["help", "about", "export", "search"]) {
        await act(name);
        await look(name);
        await act("close");
      }
      await act("export");
      const [download] = await Promise.all([page.waitForEvent("download"), act("save-csv")]);
      assert.doesNotMatch(fs.readFileSync(await download.path(), "utf8"), foreign[lang], lang + ", CSV");
      await act("export");
      const [json] = await Promise.all([page.waitForEvent("download"), act("save-json")]);
      assert.doesNotMatch(fs.readFileSync(await json.path(), "utf8"), foreign[lang], lang + ", JSON");
      for (const width of [1366, 1024, 830, 390, 360, 320]) {
        await page.setViewportSize({ width, height: 844 });
        const wide = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
        assert.ok(wide <= 0, lang + ": overflow of " + wide + " at " + width);
      }
      assert.deepEqual(page.errors, []);
      await page.context().close();
    }

    // The choice stays after a reload, and filters stay with it.
    const page = await open("uk-UA");
    await page.click('[data-act="tab-issues"]:visible');
    await page.selectOption("select[name=owner]", "Каталог");
    const found = await page.locator("#rows tbody tr").count();
    assert.ok(found > 0);
    await page.click('[data-act="speak-en"]');
    assert.equal(await page.innerText("h1"), "Issues");
    assert.equal(await page.locator("#rows tbody tr").count(), found);
    assert.equal(await page.evaluate(() => document.activeElement.dataset.act), "speak-en");
    await page.reload();
    assert.equal(await language(page), "en");
    assert.deepEqual(page.errors, []);

    // A report for a client opens in the language of its author, and Russian is there for it.
    const copy = path.join(fs.mkdtempSync(path.join(require("node:os").tmpdir(), "feed-")), "report.html");
    const report = fs
      .readFileSync(demo, "utf8")
      .replace('<html lang="uk">', '<html lang="ru">')
      .replace('"demo":true', '"demo":false');
    fs.writeFileSync(copy, report);
    const sent = await open("en-US", pathToFileURL(copy).href);
    assert.equal(await language(sent), "ru");
    assert.equal(await sent.innerText("h1"), "Сводка аудита");
    await sent.click('[data-act="speak-uk"]');
    assert.equal(await sent.innerText("h1"), "Зведення аудиту");
    assert.deepEqual(sent.errors, []);
    console.log("Language checks passed");
  } finally {
    await browser.close();
  }
}
testLanguages().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
