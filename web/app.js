"use strict";
const $ = (s) => document.querySelector(s),
  root = $("#root"),
  modal = $("#modal"),
  api = "/v1/projects/local/",
  offline = !!window.REPORT;
const esc = (s) =>
  String(s ?? "").replace(
    /[&<>"']/g,
    (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c],
  );
const paths = {
  overview: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  issues: "M12 3 2 20h20L12 3Z M12 9v4m0 3v.3",
  offers: "m12 2 9 5v10l-9 5-9-5V7z M3 7l9 5 9-5m-9 5v10M7.5 4.5l9 5",
  variants: "M6 3v12a4 4 0 0 0 4 4h5M6 10h8a4 4 0 0 0 4-4V4 M3 3h6v4H3z M15 16h6v6h-6z M15 2h6v5h-6z",
  coverage: "M3 20V4m0 16h18M7 16v-4m5 4V6m5 10V9",
  history: "M3 11a9 9 0 1 1 2 7M3 4v7h6m3-4v6l4 2",
  settings: "M3 6h12m4 0h2M3 12h3m4 0h11M3 18h9m4 0h5 M15 4h4v4h-4z M6 10h4v4H6z M12 16h4v4h-4z",
  download: "M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5",
  plus: "M12 4v16M4 12h16",
  right: "m9 6 6 6-6 6",
  arrow: "M4 12h16m-6-6 6 6-6 6",
  close: "m6 6 12 12M18 6 6 18",
  refresh: "M3 11a9 9 0 0 1 16-5l2 3M21 3v6h-6M21 13a9 9 0 0 1-16 5l-2-3m0 6v-6h6",
  check: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0m-13 0 3 3 5-6",
  shop: "M3 9 5 3h14l2 6M5 12v9h14v-9M3 9a3 3 0 1 0 6 0 3 3 0 0 0 6 0 3 3 0 1 0 6 0H3M10 21v-6h4v6",
  tag: "M3 3h9l10 10-9 9L3 12z M8 8h.1",
  file: "M6 2h8l5 5v15H5V2z M14 2v6h5M9 13h6M9 17h5",
  help: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0m-12-2a3 3 0 1 1 4 3l-1 1m0 3v.2",
};
const icon = (n, cl = "") =>
  '<svg class="' +
  cl +
  '" viewBox="0 0 24 24" aria-hidden="true" stroke="currentColor" fill="none" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.75"><path d="' +
  paths[n] +
  '"/></svg>';
const tabs = {
  overview: "Сводка",
  issues: "Проблемы",
  offers: "Предложения",
  variants: "Вариации",
  coverage: "Покрытие",
  history: "История",
  settings: "Настройки",
};
const labels = {
  completed: "Завершён",
  running: "Идёт проверка",
  queued: "В очереди",
  partial: "Частично",
  failed: "Сбой",
  cancelled: "Остановлен",
  FAIL: "Ошибка",
  REVIEW: "Проверить",
  UNKNOWN: "Нет данных",
  SKIPPED: "Пропущено",
  PASS: "Совпадает",
  exact: "Совпадает",
  wrong: "Другой SKU",
  unknown: "Нет данных",
  ambiguous: "Неоднозначно",
  skipped: "Пропущено",
  CLEAN: "Без замечаний",
  COMPARED: "Сверенные цены",
  first: "Первый запуск",
  not_compared: "Без сравнения",
  persistent: "Сохраняется",
  fixed: "Исправлено",
  new: "Новое",
  returned: "Вернулось",
  unconfirmed: "Не подтверждено",
  file: "Только фид",
  pages: "Снимки JSON",
  web: "Проверка сайта",
  in_stock: "В наличии",
  out_of_stock: "Нет в наличии",
  preorder: "Предзаказ",
  backorder: "Под заказ",
};
const label = (x) => (Object.hasOwn(labels, x) ? labels[x] : x);
const badge = (x, v) => '<span class="badge ' + esc(x) + '">' + esc(v || label(x)) + "</span>";
const act = (a, text, i, cl = "") =>
  '<button type="button" data-act="' + a + '" class="' + cl + '">' + (i ? icon(i) : "") + text + "</button>";
const fmt = (n) => Number(n).toLocaleString("ru-RU"),
  pct = (n, d) =>
    d ? ((n / d) * 100).toLocaleString("ru-RU", { maximumFractionDigits: 1 }) + "%" : "нет данных";
const money = (v, c) =>
  v == null
    ? "—"
    : (v / 100).toLocaleString("ru-RU", { minimumFractionDigits: 2, maximumFractionDigits: 2 }) +
      " " +
      (c || "");
const date = (v) =>
  v
    ? new Date(v)
        .toLocaleString("ru-RU", {
          timeZone: "UTC",
          year: "numeric",
          month: "short",
          day: "numeric",
          hour: "2-digit",
          minute: "2-digit",
        })
        .replace(" г.", "") + " UTC"
    : "—";
const kv = (obj) =>
  "<dl>" +
  Object.entries(obj)
    .map(
      ([k, v]) => "<div><dt>" + esc(k) + "</dt><dd>" + esc(v == null || v === "" ? "—" : v) + "</dd></div>",
    )
    .join("") +
  "</dl>";
const table = (h, rows) =>
  '<div class="scroll"><table><thead><tr>' +
  h.map((x) => "<th>" + x + "</th>").join("") +
  "</tr></thead><tbody>" +
  rows.join("") +
  "</tbody></table></div>";
const pick = (name, items, def) =>
  '<select name="' +
  name +
  '">' +
  Object.entries(items)
    // Integer-like keys precede other properties in JS, including the default option.
    .sort(([a], [b]) => Number(b === "") - Number(a === ""))
    .map(
      ([k, v]) =>
        '<option value="' + esc(k) + '" ' + (def === k ? "selected" : "") + ">" + esc(v) + "</option>",
    )
    .join("") +
  "</select>";
let r,
  historyList = [],
  tab = "overview",
  all = [],
  listPage = 1,
  filters = {},
  ticker,
  loadSequence = 0;
const toast = (msg) => {
  $("#toast").textContent = msg;
  setTimeout(() => ($("#toast").textContent = ""), 5000);
};
async function call(path, body) {
  let res = await fetch(
    api + path,
    body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "X-Feed-Auditor": "1" },
          body: body instanceof FormData ? body : JSON.stringify(body),
        },
  );
  let v = await res.json();
  if (!res.ok) throw Error(v.error || "Ошибка запроса");
  return v;
}
function dialog(title, body, drawer = false) {
  modal.className = drawer ? "drawer" : "";
  modal.innerHTML =
    '<div class="cardhead"><h2>' +
    esc(title) +
    '</h2><button data-act="close" aria-label="Закрыть">' +
    icon("close") +
    '</button></div><div class="inside">' +
    body +
    "</div>";
  if (!modal.open) modal.showModal();
  modal.scrollTop = 0;
}
Object.assign(paths, {
  search: "M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0ZM15.5 15.5 21 21",
  calendar: "M5 5h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2ZM7 3v4M17 3v4M3 10h18",
  layers: "m12 3 10 5.5-10 5.4L2 8.5Zm-10 10 10 5 10-5M2 17l10 5 10-5",
  launch: "M5 19 19 5M6 5h13v13",
  menu: "M3 6h18M3 12h18M3 18h18",
  down: "m6 9 6 6 6-6",
  info: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 11v5m0-9v.1",
  globe: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3c-5 4-5 14 0 18 5-4 5-14 0-18Z",
  split: "M4 6h15m-4-4 4 4-4 4M20 18H5m4-4-4 4 4 4",
  leaf: "M5 18C-1 6 15 8 20 3c1 14-5 19-13 16m-4 3L15 10",
  broken:
    "M8 15 6 17a3.5 3.5 0 0 0 5 5l4-4m2-9 2-2a3.5 3.5 0 0 0-5-5l-4 4M3 10l3 1M6 5l2 2m10 6 3 1m-5 3 2 2",
  compare: "M5 4v16M3 7l2-3 2 3M12 7h9M12 12h6M12 17h4",
  bookmark: "M6 3h12v18l-6-4-6 4z",
  panel: "M3 4h18v16H3zM9 4v16",
  bars: "M4 19v-4m5 4V9m5 10V5m5 14v-7",
  variants:
    "M5 3a3 3 0 1 0 0 6 3 3 0 0 0 0-6M19 3a3 3 0 1 0 0 6 3 3 0 0 0 0-6M5 15a3 3 0 1 0 0 6 3 3 0 0 0 0-6M5 9v6m0-1c0-6 14 0 14-5",
  overview: "M4 3h6v8H3V4zM14 3h6l1 1v4h-7zM3 15h7v6H4l-1-1zM14 12h7v8l-1 1h-6z",
});
const repo = "https://github.com/igor-zatochniy/ecom-feed-auditor";
const logo = `<svg viewBox="0 0 36 36" fill="none" aria-hidden="true">
<path fill="#036E58" d="M2 31 11 6a4 4 0 0 1 4-3h20l-2.8 7H18l-7.5 21Z"/>
<path fill="#10A47D" d="m14 14 15.5 0-2.6 7H11.5Z"/><path fill="#44CA99" d="M10 25h11.5l-2.7 6H8Z"/>
</svg>`;
const toolButton = (a, i, title, cl = "") =>
  `<button class="tool ${cl}" data-act="${a}" title="${esc(title)}" aria-label="${esc(title)}">${icon(i)}</button>`;
