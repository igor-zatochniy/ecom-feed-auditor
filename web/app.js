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
  first: "Первый запуск",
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
    .map(
      ([k, v]) =>
        '<option value="' + esc(k) + '" ' + (def === k ? "selected" : "") + ">" + esc(v) + "</option>",
    )
    .join("") +
  "</select>";
const logo =
  '<svg viewBox="0 0 30 30" fill="#55e0c0"><rect x="1" y="17" width="6" height="11" rx="2"/><rect x="11" y="10" width="6" height="18" rx="2"/><rect x="21" y="2" width="6" height="26" rx="2"/></svg>';
let r,
  historyList = [],
  tab = "overview",
  all = [],
  listPage = 1,
  filters = {},
  ticker;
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
function render() {
  let c = r.config,
    z = r.summary,
    readOnly = offline && r.demo,
    when = r.started;
  root.innerHTML =
    '<aside><div class="logo">' +
    logo +
    'Feed Auditor</div><div class="navlabel">Рабочая область</div><nav>' +
    Object.entries(tabs)
      .map(([k, v]) =>
        act("tab-" + k, v + (k === "issues" ? "<b>" + z.issues + "</b>" : ""), k, k === tab ? "active" : ""),
      )
      .join("") +
    "</nav><footer>" +
    act("help", "Как читать отчёт", "help", "sidebutton") +
    '<div class="footnote">Feed Auditor · v' +
    esc(r.version) +
    '<br><a href="https://github.com/igor-zatochniy" rel="noreferrer" target="_blank">@igor-zatochniy</a></div></footer></aside>' +
    '<main><div class="top"><span class="project">' +
    icon("shop") +
    "</span><div><strong>" +
    esc(c.source) +
    '</strong><div class="sub">' +
    esc([c.market, c.locale, c.currency].join(" · ")) +
    "</div></div>" +
    (r.demo ? badge("demo", "Демо") : "") +
    '<div class="push actions">' +
    act("export", "Экспорт", "download") +
    (offline
      ? act("about", readOnly ? "О проекте" : "Об отчёте", "help", "primary")
      : act("new", "Новый аудит", "plus", "primary")) +
    "</div></div>" +
    '<div class="container"><div class="heading"><div><div class="row wrap"><h1>' +
    (tab === "overview" ? "Сводка аудита" : tabs[tab]) +
    "</h1>" +
    badge(r.status) +
    "</div><p>" +
    esc(date(when)) +
    " &nbsp;·&nbsp; " +
    esc(c.format.toUpperCase()) +
    " &nbsp;·&nbsp; " +
    esc(label(c.mode)) +
    " &nbsp;·&nbsp; " +
    (c.kind === "delta" ? "Изменения" : "Полный фид") +
    "</p></div>" +
    (!offline ? act("recheck", "Перепроверить", "refresh") : "") +
    "</div>" +
    (r.reason ? '<div class="notice warn">' + esc(r.reason) + "</div>" : "") +
    '<div id="content"></div><p class="fine">' +
    (r.demo ? "Синтетические данные для демонстрации. " : "") +
    "Выводы относятся к этому запуску. Статусы Merchant Center не запрашивались.</p></div></main>";
  r.results = r.results || [];
  const rows = r.results;
  all = rows
    .flatMap((x) => x.findings.map((f) => ({ x, f })))
    .sort((a, b) => a.f.priority.localeCompare(b.f.priority) || a.x.offer.row - b.x.offer.row);
  let el = $("#content");
  if (tab === "overview") el.innerHTML = overview();
  if (["issues", "offers", "variants"].includes(tab)) {
    el.innerHTML = listing();
    updateTable();
  }
  if (tab === "history") el.innerHTML = historyView();
  if (tab === "coverage") el.innerHTML = coverage();
  if (tab === "settings") el.innerHTML = settings();
}
function overview() {
  const z = r.summary,
    total = z.total,
    parts = [
      ["С ошибками", z.failed, "#ed746c"],
      ["Проверить", z.review, "#efb854"],
      ["Нет данных", z.unknown, "#91a5c9"],
      ["Без замечаний", z.clean, "#20b59b"],
    ];
  if (total > r.done) parts.push(["Пропущено", total - r.done, "#dde6eb"]);
  let off = 0;
  const circle = parts
    .map(([, v, color]) => {
      let n = (100 * v) / total;
      let s =
        '<circle cx="60" cy="60" r="52" stroke="' +
        color +
        '" pathLength="100" stroke-width="13" fill="none" stroke-dasharray="' +
        Math.max(n - (n === 100 ? 0 : 0.55), 0) +
        ' 100" stroke-dashoffset="-' +
        off +
        '"/>';
      off += n;
      return s;
    })
    .join("");
  let kpis = [
    ["offers", "Предложения", total, "В загруженном фиде"],
    ["check", "Цены сопоставлены", z.compared, pct(z.compared, total) + " от всех строк"],
    ["issues", "С ошибками", z.failed, "Уникальных ID: " + fmt(z.failed_ids)],
    [
      "tag",
      "Цена отличается",
      z.price_diff,
      pct(z.price_diff, z.compared) + (z.compared ? " от сравнений" : ""),
    ],
  ];
  const bars = [
    ["Определён статус страницы", z.pages],
    ["Подтверждён вариант", z.matched],
    ["Сопоставима цена", z.compared],
    ["Сопоставимо наличие", z.stock],
  ];
  return (
    '<div class="grid kpis">' +
    kpis
      .map(
        ([ico, t, v, sub], i) =>
          '<div class="card kpi"><div class="row"><span class="icon i' +
          i +
          '">' +
          icon(ico) +
          "</span>" +
          t +
          '</div><div class="big">' +
          fmt(v) +
          "</div><small>" +
          sub +
          "</small></div>",
      )
      .join("") +
    "</div>" +
    '<div class="grid panels"><div class="card panel"><div class="row between"><h2>Статус предложений</h2>' +
    act("help", "О статусах", "", "plain") +
    '</div><div class="chart"><div class="ring"><svg viewBox="0 0 120 120">' +
    circle +
    "</svg><div><strong>" +
    fmt(total) +
    '</strong><small>всего</small></div></div><div class="legend">' +
    parts
      .map(
        ([t, n, color]) =>
          '<div><span class="dot" style="background:' +
          color +
          '"></span>' +
          t +
          "<b>" +
          fmt(n) +
          "</b><small>" +
          pct(n, total) +
          "</small></div>",
      )
      .join("") +
    "</div></div></div>" +
    '<div class="card panel"><div class="row between"><h2>Охват проверок</h2>' +
    act("tab-coverage", "Подробнее " + icon("arrow"), "", "plain") +
    "</div>" +
    bars
      .map(
        ([t, n]) =>
          '<div class="baritem"><div class="flex">' +
          t +
          '<small class="push">' +
          fmt(n) +
          " из " +
          fmt(total) +
          "</small><b>" +
          pct(n, total) +
          '</b></div><div class="track"><div style="width:' +
          (100 * n) / total +
          '%"></div></div></div>',
      )
      .join("") +
    "</div></div>" +
    '<div class="card"><div class="cardhead"><h2>Приоритетные проблемы</h2>' +
    act("tab-issues", "Все (" + z.issues + ") " + icon("arrow"), "", "plain") +
    "</div>" +
    issueTable(all.slice(0, 6)) +
    "</div>"
  );
}
function issueTable(list) {
  if (!list.length) return '<div class="empty">По выбранным условиям замечаний нет.</div>';
  return table(
    ["Приоритет", "Проблема", "Предложение", "Ответственный", "Статус", ""],
    list.map(
      ({ x, f }) =>
        '<tr data-row="' +
        x.offer.row +
        '"><td>' +
        badge(f.priority) +
        '</td><td><button class="plain" data-row="' +
        x.offer.row +
        '">' +
        esc(f.title) +
        "</button><code>" +
        esc(f.rule) +
        "</code></td><td><b>" +
        esc(x.offer.id || "—") +
        "</b><small>" +
        esc(x.offer.title) +
        "</small></td><td>" +
        esc(f.owner) +
        "</td><td>" +
        badge(f.outcome) +
        "</td><td>" +
        icon("right", "chev") +
        "</td></tr>",
    ),
  );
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
  else available.unshift(["variant", "Все варианты", r.results.map((x) => x.variant)]);
  return (
    '<div class="card"><div class="filters"><input aria-label="Поиск" name="q" placeholder="Поиск по ID, SKU, названию…">' +
    available
      .map(([k, t, v]) =>
        pick(
          k,
          { "": t, ...Object.fromEntries([...new Set(v.filter(Boolean))].sort().map((s) => [s, label(s)])) },
          filters[k],
        ),
      )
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
    return Object.entries(filters).every(([k, v]) => !v || k === "q" || [o[k], x[k], f[k]].includes(v));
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
                    esc(x.variant === "exact" ? money(p.price_minor, p.currency) : "—"),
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
        "SKU фида": o.sku,
        "Активный SKU": p.candidates?.join(", ") || p.sku,
        "Базовая цена": money(o.price_minor, o.currency),
        "Цена с учётом акции": money(x.effective_minor, o.currency),
        "Цена на странице": money(p.price_minor, p.currency),
        "Цена в Offer": money(p.schema_price_minor, p.schema_currency),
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
    (r.baseline ? "Сравнение с запуском " + esc(r.baseline) : "Первый сопоставимый запуск") +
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
      "Версия правил": r.version,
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
    '<h3>Как проверить, что по ссылке из фида открывается нужный товар?</h3><p>Я разработал Feed Auditor, чтобы отличать ошибку цены от ошибки выбора варианта. В демо T250 ведёт на другую фасовку, а у T250C действительно расходится цена.</p><p>Откройте любую проблему для просмотра доказательств. Демо содержит только вымышленные данные и работает без сети.</p><a class="btn" href="https://github.com/igor-zatochniy" target="_blank" rel="noreferrer">Мой GitHub · @igor-zatochniy ' +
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
      '<div id="net" class="full" hidden><div class="notice">Только для разрешённых вам доменов. Адаптер читает статический HTML с атрибутами data-product, data-market и data-variant-ready. До одного запроса в секунду на домен.</div>' +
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
  form.elements.feed.onchange = () => {
    $("#map").innerHTML = "";
    $("#preview").innerHTML = "";
  };
  form.onsubmit = (e) => {
    e.preventDefault();
    submitFeed(false);
  };
}
async function submitFeed(preview) {
  const form = $("#import");
  if (!form.reportValidity()) return;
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
      modal.close();
      await load(h.run_id);
    }
  } catch (e) {
    error.textContent = e.message;
  } finally {
    form.querySelectorAll("button").forEach((b) => (b.disabled = false));
  }
}
async function load(id) {
  clearTimeout(ticker);
  if (offline) {
    r = window.REPORT;
    historyList = [r];
  } else {
    historyList = await call("audits");
    let h = historyList.find((h) => h.run_id === id) || historyList[0];
    if (h.status === "running" || h.status === "queued") {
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
      r = { ...h, results: [] };
    } else r = await call("audits/" + h.run_id + "/report");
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
    if (a.startsWith("tab-")) {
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
      t.disabled = true;
      let h =
        a === "demo"
          ? await call("audits", { demo: true })
          : await call("audits/" + r.run_id + "/recheck", {});
      modal.close();
      await load(h.run_id);
      if (a === "recheck" && r?.config.mode !== "web") toast("Повторный расчёт по сохранённым данным");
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
