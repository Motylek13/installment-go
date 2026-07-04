const titles = {
  dashboard: "Дашборд",
  clients: "Мои клиенты",
  merchants: "Мой магазин",
  investors: "Инвесторы",
  products: "Товары",
  contracts: "Договоры",
  contractCreate: "Новый договор",
  payments: "Платежи",
  notifications: "Уведомления",
  clientPortal: "Мои рассрочки",
  excel: "Excel",
  finance: "Финансы",
  scoring: "Скоринг",
  accounts: "Аккаунты",
  supportReports: "Отчёты о проблемах",
  billing: "Тариф",
  settings: "Настройки",
  publicView: "Рассрочки",
};

const ADMIN_PAGES = new Set(["accounts", "supportReports", "settings"]);
/** Пункты меню, недоступные продавцам (только admin / buyer). */
const SELLER_HIDDEN_NAV = new Set(["accounts", "supportReports", "clientPortal"]);
const SELLER_PAGES = new Set([
  "dashboard",
  "clients",
  "merchants",
  "investors",
  "products",
  "contracts",
  "contractCreate",
  "payments",
  "notifications",
  "finance",
  "excel",
  "scoring",
  "billing",
  "settings",
]);

const ONBOARDING_DISMISS_KEY = "installment_onboarding_dismissed";
const NAV_SIMPLE_KEY = "installment_nav_simple";
const THEME_STORAGE_KEY = "installment_theme";

const COMMAND_PAGES = [
  { type: "page", label: "Дашборд", page: "dashboard", hint: "Обзор" },
  { type: "page", label: "Новый договор", page: "contractCreate", hint: "Мастер создания" },
  { type: "page", label: "Договоры", page: "contracts", hint: "Список договоров" },
  { type: "page", label: "Клиенты", page: "clients", hint: "База клиентов" },
  { type: "page", label: "Платежи", page: "payments", hint: "Оплаты" },
  { type: "page", label: "Уведомления", page: "notifications", hint: "Просрочка" },
  { type: "page", label: "Тариф", page: "billing", hint: "Подписка" },
  { type: "page", label: "Настройки", page: "settings", hint: "Аккаунт и 2FA" },
  { type: "page", label: "Товары", page: "products", hint: "Каталог" },
  { type: "page", label: "Инвесторы", page: "investors", hint: "Финансы" },
  { type: "page", label: "Excel", page: "excel", hint: "Импорт" },
];

const PAGE_STORAGE_KEY = "installment_page";

const SENSITIVE_URL_PARAMS = new Set([
  "password",
  "pass",
  "pwd",
  "token",
  "secret",
  "code",
  "new_password",
  "current_password",
  "secret_key",
]);

const ALLOWED_URL_PARAMS = new Set([
  "checkout_id",
  "purpose",
  "payment",
  "oauth",
  "link",
  "status",
  "message",
]);

const API_ERROR_RU = {
  "invalid email or password": "Неверный email или пароль",
  unauthorized: "Неверный email или пароль",
  "аккаунт деактивирован": "Аккаунт деактивирован",
  "csrf token required": "Обновите страницу (Ctrl+F5) и повторите загрузку",
  "invalid csrf token": "Обновите страницу (Ctrl+F5) и повторите загрузку",
  subscription_required: "Нужен тариф 500 ₽/мес — оформите в разделе «Тариф»",
};

function translateApiError(message) {
  const key = String(message || "").trim();
  if (!key) return "Ошибка запроса";
  const lower = key.toLowerCase();
  return API_ERROR_RU[key] || API_ERROR_RU[lower] || key;
}

function sanitizeURLCredentials() {
  try {
    const url = new URL(window.location.href);
    let dirty = false;
    let hadPassword = false;
    SENSITIVE_URL_PARAMS.forEach((key) => {
      if (url.searchParams.has(key)) {
        url.searchParams.delete(key);
        dirty = true;
        if (key === "password" || key === "pass" || key === "pwd") {
          hadPassword = true;
        }
      }
    });
    if (hadPassword && url.searchParams.has("email")) {
      url.searchParams.delete("email");
      dirty = true;
    }
    if (dirty) {
      const next = url.pathname + url.search + url.hash;
      window.history.replaceState(null, "", next);
    }
  } catch {
    /* ignore */
  }
}

function allowedSearchString() {
  try {
    const url = new URL(window.location.href);
    const out = new URLSearchParams();
    for (const [key, value] of url.searchParams.entries()) {
      if (ALLOWED_URL_PARAMS.has(key)) {
        out.set(key, value);
      }
    }
    const encoded = out.toString();
    return encoded ? `?${encoded}` : "";
  } catch {
    return "";
  }
}

sanitizeURLCredentials();

function isDeactivatedUser(user = state.user) {
  return Boolean(user?.deactivated);
}

function defaultPageForUser(user) {
  if (isDeactivatedUser(user)) return "settings";
  if (user?.role === "admin") return "accounts";
  if (user?.role === "buyer") return "clientPortal";
  return "dashboard";
}

function isValidPage(page) {
  return Boolean(page && titles[page]);
}

function isBuyerUser(user = state.user) {
  return user?.role === "buyer";
}

function canAccessPage(page, user = state.user) {
  if (!isValidPage(page) || !user) return false;
  if (isDeactivatedUser(user)) return page === "settings";
  if (user.role === "admin") return ADMIN_PAGES.has(page);
  if (user.role === "buyer") return page === "clientPortal";
  if (page === "accounts" || page === "clientPortal") return false;
  return SELLER_PAGES.has(page);
}

function persistPage(page) {
  if (isValidPage(page)) {
    localStorage.setItem(PAGE_STORAGE_KEY, page);
  }
}

function publicTokenFromLocation() {
  const hash = window.location.hash.replace(/^#\/?/, "").trim();
  if (hash.startsWith("public/")) {
    return hash.slice(7).trim();
  }
  return "";
}

function inviteParamsFromLocation() {
  const hash = window.location.hash.replace(/^#\/?/, "").trim();
  if (!hash.startsWith("accept-invite")) return null;
  const qIndex = hash.indexOf("?");
  if (qIndex === -1) return null;
  const params = new URLSearchParams(hash.slice(qIndex + 1));
  const token = params.get("token");
  const email = params.get("email");
  if (!token || !email) return null;
  return { token, email };
}

function showInviteAcceptPage(token, email) {
  document.body.classList.add("auth-mode");
  $("authGate")?.classList.add("hidden");
  $("emailGate")?.classList.add("hidden");
  $("appContent")?.classList.add("hidden");
  const gate = $("inviteGate");
  if (gate) gate.classList.remove("hidden");

  const form = $("acceptInviteForm");
  const msg = $("acceptInviteMessage");
  if (!form) return;
  if (form.dataset.bound === "1") return;
  form.dataset.bound = "1";

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(form);
    if (data.password !== data.password2) {
      if (msg) { msg.textContent = "Пароли не совпадают"; msg.className = "login-form-message danger"; }
      return;
    }
    try {
      await fetch("/api/auth/accept-invite", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, token, password: data.password }),
      }).then(async (res) => {
        const json = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(json.message || json.error || "Ошибка активации");
        return json;
      });
      if (msg) { msg.textContent = "Аккаунт активирован! Выполняем вход…"; msg.className = "login-form-message success"; }
      // Чистим hash и логинимся автоматически
      window.history.replaceState(null, "", window.location.pathname);
      if (gate) gate.classList.add("hidden");
      $("authGate")?.classList.remove("hidden");
      // Prefill login form
      const loginEmail = $("loginForm")?.querySelector('[name="email"]');
      const loginPw = $("loginForm")?.querySelector('[name="password"]');
      if (loginEmail) loginEmail.value = email;
      if (loginPw) loginPw.value = data.password;
      $("loginSubmitBtn")?.click();
    } catch (error) {
      if (msg) { msg.textContent = error.message; msg.className = "login-form-message danger"; }
    }
  });
}

function pageFromLocation() {
  const hash = window.location.hash.replace(/^#\/?/, "").trim();
  if (hash.startsWith("public/")) {
    return "publicView";
  }
  if (isValidPage(hash)) {
    return hash;
  }
  const stored = localStorage.getItem(PAGE_STORAGE_KEY);
  const user = JSON.parse(localStorage.getItem("installment_user") || "null");
  if (isValidPage(stored)) {
    if (user?.role === "buyer" && stored !== "clientPortal") {
      return "clientPortal";
    }
    return stored;
  }
  return user?.role === "buyer" ? "clientPortal" : "dashboard";
}

function pageURL(page) {
  const base = `${window.location.pathname || "/"}${allowedSearchString()}`;
  return isValidPage(page) ? `${base}#/${page}` : base;
}

function syncPageToURL(page) {
  if (!isValidPage(page)) return;
  const hash = `#/${page}`;
  const next = pageURL(page);
  if (window.location.hash !== hash) {
    history.replaceState(null, "", next);
  }
}

function applyPageToDOM(page) {
  if (!isValidPage(page)) return;
  const titleEl = document.getElementById("pageTitle");
  if (titleEl) {
    titleEl.textContent = titles[page] || "Installment Go";
  }
  const navPage = page === "contractCreate" ? "contracts" : page;
  document.querySelectorAll("#nav button[data-page]").forEach((button) => {
    button.classList.toggle("active", button.dataset.page === navPage);
  });
  document.querySelectorAll(".page").forEach((section) => {
    section.classList.toggle("active", section.id === `page-${page}`);
  });
}

const SESSION_IDLE_MS = 30 * 60 * 1000;
let csrfToken = "";
let lastActivityAt = Date.now();
let idleTimer = null;

function touchActivity() {
  lastActivityAt = Date.now();
}

function resetIdleTimer() {
  if (idleTimer) clearTimeout(idleTimer);
  if (!state.user) return;
  idleTimer = setTimeout(async () => {
    if (Date.now() - lastActivityAt < SESSION_IDLE_MS) {
      resetIdleTimer();
      return;
    }
    try {
      await api("/api/auth/logout", { method: "POST" });
    } catch {
      /* ignore */
    }
    clearAuthState();
    showToast("Сессия завершена из‑за неактивности", "warning");
    renderShell();
  }, SESSION_IDLE_MS + 1000);
}

async function ensureCSRF() {
  try {
    const data = await fetch("/api/auth/csrf", { credentials: "same-origin" }).then((r) => r.json());
    csrfToken = data?.csrf_token || "";
  } catch {
    csrfToken = "";
  }
}

const state = {
  page: pageFromLocation(),
  token: "",
  user: JSON.parse(localStorage.getItem("installment_user") || "null"),
  sidebarCollapsed: localStorage.getItem("installment_sidebar_collapsed") === "true",
  selectedContractId: localStorage.getItem("installment_contract") || "",
  users: [],
  platformUsers: [],
  clients: [],
  clientReviews: [],
  clientProfile: null,
  selectedClientId: null,
  clientDataChanges: [],
  globalClientPending: [],
  globalClientPage: 0,
  clientSearchResults: [],
  merchants: [],
  investors: [],
  investorForecastMonths: 6,
  investorOverview: null,
  earnings: null,
  products: [],
  contracts: [],
  payments: [],
  selectedPaymentId: "",
  notifications: [],
  clientPortal: null,
  contractDetail: null,
  dashboardMonth: localStorage.getItem("installment_dashboard_month") || "",
  clientSuggestionsExpanded: false,
  contractFiltersOpen: false,
  stats: null,
  authProviders: null,
  pendingVerifyEmail: "",
  emailDevCode: "",
  subscription: null,
  contractInvestorRows: [],
  contractWizardStep: 1,
  contractTermsManualMarkup: false,
  notificationFilter: "all",
  opsFilter: "today",
  financeTab: "cash",
  cashOverview: null,
  cardOverview: null,
  dealAnalytics: null,
  contractMessages: null,
  supportReports: [],
  supportReportsStatusFilter: "active",
  supportReportsCounts: {},
  selectedSupportReportId: "",
  platformFeatures: null,
};

const CONTRACT_WIZARD_STEPS = [
  { step: 1, title: "Клиент" },
  { step: 2, title: "Товар" },
  { step: 3, title: "Инвесторы" },
  { step: 4, title: "Условия" },
  { step: 5, title: "Проверка" },
];

const $ = (id) => document.getElementById(id);

function escapeHtml(s) {
  return String(s)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

const loadingStack = [];

function renderGlobalLoader() {
  const loader = $("globalLoader");
  const progress = $("pageProgress");
  const count = loadingStack.length;
  if (progress) {
    progress.classList.toggle("hidden", count === 0);
    progress.setAttribute("aria-hidden", count === 0 ? "true" : "false");
  }
  if (!loader) return;
  if (count === 0) {
    loader.classList.add("hidden");
    loader.setAttribute("aria-busy", "false");
    return;
  }
  loader.classList.remove("hidden");
  loader.setAttribute("aria-busy", "true");
  const text = $("globalLoaderText");
  if (text) text.textContent = loadingStack[count - 1] || "Загрузка…";
  const badge = $("globalLoaderCount");
  if (badge) {
    if (count > 1) {
      badge.textContent = `×${count}`;
      badge.classList.remove("hidden");
    } else {
      badge.classList.add("hidden");
    }
  }
}

function beginLoading(label = "Загрузка…") {
  loadingStack.push(label);
  renderGlobalLoader();
}

function endLoading() {
  if (loadingStack.length > 0) loadingStack.pop();
  renderGlobalLoader();
}

function clearLoadingStack() {
  loadingStack.length = 0;
  renderGlobalLoader();
}

function setLoadingMessage(label) {
  if (loadingStack.length > 0) {
    loadingStack[loadingStack.length - 1] = label;
  } else {
    loadingStack.push(label);
  }
  renderGlobalLoader();
}

async function withLoading(label, fn) {
  beginLoading(label);
  try {
    return await fn();
  } finally {
    endLoading();
  }
}

function setButtonLoading(button, loading) {
  if (!button) return;
  if (loading) {
    if (!button.dataset.loadingActive) {
      button.dataset.loadingActive = "1";
      if (!button.querySelector(".btn-label")) {
        const label = document.createElement("span");
        label.className = "btn-label";
        label.textContent = button.textContent;
        button.textContent = "";
        button.appendChild(label);
      }
    }
    button.classList.add("is-loading");
    button.disabled = true;
    button.setAttribute("aria-busy", "true");
  } else {
    button.classList.remove("is-loading");
    button.disabled = false;
    button.removeAttribute("aria-busy");
    delete button.dataset.loadingActive;
  }
}

function showToast(message, type = "neutral", durationMs = 3500) {
  const toast = $("toast");
  if (!toast) return;
  toast.textContent = message;
  toast.className = `toast ${type}`;
  toast.setAttribute("role", "alert");
  toast.classList.remove("hidden");
  /* Поверх любых слоёв и поверх .hidden !important в старых/встроенных браузерах */
  toast.style.setProperty("display", "block", "important");
  toast.style.setProperty("visibility", "visible", "important");
  toast.style.setProperty("opacity", "1", "important");
  toast.style.setProperty("z-index", "2147483646", "important");
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => {
    toast.classList.add("hidden");
    toast.style.removeProperty("display");
    toast.style.removeProperty("visibility");
    toast.style.removeProperty("opacity");
    toast.style.removeProperty("z-index");
  }, durationMs);
}

/** Сумма в рублях: пробел между тысячами, запятая перед копейками (10 000,50). */
function formatAmount(value, fractionDigits = 2) {
  const n = Number(value);
  if (!Number.isFinite(n)) {
    return fractionDigits > 0 ? "0,00" : "0";
  }
  const negative = n < 0;
  const abs = Math.abs(n);
  let intPart;
  let decPart = "";
  if (fractionDigits > 0) {
    const fixed = abs.toFixed(fractionDigits);
    [intPart, decPart] = fixed.split(".");
  } else {
    intPart = String(Math.round(abs));
  }
  const grouped = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, " ");
  const body = decPart ? `${grouped},${decPart}` : grouped;
  return negative ? `−${body}` : body;
}

function money(value) {
  return formatAmount(value, 2);
}

/** Кол. 57 «Рассрочка»: на старых данных price иногда = остаток, а не полная сумма. */
function formatClientEmail(email) {
  const value = String(email || "").trim();
  if (!value || value.endsWith("@local") || value.startsWith("client-")) {
    return "без email (аккаунт не создан)";
  }
  return value;
}

function contractMarkupPercentOnCost(contract, product) {
  let markup = numberOrZero(contract?.interest_rate);
  const months = numberOrZero(contract?.term_months);
  const termRow = (product?.installment_terms || []).find((t) => t.months === months);
  if (termRow?.markup_percent > 0) markup = termRow.markup_percent;
  return markup;
}

/** Кол. «Рассрочка» (57): себестоимость + наценка %; не завышать product.price / взнос+тело. */
function contractSellingPrice(contract, product) {
  const down = numberOrZero(contract?.down_payment);
  const installment = numberOrZero(contract?.total_amount);
  const price = numberOrZero(product?.price);
  const cost = contractCostPrice(product);
  const fromDeal = down > 0 && installment > 0 ? down + installment : 0;
  const isRasul = String(contract?.notes || "").includes("Импорт Excel «Расул»");

  if (isRasul || cost > 0) {
    const markup = contractMarkupPercentOnCost(contract, product);
    const fromCost = markup > 0 ? Math.round(cost * (1 + markup / 100)) : 0;
    if (fromCost > 0) {
      if (fromDeal > 0) {
        const pctDeal = contractCostMarkupPercent(cost, fromDeal);
        if (fromDeal > fromCost * 1.02 && markup > 0 && pctDeal > markup + 3) return fromCost;
        if (fromDeal > fromCost * 1.02) return fromCost;
        return fromDeal;
      }
      return fromCost;
    }
    if (fromDeal > 0) return fromDeal;
    return price;
  }
  const term = Math.max(1, numberOrZero(contract?.term_months));
  const monthly = numberOrZero(contract.monthly_payment);
  const candidates = [];
  if (price > 0) candidates.push(price);
  if (fromDeal > 0) candidates.push(fromDeal);
  if (down > 0 && monthly > 0 && term > 0) candidates.push(down + monthly * term);
  return candidates.length ? Math.min(...candidates.filter((v) => v > 0)) : 0;
}

function contractCostMarkupPercent(cost, selling) {
  const c = numberOrZero(cost);
  const s = numberOrZero(selling);
  if (c <= 0 || s <= c) return 0;
  return Math.round(((s - c) / c) * 10000) / 100;
}

function contractCostPrice(product) {
  return numberOrZero(product?.cost);
}

function contractFinanceCurrency(contract, product) {
  return contract?.currency || product?.currency || "RUB";
}

function renderContractFinanceLines(contract, product, { compact = false } = {}) {
  const currency = contractFinanceCurrency(contract, product);
  const cost = contractCostPrice(product);
  const selling = contractSellingPrice(contract, product);
  const down = numberOrZero(contract.down_payment);
  const installment = numberOrZero(contract.total_amount);
  const paid = numberOrZero(contract.total_paid);
  const remaining = numberOrZero(contract.remaining_amount);
  const rate = contract.interest_rate ?? 0;
  const markupOnCost = contractCostMarkupPercent(cost, selling);
  const termMarkup = contractMarkupPercentOnCost(contract, product);
  const displayMarkup = termMarkup > 0 ? termMarkup : markupOnCost > 0 ? markupOnCost : rate;

  if (compact) {
    const costBit = cost > 0 ? `себест. ${money(cost)}` : "";
    return [
      costBit,
      `рассрочка ${money(selling)}`,
      `взнос ${money(down)}`,
      `к оплате ${money(installment)}`,
      `остаток ${money(remaining)}`,
    ]
      .filter(Boolean)
      .join(" · ");
  }

  const row = (label, value, emphasis = false) =>
    `<div class="row${emphasis ? " emphasis" : ""}"><span class="muted">${label}</span><strong>${money(value)} ${currency}</strong></div>`;

  const rows = [];
  if (cost > 0) {
    rows.push(row("Себестоимость (цена)", cost));
  } else {
    rows.push(`<div class="row"><span class="muted">Себестоимость (цена)</span><strong class="muted">не указана</strong></div>`);
  }
  rows.push(row("Рассрочка (цена с наценкой)", selling));
  if (displayMarkup > 0) {
    const hint =
      markupOnCost > 0 && displayMarkup > 0 && Math.abs(markupOnCost - displayMarkup) > 0.5
        ? ` <span class="muted">(фактически к себестоимости ${markupOnCost}%)</span>`
        : "";
    rows.push(`<div class="row"><span class="muted">Наценка к себестоимости</span><strong>${displayMarkup}%</strong>${hint}</div>`);
  }
  rows.push(row("Первый взнос", down));
  rows.push(row("К оплате в рассрочку (после первого взноса)", installment, true));
  rows.push(row("Оплачено по графику", paid));
  rows.push(row("Остаток к оплате", remaining, true));
  return `<div class="contract-finance-lines">${rows.join("")}</div>`;
}

const SCHEDULE_STATUS_LABELS = {
  paid: "Оплачен",
  pending: "Ожидает",
  partial: "Частично",
  overdue: "Просрочен",
};

const CONTRACT_STATUS_LABELS = {
  active: "Активен",
  completed: "Завершён",
  overdue: "Просрочен",
  cancelled: "Отменён",
};

function pluralDays(n) {
  const abs = Math.abs(Math.trunc(n));
  const mod10 = abs % 10;
  const mod100 = abs % 100;
  if (mod100 >= 11 && mod100 <= 14) return `${n} дней`;
  if (mod10 === 1) return `${n} день`;
  if (mod10 >= 2 && mod10 <= 4) return `${n} дня`;
  return `${n} дней`;
}

function scheduleItemDueAmount(item) {
  if (!item) return 0;
  return Math.max(
    0,
    numberOrZero(item.total_amount) + numberOrZero(item.penalty_amount) - numberOrZero(item.paid_amount),
  );
}

function isScheduleOverdue(item) {
  if (!item || item.status === "paid") return false;
  return item.status === "overdue" || numberOrZero(item.days_overdue) > 0;
}

function computeBuyerContractStats(contract, schedule = [], product = null) {
  const items = Array.isArray(schedule) ? schedule : [];
  const paidItems = items.filter((item) => item.status === "paid");
  const unpaidItems = items.filter((item) => item.status !== "paid");
  const overdueItems = items.filter((item) => isScheduleOverdue(item));
  const next = unpaidItems[0] || null;
  const totalPenalty = items.reduce((sum, item) => sum + numberOrZero(item.penalty_amount), 0);
  const totalDueNow = unpaidItems.reduce((sum, item) => sum + scheduleItemDueAmount(item), 0);
  const overdueDue = overdueItems.reduce((sum, item) => sum + scheduleItemDueAmount(item), 0);
  const maxDaysOverdue = overdueItems.reduce((max, item) => Math.max(max, numberOrZero(item.days_overdue)), 0);
  const installmentBody = numberOrZero(contract?.total_amount);
  const sellingTotal = contractSellingPrice(contract, product) || installmentBody;
  const totalPaid = numberOrZero(contract?.total_paid);
  const paidPercent =
    sellingTotal > 0 ? Math.min(100, Math.round((totalPaid / sellingTotal) * 100)) : totalPaid > 0 ? 100 : 0;

  return {
    currency: contractFinanceCurrency(contract, null),
    totalAmount: sellingTotal,
    installmentBody,
    totalPaid,
    remaining: numberOrZero(contract?.remaining_amount),
    downPayment: numberOrZero(contract?.down_payment),
    monthlyPayment: numberOrZero(contract?.monthly_payment),
    termMonths: numberOrZero(contract?.term_months),
    startDate: contract?.start_date || "",
    endDate: contract?.end_date || "",
    paymentsTotal: items.length,
    paymentsPaid: paidItems.length,
    paymentsLeft: unpaidItems.length,
    paymentsOverdue: overdueItems.length,
    totalPenalty,
    totalDueNow,
    overdueDue,
    maxDaysOverdue,
    overdueItems,
    hasOverdue: overdueItems.length > 0 || contract?.status === "overdue",
    next,
    nextDue: scheduleItemDueAmount(next),
    paidPercent,
  };
}

function computeBuyerPortalSummary(contractRows = []) {
  const summary = {
    contractsCount: contractRows.length,
    totalAmount: 0,
    totalPaid: 0,
    totalRemaining: 0,
    totalDueNow: 0,
    overdueDue: 0,
    paymentsLeft: 0,
    paymentsOverdue: 0,
    totalPenalty: 0,
    maxDaysOverdue: 0,
    currency: "RUB",
  };
  contractRows.forEach((row) => {
    const stats = computeBuyerContractStats(row.contract, row.schedule, row.product);
    summary.currency = stats.currency || summary.currency;
    summary.totalAmount += stats.totalAmount;
    summary.totalPaid += stats.totalPaid;
    summary.totalRemaining += stats.remaining;
    summary.totalDueNow += stats.totalDueNow;
    summary.overdueDue += stats.overdueDue;
    summary.paymentsLeft += stats.paymentsLeft;
    summary.paymentsOverdue += stats.paymentsOverdue;
    summary.totalPenalty += stats.totalPenalty;
    summary.maxDaysOverdue = Math.max(summary.maxDaysOverdue, stats.maxDaysOverdue);
  });
  return summary;
}

function buyerPill(status, kind = "schedule") {
  const map = kind === "contract" ? CONTRACT_STATUS_LABELS : SCHEDULE_STATUS_LABELS;
  const cls = {
    active: "success",
    completed: "success",
    paid: "success",
    pending: "neutral",
    partial: "warning",
    overdue: "danger",
    cancelled: "danger",
  };
  return `<span class="pill ${cls[status] || "neutral"}">${map[status] || status || "—"}</span>`;
}

function renderBuyerStatCard(label, value, { emphasis = false, danger = false } = {}) {
  const mod = [emphasis ? "buyer-stat--emphasis" : "", danger ? "buyer-stat--danger" : ""].filter(Boolean).join(" ");
  return `<div class="buyer-stat ${mod}"><span class="buyer-stat-label">${escapeHtml(label)}</span><strong>${value}</strong></div>`;
}

function renderBuyerPortalSummaryHTML(summary) {
  if (!summary.contractsCount) return "";
  const penaltyBit =
    summary.totalPenalty > 0
      ? renderBuyerStatCard("Пени по графику", money(summary.totalPenalty), { danger: true })
      : "";
  const overdueBit =
    summary.paymentsOverdue > 0
      ? renderBuyerStatCard(
          "Просрочено платежей",
          String(summary.paymentsOverdue),
          { danger: true },
        ) + renderBuyerStatCard("К погашению с пенями", money(summary.overdueDue), { danger: true, emphasis: true })
      : "";
  return `
    <h2 class="buyer-section-title">Ваши рассрочки</h2>
    <div class="buyer-stat-grid buyer-stat-grid--summary">
      ${renderBuyerStatCard("Договоров", String(summary.contractsCount))}
      ${renderBuyerStatCard("Сумма рассрочек", money(summary.totalAmount))}
      ${renderBuyerStatCard("Оплачено", money(summary.totalPaid), { emphasis: true })}
      ${renderBuyerStatCard("Осталось", money(summary.totalRemaining), { emphasis: true })}
      ${renderBuyerStatCard("К оплате по графику", money(summary.totalDueNow))}
      ${renderBuyerStatCard("Платежей осталось", String(summary.paymentsLeft))}
      ${penaltyBit}
      ${overdueBit}
    </div>`;
}

function renderBuyerOverdueAlertsHTML(contractRows) {
  const blocks = contractRows
    .map((row) => {
      const stats = computeBuyerContractStats(row.contract, row.schedule, row.product);
      if (!stats.hasOverdue) return "";
      const product = row.product?.name || "Товар";
      const lines = stats.overdueItems
        .map((item) => {
          const due = scheduleItemDueAmount(item);
          const penalty = numberOrZero(item.penalty_amount);
          const days = numberOrZero(item.days_overdue);
          return `<li><strong>№${item.installment_number}</strong> · срок ${escapeHtml(item.due_date)} · к оплате <strong>${money(due)}</strong>${penalty > 0 ? ` (пеня ${money(penalty)})` : ""}${days > 0 ? ` · ${pluralDays(days)}` : ""}</li>`;
        })
        .join("");
      return `
        <div class="buyer-alert buyer-alert--danger">
          <strong>Просрочка · ${escapeHtml(row.contract.number)}</strong>
          <p class="muted">${escapeHtml(product)} · ${escapeHtml(row.merchant?.name || "Продавец")}</p>
          <p>Нужно погасить <strong>${money(stats.overdueDue)}</strong>${stats.maxDaysOverdue > 0 ? ` · максимум ${pluralDays(stats.maxDaysOverdue)}` : ""}</p>
          <ul class="buyer-overdue-list">${lines}</ul>
        </div>`;
    })
    .filter(Boolean);
  return blocks.join("");
}

function renderBuyerContractCardHTML(
  { contract, product, merchant, schedule, yookassa_enabled: yookassaEnabled },
  { allowPay = true } = {},
) {
  const yookassa = allowPay && Boolean(yookassaEnabled);
  const stats = computeBuyerContractStats(contract, schedule, product);
  const currency = stats.currency;
  const progressPct = stats.paidPercent;
  const next = stats.next;
  const termLine = [
    stats.termMonths ? `${stats.termMonths} мес.` : "",
    stats.startDate ? `с ${stats.startDate}` : "",
    stats.endDate ? `до ${stats.endDate}` : "",
  ]
    .filter(Boolean)
    .join(" · ");

  const overdueBlock = stats.hasOverdue
    ? `
      <div class="buyer-alert buyer-alert--danger buyer-alert--compact">
        <strong>Просроченные платежи: ${stats.paymentsOverdue}</strong>
        <p>К погашению с учётом пеней: <strong>${money(stats.overdueDue)} ${currency}</strong>${stats.maxDaysOverdue > 0 ? ` · до ${pluralDays(stats.maxDaysOverdue)}` : ""}</p>
      </div>`
    : "";

  const nextBlock = next
    ? `
      <div class="buyer-next-payment${stats.hasOverdue && isScheduleOverdue(next) ? " buyer-next-payment--overdue" : ""}">
        <span class="buyer-next-payment-label">Ближайший платёж</span>
        <p><strong>${escapeHtml(next.due_date)}</strong> · платёж ${money(next.total_amount)}${numberOrZero(next.penalty_amount) > 0 ? ` + пеня ${money(next.penalty_amount)}` : ""}</p>
        <p class="buyer-next-payment-due">К оплате: <strong>${money(stats.nextDue)} ${currency}</strong>${isScheduleOverdue(next) && numberOrZero(next.days_overdue) > 0 ? ` · ${pluralDays(next.days_overdue)}` : ""}</p>
        ${
          yookassa
            ? `<button type="button" class="primary" data-pay-installment="${contract.id}:${next.id}">Оплатить ${money(stats.nextDue)}</button>`
            : allowPay
              ? `<p class="muted">Онлайн-оплата у этого продавца пока недоступна — свяжитесь с продавцом.</p>`
              : ""
        }
      </div>`
    : `<p class="muted buyer-next-payment">Все платежи по графику отмечены как оплаченные.</p>`;

  const scheduleRows = schedule.map((item) => {
    const due = scheduleItemDueAmount(item);
    const penalty = numberOrZero(item.penalty_amount);
    const days = numberOrZero(item.days_overdue);
    const payBtn =
      item.status !== "paid" && yookassa && due > 0
        ? `<button type="button" class="secondary" data-pay-installment="${contract.id}:${item.id}">Оплатить</button>`
        : "";
    const overdueCell =
      days > 0 || item.status === "overdue"
        ? `<span class="pill danger">${days > 0 ? pluralDays(days) : "Просрочен"}</span>`
        : "—";
    return [
      item.installment_number,
      item.due_date,
      money(item.total_amount),
      penalty > 0 ? money(penalty) : "—",
      money(due),
      money(item.paid_amount),
      buyerPill(item.status),
      overdueCell,
      payBtn,
    ];
  });

  return `
    <article class="buyer-contract-card${stats.hasOverdue ? " buyer-contract-card--overdue" : ""}">
      <div class="buyer-contract-head">
        <div>
          <strong>${escapeHtml(contract.number)}</strong>
          <p class="buyer-contract-product">${escapeHtml(product?.name || "Товар")}</p>
          <p class="muted">${escapeHtml(merchant?.name || "Продавец")}</p>
        </div>
        ${buyerPill(contract.status, "contract")}
      </div>
      ${overdueBlock}
      <div class="buyer-progress" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${progressPct}" aria-label="Оплачено по договору">
        <div class="buyer-progress-bar" style="width:${progressPct}%"></div>
      </div>
      <p class="muted buyer-progress-caption">Оплачено ${money(stats.totalPaid)} из ${money(stats.totalAmount)} ${currency} (${progressPct}%) · в рассрочку ${money(stats.installmentBody)}</p>
      <div class="buyer-stat-grid">
        ${renderBuyerStatCard("Итого по договору", `${money(stats.totalAmount)} ${currency}`)}
        ${renderBuyerStatCard("Первый взнос", money(stats.downPayment))}
        ${renderBuyerStatCard("Тело рассрочки", money(stats.installmentBody))}
        ${renderBuyerStatCard("Оплачено", money(stats.totalPaid), { emphasis: true })}
        ${renderBuyerStatCard("Осталось", money(stats.remaining), { emphasis: true })}
        ${renderBuyerStatCard("Ежемесячный платёж", money(stats.monthlyPayment))}
        ${renderBuyerStatCard("Платежей", `${stats.paymentsPaid} из ${stats.paymentsTotal}`)}
        ${renderBuyerStatCard("Осталось платежей", String(stats.paymentsLeft))}
        ${stats.totalPenalty > 0 ? renderBuyerStatCard("Пени", money(stats.totalPenalty), { danger: true }) : ""}
        ${termLine ? renderBuyerStatCard("Срок", escapeHtml(termLine)) : ""}
      </div>
      ${nextBlock}
      <details class="buyer-schedule-details" open>
        <summary>График платежей (${stats.paymentsPaid}/${stats.paymentsTotal} оплачено)</summary>
        <div class="table-wrap buyer-schedule-table-wrap">
          ${table(
            ["№", "Дата", "Платёж", "Пеня", "К оплате", "Оплачено", "Статус", "Просрочка", ""],
            scheduleRows,
            "График пуст.",
          )}
        </div>
      </details>
    </article>`;
}

function moneyInt(value) {
  return formatAmount(value, 0);
}

function subscriptionPriceLabel() {
  const rub = state.subscription?.price_rub ?? 500;
  return `${moneyInt(rub)} ₽`;
}

function shortId(value) {
  return value ? `${value.slice(0, 8)}...` : "-";
}

function formData(form) {
  return Object.fromEntries(new FormData(form).entries());
}

function numberOrZero(value) {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : 0;
}

/** Лимит скоринга в рублях, если поле пустое или 0. */
const DEFAULT_CREDIT_LIMIT_RUB = 500_000;

function creditLimitOrDefault(value) {
  const n = numberOrZero(value);
  return n > 0 ? n : DEFAULT_CREDIT_LIMIT_RUB;
}

function setDefaultCreditLimitInputs() {
  document.querySelectorAll('input[name="credit_limit"]').forEach((input) => {
    if (!String(input.value || "").trim()) {
      input.value = String(DEFAULT_CREDIT_LIMIT_RUB);
    }
  });
}

function parseDate(value) {
  if (!value) return null;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

function monthKey(date) {
  if (!date) return "";
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}`;
}

function currentMonthKey() {
  return monthKey(new Date());
}

function addMonths(key, delta) {
  const [year, month] = String(key || currentMonthKey()).split("-").map(Number);
  const date = new Date(year, month - 1 + delta, 1);
  return monthKey(date);
}

function monthLabel(key) {
  const [year, month] = String(key || currentMonthKey()).split("-").map(Number);
  return new Date(year, month - 1, 1).toLocaleDateString("ru-RU", { month: "long", year: "numeric" });
}

function monthShortLabel(key) {
  const [year, month] = String(key || currentMonthKey()).split("-").map(Number);
  return new Date(year, month - 1, 1).toLocaleDateString("ru-RU", { month: "short" });
}

function inMonth(value, key) {
  return monthKey(parseDate(value)) === key;
}

function dateValue(value) {
  const date = parseDate(value);
  return date ? date.getTime() : 0;
}

function parseTerms(value) {
  return String(value || "")
    .split(/\n|,/)
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const [months, markup] = line.split(":").map((part) => part.trim());
      return { months: numberOrZero(months), markup_percent: numberOrZero(markup) };
    })
    .filter((term) => term.months > 0);
}

function pill(status) {
  const map = {
    active: "success",
    completed: "success",
    paid: "success",
    pending: "neutral",
    partial: "warning",
    overdue: "danger",
    cancelled: "danger",
  };
  return `<span class="pill ${map[status] || "neutral"}">${status || "-"}</span>`;
}

async function api(path, options = {}) {
  const { loading, timeoutMs = 120000, ...fetchOptions } = options;
  const loadingLabel = typeof loading === "string" ? loading : loading ? "Загрузка…" : "";
  if (loadingLabel) beginLoading(loadingLabel);
  touchActivity();
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    if (!csrfToken && path.startsWith("/api/")) {
      await ensureCSRF();
    }
    const headers = { "Content-Type": "application/json", ...(fetchOptions.headers || {}) };
    if (csrfToken) headers["X-CSRF-Token"] = csrfToken;
    if (state.token) headers.Authorization = `Bearer ${state.token}`;
    const response = await fetch(path, {
      credentials: "same-origin",
      ...fetchOptions,
      headers,
      signal: controller.signal,
    });
    if (response.status === 204) {
      return null;
    }
    const text = await response.text();
    let data = null;
    if (text) {
      try {
        data = JSON.parse(text);
      } catch {
        data = null;
      }
    }
    if (!response.ok) {
      const raw = data?.message || data?.error || `HTTP ${response.status}`;
      const err = new Error(translateApiError(raw));
      err.code = data?.error;
      err.status = response.status;
      err.payload = data;
      throw err;
    }
    return data;
  } catch (error) {
    if (error?.name === "AbortError") {
      throw new Error("Превышено время ожидания ответа сервера");
    }
    throw error;
  } finally {
    clearTimeout(timer);
    if (loadingLabel) endLoading();
  }
}

function platformReady(user = state.user) {
  if (!user) return false;
  if (user.role === "admin") return true;
  if (user.is_test || /@example\.com$|@local$/i.test(user.email || "")) return true;
  return Boolean(user.email_verified) && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(user.email || "");
}

function applyAuthResponse(response) {
  if (response?.user) {
    setAuth(response.user, response.token || state.token || "", {
      platformReady: response.platform_ready,
      needsEmailVerification: response.needs_email_verification,
    });
    if (response.merchant) {
      state.merchants = [response.merchant];
    }
    if (response.needs_email_verification) {
      state.pendingVerifyEmail = response.user.pending_email || response.user.email || state.pendingVerifyEmail;
    } else {
      state.pendingVerifyEmail = "";
    }
  }
  return response;
}

function showAuthForm(formId) {
  ["loginForm", "registerForm", "clientRegisterForm", "forgotPasswordForm", "resetPasswordForm"].forEach((id) => {
    $(id)?.classList.toggle("hidden", id !== formId);
  });
  const headerEl = $("authFormsHeader");
  if (headerEl) {
    const titles = {
      loginForm: { h2: "Вход в аккаунт", p: "Введите данные вашего аккаунта" },
      clientRegisterForm: { h2: "Регистрация клиента", p: "Создайте личный кабинет для отслеживания рассрочек" },
      forgotPasswordForm: { h2: "Сброс пароля", p: "Укажите Gmail для получения кода" },
      resetPasswordForm: { h2: "Новый пароль", p: "Введите код из письма и придумайте пароль" },
    };
    const t = titles[formId] || titles.loginForm;
    const h2 = headerEl.querySelector("h2");
    const p = headerEl.querySelector("p");
    if (h2) h2.textContent = t.h2;
    if (p) p.textContent = t.p;
  }
}

function resetAuthForms() {
  ["loginForm", "forgotPasswordForm", "resetPasswordForm", "registerForm", "bindEmailForm", "verifyEmailForm"].forEach((id) => {
    const form = $(id);
    if (form) form.reset();
  });
  document.querySelectorAll("#authGate input, #emailGate input").forEach((input) => {
    if (input.type === "password" || input.name === "password" || input.name === "new_password") {
      input.type = "password";
      input.value = "";
    }
  });
  document.querySelectorAll("#authGate [data-toggle-password], #emailGate [data-toggle-password]").forEach((button) => {
    button.textContent = "Показать";
  });
  const devCode = $("verifyEmailDevCode");
  if (devCode) {
    devCode.classList.add("hidden");
    devCode.textContent = "";
  }
  state.pendingVerifyEmail = "";
  state.emailDevCode = "";
  showAuthForm("loginForm");
}

function isAdminUser(user = state.user) {
  return user?.role === "admin";
}

function isSellerUser(user = state.user) {
  return user?.role === "seller";
}

function canTeam(perm) {
  const access = state.teamAccess;
  if (!isSellerUser()) return false;
  if (!access || !Array.isArray(access.permissions)) return true;
  return access.permissions.includes(perm);
}

const AUDIT_ACTION_LABELS = {
  created: "Создан",
  updated: "Изменён",
  cancelled: "Отменён",
  payment: "Платёж",
};

function buyerDisplayName(user = state.user) {
  const name = `${user?.first_name || ""} ${user?.last_name || ""}`.trim();
  return name || user?.email || "Клиент";
}

function fullAccessSubscription() {
  return {
    applies: false,
    active: true,
    can_create_contract: true,
    can_use_global_client_search: true,
    can_manage_catalog: true,
  };
}

function subscriptionActive() {
  if (isAdminUser() || state.user?.role === "buyer") return true;
  if (!state.subscription) return false;
  if (!state.subscription.applies) return true;
  return Boolean(state.subscription.active);
}

function canCreateContract() {
  if (isAdminUser()) return true;
  return subscriptionActive() || Boolean(state.subscription?.can_create_contract);
}

function canUseGlobalClientSearch() {
  if (isAdminUser()) return true;
  return Boolean(state.subscription?.can_use_global_client_search);
}

async function refreshSubscription() {
  if (!state.user || !platformReady()) return;
  if (isAdminUser() || state.user?.role === "buyer") {
    state.subscription = fullAccessSubscription();
    renderSubscriptionUI();
    return;
  }
  try {
    state.subscription = await api("/api/subscription");
  } catch {
    state.subscription = null;
  }
  renderSubscriptionUI();
}

function markFreshLogin() {
  sessionStorage.setItem("installment_just_logged_in", "true");
}

function showTrialWelcomePopup() {
  const popup = $("trialWelcomePopup");
  if (!popup) return;
  popup.classList.remove("hidden");
  popup.style.setProperty("display", "grid", "important");
  popup.style.setProperty("visibility", "visible", "important");
  popup.style.setProperty("opacity", "1", "important");
  popup.style.setProperty("z-index", "2147483645", "important");
  clearTimeout(showTrialWelcomePopup.timer);
  showTrialWelcomePopup.timer = setTimeout(() => {
    popup.classList.add("hidden");
    popup.style.removeProperty("display");
    popup.style.removeProperty("visibility");
    popup.style.removeProperty("opacity");
    popup.style.removeProperty("z-index");
  }, 3200);
}

function maybeShowTrialWelcome() {
  if (sessionStorage.getItem("installment_just_logged_in") !== "true") return;
  if (!platformReady() || state.user?.role !== "seller") {
    sessionStorage.removeItem("installment_just_logged_in");
    return;
  }

  if (maybeShowTrialWelcome.pollId) {
    clearInterval(maybeShowTrialWelcome.pollId);
    maybeShowTrialWelcome.pollId = null;
  }

  const consumeAndMaybeShow = () => {
    const sub = state.subscription;
    if (!sub) return false;
    sessionStorage.removeItem("installment_just_logged_in");
    const onTrial = sub.applies !== false && sub.active === false;
    if (onTrial) {
      showTrialWelcomePopup();
    }
    return true;
  };

  if (consumeAndMaybeShow()) return;

  let ticks = 0;
  maybeShowTrialWelcome.pollId = setInterval(() => {
    ticks++;
    if (consumeAndMaybeShow() || ticks >= 50) {
      clearInterval(maybeShowTrialWelcome.pollId);
      maybeShowTrialWelcome.pollId = null;
      if (ticks >= 50) {
        sessionStorage.removeItem("installment_just_logged_in");
      }
    }
  }, 80);
}
maybeShowTrialWelcome.pollId = null;

function renderSubscriptionUI() {
  const sub = state.subscription;
  const wrap = $("trialNotificationWrap");
  const meta = $("trialNotificationMeta");
  const panel = $("trialNotificationPanel");
  if (!wrap) return;
  if (isBuyerUser()) {
    wrap.classList.add("hidden");
    panel?.classList.add("hidden");
    return;
  }

  const isSeller = state.user?.role === "seller";
  const onTrial = platformReady() && isSeller && !sub?.active;

  if (onTrial) {
    const remaining = sub?.trial_contracts_remaining ?? "…";
    const limit = sub?.trial_contracts_limit ?? 3;
    wrap.classList.remove("hidden");
    if (meta) meta.textContent = `Осталось договоров: ${remaining}/${limit}`;
  } else {
    wrap.classList.add("hidden");
    panel?.classList.add("hidden");
  }

  renderAccountSettings();
  updateTrialRestrictedUI();
  maybeShowTrialWelcome();
}

function toggleTrialNotificationPanel(force) {
  const panel = $("trialNotificationPanel");
  const button = $("trialNotificationBtn");
  if (!panel || $("trialNotificationWrap")?.classList.contains("hidden")) return;
  const open = typeof force === "boolean" ? force : panel.classList.contains("hidden");
  panel.classList.toggle("hidden", !open);
  button?.setAttribute("aria-expanded", open ? "true" : "false");
}

async function paySubscription() {
  try {
    const response = await api("/api/subscription/pay", { method: "POST", body: JSON.stringify({ months: 1 }) });
    if (response.confirmation_url) {
      window.location.href = response.confirmation_url;
      return;
    }
    state.subscription = response.subscription;
    renderSubscriptionUI();
    showToast(`Тариф активирован до ${new Date(response.paid_until).toLocaleDateString("ru-RU")}`, "success");
  } catch (error) {
    showToast(`Оплата: ${error.message}`, "danger");
  }
}

async function payClientInstallment(contractId, scheduleId) {
  try {
    const response = await api("/api/client/payments/yookassa", {
      method: "POST",
      body: JSON.stringify({ contract_id: contractId, schedule_id: scheduleId }),
    });
    if (response.confirmation_url) {
      window.location.href = response.confirmation_url;
      return;
    }
    showToast("Не удалось получить ссылку на оплату", "danger");
  } catch (error) {
    showToast(`Оплата: ${error.message}`, "danger");
  }
}

async function handlePaymentReturn() {
  const params = new URLSearchParams(window.location.search);
  const checkoutId = params.get("checkout_id");
  const purpose = params.get("purpose");
  if (!checkoutId && params.get("payment") !== "return") return;
  history.replaceState({}, "", pageURL(state.page));
  if (!checkoutId) return;
  try {
    const checkout = await api(`/api/checkout/${checkoutId}`);
    if (checkout.status === "succeeded") {
      if (purpose === "subscription") {
        await refreshSubscription();
        navigate("settings");
        showToast("Подписка оплачена через ЮKassa", "success");
      } else {
        await refreshAll();
        navigate("clientPortal");
        showToast("Платеж принят через ЮKassa", "success");
      }
      return;
    }
    showToast("Оплата обрабатывается. Обновите страницу через минуту.", "neutral");
  } catch (error) {
    showToast(`Платеж: ${error.message}`, "danger");
  }
}

function updateTrialRestrictedUI() {
  const search = $("contractClientSearch");
  if (search) {
    const locked = !canUseGlobalClientSearch();
    search.disabled = locked;
    search.placeholder = locked
      ? "Поиск по базе доступен по тарифу — введите клиента вручную ниже"
      : "Имя, телефон, паспорт, email";
  }
  const trialHint = $("contractTrialHint");
  if (trialHint && state.subscription?.applies && !subscriptionActive()) {
    trialHint.textContent = `Пробный тариф: можно создать ещё ${state.subscription.trial_contracts_remaining} договор(ов). Клиент — только ручной ввод, разовый товар.`;
    trialHint.classList.remove("hidden");
  } else {
    trialHint?.classList.add("hidden");
  }
  const productSelect = $("contractProduct");
  if (productSelect && state.subscription?.applies && !subscriptionActive()) {
    productSelect.disabled = true;
    productSelect.value = "";
  } else if (productSelect) {
    productSelect.disabled = false;
  }
}

function handleSubscriptionError(error) {
  if (error.code === "subscription_required" || error.status === 402) {
    showToast(error.message || `Нужен тариф ${subscriptionPriceLabel()}/мес`, "warning");
    if (!isBuyerUser()) navigate("settings");
    return true;
  }
  return false;
}

async function checkApi() {
  try {
    const ready = await api("/health/ready").catch(() => null);
    if (ready?.status === "ready" || ready?.status === "ok") {
      $("apiStatus").className = "pill success";
      $("apiStatus").textContent = "API online";
      return;
    }
    await api("/health");
    $("apiStatus").className = "pill success";
    $("apiStatus").textContent = "API online";
  } catch {
    $("apiStatus").className = "pill danger";
    $("apiStatus").textContent = "API offline";
  }
}

function flattenClientRow(row) {
  if (!row) return null;
  if (row.user && typeof row.user === "object") {
    return {
      ...row.user,
      scope: row.scope,
      seller_notes: row.seller_notes,
      global_status: row.global_status,
    };
  }
  return row;
}

function flattenClientRows(rows) {
  return (rows || []).map(flattenClientRow).filter(Boolean);
}

function mergeClientsIntoState(rows) {
  const flat = flattenClientRows(rows);
  const byId = new Map((state.clients || []).map((client) => [client.id, client]));
  flat.forEach((client) => byId.set(client.id, client));
  state.clients = [...byId.values()];
  return flat;
}

function clearAuthState() {
  state.user = null;
  state.token = "";
  localStorage.removeItem("installment_user");
  localStorage.removeItem("installment_token");
}

function setAuth(user, token, meta = {}) {
  state.user = user;
  state.token = token || "";
  localStorage.setItem("installment_user", JSON.stringify(user));
  if (token) {
    localStorage.setItem("installment_token", token);
  } else {
    localStorage.removeItem("installment_token");
  }
  resetIdleTimer();
  if (typeof meta.platformReady === "boolean") {
    state.user.platform_ready = meta.platformReady;
  } else {
    state.user.platform_ready = platformReady(user);
  }
  if (typeof meta.needsEmailVerification === "boolean") {
    state.user.needs_email_verification = meta.needsEmailVerification;
  }
  renderShell();
}

async function refreshSession(options = {}) {
  const { clearOnFailure = true } = options;
  try {
    const response = await api("/api/auth/session");
    applyAuthResponse(response);
    return response;
  } catch {
    if (clearOnFailure && (state.user || state.token)) {
      state.user = null;
      state.token = "";
      localStorage.removeItem("installment_user");
      localStorage.removeItem("installment_token");
      renderShell();
    }
    return null;
  }
}

function setLoginFormMessage(message, type = "") {
  const el = $("loginFormMessage");
  if (!el) return;
  if (!message) {
    el.textContent = "";
    el.className = "login-form-message hidden";
    return;
  }
  el.textContent = message;
  el.className = `login-form-message ${type || "warning"}`;
}

async function finalizeLogin(response) {
  if (!response?.user) {
    setLoginFormMessage("Сервер не вернул данные пользователя. Обновите страницу и попробуйте снова.", "danger");
    showToast("Ошибка входа: пустой ответ сервера", "danger");
    return;
  }
  applyAuthResponse(response);
  sanitizeURLCredentials();
  renderShell();
  if (response.user.deactivated || isDeactivatedUser(response.user)) {
    navigate("settings", { skipURL: true });
    renderAccountSettings();
    setLoginFormMessage("");
    showToast("Аккаунт деактивирован. Активируйте его в настройках.", "warning", 10000);
    return;
  }
  if (response.needs_email_verification) {
    renderEmailGate();
    setLoginFormMessage("Вход выполнен. Подтвердите Gmail в форме ниже.", "success");
    showToast("Подтвердите Gmail, чтобы открыть кабинет", "warning", 12000);
    return;
  }
  setLoginFormMessage("");
  markFreshLogin();
  clearLoadingStack();
  showToast("Вход выполнен", "success");
  maybeShowTrialWelcome();
  if (isAdminUser(response.user)) {
    navigate("accounts", { skipURL: false, skipDataLoad: true });
    state.platformUsers = [];
    state.clientDataChanges = [];
    state.globalClientPending = [];
    renderAccounts();
    renderClientDataModeration();
    renderGlobalClientModeration();
    beginLoading("Загрузка аккаунтов…");
    try {
      await refreshAdminData({ timeoutMs: 25000 });
    } catch (error) {
      showToast(`Аккаунты: ${error.message}`, "warning", 10000);
    } finally {
      endLoading();
    }
    return;
  }
  if (isSellerUser(response.user)) {
    navigate("dashboard", { skipURL: false, skipDataLoad: true });
    beginLoading("Загрузка кабинета…");
    try {
      await refreshSellerBootstrap({ timeoutMs: 30000 });
      renderAll();
      startSellerEventPoll();
    } catch (error) {
      showToast(`Кабинет: ${error.message}`, "warning", 10000);
    } finally {
      endLoading();
    }
    return;
  }
  beginLoading("Обновление данных…");
  try {
    await refreshAll({ silent: true });
  } catch (error) {
    showToast(`Данные кабинета: ${error.message}`, "warning", 10000);
  } finally {
    endLoading();
  }
}

async function logout() {
  try {
    await api("/api/auth/logout", { method: "POST" });
  } catch {
    /* cookie may already be cleared */
  }
  localStorage.removeItem("installment_user");
  localStorage.removeItem("installment_token");
  localStorage.removeItem("installment_contract");
  localStorage.removeItem(PAGE_STORAGE_KEY);
  sessionStorage.removeItem("installment_just_logged_in");
  sanitizeURLCredentials();
  window.location.replace(window.location.pathname || "/");
}

const mobileNavMedia = window.matchMedia("(max-width: 1100px)");

const CONTRACTS_PAGE_LIMIT_DESKTOP = 50;
const CONTRACTS_PAGE_LIMIT_MOBILE = 3;

function isMobileViewport() {
  return mobileNavMedia.matches;
}

function contractsListPageLimit() {
  return isMobileViewport() ? CONTRACTS_PAGE_LIMIT_MOBILE : CONTRACTS_PAGE_LIMIT_DESKTOP;
}

function setMobileNavOpen(open) {
  const backdrop = $("sidebarBackdrop");
  if (!isMobileViewport() || document.body.classList.contains("auth-mode")) {
    document.body.classList.remove("mobile-nav-open");
    backdrop?.classList.add("hidden");
    backdrop?.setAttribute("hidden", "");
    $("mobileMenuBtn")?.setAttribute("aria-expanded", "false");
    return;
  }
  document.body.classList.toggle("mobile-nav-open", open);
  if (open) {
    backdrop?.classList.remove("hidden");
    backdrop?.removeAttribute("hidden");
  } else {
    backdrop?.classList.add("hidden");
    backdrop?.setAttribute("hidden", "");
  }
  const menuBtn = $("mobileMenuBtn");
  menuBtn?.setAttribute("aria-expanded", open ? "true" : "false");
  menuBtn?.setAttribute("aria-label", open ? "Закрыть меню" : "Открыть меню");
}

function closeMobileNav() {
  setMobileNavOpen(false);
}

function toggleMobileNav() {
  setMobileNavOpen(!document.body.classList.contains("mobile-nav-open"));
}

function renderShell() {
  const authenticated = Boolean(state.user);
  const wasAuthenticated = renderShell._wasAuthenticated;
  renderShell._wasAuthenticated = authenticated;
  const ready = authenticated && platformReady(state.user);
  const buyer = ready && isBuyerUser();
  document.body.classList.toggle("auth-mode", !authenticated);
  document.body.classList.toggle("buyer-mode", buyer);
  document.body.classList.toggle("sidebar-collapsed", ready && state.sidebarCollapsed && !isMobileViewport() && !buyer);
  $("toggleSidebarBtn").textContent = state.sidebarCollapsed ? "›" : "‹";
  $("toggleSidebarBtn").setAttribute("aria-label", state.sidebarCollapsed ? "Показать меню" : "Свернуть меню");
  $("mobileMenuBtn")?.classList.toggle("hidden", !ready || buyer);
  if (!ready) closeMobileNav();
  $("authGate")?.classList.toggle("hidden", authenticated);
  $("emailGate")?.classList.toggle("hidden", !authenticated || ready);
  $("appContent")?.classList.toggle("hidden", !ready);
  $("logoutBtn")?.classList.toggle("hidden", !authenticated);
  $("refreshBtn")?.classList.toggle("hidden", !ready);
  const topbarEyebrow = document.querySelector(".topbar-leading .eyebrow");
  if (topbarEyebrow) {
    topbarEyebrow.textContent = buyer ? "Личный кабинет" : "Backoffice";
  }
  $("accountInfo").textContent = authenticated
    ? buyer
      ? `${buyerDisplayName()}${ready ? "" : " · подтвердите email"}`
      : `${state.user.first_name} ${state.user.last_name} · ${state.user.role}${ready ? "" : " · email не подтверждён"}`
    : "Гость";
  if (ready) {
    const admin = isAdminUser();
    document.querySelectorAll("#nav button[data-page]").forEach((button) => {
      const page = button.dataset.page;
      if (admin) {
        button.classList.toggle("hidden", !ADMIN_PAGES.has(page));
      } else if (isBuyerUser()) {
        button.classList.toggle("hidden", page !== "clientPortal");
      } else {
        button.classList.toggle("hidden", SELLER_HIDDEN_NAV.has(page));
      }
    });
    $("trialNotificationWrap")?.classList.toggle("hidden", admin || !isSellerUser());
    if (!canAccessPage(state.page, state.user)) {
      state.page = defaultPageForUser(state.user);
      persistPage(state.page);
    }
    navigate(state.page, { skipDataLoad: true });
    renderSubscriptionUI();
    if ((isSellerUser() || isAdminUser()) && !state.subscription) {
      refreshSubscription().catch(() => {});
    }
  } else if (authenticated) {
    renderEmailGate();
  } else if (wasAuthenticated) {
    resetAuthForms();
  }
}

function renderEmailGate() {
  const pending = state.pendingVerifyEmail || state.user?.pending_email || "";
  const oauthOnly = !pending && Boolean(state.user?.google_id || state.user?.telegram_id || state.user?.vk_id) && !state.user?.email_verified;
  const title = $("emailGateTitle");
  const text = $("emailGateText");
  const eyebrow = $("emailGateEyebrow");
  const verifyBtn = $("verifyEmailSubmitBtn");
  if (oauthOnly) {
    eyebrow.textContent = "Подтверждение Gmail";
    title.textContent = "Привяжите Gmail для работы";
    text.textContent = "После входа через VK или Telegram нужно привязать Gmail. Мы отправим код на указанный адрес — без этого платформа недоступна.";
    if (verifyBtn) verifyBtn.textContent = "Подтвердить Gmail";
  } else {
    eyebrow.textContent = "Подтверждение email";
    title.textContent = "Подтвердите email для работы";
    text.textContent = "Мы отправим код на указанный адрес. Без подтверждения платформа недоступна.";
    if (verifyBtn) verifyBtn.textContent = "Подтвердить email";
  }
  if (pending) {
    $("verifyEmailForm").classList.remove("hidden");
    $("bindEmailForm").classList.add("hidden");
    $("verifyEmailHint").textContent = `Код отправлен на ${pending}. Проверьте почту (включая «Спам»).`;
    const devBox = $("verifyEmailDevCode");
    if (devBox) {
      if (state.emailDevCode) {
        devBox.classList.remove("hidden");
        devBox.className = "verify-email-dev-code";
        devBox.innerHTML = `Код подтверждения: <strong>${escapeHtml(state.emailDevCode)}</strong><div class="muted" style="margin-top:8px;font-weight:600">Если письма нет — нажмите «Отправить код повторно».</div>`;
      } else {
        devBox.classList.remove("hidden");
        devBox.className = "verify-email-dev-code verify-email-dev-code--hint";
        devBox.textContent =
          "Письмо с кодом может задержаться — проверьте «Спам». Нажмите «Отправить код повторно»: при ошибке отправки почты код будет показан здесь.";
      }
    }
    $("verifyEmailForm").querySelector('[name="email"]').value = pending;
  } else {
    $("verifyEmailForm").classList.add("hidden");
    $("bindEmailForm").classList.remove("hidden");
    $("verifyEmailDevCode")?.classList.add("hidden");
  }
}

function renderAccountSettings() {
  const user = state.user;
  if (!user) {
    $("accountSettings").innerHTML = `<div class="empty">Нет данных аккаунта</div>`;
    $("linkedAccounts").innerHTML = "";
    return;
  }
  if (isBuyerUser(user)) {
    $("accountSettings").innerHTML = `
      ${renderAccountEmailSection(user)}
      ${renderAccountDangerZone(user)}
    `;
    bindAccountEmailSection();
    bindAccountDangerZone();
    loadAuthProviders().finally(() => renderLinkedAccounts());
    return;
  }
  if (isAdminUser()) {
    $("accountSettings").innerHTML = `
    <div class="item">
      <strong>${escapeHtml(user.first_name)} ${escapeHtml(user.last_name)}</strong>
      <span class="pill success">Администратор</span>
      <p class="muted" style="margin-top:8px">Управление аккаунтами платформы, почта и способы входа — ниже.</p>
    </div>
    ${renderAccountEmailSection(user)}
    `;
    bindAccountEmailSection();
    loadAuthProviders().finally(() => renderLinkedAccounts());
    return;
  }
  $("accountSettings").innerHTML = `
    <div class="item">
      <strong>${user.first_name} ${user.last_name}</strong>
      <div>${platformReady(user) ? '<span class="pill success">Gmail подтверждён</span>' : '<span class="pill warning">Нужно подтвердить Gmail</span>'}</div>
      ${state.subscription?.applies ? `<div class="muted">${subscriptionActive() ? "Тариф: полный доступ" : `Пробный тариф · договоров ${state.subscription.trial_contracts_remaining}/${state.subscription.trial_contracts_limit}`}</div>` : ""}
      ${!subscriptionActive() && state.subscription?.applies ? `
        <button type="button" id="paySubscriptionBtn" class="primary subscription-pay-btn">
          Оплатить ${subscriptionPriceLabel()}/мес${state.subscription.yookassa_enabled ? " · ЮKassa" : ""}
        </button>
      ` : ""}
    </div>
    ${renderAccountEmailSection(user)}
    ${renderAccountDangerZone(user)}
  `;
  bindAccountEmailSection();
  const payBtn = $("paySubscriptionBtn");
  if (payBtn) payBtn.onclick = paySubscription;
  bindAccountDangerZone();
  loadAuthProviders().finally(() => renderLinkedAccounts());
}

function renderAccountDangerZone(user) {
  if (!user || isAdminUser(user)) return "";
  if (user.deactivated) {
    return `
      <div class="item account-danger-zone">
        <h3>Аккаунт деактивирован</h3>
        <p class="muted">Вход и работа с платформой недоступны. Можно снова активировать аккаунт.</p>
        <button type="button" class="secondary" id="reactivateAccountBtn">Активировать аккаунт</button>
      </div>
    `;
  }
  return `
    <div class="item account-danger-zone">
      <h3>Управление аккаунтом</h3>
      <p class="muted">Деактивация блокирует вход. Удаление возможно только без договоров и с нулевыми обязательствами по инвесторам.</p>
      <div class="item-actions" style="display:flex;gap:8px;flex-wrap:wrap;margin-top:8px">
        <button type="button" class="secondary" id="deactivateAccountBtn">Деактивировать</button>
        <button type="button" class="danger" id="deleteAccountBtn">Удалить аккаунт</button>
      </div>
    </div>
  `;
}

function bindAccountDangerZone() {
  $("deactivateAccountBtn")?.addEventListener("click", () => selfDeactivateAccount());
  $("deleteAccountBtn")?.addEventListener("click", () => selfDeleteAccount());
  $("reactivateAccountBtn")?.addEventListener("click", () => selfReactivateAccount());
}

async function accountPasswordPrompt(actionLabel) {
  if (!state.user?.email) return "";
  const password = window.prompt(`${actionLabel}. Введите текущий пароль:`);
  if (password === null) return null;
  if (!String(password).trim()) {
    showToast("Нужен пароль", "warning");
    return null;
  }
  return String(password);
}

async function selfDeactivateAccount() {
  if (!window.confirm("Деактивировать аккаунт? Вход будет заблокирован, данные сохранятся.")) return;
  const password = await accountPasswordPrompt("Деактивация");
  if (password === null) return;
  try {
    beginLoading("Деактивация…");
    await api("/api/auth/account/deactivate", {
      method: "POST",
      body: JSON.stringify({ password }),
    });
    localStorage.removeItem("installment_user");
    localStorage.removeItem("installment_token");
    state.token = "";
    state.user = null;
    state.merchant = null;
    showToast("Аккаунт деактивирован. Войдите снова, чтобы активировать.", "success", 10000);
    renderShell();
  } catch (error) {
    showToast(error.message, "danger", 8000);
  } finally {
    endLoading();
  }
}

async function selfReactivateAccount() {
  try {
    beginLoading("Активация…");
    const response = await api("/api/auth/account/activate", { method: "POST", body: "{}" });
    applyAuthResponse(response);
    await refreshAll();
    showToast("Аккаунт снова активен", "success");
  } catch (error) {
    showToast(error.message, "danger", 8000);
  } finally {
    endLoading();
  }
}

async function selfDeleteAccount() {
  if (!window.confirm("Удалить аккаунт безвозвратно? Это нельзя отменить.")) return;
  const password = await accountPasswordPrompt("Удаление");
  if (password === null) return;
  try {
    beginLoading("Удаление…");
    await api("/api/auth/account", {
      method: "DELETE",
      body: JSON.stringify({ password }),
    });
    localStorage.removeItem("installment_user");
    localStorage.removeItem("installment_token");
    state.token = "";
    state.user = null;
    state.merchant = null;
    showToast("Аккаунт удалён", "success");
    renderShell();
  } catch (error) {
    showToast(error.message, "danger", 8000);
  } finally {
    endLoading();
  }
}

function renderAccountEmailSection(user) {
  if (!user) return "";
  const isSeller = user.role === "seller";
  const isAdmin = user.role === "admin";
  let hint = "На новый адрес придёт код подтверждения.";
  if (isSeller) {
    hint = "Для продавца используется только Gmail (@gmail.com). На новый адрес придёт код подтверждения.";
  } else if (isAdmin) {
    hint = "Для администратора можно указать любой рабочий email. На новый адрес придёт код подтверждения.";
  }
  const current = user.email_verified
    ? escapeHtml(user.email || "—")
    : escapeHtml(user.pending_email || user.email || "—");
  const verifiedPill = user.email_verified
    ? '<span class="pill success">подтверждён</span>'
    : '<span class="pill warning">не подтверждён</span>';
  if (!platformReady(user) && !user.pending_email) {
    return `
      <div class="item account-email-panel">
        <h3>Почта для входа</h3>
        <p class="muted">Сначала подтвердите email на экране после входа (код из письма).</p>
      </div>`;
  }
  return `
    <div class="item account-email-panel">
      <h3>Почта для входа</h3>
      <p class="muted">Текущий: <strong>${current}</strong> ${verifiedPill}</p>
      <p class="muted">${hint}</p>
      <form id="accountChangeEmailForm" class="form account-email-form">
        <label>Новый email<input name="email" type="email" required placeholder="${isSeller ? "name@gmail.com" : "admin@example.com"}" /></label>
        <button type="submit" class="secondary">Отправить код</button>
      </form>
      <form id="accountVerifyEmailForm" class="form account-email-form hidden">
        <label>Код из письма<input name="code" inputmode="numeric" autocomplete="one-time-code" required /></label>
        <button type="submit" class="primary">Подтвердить почту</button>
        <button type="button" class="secondary" id="accountEmailResendBtn">Отправить код повторно</button>
      </form>
      <p id="accountEmailHint" class="muted hidden"></p>
    </div>`;
}

function bindAccountEmailSection() {
  const changeForm = $("accountChangeEmailForm");
  const verifyForm = $("accountVerifyEmailForm");
  const hint = $("accountEmailHint");
  if (!changeForm || !verifyForm) return;

  changeForm.onsubmit = async (event) => {
    event.preventDefault();
    const email = changeForm.querySelector('[name="email"]')?.value?.trim();
    if (!email) return;
    try {
      beginLoading("Отправка кода…");
      const response = await api("/api/auth/email/send-code", {
        method: "POST",
        body: JSON.stringify({ email }),
      });
      state.pendingVerifyEmail = response.email || email;
      verifyForm.classList.remove("hidden");
      if (hint) {
        hint.classList.remove("hidden");
        hint.textContent = `Код отправлен на ${state.pendingVerifyEmail}. Проверьте «Спам».`;
      }
      showToast("Код отправлен", "success");
    } catch (error) {
      showToast(translateApiError(error.message), "danger");
    } finally {
      endLoading();
    }
  };

  verifyForm.onsubmit = async (event) => {
    event.preventDefault();
    const email = state.pendingVerifyEmail || changeForm.querySelector('[name="email"]')?.value?.trim();
    const code = verifyForm.querySelector('[name="code"]')?.value?.trim();
    if (!email || !code) return;
    try {
      beginLoading("Проверка…");
      const response = await api("/api/auth/email/verify", {
        method: "POST",
        body: JSON.stringify({ email, code }),
      });
      applyAuthResponse(response);
      state.pendingVerifyEmail = "";
      renderAccountSettings();
      showToast("Почта обновлена", "success");
    } catch (error) {
      showToast(translateApiError(error.message), "danger");
    } finally {
      endLoading();
    }
  };

  $("accountEmailResendBtn")?.addEventListener("click", async () => {
    const email = state.pendingVerifyEmail || changeForm.querySelector('[name="email"]')?.value?.trim();
    if (!email) return;
    try {
      const response = await api("/api/auth/email/send-code", {
        method: "POST",
        body: JSON.stringify({ email }),
      });
      state.pendingVerifyEmail = response.email || email;
      if (hint) {
        hint.classList.remove("hidden");
        hint.textContent = `Код повторно отправлен на ${state.pendingVerifyEmail}`;
      }
      showToast("Код отправлен повторно", "success");
    } catch (error) {
      showToast(translateApiError(error.message), "danger");
    }
  });
}

function renderLinkedAccounts() {
  const wrap = $("linkedAccounts");
  if (!wrap) return;
  const user = state.user;
  if (!user) {
    wrap.innerHTML = "";
    return;
  }
  if (!platformReady(user)) {
    wrap.innerHTML = `<p class="muted linked-hint">Привязка Google, VK и Telegram доступна после подтверждения почты.</p>`;
    return;
  }
  const providers = state.authProviders || {};
  const rows = [];
  if (providers.google) {
    rows.push(linkedAccountRow("Google", Boolean(user.google_id || user.google_email_linked), "google"));
  }
  if (providers.vk) {
    rows.push(linkedAccountRow("VK", Boolean(user.vk_id), "vk"));
  }
  if (providers.telegram) {
    rows.push(linkedAccountRow("Telegram", Boolean(user.telegram_id), "telegram"));
  }
  if (!rows.length) {
    wrap.innerHTML = `<p class="muted linked-hint">OAuth не настроен на сервере.</p>`;
    return;
  }
  wrap.innerHTML = `
    <h3>Связанные аккаунты</h3>
    <p class="muted linked-hint">Привязка и отвязка способов входа. Нельзя отвязать последний способ.</p>
    ${rows.join("")}
    <div id="telegramLinkWrap" class="telegram-link-wrap hidden"></div>
  `;
  wrap.querySelectorAll("[data-unlink]").forEach((button) => {
    button.addEventListener("click", () => unlinkProvider(button.dataset.unlink));
  });
  wrap.querySelectorAll("[data-link-google]").forEach((button) => {
    button.addEventListener("click", () => linkGoogleAccount());
  });
  wrap.querySelectorAll("[data-link-vk]").forEach((button) => {
    button.addEventListener("click", () => linkVKAccount());
  });
  wrap.querySelectorAll("[data-link-telegram]").forEach((button) => {
    button.addEventListener("click", () => mountTelegramLinkWidget());
  });
}

function linkedAccountRow(name, linked, provider) {
  if (linked) {
    return `
      <div class="linked-row">
        <div><strong>${name}</strong><div class="muted">Привязан</div></div>
        <button type="button" class="secondary" data-unlink="${provider}">Отвязать</button>
      </div>
    `;
  }
  let action = "";
  if (provider === "google") {
    action = `<button type="button" class="oauth-btn google" data-link-google>Привязать Google</button>`;
  } else if (provider === "vk") {
    action = `<button type="button" class="oauth-btn vk" data-link-vk>Привязать VK</button>`;
  } else {
    action = `<button type="button" class="oauth-btn" data-link-telegram>Привязать Telegram</button>`;
  }
  return `
    <div class="linked-row">
      <div><strong>${name}</strong><div class="muted">Не привязан</div></div>
      ${action}
    </div>
  `;
}

async function linkGoogleAccount() {
  try {
    const response = await api("/api/auth/oauth/google/link/start", { method: "POST" });
    window.location.href = response.url;
  } catch (error) {
    showToast(`Google: ${error.message}`, "danger");
  }
}

async function linkVKAccount() {
  try {
    const response = await api("/api/auth/oauth/vk/link/start", { method: "POST" });
    window.location.href = response.url;
  } catch (error) {
    showToast(`VK: ${error.message}`, "danger");
  }
}

function mountTelegramLinkWidget() {
  const botName = state.authProviders?.telegram_bot_username;
  const wrap = $("telegramLinkWrap");
  if (!botName || !wrap) {
    showToast("Telegram не настроен на сервере", "danger");
    return;
  }
  wrap.classList.remove("hidden");
  wrap.innerHTML = "";
  const script = document.createElement("script");
  script.async = true;
  script.src = "https://telegram.org/js/telegram-widget.js?22";
  script.setAttribute("data-telegram-login", botName);
  script.setAttribute("data-size", "large");
  script.setAttribute("data-onauth", "onTelegramLink(user)");
  script.setAttribute("data-request-access", "write");
  wrap.appendChild(script);
  showToast("Подтвердите вход в Telegram для привязки", "neutral");
}

async function unlinkProvider(provider) {
  if (!confirm(`Отвязать ${provider.toUpperCase()} от аккаунта?`)) return;
  try {
    const response = await api(`/api/auth/oauth/${provider}/unlink`, { method: "POST" });
    applyAuthResponse(response);
    renderAccountSettings();
    showToast(`${provider.toUpperCase()} отвязан`, "success");
  } catch (error) {
    showToast(`Ошибка: ${error.message}`, "danger");
  }
}

window.onTelegramLink = async (payload) => {
  try {
    const response = await api("/api/auth/oauth/telegram/link", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    applyAuthResponse(response);
    renderAccountSettings();
    showToast("Telegram привязан", "success");
  } catch (error) {
    showToast(`Telegram: ${error.message}`, "danger");
  }
};

async function loadAuthProviders() {
  try {
    state.authProviders = await api("/api/auth/providers");
    const wrap = $("oauthProviders");
    if (!wrap) return;
    const { google, vk, telegram, telegram_bot_username: botName, registration_enabled: registrationOn } =
      state.authProviders;
    wrap.classList.toggle("hidden", !registrationOn || !(google || vk || telegram));
    $("oauthGoogle")?.classList.toggle("hidden", !google);
    $("oauthVK")?.classList.toggle("hidden", !vk);
    const tgWrap = $("oauthTelegramWrap");
    if (telegram && botName && tgWrap) {
      tgWrap.classList.remove("hidden");
      tgWrap.innerHTML = "";
      const script = document.createElement("script");
      script.async = true;
      script.src = "https://telegram.org/js/telegram-widget.js?22";
      script.setAttribute("data-telegram-login", botName);
      script.setAttribute("data-size", "large");
      script.setAttribute("data-onauth", "onTelegramAuth(user)");
      script.setAttribute("data-request-access", "write");
      tgWrap.appendChild(script);
    } else {
      tgWrap?.classList.add("hidden");
    }
  } catch {
    $("oauthProviders")?.classList.add("hidden");
  }
}

window.onTelegramAuth = async (user) => {
  try {
    const response = await api("/api/auth/oauth/telegram/login", {
      method: "POST",
      body: JSON.stringify(user),
    });
    state.emailDevCode = response.dev_code || "";
    applyAuthResponse(response);
    if (response.needs_email_verification) {
      renderEmailGate();
      const msg = response.dev_code
        ? `Привяжите Gmail. Код (dev): ${response.dev_code}`
        : "Войдите через Telegram. Привяжите Gmail для начала работы.";
      showToast(msg, response.dev_code ? "neutral" : "warning", response.dev_code ? 12000 : 5000);
    } else {
      markFreshLogin();
      await refreshAll();
      showToast("Вход через Telegram выполнен", "success");
    }
  } catch (error) {
    showToast(`Telegram: ${error.message}`, "danger");
  }
};

async function handleOAuthReturn() {
  const params = new URLSearchParams(window.location.search);
  const oauthError = params.get("oauth") === "error";
  if (oauthError) {
    history.replaceState({}, "", pageURL(state.page));
    showToast(params.get("message") || "OAuth недоступен", "danger");
    return;
  }
  const oauthSuccess = params.get("oauth") === "success";
  const linkProvider = params.get("link");
  const linkStatus = params.get("status");
  const linkMessage = params.get("message");
  if (linkProvider) {
    history.replaceState({}, "", pageURL(state.page));
    if (linkStatus === "success") {
      await refreshSession();
      navigate("settings");
      renderAccountSettings();
      showToast(`${linkProvider.toUpperCase()} привязан`, "success");
      return;
    }
    showToast(linkMessage || `Не удалось привязать ${linkProvider}`, "danger");
    return;
  }
  if (!oauthSuccess) return;
  history.replaceState({}, "", pageURL(state.page));
  const response = await refreshSession();
  if (response?.needs_email_verification) {
    showToast("Вход выполнен. Привяжите Gmail для начала работы.", "warning");
  } else {
    markFreshLogin();
    await refreshAll();
    showToast("Вход через соцсеть выполнен", "success");
  }
}

function toggleSidebar() {
  if (isMobileViewport()) {
    toggleMobileNav();
    return;
  }
  state.sidebarCollapsed = !state.sidebarCollapsed;
  localStorage.setItem("installment_sidebar_collapsed", String(state.sidebarCollapsed));
  renderShell();
}

function navigate(page, options = {}) {
  if (!isValidPage(page)) return;
  if (state.user && !canAccessPage(page, state.user)) {
    page = defaultPageForUser(state.user);
  }
  closeMobileNav();
  state.page = page;
  persistPage(page);
  if (!options.skipURL) {
    syncPageToURL(page);
  }
  applyPageToDOM(page);
  if (!options.skipScroll) {
    window.scrollTo(0, 0);
  }
  if (page === "settings") {
    renderAccountSettings();
    renderMfaSettings();
    renderYooKassaSettingsPanel();
    renderTelegramSettingsPanel();
    renderClientReminderSettingsPanel();
    renderMerchantTeamPanel();
  }
  if (page === "merchants") {
    renderMerchants();
  }
  if (page === "billing") {
    renderBillingPage();
    renderSubscriptionUI();
  }
  if (page === "accounts" && isAdminUser() && !options.skipDataLoad) {
    refreshAdminData().catch((error) => showToast(error.message, "danger"));
  }
  if (page === "accounts" && isAdminUser()) {
    renderPlatformFeatures().catch((error) => showToast(error.message, "danger"));
  }
  if (page === "supportReports" && isAdminUser() && !options.skipDataLoad) {
    loadSupportReports().catch((error) => showToast(translateApiError(error.message), "danger"));
  }
  if (page === "contracts" && isSellerUser()) {
    loadContractsPage(state.contractsPagination?.page || 1).catch((err) =>
      showToast(translateApiError(err.message), "danger"),
    );
  }
  if (page === "contractCreate" && isSellerUser()) {
    initContractCreatePage();
  }
  if (page === "investors") {
    loadInvestorAnalytics().catch((error) => showToast(error.message, "danger"));
  }
  if (page === "finance") {
    loadFinanceData().catch((error) => showToast(error.message, "danger"));
  }
  if (page === "payments" && isSellerUser()) {
    loadPaymentsPage(state.paymentsPagination?.page || 1).catch((err) =>
      showToast(translateApiError(err.message), "danger"),
    );
  }
  if (page === "clients" && isSellerUser()) {
    loadClientsPage(state.clientsPagination?.page || 1).catch((err) =>
      showToast(translateApiError(err.message), "danger"),
    );
  }
}

function selectedInvestorForecastMonths() {
  const select = $("investorForecastMonths");
  const months = Number(select?.value || state.investorForecastMonths || 6);
  return Number.isFinite(months) && months > 0 ? months : 6;
}

async function loadInvestorAnalytics() {
  const months = selectedInvestorForecastMonths();
  state.investorForecastMonths = months;
  const select = $("investorForecastMonths");
  if (select) select.value = String(months);
  const [investors, overview] = await Promise.all([
    api(`/api/investors?forecast_months=${months}`),
    api(`/api/investors/overview?forecast_months=${months}`),
  ]);
  state.investors = investors;
  state.investorOverview = overview;
  const hint = $("investorForecastPeriodHint");
  if (hint && overview) {
    hint.textContent = `Прогноз дохода и возврата тела по графикам платежей с ${overview.forecast_from} по ${overview.forecast_to} (без учёта просрочек).`;
  }
  renderInvestorOverview();
  renderInvestors();
  renderContractInvestorRows();
}

function initContractCreatePage() {
  resetContractForm();
  renderGuarantorPhoneInputs([]);
  updateTrialRestrictedUI();
  setContractWizardStep(1);
}

function openContractCreatePage() {
  navigate("contractCreate");
}

function closeContractCreatePage() {
  navigate("contracts");
}

function renderContractWizardSteps() {
  const nav = $("contractWizardSteps");
  if (!nav) return;
  const current = state.contractWizardStep;
  nav.innerHTML = CONTRACT_WIZARD_STEPS.map(({ step, title }) => {
    const cls = step === current ? "is-active" : step < current ? "is-done" : "";
    return `<button type="button" class="wizard-step-btn ${cls}" data-goto-step="${step}" ${step > current ? "disabled" : ""}>${step}. ${title}</button>`;
  }).join("");
  nav.querySelectorAll("[data-goto-step]").forEach((button) => {
    button.addEventListener("click", () => {
      const target = Number(button.dataset.gotoStep);
      if (target >= state.contractWizardStep) return;
      if (target < state.contractWizardStep) {
        setContractWizardStep(target);
      }
    });
  });
}

function setContractWizardStep(step) {
  state.contractWizardStep = Math.max(1, Math.min(CONTRACT_WIZARD_STEPS.length, step));
  document.querySelectorAll(".contract-wizard-step").forEach((section) => {
    const n = Number(section.dataset.wizardStep);
    section.classList.toggle("hidden", n !== state.contractWizardStep);
  });
  const backBtn = $("contractWizardBack");
  const nextBtn = $("contractWizardNext");
  const submitBtn = $("contractWizardSubmit");
  if (backBtn) backBtn.classList.toggle("hidden", state.contractWizardStep <= 1);
  if (nextBtn) nextBtn.classList.toggle("hidden", state.contractWizardStep >= CONTRACT_WIZARD_STEPS.length);
  if (submitBtn) submitBtn.classList.toggle("hidden", state.contractWizardStep !== CONTRACT_WIZARD_STEPS.length);
  if (state.contractWizardStep === 3) {
    updateContractInvestorTotal();
  }
  if (state.contractWizardStep === 4) {
    syncContractTermsFieldHints();
    renderContractTermPresets();
    renderContractTermsPreview();
  }
  if (state.contractWizardStep === CONTRACT_WIZARD_STEPS.length) {
    renderContractReviewSummary();
  }
  renderContractWizardSteps();
}

function contractWizardFormData() {
  const form = $("contractForm");
  return form ? formData(form) : {};
}

function validateContractWizardStep(step) {
  const data = contractWizardFormData();
  if (step === 1) {
    const hasClient = Boolean($("contractClient")?.value?.trim());
    const hasNew =
      Boolean(data.client_first_name?.trim()) &&
      Boolean(data.client_last_name?.trim());
    const hasPhone = Boolean(data.client_phone?.trim());
    if (hasClient || hasNew) return null;
    if (hasPhone && data.client_passport?.trim()) return null;
    return "Выберите клиента из списка или укажите имя, фамилию и телефон (или паспорт) для нового.";
  }
  if (step === 2) {
    const hasProduct = Boolean($("contractProduct")?.value?.trim());
    const hasAdhoc =
      Boolean(data.adhoc_product_name?.trim()) && numberOrZero(data.adhoc_product_price) > 0;
    if (hasProduct || hasAdhoc) return null;
    return "Выберите товар из каталога или укажите название и цену разового товара.";
  }
  if (step === 3) {
    const rows = collectContractInvestorAllocations();
    const partial = (state.contractInvestorRows || []).some(
      (row) => (row.investor_id && !numberOrZero(row.amount)) || (!row.investor_id && numberOrZero(row.amount)),
    );
    if (partial) return "Для каждого инвестора укажите и имя, и сумму вложения, либо удалите пустую строку.";
    return null;
  }
  if (step === 4) {
    if (numberOrZero(data.term_months) < 1) return "Укажите срок рассрочки (месяцев), не меньше 1.";
    const preview = previewContractTermsLocal();
    if (preview.error) return preview.error;
    return null;
  }
  return null;
}

function contractWizardClientLabel(data) {
  const id = $("contractClient")?.value?.trim();
  if (id) {
    const client = state.clients.find((c) => c.id === id) || state.users.find((c) => c.id === id);
    if (client) return `${client.first_name || ""} ${client.last_name || ""}`.trim();
  }
  return `${data.client_first_name || ""} ${data.client_last_name || ""}`.trim() || "—";
}

function contractWizardProductLabel(data) {
  const id = $("contractProduct")?.value?.trim();
  if (id) {
    const product = state.products.find((p) => p.id === id);
    if (product) return `${product.name} · ${money(product.price)} ₽`;
  }
  if (data.adhoc_product_name?.trim()) {
    return `${data.adhoc_product_name} · ${money(numberOrZero(data.adhoc_product_price))} ₽`;
  }
  return "—";
}

function renderContractReviewSummary() {
  const wrap = $("contractReviewSummary");
  if (!wrap) return;
  const data = contractWizardFormData();
  const preview = previewContractTermsLocal();
  const investors = collectContractInvestorAllocations();
  const investorLines = investors.length
    ? investors
        .map((row) => {
          const inv = state.investors.find((i) => i.id === row.investor_id);
          const label = row.income_mode === "fixed_amount" ? `выплата до ${money(row.fixed_income_amount)}` : `доход ${row.income_percent || 100}%`;
          return `<p>${escapeHtml(inv?.name || shortId(row.investor_id))} — ${money(row.amount)} ₽ · ${label}</p>`;
        })
        .join("")
    : `<p class="muted">Без инвесторов</p>`;
  wrap.innerHTML = `
    <div class="review-block">
      <h4>Клиент</h4>
      <p><strong>${escapeHtml(contractWizardClientLabel(data))}</strong></p>
      <p class="muted">${escapeHtml(data.client_phone || "—")} · паспорт ${escapeHtml(data.client_passport || "—")}</p>
      <p class="muted">${escapeHtml(data.client_address || "")}</p>
    </div>
    <div class="review-block">
      <h4>Товар</h4>
      <p>${escapeHtml(contractWizardProductLabel(data))}</p>
    </div>
    <div class="review-block">
      <h4>Инвесторы</h4>
      ${investorLines}
      <p class="muted">Сумма вложений: ${money((state.contractInvestorRows || []).reduce((s, r) => s + numberOrZero(r.amount), 0))} ₽${
        contractInvestorFundingSummary().sellerRemainder > 0
          ? ` · остаток продавца ${money(contractInvestorFundingSummary().sellerRemainder)} ₽`
          : ""
      }</p>
    </div>
    <div class="review-block">
      <h4>Условия рассрочки (для этого договора)</h4>
      <p>Срок: ${data.term_months || "—"} мес. · взнос ${money(numberOrZero(data.down_payment))} ₽ · наценка ${data.interest_rate || 0}%</p>
      ${
        preview?.ok
          ? `<p>К оплате в рассрочку: <strong>${money(preview.total)} ₽</strong> · платёж ~${money(preview.monthly)} ₽/мес.</p>`
          : `<p class="muted">${escapeHtml(preview?.error || "")}</p>`
      }
      <p class="muted">Лимит скоринга: ${money(creditLimitOrDefault(data.credit_limit))} ₽</p>
      ${data.notes?.trim() ? `<p class="muted">Заметка: ${escapeHtml(data.notes)}</p>` : ""}
    </div>
  `;
}

function resetContractForm() {
  const form = $("contractForm");
  if (!form) return;
  form.reset();

  $("contractClient").value = "";
  $("contractClientSearch").value = "";
  $("clientFirstName").value = "";
  $("clientLastName").value = "";
  $("clientPhone").value = "";
  $("clientPassport").value = "";
  $("clientPassportIssuedBy").value = "";
  $("clientPassportIssueDate").value = "";
  $("clientAddress").value = "";
  ["guarantorFirstName", "guarantorLastName", "guarantorPassport", "guarantorPassportIssuedBy", "guarantorPassportIssueDate", "guarantorRegistrationAddress"].forEach((id) => {
    const el = $(id);
    if (el) el.value = "";
  });
  renderGuarantorPhoneInputs([]);

  $("contractProduct").value = "";
  $("contractProductSearch").value = "";
  $("passportMainPage").value = "";
  $("passportRegistrationPage").value = "";
  if ($("passportMainPageName")) $("passportMainPageName").textContent = "Файл не выбран";
  if ($("passportRegistrationPageName")) $("passportRegistrationPageName").textContent = "Файл не выбран";
  if ($("passportResult")) {
    $("passportResult").className = "empty";
    $("passportResult").textContent = "Загрузите разворот паспорта. Для адреса добавьте страницу с пропиской.";
  }
  state.clientSearchResults = [];
  state.clientSuggestionsExpanded = false;
  state.contractInvestorRows = [];
  state.contractTermsManualMarkup = false;

  renderClientOptions();
  renderProductOptions();
  applySelectedProductTerms();
  renderContractInvestorRows();
  updateContractClientPickerUI();
  state.contractWizardStep = 1;
  setContractWizardStep(1);
  setDefaultCreditLimitInputs();
}

function clearSelectedContractClient() {
  $("contractClient").value = "";
  $("contractClientSearch").value = "";
  $("clientFirstName").value = "";
  $("clientLastName").value = "";
  $("clientPhone").value = "";
  $("clientPassport").value = "";
  $("clientPassportIssuedBy").value = "";
  $("clientPassportIssueDate").value = "";
  $("clientAddress").value = "";
  state.clientSuggestionsExpanded = false;
  renderClientOptions();
  updateContractClientPickerUI();
}

function updateContractClientPickerUI() {
  const hasSelected = Boolean($("contractClient")?.value);
  $("clearContractClientBtn")?.classList.toggle("hidden", !hasSelected);
}

function closeContractDetail() {
  state.selectedContractId = "";
  state.contractDetail = null;
  localStorage.removeItem("installment_contract");
  renderContractDetail();
  renderSchedule();
}

const PLATFORM_ACCOUNTS_VISIBLE = 5;
const PLATFORM_ACCOUNTS_SEARCH_MAX = 50;

async function refreshAdminData(options = {}) {
  const { timeoutMs = 25000 } = options;
  const [users, changes, globalPending] = await Promise.all([
    api("/api/users", { timeoutMs }),
    api("/api/admin/client-data-changes?status=pending", { timeoutMs }).catch(() => []),
    api("/api/admin/global-clients?status=pending", { timeoutMs }).catch(() => []),
  ]);
  state.platformUsers = users;
  state.clientDataChanges = Array.isArray(changes) ? changes : [];
  state.globalClientPending = Array.isArray(globalPending) ? globalPending : [];
  state.globalClientPage = 0;
  state.yookassaSettings = null;
  renderAccounts();
  renderClientDataModeration();
  renderGlobalClientModeration();
  renderAccountSettings();
  renderYooKassaSettingsPanel();
  if (state.page === "supportReports") {
    loadSupportReports({ timeoutMs }).catch(() => {});
  }
}

function formatBytes(n) {
  const size = Number(n) || 0;
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

async function loadSupportReports(options = {}) {
  const status = state.supportReportsStatusFilter || "active";
  const data = await api(`/api/admin/support-reports?status=${encodeURIComponent(status)}`, {
    timeoutMs: options.timeoutMs || 25000,
  });
  state.supportReports = Array.isArray(data?.items) ? data.items : [];
  state.supportReportsCounts = data?.counts && typeof data.counts === "object" ? data.counts : {};
  const visibleIds = new Set(state.supportReports.map((item) => item.id));
  if (state.selectedSupportReportId && !visibleIds.has(state.selectedSupportReportId)) {
    state.selectedSupportReportId = "";
  }
  renderSupportReports();
  syncSupportReportsStatusFilterOptions();
}

function syncSupportReportsStatusFilterOptions() {
  const select = $("supportReportsStatusFilter");
  if (!select) return;
  const counts = state.supportReportsCounts || {};
  const labels = {
    active: "Активные",
    open: "Новые",
    in_progress: "В работе",
    waiting_user: "Ждём ответа",
    resolved: "Решённые",
    closed: "Закрытые",
    archive: "Архив",
    all: "Все",
  };
  select.querySelectorAll("option").forEach((option) => {
    const key = option.value;
    const base = labels[key] || option.textContent.split(" (")[0];
    const n = counts[key];
    option.textContent = typeof n === "number" ? `${base} (${n})` : base;
  });
  select.value = state.supportReportsStatusFilter || "active";
}

function bindSupportReportsFilter() {
  const select = $("supportReportsStatusFilter");
  if (!select || select.dataset.bound === "1") return;
  select.dataset.bound = "1";
  select.addEventListener("change", () => {
    state.supportReportsStatusFilter = select.value || "active";
    loadSupportReports().catch((error) => showToast(translateApiError(error.message), "danger"));
  });
}

function renderSupportReports() {
  const list = $("supportReportsList");
  const detail = $("supportReportDetail");
  if (!list) return;
  const items = state.supportReports || [];
  const filter = state.supportReportsStatusFilter || "active";
  const emptyByFilter = {
    active: "Нет активных обращений. Решённые и закрытые — в «Архив».",
    archive: "Архив пуст.",
    all: "Пока нет отчётов от пользователей.",
    open: "Нет обращений со статусом «Новая».",
    in_progress: "Нет обращений «В работе».",
    waiting_user: "Нет обращений «Ждём ответа».",
    resolved: "Нет решённых обращений.",
    closed: "Нет закрытых обращений.",
  };
  if (!items.length) {
    list.className = "list empty";
    list.textContent = emptyByFilter[filter] || "Нет отчётов для выбранного фильтра.";
    if (detail) {
      detail.className = "empty";
      detail.textContent = "Выберите отчёт в списке слева.";
    }
    return;
  }
  list.className = "list";
  list.innerHTML = items
    .map((item) => {
      const when = item.created_at ? new Date(item.created_at).toLocaleString("ru-RU") : "—";
      const who = escapeHtml(item.user_email || item.user_id || "Гость");
      const preview = escapeHtml(String(item.message || "").slice(0, 120));
      const active = state.selectedSupportReportId === item.id ? " active" : "";
      const statusPill = supportStatusPill(item.status, item.status_label);
      const slaPill = supportSLAPill(item.sla_state, item.sla_label);
      return `<button type="button" class="item support-report-item${active}" data-support-report-id="${escapeHtml(item.id)}">
        <div class="item-row"><strong>${when}</strong>${statusPill}${slaPill}</div>
        <div class="item-row"><span class="pill neutral">${who}</span><span class="muted">${escapeHtml(item.priority_label || "")}</span></div>
        <p class="muted">${preview}${(item.message || "").length > 120 ? "…" : ""}</p>
      </button>`;
    })
    .join("");
  list.querySelectorAll("[data-support-report-id]").forEach((button) => {
    button.addEventListener("click", () => {
      openSupportReportDetail(button.dataset.supportReportId).catch((err) =>
        showToast(translateApiError(err.message), "danger"),
      );
    });
  });
  if (state.selectedSupportReportId) {
    const current = items.find((item) => item.id === state.selectedSupportReportId);
    if (current) {
      renderSupportReportDetail(current);
      return;
    }
  }
  if (detail) {
    detail.className = "empty";
    detail.textContent = "Выберите отчёт в списке слева.";
  }
}

async function openSupportReportDetail(reportId) {
  state.selectedSupportReportId = reportId;
  const data = await api(`/api/admin/support-reports/${encodeURIComponent(reportId)}`);
  renderSupportReports();
  renderSupportReportDetail(data?.report || null);
}

function supportStatusPill(status, label) {
  const map = {
    open: "pending",
    in_progress: "warning",
    waiting_user: "neutral",
    resolved: "success",
    closed: "neutral",
  };
  const kind = map[status] || "neutral";
  return `<span class="pill ${kind}">${escapeHtml(label || status || "—")}</span>`;
}

function supportSLAPill(state, label) {
  const map = { ok: "success", warning: "warning", breached: "overdue" };
  return `<span class="pill ${map[state] || "neutral"}">${escapeHtml(label || "SLA")}</span>`;
}

function renderSupportReportDetail(report) {
  const detail = $("supportReportDetail");
  if (!detail) return;
  if (!report) {
    detail.className = "empty";
    detail.textContent = "Отчёт не найден.";
    return;
  }
  detail.className = "item support-report-detail";
  const when = report.created_at ? new Date(report.created_at).toLocaleString("ru-RU") : "—";
  const due = report.due_at ? new Date(report.due_at).toLocaleString("ru-RU") : "—";
  const firstResp = report.first_response_at ? new Date(report.first_response_at).toLocaleString("ru-RU") : "—";
  const replies = Array.isArray(report.replies) ? report.replies : [];
  detail.innerHTML = `
    <div class="item-row">
      <strong>${escapeHtml(when)}</strong>
      ${supportStatusPill(report.status, report.status_label)}
      ${supportSLAPill(report.sla_state, report.sla_label)}
    </div>
    <p><strong>Автор:</strong> ${escapeHtml(report.user_email || report.user_id || "Гость")}</p>
    <p><strong>SLA до:</strong> ${escapeHtml(due)} · <strong>Первый ответ:</strong> ${escapeHtml(firstResp)}</p>
    <div class="grid two support-report-admin-form">
      <label>Статус
        <select id="supportReportStatusSelect">
          <option value="open" ${report.status === "open" ? "selected" : ""}>Новая</option>
          <option value="in_progress" ${report.status === "in_progress" ? "selected" : ""}>В работе</option>
          <option value="waiting_user" ${report.status === "waiting_user" ? "selected" : ""}>Ждём ответа</option>
          <option value="resolved" ${report.status === "resolved" ? "selected" : ""}>Решена</option>
          <option value="closed" ${report.status === "closed" ? "selected" : ""}>Закрыта</option>
        </select>
      </label>
      <label>Приоритет
        <select id="supportReportPrioritySelect">
          <option value="normal" ${report.priority === "normal" ? "selected" : ""}>Обычная (24 ч)</option>
          <option value="urgent" ${report.priority === "urgent" ? "selected" : ""}>Срочная (4 ч)</option>
        </select>
      </label>
    </div>
    <button type="button" class="secondary" id="supportReportSaveMetaBtn">Сохранить статус</button>
    <p><strong>Страница:</strong> ${report.page_url ? `<a href="${escapeHtml(report.page_url)}" target="_blank" rel="noopener">${escapeHtml(report.page_url)}</a>` : "—"}</p>
    <p><strong>Раздел:</strong> ${escapeHtml(report.app_page || "—")}</p>
    <p><strong>IP:</strong> ${escapeHtml(report.ip || "—")}</p>
    <p><strong>User-Agent:</strong> <span class="muted">${escapeHtml(report.user_agent || "—")}</span></p>
    <p><strong>Описание:</strong></p>
    <pre class="support-report-message">${escapeHtml(report.message || "")}</pre>
    <div class="support-report-downloads">
      <button type="button" class="secondary" data-download-support="${escapeHtml(report.id)}" data-download-kind="har">Скачать HAR (${formatBytes(report.har_size)})</button>
      <button type="button" class="secondary" data-download-support="${escapeHtml(report.id)}" data-download-kind="attachment">Скачать вложение (${formatBytes(report.attachment_size)})</button>
    </div>
    <div class="panel section-gap">
      <h4>Ответ продавцу</h4>
      <p class="muted">Текст уйдёт в Telegram, если у продавца привязан Telegram (вход через Telegram).</p>
      <form id="supportReportReplyForm" class="form">
        <label>Сообщение<textarea id="supportReportReplyMessage" rows="4" required placeholder="Опишите решение или уточняющий вопрос…"></textarea></label>
        <button type="submit" class="primary">Отправить ответ</button>
      </form>
    </div>
    <div class="panel">
      <h4>История ответов</h4>
      <div class="list">
        ${
          replies.length
            ? replies
                .map((row) => {
                  const t = row.created_at ? new Date(row.created_at).toLocaleString("ru-RU") : "";
                  const who = escapeHtml(row.admin_email || row.admin_user_id || "Админ");
                  const tg = row.telegram_sent ? '<span class="pill success">Telegram</span>' : '<span class="pill warning">без Telegram</span>';
                  return `<div class="item"><div class="item-row"><strong>${who}</strong><span class="muted">${escapeHtml(t)}</span>${tg}</div><pre class="support-report-message">${escapeHtml(row.message || "")}</pre></div>`;
                })
                .join("")
            : '<div class="empty">Ответов пока нет.</div>'
        }
      </div>
    </div>
  `;
  detail.querySelectorAll("[data-download-support]").forEach((button) => {
    button.addEventListener("click", () => {
      downloadSupportReportFile(button.dataset.downloadSupport, button.dataset.downloadKind).catch((err) =>
        showToast(translateApiError(err.message), "danger"),
      );
    });
  });
  $("supportReportSaveMetaBtn")?.addEventListener("click", () => {
    saveSupportReportMeta(report.id).catch((err) => showToast(translateApiError(err.message), "danger"));
  });
  $("supportReportReplyForm")?.addEventListener("submit", (event) => {
    event.preventDefault();
    sendSupportReportReply(report.id).catch((err) => showToast(translateApiError(err.message), "danger"));
  });
}

async function saveSupportReportMeta(reportId) {
  const status = $("supportReportStatusSelect")?.value;
  const priority = $("supportReportPrioritySelect")?.value;
  const data = await api(`/api/admin/support-reports/${encodeURIComponent(reportId)}`, {
    method: "PATCH",
    body: JSON.stringify({ status, priority }),
  });
  showToast("Статус обновлён", "success");
  if (data?.report) {
    state.selectedSupportReportId = reportId;
    renderSupportReportDetail(data.report);
    await loadSupportReports();
  }
}

async function sendSupportReportReply(reportId) {
  const message = ($("supportReportReplyMessage")?.value || "").trim();
  if (!message) return;
  const data = await api(`/api/admin/support-reports/${encodeURIComponent(reportId)}/reply`, {
    method: "POST",
    body: JSON.stringify({ message }),
  });
  const tg = data?.reply?.telegram_sent;
  showToast(tg ? "Ответ отправлен (Telegram доставлен)" : "Ответ сохранён (Telegram не доставлен — нет привязки)", tg ? "success" : "warning");
  if (data?.report) {
    state.selectedSupportReportId = reportId;
    renderSupportReportDetail(data.report);
    await loadSupportReports();
  }
}

async function downloadSupportReportFile(reportId, kind) {
  if (!reportId || !kind) return;
  if (!csrfToken) await ensureCSRF();
  const headers = {};
  if (csrfToken) headers["X-CSRF-Token"] = csrfToken;
  if (state.token) headers.Authorization = `Bearer ${state.token}`;
  const response = await fetch(`/api/admin/support-reports/${encodeURIComponent(reportId)}/${kind}`, {
    credentials: "same-origin",
    headers,
  });
  if (!response.ok) {
    let message = `HTTP ${response.status}`;
    try {
      const data = await response.json();
      message = data?.error || data?.message || message;
    } catch (_) {}
    throw new Error(message);
  }
  const blob = await response.blob();
  const disposition = response.headers.get("Content-Disposition") || "";
  const match = disposition.match(/filename="([^"]+)"/);
  const filename = match?.[1] || (kind === "har" ? "session.har" : "attachment.bin");
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.click();
  URL.revokeObjectURL(url);
}

async function refreshSellerBootstrap(options = {}) {
  const { timeoutMs = 30000 } = options;
  const days = Number($("notificationDays")?.value || 3);
  const forecastMonths = state.investorForecastMonths || 6;
  const boot = await api(
    `/api/seller/bootstrap?slim=1&days=${days}&forecast_months=${forecastMonths}`,
    { timeoutMs },
  );
  state.loadErrors = {};
  applyBootstrapData(boot);
  if (boot.subscription) {
    state.subscription = boot.subscription;
  }
  state.contractsListPage = null;
  state.paymentsListPage = null;
}

async function refreshBuyerData(options = {}) {
  const { silent = false } = options;
  if (!state.user || !platformReady() || !isBuyerUser()) return;
  if (!silent) beginLoading("Загрузка рассрочек…");
  try {
    state.clientPortal = await api("/api/client/me").catch(() => ({ contracts: [], seller_reviews: [] }));
    state.subscription = fullAccessSubscription();
    renderBuyerUI();
  } catch (error) {
    if (error.code === "email_verification_required") {
      renderShell();
      return;
    }
    throw error;
  } finally {
    if (!silent) endLoading();
  }
}

function renderBuyerUI() {
  renderClientPortal();
  if (state.page !== "clientPortal") {
    navigate("clientPortal", { skipURL: false });
  } else {
    applyPageToDOM("clientPortal");
  }
}

function applyBootstrapData(boot) {
  const contracts = boot.contracts || boot.recent_contracts || [];
  const payments = boot.payments || boot.recent_payments || [];
  const clientSource =
    Array.isArray(boot.clients) && boot.clients.length > 0 ? boot.clients : boot.recent_clients || [];
  const clients = flattenClientRows(clientSource);
  Object.assign(state, {
    clients,
    clientsCount: boot.clients_count ?? clients.length,
    merchants: boot.merchants || [],
    investors: boot.investors || [],
    products: boot.products || [],
    contracts,
    payments,
    stats: boot.stats || {},
    notifications: boot.notifications || [],
    clientReviews: boot.reviews || [],
    users: clients,
    yookassaSettings: boot.yookassa_settings || null,
    telegramSettings: boot.telegram_settings || null,
    clientReminderSettings: boot.client_reminder_settings || null,
    platformFeatures: boot.platform_features || null,
    teamAccess: boot.team_access || null,
    investorOverview: boot.investor_overview || null,
    earnings: boot.earnings || null,
    monthlyAnalytics: boot.monthly_analytics || [],
    bootstrapSlim: Boolean(boot.slim),
    clientPortal: { contracts: [] },
  });
}

function onboardingSteps() {
  const merchants = state.merchants || [];
  const products = state.products || [];
  const contracts = state.contracts || [];
  const merchantReady = merchants.some((m) => String(m.name || "").trim().length > 0);
  return [
    { id: "merchant", core: true, label: "Настроить магазин", done: merchantReady, page: "merchants" },
    { id: "product", core: true, label: "Добавить товар или шаблон", done: products.length > 0, page: "products" },
    { id: "contract", core: true, label: "Создать первый договор", done: contracts.length > 0, page: "contractCreate" },
    { id: "payment", core: false, label: "Записать платёж", done: (state.payments || []).length > 0, page: "payments" },
    { id: "yookassa", core: false, label: "Подключить ЮKassa", done: Boolean(state.yookassaSettings?.yookassa_installments_ready), page: "settings" },
  ];
}

function updateNavMode() {
  if (!isSellerUser()) {
    document.body.classList.remove("nav-simple");
    return;
  }
  const coreDone = onboardingSteps()
    .filter((s) => s.core)
    .every((s) => s.done);
  const dismissed = localStorage.getItem(ONBOARDING_DISMISS_KEY) === "1";
  document.body.classList.toggle("nav-simple", !coreDone && !dismissed);
}

function renderOnboarding() {
  const panel = $("onboardingPanel");
  const list = $("onboardingChecklist");
  if (!panel || !list || !isSellerUser()) return;
  const dismissed = localStorage.getItem(ONBOARDING_DISMISS_KEY) === "1";
  const steps = onboardingSteps();
  const allCore = steps.filter((s) => s.core).every((s) => s.done);
  panel.classList.toggle("hidden", dismissed || allCore);
  list.innerHTML = steps
    .map(
      (step) => `
      <li class="${step.done ? "done" : ""}">
        <div><strong>${escapeHtml(step.label)}</strong></div>
        <button type="button" class="link" data-onboarding-go="${step.page}">${step.done ? "Открыть" : "Перейти"}</button>
      </li>`,
    )
    .join("");
  list.querySelectorAll("[data-onboarding-go]").forEach((btn) => {
    btn.addEventListener("click", () => navigate(btn.dataset.onboardingGo));
  });
  updateNavMode();
}

function renderLoadErrorBanners() {
  document.querySelectorAll(".load-error-banner").forEach((el) => el.remove());
  const errors = state.loadErrors || {};
  const keys = Object.keys(errors);
  if (!keys.length) return;
  const host = $("page-dashboard");
  if (!host) return;
  const banner = document.createElement("div");
  banner.className = "load-error-banner";
  banner.setAttribute("role", "alert");
  banner.textContent = keys.map((k) => `${k}: ${errors[k]}`).join(" · ");
  host.prepend(banner);
}

function renderBillingPage() {
  const box = $("billingSummary");
  const payBtn = $("billingPayBtn");
  if (!box) return;
  const sub = state.subscription;
  if (!sub?.applies) {
    box.innerHTML = `<div class="empty">Тариф не требуется для вашей роли</div>`;
    payBtn?.classList.add("hidden");
    return;
  }
  const active = subscriptionActive();
  box.innerHTML = `
    <div class="item">
      <strong>${active ? "Полный доступ" : "Пробный период"}</strong>
      <p class="muted">${subscriptionPriceLabel()}/мес · договоров ${sub.trial_contracts_used || 0}/${sub.trial_contracts_limit || 3}</p>
      ${sub.paid_until ? `<p class="muted">Оплачено до: ${escapeHtml(new Date(sub.paid_until).toLocaleDateString("ru-RU"))}</p>` : ""}
    </div>`;
  payBtn?.classList.toggle("hidden", active);
  if (payBtn && !payBtn.onclick) {
    payBtn.onclick = paySubscription;
  }
}

async function renderMfaSettings() {
  const box = $("mfaSettings");
  const form = $("mfaEnableForm");
  if (!box || (!isSellerUser() && !isAdminUser())) return;
  const user = state.user;
  if (!user) {
    box.innerHTML = `<div class="empty">Войдите в аккаунт</div>`;
    return;
  }
  if (user.mfa_enabled) {
    form?.classList.add("hidden");
    box.innerHTML = `
      <div class="item">
        <span class="pill success">2FA включена</span>
        <p class="muted">При входе потребуется код из приложения-аутентификатора.</p>
        <button type="button" class="danger" id="mfaDisableBtn">Отключить 2FA</button>
      </div>`;
    $("mfaDisableBtn")?.addEventListener("click", async () => {
      const code = window.prompt("Введите текущий код 2FA для отключения:");
      if (!code) return;
      const password = await accountPasswordPrompt("Отключение 2FA");
      if (password === null) return;
      try {
        beginLoading("Отключение 2FA…");
        await api("/api/auth/mfa/disable", {
          method: "POST",
          body: JSON.stringify({ code: String(code).trim(), password: password || "" }),
        });
        await refreshSession({ clearOnFailure: false });
        showToast("2FA отключена", "success");
        renderMfaSettings();
      } catch (e) {
        showToast(translateApiError(e.message), "danger");
      } finally {
        endLoading();
      }
    });
    return;
  }
  box.innerHTML = `
    <div class="item">
      <p class="muted">Рекомендуем включить 2FA для защиты кабинета продавца.</p>
      <button type="button" class="secondary" id="mfaSetupBtn">Настроить 2FA</button>
    </div>`;
  form?.classList.add("hidden");
  $("mfaSetupBtn")?.addEventListener("click", async () => {
    try {
      beginLoading("Генерация секрета…");
      const data = await api("/api/auth/mfa/setup", { method: "POST" });
      box.innerHTML = `
        <div class="item">
          <p>Отсканируйте QR в Google Authenticator или введите секрет:</p>
          <p class="mfa-secret">${escapeHtml(data.secret || "")}</p>
          <p class="muted"><a href="${escapeHtml(data.otpauth_url || "#")}" target="_blank" rel="noopener">otpauth:// ссылка</a></p>
        </div>`;
      form?.classList.remove("hidden");
      state._mfaPendingSecret = data.secret;
    } catch (e) {
      showToast(translateApiError(e.message), "danger");
    } finally {
      endLoading();
    }
  });
}

function startSellerEventPoll() {
  if (!isSellerUser() || startSellerEventPoll.active) return;
  startSellerEventPoll.active = true;
  let since = new Date().toISOString();
  const tick = async () => {
    if (!state.user || !isSellerUser()) return;
    try {
      const data = await api(`/api/events/recent?since=${encodeURIComponent(since)}`);
      const events = data.events || [];
      if (events.length) {
        since = events[events.length - 1].created_at || since;
        const paid = events.some((e) => e.type === "payment.completed");
        if (paid) {
          showToast("Поступил платёж — данные обновлены", "success");
          await refreshAll({ silent: true });
        }
      }
    } catch {
      /* polling optional */
    }
  };
  setInterval(tick, 10000);
  tick();
}

async function refreshAll(options = {}) {
  const { silent = false } = options;
  if (!state.user) return;
  if (isDeactivatedUser()) {
    navigate("settings", { skipURL: true });
    renderAccountSettings();
    return;
  }
  if (!platformReady()) return;
  if (isBuyerUser()) {
    await refreshBuyerData(options);
    return;
  }
  if (!silent) beginLoading("Обновление данных…");
  try {
    if (isAdminUser()) {
      await refreshAdminData();
      return;
    }
    await refreshSellerBootstrap();
    renderAll();
    startSellerEventPoll();
  } catch (error) {
    if (error.code === "email_verification_required") {
      renderShell();
      return;
    }
    throw error;
  } finally {
    if (!silent) endLoading();
  }
}

function monthLabelFromKey(key) {
  if (!key || !/^\d{4}-\d{2}$/.test(key)) return key || "—";
  const [y, m] = key.split("-").map(Number);
  const names = ["янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"];
  return `${names[m - 1] || m} ${y}`;
}

function renderEarningsMonthTable(byMonth, emptyText = "Нет начислений") {
  const rows = (byMonth || []).filter((row) => numberOrZero(row.amount) > 0);
  if (!rows.length) {
    return `<p class="muted">${emptyText}</p>`;
  }
  return `
    <div class="table-wrap earnings-month-table">
      <table>
        <thead><tr><th>Месяц</th><th>Сумма</th></tr></thead>
        <tbody>
          ${rows
            .map(
              (row) => `
            <tr>
              <td>${escapeHtml(monthLabelFromKey(row.month))}</td>
              <td><strong>${money(row.amount)} ₽</strong></td>
            </tr>`,
            )
            .join("")}
        </tbody>
      </table>
    </div>`;
}

function renderSellerEarningsPanels() {
  const sellerPanel = $("sellerEarningsPanel");
  const investorsPanel = $("investorsEarningsOverviewPanel");
  if (!sellerPanel && !investorsPanel) return;
  const e = state.earnings;
  if (!e) {
    sellerPanel && (sellerPanel.innerHTML = `<p class="muted">Загрузка…</p>`);
    investorsPanel && (investorsPanel.innerHTML = "");
    return;
  }
  if (sellerPanel) {
    const seller = e.seller || {};
    sellerPanel.innerHTML = `
      <h3>Продавец · всего</h3>
      <p class="earnings-lifetime"><strong>${money(seller.lifetime || 0)} ₽</strong></p>
      <p class="muted">Наценка и пеня по оплаченным платежам (после доли инвесторов).</p>
      <h4 class="earnings-subtitle">По месяцам</h4>
      ${renderEarningsMonthTable(seller.by_month)}
    `;
  }
  if (investorsPanel) {
    const inv = e.investors || {};
    investorsPanel.innerHTML = `
      <h3>Инвесторы · всего</h3>
      <p class="earnings-lifetime"><strong>${money(inv.lifetime_total || 0)} ₽</strong></p>
      <p class="muted">Начисленный доход по всем инвесторам (ещё не обязательно выплачен).</p>
      <h4 class="earnings-subtitle">По месяцам (суммарно)</h4>
      ${renderEarningsMonthTable(inv.by_month_total)}
    `;
  }
}

function renderAll() {
  if (isBuyerUser()) {
    renderClientPortal();
    return;
  }
  renderLoadErrorBanners();
  renderOnboarding();
  renderMetrics();
  renderSellerEarningsPanels();
  renderUsers();
  renderClientsHint();
  renderMerchants();
  renderInvestors();
  renderInvestorOverview();
  renderProducts();
  renderContracts();
  renderPayments();
  renderNotifications();
  renderDashboardOpsList();
  applyDashboardLayout();
  renderClientPortal();
  renderScoringClients();
  renderAccountSettings();
  renderBillingPage();
  renderMfaSettings();
  renderYooKassaSettingsPanel();
  renderTelegramSettingsPanel();
  renderClientReminderSettingsPanel();
  renderMerchantTeamPanel();
  renderSubscriptionUI();
  updateNavMode();
  const themeToggle = $("darkModeToggle");
  if (themeToggle) {
    themeToggle.checked = document.documentElement.dataset.theme === "dark";
  }
}

function renderYooKassaSettingsPanel() {
  const panel = $("yookassaSettingsPanel");
  const form = $("yookassaSettingsForm");
  if (!panel) return;
  const show = isSellerUser() && platformReady();
  panel.classList.toggle("hidden", !show);
  if (!show || !form) return;
  const cfg = state.yookassaSettings;
  if (!cfg) return;
  const shopInput = form.querySelector('[name="shop_id"]');
  const secretInput = form.querySelector('[name="secret_key"]');
  const enabledInput = form.querySelector('[name="installments_enabled"]');
  if (shopInput) shopInput.value = cfg.yookassa_shop_id || "";
  if (enabledInput) enabledInput.checked = Boolean(cfg.yookassa_installments_enabled);
  if (secretInput && document.activeElement !== secretInput) secretInput.value = "";
  const hint = $("yookassaSettingsHint");
  if (!hint) return;
  const lines = [];
  if (cfg.webhook_url) {
    lines.push(`Webhook в личном кабинете ЮKassa: <code>${escapeHtml(cfg.webhook_url)}</code>`);
  }
  if (cfg.yookassa_secret_configured) {
    lines.push("Секретный ключ сохранён (оставьте поле пустым, чтобы не менять).");
  }
  if (cfg.yookassa_installments_ready) {
    lines.push('<span class="pill success">Клиенты могут оплачивать взносы онлайн</span>');
  } else if (cfg.yookassa_installments_enabled) {
    lines.push('<span class="pill warning">Укажите Shop ID и секретный ключ</span>');
  }
  hint.innerHTML = lines.join("<br>") || "";
}

function renderTelegramSettingsPanel() {
  const panel = $("telegramSettingsPanel");
  const form = $("telegramSettingsForm");
  if (!panel) return;
  const show = isSellerUser() && platformReady();
  panel.classList.toggle("hidden", !show);
  if (!show || !form) return;
  const cfg = state.telegramSettings;
  if (!cfg) return;
  const tokenInput = form.querySelector('[name="bot_token"]');
  const idsInput = form.querySelector('[name="allowed_user_ids"]');
  const hookInput = form.querySelector('[name="register_webhook"]');
  if (idsInput && document.activeElement !== idsInput) {
    const ids = Array.isArray(cfg.allowed_user_ids) ? cfg.allowed_user_ids : [];
    idsInput.value = ids.join(", ");
  }
  if (tokenInput && document.activeElement !== tokenInput) tokenInput.value = "";
  if (hookInput) hookInput.checked = true;
  const hint = $("telegramSettingsHint");
  if (!hint) return;
  const lines = [];
  if (cfg.bot_username) {
    lines.push(`Бот: <a href="https://t.me/${escapeHtml(cfg.bot_username)}" target="_blank" rel="noopener">@${escapeHtml(cfg.bot_username)}</a>`);
  }
  if (cfg.token_configured) {
    lines.push("Токен сохранён (оставьте поле пустым, чтобы не менять).");
  }
  if (cfg.seller_telegram_id) {
    lines.push(`Ваш Telegram ID (из входа): <code>${escapeHtml(cfg.seller_telegram_id)}</code> — добавляется в список автоматически.`);
  }
  if (cfg.webhook_url) {
    lines.push(`Webhook (для справки): <code>${escapeHtml(cfg.webhook_url)}</code>`);
  }
  if (cfg.webhook_register_error) {
    lines.push(`<span class="pill danger">Webhook: ${escapeHtml(cfg.webhook_register_error)}</span>`);
  } else if (cfg.bot_configured) {
    lines.push('<span class="pill success">Бот подключён — напишите ему /help</span>');
  } else if (cfg.token_configured) {
    lines.push('<span class="pill warning">Сохраните снова, чтобы зарегистрировать webhook</span>');
  }
  lines.push("Команды в Telegram: <code>/client</code>, <code>/link</code>, <code>/contracts</code> + телефон или имя.");
  hint.innerHTML = lines.join("<br>") || "";
}

function renderClientReminderSettingsPanel() {
  const panel = $("clientReminderSettingsPanel");
  const form = $("clientReminderSettingsForm");
  if (!panel) return;
  const show = isSellerUser() && platformReady();
  panel.classList.toggle("hidden", !show);
  if (!show || !form) return;
  const cfg = state.clientReminderSettings;
  if (!cfg) return;
  const enabled = form.querySelector('[name="enabled"]');
  const days = form.querySelector('[name="days_before"]');
  const overdue = form.querySelector('[name="send_overdue"]');
  const chSms = form.querySelector('[name="channel_sms"]');
  const chTg = form.querySelector('[name="channel_telegram"]');
  const chWa = form.querySelector('[name="channel_whatsapp"]');
  if (enabled) enabled.checked = Boolean(cfg.enabled);
  if (days) days.value = String(cfg.days_before ?? 3);
  if (overdue) overdue.checked = Boolean(cfg.send_overdue);
  const channels = Array.isArray(cfg.channels) ? cfg.channels : [];
  if (chSms) chSms.checked = channels.includes("sms");
  if (chTg) chTg.checked = channels.includes("telegram");
  if (chWa) chWa.checked = channels.includes("whatsapp");
  const hint = $("clientReminderSettingsHint");
  if (!hint) return;
  const lines = [];
  if (cfg.sms_configured) {
    lines.push(`SMS на сервере: <span class="pill success">${escapeHtml(cfg.sms_provider || "ok")}</span>`);
  } else {
    lines.push('<span class="pill warning">SMS: задайте SMS_PROVIDER на сервере (smsc / smsru)</span>');
  }
  if (cfg.telegram_bot_ready) {
    lines.push("Telegram: бот магазина подключён — клиенту нужен Telegram ID (вход через Telegram).");
  } else {
    lines.push('<span class="pill warning">Telegram: подключите бота в настройках выше</span>');
  }
  lines.push("WhatsApp: открывается готовая ссылка с текстом (авто-отправка через API WhatsApp Business не используется).");
  if (cfg.enabled) {
    lines.push(`<span class="pill success">Авто-напоминания: за ${cfg.days_before} дн. до платежа</span>`);
  }
  hint.innerHTML = lines.join("<br>");
}

async function sendClientReminder(scheduleId, channels) {
  const body = { schedule_id: scheduleId };
  if (channels?.length) body.channels = channels;
  return api("/api/notifications/remind", { method: "POST", body: JSON.stringify(body) });
}

function reminderChannelsFromSettings() {
  const cfg = state.clientReminderSettings;
  if (cfg && Array.isArray(cfg.channels) && cfg.channels.length) return cfg.channels;
  return ["sms", "telegram"];
}

function dashboardMonthOptions() {
  const months = new Set([currentMonthKey()]);
  state.payments.forEach((payment) => {
    const key = monthKey(parseDate(payment.paid_date || payment.created_at || payment.due_date));
    if (key) months.add(key);
  });
  state.contracts.forEach((contract) => {
    const key = monthKey(parseDate(contract.start_date || contract.created_at));
    if (key) months.add(key);
  });
  state.clients.forEach((client) => {
    const key = monthKey(parseDate(client.created_at));
    if (key) months.add(key);
  });
  return [...months].sort().reverse();
}

function selectedDashboardMonth() {
  const options = dashboardMonthOptions();
  if (!state.dashboardMonth || !options.includes(state.dashboardMonth)) {
    state.dashboardMonth = options[0] || currentMonthKey();
    localStorage.setItem("installment_dashboard_month", state.dashboardMonth);
  }
  return state.dashboardMonth;
}

function monthMetricsFromServer(key) {
  const row = (state.monthlyAnalytics || []).find((item) => item.month === key);
  if (!row) return null;
  return {
    cash: numberOrZero(row.cash),
    investorIncome: numberOrZero(row.investor_income),
    installmentIncome: numberOrZero(row.installment_income),
    penaltyIncome: numberOrZero(row.penalty_income),
    totalIncome: numberOrZero(row.total_income),
    investorInvested: numberOrZero(row.investor_invested),
    investorTurnover: numberOrZero(row.investor_turnover),
    outstanding: numberOrZero(row.outstanding),
    payments: Number(row.payments) || 0,
    overduePayments: Number(row.overdue_payments) || 0,
    activeContracts: Number(row.active_contracts) || 0,
    newContracts: Number(row.new_contracts) || 0,
    newClients: Number(row.new_clients) || 0,
  };
}

function monthMetrics(key) {
  const fromServer = monthMetricsFromServer(key);
  if (fromServer) return fromServer;
  const [year, month] = key.split("-").map(Number);
  const start = new Date(year, month - 1, 1).getTime();
  const end = new Date(year, month, 0, 23, 59, 59, 999).getTime();
  const payments = state.payments.filter((payment) => inMonth(payment.paid_date || payment.created_at || payment.due_date, key));
  const newContracts = state.contracts.filter((contract) => inMonth(contract.start_date || contract.created_at, key));
  const activeContracts = state.contracts.filter((contract) => {
    if (contract.status === "cancelled") return false;
    const contractStart = dateValue(contract.start_date || contract.created_at);
    const contractEnd = dateValue(contract.end_date) || end;
    return contractStart <= end && contractEnd >= start;
  });
  const overduePayments = state.notifications.filter((item) => item.status === "overdue" && inMonth(item.due_date, key)).length;
  const cash = payments.reduce((sum, payment) => sum + numberOrZero(payment.amount), 0);
  const investorIncome = payments.reduce((sum, payment) => sum + numberOrZero(payment.investor_income), 0);
  const installmentIncome = payments.reduce((sum, payment) => sum + numberOrZero(payment.installment_income), 0);
  const penaltyIncome = payments.reduce((sum, payment) => sum + numberOrZero(payment.penalty_paid), 0);
  const investorInvested = newContracts.reduce((sum, contract) => sum + numberOrZero(contract.investor_funded), 0);
  const outstanding = activeContracts.reduce((sum, contract) => sum + numberOrZero(contract.remaining_amount), 0);
  const investorTurnover = activeContracts.reduce(
    (sum, contract) => sum + numberOrZero(contract.remaining_amount) * numberOrZero(contract.investor_share) / 100,
    0,
  );
  return {
    cash,
    investorIncome,
    installmentIncome,
    penaltyIncome,
    totalIncome: investorIncome + installmentIncome + penaltyIncome,
    investorInvested,
    investorTurnover,
    outstanding,
    payments: payments.length,
    overduePayments,
    activeContracts: activeContracts.length,
    newContracts: newContracts.length,
    newClients: state.clients.filter((client) => inMonth(client.created_at, key)).length,
  };
}

function deltaClass(value) {
  if (value > 0) return "positive";
  if (value < 0) return "negative";
  return "neutral";
}

function deltaText(current, previous, isMoney = false) {
  const delta = numberOrZero(current) - numberOrZero(previous);
  const sign = delta > 0 ? "+" : "";
  const value = isMoney ? money(delta) : moneyInt(Math.round(delta));
  if (!previous && !current) return "без изменений";
  if (!previous && current) return `${sign}${value} к прошлому месяцу`;
  const percent = Math.round((delta / Math.abs(previous)) * 100);
  return `${sign}${value} (${sign}${percent}%) к прошлому месяцу`;
}

function renderMetrics() {
  const selectedMonth = selectedDashboardMonth();
  const current = monthMetrics(selectedMonth);
  const previous = monthMetrics(addMonths(selectedMonth, -1));
  const metrics = [
    ["Получено за месяц", current.cash, previous.cash, "payments", true],
    [
      "Ваш заработок",
      current.installmentIncome + current.penaltyIncome,
      previous.installmentIncome + previous.penaltyIncome,
      "payments",
      true,
    ],
    ["Доход инвесторов", current.investorIncome, previous.investorIncome, "investors", true],
    ["Наценка (продавец)", current.installmentIncome, previous.installmentIncome, "payments", true],
    ["В обороте", current.investorTurnover, previous.investorTurnover, "contracts", true],
    ["Вложено инвесторами", current.investorInvested, previous.investorInvested, "investors", true],
    ["Просрочено платежей", current.overduePayments, previous.overduePayments, "notifications", false],
    ["Активные договоры", current.activeContracts, previous.activeContracts, "contracts", false],
    ["Остаток", current.outstanding, previous.outstanding, "contracts", true],
    ["Пеня", current.penaltyIncome, previous.penaltyIncome, "payments", true],
    ["Новые клиенты", current.newClients, previous.newClients, "clients", false],
    ["Платежи", current.payments, previous.payments, "payments", false],
  ];
  const metricsEl = $("metrics");
  if (metricsEl) {
    metricsEl.innerHTML = metrics
      .map(([label, value, previousValue, page, isMoney]) => {
        const delta = numberOrZero(value) - numberOrZero(previousValue);
        const display = isMoney ? `${money(value)} ₽` : moneyInt(value);
        return `
          <button type="button" class="investor-stat-card metric" data-go="${page}">
            <span>${label}</span>
            <strong>${display}</strong>
            <small class="metric-change ${deltaClass(delta)}">${deltaText(value, previousValue, isMoney)}</small>
          </button>
        `;
      })
      .join("");
  }
  renderDashboardAnalytics(selectedMonth, current, previous);
  mountSellerDashboard();

  const recentEl = $("recentContracts");
  if (recentEl) recentEl.innerHTML =
    state.contracts
      .slice(-5)
      .reverse()
      .map(
        (contract) => `
          <button class="item" data-open-contract="${contract.id}">
            <div class="item-row">
              <strong>${contract.number}</strong>
              ${pill(contract.status)}
            </div>
            <span class="muted">Остаток ${money(contract.remaining_amount)} ${contract.currency}</span>
          </button>
        `,
      )
      .join("") || `<div class="empty">Договоров пока нет.</div>`;
  bindContractButtons();
}

function renderDashboardAnalytics(selectedMonth, current, previous) {
  const monthSelect = $("dashboardMonth");
  if (!monthSelect || !$("dashboardComparison")) return; // блок заменён конструктором
  const options = dashboardMonthOptions();
  monthSelect.innerHTML = options.map((key) => `<option value="${key}">${monthLabel(key)}</option>`).join("");
  monthSelect.value = selectedMonth;
  monthSelect.onchange = () => {
    state.dashboardMonth = monthSelect.value;
    localStorage.setItem("installment_dashboard_month", state.dashboardMonth);
    renderMetrics();
  };

  const comparison = [
    ["Получено", current.cash, previous.cash, true],
    ["Доход", current.totalIncome, previous.totalIncome, true],
    ["Новые договоры", current.newContracts, previous.newContracts, false],
    ["Просрочки", current.overduePayments, previous.overduePayments, false],
    ["Вложено", current.investorInvested, previous.investorInvested, true],
    ["Платежи", current.payments, previous.payments, false],
  ];
  $("dashboardComparison").innerHTML = comparison
    .map(([label, value, previousValue, isMoney]) => {
      const delta = numberOrZero(value) - numberOrZero(previousValue);
      return `
        <div class="comparison-card">
          <span>${label}</span>
          <strong>${isMoney ? money(value) : moneyInt(value)}</strong>
          <small class="${deltaClass(delta)}">${deltaText(value, previousValue, isMoney)}</small>
        </div>
      `;
    })
    .join("");

  const months = Array.from({ length: 6 }, (_, index) => addMonths(selectedMonth, index - 5));
  const series = months.map((key) => ({ key, ...monthMetrics(key) }));
  const maxValue = Math.max(...series.flatMap((item) => [item.cash, item.totalIncome, item.newContracts * 10000]), 1);
  const chartType = state.dashboardConfig?.chartType || "bar";
  const trendEl = $("dashboardTrend");
  trendEl.classList.toggle("is-line", chartType === "line");
  if (chartType === "line") {
    trendEl.innerHTML = renderTrendLineSVG(series);
  } else {
    const barWidth = (value) => (value > 0 ? Math.max(4, (value / maxValue) * 100) : 0);
    trendEl.innerHTML = series
      .map((item) => `
        <div class="chart-row">
          <span>${monthShortLabel(item.key)}</span>
          <div class="chart-bars">
            <i class="cash" style="width: ${barWidth(item.cash)}%"></i>
            <i class="income" style="width: ${barWidth(item.totalIncome)}%"></i>
            <i class="contracts" style="width: ${barWidth(item.newContracts * 10000)}%"></i>
          </div>
          <b>${money(item.totalIncome)}</b>
        </div>
      `)
      .join("");
  }

  const sellerLifetime = state.earnings?.seller?.lifetime;
  const breakdown = [
    ["Ваш доход (продавец)", sellerLifetime != null ? sellerLifetime : current.installmentIncome + current.penaltyIncome, "installment"],
    ["Доход инвесторов", current.investorIncome, "investor"],
    ["Наценка в платежах", current.installmentIncome, "installment"],
    ["Пеня", current.penaltyIncome, "penalty"],
  ];
  const totalIncome = Math.max(current.totalIncome, 1);
  $("dashboardBreakdown").innerHTML =
    breakdown
      .map(([label, value, type]) => `
        <div class="breakdown-row">
          <div class="item-row"><span>${label}</span><strong>${money(value)}</strong></div>
          <div class="breakdown-track"><i class="${type}" style="width: ${(value / totalIncome) * 100}%"></i></div>
        </div>
      `)
      .join("") +
    `<div class="chart-legend"><span><i class="cash"></i>Получено</span><span><i class="income"></i>Доход</span><span><i class="contracts"></i>Договоры</span></div>`;
}

function renderTrendLineSVG(series) {
  const w = 320;
  const h = 140;
  const padX = 28;
  const padY = 18;
  const values = series.map((s) => numberOrZero(s.totalIncome));
  const maxV = Math.max(...values, 1);
  const stepX = series.length > 1 ? (w - padX * 2) / (series.length - 1) : 0;
  const points = values.map((v, i) => {
    const x = padX + stepX * i;
    const y = h - padY - (v / maxV) * (h - padY * 2);
    return [x, y];
  });
  const line = points.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(" ");
  const area = `${padX},${h - padY} ${line} ${(padX + stepX * (series.length - 1)).toFixed(1)},${h - padY}`;
  const dots = points
    .map(([x, y]) => `<circle cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="3" class="trend-dot" />`)
    .join("");
  const labels = series
    .map((s, i) => `<text x="${(padX + stepX * i).toFixed(1)}" y="${h - 2}" class="trend-x">${monthShortLabel(s.key)}</text>`)
    .join("");
  return `
    <svg class="trend-line" viewBox="0 0 ${w} ${h}" preserveAspectRatio="none" role="img" aria-label="Динамика дохода">
      <polygon class="trend-area" points="${area}" />
      <polyline class="trend-path" points="${line}" />
      ${dots}
      ${labels}
      <text x="${padX}" y="${padY - 4}" class="trend-max">${money(maxV)}</text>
    </svg>`;
}

/* ───────────────────────── Конструктор дашборда ───────────────────────── */

const DASHBOARD_WIDGETS = {
  metrics: { title: "Ключевые показатели", defaultWidth: 2 },
  earnings: { title: "Заработок", defaultWidth: 2 },
  analytics: { title: "Аналитика по месяцам", defaultWidth: 2 },
  ops: { title: "Операции на сегодня", defaultWidth: 2 },
  recent: { title: "Последние договоры", defaultWidth: 1 },
  scenario: { title: "Быстрый сценарий", defaultWidth: 1 },
};
const DASHBOARD_DEFAULT_ORDER = ["metrics", "earnings", "analytics", "ops", "recent", "scenario"];

function dashboardConfigKey() {
  return "installment_dashboard_layout_" + (state.user?.id || "anon");
}

function defaultDashboardConfig() {
  return {
    chartType: "bar",
    widgets: DASHBOARD_DEFAULT_ORDER.map((id) => ({
      id,
      width: DASHBOARD_WIDGETS[id].defaultWidth,
      visible: true,
    })),
  };
}

function loadDashboardConfig() {
  try {
    const raw = localStorage.getItem(dashboardConfigKey());
    if (!raw) return defaultDashboardConfig();
    const parsed = JSON.parse(raw);
    const known = new Set(Object.keys(DASHBOARD_WIDGETS));
    const seen = new Set();
    const widgets = [];
    (parsed.widgets || []).forEach((wgt) => {
      if (wgt && known.has(wgt.id) && !seen.has(wgt.id)) {
        widgets.push({ id: wgt.id, width: wgt.width === 1 ? 1 : 2, visible: wgt.visible !== false });
        seen.add(wgt.id);
      }
    });
    DASHBOARD_DEFAULT_ORDER.forEach((id) => {
      if (!seen.has(id)) widgets.push({ id, width: DASHBOARD_WIDGETS[id].defaultWidth, visible: true });
    });
    return { chartType: parsed.chartType === "line" ? "line" : "bar", widgets };
  } catch {
    return defaultDashboardConfig();
  }
}

function saveDashboardConfig() {
  try {
    localStorage.setItem(dashboardConfigKey(), JSON.stringify(state.dashboardConfig));
  } catch (_) {
    /* ignore quota errors */
  }
}

function ensureDashboardConfig() {
  if (!state.dashboardConfig || state.dashboardConfigUser !== (state.user?.id || "anon")) {
    state.dashboardConfig = loadDashboardConfig();
    state.dashboardConfigUser = state.user?.id || "anon";
  }
  return state.dashboardConfig;
}

function applyDashboardLayout() {
  const grid = $("dashboardGrid");
  if (!grid) return;
  const cfg = ensureDashboardConfig();
  cfg.widgets.forEach((wgt) => {
    const el = grid.querySelector(`.dash-widget[data-widget="${wgt.id}"]`);
    if (!el) return;
    el.dataset.width = String(wgt.width);
    el.style.display = wgt.visible ? "" : "none";
    grid.appendChild(el); // переупорядочиваем согласно конфигу
  });
  const sel = $("dashboardChartType");
  if (sel) sel.value = cfg.chartType;
}

function dashboardWidgetCfg(id) {
  return ensureDashboardConfig().widgets.find((w) => w.id === id);
}

function enterDashboardEdit() {
  state.dashboardEditMode = true;
  $("dashboardGrid")?.classList.add("editing");
  $("dashboardEditControls")?.classList.remove("hidden");
  $("dashboardEditBtn")?.classList.add("hidden");
  decorateDashboardEdit();
}

function exitDashboardEdit() {
  state.dashboardEditMode = false;
  $("dashboardGrid")?.classList.remove("editing");
  $("dashboardEditControls")?.classList.add("hidden");
  $("dashboardEditBtn")?.classList.remove("hidden");
  $("dashboardPalette")?.classList.add("hidden");
  document.querySelectorAll(".dash-widget-bar").forEach((b) => b.remove());
  document.querySelectorAll("#dashboardGrid .dash-widget").forEach((el) => el.removeAttribute("draggable"));
  saveDashboardConfig();
}

function decorateDashboardEdit() {
  const grid = $("dashboardGrid");
  if (!grid) return;
  grid.querySelectorAll(".dash-widget").forEach((el) => {
    if (el.style.display === "none") {
      el.querySelector(".dash-widget-bar")?.remove();
      el.removeAttribute("draggable");
      return;
    }
    el.setAttribute("draggable", "true");
    if (el.querySelector(".dash-widget-bar")) return;
    const id = el.dataset.widget;
    const cfg = dashboardWidgetCfg(id) || {};
    const bar = document.createElement("div");
    bar.className = "dash-widget-bar";
    bar.innerHTML = `
      <span class="dwb-handle" title="Перетащите для перемещения">⠿ ${escapeHtml(DASHBOARD_WIDGETS[id]?.title || id)}</span>
      <span class="dwb-actions">
        <button type="button" class="dwb-width" title="Изменить ширину">${cfg.width === 2 ? "На половину" : "На всю ширину"}</button>
        <button type="button" class="dwb-remove" title="Убрать блок">✕</button>
      </span>`;
    el.prepend(bar);
    bar.querySelector(".dwb-width").addEventListener("click", () => toggleWidgetWidth(id));
    bar.querySelector(".dwb-remove").addEventListener("click", () => setWidgetVisible(id, false));
  });
  bindWidgetDrag();
}

function refreshDashboardEditDecor() {
  document.querySelectorAll(".dash-widget-bar").forEach((b) => b.remove());
  applyDashboardLayout();
  if (state.dashboardEditMode) decorateDashboardEdit();
}

function toggleWidgetWidth(id) {
  const cfg = dashboardWidgetCfg(id);
  if (!cfg) return;
  cfg.width = cfg.width === 2 ? 1 : 2;
  saveDashboardConfig();
  refreshDashboardEditDecor();
}

function setWidgetVisible(id, visible) {
  const cfg = dashboardWidgetCfg(id);
  if (!cfg) return;
  cfg.visible = visible;
  saveDashboardConfig();
  refreshDashboardEditDecor();
  renderDashboardPalette();
}

function renderDashboardPalette() {
  const pal = $("dashboardPalette");
  if (!pal) return;
  const hidden = ensureDashboardConfig().widgets.filter((w) => !w.visible);
  if (!hidden.length) {
    pal.innerHTML = `<span class="muted">Все блоки уже на дашборде.</span>`;
    return;
  }
  pal.innerHTML =
    `<span class="dashboard-palette-title">Скрытые блоки:</span>` +
    hidden
      .map(
        (w) =>
          `<button type="button" class="palette-chip" data-add-widget="${w.id}">+ ${escapeHtml(
            DASHBOARD_WIDGETS[w.id]?.title || w.id,
          )}</button>`,
      )
      .join("");
  pal.querySelectorAll("[data-add-widget]").forEach((b) =>
    b.addEventListener("click", () => setWidgetVisible(b.dataset.addWidget, true)),
  );
}

function toggleDashboardPalette() {
  const pal = $("dashboardPalette");
  if (!pal) return;
  const willShow = pal.classList.contains("hidden");
  pal.classList.toggle("hidden", !willShow);
  if (willShow) renderDashboardPalette();
}

function resetDashboardConfig() {
  if (!window.confirm("Вернуть стандартный вид дашборда?")) return;
  state.dashboardConfig = defaultDashboardConfig();
  state.dashboardConfigUser = state.user?.id || "anon";
  saveDashboardConfig();
  refreshDashboardEditDecor();
  renderDashboardPalette();
  renderMetrics();
}

/* ── drag-and-drop переупорядочивание ── */
let dashDragEl = null;

function bindWidgetDrag() {
  const grid = $("dashboardGrid");
  if (!grid) return;
  grid.querySelectorAll(".dash-widget").forEach((el) => {
    if (el.dataset.dragBound === "1") return;
    el.dataset.dragBound = "1";
    el.addEventListener("dragstart", (e) => {
      if (!state.dashboardEditMode) {
        e.preventDefault();
        return;
      }
      dashDragEl = el;
      el.classList.add("dragging");
      try {
        e.dataTransfer.effectAllowed = "move";
        e.dataTransfer.setData("text/plain", el.dataset.widget);
      } catch (_) {}
    });
    el.addEventListener("dragend", () => {
      el.classList.remove("dragging");
      dashDragEl = null;
      syncDashboardConfigFromDOM();
      saveDashboardConfig();
    });
  });
  if (grid.dataset.dragoverBound !== "1") {
    grid.dataset.dragoverBound = "1";
    grid.addEventListener("dragover", (e) => {
      if (!dashDragEl) return;
      e.preventDefault();
      const after = dashboardDragAfter(grid, e.clientY, e.clientX);
      if (after == null) grid.appendChild(dashDragEl);
      else if (after !== dashDragEl) grid.insertBefore(dashDragEl, after);
    });
  }
}

function dashboardDragAfter(grid, y, x) {
  const els = [...grid.querySelectorAll(".dash-widget:not(.dragging)")].filter(
    (el) => el.style.display !== "none",
  );
  let closest = null;
  let closestDist = Number.POSITIVE_INFINITY;
  for (const el of els) {
    const box = el.getBoundingClientRect();
    const cy = box.top + box.height / 2;
    const cx = box.left + box.width / 2;
    // Сначала по строкам (Y), затем по столбцам (X).
    if (y < cy || (Math.abs(y - cy) < box.height / 2 && x < cx)) {
      const dist = Math.hypot(x - cx, y - cy);
      if (dist < closestDist) {
        closestDist = dist;
        closest = el;
      }
    }
  }
  return closest;
}

function syncDashboardConfigFromDOM() {
  const grid = $("dashboardGrid");
  if (!grid) return;
  const cfg = ensureDashboardConfig();
  const byId = new Map(cfg.widgets.map((w) => [w.id, w]));
  const ordered = [];
  grid.querySelectorAll(".dash-widget").forEach((el) => {
    const w = byId.get(el.dataset.widget);
    if (w && !ordered.includes(w)) ordered.push(w);
  });
  // дописываем те, что не попали (скрытые могли быть в конце)
  cfg.widgets.forEach((w) => {
    if (!ordered.includes(w)) ordered.push(w);
  });
  cfg.widgets = ordered;
}

function bindDashboardConstructor() {
  $("dashboardEditBtn")?.addEventListener("click", enterDashboardEdit);
  $("dashboardDoneBtn")?.addEventListener("click", exitDashboardEdit);
  $("dashboardAddBtn")?.addEventListener("click", toggleDashboardPalette);
  $("dashboardResetBtn")?.addEventListener("click", resetDashboardConfig);
  $("dashboardChartType")?.addEventListener("change", (e) => {
    const cfg = ensureDashboardConfig();
    cfg.chartType = e.target.value === "line" ? "line" : "bar";
    saveDashboardConfig();
    renderMetrics();
  });
}

function clientReviewCount(clientId) {
  return (state.clientReviews || []).filter((review) => review.client_id === clientId).length;
}

function clientRatingSummary(clientId) {
  const reviews = (state.clientReviews || []).filter((review) => review.client_id === clientId);
  if (!reviews.length) return { avg: 0, count: 0, label: "—" };
  const avg = reviews.reduce((sum, review) => sum + Number(review.rating || 0), 0) / reviews.length;
  return { avg, count: reviews.length, label: `${avg.toFixed(1)} ★ (${reviews.length})` };
}

function formatStarRating(value) {
  const rating = Math.max(0, Math.min(5, Math.round(Number(value) || 0)));
  return `${"★".repeat(rating)}${"☆".repeat(5 - rating)}`;
}

function starRatingPickerHTML({ name = "rating", value = 5, required = true, allowZero = false } = {}) {
  const initial = Math.max(allowZero ? 0 : 1, Math.min(5, Math.round(Number(value) || (allowZero ? 0 : 5))));
  const reqAttr = required && !allowZero ? "required" : "";
  return `
    <label class="star-rating-field">
      <span class="star-rating-field-label">Оценка</span>
      <div class="star-rating-picker" data-allow-zero="${allowZero ? "1" : "0"}">
        <input type="hidden" name="${name}" value="${initial}" ${reqAttr} />
        <div class="star-rating-stars" role="radiogroup" aria-label="Оценка от 1 до 5">
          ${[1, 2, 3, 4, 5]
            .map(
              (n) =>
                `<button type="button" class="star-btn${n <= initial ? " active" : ""}" data-star="${n}" aria-label="${n} из 5" aria-pressed="${n <= initial ? "true" : "false"}">${n <= initial ? "★" : "☆"}</button>`,
            )
            .join("")}
        </div>
        ${allowZero ? `<button type="button" class="star-clear-btn linkish">Без оценки</button>` : ""}
      </div>
    </label>`;
}

function updateStarPickerDisplay(picker, value) {
  if (!picker) return;
  const v = Math.max(0, Math.min(5, Math.round(Number(value) || 0)));
  const input = picker.querySelector('input[type="hidden"]');
  if (input) input.value = String(v);
  picker.querySelectorAll(".star-btn").forEach((btn) => {
    const n = Number(btn.dataset.star);
    const on = n <= v && v > 0;
    btn.textContent = on ? "★" : "☆";
    btn.classList.toggle("active", on);
    btn.setAttribute("aria-pressed", on ? "true" : "false");
  });
}

function initStarRatingPickers(root = document) {
  root.querySelectorAll(".star-rating-picker").forEach((picker) => {
    if (picker.dataset.bound === "1") return;
    picker.dataset.bound = "1";
    const input = picker.querySelector('input[type="hidden"]');
    const allowZero = picker.dataset.allowZero === "1";
    const commit = () => updateStarPickerDisplay(picker, Number(input?.value) || 0);
    picker.querySelectorAll(".star-btn").forEach((btn) => {
      btn.addEventListener("mouseenter", () => updateStarPickerDisplay(picker, Number(btn.dataset.star)));
      btn.addEventListener("mouseleave", commit);
      btn.addEventListener("click", (event) => {
        event.preventDefault();
        const n = Number(btn.dataset.star);
        const current = Number(input?.value) || 0;
        updateStarPickerDisplay(picker, allowZero && current === n ? 0 : n);
      });
    });
    picker.querySelector(".star-clear-btn")?.addEventListener("click", (event) => {
      event.preventDefault();
      updateStarPickerDisplay(picker, 0);
    });
    commit();
  });
}

function mountClientWallStarRating() {
  const wrap = $("clientWallStarRating");
  if (!wrap || wrap.querySelector(".star-rating-picker")) return;
  wrap.innerHTML = starRatingPickerHTML({ value: 5, allowZero: true });
  initStarRatingPickers(wrap);
}

function setStarRatingPickersDisabled(form, disabled) {
  if (!form) return;
  form.querySelectorAll(".star-btn, .star-clear-btn, button[type=submit]").forEach((el) => {
    el.disabled = disabled;
  });
}

function formatDateTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString("ru-RU");
}

function collectClientPhonesFromForm() {
  return [...document.querySelectorAll("[data-client-phone]")]
    .map((input) => (input.value || "").trim())
    .filter(Boolean);
}

function collectGuarantorPhonesFromForm() {
  return [...document.querySelectorAll("[data-guarantor-phone]")]
    .map((input) => (input.value || "").trim())
    .filter(Boolean);
}

function renderGuarantorPhoneInputs(phones = []) {
  const wrap = $("guarantorPhonesWrap");
  if (!wrap) return;
  const list = phones.length ? phones : [""];
  wrap.innerHTML = list
    .map(
      (phone, index) => `
      <label>Телефон ${index + 1}
        <input data-guarantor-phone type="tel" value="${escapeHtml(phone)}" placeholder="+7..." />
      </label>
    `,
    )
    .join("");
}

function renderGuarantorEditPhoneInputs(phones = []) {
  const wrap = $("guarantorEditPhonesWrap");
  if (!wrap) return;
  const list = (phones.length ? phones : [""]).slice(0, 5);
  wrap.innerHTML = list
    .map(
      (phone, index) => `
      <label>Телефон ${index + 1}
        <input data-guarantor-phone type="tel" value="${escapeHtml(phone)}" placeholder="+7..." />
      </label>
    `,
    )
    .join("");
}

function renderClientPhoneInputs(phones = []) {
  const wrap = $("clientCardPhonesWrap");
  if (!wrap) return;
  const list = phones.length ? phones : [""];
  wrap.innerHTML = list
    .map(
      (phone, index) => `
      <label>Телефон ${index + 1}
        <input data-client-phone type="tel" value="${escapeHtml(phone)}" placeholder="+7..." />
      </label>
    `,
    )
    .join("");
}

async function openClientCard(id) {
  try {
    const profile = await api(`/api/clients/${id}`, { loading: "Карточка клиента…" });
    state.selectedClientId = id;
    state.clientProfile = profile;
    renderClientCardModal();
    $("clientCardModal")?.classList.remove("hidden");
  } catch (error) {
    showToast(error.message, "danger");
  }
}

function isPlaceholderClientEmail(email) {
  const value = String(email || "").trim().toLowerCase();
  return !value || value.endsWith("@local") || (value.startsWith("client-") && value.includes("@local"));
}

function fillClientCardForm(client, phones = [], profile = null) {
  $("clientCardId").value = client.id;
  $("clientCardFirstName").value = client.first_name || "";
  $("clientCardLastName").value = client.last_name || "";
  $("clientCardEmail").value = isPlaceholderClientEmail(client.email) ? "" : client.email || "";
  $("clientCardPassport").value = client.passport || "";
  $("clientCardPassportIssuedBy").value = client.passport_issued_by || "";
  $("clientCardPassportIssueDate").value = client.passport_issue_date || "";
  $("clientCardRegistrationAddress").value = client.registration_address || "";
  $("clientCardAddress").value = client.address || "";
  $("clientCardNotes").value = client.notes || "";
  const notesEl = $("clientCardSellerNotes");
  if (notesEl) notesEl.value = profile?.seller_notes || client.seller_notes || "";
  $("clientWallClientId").value = client.id;
  renderClientPhoneInputs(phones);
}

function renderClientCardModal() {
  const profile = state.clientProfile;
  if (!profile?.user) return;
  const client = profile.user;
  const phones = profile.phones?.length ? profile.phones : client.phones?.length ? client.phones : client.phone ? [client.phone] : [];
  $("clientCardTitle").textContent = `${client.first_name || ""} ${client.last_name || ""}`.trim() || "Карточка клиента";
  const pending = profile.pending_change;
  const pendingBox = $("clientCardPending");
  if (pendingBox) {
    if (pending?.status === "pending") {
      pendingBox.classList.remove("hidden");
      pendingBox.innerHTML = `<strong>На проверке</strong><p class="muted">Паспорт, прописка и телефоны будут обновлены после подтверждения командой.</p>`;
    } else {
      pendingBox.classList.add("hidden");
      pendingBox.innerHTML = "";
    }
  }
  const avg = profile.avg_rating ?? 0;
  const count = profile.review_count ?? 0;
  const shareInput = $("clientShareUrl");
  if (shareInput) {
    shareInput.value = profile.share_url || "";
    shareInput.placeholder = profile.share_url ? "" : "Ссылка создаётся…";
  }
  $("clientCardSummary").innerHTML = `
    ${clientScopeLabel(profile.scope, profile.global_status)}
    <span class="star-rating">${formatStarRating(Math.round(avg))}</span>
    <span class="muted">Средняя ${avg.toFixed(1)} · отзывов ${count}</span>
    <span class="muted">${escapeHtml(formatClientEmail(client.email))}</span>
  `;
  const scopeHint = $("clientCardScopeHint");
  if (scopeHint) {
    if (profile.scope === "private") {
      scopeHint.textContent = "Личный клиент: отзывы на стене видите вы; другие продавцы не видят карточку в поиске.";
    } else if (profile.global_status === "rejected") {
      scopeHint.textContent = "Заявка в общую базу отклонена — клиент остаётся только в вашей базе, договоры и отзывы доступны вам.";
    } else if (profile.global_status === "pending") {
      scopeHint.textContent = "Клиент на проверке для общей базы. До одобрения отзывы видите только вы; договоры оформлять можно.";
    } else {
      scopeHint.textContent = "Клиент в общей базе — отзывы и оценки видят все продавцы.";
    }
  }
  const copyShare = () => {
    const url = $("clientShareUrl")?.value || profile.share_url;
    if (!url) {
      showToast("Ссылка ещё не готова — нажмите «Обновить»", "warning");
      return;
    }
    copyText(url);
  };
  const copyBtn = $("copyClientShareBtn");
  if (copyBtn) copyBtn.onclick = copyShare;
  const refreshBtn = $("clientCardShareRefreshBtn");
  if (refreshBtn) {
    refreshBtn.onclick = async () => {
      try {
        const data = await api(`/api/clients/${client.id}/share-link`, { method: "POST" });
        if ($("clientShareUrl")) $("clientShareUrl").value = data.url || "";
        showToast("Ссылка обновлена", "success");
      } catch (error) {
        showToast(error.message, "danger");
      }
    };
  }
  fillClientCardForm(client, phones, profile);
  const wall = $("clientCardWall");
  if (wall) {
    const reviews = profile.reviews || [];
    wall.className = reviews.length ? "client-wall list" : "client-wall list empty";
    wall.innerHTML = reviews.length
      ? reviews
          .map(
            (review) => `
          <div class="item">
            <div class="item-row">
              <strong>${escapeHtml(review.seller_name || "Продавец")}</strong>
              <span class="star-rating">${formatStarRating(review.rating)}</span>
            </div>
            <p class="muted">${escapeHtml(review.merchant_name || "")} · ${formatDateTime(review.created_at)}</p>
            <p>${escapeHtml(review.text || "Без комментария")}</p>
          </div>
        `,
          )
          .join("")
      : "Пока нет отзывов на стене.";
  }
  const form = $("clientCardEditForm");
  if (form) {
    const locked = !profile.can_edit || (state.subscription?.applies && !subscriptionActive());
    form.querySelectorAll("input, textarea, button[type=submit]").forEach((el) => {
      el.disabled = locked;
    });
    $("addClientPhoneBtn")?.toggleAttribute("disabled", locked);
  }
  const wallLocked = state.subscription?.applies && !subscriptionActive();
  $("clientWallReviewForm")?.querySelectorAll("input, textarea, button[type=submit]").forEach((el) => {
    el.disabled = wallLocked;
  });
  setStarRatingPickersDisabled($("clientWallReviewForm"), wallLocked);
}

function renderClientDataModeration() {
  const wrap = $("clientDataModeration");
  if (!wrap) return;
  const changes = state.clientDataChanges || [];
  const users = state.platformUsers || [];
  const userName = (id) => {
    const user = users.find((item) => item.id === id);
    return user ? `${user.first_name || ""} ${user.last_name || ""}`.trim() || user.email : shortId(id);
  };
  wrap.className = changes.length ? "list" : "list empty";
  wrap.innerHTML = changes.length
    ? changes
        .map((change) => {
          const client = users.find((item) => item.id === change.client_id);
          const clientLabel = client
            ? `${client.first_name || ""} ${client.last_name || ""}`.trim() || client.email
            : shortId(change.client_id);
          return `
          <div class="item" data-change-id="${change.id}">
            <strong>${escapeHtml(clientLabel)}</strong>
            <p class="muted">Заявка от ${escapeHtml(userName(change.requested_by))} · ${formatDateTime(change.created_at)}</p>
            <p>Телефоны: ${escapeHtml((change.phones || []).join(", ") || "—")}</p>
            <p>Паспорт: ${escapeHtml(change.passport || "—")}</p>
            <p>Прописка: ${escapeHtml(change.registration_address || "—")}</p>
            <div class="item-actions" style="margin-top:8px;display:flex;gap:8px;flex-wrap:wrap">
              <button type="button" class="primary" data-approve-change="${change.id}">Подтвердить</button>
              <button type="button" class="secondary" data-reject-change="${change.id}">Отклонить</button>
            </div>
          </div>
        `;
        })
        .join("")
    : "Нет заявок на проверку.";
  wrap.querySelectorAll("[data-approve-change]").forEach((button) => {
    button.addEventListener("click", () => moderateClientChange(button.dataset.approveChange, "approve"));
  });
  wrap.querySelectorAll("[data-reject-change]").forEach((button) => {
    button.addEventListener("click", () => moderateClientChange(button.dataset.rejectChange, "reject"));
  });
}

function clientScopeLabel(scope, globalStatus) {
  if (scope === "private") return '<span class="pill scope-pill private">Личный</span>';
  if (globalStatus === "pending" || scope === "global_pending") {
    return '<span class="pill scope-pill pending">На проверке</span>';
  }
  if (globalStatus === "rejected") return '<span class="pill scope-pill private">Только у вас</span>';
  return '<span class="pill scope-pill global">Общая база</span>';
}

function renderSimilarClientsBlock(clientId, similar) {
  if (!similar?.length) {
    return '<p class="muted">Похожих записей в базе не найдено.</p>';
  }
  const rows = similar
    .map((hit) => {
      const c = hit.client || {};
      const name = `${c.first_name || ""} ${c.last_name || ""}`.trim() || c.email || c.id;
      return `
        <label class="similar-client-option">
          <input type="radio" name="merge_${clientId}" value="${escapeHtml(c.id)}" />
          <span>
            <strong>${escapeHtml(name)}</strong>
            <span class="muted">${escapeHtml((hit.reasons || []).join(", "))}</span><br />
            <span class="muted">${escapeHtml(c.phone || "")} · паспорт ${escapeHtml(c.passport || "—")}</span>
          </span>
        </label>`;
    })
    .join("");
  return `
    <p class="muted"><strong>Похожие клиенты в базе</strong> — можно объединить с существующей записью:</p>
    <div class="similar-clients-list">${rows}</div>
    <label class="similar-client-option">
      <input type="radio" name="merge_${clientId}" value="" checked />
      <span>Не объединять — оставить новую заявку отдельно</span>
    </label>
    <fieldset class="prefer-data-fieldset">
      <legend class="muted">Какие данные сохранить при объединении</legend>
      <label class="scope-option"><input type="radio" name="prefer_${clientId}" value="application" checked /> Из заявки</label>
      <label class="scope-option"><input type="radio" name="prefer_${clientId}" value="existing" /> Из существующей карточки</label>
    </fieldset>`;
}

const GLOBAL_CLIENT_PAGE_SIZE = 3;

function filterGlobalClients(rows, query) {
  if (!query) return rows;
  const q = query.toLowerCase();
  return rows.filter(({ client }) => {
    if (!client) return false;
    const name = `${client.first_name || ""} ${client.last_name || ""}`.toLowerCase();
    return (
      name.includes(q) ||
      (client.email || "").toLowerCase().includes(q) ||
      (client.phone || "").includes(q) ||
      (client.passport || "").includes(q)
    );
  });
}

function renderGlobalClientModeration() {
  const wrap = $("globalClientModeration");
  const paginationEl = $("globalClientPagination");
  if (!wrap) return;

  const allRows = state.globalClientPending || [];
  const query = ($("globalClientSearch")?.value || "").trim();
  const filtered = filterGlobalClients(allRows, query);

  const totalPages = Math.max(1, Math.ceil(filtered.length / GLOBAL_CLIENT_PAGE_SIZE));
  if (state.globalClientPage >= totalPages) state.globalClientPage = Math.max(0, totalPages - 1);
  const page = state.globalClientPage;
  const pageRows = filtered.slice(page * GLOBAL_CLIENT_PAGE_SIZE, (page + 1) * GLOBAL_CLIENT_PAGE_SIZE);

  wrap.className = pageRows.length ? "list" : "list empty";
  wrap.innerHTML = pageRows.length
    ? pageRows
        .map(({ verification, client, similar_clients: similar }) => {
          const name = `${client?.first_name || ""} ${client?.last_name || ""}`.trim() || client?.email;
          const cid = client?.id || "";
          return `
          <div class="item global-client-review" data-global-client="${cid}">
            <strong>${escapeHtml(name)}</strong>
            <p class="muted">${escapeHtml(client?.phone || "")} · ${escapeHtml(client?.passport || "")}</p>
            <p class="muted">${escapeHtml(client?.registration_address || client?.address || "")}</p>
            <p class="muted">Заявка ${formatDateTime(verification?.submitted_at)}</p>
            ${renderSimilarClientsBlock(cid, similar)}
            <div class="item-actions global-client-actions">
              <button type="button" class="primary" data-verify-global="${cid}" data-action="approve">В общую базу</button>
              <button type="button" class="secondary" data-verify-global="${cid}" data-action="reject">Только у продавца</button>
            </div>
          </div>`;
        })
        .join("")
    : query
      ? "Ничего не найдено."
      : "Нет заявок в общую базу.";

  // pagination
  if (paginationEl) {
    if (filtered.length > GLOBAL_CLIENT_PAGE_SIZE) {
      paginationEl.classList.remove("hidden");
      const from = page * GLOBAL_CLIENT_PAGE_SIZE + 1;
      const to = Math.min((page + 1) * GLOBAL_CLIENT_PAGE_SIZE, filtered.length);
      paginationEl.innerHTML = `
        <button type="button" class="secondary" id="gcPrev" ${page === 0 ? "disabled" : ""}>‹</button>
        <span class="pagination-info">${from}–${to} из ${filtered.length}</span>
        <button type="button" class="secondary" id="gcNext" ${page >= totalPages - 1 ? "disabled" : ""}>›</button>`;
      paginationEl.querySelector("#gcPrev")?.addEventListener("click", () => {
        if (state.globalClientPage > 0) { state.globalClientPage--; renderGlobalClientModeration(); }
      });
      paginationEl.querySelector("#gcNext")?.addEventListener("click", () => {
        if (state.globalClientPage < totalPages - 1) { state.globalClientPage++; renderGlobalClientModeration(); }
      });
    } else {
      paginationEl.classList.add("hidden");
      paginationEl.innerHTML = "";
    }
  }

  wrap.querySelectorAll("[data-verify-global]").forEach((button) => {
    button.addEventListener("click", async () => {
      const clientId = button.dataset.verifyGlobal;
      const action = button.dataset.action;
      const card = wrap.querySelector(`[data-global-client="${clientId}"]`);
      const mergeInto = card?.querySelector(`input[name="merge_${clientId}"]:checked`)?.value || "";
      const prefer = card?.querySelector(`input[name="prefer_${clientId}"]:checked`)?.value || "application";
      try {
        const note = action === "reject" ? window.prompt("Причина (необязательно)") || "" : "";
        if (action === "approve" && mergeInto) {
          const similar = (state.globalClientPending || []).find((r) => r.client?.id === clientId)?.similar_clients || [];
          const target = similar.find((h) => h.client?.id === mergeInto)?.client;
          const targetName = target ? `${target.first_name || ""} ${target.last_name || ""}`.trim() : mergeInto;
          if (!window.confirm(`Объединить заявку с «${targetName}» и добавить в общую базу?`)) return;
        }
        await api(`/api/admin/global-clients/${clientId}?action=${action}`, {
          method: "POST",
          body: JSON.stringify({ note, merge_into_client_id: mergeInto, prefer_data_from: prefer }),
        });
        showToast(
          action === "approve"
            ? mergeInto ? "Клиенты объединены и добавлены в общую базу" : "Клиент в общей базе"
            : "Клиент остаётся только у продавца",
          "success",
        );
        await refreshAdminData();
      } catch (error) {
        showToast(error.message, "danger");
      }
    });
  });
}

async function fetchPublic(path) {
  const response = await fetch(path);
  const text = await response.text();
  const data = text ? JSON.parse(text) : null;
  if (!response.ok) {
    throw new Error(data?.message || data?.error || `HTTP ${response.status}`);
  }
  return data;
}

async function renderPublicInstallmentView(token) {
  document.body.classList.add("public-mode");
  $("authGate")?.classList.add("hidden");
  $("emailGate")?.classList.add("hidden");
  $("appContent")?.classList.remove("hidden");
  document.querySelectorAll(".page").forEach((section) => {
    section.classList.toggle("active", section.id === "page-publicView");
  });
  beginLoading("Загрузка…");
  try {
    const data = await fetchPublic(`/api/public/installments/${encodeURIComponent(token)}`);
    const merchant = data.merchant?.name || "Продавец";
    $("publicViewTitle").textContent = merchant;
    const hintEl = $("publicViewHint");
    if (hintEl) {
      hintEl.textContent = data.register_hint || "";
      hintEl.classList.toggle("hidden", !data.register_hint);
    }
    const apiSummary = data.summary || {};
    const contracts = data.contracts || [];
    const portalSummary = computeBuyerPortalSummary(contracts);
    $("publicViewSummary").innerHTML = renderBuyerPortalSummaryHTML({
      ...portalSummary,
      contractsCount: apiSummary.contracts_count ?? portalSummary.contractsCount,
      totalPaid: apiSummary.total_paid ?? portalSummary.totalPaid,
      totalRemaining: apiSummary.total_remaining ?? portalSummary.totalRemaining,
    }).replace('<h2 class="buyer-section-title">Ваши рассрочки</h2>', "");
    const publicAlerts = renderBuyerOverdueAlertsHTML(
      contracts.map((row) => ({ ...row, merchant: data.merchant, yookassa_enabled: false })),
    );
    const contractsHtml = contracts.length
      ? contracts
          .map((row) =>
            renderBuyerContractCardHTML(
              { ...row, merchant: data.merchant, yookassa_enabled: false },
              { allowPay: false },
            ),
          )
          .join("")
      : '<div class="empty">Нет договоров у этого продавца.</div>';
    $("publicViewContracts").innerHTML = (publicAlerts ? `<div class="buyer-portal-alerts">${publicAlerts}</div>` : "") + contractsHtml;
  } catch (error) {
    $("publicViewContracts").innerHTML = `<div class="empty">${escapeHtml(error.message)}</div>`;
  } finally {
    endLoading();
  }
}

async function moderateClientChange(changeId, action) {
  try {
    const note = action === "reject" ? window.prompt("Причина отклонения (необязательно)") || "" : "";
    await api(`/api/admin/client-data-changes/${changeId}?action=${action}`, {
      method: "POST",
      body: JSON.stringify({ note }),
    });
    showToast(action === "approve" ? "Данные клиента применены" : "Заявка отклонена", "success");
    await refreshAdminData();
  } catch (error) {
    showToast(error.message, "danger");
  }
}

function contractReview(contractId) {
  return (state.clientReviews || []).find((review) => review.contract_id === contractId);
}

function roleLabel(role) {
  const map = { admin: "Админ", seller: "Продавец", buyer: "Покупатель" };
  return map[role] || role || "-";
}

function randomPassword(length = 12) {
  const chars = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  let out = "";
  for (let i = 0; i < length; i += 1) {
    out += chars[Math.floor(Math.random() * chars.length)];
  }
  return out;
}

function userDeleteBlockReason(user) {
  if (!user) return "пользователь не найден";
  if (user.deletable === true) return "";
  if (user.delete_block_reason) return String(user.delete_block_reason);
  if (user.deletable === false) return "удаление недоступно";
  return "";
}

function platformUsersSearchHaystack(user) {
  return [
    user.email,
    user.pending_email,
    user.first_name,
    user.last_name,
    user.role,
    user.id,
  ]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();
}

function filterPlatformUsersForAccounts(users, query) {
  const q = String(query || "").trim().toLowerCase();
  if (!q) return users;
  return users.filter((user) => platformUsersSearchHaystack(user).includes(q));
}

const PLATFORM_FEATURE_LABELS = {
  registration_open: { label: "Открытая регистрация", hint: "Новые пользователи могут создавать аккаунты самостоятельно" },
  oauth_enabled: { label: "Вход через OAuth (Google / VK / Telegram)", hint: "Кнопки OAuth на странице входа" },
  scoring_enabled: { label: "Скоринг", hint: "Раздел скоринга клиентов в меню" },
  investors_enabled: { label: "Инвесторы", hint: "Раздел инвесторов в меню" },
  excel_enabled: { label: "Excel-экспорт", hint: "Раздел экспорта в Excel в меню" },
  cash_enabled: { label: "Касса", hint: "Вкладка «Касса» в разделе Учёт" },
  cards_enabled: { label: "Учёт карт", hint: "Вкладка «Карты» в разделе Учёт" },
  deals_enabled: { label: "Маржа по сделкам", hint: "Вкладка «Маржа» в разделе Учёт" },
};

async function renderPlatformFeatures() {
  const wrap = $("platformFeaturesList");
  if (!wrap || !isAdminUser()) return;
  try {
    const features = await api("/api/admin/features");
    state.platformFeatures = features;
    const keys = Object.keys(PLATFORM_FEATURE_LABELS);
    wrap.innerHTML = keys.map((key) => {
      const meta = PLATFORM_FEATURE_LABELS[key];
      const checked = features[key] ? "checked" : "";
      return `
        <div class="item">
          <div class="item-row">
            <div>
              <strong>${escapeHtml(meta.label)}</strong>
              <p class="muted" style="margin:2px 0 0;font-size:13px">${escapeHtml(meta.hint)}</p>
            </div>
            <label class="toggle-switch">
              <input type="checkbox" data-feature="${key}" ${checked} />
              <span class="toggle-track"><span class="toggle-thumb"></span></span>
            </label>
          </div>
        </div>
      `;
    }).join("");
    wrap.querySelectorAll("[data-feature]").forEach((input) => {
      input.addEventListener("change", async () => {
        const updated = {};
        keys.forEach((k) => {
          const el = wrap.querySelector(`[data-feature="${k}"]`);
          updated[k] = el ? el.checked : Boolean(features[k]);
        });
        try {
          const result = await api("/api/admin/features", {
            method: "PATCH",
            body: JSON.stringify(updated),
          });
          state.platformFeatures = result;
          showToast("Настройки платформы сохранены", "success");
        } catch (err) {
          showToast(err.message, "danger");
          // revert checkbox
          input.checked = !input.checked;
        }
      });
    });
  } catch (err) {
    wrap.innerHTML = `<div class="empty">Не удалось загрузить настройки: ${escapeHtml(err.message)}</div>`;
  }
}

function renderAccounts() {
  const wrap = $("accountsTable");
  const hint = $("accountsListHint");
  if (!wrap) return;
  const selfId = state.user?.id;
  const allUsers = state.platformUsers || [];
  const searchQuery = ($("accountsSearch")?.value || "").trim();
  const filtered = filterPlatformUsersForAccounts(allUsers, searchQuery);
  const searching = searchQuery.length > 0;
  const visibleUsers = searching
    ? filtered.slice(0, PLATFORM_ACCOUNTS_SEARCH_MAX)
    : filtered.slice(0, PLATFORM_ACCOUNTS_VISIBLE);
  if (hint) {
    if (!allUsers.length) {
      hint.textContent = "";
    } else if (searching) {
      const more = filtered.length - visibleUsers.length;
      hint.textContent =
        filtered.length === 0
          ? "Никого не найдено. Измените запрос."
          : more > 0
            ? `Найдено: ${filtered.length}. Показаны первые ${visibleUsers.length}.`
            : `Найдено: ${filtered.length}.`;
    } else {
      const hidden = Math.max(0, allUsers.length - PLATFORM_ACCOUNTS_VISIBLE);
      hint.textContent =
        hidden > 0
          ? `Показаны ${visibleUsers.length} из ${allUsers.length}. Остальных найдите через поиск выше.`
          : `Всего: ${allUsers.length}.`;
    }
  }
  const rows = visibleUsers.map(
    (user) => {
      const block = userDeleteBlockReason(user);
      const isSelf = user.id === selfId;
      const statusPill = user.deactivated
        ? '<span class="pill warning">деактивирован</span>'
        : '<span class="pill success">активен</span>';
      const invitePill = user.invite_pending ? '<span class="pill info">ожидает активации</span>' : '';
      const subFreePill = user.subscription_free ? '<span class="pill purple">бесплатный доступ</span>' : '';
      let deletionPill = '';
      if (user.deletion_scheduled_at) {
        const daysLeft = Math.ceil((new Date(user.deletion_scheduled_at) - Date.now()) / 86400000);
        deletionPill = `<span class="pill danger">удаление через ${daysLeft} д.</span>`;
      }
      return `
    <div class="item" data-account-id="${user.id}">
      <strong>${escapeHtml(user.first_name || "")} ${escapeHtml(user.last_name || "")}</strong>
      <div class="muted">${escapeHtml(user.email || user.pending_email || "—")} · ${roleLabel(user.role)}</div>
      <div style="display:flex;flex-wrap:wrap;gap:4px;margin-top:4px">
        ${user.email_verified ? '<span class="pill success">email подтверждён</span>' : '<span class="pill warning">email не подтверждён</span>'}
        ${statusPill}${invitePill}${subFreePill}${deletionPill}
      </div>
      ${block ? `<p class="muted account-delete-hint">Удаление: ${escapeHtml(block)}</p>` : ""}
      <div class="item-actions" style="margin-top:8px;display:flex;gap:8px;flex-wrap:wrap">
        <select data-account-role="${user.id}" class="secondary" ${user.deactivated ? "disabled" : ""}>
          <option value="seller" ${user.role === "seller" ? "selected" : ""}>Продавец</option>
          <option value="buyer" ${user.role === "buyer" ? "selected" : ""}>Покупатель</option>
          <option value="admin" ${user.role === "admin" ? "selected" : ""}>Админ</option>
        </select>
        <button type="button" class="secondary" data-account-save="${user.id}">Сохранить роль</button>
        ${
          user.deactivated
            ? `<button type="button" class="secondary" data-account-activate="${user.id}">Активировать</button>`
            : `<button type="button" class="secondary" data-account-deactivate="${user.id}" ${isSelf ? "disabled title=\"Используйте настройки аккаунта\"" : ""}>Деактивировать</button>`
        }
        <button type="button" class="secondary" data-account-resend-invite="${user.id}" title="Перевыпустить ссылку активации и отправить письмо">Пригласить повторно</button>
        <button type="button" class="secondary" data-account-toggle-subfree="${user.id}" title="${user.subscription_free ? "Включить требование подписки" : "Дать бесплатный доступ"}">
          ${user.subscription_free ? "Включить подписку" : "Бесплатный доступ"}
        </button>
        ${user.deletion_scheduled_at
          ? `<button type="button" class="secondary" data-account-cancel-deletion="${user.id}">Отменить удаление</button>`
          : `<button type="button" class="secondary" data-account-schedule-deletion="${user.id}" ${isSelf ? "disabled" : ""}>Запланировать удаление</button>`
        }
        <button type="button" class="danger${block ? " account-delete-blocked" : ""}" data-account-delete="${user.id}" title="${
          isSelf ? "Нельзя удалить себя здесь" : block ? `Нельзя удалить: ${escapeHtml(block)}` : "Удалить аккаунт навсегда"
        }">Удалить</button>
      </div>
      <div class="item-actions account-email-row" style="margin-top:8px;display:flex;gap:8px;flex-wrap:wrap;align-items:flex-end">
        <label style="flex:1;min-width:220px;margin:0">
          <span class="muted" style="font-size:12px">Email (вручную)</span>
          <input type="email" data-account-email="${user.id}" value="${escapeHtml(user.email || "")}" placeholder="новый@email.com" autocomplete="off" />
        </label>
        <button type="button" class="primary" data-account-save-email="${user.id}">Сохранить email</button>
      </div>
      <div class="item-actions account-password-row" style="margin-top:8px;display:flex;gap:8px;flex-wrap:wrap;align-items:flex-end">
        <label style="flex:1;min-width:180px;margin:0">
          <span class="muted" style="font-size:12px">Новый пароль</span>
          <span class="password-field">
            <input type="password" data-account-password="${user.id}" placeholder="минимум 6 символов" minlength="6" autocomplete="new-password" />
          </span>
        </label>
        <button type="button" class="secondary" data-account-gen-pass="${user.id}">Сгенерировать</button>
        <button type="button" class="primary" data-account-reset-pass="${user.id}">Сбросить пароль</button>
      </div>
    </div>
`;
    },
  );
  wrap.className = rows.length ? "list" : "list empty";
  wrap.innerHTML = rows.length
    ? rows.join("")
    : searching
      ? "Никого не найдено. Попробуйте другой email, имя или id."
      : "Нет пользователей платформы (карточки client-*@local сюда не входят).";
  wrap.querySelectorAll("[data-account-save]").forEach((button) => {
    button.addEventListener("click", async () => {
      const id = button.dataset.accountSave;
      const role = wrap.querySelector(`[data-account-role="${id}"]`)?.value;
      try {
        await api(`/api/users/${id}`, {
          method: "PATCH",
          body: JSON.stringify({ role }),
        });
        showToast("Роль обновлена", "success");
        await refreshAdminData();
      } catch (error) {
        showToast(error.message, "danger");
      }
    });
  });
  wrap.querySelectorAll("[data-account-save-email]").forEach((button) => {
    button.addEventListener("click", async () => {
      const id = button.dataset.accountSaveEmail;
      const input = wrap.querySelector(`[data-account-email="${id}"]`);
      const email = String(input?.value || "").trim();
      if (!email) {
        showToast("Укажите email", "warning");
        return;
      }
      const account = (state.platformUsers || []).find((entry) => entry.id === id);
      const label = account?.email || id;
      if (!window.confirm(`Сменить email для ${label} на ${email}? Почта будет сразу помечена как подтверждённая.`)) {
        return;
      }
      try {
        beginLoading("Сохранение email…");
        await api(`/api/users/${id}`, {
          method: "PATCH",
          body: JSON.stringify({ email }),
        });
        showToast("Email обновлён", "success");
        await refreshAdminData();
      } catch (error) {
        showToast(translateApiError(error.message), "danger");
      } finally {
        endLoading();
      }
    });
  });
  wrap.querySelectorAll("[data-account-gen-pass]").forEach((button) => {
    button.addEventListener("click", () => {
      const id = button.dataset.accountGenPass;
      const input = wrap.querySelector(`[data-account-password="${id}"]`);
      if (!input) return;
      const generated = randomPassword();
      input.type = "text";
      input.value = generated;
      showToast("Пароль сгенерирован — нажмите «Сбросить пароль»", "neutral", 6000);
    });
  });
  wrap.querySelectorAll("[data-account-reset-pass]").forEach((button) => {
    button.addEventListener("click", async () => {
      const id = button.dataset.accountResetPass;
      const input = wrap.querySelector(`[data-account-password="${id}"]`);
      const password = String(input?.value || "").trim();
      if (password.length < 6) {
        showToast("Введите новый пароль (не короче 6 символов)", "warning");
        return;
      }
      const user = (state.platformUsers || []).find((entry) => entry.id === id);
      const label = user?.email || user?.id || "пользователя";
      if (!window.confirm(`Установить новый пароль для ${label}?`)) return;
      try {
        await api(`/api/users/${id}`, {
          method: "PATCH",
          body: JSON.stringify({ password }),
        });
        if (input) {
          input.value = "";
          input.type = "password";
        }
        showToast(`Пароль для ${label} обновлён. Передайте его пользователю.`, "success", 10000);
      } catch (error) {
        showToast(error.message, "danger");
      }
    });
  });
  wrap.querySelectorAll("[data-account-deactivate]").forEach((button) => {
    button.addEventListener("click", () => patchAccountActive(button.dataset.accountDeactivate, true));
  });
  wrap.querySelectorAll("[data-account-activate]").forEach((button) => {
    button.addEventListener("click", () => patchAccountActive(button.dataset.accountActivate, false));
  });
  wrap.querySelectorAll("[data-account-resend-invite]").forEach((button) => {
    button.addEventListener("click", () => adminResendInvite(button.dataset.accountResendInvite));
  });
  wrap.querySelectorAll("[data-account-toggle-subfree]").forEach((button) => {
    button.addEventListener("click", () => adminToggleSubscriptionFree(button.dataset.accountToggleSubfree));
  });
  wrap.querySelectorAll("[data-account-schedule-deletion]").forEach((button) => {
    button.addEventListener("click", () => adminScheduleDeletion(button.dataset.accountScheduleDeletion));
  });
  wrap.querySelectorAll("[data-account-cancel-deletion]").forEach((button) => {
    button.addEventListener("click", () => adminCancelDeletion(button.dataset.accountCancelDeletion));
  });
  wrap.querySelectorAll("[data-account-delete]").forEach((button) => {
    button.addEventListener("click", () => adminDeleteAccount(button.dataset.accountDelete));
  });
}

async function adminResendInvite(userId) {
  const u = (state.platformUsers || []).find((x) => x.id === userId);
  const label = u?.email || u?.pending_email || userId;
  if (!window.confirm(`Отправить новую ссылку активации на ${label}?`)) return;
  try {
    const res = await api(`/api/users/${userId}/resend-invite`, { method: "POST", body: "{}" });
    showToast(`Приглашение отправлено на ${res.email || label}`, "success", 8000);
    await refreshAdminData();
  } catch (error) {
    showToast(error.message, "danger", 8000);
  }
}

async function adminToggleSubscriptionFree(userId) {
  const user = (state.platformUsers || []).find((u) => u.id === userId);
  const next = !user?.subscription_free;
  try {
    await api(`/api/users/${userId}`, {
      method: "PATCH",
      body: JSON.stringify({ subscription_free: next }),
    });
    showToast(next ? "Бесплатный доступ включён" : "Подписка снова требуется", "success");
    await refreshAdminData();
  } catch (error) {
    showToast(error.message, "danger");
  }
}

async function adminScheduleDeletion(userId) {
  const user = (state.platformUsers || []).find((u) => u.id === userId);
  const label = user?.email || userId;
  const input = window.prompt(
    `Через сколько дней удалить аккаунт ${label}?\nПо умолчанию: 30 дней.\n(Данные будут уничтожены без возможности восстановления.)`,
    "30"
  );
  if (input === null) return;
  const days = Math.max(1, parseInt(input, 10) || 30);
  try {
    await api(`/api/users/${userId}`, {
      method: "PATCH",
      body: JSON.stringify({ schedule_deletion_days: days }),
    });
    showToast(`Аккаунт будет удалён через ${days} дней`, "success");
    await refreshAdminData();
  } catch (error) {
    showToast(error.message, "danger");
  }
}

async function adminCancelDeletion(userId) {
  const user = (state.platformUsers || []).find((u) => u.id === userId);
  if (!window.confirm(`Отменить запланированное удаление аккаунта ${user?.email || userId}?`)) return;
  try {
    await api(`/api/users/${userId}`, {
      method: "PATCH",
      body: JSON.stringify({ schedule_deletion_days: 0 }),
    });
    showToast("Удаление отменено", "success");
    await refreshAdminData();
  } catch (error) {
    showToast(error.message, "danger");
  }
}

async function patchAccountActive(userId, deactivate) {
  const user = (state.platformUsers || []).find((entry) => entry.id === userId);
  const label = user?.email || userId;
  const verb = deactivate ? "деактивировать" : "активировать";
  if (!window.confirm(`${deactivate ? "Деактивировать" : "Активировать"} аккаунт ${label}?`)) return;
  try {
    beginLoading(deactivate ? "Деактивация…" : "Активация…");
    await api(`/api/users/${userId}`, {
      method: "PATCH",
      body: JSON.stringify({ deactivated: deactivate }),
    });
    showToast(deactivate ? "Аккаунт деактивирован" : "Аккаунт активирован", "success");
    await refreshAdminData();
  } catch (error) {
    showToast(error.message, "danger", 8000);
  } finally {
    endLoading();
  }
}

async function adminDeleteAccount(userId) {
  if (userId === state.user?.id) {
    showToast("Свой аккаунт удаляйте в настройках", "warning");
    return;
  }
  const user = (state.platformUsers || []).find((entry) => entry.id === userId);
  const block = userDeleteBlockReason(user);
  if (block) {
    showToast(`Нельзя удалить: ${block}`, "warning", 8000);
    return;
  }
  const label = user?.email || userId;
  if (!window.confirm(`Удалить аккаунт ${label} безвозвратно? Все данные магазина без договоров будут стёрты.`)) return;
  try {
    beginLoading("Удаление…");
    await api(`/api/users/${userId}`, { method: "DELETE" });
    showToast("Аккаунт удалён", "success");
    await refreshAdminData();
  } catch (error) {
    showToast(error.message, "danger", 8000);
  } finally {
    endLoading();
  }
}

function bindAccountsSearch() {
  const input = $("accountsSearch");
  if (!input || input.dataset.bound === "1") return;
  input.dataset.bound = "1";
  let timer;
  input.addEventListener("input", () => {
    clearTimeout(timer);
    timer = setTimeout(() => renderAccounts(), 200);
  });
}

function bindGlobalClientSearch() {
  const input = $("globalClientSearch");
  if (!input || input.dataset.bound === "1") return;
  input.dataset.bound = "1";
  let timer;
  input.addEventListener("input", () => {
    clearTimeout(timer);
    state.globalClientPage = 0;
    timer = setTimeout(() => renderGlobalClientModeration(), 150);
  });
}

function bindCreateAccountForm() {
  const form = $("createAccountForm");
  const storeWrap = $("createAccountStoreWrap");
  const pwWrap = $("createAccountPasswordWrap");
  if (!form) return;
  const roleSelect = form.querySelector('[name="role"]');
  const inviteCheck = $("createSendInvite");
  const pwInput = form.querySelector('[name="password"]');

  const syncStore = () => {
    const seller = roleSelect?.value === "seller";
    storeWrap?.classList.toggle("hidden", !seller);
  };
  const syncInvite = () => {
    const useInvite = inviteCheck?.checked;
    if (pwWrap) pwWrap.classList.toggle("hidden", useInvite);
    if (pwInput) pwInput.required = !useInvite;
  };
  roleSelect?.addEventListener("change", syncStore);
  inviteCheck?.addEventListener("change", syncInvite);
  syncStore();
  syncInvite();

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    const sendInvite = inviteCheck?.checked || false;
    const subscriptionFree = form.querySelector('[name="subscription_free"]')?.checked || false;
    try {
      await api("/api/users", {
        method: "POST",
        body: JSON.stringify({
          email: data.email,
          password: sendInvite ? "" : data.password,
          role: data.role,
          first_name: data.first_name,
          last_name: data.last_name,
          phone: data.phone,
          store_name: data.store_name,
          send_invite: sendInvite,
          subscription_free: subscriptionFree,
        }),
      });
      form.reset();
      syncStore();
      syncInvite();
      showToast(sendInvite ? "Аккаунт создан, приглашение отправлено" : "Аккаунт создан", "success");
      await refreshAdminData();
    } catch (error) {
      showToast(error.message, "danger");
    }
  });
}

function clientsForListView() {
  return state.clientsListPage ?? state.clients;
}

async function loadClientsPage(page = 1) {
  if (!isSellerUser() || !platformReady()) return;
  const limit = state.clientsPagination?.limit || 50;
  const data = await api(`/api/clients?paginated=1&page=${page}&limit=${limit}`);
  if (data && Array.isArray(data.items)) {
    state.clientsListPage = mergeClientsIntoState(data.items);
    state.clientsPagination = {
      page: data.page || page,
      limit: data.limit || limit,
      total: data.total || 0,
    };
  } else if (Array.isArray(data)) {
    state.clientsListPage = mergeClientsIntoState(data);
    state.clientsPagination = { page: 1, limit: data.length, total: data.length };
  }
  renderUsers();
  renderClientsPagination();
}

function renderClientsPagination() {
  const box = $("clientsPagination");
  const p = state.clientsPagination;
  if (!box || !state.clientsListPage || !p?.total) {
    box?.classList.add("hidden");
    return;
  }
  const pages = Math.max(1, Math.ceil(p.total / p.limit));
  box.classList.remove("hidden");
  $("clientsPageInfo").textContent = `Стр. ${p.page} из ${pages} · всего ${p.total}`;
  const prev = $("clientsPrevPage");
  const next = $("clientsNextPage");
  if (prev) prev.disabled = p.page <= 1;
  if (next) next.disabled = p.page >= pages;
}

function renderUsers() {
  renderClientOptions();
  $("usersTable").innerHTML = table(
    ["Имя", "База", "Телефоны", "Рейтинг", "Действие"],
    clientsForListView().map((client) => {
      const phones = (client.phones?.length ? client.phones : client.phone ? [client.phone] : []).join(", ") || "-";
      return [
        `${client.first_name} ${client.last_name}`,
        clientScopeLabel(client.scope, client.global_status),
        phones,
        clientRatingSummary(client.id).label,
        `<button data-open-client="${client.id}" class="secondary">Карточка</button>`,
      ];
    }),
    "Клиентов пока нет.",
  );
  bindEditButtons();
  document.querySelectorAll("[data-open-client]").forEach((button) => {
    button.onclick = () => openClientCard(button.dataset.openClient);
  });
}

function renderClientsHint() {
  const hint = $("clientsHint");
  if (!hint) return;
  const total = state.clientsPagination?.total || state.clientsCount;
  const base =
    "Здесь только ваши клиенты — те, кому вы уже продавали в рассрочку. Откройте карточку для редактирования, отзывов (0–5★) и стены.";
  hint.textContent = total ? `${base} Всего: ${total}.` : base;
}

function renderClientOptions() {
  const query = ($("contractClientSearch")?.value || "").trim();
  const selected = $("contractClient")?.value || "";
  const clients = state.clientSearchResults;
  if (selected && !clients.some((client) => client.id === selected)) {
    const picked = state.clients.find((client) => client.id === selected);
    if (picked) {
      clients.unshift(picked);
    }
  }
  const visibleClients = state.clientSuggestionsExpanded ? clients.slice(0, 8) : clients.slice(0, 1);
  $("clientSuggestions").className = clients.length ? "suggestions" : "suggestions empty";
  $("clientSuggestions").innerHTML = clients.length
    ? visibleClients
        .map((client) => `
          <button type="button" class="suggestion ${client.id === $("contractClient").value ? "active" : ""}" data-select-client="${client.id}">
            <strong>${client.first_name} ${client.last_name}</strong><br>
            <span class="muted">${client.phone || "-"} · ${client.passport || "паспорт не указан"} · отзывов: ${clientReviewCount(client.id)}${client.scope === "global" || client.global_status === "verified" ? " · общая база" : ""}</span>
          </button>
        `)
        .join("") +
      (clients.length > 1
        ? `<button type="button" class="secondary" id="toggleClientSuggestionsBtn">${state.clientSuggestionsExpanded ? "Свернуть" : `Показать еще ${Math.min(clients.length, 8) - 1}`}</button>`
        : "")
    : query.length >= 2
      ? "Клиент не найден в общей базе. Заполните данные нового клиента ниже."
      : "Введите имя, телефон или паспорт для поиска в общей базе при оформлении договора.";
  document.querySelectorAll("[data-select-client]").forEach((button) => {
    button.onclick = () => selectClient(button.dataset.selectClient);
  });
  $("toggleClientSuggestionsBtn")?.addEventListener("click", () => {
    state.clientSuggestionsExpanded = !state.clientSuggestionsExpanded;
    renderClientOptions();
  });
}

async function searchClientsForContract() {
  const query = ($("contractClientSearch")?.value || "").trim();
  if (!canUseGlobalClientSearch()) {
    state.clientSearchResults = [];
    renderClientOptions();
    return;
  }
  if (query.length < 2) {
    state.clientSearchResults = [];
    renderClientOptions();
    return;
  }
  try {
    state.clientSearchResults = await api(`/api/clients/search?q=${encodeURIComponent(query)}`);
    renderClientOptions();
  } catch (error) {
    if (handleSubscriptionError(error)) return;
    showToast(`Ошибка поиска клиента: ${error.message}`, "danger");
  }
}

function selectClient(id) {
  const client = [...state.clientSearchResults, ...state.clients].find((item) => item.id === id);
  if (!client) return;
  $("contractClient").value = client.id;
  $("contractClientSearch").value = `${client.first_name} ${client.last_name} ${client.phone || ""}`.trim();
  $("clientFirstName").value = client.first_name || "";
  $("clientLastName").value = client.last_name || "";
  $("clientPhone").value = client.phone || "";
  $("clientPassport").value = client.passport || "";
  $("clientPassportIssuedBy").value = client.passport_issued_by || "";
  $("clientPassportIssueDate").value = client.passport_issue_date || "";
  $("clientAddress").value = client.address || client.registration_address || "";
  state.clientSuggestionsExpanded = false;
  renderClientOptions();
  updateContractClientPickerUI();
}

function renderMerchants() {
  const merchant = state.merchants[0];
  $("productMerchant").innerHTML = state.merchants
    .map((item) => `<option value="${item.id}">${item.name}</option>`)
    .join("");
  $("merchantForm")?.classList.toggle("hidden", Boolean(merchant));
  const canEditStore = canTeam("settings");
  $("merchantList").innerHTML = merchant
    ? `
          <div class="item">
            <div class="item-row">
              <strong>${merchant.name}</strong>
              ${canEditStore ? `<button data-edit-merchant="${merchant.id}" class="secondary">Редактировать</button>` : ""}
              ${pill(merchant.active ? "active" : "disabled")}
            </div>
            <span class="muted">${merchant.email || "email не указан"} · ${merchant.phone || "телефон не указан"}</span>
          </div>
        `
    : `<div class="empty">Магазин создаётся автоматически при регистрации.</div>`;
  bindEditButtons();
  renderMerchantTeamPanel();
}

async function loadMerchantTeam() {
  const merchant = state.merchants[0];
  if (!merchant?.id) return [];
  return api(`/api/merchants/${merchant.id}/members`);
}

function renderMerchantTeamPanel() {
  const panel = $("merchantTeamPanel");
  if (!panel) return;
  const show = isSellerUser() && platformReady() && state.merchants[0];
  panel.classList.toggle("hidden", !show);
  if (!show) return;
  const access = state.teamAccess || {};
  const badge = $("merchantTeamRoleBadge");
  if (badge) {
    badge.textContent = access.role_label || "—";
    badge.className = `pill ${access.is_owner ? "success" : "neutral"}`;
  }
  $("merchantTeamInviteForm")?.classList.toggle("hidden", !access.can_invite);
  loadMerchantTeam()
    .then((members) => {
      state.merchantTeam = members;
      const list = $("merchantTeamList");
      if (!list) return;
      list.innerHTML =
        (members || [])
          .map((m) => {
            const isOwner = m.id === "owner";
            const roleSelect =
              access.can_invite && !isOwner
                ? `<select data-member-role="${m.id}" class="secondary">
                    <option value="viewer" ${m.role === "viewer" ? "selected" : ""}>Только просмотр</option>
                    <option value="cashier" ${m.role === "cashier" ? "selected" : ""}>Кассир</option>
                    <option value="full" ${m.role === "full" ? "selected" : ""}>Полный доступ</option>
                  </select>`
                : `<span class="muted">${escapeHtml(m.role_label || m.role)}</span>`;
            const removeBtn =
              access.can_invite && !isOwner
                ? `<button type="button" class="secondary" data-remove-member="${m.id}">Удалить</button>`
                : "";
            return `<div class="item">
              <div class="item-row">
                <strong>${escapeHtml(m.email || m.name || "—")}</strong>
                ${pill(m.status === "active" ? "success" : "pending")}
              </div>
              <div class="item-row">${roleSelect}${removeBtn}</div>
            </div>`;
          })
          .join("") || '<div class="empty">Пока только владелец.</div>';
      list.querySelectorAll("[data-member-role]").forEach((sel) => {
        sel.addEventListener("change", async () => {
          const merchant = state.merchants[0];
          try {
            await api(`/api/merchants/${merchant.id}/members/${sel.dataset.memberRole}`, {
              method: "PATCH",
              body: JSON.stringify({ role: sel.value }),
            });
            showToast("Роль обновлена", "success");
            renderMerchantTeamPanel();
          } catch (error) {
            showToast(error.message, "danger");
          }
        });
      });
      list.querySelectorAll("[data-remove-member]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          if (!confirm("Удалить сотрудника из команды?")) return;
          const merchant = state.merchants[0];
          try {
            await api(`/api/merchants/${merchant.id}/members/${btn.dataset.removeMember}`, { method: "DELETE" });
            showToast("Удалено", "success");
            renderMerchantTeamPanel();
          } catch (error) {
            showToast(error.message, "danger");
          }
        });
      });
    })
    .catch(() => {});
}

function investorById(id) {
  return state.investors.find((item) => item.id === id);
}

function investorUsesFixedIncome(investor) {
  return (investor?.income_mode || "profit_percent") === "fixed_amount";
}

function syncInvestorIncomeModeForm(form, mode) {
  if (!form) return;
  const fixed = mode === "fixed_amount";
  const percentWrap = form.querySelector("#investorFormPercentWrap, #editInvestorPercentWrap");
  const fixedWrap = form.querySelector("#investorFormFixedWrap, #editInvestorFixedWrap");
  percentWrap?.classList.toggle("hidden", fixed);
  fixedWrap?.classList.toggle("hidden", !fixed);
  form.querySelectorAll('input[name="income_mode"]').forEach((input) => {
    input.checked = input.value === mode;
  });
}

function applyInvestorDefaultsToContractRow(idx) {
  const row = state.contractInvestorRows[idx];
  if (!row) return;
  const investor = investorById(row.investor_id);
  if (!investor) return;
  if (investorUsesFixedIncome(investor)) {
    row.income_mode = "fixed_amount";
    row.fixed_income_amount = investor.fixed_income_amount || 0;
    row.income_percent = "";
  } else {
    row.income_mode = "profit_percent";
    row.income_percent = investor.default_income_percent ?? 100;
    row.fixed_income_amount = "";
  }
}

function contractInvestorIncomeFields(row, idx) {
  const investor = investorById(row.investor_id);
  const fixed = row.income_mode === "fixed_amount" || (investor && investorUsesFixedIncome(investor));
  if (fixed) {
    const amount = row.fixed_income_amount ?? investor?.fixed_income_amount ?? 0;
    return `
      <label>Потолок выплаты, ₽
        <input data-investor-fixed="${idx}" type="number" step="0.01" min="0" value="${amount}" disabled title="Потолок выплаты инвестору по договору; наценка сверх — продавцу" />
      </label>`;
  }
  const pct = row.income_percent ?? investor?.default_income_percent ?? 100;
  return `
    <label>Доля прибыли, %
      <div class="item-row">
        <input data-investor-income="${idx}" type="number" step="0.01" min="0" max="100" value="${pct}" title="Процент наценки инвестору" />
        <button type="button" class="secondary" data-remove-investor="${idx}" title="Удалить">×</button>
      </div>
    </label>`;
}

function contractInvestorOptions(selectedId) {
  return (
    `<option value="">— выберите —</option>` +
    state.investors
      .map((investor) => {
        const mode = investorUsesFixedIncome(investor)
          ? `выплата до ${money(investor.fixed_income_amount)}`
          : `${investor.default_income_percent ?? 100}%`;
        return `<option value="${investor.id}" ${investor.id === selectedId ? "selected" : ""}>${investor.name} · ${mode} · баланс ${money(investor.balance)}</option>`;
      })
      .join("")
  );
}

function estimateContractPrincipal() {
  const product = selectedContractProduct();
  const adhocPrice = numberOrZero(document.querySelector('[name="adhoc_product_price"]')?.value);
  const price = numberOrZero(product?.price) || adhocPrice;
  const down = numberOrZero($("contractDownPayment")?.value);
  if (!price || down >= price) return 0;
  return price - down;
}

function investorFundCap(investorId) {
  const investor = investorById(investorId);
  return Math.max(0, numberOrZero(investor?.balance));
}

function contractInvestorAllocatedExcept(idx) {
  return (state.contractInvestorRows || []).reduce(
    (sum, row, i) => (i === idx ? sum : sum + numberOrZero(row.amount)),
    0,
  );
}

function contractInvestorFundingSummary() {
  const principal = estimateContractPrincipal();
  const allocated = (state.contractInvestorRows || []).reduce((sum, row) => sum + numberOrZero(row.amount), 0);
  return {
    principal,
    allocated,
    sellerRemainder: principal > 0 ? Math.max(0, principal - allocated) : 0,
  };
}

function fillContractInvestorAmount(idx, mode) {
  const row = state.contractInvestorRows[idx];
  if (!row) return;
  if (!row.investor_id) {
    showToast("Сначала выберите инвестора", "warning");
    return;
  }
  const { principal } = contractInvestorFundingSummary();
  if (principal <= 0) {
    showToast(
      "Укажите товар и цену (шаг 2). Тело рассрочки — цена минус первый взнос (на шаге 4, если ещё не задан — считается без взноса).",
      "warning",
    );
    return;
  }
  const cap = investorFundCap(row.investor_id);
  const room = Math.max(0, principal - contractInvestorAllocatedExcept(idx));

  if (mode === "full") {
    const amount = Math.min(cap, room);
    if (amount <= 0) {
      showToast(
        cap <= 0 ? "На счёте инвестора нет свободных средств" : "Тело рассрочки уже покрыто в других строках",
        "warning",
      );
      return;
    }
    row.amount = amount;
    renderContractInvestorRows();
    const rest = contractInvestorFundingSummary().sellerRemainder;
    if (rest > 0) {
      showToast(`Вложено ${money(amount)} ₽. Остаток ${money(rest)} ₽ — за счёт продавца.`, "info");
    } else if (amount < cap) {
      showToast(`Вложено ${money(amount)} ₽ — всё тело рассрочки покрыто.`, "success");
    } else {
      showToast(`Вложено ${money(amount)} ₽ с баланса инвестора.`, "success");
    }
    return;
  }

  if (mode === "half") {
    const half = Math.round(principal / 2);
    row.amount = Math.min(cap, half, room);
    let otherIdx = state.contractInvestorRows.findIndex(
      (r, i) => i !== idx && r.investor_id && r.investor_id !== row.investor_id,
    );
    if (otherIdx < 0 && state.contractInvestorRows.length === 1) {
      const alt = state.investors.find((inv) => inv.id !== row.investor_id && investorFundCap(inv.id) > 0);
      if (alt) {
        state.contractInvestorRows.push({
          investor_id: alt.id,
          amount: "",
          income_mode: "profit_percent",
          income_percent: alt.default_income_percent ?? 100,
          fixed_income_amount: "",
        });
        applyInvestorDefaultsToContractRow(state.contractInvestorRows.length - 1);
        otherIdx = state.contractInvestorRows.length - 1;
      }
    }
    if (otherIdx < 0) {
      otherIdx = state.contractInvestorRows.findIndex((r, i) => i !== idx);
    }
    let rest = contractInvestorFundingSummary().sellerRemainder;
    if (otherIdx >= 0) {
      const other = state.contractInvestorRows[otherIdx];
      if (other.investor_id) {
        const oCap = investorFundCap(other.investor_id);
        const oRoom = Math.max(0, principal - contractInvestorAllocatedExcept(otherIdx));
        other.amount = Math.min(oCap, rest, oRoom);
        renderContractInvestorRows();
        rest = contractInvestorFundingSummary().sellerRemainder;
        if (rest > 0) {
          showToast(
            `50%: ${money(row.amount)} ₽ и ${money(other.amount)} ₽. Остаток ${money(rest)} ₽ — за счёт продавца.`,
            "info",
          );
        } else {
          showToast("Тело рассрочки распределено 50% / 50% между инвесторами.", "success");
        }
        return;
      }
      renderContractInvestorRows();
      showToast(
        `Эта строка: ${money(row.amount)} ₽ (50%). Выберите второго инвестора в другой строке — остаток ${money(rest)} ₽ (продавец).`,
        "info",
      );
      return;
    }
    renderContractInvestorRows();
    if (rest > 0) {
      showToast(`50%: ${money(row.amount)} ₽ от инвестора. Остаток ${money(rest)} ₽ — за счёт продавца.`, "info");
    }
  }
}

function updateContractInvestorTotal() {
  const totalEl = $("contractInvestorTotal");
  if (!totalEl) return;
  const { principal, allocated, sellerRemainder } = contractInvestorFundingSummary();
  let text = `Сумма инвестиций: ${money(allocated)} ₽`;
  if (principal > 0) {
    text += ` · тело рассрочки ${money(principal)} ₽`;
    if (sellerRemainder > 0) {
      text += ` · остаток продавца ${money(sellerRemainder)} ₽`;
    }
  }
  totalEl.textContent = text;
}

function renderContractInvestorRows() {
  const wrap = $("contractInvestorRows");
  if (!wrap) return;
  if (!state.contractInvestorRows.length) {
    wrap.innerHTML = `<p class="muted empty-inline">Инвесторы не подключены. Нажмите «Добавить инвестора», чтобы указать источник средств.</p>`;
    updateContractInvestorTotal();
    return;
  }
  wrap.innerHTML = state.contractInvestorRows
    .map((row, idx) => {
      const investor = investorById(row.investor_id);
      const fixed = row.income_mode === "fixed_amount" || (investor && investorUsesFixedIncome(investor));
      const removeBtn = fixed
        ? `<button type="button" class="secondary" data-remove-investor="${idx}" title="Удалить">×</button>`
        : "";
      const cap = row.investor_id ? investorFundCap(row.investor_id) : 0;
      const canFill = Boolean(row.investor_id) && cap > 0;
      return `
        <div class="investor-row grid three" data-investor-row="${idx}">
          <label>Инвестор<select data-investor-id="${idx}">${contractInvestorOptions(row.investor_id)}</select></label>
          <label>Сумма, ₽
            <input data-investor-amount="${idx}" type="number" step="0.01" min="0" value="${row.amount ?? ""}" placeholder="0" />
            <div class="investor-amount-actions">
              <button type="button" class="preset-btn" data-investor-fill-full="${idx}" ${canFill ? "" : "disabled"} title="Максимум: баланс инвестора и непокрытое тело рассрочки">Вся сумма</button>
              <button type="button" class="preset-btn" data-investor-fill-half="${idx}" ${canFill ? "" : "disabled"} title="50% тела рассрочки; вторая половина — другой строке или продавец">50%</button>
            </div>
            ${row.investor_id ? `<span class="field-hint muted">На счёте: ${money(cap)} ₽</span>` : ""}
          </label>
          ${contractInvestorIncomeFields(row, idx)}
          ${fixed ? `<div class="investor-row-actions">${removeBtn}</div>` : ""}
        </div>
      `;
    })
    .join("");
  wrap.querySelectorAll("[data-investor-id]").forEach((select) => {
    select.addEventListener("change", () => {
      const idx = Number(select.dataset.investorId);
      state.contractInvestorRows[idx].investor_id = select.value;
      applyInvestorDefaultsToContractRow(idx);
      renderContractInvestorRows();
    });
  });
  wrap.querySelectorAll("[data-investor-amount]").forEach((input) => {
    input.addEventListener("input", () => {
      const idx = Number(input.dataset.investorAmount);
      state.contractInvestorRows[idx].amount = input.value;
      updateContractInvestorTotal();
    });
  });
  wrap.querySelectorAll("[data-investor-fill-full]").forEach((button) => {
    button.addEventListener("click", () => fillContractInvestorAmount(Number(button.dataset.investorFillFull), "full"));
  });
  wrap.querySelectorAll("[data-investor-fill-half]").forEach((button) => {
    button.addEventListener("click", () => fillContractInvestorAmount(Number(button.dataset.investorFillHalf), "half"));
  });
  wrap.querySelectorAll("[data-investor-income]").forEach((input) => {
    input.addEventListener("input", () => {
      const idx = Number(input.dataset.investorIncome);
      state.contractInvestorRows[idx].income_percent = input.value;
    });
  });
  wrap.querySelectorAll("[data-remove-investor]").forEach((button) => {
    button.addEventListener("click", () => {
      state.contractInvestorRows.splice(Number(button.dataset.removeInvestor), 1);
      renderContractInvestorRows();
    });
  });
  updateContractInvestorTotal();
}

function collectContractInvestorAllocations() {
  return (state.contractInvestorRows || [])
    .map((row) => {
      const investor = investorById(row.investor_id);
      const fixed = row.income_mode === "fixed_amount" || (investor && investorUsesFixedIncome(investor));
      if (fixed) {
        return {
          investor_id: row.investor_id,
          amount: numberOrZero(row.amount),
          income_mode: "fixed_amount",
          fixed_income_amount: numberOrZero(row.fixed_income_amount) || numberOrZero(investor?.fixed_income_amount),
        };
      }
      return {
        investor_id: row.investor_id,
        amount: numberOrZero(row.amount),
        income_mode: "profit_percent",
        income_percent: numberOrZero(row.income_percent) || numberOrZero(investor?.default_income_percent) || 100,
      };
    })
    .filter((row) => row.investor_id && row.amount > 0);
}

function formatContractInvestors(contract) {
  const allocs = contract.investor_allocations || [];
  if (allocs.length) {
    return allocs
      .map((row) => {
        const investor = state.investors.find((item) => item.id === row.investor_id);
        const name = investor?.name || shortId(row.investor_id);
        const label = row.income_label || (row.income_mode === "fixed_amount" ? `выплата до ${money(row.fixed_income_amount)}` : `доход ${row.income_percent ?? 100}%`);
        return `${name} ${money(row.amount)} · ${label}`;
      })
      .join(", ");
  }
  if (contract.investor_id) {
    const investor = state.investors.find((item) => item.id === contract.investor_id);
    return `${investor?.name || shortId(contract.investor_id)} · ${contract.investor_share || 0}% (${money(contract.investor_funded)})`;
  }
  return "нет";
}

function investorFundsHTML(investor) {
  const balance = numberOrZero(investor.balance);
  const earned = numberOrZero(investor.earned_balance);
  const principal = numberOrZero(investor.principal_available);
  const invested = numberOrZero(investor.invested_active);
  return `
    <p><strong>На счёте:</strong> ${money(balance)} ₽</p>
    <p class="muted">Заработано (выплата в первую очередь): <strong>${money(earned)} ₽</strong></p>
    <p class="muted">Вложения и возврат тела: ${money(principal)} ₽</p>
    <p class="muted">В активных договорах: ${money(invested)} ₽</p>
  `;
}

function previewInvestorPayout(investor, amount) {
  const total = Math.max(0, numberOrZero(amount));
  const earnedAvail = numberOrZero(investor.earned_balance);
  const balance = numberOrZero(investor.balance);
  const fromEarned = Math.min(total, earnedAvail);
  const fromPrincipal = Math.max(0, total - fromEarned);
  if (total <= 0) {
    return "Укажите сумму выплаты.";
  }
  if (total > balance) {
    return `Недостаточно средств. Доступно ${money(balance)} ₽.`;
  }
  return `Списание: доход ${money(fromEarned)} ₽ · вложения/тело ${money(fromPrincipal)} ₽`;
}

function mountInvestorsDashboard() {
  const host = $("investorsDashboard");
  if (!host || !window.DashboardBuilder) return;
  if (host.dataset.mounted === "1") return;
  host.dataset.mounted = "1";
  try {
    state.investorsDashboardInstance = window.DashboardBuilder.mount(host, { namespace: "investors", primaryDatasource: "investors" });
  } catch (e) {
    host.dataset.mounted = "";
    console.error("dashboard mount failed", e);
  }
}

// Рендер «операционных» блоков внутри слот-виджетов конструктора.
function renderDashboardSlot(slot, el) {
  if (!el) return;
  if (slot === "earnings") {
    el.innerHTML = `
      <div class="panel-head"><h2>Заработок</h2><p class="muted">Начисления по факту оплаченных платежей · разбивка по месяцам</p></div>
      <div class="grid two earnings-summary-grid">
        <div id="sellerEarningsPanel" class="earnings-block"></div>
        <div id="investorsEarningsOverviewPanel" class="earnings-block"></div>
      </div>`;
    renderSellerEarningsPanels();
  } else if (slot === "ops") {
    el.innerHTML = `
      <div class="panel-head"><h2>Операции на сегодня</h2><button class="link" data-go="notifications">Все уведомления</button></div>
      <div class="ops-tabs" role="tablist">
        <button type="button" class="ops-tab ${state.opsFilter === "today" ? "active" : ""}" data-ops-filter="today">Сегодня</button>
        <button type="button" class="ops-tab ${state.opsFilter === "upcoming" ? "active" : ""}" data-ops-filter="upcoming">За 3 дня</button>
        <button type="button" class="ops-tab ${state.opsFilter === "overdue" ? "active" : ""}" data-ops-filter="overdue">Просрочка</button>
      </div>
      <div id="dashboardOpsList" class="list"></div>`;
    renderDashboardOpsList();
  } else if (slot === "recent") {
    el.innerHTML = `
      <div class="panel-head"><h2>Последние договоры</h2><button class="link" data-go="contracts">Все договоры</button></div>
      <div id="recentContracts" class="list"></div>`;
    renderRecentContractsList();
  } else if (slot === "scenario") {
    el.innerHTML = `
      <div class="panel-head"><h2>Быстрый сценарий</h2></div>
      <ol class="steps">
        <li>Настройте свой магазин.</li>
        <li>Добавьте товар с условиями рассрочки.</li>
        <li>Найдите клиента в общей базе или добавьте нового.</li>
        <li>Создайте договор, примите оплату и оставьте отзыв.</li>
        <li>Импортируйте базу из Excel «Расул» на странице Excel.</li>
      </ol>`;
  }
}

function renderRecentContractsList() {
  const recentEl = $("recentContracts");
  if (!recentEl) return;
  recentEl.innerHTML =
    state.contracts
      .slice(-5)
      .reverse()
      .map(
        (contract) => `
          <button class="item" data-open-contract="${contract.id}">
            <div class="item-row"><strong>${contract.number}</strong>${pill(contract.status)}</div>
            <span class="muted">Остаток ${money(contract.remaining_amount)} ${contract.currency}</span>
          </button>`,
      )
      .join("") || `<div class="empty">Договоров пока нет.</div>`;
  bindContractButtons();
}

function mountSellerDashboard() {
  const host = $("sellerDashboard");
  if (!host || !window.DashboardBuilder) return;
  if (host.dataset.mounted === "1") return;
  host.dataset.mounted = "1";
  try {
    state.sellerDashboardInstance = window.DashboardBuilder.mount(host, {
      namespace: "seller_main",
      title: "Дашборд",
      defaultLayout: window.DashboardBuilder.sellerDefaultLayout,
      renderSlot: renderDashboardSlot,
      primaryDatasource: "seller",
      slots: [
        { slot: "earnings", title: "Заработок" },
        { slot: "ops", title: "Операции на сегодня" },
        { slot: "recent", title: "Последние договоры" },
        { slot: "scenario", title: "Быстрый сценарий" },
      ],
    });
  } catch (e) {
    host.dataset.mounted = "";
    console.error("seller dashboard mount failed", e);
  }
}

function renderInvestorOverview() {
  mountInvestorsDashboard();
  const wrap = $("investorOverviewStats");
  const o = state.investorOverview;
  if (!wrap || !o) {
    if (wrap) wrap.innerHTML = "";
    return;
  }
  const statusLines = Object.entries(o.by_status || {})
    .map(([status, count]) => `${status}: ${count}`)
    .join(" · ");
  const cards = [
    ["Инвесторов", formatAmount(o.investors_count, 0), false],
    ["Договоров всего", formatAmount(o.contracts_total, 0), false],
    ["С инвесторами", formatAmount(o.contracts_with_investors, 0), false],
    ["Активных", formatAmount(o.contracts_active, 0), false],
    ["Завершённых", formatAmount(o.contracts_completed, 0), false],
    ["Просроченных", formatAmount(o.contracts_overdue, 0), false],
    ["В обороте", money(o.invested_active_total), true],
    ["Заработано инвесторами", money(o.earnings_accrued_total || o.earned_lifetime_total), true],
    ["На балансе (не выплачено)", money(o.earned_lifetime_total), true],
    ["Выплачено инвесторам", money(o.payouts_total), true],
    ["Прогноз дохода", money(o.forecast_income_total), true],
    ["Прогноз возврата тела", money(o.forecast_principal_total), true],
    ["Прогноз всего", money(o.forecast_cashflow_total), true],
  ];
  wrap.innerHTML = `
    ${cards
      .map(
        ([label, value, isRub]) => `
      <div class="investor-stat-card">
        <span>${label}</span>
        <strong>${value}${isRub ? " ₽" : ""}</strong>
      </div>`,
      )
      .join("")}
    ${statusLines ? `<p class="muted" style="grid-column:1/-1;margin:8px 0 0">По статусам: ${statusLines}</p>` : ""}
    ${
      (o.earnings_by_month_total || []).length
        ? `<div style="grid-column:1/-1;margin-top:12px"><h4 class="earnings-subtitle">Заработок инвесторов по месяцам</h4>${renderEarningsMonthTable(o.earnings_by_month_total)}</div>`
        : ""
    }
  `;
}

function renderInvestorStatsDetail(investor) {
  const wrap = $("investorStatsDetail");
  if (!wrap) return;
  const st = investor?.stats;
  if (!st) {
    wrap.innerHTML = "";
    return;
  }
  const rows = (st.contracts || [])
    .map(
      (c) => `
      <tr>
        <td>${escapeHtml(c.contract_number)}</td>
        <td>${pill(c.status)}</td>
        <td>${money(c.funded_amount)}</td>
        <td>${escapeHtml(c.income_label || (c.income_mode === "fixed_amount" ? `выплата до ${money(c.fixed_income_amount)}` : `${c.income_percent || 0}%`))}</td>
        <td>${money(c.earned_lifetime)}</td>
        <td>${money(c.forecast_income)}</td>
        <td>${money(c.forecast_principal_return)}</td>
      </tr>
    `,
    )
    .join("");
  const earningsMonths = st.earnings_by_month || [];
  wrap.innerHTML = `
    <h3>Статистика · ${escapeHtml(investor.name)}</h3>
    <p class="muted">Участвует в <strong>${st.contracts_total}</strong> договор(ах): активных ${st.contracts_active}, завершённых ${st.contracts_completed}, отменённых ${st.contracts_cancelled}${st.contracts_overdue ? `, просроченных ${st.contracts_overdue}` : ""}.</p>
    <div class="investor-stats-grid" style="margin:10px 0">
      <div class="investor-stat-card"><span>Вложено за всё время</span><strong>${money(st.total_funded_lifetime)} ₽</strong></div>
      <div class="investor-stat-card"><span>Заработано всего</span><strong>${money(st.earnings_lifetime ?? st.earned_lifetime)} ₽</strong></div>
      <div class="investor-stat-card"><span>Выплат</span><strong>${st.payouts_count} · ${money(st.payouts_total)} ₽</strong></div>
      <div class="investor-stat-card"><span>Прогноз дохода</span><strong>${money(st.forecast_income)} ₽</strong></div>
      <div class="investor-stat-card"><span>Прогноз возврата тела</span><strong>${money(st.forecast_principal_return)} ₽</strong></div>
      <div class="investor-stat-card"><span>Прогноз всего</span><strong>${money(st.forecast_total_cashflow)} ₽</strong></div>
    </div>
    <h4 class="earnings-subtitle">Заработано по месяцам</h4>
    ${renderEarningsMonthTable(earningsMonths)}
    ${
      rows
        ? `<div class="table-wrap"><table class="investor-contracts-table">
        <thead><tr><th>Договор</th><th>Статус</th><th>Вложено</th><th>Доход</th><th>Заработано</th><th>Прогноз дохода</th><th>Прогноз тела</th></tr></thead>
        <tbody>${rows}</tbody></table></div>`
        : `<p class="muted">Нет договоров с участием этого инвестора.</p>`
    }
  `;
}

function renderInvestorPayoutHistory(payouts) {
  const wrap = $("investorPayoutHistory");
  if (!wrap) return;
  if (!payouts?.length) {
    wrap.innerHTML = `<p class="muted">Выплат пока не было.</p>`;
    return;
  }
  wrap.innerHTML = `
    <h3>История выплат</h3>
    ${payouts
      .map(
        (p) => `
      <div class="item">
        <div class="item-row">
          <strong>${money(p.amount)} ₽</strong>
          <span class="muted">${new Date(p.created_at).toLocaleString("ru-RU")}</span>
        </div>
        <span class="muted">доход ${money(p.from_earned)} · вложения ${money(p.from_principal)}${p.notes ? ` · ${escapeHtml(p.notes)}` : ""}</span>
      </div>
    `,
      )
      .join("")}
  `;
}

function investorDeleteBlockReason(investor) {
  if (!investor) return "инвестор не найден";
  if (investor.deletable === true) return "";
  if (investor.delete_block_reason) return String(investor.delete_block_reason);
  if (investor.deletable === false) return "удаление недоступно";
  const contracts = numberOrZero(investor.stats?.contracts_total);
  if (contracts > 0) return `указан в ${contracts} договор(ах)`;
  if (numberOrZero(investor.invested_active) > 0) {
    return `в договорах ${money(investor.invested_active)} ₽`;
  }
  if (numberOrZero(investor.balance) > 0) {
    return `на счёте ${money(investor.balance)} ₽ — сначала выплата`;
  }
  return "";
}

function syncInvestorDeleteButton(investor) {
  const btn = $("deleteInvestorBtn");
  const hint = $("investorDeleteHint");
  const reason = investorDeleteBlockReason(investor);
  if (btn) {
    btn.classList.toggle("investor-delete-blocked", Boolean(reason));
    btn.title = reason
      ? `Нельзя удалить: ${reason}`
      : "Удалить инвестора (без договоров и с нулевым балансом)";
  }
  if (hint) {
    hint.textContent = reason ? `Нельзя удалить: ${reason}` : "";
    hint.classList.toggle("hidden", !reason);
  }
}

async function removeInvestor(investorId) {
  const investor = state.investors.find((item) => item.id === investorId);
  if (!investor) {
    showToast("Инвестор не найден — обновите страницу", "warning");
    return;
  }
  const block = investorDeleteBlockReason(investor);
  if (block) {
    showToast(`Нельзя удалить: ${block}`, "warning", 8000);
    return;
  }
  const label = investor.name || "инвестора";
  if (!window.confirm(`Удалить «${label}»? Действие нельзя отменить.`)) {
    return;
  }
  try {
    beginLoading("Удаление…");
    await api(`/api/investors/${investorId}`, { method: "DELETE" });
    state.investors = state.investors.filter((item) => item.id !== investorId);
    $("investorModal")?.classList.add("hidden");
    renderInvestors();
    renderContractInvestorRows();
    if (state.page === "investors") {
      await loadInvestorAnalytics();
    }
    if (state.selectedContractId) await loadContractDetail();
    showToast("Инвестор удалён", "success");
  } catch (error) {
    showToast(error.message || "Не удалось удалить инвестора", "danger", 8000);
  } finally {
    endLoading();
  }
}

function renderInvestors() {
  renderContractInvestorRows();
  $("investorList").innerHTML =
    state.investors
      .map(
        (investor) => {
          const st = investor.stats || {};
          const block = investorDeleteBlockReason(investor);
          return `
          <div class="item investor-list-item">
            <div class="item-row">
              <button type="button" class="investor-list-main" data-edit-investor="${investor.id}">
                <strong>${escapeHtml(investor.name)}</strong>
                <span class="pill success">${money(investor.balance)} ₽</span>
              </button>
              <button type="button" class="danger investor-list-delete${block ? " investor-delete-blocked" : ""}" data-delete-investor="${investor.id}" title="${
                block ? `Нельзя удалить: ${escapeHtml(block)}` : "Удалить инвестора"
              }">Удалить</button>
            </div>
            <button type="button" class="investor-list-body" data-edit-investor="${investor.id}">
              <span class="muted">${st.contracts_total || 0} договор(ов) · заработано ${money(st.earnings_lifetime ?? st.earned_lifetime ?? 0)} ₽</span>
              <span class="muted">на балансе ${money(investor.earned_balance || 0)} · в договорах ${money(investor.invested_active || 0)}</span>
              <span class="muted">${escapeHtml(investor.email || "email не указан")}</span>
            </button>
          </div>
        `;
        },
      )
      .join("") || `<div class="empty">Добавьте инвестора для учета привлеченных денег.</div>`;
  bindEditButtons();
  document.querySelectorAll("[data-delete-investor]").forEach((button) => {
    button.addEventListener("click", (event) => {
      event.stopPropagation();
      removeInvestor(button.dataset.deleteInvestor);
    });
  });
}

function renderProducts() {
  renderProductOptions();
  applySelectedProductTerms();
  $("productList").innerHTML =
    state.products
      .map(
        (product) => `
          <div class="item">
            <div class="item-row">
              <strong>${product.name}</strong>
              <button data-edit-product="${product.id}" class="secondary">Редактировать</button>
              ${pill(product.active ? "active" : "disabled")}
            </div>
            <div>${contractCostPrice(product) > 0 ? `Себестоимость ${money(product.cost)} · ` : ""}Рассрочка ${money(product.price)} ${product.currency}</div>
            <span class="muted">Срок ${product.min_installment_period}-${product.max_installment_period} мес. · первый взнос от ${money(product.min_down_payment)}</span>
            <div class="muted">Наценки: ${(product.installment_terms || []).map((term) => `${term.months} мес. ${term.markup_percent}%`).join(", ") || "не заданы"}</div>
          </div>
        `,
      )
      .join("") || `<div class="empty">Добавьте товар.</div>`;
  bindEditButtons();
}

function renderProductOptions() {
  const query = ($("contractProductSearch")?.value || "").toLowerCase().trim();
  const selected = $("contractProduct")?.value || "";
  const products = state.products.filter((product) => {
    if (!query) return true;
    return [product.name, product.description, product.price, product.currency]
      .filter(Boolean)
      .join(" ")
      .toLowerCase()
      .includes(query);
  });
  if (!products.some((product) => product.id === selected)) {
    $("contractProduct").value = "";
  }
  $("productSuggestions").className = products.length ? "suggestions" : "suggestions empty";
  $("productSuggestions").innerHTML = products.length
    ? products
        .slice(0, 8)
        .map((product) => `
          <button type="button" class="suggestion ${product.id === $("contractProduct").value ? "active" : ""}" data-select-product="${product.id}">
            <strong>${product.name}</strong><br>
            <span class="muted">${contractCostPrice(product) > 0 ? `себест. ${money(product.cost)} · ` : ""}рассрочка ${money(product.price)} ${product.currency} · ${(product.installment_terms || []).map((term) => `${term.months} мес. ${term.markup_percent}%`).join(", ") || "условия не заданы"}</span>
          </button>
        `)
        .join("")
    : "Товар не найден. Заполните разовый товар ниже.";
  document.querySelectorAll("[data-select-product]").forEach((button) => {
    button.onclick = () => selectProduct(button.dataset.selectProduct);
  });
}

function selectProduct(id) {
  const product = state.products.find((item) => item.id === id);
  if (!product) return;
  $("contractProduct").value = product.id;
  $("contractProductSearch").value = product.name;
  renderProductOptions();
  applySelectedProductTerms();
}

function selectedContractProduct() {
  return state.products.find((product) => product.id === $("contractProduct")?.value);
}

function contractTermsPriceSource() {
  const product = selectedContractProduct();
  if (product) {
    return {
      price: numberOrZero(product.price),
      minMonths: Math.max(1, numberOrZero(product.min_installment_period) || 1),
      maxMonths: Math.max(1, numberOrZero(product.max_installment_period) || 120),
      minDown: numberOrZero(product.min_down_payment),
      currency: product.currency || "RUB",
      product,
    };
  }
  const data = contractWizardFormData();
  const price = numberOrZero(data.adhoc_product_price);
  return {
    price,
    minMonths: 1,
    maxMonths: 120,
    minDown: 0,
    currency: "RUB",
    product: null,
  };
}

function previewContractTermsLocal() {
  const src = contractTermsPriceSource();
  const termMonths = Math.max(1, numberOrZero($("contractTermMonths")?.value));
  const downPayment = numberOrZero($("contractDownPayment")?.value);
  const interestRate = numberOrZero($("contractInterestRate")?.value);
  if (!src.price || src.price <= 0) {
    return { ok: false, error: "Укажите товар из каталога или цену разового товара." };
  }
  if (termMonths < src.minMonths || termMonths > src.maxMonths) {
    return {
      ok: false,
      error: `Срок должен быть от ${src.minMonths} до ${src.maxMonths} мес.`,
    };
  }
  if (downPayment < src.minDown) {
    return { ok: false, error: `Первый взнос не меньше ${money(src.minDown)} ₽.` };
  }
  if (downPayment >= src.price) {
    return { ok: false, error: "Первый взнос должен быть меньше цены товара." };
  }
  if (interestRate < 0) {
    return { ok: false, error: "Наценка не может быть отрицательной." };
  }
  const cost = src.product ? contractCostPrice(src.product) : 0;
  let principal;
  let commission;
  let total;
  if (cost > 0 && src.price > cost) {
    total = src.price - downPayment;
    principal = Math.max(0, cost - downPayment);
    commission = Math.max(0, total - principal);
  } else {
    principal = src.price - downPayment;
    commission = Math.round((principal * interestRate) / 100);
    total = principal + commission;
  }
  const monthly = Math.round(total / termMonths);
  return {
    ok: true,
    price: src.price,
    principal,
    commission,
    total,
    monthly,
    currency: src.currency,
  };
}

function renderContractTermsPreview() {
  const box = $("contractTermsPreview");
  if (!box) return;
  const preview = previewContractTermsLocal();
  if (!preview.ok) {
    box.className = "terms-preview is-error";
    box.textContent = preview.error;
    return;
  }
  box.className = "terms-preview";
  box.innerHTML = `
    <strong>Расчёт для этого договора</strong>
    <dl>
      <dt>Цена / рассрочка</dt><dd>${money(preview.price)} ${preview.currency}</dd>
      <dt>Первый взнос</dt><dd>${money(numberOrZero($("contractDownPayment")?.value))} ₽</dd>
      <dt>Тело рассрочки</dt><dd>${money(preview.principal)} ₽</dd>
      <dt>Наценка</dt><dd>${money(preview.commission)} ₽</dd>
      <dt>К оплате в рассрочку</dt><dd>${money(preview.total)} ₽</dd>
      <dt>Ежемесячный платёж</dt><dd>~${money(preview.monthly)} ₽</dd>
    </dl>
  `;
}

function renderContractTermPresets() {
  const wrap = $("contractTermPresets");
  if (!wrap) return;
  const product = selectedContractProduct();
  const terms = product?.installment_terms || [];
  if (!product || !terms.length) {
    wrap.classList.add("hidden");
    wrap.innerHTML = "";
    return;
  }
  wrap.classList.remove("hidden");
  const currentMonths = numberOrZero($("contractTermMonths")?.value);
  wrap.innerHTML = terms
    .map((term) => {
      const active = term.months === currentMonths ? " is-active" : "";
      return `<button type="button" class="preset-btn${active}" data-term-preset="${term.months}" data-markup-preset="${term.markup_percent}">${term.months} мес · ${term.markup_percent}%</button>`;
    })
    .join("");
  wrap.querySelectorAll("[data-term-preset]").forEach((btn) => {
    btn.addEventListener("click", () => {
      $("contractTermMonths").value = btn.dataset.termPreset;
      $("contractInterestRate").value = btn.dataset.markupPreset;
      state.contractTermsManualMarkup = false;
      renderContractTermPresets();
      syncContractTermsFieldHints();
      renderContractTermsPreview();
      updateContractInvestorTotal();
    });
  });
}

function syncContractTermsFieldHints() {
  const src = contractTermsPriceSource();
  const termHint = $("contractTermMonthsHint");
  const downHint = $("contractDownPaymentHint");
  const termInput = $("contractTermMonths");
  const downInput = $("contractDownPayment");
  if (termInput) {
    termInput.min = String(src.minMonths);
    termInput.max = String(src.maxMonths);
  }
  if (termHint) {
    termHint.textContent = src.product
      ? `Для договора: от ${src.minMonths} до ${src.maxMonths} мес. (в каталоге: ${(src.product.installment_terms || []).map((t) => `${t.months} мес.`).join(", ") || "любой срок"})`
      : "Разовый товар: укажите срок вручную.";
  }
  if (downHint) {
    downHint.textContent = src.minDown > 0 ? `Минимум по товару: ${money(src.minDown)} ₽` : "";
  }
}

function applySelectedProductTerms() {
  const product = selectedContractProduct();
  const hint = $("productTermsHint");
  if (!hint) return;
  state.contractTermsManualMarkup = false;
  if (!product) {
    hint.className = "empty";
    hint.textContent = "Разовый товар: укажите название, цену, затем на шаге 4 — срок, взнос и наценку для этого договора.";
    renderContractTermPresets();
    syncContractTermsFieldHints();
    renderContractTermsPreview();
    return;
  }
  const terms = product.installment_terms || [];
  const firstTerm = terms[0];
  if (firstTerm) {
    $("contractTermMonths").value = firstTerm.months;
    $("contractInterestRate").value = firstTerm.markup_percent;
  } else {
    $("contractTermMonths").value = product.min_installment_period || $("contractTermMonths").value;
  }
  $("contractDownPayment").value = product.min_down_payment || 0;
  hint.className = "item";
  hint.innerHTML = `
    <strong>Типовые условия товара (можно изменить для договора)</strong>
    ${contractCostPrice(product) > 0 ? `<div>Себестоимость: ${money(product.cost)} ${product.currency}</div>` : ""}
    <div>Цена: ${money(product.price)} ${product.currency}</div>
    <div>Первый взнос от: ${money(product.min_down_payment)}</div>
    <div>Шаблоны: ${terms.map((term) => `${term.months} мес. · ${term.markup_percent}%`).join(", ") || "не заданы"}</div>
  `;
  renderContractTermPresets();
  syncContractTermsFieldHints();
  renderContractTermsPreview();
  updateContractInvestorTotal();
}

function updateMarkupForSelectedTerm() {
  if (state.contractTermsManualMarkup) return;
  const product = selectedContractProduct();
  if (!product) return;
  const months = numberOrZero($("contractTermMonths").value);
  const term = (product.installment_terms || []).find((item) => item.months === months);
  if (term) {
    $("contractInterestRate").value = term.markup_percent;
  }
  renderContractTermPresets();
  renderContractTermsPreview();
}

function onContractTermsFieldChange() {
  syncContractTermsFieldHints();
  renderContractTermsPreview();
  updateContractInvestorTotal();
}

function bindEditButtons() {
  document.querySelectorAll("[data-edit-client]").forEach((button) => {
    button.onclick = () => openClientCard(button.dataset.editClient);
  });
  document.querySelectorAll("[data-edit-product]").forEach((button) => {
    button.onclick = () => editProduct(button.dataset.editProduct);
  });
  document.querySelectorAll("[data-edit-merchant]").forEach((button) => {
    button.onclick = () => editMerchant(button.dataset.editMerchant);
  });
  document.querySelectorAll("[data-edit-investor]").forEach((button) => {
    button.onclick = () => editInvestor(button.dataset.editInvestor);
  });
}

async function editProduct(id) {
  const product = state.products.find((item) => item.id === id);
  if (!product) return;
  $("editProductId").value = product.id;
  $("editProductName").value = product.name || "";
  $("editProductPrice").value = product.price || 0;
  $("editProductDownPayment").value = product.min_down_payment || 0;
  $("editProductMinMonths").value = product.min_installment_period || 1;
  $("editProductMaxMonths").value = product.max_installment_period || 1;
  $("editProductTerms").value = (product.installment_terms || []).map((term) => `${term.months}:${term.markup_percent}`).join("\n");
  $("editProductDescription").value = product.description || "";
  $("productModal").classList.remove("hidden");
}

async function editMerchant(id) {
  const merchant = state.merchants.find((item) => item.id === id);
  if (!merchant) return;
  $("editMerchantId").value = merchant.id;
  $("editMerchantName").value = merchant.name || "";
  $("editMerchantEmail").value = merchant.email || "";
  $("editMerchantPhone").value = merchant.phone || "";
  $("editMerchantDescription").value = merchant.description || "";
  $("merchantModal").classList.remove("hidden");
}

async function editInvestor(id) {
  let investor = state.investors.find((item) => item.id === id);
  if (!investor) return;
  let payouts = [];
  const months = selectedInvestorForecastMonths();
  try {
    const data = await api(`/api/investors/${id}/payouts?forecast_months=${months}`);
    if (data?.investor) {
      const idx = state.investors.findIndex((item) => item.id === id);
      if (idx >= 0) state.investors[idx] = data.investor;
      investor = data.investor;
    }
    payouts = data?.payouts || [];
  } catch {
    /* use cached investor */
  }
  $("editInvestorId").value = investor.id;
  $("editInvestorName").value = investor.name || "";
  $("editInvestorEmail").value = investor.email || "";
  $("editInvestorPhone").value = investor.phone || "";
  const mode = investor.income_mode || "profit_percent";
  syncInvestorIncomeModeForm($("investorEditForm"), mode);
  if ($("editInvestorDefaultPercent")) {
    $("editInvestorDefaultPercent").value = investor.default_income_percent ?? 100;
  }
  if ($("editInvestorFixedAmount")) {
    $("editInvestorFixedAmount").value = investor.fixed_income_amount || "";
  }
  const summary = $("investorFundsSummary");
  if (summary) summary.innerHTML = investorFundsHTML(investor);
  renderInvestorStatsDetail(investor);
  renderInvestorPayoutHistory(payouts);
  const payoutForm = $("investorPayoutForm");
  if (payoutForm) {
    payoutForm.reset();
    $("investorPayoutPreview").textContent = "";
  }
  syncInvestorDeleteButton(investor);
  $("investorModal").classList.remove("hidden");
}

async function loadContractsPage(page = 1) {
  if (!isSellerUser() || !platformReady()) return;
  const status = $("contractStatusFilter")?.value || "";
  const limit = contractsListPageLimit();
  const data = await api(
    `/api/contracts?paginated=1&page=${page}&limit=${limit}&status=${encodeURIComponent(status)}`,
  );
  if (data && Array.isArray(data.items)) {
    state.contractsListPage = data.items;
    state.contractsPagination = {
      page: data.page || page,
      limit: data.limit || limit,
      total: data.total || 0,
    };
  } else if (Array.isArray(data)) {
    state.contractsListPage = data;
    state.contractsPagination = { page: 1, limit: data.length, total: data.length };
  }
  renderContracts();
  renderContractsPagination();
}

function contractsForListView() {
  return state.contractsListPage ?? state.contracts;
}

function renderContractsPagination() {
  const box = $("contractsPagination");
  const p = state.contractsPagination;
  if (!box || !state.contractsListPage || !p?.total) {
    box?.classList.add("hidden");
    return;
  }
  const pages = Math.max(1, Math.ceil(p.total / p.limit));
  box.classList.remove("hidden");
  $("contractsPageInfo").textContent = `Стр. ${p.page} из ${pages} · всего ${p.total}`;
  const prev = $("contractsPrevPage");
  const next = $("contractsNextPage");
  if (prev) prev.disabled = p.page <= 1;
  if (next) next.disabled = p.page >= pages;
}

function contractListSubtitle(contract, product) {
  const client = state.clients.find((item) => item.id === contract.client_id);
  const name = client ? `${client.first_name || ""} ${client.last_name || ""}`.trim() : "";
  return name || product?.name || "—";
}

function renderContractListItem(contract) {
  const product = state.products.find((p) => p.id === contract.product_id);
  const currency = contractFinanceCurrency(contract, product);
  const subtitle = escapeHtml(contractListSubtitle(contract, product));
  const remaining = numberOrZero(contract.remaining_amount);
  const term = contract.term_months;
  return `
    <button type="button" class="item contract-list-item" data-open-contract="${escapeHtml(contract.id)}">
      <div class="contract-list-head">
        <span class="contract-list-number">${escapeHtml(contract.number)}</span>
        ${pill(contract.status)}
      </div>
      <div class="contract-list-body">
        <div class="contract-list-subtitle muted">${subtitle}</div>
        <div class="contract-list-payment">${money(contract.monthly_payment)} ${escapeHtml(currency)} / мес.</div>
        <div class="contract-list-meta muted">Остаток ${money(remaining)} ${escapeHtml(currency)} · ${term} мес.</div>
      </div>
    </button>
  `;
}

function renderContracts() {
  const contracts = filteredContracts();
  $("contractList").innerHTML =
    contracts.map((contract) => renderContractListItem(contract)).join("") ||
    `<div class="empty">Договоры не найдены.</div>`;
  bindContractButtons();
  renderSchedule();
}

function filteredContracts() {
  const query = ($("contractSearch")?.value || "").toLowerCase().trim();
  const status = $("contractStatusFilter")?.value || "";
  const minRemaining = numberOrZero($("contractMinRemaining")?.value);
  const maxRemainingRaw = $("contractMaxRemaining")?.value || "";
  const maxRemaining = maxRemainingRaw === "" ? Infinity : numberOrZero(maxRemainingRaw);
  return contractsForListView().filter((contract) => {
    const client = state.clients.find((item) => item.id === contract.client_id);
    const product = state.products.find((item) => item.id === contract.product_id);
    const haystack = [
      contract.number,
      contract.status,
      contract.notes,
      client?.first_name,
      client?.last_name,
      client?.phone,
      client?.passport,
      product?.name,
      product?.description,
    ]
      .filter(Boolean)
      .join(" ")
      .toLowerCase();
    if (query && !haystack.includes(query)) return false;
    if (status && contract.status !== status) return false;
    if ((contract.remaining_amount || 0) < minRemaining) return false;
    if ((contract.remaining_amount || 0) > maxRemaining) return false;
    return true;
  });
}

async function loadPaymentsPage(page = 1) {
  if (!isSellerUser() || !platformReady()) return;
  const limit = state.paymentsPagination?.limit || 50;
  const data = await api(`/api/payments?paginated=1&page=${page}&limit=${limit}`);
  if (data && Array.isArray(data.items)) {
    state.paymentsListPage = data.items;
    state.paymentsPagination = {
      page: data.page || page,
      limit: data.limit || limit,
      total: data.total || 0,
    };
  } else if (Array.isArray(data)) {
    state.paymentsListPage = data;
    state.paymentsPagination = { page: 1, limit: data.length, total: data.length };
  }
  renderPayments();
  renderPaymentsPagination();
}

function paymentsForListView() {
  return state.paymentsListPage ?? state.payments;
}

function renderPaymentsPagination() {
  const box = $("paymentsPagination");
  const p = state.paymentsPagination;
  if (!box || !state.paymentsListPage || !p?.total) {
    box?.classList.add("hidden");
    return;
  }
  const pages = Math.max(1, Math.ceil(p.total / p.limit));
  box.classList.remove("hidden");
  $("paymentsPageInfo").textContent = `Стр. ${p.page} из ${pages} · всего ${p.total}`;
  $("paymentsPrevPage") && ($("paymentsPrevPage").disabled = p.page <= 1);
  $("paymentsNextPage") && ($("paymentsNextPage").disabled = p.page >= pages);
}

function renderPayments() {
  const payments = filteredPayments();
  $("paymentsTable").innerHTML = table(
    ["Номер", "Клиент", "Сумма", "Дата"],
    payments.map((payment) => {
      const related = paymentRelations(payment);
      const clientName = related.client
        ? `${related.client.first_name} ${related.client.last_name}`.trim()
        : "-";
      const dateStr = payment.paid_date
        ? new Date(payment.paid_date).toLocaleDateString("ru-RU", { day: "2-digit", month: "2-digit", year: "2-digit" })
        : "-";
      return [
        `<button class="link" data-open-payment="${payment.id}">${payment.number}</button>`,
        clientName,
        `<strong>${money(payment.amount)}</strong>`,
        dateStr,
      ];
    }),
    "Платежи не найдены.",
  );
  document.querySelectorAll("[data-open-payment]").forEach((button) => {
    button.onclick = () => openPaymentDetail(button.dataset.openPayment);
  });
  renderPaymentDetail();
}

function filteredPayments() {
  const source = paymentsForListView();
  const query = ($("paymentSearch")?.value || "").toLowerCase().trim();
  if (!query) return source;
  return source.filter((payment) => {
    const related = paymentRelations(payment);
    return [
      payment.number,
      payment.amount,
      payment.method,
      payment.status,
      related.contract?.number,
      related.client?.first_name,
      related.client?.last_name,
      related.client?.phone,
      related.client?.passport,
      related.product?.name,
      related.merchant?.name,
      related.investor?.name,
    ]
      .filter(Boolean)
      .join(" ")
      .toLowerCase()
      .includes(query);
  });
}

function paymentRelations(payment) {
  const contract =
    state.contracts.find((item) => item.id === payment.contract_id) ||
    (state.contractsListPage || []).find((item) => item.id === payment.contract_id);
  const client = state.clients.find((item) => item.id === payment.client_id || item.id === contract?.client_id);
  const product = state.products.find((item) => item.id === contract?.product_id);
  const merchant = state.merchants.find((item) => item.id === contract?.merchant_id || item.id === product?.merchant_id);
  const investor = state.investors.find((item) => item.id === contract?.investor_id);
  return { contract, client, product, merchant, investor };
}

function openPaymentDetail(id) {
  state.selectedPaymentId = id;
  renderPaymentDetail();
}

function renderPaymentDetail() {
  const allPayments = [...(state.paymentsListPage || []), ...(state.payments || [])];
  const payment = allPayments.find((item) => item.id === state.selectedPaymentId);
  const badge = $("paymentDetailBadge");
  const panel = $("paymentDetailPanel");
  if (!payment) {
    badge.textContent = "Не выбран";
    badge.className = "pill neutral";
    panel.className = "empty";
    panel.textContent = "Выберите платеж из списка.";
    return;
  }
  const { contract, client, product, merchant, investor } = paymentRelations(payment);
  badge.textContent = payment.number;
  badge.className = "pill success";
  panel.className = "list";
  panel.innerHTML = `
    <div class="item">
      <strong>Платеж</strong>
      <p>Сумма: ${money(payment.amount)} ${payment.currency} · метод ${payment.method} · статус ${payment.status}</p>
      <p>Доход инвестора: ${money(payment.investor_income)} · доход рассрочки: ${money(payment.installment_income)} · пеня: ${money(payment.penalty_paid)}</p>
    </div>
    <button class="item" data-open-contract="${contract?.id || ""}">
      <strong>Договор ${contract?.number || "-"}</strong>
      <p class="muted">${contract ? renderContractFinanceLines(contract, product, { compact: true }) : ""}</p>
      <p>Остаток ${money(contract?.remaining_amount)} · статус ${contract?.status || "-"}</p>
      <span class="muted">Открыть карточку договора</span>
    </button>
    <div class="grid two">
      <div class="item"><strong>Клиент</strong><p>${client ? `${client.first_name} ${client.last_name}` : "-"}</p><p>${client?.phone || ""} ${client?.passport || ""}</p></div>
      <div class="item"><strong>Товар</strong><p>${product?.name || "-"}</p>
        ${
          contractCostPrice(product) > 0
            ? `<p>Себестоимость: ${money(product.cost)} ${product?.currency || "RUB"}</p>`
            : ""
        }
        ${contract ? `<p>Рассрочка: ${money(contractSellingPrice(contract, product))} ${product?.currency || "RUB"}</p>` : ""}</div>
      <div class="item"><strong>Продавец</strong><p>${merchant?.name || "-"}</p></div>
      <div class="item"><strong>Инвестор</strong><p>${investor?.name || "Без инвестора"}</p></div>
    </div>
  `;
  bindContractButtons();
}

function todayISO() {
  return new Date().toISOString().slice(0, 10);
}

function filterNotifications(list, filter) {
  const today = todayISO();
  if (filter === "today") {
    return list.filter((n) => n.due_date === today);
  }
  if (filter === "overdue") {
    return list.filter((n) => n.type === "overdue");
  }
  if (filter === "upcoming") {
    return list.filter((n) => n.type !== "overdue");
  }
  return list;
}

function notificationClientLabel(notification) {
  const client = state.clients.find((c) => c.id === notification.client_id);
  if (!client) return "";
  return `${client.first_name || ""} ${client.last_name || ""}`.trim();
}

function renderNotificationItems(container, items, emptyText) {
  if (!container) return;
  container.innerHTML =
    items
      .map((notification) => {
        const clientName = notificationClientLabel(notification);
        return `
          <div class="item ops-item">
            <div class="item-row">
              <strong>${escapeHtml(notification.contract_number)}</strong>
              ${pill(notification.type === "overdue" ? "overdue" : "pending")}
            </div>
            ${clientName ? `<p>${escapeHtml(clientName)}</p>` : ""}
            <div>${escapeHtml(notification.message)}</div>
            <span class="muted">К оплате: ${money(notification.amount_due)} · ${notification.due_date}</span>
            ${
              canTeam("remind")
                ? (() => {
                    const cfg = state.clientReminderSettings;
                    const smsOk = cfg?.sms_configured === true;
                    const tgOk = cfg?.telegram_bot_ready === true;
                    const btns = [];
                    if (smsOk) btns.push(`<button type="button" class="secondary" data-remind-schedule="${escapeHtml(notification.schedule_id)}" data-remind-channel="sms">SMS</button>`);
                    if (tgOk) btns.push(`<button type="button" class="secondary" data-remind-schedule="${escapeHtml(notification.schedule_id)}" data-remind-channel="telegram">Telegram</button>`);
                    btns.push(`<button type="button" class="secondary" data-remind-schedule="${escapeHtml(notification.schedule_id)}" data-remind-channel="whatsapp">WhatsApp</button>`);
                    if (smsOk || tgOk) btns.push(`<button type="button" class="secondary" data-remind-schedule="${escapeHtml(notification.schedule_id)}" data-remind-channel="all">Все каналы</button>`);
                    return btns.length ? `<div class="notification-actions">${btns.join("")}</div>` : "";
                  })()
                : ""
            }
            <button type="button" class="secondary linkish" data-open-contract="${notification.contract_id}">Открыть договор</button>
          </div>
        `;
      })
      .join("") || `<div class="empty">${emptyText}</div>`;
  container.querySelectorAll("[data-open-contract]").forEach((button) => {
    button.addEventListener("click", () => {
      state.selectedContractId = button.dataset.openContract;
      localStorage.setItem("installment_contract", state.selectedContractId);
      navigate("contracts");
      loadContractDetail().catch((error) => showToast(error.message, "danger"));
    });
  });
  container.querySelectorAll("[data-remind-schedule]").forEach((button) => {
    button.addEventListener("click", async () => {
      const scheduleId = button.dataset.remindSchedule;
      const ch = button.dataset.remindChannel;
      const channels = ch === "all" ? reminderChannelsFromSettings() : [ch];
      button.disabled = true;
      try {
        const res = await sendClientReminder(scheduleId, channels);
        const lines = (res.results || []).map((row) => `${row.channel}: ${row.status}${row.error ? ` (${row.error})` : ""}`);
        if (res.whatsapp_url && channels.includes("whatsapp")) window.open(res.whatsapp_url, "_blank", "noopener,noreferrer");
        if (res.telegram_url && channels.includes("telegram")) window.open(res.telegram_url, "_blank", "noopener,noreferrer");
        showToast(lines.join(" · ") || "Отправлено", "success");
      } catch (error) {
        showToast(translateApiError(error.message), "danger");
      } finally {
        button.disabled = false;
      }
    });
  });
}

function renderNotifications() {
  const filtered = filterNotifications(state.notifications, state.notificationFilter);
  const emptyByFilter = {
    all: "Нет ближайших или просроченных платежей.",
    today: "На сегодня платежей нет.",
    upcoming: "В ближайшие дни платежей нет.",
    overdue: "Просроченных платежей нет.",
  };
  renderNotificationItems(
    $("notificationList"),
    filtered,
    emptyByFilter[state.notificationFilter] || emptyByFilter.all,
  );
}

function renderDashboardOpsList() {
  const filtered = filterNotifications(state.notifications, state.opsFilter);
  renderNotificationItems(
    $("dashboardOpsList"),
    filtered.slice(0, 10),
    "По этому фильтру записей нет.",
  );
}

function renderClientPortal() {
  const contracts = state.clientPortal?.contracts || [];
  const sellerReviews = state.clientPortal?.seller_reviews || [];
  const reviewedMerchants = new Set(sellerReviews.map((r) => r.merchant_id));
  const merchants = [...new Map(contracts.map((row) => [row.merchant?.id, row.merchant]).filter(([id]) => id)).values()];
  const reviewBlocks = merchants
    .map((merchant) => {
      if (reviewedMerchants.has(merchant.id)) {
        const review = sellerReviews.find((r) => r.merchant_id === merchant.id);
        return `<div class="buyer-review-card"><strong>${escapeHtml(merchant.name)}</strong><p><span class="star-rating">${formatStarRating(review.rating)}</span> · ${escapeHtml(review.text || "Без комментария")}</p></div>`;
      }
      return `
        <div class="buyer-review-card">
          <strong>${escapeHtml(merchant.name)}</strong>
          <form class="form seller-review-form" data-merchant-id="${merchant.id}">
            ${starRatingPickerHTML({ value: 5 })}
            <label>Комментарий<textarea name="text" rows="2" placeholder="Как прошла покупка"></textarea></label>
            <button type="submit">Отправить отзыв</button>
          </form>
        </div>`;
    })
    .join("");
  const reviewsEl = $("clientPortalReviews");
  if (reviewsEl) {
    reviewsEl.innerHTML = reviewBlocks
      ? `<h3 class="buyer-section-title">Отзывы о продавцах</h3>${reviewBlocks}`
      : "";
    reviewsEl.classList.toggle("hidden", !reviewBlocks);
  }
  const summary = computeBuyerPortalSummary(contracts);
  const alertsHtml = renderBuyerOverdueAlertsHTML(contracts);
  const summaryEl = $("clientPortalSummary");
  if (summaryEl) {
    summaryEl.innerHTML = contracts.length ? renderBuyerPortalSummaryHTML(summary) : "";
    summaryEl.classList.toggle("hidden", !contracts.length);
  }
  const alertsEl = $("clientPortalAlerts");
  if (alertsEl) {
    alertsEl.innerHTML = alertsHtml;
    alertsEl.classList.toggle("hidden", !alertsHtml);
  }
  $("clientPortalPanel").innerHTML = contracts.length
    ? contracts.map((row) => renderBuyerContractCardHTML(row)).join("")
    : `<div class="empty">Пока нет рассрочек. Если продавец прислал ссылку — откройте её или дождитесь оформления договора.</div>`;
  initStarRatingPickers($("clientPortalPanel"));
  initStarRatingPickers(reviewsEl);
  document.querySelectorAll(".seller-review-form").forEach((form) => {
    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      const data = formData(form);
      try {
        await api("/api/client/seller-reviews", {
          method: "POST",
          body: JSON.stringify({
            merchant_id: form.dataset.merchantId,
            rating: numberOrZero(data.rating),
            text: data.text,
          }),
        });
        showToast("Отзыв о продавце сохранён", "success");
        await refreshAll();
      } catch (error) {
        showToast(error.message, "danger");
      }
    });
  });
  document.querySelectorAll("[data-pay-installment]").forEach((button) => {
    button.addEventListener("click", () => {
      const [contractId, scheduleId] = button.dataset.payInstallment.split(":");
      payClientInstallment(contractId, scheduleId);
    });
  });
}

function renderScoringClients() {
  $("scoringClient").innerHTML = state.clients
    .map((client) => `<option value="${client.id}">${client.first_name} ${client.last_name} · ${formatClientEmail(client.email)}</option>`)
    .join("");
}

function bindContractButtons() {
  document.querySelectorAll("[data-open-contract]").forEach((button) => {
    button.addEventListener("click", async () => {
      state.selectedContractId = button.dataset.openContract;
      localStorage.setItem("installment_contract", state.selectedContractId);
      navigate("contracts");
      await loadContractDetail();
      await renderSchedule();
    });
  });
}

async function loadContractDetail() {
  if (!state.selectedContractId) {
    state.contractDetail = null;
    renderContractDetail();
    return;
  }
  const [detail, audit] = await Promise.all([
    api(`/api/contracts/${state.selectedContractId}/detail`),
    api(`/api/contracts/${state.selectedContractId}/audit`).catch(() => []),
  ]);
  state.contractDetail = detail;
  state.contractAudit = Array.isArray(audit) ? audit : [];
  renderContractDetail();
}

function renderContractDetail() {
  const badge = $("contractDetailBadge");
  const panel = $("contractDetailPanel");
  if (!state.contractDetail) {
    badge.textContent = "Не выбран";
    badge.className = "pill neutral";
    panel.className = "empty";
    panel.textContent = "Нажмите на договор, чтобы открыть все связанные данные.";
    return;
  }
  const { contract, client, product, merchant, investor, investors, payments, schedule, guarantor } = state.contractDetail;
  const auditRows = state.contractAudit || [];
  const canEditContract = canTeam("contract_write");
  const scheduleItems = schedule || [];
  const schedulePaid = scheduleItems.filter((item) => item.status === "paid").length;
  const investorRows = (investors?.length ? investors : contract.investor_allocations || []).map((row) => {
    const name = row.name || state.investors.find((item) => item.id === row.investor_id)?.name || shortId(row.investor_id);
    const label = row.income_label || (row.income_mode === "fixed_amount" ? `выплата до ${money(row.fixed_income_amount)}` : `доход ${row.income_percent ?? 100}%`);
    return `<li>${name} — ${money(row.amount)} · ${label}</li>`;
  });
  const existingReview = contractReview(contract.id);
  const clientReviews = (state.clientReviews || []).filter((review) => review.client_id === client?.id);
  badge.textContent = contract.number;
  badge.className = "pill success";
  panel.className = "list";
  const gPhones = guarantor?.phones?.length ? guarantor.phones : guarantor?.phone ? [guarantor.phone] : [];
  const guarantorName = [guarantor?.first_name, guarantor?.last_name].filter(Boolean).join(" ").trim();
  panel.innerHTML = `
    <div class="grid two contract-detail-grid">
      <div class="item">
        <div class="item-row"><strong>Клиент</strong>${canTeam("client_write") ? `<button type="button" data-edit-client="${client?.id}" class="secondary">Редактировать</button>` : ""}</div>
        <p>${client?.first_name || ""} ${client?.last_name || ""}</p>
        <p>Телефоны: ${(client?.phones?.length ? client.phones : client?.phone ? [client.phone] : []).join(", ") || "-"}</p>
        <p>Паспорт: ${client?.passport || "-"}</p>
        <p>Адрес: ${client?.address || client?.registration_address || "-"}</p>
        <div class="account">
          ${client?.phone ? `<a class="pill success" href="tel:${client.phone}">Позвонить</a><a class="pill success" href="https://wa.me/${client.phone.replace(/\\D/g, "")}" target="_blank" rel="noopener">WhatsApp</a><a class="pill success" href="https://t.me/+${client.phone.replace(/\\D/g, "")}" target="_blank" rel="noopener">Telegram</a>` : ""}
          ${client?.email ? `<a class="pill neutral" href="mailto:${client.email}">Email</a>` : ""}
        </div>
      </div>
      <div class="item">
        <div class="item-row"><strong>Товар</strong>${canTeam("product_write") ? `<button type="button" data-edit-product="${product?.id}" class="secondary">Редактировать</button>` : ""}</div>
        <p>${product?.name || "-"}</p>
        ${
          contractCostPrice(product) > 0
            ? `<p>Себестоимость (цена): ${money(product.cost)} ${product?.currency || "RUB"}</p>`
            : `<p class="muted">Себестоимость (цена): не указана</p>`
        }
        <p>Рассрочка (кол. 57): ${money(contractSellingPrice(contract, product))} ${product?.currency || "RUB"}</p>
        <p>Наценки по срокам: ${(product?.installment_terms || []).map((term) => `${term.months} мес. ${term.markup_percent}%`).join(", ") || "-"}</p>
      </div>
      <div class="item">
        <div class="item-row"><strong>Продавец</strong>${canTeam("settings") ? `<button type="button" data-edit-merchant="${merchant?.id}" class="secondary">Редактировать</button>` : ""}</div>
        <p>${merchant?.name || "-"}</p>
        <p>${merchant?.phone || ""} ${merchant?.email || ""}</p>
      </div>
      <div class="item">
        <div class="item-row"><strong>Инвесторы</strong>${investor ? `<button type="button" data-edit-investor="${investor.id}" class="secondary">Редактировать</button>` : ""}</div>
        ${
          investorRows.length
            ? `<ul class="investor-detail-list">${investorRows.join("")}</ul><p class="muted">Всего вложено ${money(contract.investor_funded)} (${contract.investor_share || 0}% тела)</p>`
            : `<p>Без инвестора</p>`
        }
      </div>
    </div>
    <div class="item contract-guarantor-card">
      <details class="guarantor-details">
        <summary class="guarantor-details-summary">
          <strong>Поручитель</strong>
          <span class="muted">${guarantorName || "не указан"}</span>
        </summary>
        ${canEditContract ? `<form id="guarantorEditForm" class="form guarantor-edit-form">` : `<div class="guarantor-readonly muted">`}
          <div class="grid two">
            <label>Имя<input name="first_name" value="${escapeHtml(guarantor?.first_name || "")}" /></label>
            <label>Фамилия<input name="last_name" value="${escapeHtml(guarantor?.last_name || "")}" /></label>
          </div>
          <div id="guarantorEditPhonesWrap" class="phones-wrap guarantor-phones-grid"></div>
          <button type="button" class="secondary" id="addGuarantorEditPhoneBtn">+ Телефон</button>
          <p class="muted guarantor-form-hint">Не более 5 телефонов · один паспорт · одна прописка</p>
          <div class="grid two">
            <label>Паспорт<input name="passport" value="${escapeHtml(guarantor?.passport || "")}" /></label>
            <label>Кем выдан<input name="passport_issued_by" value="${escapeHtml(guarantor?.passport_issued_by || "")}" /></label>
            <label>Дата выдачи<input name="passport_issue_date" value="${escapeHtml(guarantor?.passport_issue_date || "")}" /></label>
            <label class="grid-span-2">Прописка<textarea name="registration_address" rows="2">${escapeHtml(guarantor?.registration_address || "")}</textarea></label>
          </div>
          ${canEditContract ? `<button type="submit">Сохранить поручителя</button>` : ""}
        ${canEditContract ? `</form>` : `</div>`}
      </details>
    </div>
    <div class="item">
      <strong>Журнал изменений</strong>
      <div class="list section-gap">
        ${
          auditRows.length
            ? auditRows
                .map((row) => {
                  const who = row.user_name || row.user_email || row.user_id || "—";
                  const when = row.created_at ? formatDateTime(row.created_at) : "";
                  const action = AUDIT_ACTION_LABELS[row.action] || row.action;
                  return `<div class="item"><div class="item-row"><strong>${escapeHtml(action)}</strong><span class="muted">${escapeHtml(when)}</span></div><p>${escapeHtml(row.message || "")}</p><span class="muted">${escapeHtml(who)}</span></div>`;
                })
                .join("")
            : '<div class="empty">Пока нет записей (создание договора, платежи и правки появятся здесь).</div>'
        }
      </div>
    </div>
    <div class="item">
      <div class="item-row">
        <strong>Финансы договора</strong>
        <button type="button" class="secondary" id="printContractBtn">Печать</button>
      </div>
      ${renderContractFinanceLines(contract, product)}
      <p class="muted contract-finance-meta">Срок: ${contract.term_months} мес. · платёж ${money(contract.monthly_payment)} ${contract.currency}</p>
      <p class="muted contract-finance-meta">По графику: ${scheduleItems.length} платеж(ей) · отмечено оплаченными ${schedulePaid}${schedulePaid !== (payments?.length || 0) ? ` · записей в учёте ${payments?.length || 0}` : ""}</p>
      ${contract.notes ? `<p class="muted">${escapeHtml(contract.notes)}</p>` : ""}
    </div>
    <div class="item" id="contractMessagesBlock">
      <div class="item-row">
        <strong>Сообщения клиенту</strong>
        <span class="muted">WhatsApp / Telegram</span>
      </div>
      <div class="account section-gap">
        <button type="button" class="secondary" data-load-messages="${contract.id}">Загрузить шаблоны</button>
        <button type="button" class="secondary hidden" id="contractCopyWhatsAppBtn">Копировать WA</button>
        <button type="button" class="secondary hidden" id="contractCopyTelegramBtn">Копировать TG</button>
        <a class="pill success hidden" id="contractWhatsAppLink" target="_blank" rel="noopener">WhatsApp</a>
      </div>
      <pre id="contractMessagePreview" class="message-template muted">Нажмите «Загрузить шаблоны»</pre>
    </div>
    ${
      contract.status === "completed"
        ? existingReview
          ? `<div class="item"><strong>Ваш отзыв о клиенте</strong><p>Оценка: <span class="star-rating">${formatStarRating(existingReview.rating)}</span></p><p>${existingReview.text || "Без комментария"}</p></div>`
          : `<div class="item">
              <strong>Отзыв о клиенте</strong>
              <form id="clientReviewForm" class="form section-gap">
                <input type="hidden" name="client_id" value="${client?.id || ""}" />
                <input type="hidden" name="contract_id" value="${contract.id}" />
                ${starRatingPickerHTML({ value: 5, allowZero: true })}
                <label>Комментарий<textarea name="text" placeholder="Как прошла сделка с клиентом"></textarea></label>
                <button type="submit">Оставить отзыв</button>
              </form>
            </div>`
        : ""
    }
    ${
      clientReviews.length
        ? `<div class="item"><strong>Отзывы других продавцов</strong>${clientReviews
            .filter((review) => review.contract_id !== contract.id)
            .map((review) => `<p><span class="star-rating">${formatStarRating(review.rating)}</span> · ${review.text || "без комментария"}</p>`)
            .join("") || "<p class='muted'>Пока только ваш отзыв.</p>"}</div>`
        : ""
    }
  `;
  bindEditButtons();
  initStarRatingPickers(panel);
  renderGuarantorEditPhoneInputs(gPhones);
  $("addGuarantorEditPhoneBtn")?.addEventListener("click", () => {
    const phones = collectGuarantorPhonesFromForm();
    if (phones.length >= 5) {
      showToast("Не более 5 телефонов", "warning");
      return;
    }
    const wrap = $("guarantorEditPhonesWrap");
    if (!wrap) return;
    wrap.insertAdjacentHTML(
      "beforeend",
      `<label>Телефон ${phones.length + 1}<input data-guarantor-phone type="tel" placeholder="+7..." /></label>`,
    );
  });
  if (!canEditContract) {
    renderGuarantorEditPhoneInputs(gPhones);
    bindEditButtons();
    initStarRatingPickers(panel);
    $("clientReviewForm")?.addEventListener("submit", submitClientReview);
    $("printContractBtn")?.addEventListener("click", printContractDetail);
    document.querySelector("[data-load-messages]")?.addEventListener("click", () => {
      loadContractMessages(contract.id, true).catch((error) => showToast(error.message, "danger"));
    });
    return;
  }
  $("guarantorEditForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    const phones = collectGuarantorPhonesFromForm();
    if (phones.length > 5) {
      showToast("Не более 5 телефонов", "warning");
      return;
    }
    try {
      await api(`/api/contracts/${contract.id}/guarantor`, {
        method: "PUT",
        body: JSON.stringify({
          first_name: data.first_name,
          last_name: data.last_name,
          phones,
          phone: phones[0] || "",
          passport: data.passport,
          passport_issued_by: data.passport_issued_by,
          passport_issue_date: data.passport_issue_date,
          registration_address: data.registration_address,
        }),
      });
      showToast("Поручитель сохранён", "success");
      await loadContractDetail();
    } catch (error) {
      if (handleSubscriptionError(error)) return;
      showToast(error.message, "danger");
    }
  });
  $("clientReviewForm")?.addEventListener("submit", submitClientReview);
  $("printContractBtn")?.addEventListener("click", printContractDetail);
  document.querySelector("[data-load-messages]")?.addEventListener("click", () => {
    loadContractMessages(contract.id, true).catch((error) => showToast(error.message, "danger"));
  });
}

async function loadFinanceData() {
  return withLoading("Загрузка финансов…", async () => {
  const month = $("dealMonthFilter")?.value || "";
  const [cash, cards, deals] = await Promise.all([
    api("/api/finance/cash"),
    api("/api/finance/cards"),
    api(`/api/finance/deals${month ? `?month=${month}` : ""}`),
  ]);
  state.cashOverview = cash;
  state.cardOverview = cards;
  state.dealAnalytics = deals;
  renderFinance();
  renderMessageContractSelect();
  });
}

function setFinanceTab(tab) {
  state.financeTab = tab;
  document.querySelectorAll("[data-finance-tab]").forEach((button) => {
    button.classList.toggle("active", button.dataset.financeTab === tab);
  });
  const panels = {
    cash: "financePanelCash",
    cards: "financePanelCards",
    deals: "financePanelDeals",
    messages: "financePanelMessages",
  };
  Object.entries(panels).forEach(([key, id]) => {
    $(id)?.classList.toggle("hidden", key !== tab);
  });
  if (tab === "messages") {
    const contractId = $("messageContractSelect")?.value;
    if (contractId) {
      loadContractMessages(contractId, false).catch((error) => showToast(error.message, "danger"));
    }
  }
}

function renderFinance() {
  renderCashPanel();
  renderCardsPanel();
  renderDealsPanel();
}

function statCard(label, value, intLike) {
  return `<div class="investor-stat-card"><span class="muted">${label}</span><strong>${intLike ? formatAmount(value, 0) : money(value)}</strong></div>`;
}

function renderCashPanel() {
  const o = state.cashOverview;
  if (!o || !$("cashMetrics")) return;
  $("cashOpeningBalance").value = Number(o.opening_balance || 0);
  $("cashMetrics").innerHTML = [
    statCard("Касса", o.balance, false),
    statCard("Взяли", o.taken, false),
    statCard("Положили", o.deposited, false),
    statCard("Сегодня (план)", o.today_plan_amount, false),
    statCard("Сегодня (факт)", o.today_fact_amount, false),
    statCard("Активных дог.", o.contracts_active, true),
  ].join("");
  const kindLabel = { in: "Положили", out: "Взяли", transfer: "Перевод" };
  $("cashEntriesList").innerHTML =
    (o.entries || [])
      .map(
        (entry) => `
        <div class="item">
          <div class="item-row">
            <strong>${kindLabel[entry.kind] || entry.kind}</strong>
            <span>${money(entry.amount)}</span>
          </div>
          <span class="muted">${new Date(entry.created_at).toLocaleString("ru-RU")}${entry.description ? ` · ${escapeHtml(entry.description)}` : ""}</span>
        </div>
      `,
      )
      .join("") || `<div class="empty">Операций по кассе пока нет.</div>`;
}

function renderCardsPanel() {
  const o = state.cardOverview;
  if (!o || !$("cardMetrics")) return;
  $("cardMetrics").innerHTML = [
    statCard("Приход", o.total_income, false),
    statCard("Расход", o.total_expense, false),
    statCard("Переводы", o.total_transfers, false),
    statCard("Итого", o.net, false),
  ].join("");
  $("cardEntriesTable").innerHTML = `
    <table>
      <thead><tr><th>Дата</th><th>Карта</th><th>Прибыль</th><th>Расход</th><th>Переводы</th><th>Прим.</th></tr></thead>
      <tbody>
        ${(o.entries || [])
          .map(
            (e) => `<tr>
              <td>${e.date}</td>
              <td>${escapeHtml(e.card_label || "—")}</td>
              <td>${money(e.income)}</td>
              <td>${money(e.expense)}</td>
              <td>${money(e.transfers)}</td>
              <td>${escapeHtml(e.notes || "")}</td>
            </tr>`,
          )
          .join("")}
      </tbody>
    </table>
  ` || `<div class="empty">Записей по картам нет.</div>`;
}

function renderDealsPanel() {
  const data = state.dealAnalytics;
  if (!data || !$("dealAnalyticsTable")) return;
  const totals = data.totals || {};
  $("dealTotals").innerHTML = [
    statCard("Сделок", totals.contracts, true),
    statCard("Доход", totals.revenue, false),
    statCard("Себестоимость", totals.cost, false),
    `<div class="investor-stat-card"><span class="muted">Маржа %</span><strong>${formatAmount(totals.margin_percent || 0, 1)}%</strong></div>`,
  ].join("");
  $("dealAnalyticsTable").innerHTML = `
    <table>
      <thead>
        <tr>
          <th>№</th><th>Клиент</th><th>Товар</th><th>Дата</th>
          <th>Доход</th><th>Себест.</th><th>%</th><th>Взнос</th><th>Остаток</th><th>Статус</th>
        </tr>
      </thead>
      <tbody>
        ${(data.rows || [])
          .map(
            (row) => `<tr>
              <td>${escapeHtml(row.number)}</td>
              <td>${escapeHtml(row.client_name)}</td>
              <td>${escapeHtml(row.product_name)}</td>
              <td>${row.deal_date}</td>
              <td>${money(row.revenue)}</td>
              <td>${money(row.cost)}</td>
              <td>${formatAmount(row.margin_percent, 1)}%</td>
              <td>${money(row.discount)}</td>
              <td>${money(row.remaining_amount)}</td>
              <td>${pill(row.status)}</td>
            </tr>`,
          )
          .join("")}
      </tbody>
    </table>
  `;
}

function renderMessageContractSelect() {
  const select = $("messageContractSelect");
  if (!select) return;
  const prev = select.value;
  select.innerHTML = `<option value="">— выберите договор —</option>${state.contracts
    .map((c) => {
      const client = state.clients.find((cl) => cl.id === c.client_id);
      const label = `${c.number} · ${client ? `${client.first_name} ${client.last_name}` : ""}`.trim();
      return `<option value="${c.id}">${escapeHtml(label)}</option>`;
    })
    .join("")}`;
  if (prev) select.value = prev;
}

async function loadContractMessages(contractId, inCard) {
  if (!contractId) return;
  const data = await api(`/api/finance/messages/${contractId}`);
  state.contractMessages = data;
  if (inCard) {
    const preview = $("contractMessagePreview");
    if (preview) preview.textContent = data.whatsapp || "";
    const waBtn = $("contractCopyWhatsAppBtn");
    const tgBtn = $("contractCopyTelegramBtn");
    const waLink = $("contractWhatsAppLink");
    waBtn?.classList.remove("hidden");
    tgBtn?.classList.remove("hidden");
    const client = state.clients.find((c) => c.id === state.contractDetail?.contract?.client_id);
    if (client?.phone && waLink) {
      const phone = client.phone.replace(/\D/g, "");
      waLink.href = `https://wa.me/${phone}?text=${encodeURIComponent(data.whatsapp || "")}`;
      waLink.classList.remove("hidden");
    }
    waBtn?.replaceWith(waBtn.cloneNode(true));
    tgBtn?.replaceWith(tgBtn.cloneNode(true));
    $("contractCopyWhatsAppBtn")?.addEventListener("click", () => copyText(data.whatsapp));
    $("contractCopyTelegramBtn")?.addEventListener("click", () => copyText(data.telegram));
  }
  if ($("whatsappTemplate")) $("whatsappTemplate").textContent = data.whatsapp || "";
  if ($("telegramTemplate")) $("telegramTemplate").textContent = data.telegram || "";
  const client = state.clients.find((c) => c.id === state.contracts.find((x) => x.id === contractId)?.client_id);
  const waOpen = $("whatsappOpenLink");
  if (waOpen && client?.phone) {
    const phone = client.phone.replace(/\D/g, "");
    waOpen.href = `https://wa.me/${phone}?text=${encodeURIComponent(data.whatsapp || "")}`;
    waOpen.classList.remove("hidden");
  } else if (waOpen) {
    waOpen.classList.add("hidden");
  }
  const tgOpen = $("telegramOpenLink");
  if (tgOpen && client?.phone) {
    const phone = client.phone.replace(/\D/g, "");
    tgOpen.href = `https://t.me/+${phone}`;
    tgOpen.classList.remove("hidden");
  } else if (tgOpen) {
    tgOpen.classList.add("hidden");
  }
}

function copyText(text) {
  if (!text) return;
  navigator.clipboard.writeText(text).then(
    () => showToast("Скопировано", "success"),
    () => showToast("Не удалось скопировать", "danger"),
  );
}

function showPayInputModal(scheduleId, defaultAmount) {
  const fmt = (v) => (v / 100).toFixed(2).replace(".", ",");
  const defaultRubles = (defaultAmount / 100).toFixed(2);

  const overlay = document.createElement("div");
  overlay.className = "pay-modal-overlay";
  overlay.innerHTML = `
    <div class="pay-modal" role="dialog" aria-modal="true">
      <h3>Принять оплату</h3>
      <p class="pay-modal-sub">Введите сумму, полученную от клиента</p>
      <input class="pay-modal-input" type="number" min="0" step="0.01"
             value="${defaultRubles}" inputmode="decimal" />
      <p class="pay-modal-hint">По графику: ${fmt(defaultAmount)} ₽ · можно ввести больше</p>
      <div class="pay-modal-actions">
        <button type="button" class="pay-modal-cancel">Отмена</button>
        <button type="button" class="pay-modal-confirm">Продолжить</button>
      </div>
    </div>
  `;
  document.body.appendChild(overlay);

  const input = overlay.querySelector(".pay-modal-input");
  const confirmBtn = overlay.querySelector(".pay-modal-confirm");
  const cancelBtn = overlay.querySelector(".pay-modal-cancel");

  requestAnimationFrame(() => { input.focus(); input.select(); });

  const close = () => overlay.remove();

  cancelBtn.addEventListener("click", close);
  overlay.addEventListener("click", (e) => { if (e.target === overlay) close(); });

  confirmBtn.addEventListener("click", () => {
    const rubles = parseFloat(input.value.replace(",", "."));
    if (!rubles || rubles <= 0) return;
    const amount = Math.round(rubles * 100);
    close();
    if (amount > defaultAmount) {
      showPayModeModal(scheduleId, amount);
    } else {
      submitPayment(scheduleId, amount, "next_month");
    }
  });

  input.addEventListener("keydown", (e) => {
    if (e.key === "Enter") confirmBtn.click();
    if (e.key === "Escape") close();
  });
}

function showPayModeModal(scheduleId, amount) {
  const overlay = document.createElement("div");
  overlay.className = "pay-modal-overlay";
  overlay.innerHTML = `
    <div class="pay-modal" role="dialog" aria-modal="true">
      <h3>Переплата</h3>
      <p class="pay-modal-sub">Клиент платит больше ежемесячного платежа. Как применить остаток?</p>
      <div class="pay-mode-options">
        <button type="button" class="pay-mode-option" data-mode="next_month">
          <span class="pay-mode-icon">📅</span>
          <div>
            <strong>Зачислить на следующий месяц</strong>
            <span>Следующий платёж уменьшится на сумму переплаты</span>
          </div>
        </button>
        <button type="button" class="pay-mode-option" data-mode="reduce_term">
          <span class="pay-mode-icon">⚡</span>
          <div>
            <strong>Сократить срок договора</strong>
            <span>Закрыть следующие месяцы вперёд, уменьшив срок рассрочки</span>
          </div>
        </button>
      </div>
      <div class="pay-modal-actions">
        <button type="button" class="pay-modal-cancel">Отмена</button>
      </div>
    </div>
  `;
  document.body.appendChild(overlay);

  const close = () => overlay.remove();
  overlay.querySelector(".pay-modal-cancel").addEventListener("click", close);
  overlay.addEventListener("click", (e) => { if (e.target === overlay) close(); });

  overlay.querySelectorAll(".pay-mode-option").forEach((btn) => {
    btn.addEventListener("click", () => {
      close();
      submitPayment(scheduleId, amount, btn.dataset.mode);
    });
  });
}

async function submitPayment(scheduleId, amount, overpaymentMode) {
  try {
    await api("/api/payments", {
      method: "POST",
      body: JSON.stringify({
        contract_id: state.selectedContractId,
        schedule_id: scheduleId,
        amount,
        method: "manual",
        overpayment_mode: overpaymentMode,
      }),
    });
    showToast("Платеж записан", "success");
    await refreshAll();
  } catch (error) {
    showToast(`Ошибка: ${error.message}`, "danger");
  }
}

function printContractDetail() {
  const detail = state.contractDetail;
  if (!detail) return;
  const { contract, client, product, merchant, schedule } = detail;
  const scheduleRows = (schedule || [])
    .map(
      (item) =>
        `<tr><td>${item.installment_number}</td><td>${item.due_date}</td><td>${money(item.total_amount)}</td><td>${item.status}</td></tr>`,
    )
    .join("");
  const html = `<!doctype html><html lang="ru"><head><meta charset="utf-8"><title>Договор ${escapeHtml(contract.number)}</title>
    <style>body{font-family:system-ui,sans-serif;padding:24px;color:#111}h1{font-size:20px}table{width:100%;border-collapse:collapse;margin-top:16px}td,th{border:1px solid #ccc;padding:8px;text-align:left}th{background:#f4f4f4}</style></head><body>
    <h1>Договор рассрочки ${escapeHtml(contract.number)}</h1>
    <p><strong>Покупатель:</strong> ${escapeHtml(`${client?.first_name || ""} ${client?.last_name || ""}`)}</p>
    <p>Телефон: ${escapeHtml(client?.phone || "—")} · Паспорт: ${escapeHtml(client?.passport || "—")}</p>
    <p>Адрес: ${escapeHtml(client?.address || client?.registration_address || "—")}</p>
    <p><strong>Товар:</strong> ${escapeHtml(product?.name || "—")}</p>
    <p>Себестоимость: ${contractCostPrice(product) > 0 ? `${money(product.cost)} ₽` : "—"} · рассрочка ${money(contractSellingPrice(contract, product))} ₽</p>
    <p>Первый взнос: ${money(contract.down_payment)} ₽ · к оплате в рассрочку ${money(contract.total_amount)} ₽</p>
    <p>Оплачено: ${money(contract.total_paid)} ₽ · остаток ${money(contract.remaining_amount)} ₽ · срок ${contract.term_months} мес.</p>
    <p><strong>Продавец:</strong> ${escapeHtml(merchant?.name || "—")}</p>
    ${contract.notes ? `<p><strong>Заметки:</strong> ${escapeHtml(contract.notes)}</p>` : ""}
    <h2>График платежей</h2>
    <table><thead><tr><th>№</th><th>Дата</th><th>Сумма</th><th>Статус</th></tr></thead><tbody>${scheduleRows}</tbody></table>
    </body></html>`;
  const win = window.open("", "_blank", "noopener,noreferrer");
  if (!win) {
    showToast("Разрешите всплывающие окна для печати", "warning");
    return;
  }
  win.document.write(html);
  win.document.close();
  win.focus();
  win.print();
}

async function submitClientReview(event) {
  event.preventDefault();
  const data = formData(event.target);
  try {
    await api(`/api/clients/${data.client_id}/reviews`, {
      method: "POST",
      body: JSON.stringify({
        contract_id: data.contract_id,
        rating: numberOrZero(data.rating),
        text: data.text,
      }),
    });
    await refreshAll();
    await loadContractDetail();
    showToast("Отзыв сохранён", "success");
  } catch (error) {
    showToast(`Ошибка отзыва: ${error.message}`, "danger");
  }
}

async function renderSchedule() {
  const badge = $("selectedContractBadge");
  if (!state.selectedContractId) {
    badge.textContent = "Не выбран";
    badge.className = "pill neutral";
    $("schedulePanel").innerHTML = "Выберите договор в списке.";
    $("schedulePanel").className = "table-wrap empty";
    return;
  }
  const contract = state.contracts.find((item) => item.id === state.selectedContractId);
  badge.textContent = contract ? contract.number : shortId(state.selectedContractId);
  badge.className = "pill success";
  if (!state.contractDetail || state.contractDetail.contract?.id !== state.selectedContractId) {
    await loadContractDetail();
  }
  const schedule = await api(`/api/contracts/${state.selectedContractId}/schedule`);
  $("schedulePanel").className = "table-wrap";
  $("schedulePanel").innerHTML = `
    <table>
      <thead>
        <tr>
          <th>#</th><th>Дата</th><th>Сумма</th><th>Оплачено</th><th>Пеня</th><th>Статус</th><th>Действие</th>
        </tr>
      </thead>
      <tbody>
        ${schedule
          .map((item) => {
            const due = item.total_amount + item.penalty_amount - item.paid_amount;
            return `
              <tr>
                <td>${item.installment_number}</td>
                <td>${item.due_date}</td>
                <td>${money(item.total_amount)} ${item.currency}</td>
                <td>${money(item.paid_amount)}</td>
                <td>${money(item.penalty_amount)}</td>
                <td>${pill(item.status)}</td>
                <td>${item.status === "paid" ? "Оплачен" : `<button data-pay="${item.id}" data-amount="${due}">Оплатить ${money(due)}</button>`}</td>
              </tr>
            `;
          })
          .join("")}
      </tbody>
    </table>
  `;
  document.querySelectorAll("[data-pay]").forEach((button) => {
    button.addEventListener("click", () => {
      showPayInputModal(button.dataset.pay, Number(button.dataset.amount) || 0);
    });
  });
}

function table(headers, rows, emptyText) {
  if (!rows.length) return `<div class="empty">${emptyText}</div>`;
  return `
    <table>
      <thead><tr>${headers.map((header) => `<th>${header}</th>`).join("")}</tr></thead>
      <tbody>${rows.map((row) => `<tr>${row.map((cell) => `<td>${cell}</td>`).join("")}</tr>`).join("")}</tbody>
    </table>
  `;
}

function bindNavigation() {
  if (bindNavigation.bound) return;
  bindNavigation.bound = true;
  document.addEventListener("click", (event) => {
    const pageBtn = event.target.closest("[data-page]");
    if (pageBtn?.closest("#nav")) {
      navigate(pageBtn.dataset.page);
      closeMobileNav();
      return;
    }
    const goBtn = event.target.closest("[data-go]");
    if (goBtn) {
      navigate(goBtn.dataset.go);
    }
  });
}

function bindAuthTabs() {
  document.querySelectorAll("[data-auth-tab]").forEach((button) => {
    button.addEventListener("click", () => {
      document.querySelectorAll("[data-auth-tab]").forEach((tab) => tab.classList.remove("active"));
      button.classList.add("active");
      if (button.dataset.authTab === "login") showAuthForm("loginForm");
      if (button.dataset.authTab === "register") showAuthForm("registerForm");
    });
  });
  $("showForgotPassword")?.addEventListener("click", () => showAuthForm("forgotPasswordForm"));
  $("backToLogin")?.addEventListener("click", () => {
    document.querySelector('[data-auth-tab="login"]')?.click();
  });
  $("backToForgot")?.addEventListener("click", () => showAuthForm("forgotPasswordForm"));
}

function bindPasswordToggles() {
  document.querySelectorAll("[data-toggle-password]").forEach((button) => {
    button.addEventListener("click", () => {
      const input = button.parentElement.querySelector("input");
      const show = input.type === "password";
      input.type = show ? "text" : "password";
      button.textContent = show ? "Скрыть" : "Показать";
    });
  });
}

const PASSPORT_FIELD_LABELS = {
  first_name: "имя",
  last_name: "фамилия",
  passport: "паспорт",
  address: "адрес",
};

const PASSPORT_MIN_LONG_SIDE = 1500;

function bindFilePickers() {
  [
    ["passportMainPage", "passportMainPageName"],
    ["passportRegistrationPage", "passportRegistrationPageName"],
  ].forEach(([inputID, labelID]) => {
    $(inputID).addEventListener("change", async () => {
      const file = $(inputID).files[0];
      if (!file) {
        $(labelID).textContent = "Файл не выбран";
        return;
      }
      const warning = await passportImageSizeWarning(file);
      $(labelID).textContent = warning ? `${file.name} — ${warning}` : file.name;
    });
  });
  bindFileSourceButtons();
}

function triggerFileInput(inputId, source) {
  const input = $(inputId);
  if (!input) return;
  if (source === "camera") {
    input.setAttribute("capture", "environment");
  } else {
    input.removeAttribute("capture");
  }
  input.value = "";
  input.click();
}

function bindFileSourceButtons() {
  document.querySelectorAll(".file-source-btn[data-file-input]").forEach((button) => {
    button.addEventListener("click", () => {
      triggerFileInput(button.dataset.fileInput, button.dataset.fileSource || "gallery");
    });
  });
}

function passportImageSizeWarning(file) {
  return new Promise((resolve) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(url);
      const longSide = Math.max(img.naturalWidth, img.naturalHeight);
      if (longSide < PASSPORT_MIN_LONG_SIDE) {
        resolve(`мало пикселей (${longSide}), лучше от ${PASSPORT_MIN_LONG_SIDE}`);
      } else {
        resolve("");
      }
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      resolve("");
    };
    img.src = url;
  });
}

function formatPassportMissingFields(fields) {
  return (fields || []).map((key) => PASSPORT_FIELD_LABELS[key] || key).join(", ");
}

function applyPassportExtracted(extracted) {
  fillFromExtract("clientFirstName", extracted.first_name);
  fillFromExtract("clientLastName", extracted.last_name);
  fillFromExtract("clientPassport", extracted.passport);
  fillFromExtract("clientPassportIssuedBy", extracted.passport_issued_by);
  fillFromExtract("clientPassportIssueDate", extracted.passport_issue_date);
  fillFromExtract("clientAddress", extracted.address || extracted.registration_address);
}

function countPassportFilled(extracted) {
  return [
    extracted?.last_name,
    extracted?.first_name,
    extracted?.passport,
    extracted?.passport_issued_by,
    extracted?.passport_issue_date,
    extracted?.address || extracted?.registration_address,
  ].filter(Boolean).length;
}

function bindForms() {
  $("showClientRegister")?.addEventListener("click", () => showAuthForm("clientRegisterForm"));
  $("backToLoginFromClient")?.addEventListener("click", () => showAuthForm("loginForm"));

  $("clientRegisterForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const response = await api("/api/auth/register-client", {
        method: "POST",
        body: JSON.stringify(formData(event.target)),
      });
      applyAuthResponse(response);
      markFreshLogin();
      await refreshAll();
      showToast("Регистрация выполнена", "success");
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  const runLogin = async (form) => {
    if (!form) return;
    setLoginFormMessage("");
    const submitBtn = $("loginSubmitBtn");
    setButtonLoading(submitBtn, true);
    try {
      const payload = formData(form);
      const email = String(payload.email || "").trim();
      const password = String(payload.password || "");
      if (!email || !password) {
        setLoginFormMessage("Введите email и пароль.", "warning");
        return;
      }
      const mfaCode = String(payload.mfa_code || "").trim();
      const response = await api("/api/auth/login", {
        method: "POST",
        body: JSON.stringify({ email, password, mfa_code: mfaCode }),
        timeoutMs: 30000,
      });
      await finalizeLogin(response);
    } catch (error) {
      if (error.code === "mfa_required" || error.payload?.error === "mfa_required") {
        const mfaEl = $("loginMfaField");
        if (mfaEl) mfaEl.classList.remove("hidden");
        setLoginFormMessage("Введите код из приложения аутентификатора", "warning");
        return;
      }
      const msg = error.message || "Не удалось войти";
      setLoginFormMessage(msg, "danger");
      showToast(`Ошибка входа: ${msg}`, "danger", 8000);
    } finally {
      setButtonLoading(submitBtn, false);
    }
  };

  $("loginForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    event.stopPropagation();
    await runLogin(event.target);
  });

  $("forgotPasswordForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const data = formData(event.target);
      const response = await api("/api/auth/password/forgot", {
        method: "POST",
        body: JSON.stringify({ email: data.email }),
      });
      $("resetPasswordForm").querySelector('[name="email"]').value = data.email;
      showAuthForm("resetPasswordForm");
      if (response.dev_code) {
        showToast(`Код сброса (dev): ${response.dev_code}. Введите его в форме ниже.`, "neutral", 14000);
      } else {
        showToast("Если аккаунт найден, код отправлен на почту", "success", 5000);
      }
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  $("resetPasswordForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const data = formData(event.target);
      await api("/api/auth/password/reset", {
        method: "POST",
        body: JSON.stringify(data),
      });
      showAuthForm("loginForm");
      document.querySelector('[data-auth-tab="login"]')?.click();
      showToast("Пароль обновлён. Войдите с новым паролем.", "success");
    } catch (error) {
      showToast(`Ошибка сброса: ${error.message}`, "danger");
    }
  });

  $("registerForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const data = formData(event.target);
      const response = await api("/api/auth/register", {
        method: "POST",
        body: JSON.stringify({
          email: data.email,
          password: data.password,
          first_name: data.first_name,
          last_name: data.last_name,
          store_name: data.store_name,
          phone: data.phone,
        }),
      });
      state.emailDevCode = String(response.dev_code ?? response.code ?? "").trim();
      applyAuthResponse(response);
      if (response.needs_email_verification) {
        state.pendingVerifyEmail = data.email;
        markFreshLogin();
        renderEmailGate();
        const dev = response.dev_code || response.code;
        const msg = dev
          ? `Аккаунт создан. Код подтверждения (dev): ${dev}`
          : "Аккаунт создан. Подтвердите email — проверьте почту.";
        showToast(msg, dev ? "neutral" : "warning", dev ? 12000 : 5000);
      } else {
        state.emailDevCode = "";
        markFreshLogin();
        await refreshAll();
        showToast("Аккаунт продавца создан", "success");
        maybeShowTrialWelcome();
      }
    } catch (error) {
      showToast(`Ошибка регистрации: ${error.message}`, "danger");
    }
  });

  $("sendEmailCodeBtn")?.addEventListener("click", async () => {
    const form = $("bindEmailForm");
    const email = form.querySelector('[name="email"]').value.trim();
    if (!email) {
      showToast("Укажите Gmail", "danger");
      return;
    }
    try {
      const response = await api("/api/auth/email/send-code", {
        method: "POST",
        body: JSON.stringify({ email }),
      });
      state.pendingVerifyEmail = email;
      state.emailDevCode = String(response.dev_code ?? response.code ?? "").trim();
      renderEmailGate();
      const dev = response.dev_code || response.code;
      const msg = dev ? `Код отправлен на Gmail (dev): ${dev}` : "Код отправлен на Gmail";
      showToast(msg, dev ? "neutral" : "success", dev ? 12000 : 4000);
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  $("verifyEmailForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const data = formData(event.target);
      const response = await api("/api/auth/email/verify", {
        method: "POST",
        body: JSON.stringify(data),
      });
      state.pendingVerifyEmail = "";
      state.emailDevCode = "";
      applyAuthResponse(response);
      markFreshLogin();
      await refreshAll();
      showToast("Email подтверждён. Добро пожаловать!", "success");
      maybeShowTrialWelcome();
    } catch (error) {
      showToast(`Ошибка подтверждения: ${error.message}`, "danger");
    }
  });

  $("changeBindEmail")?.addEventListener("click", () => {
    state.pendingVerifyEmail = "";
    state.emailDevCode = "";
    renderEmailGate();
  });

  $("resendVerifyCodeBtn")?.addEventListener("click", async () => {
    const email = state.pendingVerifyEmail || state.user?.pending_email || $("verifyEmailForm")?.querySelector('[name="email"]')?.value?.trim();
    if (!email) {
      showToast("Email не указан", "danger");
      return;
    }
    try {
      const response = await api("/api/auth/email/send-code", {
        method: "POST",
        body: JSON.stringify({ email }),
      });
      state.emailDevCode = String(response.dev_code ?? response.code ?? "").trim();
      renderEmailGate();
      const dev = response.dev_code || response.code;
      const msg = dev ? `Код отправлен на ${email} (dev): ${dev}` : `Код отправлен на ${email}`;
      showToast(msg, dev ? "neutral" : "success", dev ? 12000 : 4000);
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  $("changePasswordForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const data = formData(event.target);
      await api("/api/auth/password/change", {
        method: "POST",
        body: JSON.stringify(data),
      });
      event.target.reset();
      showToast("Пароль изменён", "success");
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  $("yookassaSettingsForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const data = formData(event.target);
      state.yookassaSettings = await api("/api/settings/yookassa", {
        method: "PUT",
        body: JSON.stringify({
          installments_enabled: Boolean(data.installments_enabled),
          shop_id: (data.shop_id || "").trim(),
          secret_key: (data.secret_key || "").trim(),
        }),
      });
      event.target.querySelector('[name="secret_key"]').value = "";
      renderYooKassaSettingsPanel();
      showToast("Настройки ЮKassa сохранены", "success");
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  $("merchantTeamInviteForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const merchant = state.merchants[0];
    if (!merchant?.id) return;
    try {
      const data = formData(event.target);
      await api(`/api/merchants/${merchant.id}/members`, {
        method: "POST",
        body: JSON.stringify({ email: (data.email || "").trim(), role: data.role }),
      });
      event.target.reset();
      showToast("Сотрудник приглашён", "success");
      renderMerchantTeamPanel();
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  $("clientReminderSettingsForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const data = formData(event.target);
      const channels = [];
      if (data.channel_sms) channels.push("sms");
      if (data.channel_telegram) channels.push("telegram");
      if (data.channel_whatsapp) channels.push("whatsapp");
      state.clientReminderSettings = await api("/api/settings/client-reminders", {
        method: "PUT",
        body: JSON.stringify({
          enabled: Boolean(data.enabled),
          days_before: Number(data.days_before) || 0,
          channels,
          send_overdue: Boolean(data.send_overdue),
        }),
      });
      renderClientReminderSettingsPanel();
      showToast("Настройки напоминаний сохранены", "success");
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  $("telegramSettingsForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const data = formData(event.target);
      const body = {
        allowed_user_ids: (data.allowed_user_ids || "").trim(),
        register_webhook: Boolean(data.register_webhook),
      };
      const token = (data.bot_token || "").trim();
      if (token) body.bot_token = token;
      state.telegramSettings = await api("/api/settings/telegram", {
        method: "PUT",
        body: JSON.stringify(body),
      });
      event.target.querySelector('[name="bot_token"]').value = "";
      renderTelegramSettingsPanel();
      showToast("Настройки Telegram-бота сохранены", "success");
    } catch (error) {
      showToast(`Ошибка: ${error.message}`, "danger");
    }
  });

  $("merchantForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      await api("/api/merchants", {
        method: "POST",
        body: JSON.stringify(formData(event.target)),
      });
      event.target.reset();
      await refreshAll();
      showToast("Продавец создан", "success");
    } catch (error) {
      showToast(`Ошибка продавца: ${error.message}`, "danger");
    }
  });

  $("investorForm")?.querySelectorAll('input[name="income_mode"]').forEach((input) => {
    input.addEventListener("change", () => syncInvestorIncomeModeForm($("investorForm"), input.value));
  });
  syncInvestorIncomeModeForm($("investorForm"), "profit_percent");

  $("investorEditForm")?.querySelectorAll('input[name="income_mode"]').forEach((input) => {
    input.addEventListener("change", () => syncInvestorIncomeModeForm($("investorEditForm"), input.value));
  });

  $("investorForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    const name = String(data.name || "").trim();
    const email = String(data.email || "").trim();
    const mode = data.income_mode || "profit_percent";
    if (/@example\.com$/i.test(email) || /^investor\s+one$/i.test(name)) {
      showToast("Укажите реальные имя и email (не демо-значения из подсказки формы)", "warning");
      return;
    }
    if (mode === "fixed_amount" && numberOrZero(data.fixed_income_amount) <= 0) {
      showToast("Укажите фиксированную сумму дохода", "warning");
      return;
    }
    try {
      await api("/api/investors", {
        method: "POST",
        body: JSON.stringify({
          name: data.name,
          email: data.email,
          phone: data.phone,
          balance: numberOrZero(data.balance),
          income_mode: mode,
          default_income_percent: numberOrZero(data.default_income_percent) || 100,
          fixed_income_amount: numberOrZero(data.fixed_income_amount),
        }),
      });
      event.target.reset();
      await refreshAll();
      if (state.page === "investors") {
        await loadInvestorAnalytics();
      }
      showToast("Инвестор создан", "success");
    } catch (error) {
      showToast(error.message || "Ошибка инвестора", "danger");
    }
  });

  $("productForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    try {
      await api("/api/products", {
        method: "POST",
        body: JSON.stringify({
          merchant_id: data.merchant_id,
          name: data.name,
          description: data.description,
          price: numberOrZero(data.price),
          currency: "RUB",
          min_installment_period: numberOrZero(data.min_installment_period),
          max_installment_period: numberOrZero(data.max_installment_period),
          min_down_payment: numberOrZero(data.min_down_payment),
          installment_terms: parseTerms(data.installment_terms),
        }),
      });
      await refreshAll();
      showToast("Товар создан", "success");
    } catch (error) {
      showToast(`Ошибка товара: ${error.message}`, "danger");
    }
  });

  $("addGuarantorPhoneBtn")?.addEventListener("click", () => {
    const phones = collectGuarantorPhonesFromForm();
    if (phones.length >= 5) {
      showToast("Не более 5 телефонов поручителя", "warning");
      return;
    }
    renderGuarantorPhoneInputs([...phones, ""]);
  });

  $("contractForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    if (collectGuarantorPhonesFromForm().length > 5) {
      showToast("Не более 5 телефонов поручителя", "warning");
      return;
    }
    if (state.contractWizardStep < CONTRACT_WIZARD_STEPS.length) {
      const err = validateContractWizardStep(state.contractWizardStep);
      if (err) {
        showToast(err, "warning");
        return;
      }
      setContractWizardStep(state.contractWizardStep + 1);
      return;
    }
    for (let step = 1; step < CONTRACT_WIZARD_STEPS.length; step += 1) {
      const err = validateContractWizardStep(step);
      if (err) {
        setContractWizardStep(step);
        showToast(err, "warning");
        return;
      }
    }
    if (!canCreateContract()) {
      showToast(`Пробный лимит исчерпан. Оформите тариф ${subscriptionPriceLabel()}/мес.`, "warning");
      navigate("settings");
      return;
    }
    const data = formData(event.target);
    const submitBtn = $("contractWizardSubmit");
    beginLoading("Создание договора…");
    setButtonLoading(submitBtn, true);
    try {
      const created = await api("/api/contracts", {
        method: "POST",
        body: JSON.stringify({
          client_id: canUseGlobalClientSearch() ? data.client_id : "",
          client: {
            first_name: data.client_first_name,
            last_name: data.client_last_name,
            phone: data.client_phone,
            passport: data.client_passport,
            passport_issued_by: data.client_passport_issued_by,
            passport_issue_date: data.client_passport_issue_date,
            address: data.client_address,
            seller_notes: $("contractClientSellerNotes")?.value || "",
          },
          guarantor: (() => {
            const phones = collectGuarantorPhonesFromForm();
            return {
              first_name: data.guarantor_first_name,
              last_name: data.guarantor_last_name,
              phones,
              phone: phones[0] || "",
              passport: data.guarantor_passport,
              passport_issued_by: data.guarantor_passport_issued_by,
              passport_issue_date: data.guarantor_passport_issue_date,
              registration_address: data.guarantor_registration_address,
            };
          })(),
          product_id: data.product_id,
          adhoc_product_name: data.adhoc_product_name,
          adhoc_product_price: numberOrZero(data.adhoc_product_price),
          adhoc_markup_percent: numberOrZero(data.interest_rate),
          investor_allocations: collectContractInvestorAllocations(),
          term_months: numberOrZero(data.term_months),
          down_payment: numberOrZero(data.down_payment),
          interest_rate: numberOrZero(data.interest_rate),
          credit_limit: creditLimitOrDefault(data.credit_limit),
          notes: data.notes,
        }),
      });
      const contract = created.contract || created;
      state.selectedContractId = contract.id;
      localStorage.setItem("installment_contract", contract.id);
      setLoadingMessage("Обновление списков…");
      await refreshAll({ silent: true });
      const scopeMsg =
        created.client_scope === "global_pending" || created.client_global_status === "pending"
          ? " Клиент на проверке для общей базы — вы уже можете с ним работать."
          : "";
      showToast(`Договор создан${scopeMsg}`, "success");
      navigate("contracts");
      loadContractDetail().catch((error) => showToast(error.message, "danger"));
    } catch (error) {
      if (handleSubscriptionError(error)) return;
      showToast(`Ошибка договора: ${error.message}`, "danger");
    } finally {
      setButtonLoading(submitBtn, false);
      endLoading();
    }
  });

  $("scoringForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    try {
      const result = await api("/api/scoring/check", {
        method: "POST",
        body: JSON.stringify({
          client_id: data.client_id,
          requested_amount: numberOrZero(data.requested_amount),
          credit_limit: creditLimitOrDefault(data.credit_limit),
        }),
      });
      $("scoringResult").className = "item";
      $("scoringResult").innerHTML = `
        <div class="item-row">
          <strong>${result.approved ? "Одобрено" : "Отказ"}</strong>
          ${pill(result.approved ? "active" : "cancelled")}
        </div>
        <p>Рейтинг: <b>${result.rating}</b></p>
        <p>Текущий долг: ${money(result.current_debt)}</p>
        <p>Доступный лимит: ${money(result.available_limit)}</p>
      `;
    } catch (error) {
      showToast(`Ошибка скоринга: ${error.message}`, "danger");
    }
  });

  $("investorPayoutForm")?.addEventListener("input", (event) => {
    const investor = state.investors.find((item) => item.id === $("editInvestorId")?.value);
    const preview = $("investorPayoutPreview");
    if (!investor || !preview) return;
    const amount =
      event.target?.name === "amount" ? event.target.value : $("investorPayoutForm")?.querySelector('[name="amount"]')?.value;
    preview.textContent = previewInvestorPayout(investor, amount);
  });

  $("investorPayoutForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const investorId = $("editInvestorId")?.value;
    const investor = state.investors.find((item) => item.id === investorId);
    if (!investor) return;
    const data = formData(event.target);
    const amount = numberOrZero(data.amount);
    if (amount <= 0) {
      showToast("Укажите сумму выплаты", "warning");
      return;
    }
    if (amount > numberOrZero(investor.balance)) {
      showToast(previewInvestorPayout(investor, amount), "warning");
      return;
    }
    try {
      const response = await api(`/api/investors/${investorId}/payout`, {
        method: "POST",
        body: JSON.stringify({ amount, notes: data.notes || "" }),
      });
      if (response?.investor) {
        const idx = state.investors.findIndex((item) => item.id === investorId);
        if (idx >= 0) state.investors[idx] = response.investor;
      }
      event.target.reset();
      $("investorFundsSummary").innerHTML = investorFundsHTML(response.investor || investor);
      const history = await api(`/api/investors/${investorId}/payouts`);
      renderInvestorPayoutHistory(history?.payouts || []);
      renderInvestors();
      renderInvestorStatsDetail(response.investor || investor);
      if (state.page === "investors") {
        loadInvestorAnalytics().catch(() => {});
      }
      showToast(
        `Выплачено ${money(amount)} ₽ (доход ${money(response?.payout?.from_earned)} · вложения ${money(response?.payout?.from_principal)})`,
        "success",
      );
    } catch (error) {
      showToast(error.message || "Ошибка выплаты", "danger");
    }
  });

  $("deleteInvestorBtn")?.addEventListener("click", () => {
    const investorId = $("editInvestorId")?.value;
    if (investorId) removeInvestor(investorId);
  });

  $("investorEditForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    try {
      const mode = data.income_mode || "profit_percent";
      const updated = await api(`/api/investors/${data.id}`, {
        method: "PUT",
        body: JSON.stringify({
          name: data.name,
          email: data.email,
          phone: data.phone,
          income_mode: mode,
          default_income_percent: numberOrZero(data.default_income_percent) || 100,
          fixed_income_amount: numberOrZero(data.fixed_income_amount),
        }),
      });
      const idx = state.investors.findIndex((item) => item.id === data.id);
      if (idx >= 0) state.investors[idx] = updated;
      $("investorFundsSummary").innerHTML = investorFundsHTML(updated);
      renderInvestors();
      showToast("Инвестор обновлён", "success");
      if (state.selectedContractId) await loadContractDetail();
    } catch (error) {
      showToast(`Ошибка инвестора: ${error.message}`, "danger");
    }
  });

  $("merchantEditForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    try {
      await api(`/api/merchants/${data.id}`, {
        method: "PUT",
        body: JSON.stringify({ name: data.name, email: data.email, phone: data.phone, description: data.description, active: true }),
      });
      $("merchantModal").classList.add("hidden");
      showToast("Продавец обновлен", "success");
      await refreshAll();
      if (state.selectedContractId) await loadContractDetail();
    } catch (error) {
      showToast(`Ошибка продавца: ${error.message}`, "danger");
    }
  });

  $("productEditForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    const product = state.products.find((item) => item.id === data.id);
    try {
      await api(`/api/products/${data.id}`, {
        method: "PUT",
        body: JSON.stringify({
          merchant_id: product?.merchant_id || "",
          name: data.name,
          description: data.description,
          price: numberOrZero(data.price),
          min_installment_period: numberOrZero(data.min_installment_period),
          max_installment_period: numberOrZero(data.max_installment_period),
          min_down_payment: numberOrZero(data.min_down_payment),
          installment_terms: parseTerms(data.installment_terms),
          active: true,
        }),
      });
      $("productModal").classList.add("hidden");
      showToast("Товар обновлен", "success");
      await refreshAll();
      if (state.selectedContractId) await loadContractDetail();
    } catch (error) {
      showToast(`Ошибка товара: ${error.message}`, "danger");
    }
  });

  $("clientCardEditForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    const phones = collectClientPhonesFromForm();
    if (phones.length > 5) {
      showToast("Не более 5 телефонов", "warning");
      return;
    }
    try {
      const response = await api(`/api/clients/${data.id}`, {
        method: "PUT",
        body: JSON.stringify({
          email: data.email,
          first_name: data.first_name,
          last_name: data.last_name,
          phones,
          phone: phones[0] || "",
          passport: data.passport,
          passport_issued_by: data.passport_issued_by,
          passport_issue_date: data.passport_issue_date,
          registration_address: data.registration_address,
          address: data.address,
          notes: data.notes,
          seller_notes: $("clientCardSellerNotes")?.value || "",
        }),
      });
      showToast(response.message || "Сохранено", response.pending_change ? "warning" : "success");
      await refreshAll();
      await openClientCard(data.id);
      if (state.selectedContractId) await loadContractDetail();
    } catch (error) {
      if (error.code === "subscription_required" || error.status === 402) {
        showToast(error.message || `Нужен тариф ${subscriptionPriceLabel()}/мес`, "warning");
      } else {
        showToast(`Ошибка клиента: ${error.message}`, "danger");
      }
    }
  });

  $("clientWallReviewForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    try {
      await api(`/api/clients/${data.client_id}/reviews`, {
        method: "POST",
        body: JSON.stringify({
          rating: numberOrZero(data.rating),
          text: data.text,
        }),
      });
      event.target.reset();
      $("clientWallClientId").value = data.client_id;
      updateStarPickerDisplay(event.target.querySelector(".star-rating-picker"), 5);
      showToast("Отзыв опубликован", "success");
      await refreshAll();
      if (state.selectedClientId) await openClientCard(state.selectedClientId);
    } catch (error) {
      if (error.code === "subscription_required" || error.status === 402) {
        showToast(error.message || `Нужен тариф ${subscriptionPriceLabel()}/мес`, "warning");
      } else {
        showToast(error.message, "danger");
      }
    }
  });

  $("addClientPhoneBtn")?.addEventListener("click", () => {
    const phones = collectClientPhonesFromForm();
    if (phones.length >= 5) {
      showToast("Не более 5 телефонов", "warning");
      return;
    }
    renderClientPhoneInputs([...phones, ""]);
  });

  $("importExcelForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const file = $("importExcelFile").files[0];
    if (!file) return;
    const submitBtn = event.target.querySelector('button[type="submit"]');
    const body = new FormData();
    body.append("file", file);
    beginLoading("Импорт Excel…");
    setButtonLoading(submitBtn, true);
    try {
      await ensureCSRF();
      const headers = {};
      if (csrfToken) headers["X-CSRF-Token"] = csrfToken;
      if (state.token) headers.Authorization = `Bearer ${state.token}`;
      const response = await fetch("/api/import/excel", {
        method: "POST",
        credentials: "same-origin",
        headers,
        body,
      });
      const text = await response.text();
      let data = null;
      if (text) {
        try {
          data = JSON.parse(text);
        } catch {
          throw new Error(text.slice(0, 200) || `HTTP ${response.status}`);
        }
      }
      if (!response.ok) {
        const err = new Error(translateApiError(data?.message || data?.error || "Ошибка импорта"));
        err.code = data?.error;
        err.status = response.status;
        err.payload = data;
        throw err;
      }
      setLoadingMessage("Применение на платформе…");
      $("importExcelResult").className = "item";
      if (data.format === "rasul") {
        const imp = data.imported || {};
        const warnings = (imp.warnings || []).slice(0, 8);
        $("importExcelResult").innerHTML = `
          <strong>Импорт «Расул» выполнен</strong>
          <p>Инвесторов: ${imp.investors || 0} новых${imp.investors_updated ? `, ${imp.investors_updated} обновлено` : ""} · клиентов: ${imp.clients || 0} новых, всего в базе ${imp.clients_linked ?? imp.clients ?? 0} · товаров: ${imp.products || 0} · договоров: ${imp.contracts || 0} · платежей: ${imp.payments || 0}${imp.skipped ? ` · пропущено (уже в базе): ${imp.skipped}` : ""}</p>
          ${warnings.length ? `<p class="muted">Предупреждения: ${warnings.map((w) => escapeHtml(w)).join("; ")}</p>` : ""}
        `;
      } else {
        $("importExcelResult").innerHTML = `<strong>Стандартный импорт выполнен</strong><pre>${JSON.stringify(data.imported, null, 2)}</pre>`;
      }
      await refreshAll({ silent: true });
      showToast("Excel импортирован", "success");
    } catch (error) {
      if (handleSubscriptionError(error)) return;
      showToast(`Ошибка Excel: ${translateApiError(error.message)}`, "danger", 12000);
    } finally {
      setButtonLoading(submitBtn, false);
      endLoading();
    }
  });

  mountClientWallStarRating();
}

$("logoutBtn").addEventListener("click", logout);
$("refreshBtn").addEventListener("click", () => refreshAll().then(() => showToast("Данные обновлены", "success")).catch((error) => showToast(error.message, "danger")));
$("loadNotificationsBtn").addEventListener("click", () => refreshAll().then(() => showToast("Уведомления обновлены", "success")).catch((error) => showToast(error.message, "danger")));
$("loadSupportReportsBtn")?.addEventListener("click", () =>
  loadSupportReports().then(() => showToast("Отчёты обновлены", "success")).catch((error) => showToast(translateApiError(error.message), "danger")),
);

document.querySelectorAll("[data-notification-filter]").forEach((button) => {
  button.addEventListener("click", () => {
    document.querySelectorAll("[data-notification-filter]").forEach((b) => b.classList.remove("active"));
    button.classList.add("active");
    state.notificationFilter = button.dataset.notificationFilter;
    renderNotifications();
  });
});

// Делегирование: ops-вкладки могут пересоздаваться конструктором дашборда.
document.addEventListener("click", (event) => {
  const button = event.target.closest("[data-ops-filter]");
  if (!button) return;
  document.querySelectorAll("[data-ops-filter]").forEach((b) => b.classList.remove("active"));
  button.classList.add("active");
  state.opsFilter = button.dataset.opsFilter;
  renderDashboardOpsList();
});

document.querySelectorAll("[data-finance-tab]").forEach((button) => {
  button.addEventListener("click", () => setFinanceTab(button.dataset.financeTab));
});

$("cashEntryForm")?.addEventListener("submit", async (event) => {
  event.preventDefault();
  const data = formData(event.target);
  try {
    await api("/api/finance/cash", {
      method: "POST",
      body: JSON.stringify({
        kind: data.kind,
        amount: numberOrZero(data.amount),
        description: data.description,
      }),
    });
    event.target.reset();
    await loadFinanceData();
    showToast("Операция по кассе записана", "success");
  } catch (error) {
    if (handleSubscriptionError(error)) return;
    showToast(error.message, "danger");
  }
});

$("cashOpeningForm")?.addEventListener("submit", async (event) => {
  event.preventDefault();
  const data = formData(event.target);
  try {
    await api("/api/finance/cash/opening", {
      method: "PUT",
      body: JSON.stringify({ opening_balance: numberOrZero(data.opening_balance) }),
    });
    await loadFinanceData();
    showToast("Начальный остаток сохранён", "success");
  } catch (error) {
    if (handleSubscriptionError(error)) return;
    showToast(error.message, "danger");
  }
});

$("cardEntryForm")?.addEventListener("submit", async (event) => {
  event.preventDefault();
  const data = formData(event.target);
  try {
    await api("/api/finance/cards", {
      method: "POST",
      body: JSON.stringify({
        date: data.date,
        income: numberOrZero(data.income),
        expense: numberOrZero(data.expense),
        card_label: data.card_label,
        transfers: numberOrZero(data.transfers),
        notes: data.notes,
      }),
    });
    event.target.reset();
    await loadFinanceData();
    showToast("Запись по карте добавлена", "success");
  } catch (error) {
    if (handleSubscriptionError(error)) return;
    showToast(error.message, "danger");
  }
});

$("dealMonthFilter")?.addEventListener("change", () => {
  loadFinanceData().catch((error) => showToast(error.message, "danger"));
});

$("messageContractSelect")?.addEventListener("change", () => {
  const id = $("messageContractSelect")?.value;
  if (id) loadContractMessages(id, false).catch((error) => showToast(error.message, "danger"));
});

$("copyWhatsAppBtn")?.addEventListener("click", () => copyText(state.contractMessages?.whatsapp));
$("copyTelegramBtn")?.addEventListener("click", () => copyText(state.contractMessages?.telegram));
$("extractPassportBtn").addEventListener("click", extractPassport);
$("exportExcelBtn").addEventListener("click", exportExcel);
$("contractProduct").addEventListener("change", () => {
  applySelectedProductTerms();
  updateContractInvestorTotal();
});
$("contractTermMonths")?.addEventListener("input", () => {
  updateMarkupForSelectedTerm();
  onContractTermsFieldChange();
});
$("contractTermMonths")?.addEventListener("change", () => {
  updateMarkupForSelectedTerm();
  onContractTermsFieldChange();
});
$("contractDownPayment")?.addEventListener("input", () => {
  onContractTermsFieldChange();
});
$("contractInterestRate")?.addEventListener("input", () => {
  state.contractTermsManualMarkup = true;
  renderContractTermPresets();
  onContractTermsFieldChange();
});
document.querySelector('[name="adhoc_product_price"]')?.addEventListener("input", () => {
  updateContractInvestorTotal();
  onContractTermsFieldChange();
});
$("addContractInvestorRow")?.addEventListener("click", () => {
  state.contractInvestorRows.push({ investor_id: "", amount: "", income_mode: "profit_percent", income_percent: 100, fixed_income_amount: "" });
  renderContractInvestorRows();
});
$("contractClientSearch").addEventListener("input", () => {
  if ($("contractClient")?.value) {
    $("contractClient").value = "";
    updateContractClientPickerUI();
  }
  state.clientSuggestionsExpanded = false;
  clearTimeout(searchClientsForContract.timer);
  searchClientsForContract.timer = setTimeout(searchClientsForContract, 250);
});
$("clearContractClientBtn")?.addEventListener("click", clearSelectedContractClient);
$("contractProductSearch").addEventListener("input", () => {
  $("contractProduct").value = "";
  renderProductOptions();
  applySelectedProductTerms();
});
$("contractWizardNext")?.addEventListener("click", () => {
  const err = validateContractWizardStep(state.contractWizardStep);
  if (err) {
    showToast(err, "warning");
    return;
  }
  setContractWizardStep(state.contractWizardStep + 1);
});

$("contractWizardBack")?.addEventListener("click", () => {
  setContractWizardStep(state.contractWizardStep - 1);
});

$("toggleContractFormBtn").addEventListener("click", () => openContractCreatePage());
$("closeContractFormBtn").addEventListener("click", () => closeContractCreatePage());
$("closeContractDetailBtn").addEventListener("click", closeContractDetail);
$("toggleSidebarBtn").addEventListener("click", toggleSidebar);
$("mobileMenuBtn")?.addEventListener("click", toggleMobileNav);
$("sidebarBackdrop")?.addEventListener("click", closeMobileNav);
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") closeMobileNav();
});
mobileNavMedia.addEventListener("change", () => {
  if (!isMobileViewport()) closeMobileNav();
});
$("toggleContractFiltersBtn").addEventListener("click", () => {
  state.contractFiltersOpen = !state.contractFiltersOpen;
  $("contractFilters").classList.toggle("hidden", !state.contractFiltersOpen);
});
$("contractSearch").addEventListener("input", renderContracts);
$("contractStatusFilter")?.addEventListener("change", () => {
  loadContractsPage(1).catch((err) => showToast(translateApiError(err.message), "danger"));
});
$("contractMinRemaining").addEventListener("input", renderContracts);
$("contractMaxRemaining").addEventListener("input", renderContracts);
$("contractsPrevPage")?.addEventListener("click", () => {
  const p = state.contractsPagination?.page || 1;
  if (p > 1) loadContractsPage(p - 1).catch((err) => showToast(translateApiError(err.message), "danger"));
});
$("contractsNextPage")?.addEventListener("click", () => {
  const p = state.contractsPagination?.page || 1;
  const pages = Math.ceil((state.contractsPagination?.total || 0) / contractsListPageLimit());
  if (p < pages) loadContractsPage(p + 1).catch((err) => showToast(translateApiError(err.message), "danger"));
});
let contractsListLimitSnapshot = contractsListPageLimit();
window.addEventListener("resize", () => {
  const nextLimit = contractsListPageLimit();
  if (nextLimit === contractsListLimitSnapshot) return;
  contractsListLimitSnapshot = nextLimit;
  if (state.page === "contracts" && isSellerUser() && platformReady()) {
    loadContractsPage(1).catch(() => {});
  }
});
$("paymentSearch").addEventListener("input", renderPayments);
$("paymentsPrevPage")?.addEventListener("click", () => {
  const p = state.paymentsPagination?.page || 1;
  if (p > 1) loadPaymentsPage(p - 1).catch((err) => showToast(translateApiError(err.message), "danger"));
});
$("paymentsNextPage")?.addEventListener("click", () => {
  const p = state.paymentsPagination?.page || 1;
  const pages = Math.ceil((state.paymentsPagination?.total || 0) / (state.paymentsPagination?.limit || 50));
  if (p < pages) loadPaymentsPage(p + 1).catch((err) => showToast(translateApiError(err.message), "danger"));
});
$("clientsPrevPage")?.addEventListener("click", () => {
  const p = state.clientsPagination?.page || 1;
  if (p > 1) loadClientsPage(p - 1).catch((err) => showToast(translateApiError(err.message), "danger"));
});
$("clientsNextPage")?.addEventListener("click", () => {
  const p = state.clientsPagination?.page || 1;
  const pages = Math.ceil((state.clientsPagination?.total || 0) / (state.clientsPagination?.limit || 50));
  if (p < pages) loadClientsPage(p + 1).catch((err) => showToast(translateApiError(err.message), "danger"));
});
$("closeInvestorModalBtn").addEventListener("click", () => $("investorModal").classList.add("hidden"));

$("investorForecastMonths")?.addEventListener("change", () => {
  loadInvestorAnalytics().catch((error) => showToast(error.message, "danger"));
});
$("closeMerchantModalBtn").addEventListener("click", () => $("merchantModal").classList.add("hidden"));
$("closeProductModalBtn").addEventListener("click", () => $("productModal").classList.add("hidden"));
$("closeClientCardModalBtn")?.addEventListener("click", () => $("clientCardModal")?.classList.add("hidden"));

async function exportExcel() {
  return withLoading("Формирование Excel…", async () => {
    const response = await fetch("/api/export/excel", {
      headers: state.token ? { Authorization: `Bearer ${state.token}` } : {},
    });
    if (!response.ok) {
      showToast("Не удалось скачать Excel", "danger");
      return;
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "installment-export.xlsx";
    link.click();
    URL.revokeObjectURL(url);
  });
}

async function extractPassport() {
  const main = $("passportMainPage").files[0];
  const registration = $("passportRegistrationPage").files[0];
  if (!main) {
    showToast("Загрузите разворот паспорта (фото и данные)", "danger");
    return;
  }
  if (!registration) {
    showToast("Для адреса лучше добавить страницу с пропиской", "warning");
  }
  const mainWarn = await passportImageSizeWarning(main);
  if (mainWarn) {
    showToast(`Разворот: ${mainWarn}`, "warning");
  }
  if (registration) {
    const regWarn = await passportImageSizeWarning(registration);
    if (regWarn) {
      showToast(`Прописка: ${regWarn}`, "warning");
    }
  }
  const body = new FormData();
  body.append("main_page", main);
  if (registration) {
    body.append("registration_page", registration);
  }
  $("passportResult").className = "empty";
  $("passportResult").textContent = "Распознаём паспорт…";
  const ocrBtn = $("extractPassportBtn");
  beginLoading("Распознавание паспорта…");
  setButtonLoading(ocrBtn, true);
  try {
    const response = await fetch("/api/passport/extract", {
      method: "POST",
      headers: state.token ? { Authorization: `Bearer ${state.token}` } : {},
      body,
    });
    const data = await response.json();
    if (!response.ok) {
      if (handleSubscriptionError({ message: data.message, code: data.error, status: response.status })) return;
      showToast(data.message || data.error || "Не удалось распознать паспорт", "danger");
      $("passportResult").textContent = data.message || data.error || "Ошибка распознавания";
      return;
    }
    const extracted = data.extracted || {};
    applyPassportExtracted(extracted);
    const filled = countPassportFilled(extracted);
    const missing = formatPassportMissingFields(data.missing_fields);
    const hints = (data.hints || []).join(" ");
    const docType = data.doc_type ? ` Тип документа: ${data.doc_type}.` : "";
    $("passportResult").className = "item";
    if (missing) {
      $("passportResult").innerHTML = `Заполнено полей: ${filled}. Уточните вручную: <b>${missing}</b>.${hints ? ` ${hints}` : ""}${docType}`;
    } else {
      $("passportResult").textContent = `Данные заполнены (${filled} полей). Проверьте и сохраните.${hints ? ` ${hints}` : ""}${docType}`;
    }
    showToast(filled ? "Паспорт распознан" : "Мало данных — проверьте качество фото", filled ? "success" : "warning");
  } catch (error) {
    showToast(`Ошибка: ${error.message}`, "danger");
    $("passportResult").textContent = error.message;
  } finally {
    setButtonLoading(ocrBtn, false);
    endLoading();
  }
}

function fillFromExtract(id, value) {
  if (value && $(id)) {
    $(id).value = value;
  }
}

function fillIfEmpty(id, value) {
  if (value && !$(id).value) {
    $(id).value = value;
  }
}

function mountGlobalOverlays() {
  ["toast", "trialWelcomePopup"].forEach((id) => {
    const el = document.getElementById(id);
    if (el) {
      document.body.appendChild(el);
    }
  });
}

function bindTrialNotifications() {
  $("trialNotificationBtn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    toggleTrialNotificationPanel();
  });
  $("trialNotificationPayBtn")?.addEventListener("click", () => {
    toggleTrialNotificationPanel(false);
    navigate("settings");
  });
  $("trialNotificationPanel")?.addEventListener("click", (event) => event.stopPropagation());
  document.addEventListener("click", () => toggleTrialNotificationPanel(false));
}

window.addEventListener("hashchange", () => {
  const token = publicTokenFromLocation();
  if (token) {
    renderPublicInstallmentView(token);
    return;
  }
  document.body.classList.remove("public-mode");
  const page = pageFromLocation();
  if (!isValidPage(page) || page === state.page) return;
  if (state.user && platformReady(state.user) && !canAccessPage(page, state.user)) {
    navigate(defaultPageForUser(state.user), { skipURL: true });
    return;
  }
  navigate(page, { skipURL: true });
});

function applyTheme(theme) {
  const dark = theme === "dark";
  document.documentElement.dataset.theme = dark ? "dark" : "light";
  localStorage.setItem(THEME_STORAGE_KEY, dark ? "dark" : "light");
  const toggle = $("darkModeToggle");
  if (toggle) toggle.checked = dark;
}

function initTheme() {
  const saved = localStorage.getItem(THEME_STORAGE_KEY);
  // Светлая тема по умолчанию; тёмная только если пользователь включил её в настройках.
  applyTheme(saved === "dark" ? "dark" : "light");
}

function bindThemeToggle() {
  $("darkModeToggle")?.addEventListener("change", (event) => {
    applyTheme(event.target.checked ? "dark" : "light");
  });
}

function filterCommandPages(query) {
  const q = String(query || "")
    .trim()
    .toLowerCase();
  return COMMAND_PAGES.map((item) => {
    const hay = `${item.label} ${item.hint || ""} ${item.page || ""}`.toLowerCase();
    const score = !q || hay.includes(q) ? (hay.startsWith(q) ? 2 : 1) : 0;
    return { item, score };
  })
    .filter((row) => row.score > 0)
    .map((row) => row.item);
}

function commandHitsFromSearchPayload(data) {
  const mapHit = (hit) => {
    if (hit.type === "client") {
      return {
        type: "client",
        label: hit.label,
        hint: hit.hint || "",
        page: "clients",
        clientId: hit.id,
      };
    }
    if (hit.type === "contract") {
      return {
        type: "contract",
        label: hit.label,
        hint: hit.hint || "",
        page: "contracts",
        contractId: hit.id,
      };
    }
    return null;
  };
  return [...(data?.clients || []), ...(data?.contracts || [])].map(mapHit).filter(Boolean);
}

function buildCommandIndexLocal(query) {
  const q = String(query || "")
    .trim()
    .toLowerCase();
  const items = [];
  if (!isSellerUser() && !isAdminUser()) return items;
  (state.clients || []).forEach((client) => {
    const name = `${client.first_name || ""} ${client.last_name || ""}`.trim();
    const hay = `${name} ${client.email || ""} ${client.phone || ""}`.toLowerCase();
    if (q && !hay.includes(q)) return;
    items.push({
      type: "client",
      label: name || client.email || "Клиент",
      hint: client.phone || formatClientEmail(client.email),
      page: "clients",
      clientId: client.id,
    });
  });
  (state.contracts || []).slice(0, 200).forEach((contract) => {
    const hay = `${contract.number || ""} ${contract.status || ""}`.toLowerCase();
    if (q && !hay.includes(q)) return;
    items.push({
      type: "contract",
      label: `Договор ${contract.number || contract.id}`,
      hint: contract.status || "",
      page: "contracts",
      contractId: contract.id,
    });
  });
  return items.slice(0, 8);
}

let commandSearchTimer = null;
let commandSearchSeq = 0;
let commandFocusIdx = 0;

function setCommandFocus(idx) {
  const list = $("commandPaletteResults");
  const buttons = list?.querySelectorAll("button[data-cmd-idx]");
  if (!buttons?.length) return;
  commandFocusIdx = Math.max(0, Math.min(idx, buttons.length - 1));
  buttons.forEach((btn, i) => btn.classList.toggle("focused", i === commandFocusIdx));
  buttons[commandFocusIdx]?.scrollIntoView({ block: "nearest" });
}

async function renderCommandResults(query) {
  const list = $("commandPaletteResults");
  if (!list) return;
  const q = String(query || "").trim();
  const qLower = q.toLowerCase();
  let items = filterCommandPages(q);

  if (q.length >= 2 && (isSellerUser() || isAdminUser()) && state.token) {
    list.innerHTML = `<li><span class="muted">Поиск…</span></li>`;
    const seq = ++commandSearchSeq;
    try {
      const data = await api(`/api/search?q=${encodeURIComponent(q)}&limit=8`);
      if (seq !== commandSearchSeq) return;
      items = [...items, ...commandHitsFromSearchPayload(data)];
    } catch {
      if (seq !== commandSearchSeq) return;
      items = [...items, ...buildCommandIndexLocal(q)];
    }
  } else if (q.length >= 1 && (isSellerUser() || isAdminUser())) {
    items = [...items, ...buildCommandIndexLocal(q)];
  }

  items = items
    .map((item) => {
      const hay = `${item.label} ${item.hint || ""} ${item.page || ""}`.toLowerCase();
      const score = !qLower || hay.includes(qLower) ? (hay.startsWith(qLower) ? 2 : 1) : 0;
      return { item, score };
    })
    .filter((row) => row.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, 12)
    .map((row) => row.item);
  list.innerHTML = items
    .map(
      (item, idx) => `
      <li>
        <button type="button" data-cmd-idx="${idx}" class="${idx === 0 ? "focused" : ""}">
          <span>${escapeHtml(item.label)}</span>
          <small class="muted">${escapeHtml(item.hint || item.type)}</small>
        </button>
      </li>`,
    )
    .join("");
  list.querySelectorAll("button").forEach((btn) => {
    const idx = Number(btn.dataset.cmdIdx);
    btn.addEventListener("mouseenter", () => setCommandFocus(idx));
    btn.addEventListener("click", () => runCommandItem(items[idx]));
  });
  list._commandItems = items;
  commandFocusIdx = 0;
  setCommandFocus(0);
}

function runCommandItem(item) {
  if (!item) return;
  closeCommandPalette();
  if (item.type === "page") {
    navigate(item.page);
    return;
  }
  if (item.type === "contract" && item.contractId) {
    state.selectedContractId = item.contractId;
    localStorage.setItem("installment_contract_id", item.contractId);
    navigate("contracts");
    return;
  }
  if (item.type === "client" && item.clientId) {
    navigate("clients");
    openClientCard(item.clientId);
  }
}

function openCommandPalette() {
  const root = $("commandPalette");
  const input = $("commandPaletteInput");
  if (!root || !input) return;
  root.classList.remove("hidden");
  input.value = "";
  renderCommandResults("");
  requestAnimationFrame(() => input.focus());
}

function closeCommandPalette() {
  $("commandPalette")?.classList.add("hidden");
  commandFocusIdx = 0;
}

function commandPaletteOpen() {
  return !$("commandPalette")?.classList.contains("hidden");
}

function bindCommandPalette() {
  if (bindCommandPalette.bound) return;
  bindCommandPalette.bound = true;
  document.addEventListener("keydown", (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
      event.preventDefault();
      if ($("commandPalette")?.classList.contains("hidden")) openCommandPalette();
      else closeCommandPalette();
      return;
    }
    if (event.key === "Escape" && commandPaletteOpen()) {
      event.preventDefault();
      closeCommandPalette();
    }
  });
  $("commandPaletteInput")?.addEventListener("keydown", (event) => {
    if (!commandPaletteOpen()) return;
    const list = $("commandPaletteResults");
    const items = list?._commandItems || [];
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setCommandFocus(commandFocusIdx + 1);
      return;
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      setCommandFocus(commandFocusIdx - 1);
      return;
    }
    if (event.key === "Enter" && items.length) {
      event.preventDefault();
      runCommandItem(items[commandFocusIdx] || items[0]);
    }
  });
  $("commandPaletteInput")?.addEventListener("input", (event) => {
    const value = event.target.value;
    clearTimeout(commandSearchTimer);
    commandSearchTimer = setTimeout(() => {
      renderCommandResults(value);
    }, 180);
  });
  document.querySelectorAll("[data-command-close]").forEach((el) => {
    el.addEventListener("click", closeCommandPalette);
  });
}

initTheme();
bindThemeToggle();
bindNavigation();
bindCommandPalette();
bindAuthTabs();
bindPasswordToggles();
bindFilePickers();
bindForms();
setDefaultCreditLimitInputs();
bindCreateAccountForm();
bindAccountsSearch();
bindGlobalClientSearch();
bindDashboardConstructor();
bindSupportReportsFilter();
bindTrialNotifications();
$("dismissOnboardingBtn")?.addEventListener("click", () => {
  localStorage.setItem(ONBOARDING_DISMISS_KEY, "1");
  $("onboardingPanel")?.classList.add("hidden");
  updateNavMode();
});
$("mfaEnableForm")?.addEventListener("submit", async (event) => {
  event.preventDefault();
  const code = event.target.code?.value?.trim();
  if (!code) return;
  try {
    beginLoading("Включение 2FA…");
    await api("/api/auth/mfa/enable", { method: "POST", body: JSON.stringify({ code }) });
    await refreshSession({ clearOnFailure: false });
    showToast("2FA включена", "success");
    renderMfaSettings();
  } catch (e) {
    showToast(translateApiError(e.message), "danger");
  } finally {
    endLoading();
  }
});
mountGlobalOverlays();
["click", "keydown", "scroll", "touchstart"].forEach((ev) => {
  document.addEventListener(ev, touchActivity, { passive: true });
});
applyPageToDOM(state.page);
checkApi();
loadAuthProviders();
const bootPublicToken = publicTokenFromLocation();
const bootInviteParams = inviteParamsFromLocation();
if (bootPublicToken) {
  renderPublicInstallmentView(bootPublicToken);
} else if (bootInviteParams) {
  showInviteAcceptPage(bootInviteParams.token, bootInviteParams.email);
} else {
  sanitizeURLCredentials();
  localStorage.removeItem("installment_token");
  state.token = "";
  state.user = null;
  localStorage.removeItem("installment_user");
  ensureCSRF().then(() => {
    renderShell();
    return handleOAuthReturn()
      .then(() => handlePaymentReturn())
      .then(() => refreshSession())
      .then((session) => {
        if (session?.user) {
          return refreshAll({ silent: true });
        }
        return null;
      })
      .catch((error) => {
        if (state.user) {
          showToast(`Не удалось загрузить данные: ${error.message}`, "danger");
        }
      });
  });
}