function navLinks() {
  return Object.entries(tabs)
    .filter(([k]) => !r.unavailable || ["overview", "history", "settings"].includes(k))
    .map(
      ([k, v]) =>
        (k === "overview"
          ? '<div class="navlabel">Аудит</div>'
          : k === "coverage"
            ? '<div class="navlabel">Аналитика</div>'
            : k === "settings"
              ? '<div class="navline"></div>'
              : "") +
        act(
          "tab-" + k,
          v + (k === "issues" ? "<b>" + fmt(r.summary.issues) + "</b>" : ""),
          k,
          k === tab ? "active" : "",
        ),
    )
    .join("");
}
function navFooter() {
  return `<footer>${act("help", "Как читать отчёт", "help", "sidebutton")}
    <a class="byline" href="${repo}" target="_blank" rel="noreferrer">
    <span class="avatar">IZ</span><span><strong>Igor Zatochniy</strong><small>GitHub · v${esc(r.version)}</small></span>${icon("launch")}</a></footer>`;
}
function render() {
  const c = r.config,
    z = r.summary;
  const title = tab === "overview" ? "Сводка аудита" : tabs[tab];
  const brand = `<button class="logo" data-act="tab-overview">${logo}Feed Auditor</button>`;
  const project = `<button class="workspace" data-act="tab-settings"><span class="avatar">${icon(r.demo ? "leaf" : "shop")}</span>
 <span class="source"><strong>${esc(c.source)}</strong><small>${esc([c.market, c.locale, c.currency].join(" · "))}</small></span>${icon("right")}</button>`;
  root.innerHTML = `<aside>${brand}${project}<nav aria-label="Основное меню">${navLinks()}</nav>${navFooter()}</aside>
 <main>
  <header class="top">
   <div class="mobilebar">${toolButton("menu", "menu", "Меню")}${brand}</div>
   <div class="breadcrumb">${icon("layers")}<button data-act="tab-history">Аудиты</button>${icon("right")}<strong>${esc(c.source)}</strong></div>
   ${r.demo ? badge("demo", "Демо") : ""}
   <div class="push actions">${r.unavailable ? "" : `<button data-act="search" class="quick" aria-label="Поиск">${icon("search")}<span>Поиск по отчёту</span><kbd>Ctrl K</kbd></button>`}
   ${toolButton("help", "help", "Справка")}</div>
  </header>
  <div class="container"><div class="heading">
   <div class="titleblock"><div class="row wrap"><h1>${title}</h1>${badge(r.status)}</div>
    <div class="meta">${icon("calendar")}<span>${esc(date(r.started))}</span><i></i><span>${esc(c.format.toUpperCase())} · ${c.kind === "delta" ? "Изменения" : "Полный фид"}</span><i></i><span>${esc(label(c.mode))}</span></div>
   </div>
   <div class="actions">${offline ? "" : toolButton("recheck", "refresh", "Перепроверить этот аудит")}
    ${r.unavailable ? "" : act("export", "Экспорт", "download", offline && !r.demo ? "primary" : "")}
    ${offline ? (r.demo ? act("about", "О проекте " + icon("launch"), "", "primary") : "") : act("new", "Новый аудит", "plus", "primary")}
   </div>
  </div>
  ${r.reason ? '<div class="notice warn">' + esc(r.reason) + "</div>" : ""}
  ${r.history_warning ? '<div class="notice warn">' + esc(r.history_warning) + "</div>" : ""}
  <div id="content"></div>
  <p class="fine">${r.demo ? "В демо использованы вымышленные товары. " : ""}Статусы Merchant Center не запрашивались.</p></div>
 </main>`;
  r.results = r.results || [];
  all = r.results
    .flatMap((x) => x.findings.map((f) => ({ x, f })))
    .sort((a, b) => a.f.priority.localeCompare(b.f.priority) || a.x.offer.row - b.x.offer.row);
  const el = $("#content");
  if (tab === "overview")
    el.innerHTML = r.unavailable
      ? '<section class="card panel"><h2>Отчёт недоступен</h2><p class="sub">Откройте предыдущий аудит или запустите проверку заново.</p>' +
        act("tab-history", "История запусков", "history") +
        "</section>"
      : overview();
  if (["issues", "offers", "variants"].includes(tab)) {
    el.innerHTML = listing();
    updateTable();
  }
  if (tab === "history") el.innerHTML = historyView();
  if (tab === "coverage") el.innerHTML = coverage();
  if (tab === "settings") el.innerHTML = settings();
  if (tab === "history" || tab === "coverage") labelColumns(el);
}
function labelColumns(root) {
  for (const select of root.closest(".results")?.querySelectorAll(".filters select") || []) {
    select.setAttribute("aria-label", select.querySelector('option[value=""]').textContent);
  }
  for (const table of root.querySelectorAll("table")) {
    const names = Array.from(table.querySelectorAll("thead th"), (h) => h.textContent);
    for (const row of table.querySelectorAll("tbody tr")) {
      Array.from(row.cells).forEach((cell, i) => (cell.dataset.label = names[i] || ""));
    }
  }
}
// Decorative linework, independent of the feed values.
function filaments() {
  const paths = Array.from({ length: 68 }, (_, i) => {
    const t = i / 67;
    const d = `M-15 ${161 - 47 * t} C88 ${206 - 122 * t} ${91 + 80 * t} ${14 + 105 * t} 207 ${95 - 40 * t} S${348 - 30 * t} ${133 - 155 * t} 486 ${-9 + 148 * t}`;
    return `<path d="${d}" opacity="${0.27 + 0.64 * Math.pow(Math.sin(t * Math.PI), 1.2)}"/>`;
  }).join("");
  const lines = Array.from(
    { length: 24 },
    (_, i) =>
      `<path d="M 35 ${162 + i} Q 151 ${39 + i * 4} 246 ${117 + i} T 488 ${11 + i * 2}" opacity="${0.26 - i * 0.008}"/>`,
  ).join("");
  return `<svg class="art" aria-hidden="true" viewBox="0 0 465 180" preserveAspectRatio="none" fill="none">
 <defs>
 <linearGradient id="ribbon"><stop stop-color="#0ED19A" stop-opacity="0"/><stop offset=".32" stop-color="#26d8a0" stop-opacity=".55"/><stop offset=".67" stop-color="#BDFFB8"/><stop offset="1" stop-color="#32e1ca"/></linearGradient>
 <pattern id="dust" patternUnits="userSpaceOnUse" width="18" height="17"><circle cx="2" cy="2" r=".75" fill="#aeffdb" opacity=".32"/></pattern>
 <radialGradient id="fog"><stop stop-color="#77ffbe" stop-opacity=".22"/><stop offset="1" stop-color="#17cb92" stop-opacity="0"/></radialGradient>
 </defs>
 <rect width="100%" height="100%" fill="url(#dust)"/><ellipse cx="315" cy="70" rx="170" ry="92" fill="url(#fog)"/>
 <g stroke="url(#ribbon)" stroke-width=".78">${paths}</g><g stroke="url(#ribbon)" stroke-width=".7">${lines}</g>
 </svg>`;
}
const segmentData = () => {
  const z = r.summary;
  let parts = [
    ["С ошибками", z.failed, "#F27965", "FAIL"],
    ["Проверить", z.review, "#F3BA58", "REVIEW"],
    ["Нет данных", z.unknown, "#94A6C2", "UNKNOWN"],
    ["Без замечаний", z.clean, "#14AA83", "CLEAN"],
  ];
  if (z.total > r.done) parts.push(["Пропущено", z.total - r.done, "#dae2e7", "NOT_RUN"]);
  return parts;
};
function donut() {
  const parts = segmentData(),
    total = r.summary.total;
  let offset = 0;
  const arcs = parts
    .map(([, v, col, code]) => {
      if (!v || !total) return "";
      const n = (100 * v) / total,
        gap = n === 100 ? 0 : Math.min(0.85, n * 0.16);
      const arc = `<circle data-segment="${code}" cx="80" cy="80" r="65" stroke="${col}" pathLength="100" stroke-width="22" stroke-dasharray="${n - gap} ${100 - n + gap}" stroke-dashoffset="-${offset + gap / 2}"/>`;
      offset += n;
      return arc;
    })
    .join("");
  return `<div class="card panel statuses"><div class="row between"><h2>Статус предложений</h2>${toolButton("help", "info", "Как считаются статусы")}</div>
 <div class="chart"><div class="ring">
 <svg viewBox="0 0 160 160" fill="none" aria-hidden="true">${arcs}</svg>
 <div class="ringtext"><strong>${pct(r.summary.failed, total)}</strong><small>с ошибками</small></div>
 </div>
 <div class="legend">${parts
   .map(
     ([
       t,
       n,
       col,
       code,
     ]) => `<button data-segment="${code}" data-act="status-${code}" ${n === 0 || code === "NOT_RUN" ? "disabled" : ""}>
 <span class="dot" style="background:${col}"></span><span>${t}</span><b>${fmt(n)}</b><small>${pct(n, total)}</small></button>`,
   )
   .join("")}</div></div></div>`;
}
function overview() {
  const z = r.summary,
    total = z.total;
  const kpis = [
    ["Цены сверены", z.compared, "metric-compared", "check"],
    ["С ошибками", z.failed, "status-FAIL", "issues"],
    ["Цена отличается", z.price_diff, "metric-prices", "tag"],
  ];
  const bars = [
    ["Статус страницы", z.pages],
    ["Вариант товара", z.matched],
    ["Цена", z.compared],
    ["Наличие", z.stock],
  ];
  return `<div class="overview-grid">
 <section class="card hero kpis">
  ${filaments()}
  <button data-act="tab-offers" class="kpi intro"><span class="lead">${icon("offers")} Предложений в фиде</span><span class="big">${fmt(total)}</span></button>
  <div class="stats">${kpis.map(([name, num, key, i]) => `<button class="kpi" data-act="${key}"><span>${icon(i)}${name}</span><b class="big${num >= 10000 ? " large" : ""}">${fmt(num)}</b></button>`).join("")}</div>
 </section>
 ${donut()}
 </div>
 <div class="lower-grid">
 <section class="card priorities"><div class="cardhead"><h2>Приоритетные проблемы</h2>${act("tab-issues", "Все " + fmt(z.issues) + " " + icon("arrow"), "", "plain")}</div>
 ${issueTable(all.slice(0, 5), true)}</section>
 <section class="card panel coverage"><div class="row between"><h2>Охват проверок</h2>${toolButton("tab-coverage", "launch", "Подробное покрытие")}</div>
 <div class="bars">${bars
   .map(
     ([
       t,
       n,
     ]) => `<div class="baritem"><div class="row"><span>${t}</span><small>${fmt(n)} / ${fmt(total)}</small><b>${pct(n, total)}</b></div>
 <div class="track"><div style="width:${total ? (n / total) * 100 : 0}%"></div></div></div>`,
   )
   .join("")}</div>
 ${act("tab-coverage", "Подробный отчёт " + icon("arrow"), "", "wide")}
 </section></div>`;
}
function problemIcon(rule) {
  if (rule.startsWith("VARIANT")) return "split";
  if (rule.includes("PRICE")) return "tag";
  if (rule.includes("STOCK")) return "offers";
  if (rule.includes("CURRENCY") || rule.includes("LANG")) return "globe";
  if (rule.includes("PAGE") || rule.includes("IMAGE")) return "broken";
  return "file";
}
function issueTable(list, compact = false) {
  if (!list.length)
    return '<div class="empty">' + icon("check") + "<p>По выбранным условиям замечаний нет.</p></div>";
  return table(
    ["Проблема", "Предложение", "Приоритет", ...(compact ? [] : ["Ответственный", "Статус"]), ""],
    list.map(
      ({ x, f }) => `<tr data-row="${x.offer.row}">
 <td><button class="problem" data-row="${x.offer.row}"><span class="picon ${problemIcon(f.rule)}">${icon(problemIcon(f.rule))}</span>
 <span class="problemText"><b>${esc(f.title)}</b><code>${esc(f.rule)}</code></span></button></td>
 <td class="offer"><b>${esc(x.offer.id || "—")}</b><small>${esc(x.offer.title)}</small></td>
 <td class="prio">${badge(f.priority)}</td>
 ${compact ? "" : `<td>${esc(f.owner)}</td><td>${badge(f.outcome)}</td>`}
 <td class="to">${icon("right", "chev")}</td></tr>`,
    ),
  );
}

