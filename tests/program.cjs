// Starts the built program the way a double click does and checks a Hotline feed in Windows-1251.
// Usage: node tests/program.cjs path/to/Feed-Auditor.exe
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawn } = require("node:child_process");

const site = "http://127.0.0.1:8787";
const api = site + "/v1/projects/local/";
const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

// Node cannot write Windows-1251: letters follow the alphabet from 0xC0, the rest is listed.
function windows1251(text) {
  const extra = { і: 0xb3, ї: 0xbf, є: 0xba, І: 0xb2, Ї: 0xaf, Є: 0xaa };
  return Buffer.from(
    [...text].map((c) => extra[c] ?? (c >= "А" && c <= "я" ? c.charCodeAt(0) - 0x350 : c.charCodeAt(0))),
  );
}
const feed = windows1251(`<?xml version="1.0" encoding="windows-1251"?>
<price><date>2027-01-02 12:00</date><firmName>Чайна</firmName><items><item><id>T250</id><categoryId>2</categoryId>
<vendor>Tea Atelier</vendor><name>Улун молочний, 250 г</name><url>https://tea.example/oolong</url>
<priceRUAH>329.00</priceRUAH><stock>В наявності</stock></item></items></price>`);

async function call(route, body) {
  const headers = { "X-Feed-Auditor": "1" };
  const res = await fetch(api + route, body === undefined ? {} : { method: "POST", headers, body });
  assert.ok(res.ok, route + ": HTTP " + res.status);
  return res;
}
async function ready() {
  for (let i = 0; i < 60; i++) {
    try {
      return await (await fetch(site)).text();
    } catch {
      await sleep(500);
    }
  }
  throw Error("The panel did not open");
}

async function testProgram(file) {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), "feed-auditor-"));
  const program = spawn(path.resolve(file), [], { cwd: folder, stdio: "inherit" });
  const stopped = new Promise((done) => program.once("exit", done));
  try {
    assert.match(await ready(), /src="\/lang\.js"/);
    const [demo] = await (await call("audits")).json();
    assert.equal(demo.status, "completed");
    assert.equal(demo.summary.total, 18);

    const form = new FormData();
    form.set("feed", new Blob([feed]), "hotline.xml");
    form.set("config", JSON.stringify({ source: "Tea" }));
    const preview = await (await call("sources/preview", form)).json();
    assert.deepEqual([preview.format, preview.encoding, preview.warning], ["hotline", "windows-1251", ""]);
    const [offer] = preview.preview;
    assert.equal(offer.title, "Улун молочний, 250 г");
    assert.deepEqual([offer.price_minor, offer.currency, offer.availability], [32900, "UAH", "in_stock"]);

    const { snapshot_id } = await (await call("snapshots", form)).json();
    const { run_id } = await (await call("audits", JSON.stringify({ snapshot_id }))).json();
    let run;
    for (let i = 0; i < 60; i++) {
      run = await (await call("audits/" + run_id)).json();
      if (!["queued", "running"].includes(run.status)) break;
      await sleep(250);
    }
    assert.deepEqual([run.status, run.summary.total, run.summary.failed], ["completed", 1, 0]);
    const report = await (await call("audits/" + run_id + "/export?format=html&lang=en")).text();
    assert.match(report, /<html lang="en">/);
    const pdf = await call(
      "audits/" + run_id + "/export?format=pdf&lang=uk&store=Чайна&author=Igor&contact=t.me/igor",
    );
    assert.equal(pdf.headers.get("content-type"), "application/pdf");
    assert.match(Buffer.from(await pdf.arrayBuffer()).toString("latin1"), /^%PDF-1\.7[^]*%%EOF\n$/);
    assert.ok(fs.existsSync(path.join(folder, "feed-data", "audit_reports", run_id + ".gz")));
    console.log("Program checks passed, version " + run.version);
  } finally {
    program.kill();
    await stopped;
  }
}
testProgram(process.argv[2]).catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
