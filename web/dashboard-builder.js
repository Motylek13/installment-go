/* dashboard-builder.js — переиспользуемый Dashboard Builder (vanilla JS + ECharts).
 * Этап 1 MVP: 24-колоночная сетка, виджеты KPI/Line/Bar/Pie/Table, режим
 * редактирования (добавить/удалить/ресайз/перетащить), инспектор, сохранение в
 * localStorage. Данные — через безопасный /api/analytics/query (whitelist, company-scoped).
 */
window.DashboardBuilder = (function () {
  "use strict";

  const GRID_COLS = 24;
  const ROW_H = 38;
  let catalogCache = null;

  const CHART_TYPES = [
    { key: "kpi", label: "KPI-карточка" },
    { key: "line", label: "Линейный график" },
    { key: "area", label: "Площадной график" },
    { key: "bar", label: "Столбчатый график" },
    { key: "hbar", label: "Горизонтальные столбцы" },
    { key: "stacked", label: "Stacked столбцы" },
    { key: "pie", label: "Круговая диаграмма" },
    { key: "donut", label: "Кольцевая диаграмма" },
    { key: "funnel", label: "Воронка (Funnel)" },
    { key: "gauge", label: "Датчик (Gauge)" },
    { key: "table", label: "Таблица" },
  ];
  // типы, для которых имеет смысл «серия» (2-е измерение)
  const SERIES_TYPES = new Set(["line", "area", "bar", "hbar", "stacked"]);

  /* ── helpers ── */
  function csrfToken() {
    const m = document.cookie.match(/(?:^|;\s*)installment_csrf=([^;]+)/);
    return m ? decodeURIComponent(m[1]) : "";
  }
  async function apiPost(path, body) {
    const res = await fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
      credentials: "same-origin",
      body: JSON.stringify(body),
    });
    const json = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(json.error || json.message || "HTTP " + res.status);
    return json;
  }
  async function loadCatalog() {
    if (catalogCache) return catalogCache;
    const res = await fetch("/api/analytics/catalog", { credentials: "same-origin" });
    catalogCache = await res.json();
    return catalogCache;
  }
  function currentUserId() {
    try {
      return JSON.parse(localStorage.getItem("installment_user") || "{}").id || "anon";
    } catch {
      return "anon";
    }
  }
  function uid() {
    return "w_" + Math.random().toString(36).slice(2, 9);
  }
  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  }
  const rubFmt = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 0 });
  function fmtValue(v, format) {
    const n = Number(v) || 0;
    if (format === "money") return rubFmt.format(Math.round(n / 100)) + " ₽";
    if (format === "percent") return (n * 100).toFixed(1) + "%";
    return rubFmt.format(n);
  }
  function measureDef(cat, dsKey, mKey) {
    const ds = (cat.datasources || []).find((d) => d.key === dsKey);
    return ds && (ds.measures || []).find((m) => m.key === mKey);
  }
  function dsDef(cat, dsKey) {
    return (cat.datasources || []).find((d) => d.key === dsKey);
  }
  const SLOT_HINTS = {
    earnings: "Заработок продавца и инвесторов по фактически оплаченным платежам, с разбивкой по месяцам.",
    ops: "Платежи и клиенты на сегодня, ближайшие дни и просрочка — кому звонить и что собрать.",
    recent: "Последние созданные договоры с их текущими статусами.",
    scenario: "Пошаговый сценарий быстрого старта работы с приложением.",
  };
  const VIZ_HINT = { kpi: "Ключевой показатель", line: "Линейный график", bar: "Столбчатый график", pie: "Круговая диаграмма", table: "Таблица" };
  // Текст подсказки «за что отвечает блок»
  function widgetHint(w, cat) {
    if (!w) return "";
    if (w.type === "slot") return SLOT_HINTS[w.slot] || "Готовый блок дашборда.";
    if (!cat || !w.query) return "";
    const mk = (w.query.measures && w.query.measures[0] || {}).field;
    const mdef = measureDef(cat, w.query.datasource, mk) || {};
    const base = mdef.hint || mdef.label || "Показатель";
    const dimKey = (w.query.dimensions && w.query.dimensions[0] || {}).field;
    if (w.type === "kpi" || w.type === "gauge") return base + " Значение — за выбранный период.";
    if (dimKey) {
      const ds = dsDef(cat, w.query.datasource) || {};
      const dlabel = ((ds.dimensions || []).find((d) => d.key === dimKey) || {}).label || dimKey;
      return base + " В разрезе «" + dlabel + "».";
    }
    return base;
  }
  function monthShort(ym) {
    const months = ["янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"];
    const p = String(ym).split("-");
    if (p.length >= 2) return months[(parseInt(p[1], 10) || 1) - 1] + " " + p[0].slice(2);
    return ym;
  }

  /* ── default layout (становится дефолтным дашбордом) ── */
  function defaultLayout() {
    const kpi = (title, ds, field) => ({
      id: uid(), type: "kpi", title, w: 6, h: 2,
      query: { datasource: ds, dimensions: [], measures: [{ field, agg: field === "count" ? "count" : "sum" }] },
    });
    return {
      version: 1,
      widgets: [
        kpi("Инвесторов", "investors", "count"),
        kpi("В обороте", "investors", "invested_active"),
        kpi("Заработано", "investors", "earned_lifetime"),
        kpi("Выплачено", "investors", "payouts_total"),
        {
          id: uid(), type: "line", title: "Доход инвесторов по месяцам", w: 16, h: 6,
          query: { datasource: "earnings", dimensions: [{ field: "month" }], measures: [{ field: "amount", agg: "sum" }], order_by: [{ field: "month", dir: "asc" }] },
        },
        {
          id: uid(), type: "donut", title: "Договоры по статусам", w: 8, h: 6,
          query: { datasource: "contracts", dimensions: [{ field: "status" }], measures: [{ field: "count", agg: "count" }] },
        },
        {
          id: uid(), type: "table", title: "Инвесторы", w: 24, h: 6,
          query: { datasource: "investors", dimensions: [{ field: "investor_name" }], measures: [{ field: "invested_active", agg: "sum" }, { field: "earned_lifetime", agg: "sum" }, { field: "payouts_total", agg: "sum" }], order_by: [{ field: "invested_active", dir: "desc" }] },
        },
      ],
    };
  }

  // Дефолт главного дашборда продавца — каждая метрика = отдельный виджет.
  function sellerDefaultLayout() {
    const kpi = (title, field) => ({
      id: uid(), type: "kpi", title, w: 6, h: 2, compare: true,
      query: { datasource: "seller", dimensions: [], measures: [{ field, agg: "sum" }] },
    });
    return {
      version: 1,
      period: "1m",
      widgets: [
        kpi("Получено", "cash"),
        kpi("Ваш заработок", "installment_income"),
        kpi("Доход инвесторов", "investor_income"),
        kpi("Доход всего", "total_income"),
        kpi("Вложено инвесторами", "investor_invested"),
        kpi("Пеня", "penalty_income"),
        kpi("Платежи", "payments"),
        kpi("Просрочки", "overdue_payments"),
        kpi("Новые договоры", "new_contracts"),
        kpi("Новые клиенты", "new_clients"),
        {
          id: uid(), type: "line", title: "Доход по месяцам", w: 16, h: 6,
          query: { datasource: "seller", dimensions: [{ field: "month" }], measures: [{ field: "total_income", agg: "sum" }], order_by: [{ field: "month", dir: "asc" }] },
        },
        {
          id: uid(), type: "bar", title: "Получено по месяцам", w: 8, h: 6, viz: { legend: false },
          query: { datasource: "seller", dimensions: [{ field: "month" }], measures: [{ field: "cash", agg: "sum" }], order_by: [{ field: "month", dir: "asc" }] },
        },
        { id: uid(), type: "slot", slot: "earnings", title: "Заработок", w: 24, h: 7 },
        { id: uid(), type: "slot", slot: "ops", title: "Операции на сегодня", w: 24, h: 7 },
        { id: uid(), type: "slot", slot: "recent", title: "Последние договоры", w: 12, h: 6 },
        { id: uid(), type: "slot", slot: "scenario", title: "Быстрый сценарий", w: 12, h: 6 },
      ],
    };
  }

  /* ── persistence ── */
  function storageKey(ns) {
    return "installment_dash_" + ns + "_" + currentUserId();
  }
  function loadLayout(ns, makeDefault) {
    try {
      const raw = localStorage.getItem(storageKey(ns));
      if (raw) {
        const p = JSON.parse(raw);
        if (p && Array.isArray(p.widgets)) return p;
      }
    } catch {}
    return (makeDefault || defaultLayout)();
  }
  function saveLayout(ns, layout) {
    try {
      localStorage.setItem(storageKey(ns), JSON.stringify(layout));
    } catch {}
  }

  /* ── Builder instance ── */
  function mount(container, opts) {
    opts = opts || {};
    const ns = opts.namespace || "investors";
    const makeDefault = typeof opts.defaultLayout === "function" ? opts.defaultLayout : defaultLayout;
    const title = opts.title || "Аналитика инвесторов";
    const state = { layout: loadLayout(ns, makeDefault), editing: false, charts: new Map(), catalog: null, dragEl: null };

    state.period = state.layout.period || "6m";
    state.serverId = localStorage.getItem(storageKey(ns) + "_srv") || "";

    container.classList.add("db-root");
    container.innerHTML = `
      <div class="db-toolbar">
        <strong class="db-title">${esc(title)}</strong>
        <div class="db-toolbar-actions">
          <label class="db-period-label">Период
            <select class="db-period">
              <option value="all">Всё время</option>
              <option value="1m">Текущий месяц</option>
              <option value="3m">3 месяца</option>
              <option value="6m">6 месяцев</option>
              <option value="12m">12 месяцев</option>
              <option value="24m">24 месяца</option>
            </select>
          </label>
          <select class="db-select" title="Дашборд"></select>
          <button type="button" class="secondary db-save">Сохранить</button>
          <button type="button" class="secondary db-edit">Настроить</button>
          <span class="db-edit-group hidden">
            <button type="button" class="secondary db-add">+ Виджет</button>
            <button type="button" class="secondary db-reset">Сбросить</button>
            <button type="button" class="db-done">Готово</button>
          </span>
        </div>
      </div>
      <div class="db-crossfilter hidden"></div>
      <div class="db-grid"></div>`;
    const grid = container.querySelector(".db-grid");
    const cfBar = container.querySelector(".db-crossfilter");

    function renderCrossFilterChip() {
      const cf = state.crossFilter;
      if (!cf) { cfBar.classList.add("hidden"); cfBar.innerHTML = ""; return; }
      const label = dsLabelForDim(cf.field);
      const val = cf.field === "month" ? monthShort(cf.value) : cf.value;
      cfBar.classList.remove("hidden");
      cfBar.innerHTML = `<span class="db-cf-label">Фильтр дашборда:</span>
        <span class="db-cf-chip">${esc(label)}: <b>${esc(val)}</b> <button type="button" class="db-cf-clear" title="Снять фильтр">✕</button></span>`;
      cfBar.querySelector(".db-cf-clear").addEventListener("click", () => { state.crossFilter = null; render(); });
    }
    function dsLabelForDim(field) {
      for (const d of (state.catalog && state.catalog.datasources) || []) {
        const dim = (d.dimensions || []).find((x) => x.key === field);
        if (dim) return dim.label;
      }
      return field;
    }
    const periodSel = container.querySelector(".db-period");
    const dashSel = container.querySelector(".db-select");
    periodSel.value = state.period;

    container.querySelector(".db-edit").addEventListener("click", () => setEditing(true));
    container.querySelector(".db-done").addEventListener("click", () => setEditing(false));
    container.querySelector(".db-add").addEventListener("click", addWidget);
    container.querySelector(".db-reset").addEventListener("click", resetLayout);
    container.querySelector(".db-save").addEventListener("click", saveToServer);
    periodSel.addEventListener("change", () => {
      state.period = periodSel.value;
      state.layout.period = state.period;
      saveLayout(ns, state.layout);
      render();
    });
    dashSel.addEventListener("change", () => applyServerSelection(dashSel.value));

    const ymOf = (d) => d.getFullYear() + "-" + String(d.getMonth() + 1).padStart(2, "0");
    function periodFilter() {
      if (state.period === "all") return null;
      const n = parseInt(state.period, 10) || 6;
      const now = new Date();
      const from = new Date(now.getFullYear(), now.getMonth() - (n - 1), 1);
      return { field: "date_range", op: "between", value: [ymOf(from) + "-01", ymOf(now) + "-31"] };
    }
    // Окно предыдущего периода той же длины (для сравнения KPI).
    function prevPeriodFilter() {
      if (state.period === "all") return null;
      const n = parseInt(state.period, 10) || 6;
      const now = new Date();
      const prevEnd = new Date(now.getFullYear(), now.getMonth() - n, 1); // конец пред. окна
      const prevStart = new Date(now.getFullYear(), now.getMonth() - (2 * n - 1), 1);
      return { field: "date_range", op: "between", value: [ymOf(prevStart) + "-01", ymOf(prevEnd) + "-31"] };
    }
    function withPeriod(query) {
      const pf = periodFilter();
      if (!pf) return query;
      const q = JSON.parse(JSON.stringify(query));
      q.filters = (q.filters || []).filter((f) => f.field !== "date_range").concat([pf]);
      return q;
    }
    function withPrevPeriod(query) {
      const pf = prevPeriodFilter();
      if (!pf) return null;
      const q = JSON.parse(JSON.stringify(query));
      q.filters = (q.filters || []).filter((f) => f.field !== "date_range").concat([pf]);
      return q;
    }
    function withCrossFilter(query) {
      const cf = state.crossFilter;
      if (!cf) return query;
      const ds = dsDef(state.catalog, query.datasource);
      if (!ds || !(ds.dimensions || []).some((d) => d.key === cf.field)) return query;
      const q = JSON.parse(JSON.stringify(query));
      q.filters = (q.filters || []).filter((f) => f.field !== cf.field).concat([{ field: cf.field, op: "eq", value: cf.value }]);
      return q;
    }
    function applyFilters(query) {
      return withCrossFilter(withPeriod(query));
    }
    function setCrossFilter(field, value) {
      if (state.crossFilter && state.crossFilter.field === field && state.crossFilter.value === value) {
        state.crossFilter = null; // повторный клик — снять
      } else {
        state.crossFilter = { field, value };
      }
      render();
    }
    state._setCrossFilter = setCrossFilter;

    /* ── server sync ── */
    async function loadServerList() {
      try {
        const [dashes, tpls] = await Promise.all([
          fetch("/api/dashboards", { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : [])),
          fetch("/api/dashboards/templates", { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : [])),
        ]);
        const opts = [`<option value="">Локальный (этот браузер)</option>`];
        if (Array.isArray(dashes) && dashes.length) {
          opts.push(`<optgroup label="Мои и общие">` + dashes.map((d) =>
            `<option value="srv:${d.id}" ${d.id === state.serverId ? "selected" : ""}>${esc(d.name)}${d.scope === "company" ? " (общий)" : ""}</option>`).join("") + `</optgroup>`);
        }
        if (Array.isArray(tpls) && tpls.length) {
          opts.push(`<optgroup label="Шаблоны">` + tpls.map((t) =>
            `<option value="tpl:${t.key}">${esc(t.name)}</option>`).join("") + `</optgroup>`);
        }
        dashSel.innerHTML = opts.join("");
        state.templates = tpls || [];
        state.serverDashes = dashes || [];
      } catch (e) {
        dashSel.innerHTML = `<option value="">Локальный</option>`;
      }
    }
    async function applyServerSelection(val) {
      if (!val) { state.serverId = ""; localStorage.removeItem(storageKey(ns) + "_srv"); return; }
      if (val.startsWith("tpl:")) {
        const t = (state.templates || []).find((x) => "tpl:" + x.key === val);
        if (t && t.layout) { state.layout = ensureLayout(t.layout); state.serverId = ""; localStorage.removeItem(storageKey(ns) + "_srv"); saveLayout(ns, state.layout); periodSel.value = state.period = state.layout.period || "6m"; render(); }
        return;
      }
      if (val.startsWith("srv:")) {
        const id = val.slice(4);
        try {
          const d = await fetch("/api/dashboards/" + id, { credentials: "same-origin" }).then((r) => r.json());
          state.layout = ensureLayout(d.layout);
          state.serverId = id;
          localStorage.setItem(storageKey(ns) + "_srv", id);
          saveLayout(ns, state.layout);
          periodSel.value = state.period = state.layout.period || "6m";
          render();
        } catch (e) { window.alert("Не удалось загрузить дашборд: " + e.message); }
      }
    }
    function ensureLayout(raw) {
      const l = typeof raw === "string" ? JSON.parse(raw) : raw;
      if (!l || !Array.isArray(l.widgets)) return defaultLayout();
      l.widgets.forEach((wgt) => { if (!wgt.id) wgt.id = uid(); });
      return l;
    }
    async function saveToServer() {
      const name = window.prompt("Название дашборда:", state.savedName || "Аналитика инвесторов");
      if (name === null) return;
      const asCompany = window.confirm("Сделать общим для всей компании?\nОК — общий, Отмена — только мой.");
      const body = { name: name.trim() || "Аналитика инвесторов", scope: asCompany ? "company" : "personal", layout: JSON.stringify(state.layout) };
      try {
        let d;
        if (state.serverId) {
          d = await apiSend("PUT", "/api/dashboards/" + state.serverId, body);
        } else {
          d = await apiSend("POST", "/api/dashboards", body);
        }
        state.serverId = d.id;
        state.savedName = d.name;
        localStorage.setItem(storageKey(ns) + "_srv", d.id);
        await loadServerList();
        dashSel.value = "srv:" + d.id;
        toast("Дашборд сохранён на сервере");
      } catch (e) { window.alert("Ошибка сохранения: " + e.message); }
    }
    async function apiSend(method, path, body) {
      const res = await fetch(path, { method, headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() }, credentials: "same-origin", body: JSON.stringify(body) });
      const json = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(json.error || json.message || "HTTP " + res.status);
      return json;
    }
    function toast(msg) {
      if (window.showToast) { window.showToast(msg, "success"); return; }
      console.log(msg);
    }
    state._withPeriod = withPeriod;
    state._loadServerList = loadServerList;
    state._applyServerSelection = applyServerSelection;

    function setEditing(on) {
      state.editing = on;
      grid.classList.toggle("editing", on);
      container.querySelector(".db-edit").classList.toggle("hidden", on);
      container.querySelector(".db-edit-group").classList.toggle("hidden", !on);
      render();
      if (!on) saveLayout(ns, state.layout);
    }
    function resetLayout() {
      if (!window.confirm("Вернуть стандартный дашборд?")) return;
      state.layout = makeDefault();
      saveLayout(ns, state.layout);
      render();
    }
    const ADD_WIDGET_TYPES = [
      { key: "kpi", label: "KPI-карточка", desc: "Одно число с трендом", icon: "🔢" },
      { key: "line", label: "Линейный график", desc: "Динамика по времени", icon: "📈" },
      { key: "area", label: "Площадной график", desc: "Динамика с заливкой", icon: "📉" },
      { key: "bar", label: "Столбцы", desc: "Сравнение по категориям", icon: "📊" },
      { key: "hbar", label: "Горизонтальные столбцы", desc: "Топ-листы", icon: "📶" },
      { key: "stacked", label: "Stacked столбцы", desc: "Накопительные", icon: "🧱" },
      { key: "pie", label: "Круговая", desc: "Доли целого", icon: "🥧" },
      { key: "donut", label: "Кольцевая", desc: "Доли целого", icon: "🍩" },
      { key: "funnel", label: "Воронка", desc: "Этапы / статусы", icon: "🔻" },
      { key: "gauge", label: "Датчик", desc: "Прогресс к цели", icon: "🎚️" },
      { key: "table", label: "Таблица", desc: "Строки и колонки", icon: "▦" },
    ];

    function defaultWidgetForType(type) {
      const cat = state.catalog;
      const dsKey = opts.primaryDatasource || ((cat.datasources[0] || {}).key) || "seller";
      const ds = dsDef(cat, dsKey) || cat.datasources[0] || { measures: [], dimensions: [] };
      const firstMeasure = ((ds.measures || []).find((m) => m.key !== "count") || (ds.measures || [])[0] || {}).key;
      const firstDim = ((ds.dimensions || [])[0] || {}).key;
      const hasMonth = (ds.dimensions || []).some((d) => d.key === "month");
      const w = { id: uid(), type, title: "Новый виджет", w: 12, h: 6, viz: {} };
      if (type === "kpi" || type === "gauge") {
        w.w = 6; w.h = type === "gauge" ? 5 : 2;
        w.query = { datasource: dsKey, dimensions: [], measures: [{ field: firstMeasure, agg: "sum" }] };
      } else if (type === "pie" || type === "donut" || type === "funnel") {
        w.w = 10; w.h = 6;
        w.query = { datasource: dsKey, dimensions: firstDim ? [{ field: firstDim }] : [], measures: [{ field: firstMeasure, agg: "sum" }] };
      } else if (type === "table") {
        w.w = 24; w.h = 6;
        w.query = { datasource: dsKey, dimensions: firstDim ? [{ field: firstDim }] : [], measures: [{ field: firstMeasure, agg: "sum" }] };
      } else {
        const dim = hasMonth ? "month" : firstDim;
        w.query = { datasource: dsKey, dimensions: dim ? [{ field: dim }] : [], measures: [{ field: firstMeasure, agg: "sum" }], order_by: dim === "month" ? [{ field: "month", dir: "asc" }] : [] };
      }
      return w;
    }

    function addWidget() {
      const overlay = document.createElement("div");
      overlay.className = "db-modal-overlay";
      const slots = Array.isArray(opts.slots) ? opts.slots : [];
      const card = (key, label, desc, icon, kind) =>
        `<button type="button" class="db-wcard" data-add-kind="${kind}" data-add-key="${esc(key)}">
           <span class="db-wcard-icon">${icon || "▭"}</span>
           <span class="db-wcard-label">${esc(label)}</span>
           <span class="db-wcard-desc">${esc(desc || "")}</span>
         </button>`;
      overlay.innerHTML = `
        <div class="db-modal">
          <div class="db-modal-head"><strong>Добавить виджет</strong><button type="button" class="db-modal-close">✕</button></div>
          <div class="db-modal-section">Графики и данные</div>
          <div class="db-wcatalog">${ADD_WIDGET_TYPES.map((t) => card(t.key, t.label, t.desc, t.icon, "type")).join("")}</div>
          ${slots.length ? `<div class="db-modal-section">Готовые блоки</div>
          <div class="db-wcatalog">${slots.map((s) => card(s.slot, s.title, "Готовый блок дашборда", "🧩", "slot")).join("")}</div>` : ""}
        </div>`;
      document.body.appendChild(overlay);
      const close = () => overlay.remove();
      overlay.addEventListener("click", (e) => { if (e.target === overlay) close(); });
      overlay.querySelector(".db-modal-close").addEventListener("click", close);
      overlay.querySelectorAll("[data-add-key]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const kind = btn.dataset.addKind;
          const key = btn.dataset.addKey;
          let widget;
          if (kind === "slot") {
            const s = slots.find((x) => x.slot === key);
            widget = { id: uid(), type: "slot", slot: key, title: (s && s.title) || key, w: 24, h: 7 };
          } else {
            widget = defaultWidgetForType(key);
          }
          state.layout.widgets.push(widget);
          saveLayout(ns, state.layout);
          close();
          render().then(() => {
            if (kind !== "slot" && state.editing) openInspector(widget);
          });
        });
      });
    }
    function removeWidget(id) {
      state.layout.widgets = state.layout.widgets.filter((w) => w.id !== id);
      saveLayout(ns, state.layout);
      render();
    }
    function resizeWidget(id, dw, dh) {
      const w = state.layout.widgets.find((x) => x.id === id);
      if (!w) return;
      w.w = Math.max(2, Math.min(GRID_COLS, (w.w || 6) + dw));
      w.h = Math.max(1, Math.min(20, (w.h || 4) + dh));
      saveLayout(ns, state.layout);
      render();
    }

    /* drag reorder */
    function bindDrag(el) {
      el.addEventListener("dragstart", (e) => {
        if (!state.editing) { e.preventDefault(); return; }
        state.dragEl = el;
        el.classList.add("dragging");
        e.dataTransfer.effectAllowed = "move";
      });
      el.addEventListener("dragend", () => {
        el.classList.remove("dragging");
        state.dragEl = null;
        syncOrderFromDOM();
        saveLayout(ns, state.layout);
      });
    }
    grid.addEventListener("dragover", (e) => {
      if (!state.dragEl) return;
      e.preventDefault();
      const after = dragAfter(e.clientX, e.clientY);
      if (after == null) grid.appendChild(state.dragEl);
      else if (after !== state.dragEl) grid.insertBefore(state.dragEl, after);
    });
    function dragAfter(x, y) {
      const els = [...grid.querySelectorAll(".db-widget:not(.dragging)")];
      let best = null, bestD = Infinity;
      for (const el of els) {
        const b = el.getBoundingClientRect();
        const cx = b.left + b.width / 2, cy = b.top + b.height / 2;
        if (y < cy || (Math.abs(y - cy) < b.height / 2 && x < cx)) {
          const d = Math.hypot(x - cx, y - cy);
          if (d < bestD) { bestD = d; best = el; }
        }
      }
      return best;
    }
    function syncOrderFromDOM() {
      const byId = new Map(state.layout.widgets.map((w) => [w.id, w]));
      const ordered = [];
      grid.querySelectorAll(".db-widget").forEach((el) => {
        const w = byId.get(el.dataset.id);
        if (w) ordered.push(w);
      });
      if (ordered.length === state.layout.widgets.length) state.layout.widgets = ordered;
    }

    /* render */
    async function render() {
      state.catalog = await loadCatalog();
      // dispose charts
      state.charts.forEach((c) => c.dispose());
      state.charts.clear();

      renderCrossFilterChip();
      grid.innerHTML = "";
      const widgets = state.layout.widgets;
      // batch query (+ запросы предыдущего периода для сравнения KPI)
      const queries = widgets.map((w) => (w.type === "slot" || !w.query ? { datasource: "__slot__" } : applyFilters(w.query)));
      const prevIdx = {};
      widgets.forEach((w, i) => {
        if (w.type === "kpi" && w.compare && w.query) {
          let pq = withPrevPeriod(w.query);
          if (pq) { pq = withCrossFilter(pq); prevIdx[i] = queries.length; queries.push(pq); }
        }
      });
      let results = [];
      try {
        const resp = await apiPost("/api/analytics/query/batch", { queries });
        results = resp.results || [];
      } catch (e) {
        grid.innerHTML = `<div class="db-error">Ошибка загрузки данных: ${esc(e.message)}</div>`;
        return;
      }

      widgets.forEach((w, i) => {
        const el = document.createElement("div");
        el.className = "db-widget db-widget--" + (w.type || "kpi");
        el.dataset.id = w.id;
        el.style.gridColumn = "span " + (w.w || 6);
        el.style.minHeight = (w.h || 4) * ROW_H + "px";
        if (state.editing) {
          el.setAttribute("draggable", "true");
          el.appendChild(controlBar(w));
          bindDrag(el);
          bindResizeHandle(el, w);
        }
        const bodyEl = document.createElement("div");
        bodyEl.className = "db-widget-body";
        if (w.type !== "slot") {
          const head = document.createElement("div");
          head.className = "db-widget-head";
          head.textContent = w.title || "";
          el.appendChild(head);
        } else {
          el.classList.add("db-widget-slot");
        }
        el.appendChild(bodyEl);
        // Инфо-иконка «?»: при наведении показывает, за что отвечает блок
        const tipTxt = widgetHint(w, state.catalog);
        if (tipTxt) {
          const info = document.createElement("span");
          info.className = "db-info";
          info.textContent = "?";
          info.tabIndex = 0;
          info.setAttribute("role", "img");
          info.setAttribute("aria-label", tipTxt);
          info.setAttribute("data-tip", tipTxt);
          el.appendChild(info);
        }
        grid.appendChild(el);

        if (w.type === "slot") {
          if (typeof opts.renderSlot === "function") opts.renderSlot(w.slot, bodyEl);
          return;
        }
        const r = results[i] || {};
        if (r.error) { bodyEl.innerHTML = `<div class="db-error">${esc(r.error)}</div>`; return; }
        const prevR = prevIdx[i] != null ? ((results[prevIdx[i]] || {}).result || null) : null;
        renderWidget(w, r.result || { rows: [], dimensions: [], measures: [] }, bodyEl, prevR);
      });
      // повторный resize после полной раскладки grid
      requestAnimationFrame(() => state.charts.forEach((c) => c.resize()));
    }

    function controlBar(w) {
      const bar = document.createElement("div");
      bar.className = "db-widget-bar";
      const settings = w.type === "slot"
        ? ""
        : `<button type="button" data-act="settings" title="Настройки">⚙</button>`;
      bar.innerHTML = `
        <span class="db-handle" title="Перетащить">⠿ ${esc(w.title || "")}</span>
        <span class="db-bar-actions">
          ${settings}
          <button type="button" data-act="remove" class="db-remove" title="Удалить">✕</button>
        </span>`;
      const sBtn = bar.querySelector('[data-act="settings"]');
      if (sBtn) sBtn.addEventListener("click", () => openInspector(w));
      bar.querySelector('[data-act="remove"]').addEventListener("click", () => removeWidget(w.id));
      return bar;
    }

    // Перетаскивание угла для изменения ширины/высоты со снэпом к сетке (как в iOS).
    function bindResizeHandle(el, w) {
      const handle = document.createElement("div");
      handle.className = "db-resize-handle";
      handle.title = "Потяните, чтобы изменить размер";
      el.appendChild(handle);
      handle.addEventListener("pointerdown", (e) => {
        e.preventDefault();
        e.stopPropagation();
        el.setAttribute("draggable", "false"); // не запускать reorder во время ресайза
        el.classList.add("resizing");
        const gridRect = grid.getBoundingClientRect();
        const gap = 14;
        const colStep = (gridRect.width + gap) / GRID_COLS; // ширина одной колонки + зазор
        const startX = e.clientX, startY = e.clientY;
        const startW = w.w || 6, startH = w.h || 4;
        let curW = startW, curH = startH;
        try { handle.setPointerCapture(e.pointerId); } catch (_) {}
        const onMove = (ev) => {
          const dCols = Math.round((ev.clientX - startX) / colStep);
          const dRows = Math.round((ev.clientY - startY) / ROW_H);
          curW = Math.max(2, Math.min(GRID_COLS, startW + dCols));
          curH = Math.max(1, Math.min(24, startH + dRows));
          el.style.gridColumn = "span " + curW;
          el.style.minHeight = curH * ROW_H + "px";
          const ch = state.charts.get(w.id);
          if (ch) ch.resize();
        };
        const onUp = () => {
          try { handle.releasePointerCapture(e.pointerId); } catch (_) {}
          document.removeEventListener("pointermove", onMove);
          document.removeEventListener("pointerup", onUp);
          el.classList.remove("resizing");
          if (curW !== startW || curH !== startH) {
            w.w = curW; w.h = curH;
            saveLayout(ns, state.layout);
          }
          el.setAttribute("draggable", "true");
        };
        document.addEventListener("pointermove", onMove);
        document.addEventListener("pointerup", onUp);
      });
    }

    /* widget renderers */
    function renderWidget(w, result, bodyEl, prevResult) {
      const rows = result.rows || [];
      const cat = state.catalog;
      if (w.type === "kpi") {
        const mk = (w.query.measures[0] || {}).field;
        const def = measureDef(cat, w.query.datasource, mk) || { format: "number" };
        const val = Number(rows.length ? rows[0][mk] : 0) || 0;
        let deltaHTML = "";
        if (w.compare && prevResult) {
          const prevRows = prevResult.rows || [];
          const prev = Number(prevRows.length ? prevRows[0][mk] : 0) || 0;
          const diff = val - prev;
          const isMoney = def.format === "money";
          const dispDiff = (diff >= 0 ? "+" : "−") + fmtValue(Math.abs(diff), def.format);
          let pct = "";
          if (prev !== 0) {
            const p = Math.round((diff / Math.abs(prev)) * 100);
            pct = " (" + (p >= 0 ? "+" : "") + p + "%)";
          } else if (val !== 0) {
            pct = " (нов.)";
          }
          // Цвет по СМЫСЛУ, а не по направлению: для инвертированных мер
          // (например «Просрочки») уменьшение — это хорошо (зелёным).
          const good = def.invert ? diff < 0 : diff > 0;
          const cls = diff === 0 ? "db-delta-flat" : good ? "db-delta-up" : "db-delta-down";
          const text = diff === 0 ? "без изменений" : dispDiff + pct + " к прошлому месяцу";
          deltaHTML = `<div class="db-kpi-delta ${cls}">${esc(text)}</div>`;
        }
        bodyEl.innerHTML = `<div class="db-kpi">${esc(fmtValue(val, def.format))}</div>${deltaHTML}`;
        return;
      }
      if (w.type === "table") {
        const dims = result.dimensions || [];
        const meas = result.measures || [];
        const head = dims.concat(meas).map((k) => `<th>${esc(labelOf(cat, w.query.datasource, k))}</th>`).join("");
        const body = rows.map((row) => {
          const tds = dims.map((d) => `<td>${esc(row[d])}</td>`).join("") +
            meas.map((m) => `<td>${esc(fmtValue(row[m], (measureDef(cat, w.query.datasource, m) || {}).format))}</td>`).join("");
          return `<tr>${tds}</tr>`;
        }).join("");
        bodyEl.innerHTML = `<div class="db-table-wrap"><table class="db-table"><thead><tr>${head}</tr></thead><tbody>${body || `<tr><td colspan="${dims.length + meas.length}" class="db-empty">Нет данных</td></tr>`}</tbody></table></div>`;
        return;
      }
      // charts
      if (!window.echarts) { bodyEl.innerHTML = `<div class="db-error">ECharts не загружен</div>`; return; }
      const canvas = document.createElement("div");
      canvas.className = "db-chart";
      bodyEl.appendChild(canvas);
      const chart = window.echarts.init(canvas, null, { renderer: "svg" });
      chart.setOption(chartOption(w, result, cat));
      state.charts.set(w.id, chart);
      // Cross-filter: клик по элементу графика (только для одиночного измерения,
      // где dataIndex однозначно соответствует строке результата).
      const dims = (w.query.dimensions || []);
      const dimField = (dims[0] || {}).field;
      if (dimField && dims.length === 1 && w.type !== "gauge") {
        const rawCats = (result.rows || []).map((r) => r[dimField]);
        chart.on("click", (p) => {
          const raw = p && p.dataIndex != null ? rawCats[p.dataIndex] : null;
          if (raw != null && !state.editing) setCrossFilter(dimField, raw);
        });
        canvas.style.cursor = state.editing ? "" : "pointer";
      }
      // ECharts может инициализироваться до того, как контейнер получит высоту в
      // grid-раскладке → принудительный resize после layout.
      requestAnimationFrame(() => chart.resize());
    }

    function labelOf(cat, ds, key) {
      const d = dsDef(cat, ds);
      if (!d) return key;
      const dim = (d.dimensions || []).find((x) => x.key === key);
      if (dim) return dim.label;
      const m = (d.measures || []).find((x) => x.key === key);
      return m ? m.label : key;
    }

    const PALETTES = {
      blue: ["#315efb", "#16a34a", "#f59e0b", "#8b5cf6", "#ef4444", "#06b6d4", "#ec4899", "#0ea5e9"],
      warm: ["#ef4444", "#f59e0b", "#ec4899", "#8b5cf6", "#f97316", "#facc15", "#fb7185"],
      cool: ["#06b6d4", "#315efb", "#16a34a", "#8b5cf6", "#0ea5e9", "#14b8a6", "#22d3ee"],
      mono: ["#315efb", "#5b8fff", "#8fb3ff", "#1e40af", "#3b82f6", "#60a5fa", "#93c5fd"],
    };

    function chartOption(w, result, cat) {
      const rows = result.rows || [];
      const dims = result.dimensions || [];
      const measKeys = result.measures || [];
      const dim = dims[0];
      const seriesDim = dims[1]; // 2-е измерение = серия/стек
      const meas = measKeys[0];
      const def = measureDef(cat, w.query.datasource, meas) || { format: "number" };
      const viz = w.viz || {};
      const palette = PALETTES[viz.palette] || PALETTES.blue;
      const isMonth = (k) => k === "month";
      const scale = (v) => (def.format === "money" ? Math.round((Number(v) || 0) / 100) : Number(v) || 0);
      const catLabel = (v) => (isMonth(dim) ? monthShort(v) : v);
      const showLegend = viz.legend !== false;
      const moneyFmt = (v) => (def.format === "money" ? rubFmt.format(v) + " ₽" : rubFmt.format(v));
      const tip = {
        trigger: w.type === "pie" || w.type === "donut" || w.type === "funnel" ? "item" : "axis",
        valueFormatter: moneyFmt,
      };
      const titleOpt = viz.subtitle ? { title: { text: "", subtext: viz.subtitle, left: "center", subtextStyle: { color: "#7a8499" } } } : {};

      // pie / donut / funnel — одно измерение
      if (w.type === "pie" || w.type === "donut" || w.type === "funnel") {
        const data = rows.map((r) => ({ name: catLabel(r[dim]), value: scale(r[meas]) }));
        if (w.type === "funnel") {
          return Object.assign({ color: palette, tooltip: tip, legend: showLegend ? { bottom: 0, type: "scroll" } : undefined,
            series: [{ type: "funnel", left: "10%", right: "10%", top: 20, bottom: 20, label: { formatter: "{b}: {c}" }, data }] }, titleOpt);
        }
        return Object.assign({ color: palette, tooltip: tip, legend: showLegend ? { bottom: 0, type: "scroll" } : undefined,
          series: [{ type: "pie", radius: w.type === "donut" ? ["45%", "70%"] : "70%", center: ["50%", "45%"], data, label: { formatter: "{b}: {d}%" } }] }, titleOpt);
      }

      // gauge — одно значение
      if (w.type === "gauge") {
        const val = rows.length ? scale(rows[0][meas]) : 0;
        const max = Math.max(val * 1.4, 1);
        return { color: palette, series: [{
          type: "gauge", min: 0, max, splitNumber: 4,
          progress: { show: true, width: 16, itemStyle: { color: palette[0] } },
          axisLine: { lineStyle: { width: 16, color: [[1, "#e6ecf5"]] } },
          axisTick: { show: false }, splitLine: { show: false }, axisLabel: { show: false },
          pointer: { show: false }, anchor: { show: false },
          detail: { valueAnimation: true, offsetCenter: [0, 0], formatter: () => moneyFmt(val), fontSize: 20, fontWeight: 700, color: "#1d2939" },
          data: [{ value: val }],
        }] };
      }

      const horizontal = w.type === "hbar";
      const stacked = w.type === "stacked";
      const baseType = w.type === "bar" || w.type === "hbar" || w.type === "stacked" ? "bar" : "line";

      let categories, series;
      if (seriesDim && SERIES_TYPES.has(w.type)) {
        // pivot: x = уникальные dim, серии = уникальные seriesDim
        const xs = [...new Set(rows.map((r) => r[dim]))];
        const ss = [...new Set(rows.map((r) => r[seriesDim]))];
        const lookup = {};
        rows.forEach((r) => { lookup[r[dim] + "\x1f" + r[seriesDim]] = scale(r[meas]); });
        categories = xs.map(catLabel);
        series = ss.map((sv) => ({
          name: isMonth(seriesDim) ? monthShort(sv) : sv,
          type: baseType,
          stack: stacked ? "total" : undefined,
          areaStyle: w.type === "area" ? {} : undefined,
          smooth: baseType === "line",
          barMaxWidth: 40,
          data: xs.map((x) => lookup[x + "\x1f" + sv] || 0),
        }));
      } else if (measKeys.length > 1) {
        // несколько мер = несколько серий
        categories = rows.map((r) => catLabel(r[dim]));
        series = measKeys.map((mk) => ({
          name: labelOf(cat, w.query.datasource, mk),
          type: baseType,
          stack: stacked ? "total" : undefined,
          areaStyle: w.type === "area" ? {} : undefined,
          smooth: baseType === "line",
          barMaxWidth: 40,
          data: rows.map((r) => scale(r[mk])),
        }));
      } else {
        categories = rows.map((r) => catLabel(r[dim]));
        series = [{
          type: baseType,
          stack: stacked ? "total" : undefined,
          data: rows.map((r) => scale(r[meas])),
          smooth: baseType === "line",
          areaStyle: w.type === "area" ? {} : undefined,
          itemStyle: { color: palette[0] },
          barMaxWidth: 40,
        }];
      }

      const valueAxis = { type: "value", axisLabel: { color: "#7a8499", formatter: (v) => rubFmt.format(v) } };
      const catAxis = { type: "category", data: categories, axisLabel: { color: "#7a8499" } };
      return Object.assign({
        color: palette, tooltip: tip,
        legend: showLegend && series.length > 1 ? { top: 0, type: "scroll" } : undefined,
        grid: { left: 50, right: 16, top: series.length > 1 ? 34 : 16, bottom: 30, containLabel: true },
        xAxis: horizontal ? valueAxis : catAxis,
        yAxis: horizontal ? catAxis : valueAxis,
        series,
      }, titleOpt);
    }

    /* ── inspector ── */
    function openInspector(w) {
      const cat = state.catalog;
      let panel = document.querySelector(".db-inspector");
      if (panel) panel.remove();
      panel = document.createElement("div");
      panel.className = "db-inspector";
      const ds = dsDef(cat, w.query.datasource);
      const viz = w.viz || {};
      const PALETTE_OPTS = [["blue", "Синяя"], ["warm", "Тёплая"], ["cool", "Холодная"], ["mono", "Монохром"]];
      panel.innerHTML = `
        <div class="db-insp-head"><strong>Настройки виджета</strong><button type="button" class="db-insp-close">✕</button></div>
        <div class="db-insp-section">Данные</div>
        <label>Заголовок<input class="db-f-title" value="${esc(w.title || "")}"></label>
        <label>Тип<select class="db-f-type">${CHART_TYPES.map((t) => `<option value="${t.key}" ${t.key === w.type ? "selected" : ""}>${t.label}</option>`).join("")}</select></label>
        <label>Источник данных<select class="db-f-ds">${(cat.datasources || []).map((d) => `<option value="${d.key}" ${d.key === w.query.datasource ? "selected" : ""}>${esc(d.label)}</option>`).join("")}</select></label>
        <label>Измерение (ось X / группировка)<select class="db-f-dim"></select></label>
        <label class="db-f-series-wrap">Серия (разбивка, 2-е измерение)<select class="db-f-series"></select></label>
        <label>Мера (значение)<select class="db-f-measure"></select></label>
        <label>Агрегация<select class="db-f-agg"></select></label>
        <div class="db-insp-section">Оформление</div>
        <label>Подзаголовок<input class="db-f-subtitle" value="${esc(viz.subtitle || "")}"></label>
        <label>Цветовая схема<select class="db-f-palette">${PALETTE_OPTS.map(([k, l]) => `<option value="${k}" ${k === (viz.palette || "blue") ? "selected" : ""}>${l}</option>`).join("")}</select></label>
        <label class="db-check"><input type="checkbox" class="db-f-legend" ${viz.legend !== false ? "checked" : ""}> Показывать легенду</label>
        <div class="db-insp-actions"><button type="button" class="db-insp-apply">Применить</button></div>`;
      document.body.appendChild(panel);

      const fType = panel.querySelector(".db-f-type");
      const fDs = panel.querySelector(".db-f-ds");
      const fDim = panel.querySelector(".db-f-dim");
      const fSeries = panel.querySelector(".db-f-series");
      const fSeriesWrap = panel.querySelector(".db-f-series-wrap");
      const fMeas = panel.querySelector(".db-f-measure");
      const fAgg = panel.querySelector(".db-f-agg");

      function toggleSeriesVisibility() {
        fSeriesWrap.style.display = SERIES_TYPES.has(fType.value) ? "" : "none";
      }
      function fillForDs(dsKey, keepCurrent) {
        const d = dsDef(cat, dsKey);
        const curDim = keepCurrent ? (w.query.dimensions[0] || {}).field : null;
        const curSeries = keepCurrent ? (w.query.dimensions[1] || {}).field : null;
        const curMeas = keepCurrent ? (w.query.measures[0] || {}).field : null;
        const dimOpts = (sel) => `<option value="">— нет —</option>` + (d.dimensions || []).map((x) => `<option value="${x.key}" ${x.key === sel ? "selected" : ""}>${esc(x.label)}</option>`).join("");
        fDim.innerHTML = dimOpts(curDim);
        fSeries.innerHTML = dimOpts(curSeries);
        fMeas.innerHTML = (d.measures || []).map((x) => `<option value="${x.key}" ${x.key === curMeas ? "selected" : ""}>${esc(x.label)}</option>`).join("");
        fillAgg();
      }
      function fillAgg() {
        const d = dsDef(cat, fDs.value);
        const m = (d.measures || []).find((x) => x.key === fMeas.value);
        const cur = (w.query.measures[0] || {}).agg;
        fAgg.innerHTML = (m ? m.aggs : ["sum"]).map((a) => `<option value="${a}" ${a === cur ? "selected" : ""}>${a}</option>`).join("");
      }
      fillForDs(w.query.datasource, true);
      toggleSeriesVisibility();
      fType.addEventListener("change", toggleSeriesVisibility);
      fDs.addEventListener("change", () => fillForDs(fDs.value, false));
      fMeas.addEventListener("change", fillAgg);

      panel.querySelector(".db-insp-close").addEventListener("click", () => panel.remove());
      panel.querySelector(".db-insp-apply").addEventListener("click", () => {
        w.title = panel.querySelector(".db-f-title").value;
        w.type = fType.value;
        w.query.datasource = fDs.value;
        const dims = [];
        if (fDim.value) dims.push({ field: fDim.value });
        if (fSeries.value && fSeries.value !== fDim.value && SERIES_TYPES.has(fType.value)) dims.push({ field: fSeries.value });
        w.query.dimensions = dims;
        const measField = fMeas.value;
        const agg = measField === "count" ? "count" : fAgg.value || "sum";
        w.query.measures = [{ field: measField, agg }];
        w.query.order_by = fDim.value === "month" ? [{ field: "month", dir: "asc" }] : [];
        w.viz = {
          subtitle: panel.querySelector(".db-f-subtitle").value.trim(),
          palette: panel.querySelector(".db-f-palette").value,
          legend: panel.querySelector(".db-f-legend").checked,
        };
        saveLayout(ns, state.layout);
        panel.remove();
        render();
      });
    }

    // resize charts on window resize
    const onResize = () => state.charts.forEach((c) => c.resize());
    window.addEventListener("resize", onResize);

    (async function init() {
      await loadServerList();
      if (state.serverId) {
        dashSel.value = "srv:" + state.serverId;
        await applyServerSelection("srv:" + state.serverId);
      } else {
        render();
      }
    })();

    return { render, destroy() { window.removeEventListener("resize", onResize); state.charts.forEach((c) => c.dispose()); } };
  }

  return { mount, loadCatalog, sellerDefaultLayout };
})();