function rowState(x) {
  const flags = new Set(x.findings.map((f) => f.outcome));
  if (flags.has("FAIL")) return "FAIL";
  if (flags.has("UNKNOWN") || (r.config.mode === "web" && !x.page)) return "UNKNOWN";
  if (flags.has("REVIEW")) return "REVIEW";
  return "CLEAN";
}
function openList(next, selection) {
  tab = next;
  listPage = 1;
  filters = selection;
  render();
  window.scrollTo(0, 0);
}
function searchDialog() {
  dialog(
    "Поиск по отчёту",
    `<div class="searchfield">${icon("search")}<input id="find" placeholder="Товар, SKU или правило" aria-label="Поиск по товарам и правилам" autocomplete="off"></div><div id="matches"></div>`,
  );
  const input = $("#find");
  const results = () => {
    const q = input.value.trim().toLowerCase();
    const ids = [],
      skus = [],
      other = [];
    const limit = 9;
    for (const x of r.results) {
      if (!q && x.findings.length === 0) continue;
      const o = x.offer;
      const group = q && o.id.toLowerCase() === q ? ids : q && o.sku.toLowerCase() === q ? skus : other;
      if (group.length >= limit) continue;
      const f = x.findings.find((f) => (f.title + " " + f.rule).toLowerCase().includes(q));
      if (
        group === other &&
        !f &&
        ![o.title, o.id, o.sku, o.brand, o.group].join(" ").toLowerCase().includes(q)
      )
        continue;
      group.push(
        `<button class="match" data-row="${o.row}"><span class="picon">${icon(f ? problemIcon(f.rule) : "offers")}</span><span><b>${esc(o.id)} · ${esc(o.title)}</b><small>${esc(f?.title || o.sku || "Строка " + o.row)}</small></span>${icon("right")}</button>`,
      );
      if (ids.length === limit || (!q && other.length === limit)) break;
    }
    const matches = [...ids, ...skus, ...other].slice(0, limit);
    $("#matches").innerHTML = matches.length
      ? '<div class="navlabel">' + (q ? "Результаты" : "С замечаниями") + "</div>" + matches.join("")
      : '<div class="empty">Совпадений нет</div>';
  };
  input.oninput = results;
  input.onkeydown = (e) => {
    if (e.key === "Enter") $("#matches button")?.click();
  };
  results();
  input.focus();
}
document.addEventListener("keydown", (e) => {
  if (
    (e.ctrlKey || e.metaKey) &&
    (e.code === "KeyK" || e.key.toLowerCase() === "k") &&
    !modal.open &&
    r &&
    !r.unavailable
  ) {
    e.preventDefault();
    searchDialog();
  }
});
modal.addEventListener("click", (e) => {
  if (e.target !== modal) return;
  const box = modal.getBoundingClientRect();
  if (e.clientX < box.left || e.clientX > box.right || e.clientY < box.top || e.clientY > box.bottom)
    modal.close();
});
function highlightSegment(e) {
  const el = e.target.closest(".legend button[data-segment]");
  if (!el) return;
  const reset = ["mouseout", "focusout"].includes(e.type);
  const [text, n] = segmentData().find((v) => v[3] === (reset ? "FAIL" : el.dataset.segment));
  $(".ringtext strong").textContent = pct(n, r.summary.total);
  $(".ringtext small").textContent = text.toLowerCase();
  document
    .querySelectorAll(".ring circle")
    .forEach((c) => (c.style.opacity = reset || c.dataset.segment === el.dataset.segment ? 1 : 0.26));
}
for (const event of ["mouseover", "mouseout", "focusin", "focusout"])
  document.addEventListener(event, highlightSegment);
