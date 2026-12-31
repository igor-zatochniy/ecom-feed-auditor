// Browser tests for run transitions. All application requests are handled locally.
const { chromium } = require("playwright");
const path = require("node:path");
const assert = require("node:assert/strict");
async function run() {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_PATH || undefined });
  try {
    const p = await browser.newPage({ viewport: { width: 1366, height: 900 } });
    p.setDefaultTimeout(15000);
    const errors = [];
    p.on("pageerror", (e) => errors.push(e.message));
    const expect = (condition, message) => {
      if (!condition) errors.push(message);
    };
    const ready = {
      run_id: "old",
      config: {
        source: "Original",
        format: "csv",
        mode: "file",
        kind: "full",
        market: "UA",
        locale: "uk-UA",
        currency: "UAH",
      },
      version: "1.2.1",
      status: "completed",
      summary: {
        total: 1,
        clean: 1,
        unknown: 0,
        issues: 0,
        review: 0,
        failed: 0,
        compared: 0,
        stock: 0,
        matched: 0,
        pages: 0,
        price_diff: 0,
      },
      done: 1,
      results: [{ offer: { id: "old-product", sku: "old", row: 1 }, findings: [] }],
    };
    const next = {
      ...ready,
      run_id: "next",
      config: { ...ready.config, source: "Another shop" },
      done: 0,
      status: "running",
      summary: { ...ready.summary, clean: 0 },
    };
    let latest = ready;
    let releasePreview, releaseRecheck;
    const previewGate = new Promise((resolve) => {
      releasePreview = resolve;
    });
    const recheckGate = new Promise((resolve) => {
      releaseRecheck = resolve;
    });
    const web = path.resolve(__dirname, "../web");
    await p.route("**/*", async (route) => {
      const pathname = new URL(route.request().url()).pathname;
      const send = (data, status = 200) => route.fulfill({ json: data, status });
      if (pathname.endsWith("/audits")) return send(latest === ready ? [ready] : [latest, ready]);
      if (pathname.endsWith("/old/report")) return send(ready);
      if (pathname.endsWith("/next/report")) return send({ error: "Сохранённый отчёт повреждён" }, 500);
      if (pathname.endsWith("/old/recheck")) {
        await recheckGate;
        latest = next;
        return send(next, 202);
      }
      if (pathname.endsWith("/next/cancel")) {
        next.status = "cancelled";
        return send({}, 202);
      }
      if (pathname.endsWith("/sources/preview")) {
        await previewGate;
        return send({
          format: "csv",
          headers: ["oldId"],
          preview: [{ id: "previous-file", raw: { oldId: "previous-file" } }],
        });
      }
      if (pathname === "/" || /^\/[a-z.-]+(woff2|js|css|svg)$/.test(pathname))
        return route.fulfill({ path: path.join(web, pathname === "/" ? "index.html" : pathname.slice(1)) });
      return route.abort();
    });
    const act = (a) => p.click('[data-act="' + a + '"]:visible');
    const open = async () => {
      await p.goto("http://localhost/");
      await p.waitForSelector("#root > *");
    };
    await open();
    await act("new");
    const upload = (name) =>
      p.setInputFiles('input[name="feed"]', {
        name,
        mimeType: "text/csv",
        buffer: Buffer.from("id\n" + name),
      });
    await upload("old.csv");
    await Promise.all([p.waitForRequest("**/sources/preview"), act("preview")]);
    await upload("new.csv");
    releasePreview();
    await p.waitForSelector('[data-act="preview"]:enabled');
    expect(!(await p.locator("#preview table").count()), "preview belongs to the previous file");
    expect(!(await p.locator("#map select").count()), "stale column mappings");
    await act("close");
    await Promise.all([p.waitForRequest("**/old/recheck"), act("recheck")]);
    expect(
      !(await p.locator('[data-act="export"]:visible').count()),
      "old export accessible during recheck request",
    );
    expect(!(await p.locator(".hero:visible").count()), "old summary still active during recheck request");
    releaseRecheck();
    await p.waitForSelector('[data-act="stop-next"]');
    await p.keyboard.press("Control+k");
    expect(!(await p.locator("#find").count()), "search opened on old report during recheck");
    if (await p.locator("dialog[open]").count()) await act("close");
    await act("stop-next");
    await p.waitForSelector(".cancelled");
    expect(
      !(await p.locator('[data-act="export"]:enabled').count()),
      "export offered for cancelled run without a report",
    );
    next.status = "failed";
    next.reason = "Unexpected shutdown";
    await open();
    expect(!(await p.locator('[data-act="export"]:enabled').count()), "export offered for failed run");
    next.status = "completed";
    next.done = 1;
    await open();
    expect(
      (await p.innerText("#root")).includes("Сохранённый отчёт повреждён"),
      "cannot see storage failure",
    );
    expect(!!(await p.locator('[data-act="tab-history"]').count()), "history inaccessible after read error");
    if (await p.locator('[data-act="tab-history"]').count()) {
      await act("tab-history");
      await p.click('tr[data-run="old"]');
      await p.waitForSelector(".hero");
    }
    assert.deepEqual(errors, []);
    console.log("Run transitions, recovery and preview checks passed");
  } finally {
    await browser.close();
  }
}
run().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