function pageSource(p) {
  if (p.source === "json-ld") return "JSON-LD";
  if (p.source === "microdata") return "microdata";
  if (p.source === "woocommerce-blocks") return "WooCommerce Blocks";
  if (p.status !== 200) return "—";
  if (r.config.mode === "pages") return "Снимок JSON";
  return p.unready && !p.market ? "—" : "Шаблон";
}
function priceSummary(x) {
  const o = x.offer,
    p = x.page;
  if (!p || x.variant !== "exact" || p.price_note || x.effective_minor == null || p.price_minor == null)
    return "";
  const rows = [
    ["Фид", x.effective_minor, o.currency],
    [p.source ? pageSource(p) : "На сайте", p.price_minor, p.currency],
  ];
  if (p.schema_price_minor != null && !p.schema_note)
    rows.push(["JSON-LD", p.schema_price_minor, p.schema_currency]);
  return `<section class="priceCompare" style="--n:${rows.length}">${rows.map(([name, value, currency]) => `<div><small>${name}</small><b>${esc(money(value, currency))}</b></div>`).join("")}</section>`;
}

function listing() {
  let available = [
    ["brand", "Все бренды", r.results.map((x) => x.offer.brand)],
    ["category", "Все категории", r.results.map((x) => x.offer.category)],
  ];
  if (tab === "issues")
    available.unshift(
      ["rule", "Все правила", all.map((x) => x.f.rule)],
      ["outcome", "Все статусы", all.map((x) => x.f.outcome)],
      ["owner", "Все владельцы", all.map((x) => x.f.owner)],
      ["priority", "Приоритет", all.map((x) => x.f.priority)],
    );
  else {
    available.unshift(["variant", "Все варианты", r.results.map((x) => x.variant)]);
    available.unshift(["rowState", "Все статусы", ["FAIL", "REVIEW", "UNKNOWN", "CLEAN"]]);
    available.unshift(["price_state", "Проверка цен", ["COMPARED", "PASS", "FAIL", "UNKNOWN", "SKIPPED"]]);
  }
  return (
    '<div class="card results ' +
    tab +
    '"><div class="filters"><input aria-label="Поиск" name="q" placeholder="Поиск по ID, SKU, названию…">' +
    available
      .map(([k, t, values]) => {
        const options = new Set(values.filter(Boolean));
        if (filters[k]) options.add(filters[k]);
        const literal = k === "brand" || k === "category";
        const entries = [...options].sort().map((s) => [s, literal ? s : label(s)]);
        return pick(k, { "": t, ...Object.fromEntries(entries) }, filters[k]);
      })
      .join("") +
    act("reset", "Сбросить", "", "plain") +
    '</div><div id="rows"></div></div>'
  );
}
function updateTable() {
  let list = tab === "issues" ? all : r.results.map((x) => ({ x, f: {} }));
  list = list.filter(({ x, f }) => {
    let o = x.offer;
    if (
      filters.q &&
      ![o.id, o.title, o.sku, o.group, f.title, f.rule]
        .join(" ")
        .toLowerCase()
        .includes(filters.q.toLowerCase())
    )
      return false;
    return Object.entries(filters).every(
      ([k, v]) =>
        !v ||
        k === "q" ||
        (k === "rowState" && rowState(x) === v) ||
        (k === "price_state" && v === "COMPARED" && ["PASS", "FAIL"].includes(x.price_state)) ||
        [o[k], x[k], f[k]].includes(v),
    );
  });
  const n = list.length,
    pages = Math.max(1, Math.ceil(n / 30));
  listPage = Math.max(1, Math.min(pages, listPage));
  list = list.slice((listPage - 1) * 30, listPage * 30);
  const variant = tab === "variants";
  const body =
    tab === "issues"
      ? issueTable(list)
      : list.length
        ? table(
            variant
              ? ["ID · Название", "Группа", "SKU фида", "Выбрано", "Сопоставление", ""]
              : ["ID · Название", "SKU", "Цена фида", "Цена сайта", "Наличие в фиде", "Замечания", ""],
            list.map(({ x }) => {
              const o = x.offer,
                p = x.page || {};
              const cells = variant
                ? [
                    esc(o.group || "—"),
                    esc(o.sku || "—"),
                    esc(p.candidates?.join(", ") || p.sku || "—"),
                    badge(x.variant),
                  ]
                : [
                    esc(o.sku || "—"),
                    esc(money(x.effective_minor, o.currency)),
                    esc(x.variant === "exact" && !p.price_note ? money(p.price_minor, p.currency) : "—"),
                    esc(label(o.availability) || "—"),
                    fmt(x.findings.length),
                  ];
              return (
                '<tr data-row="' +
                o.row +
                '"><td><button class="plain" data-row="' +
                o.row +
                '">' +
                esc(o.id || "#" + o.row) +
                "</button><small>" +
                esc(o.title) +
                "</small></td>" +
                cells.map((v) => "<td>" + v + "</td>").join("") +
                "<td>" +
                icon("right", "chev") +
                "</td></tr>"
              );
            }),
          )
        : '<div class="empty">Совпадений нет</div>';
  $("#rows").innerHTML =
    body +
    '<div class="paging"><small>Найдено ' +
    fmt(n) +
    '</small><span class="push"></span>' +
    act("prev", "←") +
    listPage +
    " / " +
    pages +
    act("next", "→") +
    "</div>";
  labelColumns($("#rows"));
  $('.paging [data-act="prev"]').disabled = listPage <= 1;
  $('.paging [data-act="next"]').disabled = listPage >= pages;
}
function details(n) {
  let x = r.results.find((x) => x.offer.row == n);
  if (!x) return;
  let o = x.offer,
    p = x.page || {},
    issues = x.findings;
  let d =
    x.price_state === "FAIL"
      ? (p.price_minor > x.effective_minor ? "+" : "") +
        money(p.price_minor - x.effective_minor, o.currency) +
        " (" +
        ((p.price_minor / x.effective_minor - 1) * 100).toLocaleString("ru-RU", {
          maximumFractionDigits: 2,
          signDisplay: "always",
        }) +
        "%)"
      : "";
  dialog(
    (o.id || "Без ID") + " · " + (o.title || "Строка " + o.row),
    "<small>Строка " +
      o.row +
      " · " +
      esc(r.config.market) +
      " · " +
      esc(date(x.comparison_at || r.config.at || p.observed_at || r.started)) +
      "</small>" +
      priceSummary(x) +
      issues
        .map(
          (f) =>
            '<section class="issue"><div class="row wrap">' +
            badge(f.priority) +
            badge(f.outcome) +
            "<code>" +
            esc(f.rule) +
            "</code></div><h3>" +
            esc(f.title) +
            "</h3>" +
            kv({
              Ожидалось: f.expected,
              Получено: f.actual,
              ...(f.rule === "PRICE_DIFF" ? { Разница: d } : {}),
              Ответственный: f.owner,
              Динамика: label(f.change),
            }) +
            '<div class="notice">' +
            esc(f.action) +
            "</div></section>",
        )
        .join("") +
      (!issues.length ? "<p>По выполненным проверкам замечаний нет.</p>" : "") +
      "<h3>Сопоставление</h3>" +
      kv({
        Вариант: label(x.variant),
        "Источник данных": pageSource(p),
        "SKU фида": o.sku,
        "Активный SKU": p.candidates?.join(", ") || p.sku,
        "Базовая цена": money(o.price_minor, o.currency),
        "Цена с учётом акции": money(x.effective_minor, o.currency),
        [p.source ? "Цена в разметке" : "Цена на странице"]: p.price_note || money(p.price_minor, p.currency),
        ...(p.source
          ? { "Примечание к разметке": p.schema_note }
          : { "Цена в Offer": p.schema_note || money(p.schema_price_minor, p.schema_currency) }),
        "Сравнение цен": label(x.price_state),
        "Наличие в фиде": label(o.availability),
        "Наличие на сайте": label(p.availability),
        "Сравнение наличия": label(x.stock_state),
      }) +
      "<h3>Доказательства</h3>" +
      kv({
        "Исходный URL": o.link,
        "Время наблюдения": date(p.observed_at),
        "Время расчёта цены": date(x.comparison_at || r.config.at || p.observed_at || r.started),
        Переходы: p.chain?.join(" → "),
        "Конечный URL": p.url,
        HTTP: p.status || "—",
        Рынок: p.market,
        Язык: p.locale,
        Наблюдение: p.note,
        Canonical: p.canonical,
        "Путь JSON-LD": p.schema_path,
        Фото: o.image,
        "Ответ фото": [p.image_status, p.image_info, p.image_note].filter(Boolean).join(" · "),
      }) +
      "<details><summary>Исходные поля фида</summary>" +
      kv(o.raw) +
      "</details><details><summary>Результаты правил</summary>" +
      kv(x.checks) +
      "</details>" +
      '<p class="fine">Откройте исходный адрес в чистой сессии, проверьте выбранную упаковку и регион. Для подтверждения исправления загрузите свежий снимок тех же ID.</p>',
    true,
  );
}
function coverage() {
  let z = r.summary;
  let data = [
    ["Отличается цена", z.price_diff, z.compared, "Сопоставимые цены"],
    ["Отличается наличие", z.stock_diff, z.stock, "Сопоставимые статусы"],
    ["Страница удалена", z.gone, z.pages, "Ответы 200, 404 и 410"],
    ["Нет GTIN", all.filter((a) => a.f.rule === "GTIN_REVIEW").length, r.done, "Обработанные строки"],
  ];
  return (
    '<div class="card"><div class="cardhead"><h2>База расчёта по правилам</h2></div>' +
    table(
      ["Показатель", "Количество", "База", "Доля", "Что входит в базу"],
      data.map(
        ([t, n, d, why]) =>
          "<tr><td>" +
          t +
          "</td><td>" +
          fmt(n) +
          "</td><td>" +
          fmt(d) +
          "</td><td><b>" +
          pct(n, d) +
          "</b></td><td>" +
          why +
          "</td></tr>",
      ),
    ) +
    '</div><p class="fine">Доли рассчитаны по разным наборам. Один товар может относиться к нескольким строкам. Для оценки полноты ассортимента нужна независимая выгрузка каталога.</p>'
  );
}
function historyView() {
  let heads = offline ? [r] : historyList;
  let events = (r.events || []).reduce((m, e) => {
    m[e.change] = (m[e.change] || 0) + 1;
    return m;
  }, {});
  return (
    '<div class="card panel"><h2>Динамика замечаний</h2><p class="sub">' +
    (r.unavailable || r.history_warning
      ? "Нет данных для сравнения"
      : r.baseline
        ? "Сравнение с запуском " + esc(r.baseline)
        : "Первый сопоставимый запуск") +
    "</p>" +
    kv(Object.fromEntries(Object.entries(events).map(([k, v]) => [label(k), v]))) +
    "<small>По уникальным парам ID и правила. Без успешной перепроверки проблема остаётся открытой.</small></div><br>" +
    '<div class="card"><div class="cardhead"><h2>Запуски</h2></div>' +
    table(
      ["Дата запуска", "Источник", "Рынок", "Строк", "Замечаний", "Статус"],
      heads.map(
        (h) =>
          '<tr data-run="' +
          esc(h.run_id) +
          '"><td>' +
          esc(date(h.started)) +
          "</td><td><b>" +
          esc(h.config.source) +
          "</b>" +
          (h.run_id === r.run_id ? " · текущий" : "") +
          "</td><td>" +
          esc(h.config.market) +
          "</td><td>" +
          fmt(h.summary.total) +
          "</td><td>" +
          fmt(h.summary.issues) +
          "</td><td>" +
          badge(h.status) +
          "</td></tr>",
      ),
    ) +
    "</div>" +
    (r.baseline
      ? '<br><div class="card">' +
        table(
          ["ID", "Правило", "Динамика"],
          (r.events || [])
            .slice(0, 500)
            .map(
              (e) =>
                "<tr><td>" +
                esc(e.id) +
                "</td><td>" +
                esc(e.rule) +
                "</td><td>" +
                badge(e.change) +
                "</td></tr>",
            ),
        ) +
        "<small>До 500 событий. Полный список доступен в JSON.</small></div>"
      : "")
  );
}
function settings() {
  const c = r.config;
  return (
    '<div class="card panel"><h2>Профиль текущего запуска</h2>' +
    kv({
      Источник: c.source,
      Канал: c.channel,
      "Рынок и язык": c.market + " · " + c.locale,
      Валюта: c.currency,
      Формат: c.format.toUpperCase(),
      Проверка: label(c.mode),
      "Тип выгрузки": c.kind === "full" ? "Полная" : "Изменения",
      Домены: c.hosts?.join(", "),
      "Лимит карточек": c.mode === "web" ? c.limit : null,
      "Версия приложения": r.version,
      "ID запуска": r.run_id,
      "ID снимка": r.snapshot_id,
    }) +
    (offline
      ? "<small>Это автономный отчёт. Новые проверки доступны в локальном приложении.</small>"
      : act("new", "Новый аудит с этим профилем", "plus", "primary") +
        '<p class="fine"><a href="/fixtures/feed.csv">Пример CSV</a> · <a href="/fixtures/pages.json">Пример JSON</a></p>') +
    "</div>"
  );
}
function help() {
  dialog(
    "Как читать отчёт",
    "<p>Сначала аудитор проверяет фид и выбранный товар. Он сравнивает цену и наличие, только когда вариант и рынок подтверждены.</p>" +
      kv({
        Ошибка: "Есть подтверждённый конфликт, например другой SKU или неверный GTIN.",
        "Нет данных": "Не удалось проверить страницу, регион или конкретное поле.",
        Проверить: "Нужна ручная проверка. Например, не у всех товаров есть GTIN.",
        Пропущено: "Не выполнено условие сравнения.",
        "Без замечаний": "Нет замечаний в рамках выполненных проверок.",
      }) +
      "<p>Для диаграммы каждая строка учитывается один раз. Приоритет имеют ошибка, затем нехватка данных, затем ручная проверка. В списке проблем видны все отдельные наблюдения.</p><p>P1 — критичное расхождение, P2 — задача по данным или доступу, P3 — рекомендация.</p>",
  );
}
function about() {
  if (!r.demo) {
    help();
    return;
  }
  dialog(
    "Feed Auditor",
    '<h3>Как проверить, что по ссылке из фида открывается нужный товар?</h3><p>Я разработал Feed Auditor, чтобы отличать ошибку цены от ошибки выбора варианта. В демо T250 ведёт на другую фасовку, а у T250C действительно расходится цена.</p><p>Откройте любую проблему для просмотра доказательств. Демо содержит только вымышленные данные и работает без сети.</p><a class="btn" href="https://github.com/igor-zatochniy/ecom-feed-auditor/releases/latest" target="_blank" rel="noreferrer">Скачать Feed Auditor для Windows ' +
      icon("arrow") +
      "</a>",
  );
}
function exportMenu() {
  const formats = {
    csv: ["Таблица CSV", "Замечания и ответственные"],
    json: ["Полный JSON", "Предложения, результаты и история"],
    html: ["Отчёт HTML", "Интерактивная копия для просмотра без сервера"],
  };
  let opts = Object.entries(formats)
    .map(([k, [title, sub]]) => {
      let body = icon("file") + "<div><b>" + title + "</b><small>" + sub + "</small></div>";
      return offline
        ? '<button class="choice" data-act="save-' + k + '">' + body + "</button>"
        : '<a class="btn choice" download href="' +
            api +
            "audits/" +
            r.run_id +
            "/export?format=" +
            k +
            '">' +
            body +
            "</a>";
    })
    .join("");
  dialog(
    "Экспорт отчёта",
    opts +
      act("print", "Печать текущей вкладки / PDF", "file", "plain") +
      '<p class="fine">Проверьте содержимое перед передачей. JSON и HTML включают исходные поля фида и доказательства.</p>',
  );
}
function save(kind) {
  let payload = JSON.stringify(r, null, 2);
  if (kind === "csv") {
    const quote = (v) => {
      let s = String(v ?? "");
      if (/^\s*[=+@-]|^[\t\r\n]/.test(s)) s = "'" + s;
      return '"' + s.replaceAll('"', '""') + '"';
    };
    payload =
      "\ufeff" +
      [
        [
          "run_id",
          "version",
          "source",
          "market",
          "observed_at",
          "comparison_at",
          "row",
          "offer_id",
          "sku",
          "url",
          "rule",
          "outcome",
          "priority",
          "expected",
          "actual",
          "owner",
          "action",
          "change",
        ],
        ...r.results.flatMap((x) =>
          x.findings.map((f) => [
            r.run_id,
            r.version,
            r.config.source,
            r.config.market,
            x.page?.observed_at || "",
            x.comparison_at || r.config.at || x.page?.observed_at || r.started,
            x.offer.row,
            x.offer.id,
            x.offer.sku,
            x.offer.link,
            f.rule,
            f.outcome,
            f.priority,
            f.expected,
            f.actual,
            f.owner,
            f.action,
            f.change,
          ]),
        ),
      ]
        .map((row) => row.map(quote).join(";"))
        .join("\r\n");
  }
  modal.close();
  if (kind === "html") {
    const doc = document.documentElement.cloneNode(true);
    doc.querySelector("#root").innerHTML = "";
    doc.querySelector("dialog").innerHTML = "";
    payload = "<!DOCTYPE html>" + doc.outerHTML;
  }
  const u = URL.createObjectURL(new Blob([payload], { type: "application/octet-stream" }));
  let a = document.createElement("a");
  a.download = "feed-audit." + kind;
  a.href = u;
  a.click();
  setTimeout(() => URL.revokeObjectURL(u), 1000);
}
function newAudit() {
  const c = r.demo
    ? { market: "UA", locale: "uk-UA", currency: "UAH", channel: "Google", limit: 50 }
    : r.config;
  const field = (t, name, value = "", type = "text") =>
    "<label>" + t + '<input name="' + name + '" type="' + type + '" value="' + esc(value) + '"></label>';
  dialog(
    "Новый аудит",
    '<form id="import"><label>Фид · CSV, TSV, RSS или YML до 32 МиБ<input name="feed" type="file" required accept=".csv,.tsv,.xml,.yml,.txt,.rss"></label>' +
      '<div class="fields">' +
      field("Название источника", "source", c.source || "Магазин") +
      "<label>Канал" +
      pick("channel", { Google: "Google", Store: "Внутренний", YML: "YML" }, c.channel) +
      "</label>" +
      field("Рынок", "market", c.market) +
      field("Язык", "locale", c.locale) +
      field("Валюта", "currency", c.currency) +
      "<label>Выгрузка" +
      pick("kind", { full: "Полный фид", delta: "Только изменения" }, c.kind) +
      "</label>" +
      '<label class="full">Режим' +
      pick(
        "mode",
        {
          file: "Проверить только файл",
          pages: "Сравнить со снимками JSON",
          web: "Запросить страницы магазина по HTTPS",
        },
        "file",
      ) +
      "</label>" +
      '<div id="snap" class="full" hidden><label>Снимки по ID предложения<input type="file" name="pages" accept=".json"></label><p><a href="/fixtures/pages.json" download>Скачать пример JSON</a></p>' +
      field("Время сравнения в RFC3339, если нужно задать вручную", "at", "") +
      "</div>" +
      '<div id="net" class="full" hidden><div class="notice">Только для разрешённых вам доменов. Аудитор читает шаблон data-product, JSON-LD, microdata и данные WooCommerce Blocks из исходного HTML. Без шаблона он сверяет цену из разметки. JavaScript магазина не выполняется. До одного запроса в секунду на домен.</div>' +
      field("Домены без https:// через запятую", "hosts", c.hosts?.join(", ") || "") +
      field("Лимит страниц от 1 до 5000", "limit", c.limit || 50, "number") +
      '<label class="row"><input type="checkbox" name="images">Запрашивать основные фото</label></div></div>' +
      '<details><summary>Формат и сопоставление полей</summary><div class="fields"><label>Формат' +
      pick("format", { auto: "Авто", csv: "CSV", tsv: "TSV", rss: "Google RSS", yml: "YML" }) +
      "</label><label>Кодировка" +
      pick("encoding", { "utf-8": "UTF-8", "windows-1251": "Windows-1251" }, c.encoding) +
      "</label><label>Разделитель" +
      pick(
        "delimiter",
        { "": "Авто", ",": "Запятая", ";": "Точка с запятой", tab: "Табуляция", "|": "Вертикальная черта" },
        c.delimiter,
      ) +
      "</label><label>Десятичный знак" +
      pick("decimal", { ".": "Точка", ",": "Запятая" }, c.decimal) +
      '</label></div><label class="row"><input type="checkbox" name="id_as_sku" ' +
      (c.id_as_sku ? "checked" : "") +
      '>Использовать ID как SKU, если это подтверждено</label><div id="map" class="fields"></div><small>Для настройки своих колонок нажмите «Предпросмотр».</small></details>' +
      '<div id="preview"></div><div class="error" role="alert" id="err"></div><div class="flex wrap between">' +
      act("preview", "Предпросмотр", "file") +
      '<button class="primary" type="submit">' +
      icon("check") +
      "Запустить аудит</button></div></form>" +
      '<div class="fine"><a href="/fixtures/feed.csv" download>Пример CSV</a> · <a href="/fixtures/pages.json" download>Снимки JSON</a> · ' +
      act("demo", "Открыть демо", "", "plain") +
      "</div>",
  );
  const form = $("#import");
  form.elements.mode.onchange = () => {
    $("#snap").hidden = form.elements.mode.value !== "pages";
    $("#net").hidden = form.elements.mode.value !== "web";
  };
  form.addEventListener("input", (e) => {
    form.dataset.revision = String(Number(form.dataset.revision || 0) + 1);
    form.querySelector("#preview").replaceChildren();
    form.querySelector("#err").textContent = "";
    if (["feed", "format", "delimiter", "encoding"].includes(e.target.name))
      form.querySelector("#map").replaceChildren();
  });
  form.onsubmit = (e) => {
    e.preventDefault();
    submitFeed(false);
  };
}
async function submitFeed(preview) {
  const form = $("#import");
  if (!form.reportValidity()) return;
  const revision = form.dataset.revision;
  const current = () => modal.open && form.isConnected && form.dataset.revision === revision;
  let d = new FormData(form),
    c = {},
    fields = {};
  for (const k of [
    "source",
    "market",
    "locale",
    "currency",
    "mode",
    "format",
    "encoding",
    "delimiter",
    "decimal",
    "channel",
    "kind",
  ])
    c[k] = d.get(k).trim();
  c.limit = Number(d.get("limit"));
  c.images = d.has("images");
  c.id_as_sku = d.has("id_as_sku");
  if (c.mode === "web")
    c.hosts = d
      .get("hosts")
      .split(",")
      .map((x) => x.trim())
      .filter(Boolean);
  if (c.mode === "pages") c.at = d.get("at").trim();
  else d.delete("pages");
  for (const [key, v] of d) if (key.startsWith("map.") && v) fields[key.slice(4)] = v;
  c.fields = Object.keys(fields).length
    ? fields
    : !r.demo && c.source === r.config.source && r.config.fields && !$("#map select")
      ? r.config.fields
      : undefined;
  d.set("config", JSON.stringify(c));
  let error = $("#err");
  error.textContent = "";
  form.querySelectorAll("button").forEach((b) => (b.disabled = true));
  try {
    if (preview) {
      const res = await call("sources/preview", d);
      if (!current()) return;
      if (res.headers?.length) {
        const cols = { "": "Авто", "-": "Пропустить", ...Object.fromEntries(res.headers.map((k) => [k, k])) };
        $("#map").innerHTML = [
          "id",
          "sku",
          "title",
          "link",
          "image_link",
          "price",
          "price_minor",
          "currency",
          "availability",
          "gtin",
          "mpn",
          "brand",
          "item_group_id",
          "sale_price",
          "sale_minor",
          "sale_price_effective_date",
          "product_type",
        ]
          .map((k) => "<label>" + k + pick("map." + k, cols, c.fields?.[k]) + "</label>")
          .join("");
        if (res.warning) form.querySelector("details").open = true;
      }
      error.textContent = res.warning || "";
      $("#preview").innerHTML =
        "<h3>Предпросмотр · " +
        esc(res.format.toUpperCase()) +
        "</h3><br>" +
        table(
          ["ID", "SKU", "Цена", "Наличие", "Ошибки полей"],
          res.preview.map(
            (o) =>
              "<tr><td>" +
              esc(o.id) +
              "</td><td>" +
              esc(o.sku) +
              "</td><td>" +
              esc(money(o.price_minor, o.currency)) +
              "</td><td>" +
              esc(o.availability) +
              "</td><td>" +
              esc(o.invalid?.join(", ") || "—") +
              "</td></tr>",
          ),
        ) +
        "<details><summary>Исходная запись</summary>" +
        kv(res.preview[0].raw) +
        "</details>";
    } else {
      let s = await call("snapshots", d);
      let h = await call("audits", { snapshot_id: s.snapshot_id });
      if (!form.isConnected || !modal.open) {
        toast("Аудит запущен. Результат будет доступен в истории.");
        return;
      }
      await openRun(async () => h);
    }
  } catch (e) {
    if (current()) error.textContent = e.message;
    else if (!preview) toast(e.message);
  } finally {
    form.querySelectorAll("button").forEach((b) => (b.disabled = false));
  }
}
// Hide earlier results before the first asynchronous step of a new run.
async function openRun(start) {
  const previous = r;
  clearTimeout(ticker);
  ++loadSequence;
  modal.close();
  r = undefined;
  root.innerHTML =
    '<div class="container"><div class="card panel progress" role="status"><h2>Запускаем проверку…</h2></div></div>';
  try {
    const h = await start();
    await load(h.run_id);
  } catch (error) {
    r = previous;
    render();
    throw error;
  }
}
async function load(id) {
  const request = ++loadSequence;
  clearTimeout(ticker);
  if (offline) {
    r = window.REPORT;
    historyList = [r];
  } else {
    const heads = await call("audits");
    if (request !== loadSequence) return;
    const h = id ? heads?.find((h) => h.run_id === id) : heads?.[0];
    if (!h) throw Error("Запуск не найден. Обновите список аудитов.");
    historyList = heads;
    if (h.status === "running" || h.status === "queued") {
      r = undefined;
      all = [];
      if (modal.open) modal.close();
      root.innerHTML =
        '<div class="container"><div class="card panel progress"><h2>Проверка · ' +
        esc(h.config.source) +
        '</h2><p class="sub">' +
        fmt(h.done) +
        " из " +
        fmt(h.summary.total) +
        '</p><div class="track"><div style="width:' +
        (h.done / h.summary.total) * 100 +
        '%"></div></div><br>' +
        act("stop-" + h.run_id, "Остановить", "close") +
        "</div></div>";
      ticker = setTimeout(() => load(h.run_id).catch((e) => toast(e.message)), 800);
      return;
    }
    if (h.status === "failed" || (h.status === "cancelled" && !h.done)) {
      r = { ...h, results: [], unavailable: true };
    } else {
      let report;
      try {
        report = await call("audits/" + h.run_id + "/report");
      } catch (err) {
        report = { ...h, results: [], unavailable: true, reason: err.message };
      }
      if (request !== loadSequence) return;
      r = report;
    }
  }
  tab = "overview";
  listPage = 1;
  filters = {};
  render();
}
document.addEventListener("input", (e) => {
  if (!e.target.closest(".filters")) return;
  filters[e.target.name] = e.target.value;
  listPage = 1;
  updateTable();
});
document.addEventListener("click", async (e) => {
  let t = e.target.closest("[data-act],[data-run],[data-row]");
  if (!t) return;
  if (t.dataset.row) return details(t.dataset.row);
  let a = t.dataset.act || "";
  try {
    if (t.dataset.run) return await load(t.dataset.run);
    if (a === "search") return searchDialog();
    if (a === "menu") {
      dialog(
        r.config.source || "Feed Auditor",
        '<nav class="mobileNav">' + navLinks() + "</nav>" + navFooter(),
      );
      return;
    }
    if (a.startsWith("status-")) return openList("offers", { rowState: a.slice(7) });
    if (a === "metric-compared") return openList("offers", { price_state: "COMPARED" });
    if (a === "metric-prices") return openList("issues", { rule: "PRICE_DIFF" });
    if (a.startsWith("tab-")) {
      modal.close();
      tab = a.slice(4);
      listPage = 1;
      filters = {};
      render();
      window.scrollTo(0, 0);
    } else if (a === "reset") {
      listPage = 1;
      filters = {};
      render();
    } else if (a === "prev" || a === "next") {
      listPage += a === "next" ? 1 : -1;
      updateTable();
    } else if (a === "close") modal.close();
    else if (a === "help") help();
    else if (a === "about") about();
    else if (a === "export") exportMenu();
    else if (a === "print") {
      modal.close();
      window.print();
    } else if (a.startsWith("save-")) save(a.slice(5));
    else if (a === "new") newAudit();
    else if (a === "preview") await submitFeed(true);
    else if (a === "demo" || a === "recheck") {
      if (
        a === "recheck" &&
        r.config.mode === "web" &&
        !confirm("Повторить сетевые запросы к " + r.config.hosts.join(", ") + "?")
      )
        return;
      const stored = a === "recheck" && r.config.mode !== "web";
      const id = r.run_id;
      await openRun(() =>
        a === "demo" ? call("audits", { demo: true }) : call("audits/" + id + "/recheck", {}),
      );
      if (stored) toast("Повторный расчёт по сохранённым данным");
    } else if (a.startsWith("stop-")) {
      await call("audits/" + a.slice(5) + "/cancel", {});
      await load(a.slice(5));
    }
  } catch (err) {
    t.disabled = false;
    toast(err.message);
  }
});
load().catch((e) => {
  root.innerHTML =
    '<div class="container"><h2>Не удалось открыть отчёт</h2><p>' + esc(e.message) + "</p></div>";
});
