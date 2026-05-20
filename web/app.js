const titles = {
  dashboard: "Дашборд",
  clients: "Мои клиенты",
  merchants: "Мой магазин",
  investors: "Инвесторы",
  products: "Товары",
  contracts: "Договоры",
  payments: "Платежи",
  notifications: "Уведомления",
  clientPortal: "Кабинет клиента",
  excel: "Excel",
  scoring: "Скоринг",
  accounts: "Аккаунты",
  settings: "Настройки",
};

const ADMIN_PAGES = new Set(["accounts", "settings"]);
const SELLER_PAGES = new Set([
  "dashboard",
  "clients",
  "merchants",
  "investors",
  "products",
  "contracts",
  "payments",
  "notifications",
  "excel",
  "scoring",
  "settings",
]);

const PAGE_STORAGE_KEY = "installment_page";

function defaultPageForUser(user) {
  if (user?.role === "admin") return "accounts";
  if (user?.role === "buyer") return "clientPortal";
  return "dashboard";
}

function isValidPage(page) {
  return Boolean(page && titles[page]);
}

function canAccessPage(page, user = state.user) {
  if (!isValidPage(page) || !user) return false;
  if (user.role === "admin") return ADMIN_PAGES.has(page);
  if (page === "accounts") return false;
  if (page === "clientPortal" && user.role !== "buyer") return false;
  return SELLER_PAGES.has(page) || page === "clientPortal";
}

function persistPage(page) {
  if (isValidPage(page)) {
    localStorage.setItem(PAGE_STORAGE_KEY, page);
  }
}

function pageFromLocation() {
  const hash = window.location.hash.replace(/^#\/?/, "").trim();
  if (isValidPage(hash)) {
    return hash;
  }
  const stored = localStorage.getItem(PAGE_STORAGE_KEY);
  if (isValidPage(stored)) {
    return stored;
  }
  return "dashboard";
}

function pageURL(page) {
  const base = window.location.pathname + window.location.search;
  return isValidPage(page) ? `${base}#/${page}` : base || "/";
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
  document.querySelectorAll("#nav button[data-page]").forEach((button) => {
    button.classList.toggle("active", button.dataset.page === page);
  });
  document.querySelectorAll(".page").forEach((section) => {
    section.classList.toggle("active", section.id === `page-${page}`);
  });
}

const state = {
  page: pageFromLocation(),
  token: localStorage.getItem("installment_token") || "",
  user: JSON.parse(localStorage.getItem("installment_user") || "null"),
  sidebarCollapsed: localStorage.getItem("installment_sidebar_collapsed") === "true",
  selectedContractId: localStorage.getItem("installment_contract") || "",
  users: [],
  platformUsers: [],
  clients: [],
  clientReviews: [],
  clientSearchResults: [],
  merchants: [],
  investors: [],
  investorForecastMonths: 6,
  investorOverview: null,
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
};

const $ = (id) => document.getElementById(id);

function escapeHtml(s) {
  return String(s)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function showToast(message, type = "neutral", durationMs = 3500) {
  const toast = $("toast");
  if (!toast) return;
  toast.textContent = message;
  toast.className = `toast ${type}`;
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
  const headers = { "Content-Type": "application/json", ...(options.headers || {}) };
  if (state.token) headers.Authorization = `Bearer ${state.token}`;
  const response = await fetch(path, { credentials: "same-origin", ...options, headers });
  const text = await response.text();
  const data = text ? JSON.parse(text) : null;
  if (!response.ok) {
    const err = new Error(data?.message || data?.error || `HTTP ${response.status}`);
    err.code = data?.error;
    err.status = response.status;
    err.payload = data;
    throw err;
  }
  return data;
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
    if (response.needs_email_verification) {
      state.pendingVerifyEmail = response.user.pending_email || response.user.email || state.pendingVerifyEmail;
    } else {
      state.pendingVerifyEmail = "";
    }
  }
  return response;
}

function showAuthForm(formId) {
  ["loginForm", "registerForm", "forgotPasswordForm", "resetPasswordForm"].forEach((id) => {
    $(id)?.classList.toggle("hidden", id !== formId);
  });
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
    navigate("settings");
    return true;
  }
  return false;
}

async function checkApi() {
  try {
    await api("/health");
    $("apiStatus").className = "pill success";
    $("apiStatus").textContent = "API online";
  } catch {
    $("apiStatus").className = "pill danger";
    $("apiStatus").textContent = "API offline";
  }
}

function setAuth(user, token, meta = {}) {
  state.user = user;
  state.token = token || "";
  localStorage.setItem("installment_user", JSON.stringify(user));
  if (token) localStorage.setItem("installment_token", token);
  else localStorage.removeItem("installment_token");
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

async function refreshSession() {
  try {
    const response = await api("/api/auth/session");
    applyAuthResponse(response);
    return response;
  } catch {
    if (state.token || state.user) logout();
    return null;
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
  const landing = `${window.location.pathname}${window.location.search}`;
  window.location.replace(landing);
}

const mobileNavMedia = window.matchMedia("(max-width: 1100px)");

function isMobileViewport() {
  return mobileNavMedia.matches;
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
  document.body.classList.toggle("auth-mode", !authenticated);
  document.body.classList.toggle("sidebar-collapsed", ready && state.sidebarCollapsed && !isMobileViewport());
  $("toggleSidebarBtn").textContent = state.sidebarCollapsed ? "›" : "‹";
  $("toggleSidebarBtn").setAttribute("aria-label", state.sidebarCollapsed ? "Показать меню" : "Свернуть меню");
  $("mobileMenuBtn")?.classList.toggle("hidden", !ready);
  if (!ready) closeMobileNav();
  $("authGate").classList.toggle("hidden", authenticated);
  $("emailGate").classList.toggle("hidden", !authenticated || ready);
  $("appContent").classList.toggle("hidden", !ready);
  $("logoutBtn").classList.toggle("hidden", !authenticated);
  $("refreshBtn").classList.toggle("hidden", !ready);
  $("accountInfo").textContent = authenticated
    ? `${state.user.first_name} ${state.user.last_name} · ${state.user.role}${ready ? "" : " · email не подтверждён"}`
    : "Гость";
  if (ready) {
    const admin = isAdminUser();
    document.querySelectorAll("#nav button[data-page]").forEach((button) => {
      const page = button.dataset.page;
      if (admin) {
        button.classList.toggle("hidden", !ADMIN_PAGES.has(page));
      } else {
        button.classList.toggle("hidden", page === "accounts");
        if (page === "clientPortal") {
          button.classList.toggle("hidden", state.user.role !== "buyer");
        }
      }
    });
    $("trialNotificationWrap")?.classList.toggle("hidden", admin || state.user.role !== "seller");
    if (!canAccessPage(state.page, state.user)) {
      state.page = defaultPageForUser(state.user);
      persistPage(state.page);
    }
    navigate(state.page);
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
  if (isAdminUser()) {
    $("accountSettings").innerHTML = `
    <div class="item">
      <strong>${escapeHtml(user.first_name)} ${escapeHtml(user.last_name)}</strong>
      <div class="muted">${escapeHtml(user.email)}</div>
      <span class="pill success">Администратор</span>
      <p class="muted" style="margin-top:8px">Технический доступ: управление аккаунтами платформы.</p>
    </div>`;
    $("linkedAccounts").innerHTML = "";
    return;
  }
  $("accountSettings").innerHTML = `
    <div class="item">
      <strong>${user.first_name} ${user.last_name}</strong>
      <div class="muted">${user.email || "Gmail не привязан"}</div>
      <div>${platformReady(user) ? '<span class="pill success">Gmail подтверждён</span>' : '<span class="pill warning">Нужно подтвердить Gmail</span>'}</div>
      ${state.subscription?.applies ? `<div class="muted">${subscriptionActive() ? "Тариф: полный доступ" : `Пробный тариф · договоров ${state.subscription.trial_contracts_remaining}/${state.subscription.trial_contracts_limit}`}</div>` : ""}
      ${!subscriptionActive() && state.subscription?.applies ? `
        <button type="button" id="paySubscriptionBtn" class="primary subscription-pay-btn">
          Оплатить ${subscriptionPriceLabel()}/мес${state.subscription.yookassa_enabled ? " · ЮKassa" : ""}
        </button>
      ` : ""}
    </div>
  `;
  const payBtn = $("paySubscriptionBtn");
  if (payBtn) payBtn.onclick = paySubscription;
  renderLinkedAccounts();
}

function renderLinkedAccounts() {
  const wrap = $("linkedAccounts");
  if (!wrap) return;
  const user = state.user;
  if (!platformReady(user)) {
    wrap.innerHTML = `<p class="muted linked-hint">Привязка VK и Telegram доступна после подтверждения Gmail.</p>`;
    return;
  }
  const providers = state.authProviders || {};
  const rows = [];
  if (providers.vk) {
    rows.push(linkedAccountRow("VK", Boolean(user.vk_id), "vk"));
  }
  if (providers.telegram) {
    rows.push(linkedAccountRow("Telegram", Boolean(user.telegram_id), "telegram"));
  }
  if (!rows.length) {
    wrap.innerHTML = `<p class="muted linked-hint">VK и Telegram не настроены на сервере.</p>`;
    return;
  }
  wrap.innerHTML = `
    <h3>Связанные аккаунты</h3>
    <p class="muted linked-hint">Можно привязать или отвязать VK и Telegram, если Gmail уже подтверждён.</p>
    ${rows.join("")}
    <div id="telegramLinkWrap" class="telegram-link-wrap hidden"></div>
  `;
  wrap.querySelectorAll("[data-unlink]").forEach((button) => {
    button.addEventListener("click", () => unlinkProvider(button.dataset.unlink));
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
  const action = provider === "vk"
    ? `<button type="button" class="oauth-btn vk" data-link-vk>Привязать VK</button>`
    : `<button type="button" class="oauth-btn" data-link-telegram>Привязать Telegram</button>`;
  return `
    <div class="linked-row">
      <div><strong>${name}</strong><div class="muted">Не привязан</div></div>
      ${action}
    </div>
  `;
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
  closeMobileNav();
  state.page = page;
  persistPage(page);
  if (!options.skipURL) {
    syncPageToURL(page);
  }
  applyPageToDOM(page);
  if (page === "settings") {
    renderAccountSettings();
    renderYooKassaSettingsPanel();
  }
  if (page === "accounts" && isAdminUser()) {
    refreshAdminData().catch((error) => showToast(error.message, "danger"));
  }
  if (page === "investors") {
    loadInvestorAnalytics().catch((error) => showToast(error.message, "danger"));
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

function showContractForm(show) {
  $("contractCreatePanel").classList.toggle("hidden", !show);
  $("toggleContractFormBtn").classList.toggle("hidden", show);
  if (!show) {
    resetContractForm();
    return;
  }
  resetContractForm();
  updateTrialRestrictedUI();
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

  renderClientOptions();
  renderProductOptions();
  applySelectedProductTerms();
  renderContractInvestorRows();
  updateContractClientPickerUI();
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

async function refreshAdminData() {
  state.platformUsers = await api("/api/users");
  state.yookassaSettings = null;
  renderAccounts();
  renderAccountSettings();
  renderYooKassaSettingsPanel();
}

async function refreshAll() {
  if (!state.user || !platformReady()) return;
  if (isAdminUser()) {
    try {
      await refreshAdminData();
    } catch (error) {
      if (error.code === "email_verification_required") {
        renderShell();
        return;
      }
      throw error;
    }
    return;
  }
  try {
    await refreshSubscription();
    const yookassaSettingsPromise = isSellerUser()
      ? api("/api/settings/yookassa").catch(() => null)
      : Promise.resolve(null);
    const forecastMonths = state.investorForecastMonths || 6;
    const overviewPromise = !isAdminUser()
      ? api(`/api/investors/overview?forecast_months=${forecastMonths}`).catch(() => null)
      : Promise.resolve(null);
    const [clients, merchants, investors, products, contracts, payments, stats, notifications, clientPortal, clientReviews, yookassaSettings, investorOverview] = await Promise.all([
      api("/api/clients"),
      api("/api/merchants"),
      api(`/api/investors?forecast_months=${forecastMonths}`),
      api("/api/products"),
      api("/api/contracts"),
      api("/api/payments"),
      api("/api/stats/overview"),
      api(`/api/notifications?days=${Number($("notificationDays")?.value || 3)}`),
      api("/api/client/me").catch(() => ({ contracts: [] })),
      api("/api/reviews"),
      yookassaSettingsPromise,
      overviewPromise,
    ]);
    Object.assign(state, { clients, merchants, investors, products, contracts, payments, stats, notifications, clientPortal, clientReviews, users: clients, yookassaSettings, investorOverview });
    renderAll();
  } catch (error) {
    if (error.code === "email_verification_required") {
      renderShell();
      return;
    }
    throw error;
  }
}

function renderAll() {
  renderMetrics();
  renderUsers();
  renderClientsHint();
  renderMerchants();
  renderInvestors();
  renderInvestorOverview();
  renderProducts();
  renderContracts();
  renderPayments();
  renderNotifications();
  renderClientPortal();
  renderScoringClients();
  renderAccountSettings();
  renderYooKassaSettingsPanel();
  renderSubscriptionUI();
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

function monthMetrics(key) {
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
    ["Общий доход", current.totalIncome, previous.totalIncome, "payments", true],
    ["Доход инвесторов", current.investorIncome, previous.investorIncome, "investors", true],
    ["Доход рассрочки", current.installmentIncome, previous.installmentIncome, "payments", true],
    ["В обороте", current.investorTurnover, previous.investorTurnover, "contracts", true],
    ["Вложено инвесторами", current.investorInvested, previous.investorInvested, "investors", true],
    ["Просрочено платежей", current.overduePayments, previous.overduePayments, "notifications", false],
    ["Активные договоры", current.activeContracts, previous.activeContracts, "contracts", false],
    ["Остаток", current.outstanding, previous.outstanding, "contracts", true],
    ["Пеня", current.penaltyIncome, previous.penaltyIncome, "payments", true],
    ["Новые клиенты", current.newClients, previous.newClients, "clients", false],
    ["Платежи", current.payments, previous.payments, "payments", false],
  ];
  $("metrics").innerHTML = metrics
    .map(([label, value, previousValue, page, isMoney]) => {
      const delta = numberOrZero(value) - numberOrZero(previousValue);
      return `
        <button class="metric" data-go="${page}">
          <span>${label}</span>
          <b>${isMoney ? money(value) : moneyInt(value)}</b>
          <small class="metric-change ${deltaClass(delta)}">${deltaText(value, previousValue, isMoney)}</small>
        </button>
      `;
    })
    .join("");
  bindNavigation();
  renderDashboardAnalytics(selectedMonth, current, previous);

  $("recentContracts").innerHTML =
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
  const barWidth = (value) => (value > 0 ? Math.max(4, (value / maxValue) * 100) : 0);
  $("dashboardTrend").innerHTML = series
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

  const breakdown = [
    ["Доход инвесторов", current.investorIncome, "investor"],
    ["Доход рассрочки", current.installmentIncome, "installment"],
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

function clientReviewCount(clientId) {
  return (state.clientReviews || []).filter((review) => review.client_id === clientId).length;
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

function renderAccounts() {
  const wrap = $("accountsTable");
  if (!wrap) return;
  const rows = (state.platformUsers || []).map(
    (user) => `
    <div class="item" data-account-id="${user.id}">
      <strong>${escapeHtml(user.first_name || "")} ${escapeHtml(user.last_name || "")}</strong>
      <div class="muted">${escapeHtml(user.email || "-")} · ${roleLabel(user.role)}</div>
      <div>${user.email_verified ? '<span class="pill success">email ok</span>' : '<span class="pill warning">email не подтверждён</span>'}</div>
      <div class="item-actions" style="margin-top:8px;display:flex;gap:8px;flex-wrap:wrap">
        <select data-account-role="${user.id}" class="secondary">
          <option value="seller" ${user.role === "seller" ? "selected" : ""}>Продавец</option>
          <option value="buyer" ${user.role === "buyer" ? "selected" : ""}>Покупатель</option>
          <option value="admin" ${user.role === "admin" ? "selected" : ""}>Админ</option>
        </select>
        <button type="button" class="secondary" data-account-save="${user.id}">Сохранить роль</button>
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
  `,
  );
  wrap.className = rows.length ? "list" : "list empty";
  wrap.innerHTML = rows.length ? rows.join("") : "Пользователей пока нет.";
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
}

function bindCreateAccountForm() {
  const form = $("createAccountForm");
  const storeWrap = $("createAccountStoreWrap");
  if (!form) return;
  const roleSelect = form.querySelector('[name="role"]');
  const syncStore = () => {
    const seller = roleSelect?.value === "seller";
    storeWrap?.classList.toggle("hidden", !seller);
  };
  roleSelect?.addEventListener("change", syncStore);
  syncStore();
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    try {
      await api("/api/users", {
        method: "POST",
        body: JSON.stringify({
          email: data.email,
          password: data.password,
          role: data.role,
          first_name: data.first_name,
          last_name: data.last_name,
          phone: data.phone,
          store_name: data.store_name,
        }),
      });
      form.reset();
      syncStore();
      showToast("Аккаунт создан", "success");
      await refreshAdminData();
    } catch (error) {
      showToast(error.message, "danger");
    }
  });
}

function renderUsers() {
  renderClientOptions();
  $("usersTable").innerHTML = table(
    ["Имя", "Email", "Телефон", "Паспорт", "Адрес", "Отзывы", "Действие"],
    state.clients.map((client) => [
      `${client.first_name} ${client.last_name}`,
      client.email,
      client.phone || "-",
      client.passport || "-",
      client.address || "-",
      clientReviewCount(client.id),
      `<button data-edit-client="${client.id}" class="secondary">Редактировать</button>`,
    ]),
    "Клиентов пока нет.",
  );
  bindEditButtons();
}

function renderClientsHint() {
  const hint = $("clientsHint");
  if (hint) {
    hint.textContent = "Здесь только ваши клиенты — те, кому вы уже продавали в рассрочку. Общую базу можно искать только при создании договора.";
  }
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
            <span class="muted">${client.phone || "-"} · ${client.passport || "паспорт не указан"} · отзывов: ${clientReviewCount(client.id)}</span>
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
  $("merchantList").innerHTML = merchant
    ? `
          <div class="item">
            <div class="item-row">
              <strong>${merchant.name}</strong>
              <button data-edit-merchant="${merchant.id}" class="secondary">Редактировать</button>
              ${pill(merchant.active ? "active" : "disabled")}
            </div>
            <span class="muted">${merchant.email || "email не указан"} · ${merchant.phone || "телефон не указан"}</span>
          </div>
        `
    : `<div class="empty">Магазин создаётся автоматически при регистрации.</div>`;
  bindEditButtons();
}

function contractInvestorOptions(selectedId) {
  return (
    `<option value="">— выберите —</option>` +
    state.investors
      .map(
        (investor) =>
          `<option value="${investor.id}" ${investor.id === selectedId ? "selected" : ""}>${investor.name} · баланс ${money(investor.balance)}</option>`,
      )
      .join("")
  );
}

function estimateContractPrincipal() {
  const product = selectedContractProduct();
  const adhocPrice = numberOrZero(document.querySelector('[name="adhoc_product_price"]')?.value);
  const price = product?.price ?? adhocPrice;
  const down = numberOrZero($("contractDownPayment")?.value);
  if (!price || down >= price) return 0;
  return price - down;
}

function updateContractInvestorTotal() {
  const totalEl = $("contractInvestorTotal");
  if (!totalEl) return;
  const total = (state.contractInvestorRows || []).reduce((sum, row) => sum + numberOrZero(row.amount), 0);
  const principal = estimateContractPrincipal();
  const principalHint = principal > 0 ? ` · тело рассрочки до ${money(principal)} ₽` : "";
  totalEl.textContent = `Сумма инвестиций: ${money(total)} ₽${principalHint}`;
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
    .map(
      (row, idx) => `
        <div class="investor-row grid three" data-investor-row="${idx}">
          <label>Инвестор<select data-investor-id="${idx}">${contractInvestorOptions(row.investor_id)}</select></label>
          <label>Сумма, ₽
            <input data-investor-amount="${idx}" type="number" step="0.01" min="0" value="${row.amount ?? ""}" placeholder="0" />
          </label>
          <label>Доля дохода, %
            <div class="item-row">
              <input data-investor-income="${idx}" type="number" step="0.01" min="0" max="100" value="${row.income_percent ?? 100}" title="Процент наценки, который получает инвестор" />
              <button type="button" class="secondary" data-remove-investor="${idx}" title="Удалить">×</button>
            </div>
          </label>
        </div>
      `,
    )
    .join("");
  wrap.querySelectorAll("[data-investor-id]").forEach((select) => {
    select.addEventListener("change", () => {
      const idx = Number(select.dataset.investorId);
      state.contractInvestorRows[idx].investor_id = select.value;
    });
  });
  wrap.querySelectorAll("[data-investor-amount]").forEach((input) => {
    input.addEventListener("input", () => {
      const idx = Number(input.dataset.investorAmount);
      state.contractInvestorRows[idx].amount = input.value;
      updateContractInvestorTotal();
    });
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
    .map((row) => ({
      investor_id: row.investor_id,
      amount: numberOrZero(row.amount),
      income_percent: numberOrZero(row.income_percent) || 100,
    }))
    .filter((row) => row.investor_id && row.amount > 0);
}

function formatContractInvestors(contract) {
  const allocs = contract.investor_allocations || [];
  if (allocs.length) {
    return allocs
      .map((row) => {
        const investor = state.investors.find((item) => item.id === row.investor_id);
        const name = investor?.name || shortId(row.investor_id);
        const incomePct = row.income_percent ?? 100;
        return `${name} ${money(row.amount)} · доход ${incomePct}%`;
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

function renderInvestorOverview() {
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
    ["Доход за всё время", money(o.earned_lifetime_total), true],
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
        <td>${c.income_percent || 0}%</td>
        <td>${money(c.earned_lifetime)}</td>
        <td>${money(c.forecast_income)}</td>
        <td>${money(c.forecast_principal_return)}</td>
      </tr>
    `,
    )
    .join("");
  wrap.innerHTML = `
    <h3>Статистика · ${escapeHtml(investor.name)}</h3>
    <p class="muted">Участвует в <strong>${st.contracts_total}</strong> договор(ах): активных ${st.contracts_active}, завершённых ${st.contracts_completed}, отменённых ${st.contracts_cancelled}${st.contracts_overdue ? `, просроченных ${st.contracts_overdue}` : ""}.</p>
    <div class="investor-stats-grid" style="margin:10px 0">
      <div class="investor-stat-card"><span>Вложено за всё время</span><strong>${money(st.total_funded_lifetime)} ₽</strong></div>
      <div class="investor-stat-card"><span>Заработано</span><strong>${money(st.earned_lifetime)} ₽</strong></div>
      <div class="investor-stat-card"><span>Выплат</span><strong>${st.payouts_count} · ${money(st.payouts_total)} ₽</strong></div>
      <div class="investor-stat-card"><span>Прогноз дохода</span><strong>${money(st.forecast_income)} ₽</strong></div>
      <div class="investor-stat-card"><span>Прогноз возврата тела</span><strong>${money(st.forecast_principal_return)} ₽</strong></div>
      <div class="investor-stat-card"><span>Прогноз всего</span><strong>${money(st.forecast_total_cashflow)} ₽</strong></div>
    </div>
    ${
      rows
        ? `<div class="table-wrap"><table class="investor-contracts-table">
        <thead><tr><th>Договор</th><th>Статус</th><th>Вложено</th><th>Доля дохода</th><th>Заработано</th><th>Прогноз дохода</th><th>Прогноз тела</th></tr></thead>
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

function renderInvestors() {
  renderContractInvestorRows();
  $("investorList").innerHTML =
    state.investors
      .map(
        (investor) => {
          const st = investor.stats || {};
          return `
          <button class="item" data-edit-investor="${investor.id}">
            <div class="item-row">
              <strong>${investor.name}</strong>
              <span class="pill success">${money(investor.balance)} ₽</span>
            </div>
            <span class="muted">${st.contracts_total || 0} договор(ов) · прогноз ${money(st.forecast_income || 0)} ₽</span>
            <span class="muted">доход ${money(investor.earned_balance || 0)} · в договорах ${money(investor.invested_active || 0)}</span>
            <span class="muted">${investor.email || "email не указан"}</span>
          </button>
        `;
        },
      )
      .join("") || `<div class="empty">Добавьте инвестора для учета привлеченных денег.</div>`;
  bindEditButtons();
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
            <div>${money(product.price)} ${product.currency}</div>
            <span class="muted">Рассрочка ${product.min_installment_period}-${product.max_installment_period} мес. · первый взнос от ${money(product.min_down_payment)}</span>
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
            <span class="muted">${money(product.price)} ${product.currency} · ${(product.installment_terms || []).map((term) => `${term.months} мес. ${term.markup_percent}%`).join(", ") || "условия не заданы"}</span>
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

function applySelectedProductTerms() {
  const product = selectedContractProduct();
  const hint = $("productTermsHint");
  if (!hint) return;
  if (!product) {
    hint.className = "empty";
    hint.textContent = "Разовый товар: укажите название, цену, срок и наценку вручную.";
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
    <strong>Параметры товара применены</strong>
    <div>Цена: ${money(product.price)} ${product.currency}</div>
    <div>Первый взнос от: ${money(product.min_down_payment)}</div>
    <div>Доступные сроки и наценки: ${terms.map((term) => `${term.months} мес. ${term.markup_percent}%`).join(", ") || "не заданы"}</div>
    <span class="muted">Срок, первый взнос и наценку можно изменить перед созданием договора.</span>
  `;
  updateContractInvestorTotal();
}

function updateMarkupForSelectedTerm() {
  const product = selectedContractProduct();
  if (!product) return;
  const months = numberOrZero($("contractTermMonths").value);
  const term = (product.installment_terms || []).find((item) => item.months === months);
  if (term) {
    $("contractInterestRate").value = term.markup_percent;
  }
}

function bindEditButtons() {
  document.querySelectorAll("[data-edit-client]").forEach((button) => {
    button.onclick = () => editClient(button.dataset.editClient);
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

async function editClient(id) {
  const client = state.clients.find((item) => item.id === id);
  if (!client) return;
  $("editClientId").value = client.id;
  $("editClientFirstName").value = client.first_name || "";
  $("editClientLastName").value = client.last_name || "";
  $("editClientEmail").value = client.email || "";
  $("editClientPhone").value = client.phone || "";
  $("editClientPassport").value = client.passport || "";
  $("editClientAddress").value = client.address || client.registration_address || "";
  $("clientModal").classList.remove("hidden");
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
  const summary = $("investorFundsSummary");
  if (summary) summary.innerHTML = investorFundsHTML(investor);
  renderInvestorStatsDetail(investor);
  renderInvestorPayoutHistory(payouts);
  const payoutForm = $("investorPayoutForm");
  if (payoutForm) {
    payoutForm.reset();
    $("investorPayoutPreview").textContent = "";
  }
  $("investorModal").classList.remove("hidden");
}

function renderContracts() {
  const contracts = filteredContracts();
  $("contractList").innerHTML =
    contracts
      .map(
        (contract) => `
          <button class="item" data-open-contract="${contract.id}">
            <div class="item-row">
              <strong>${contract.number}</strong>
              ${pill(contract.status)}
            </div>
            <div>${money(contract.monthly_payment)} ${contract.currency} / мес.</div>
            <span class="muted">Всего ${money(contract.total_amount)} · остаток ${money(contract.remaining_amount)} · инвесторы: ${formatContractInvestors(contract)} · срок ${contract.term_months} мес.</span>
          </button>
        `,
      )
      .join("") || `<div class="empty">Договоры не найдены.</div>`;
  bindContractButtons();
  renderSchedule();
}

function filteredContracts() {
  const query = ($("contractSearch")?.value || "").toLowerCase().trim();
  const status = $("contractStatusFilter")?.value || "";
  const minRemaining = numberOrZero($("contractMinRemaining")?.value);
  const maxRemainingRaw = $("contractMaxRemaining")?.value || "";
  const maxRemaining = maxRemainingRaw === "" ? Infinity : numberOrZero(maxRemainingRaw);
  return state.contracts.filter((contract) => {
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

function renderPayments() {
  const payments = filteredPayments();
  $("paymentsTable").innerHTML = table(
    ["Номер", "Договор", "Клиент", "Товар", "Сумма", "Дата"],
    payments.map((payment) => {
      const related = paymentRelations(payment);
      return [
      `<button class="link" data-open-payment="${payment.id}">${payment.number}</button>`,
      shortId(payment.contract_id),
      related.client ? `${related.client.first_name} ${related.client.last_name}` : "-",
      related.product?.name || "-",
      `${money(payment.amount)} ${payment.currency}`,
      payment.paid_date ? new Date(payment.paid_date).toLocaleString("ru-RU") : "-",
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
  const query = ($("paymentSearch")?.value || "").toLowerCase().trim();
  if (!query) return state.payments;
  return state.payments.filter((payment) => {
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
  const contract = state.contracts.find((item) => item.id === payment.contract_id);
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
  const payment = state.payments.find((item) => item.id === state.selectedPaymentId);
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
      <p>Остаток ${money(contract?.remaining_amount)} · статус ${contract?.status || "-"}</p>
      <span class="muted">Открыть карточку договора</span>
    </button>
    <div class="grid two">
      <div class="item"><strong>Клиент</strong><p>${client ? `${client.first_name} ${client.last_name}` : "-"}</p><p>${client?.phone || ""} ${client?.passport || ""}</p></div>
      <div class="item"><strong>Товар</strong><p>${product?.name || "-"}</p><p>${money(product?.price)} ${product?.currency || "RUB"}</p></div>
      <div class="item"><strong>Продавец</strong><p>${merchant?.name || "-"}</p></div>
      <div class="item"><strong>Инвестор</strong><p>${investor?.name || "Без инвестора"}</p></div>
    </div>
  `;
  bindContractButtons();
}

function renderNotifications() {
  $("notificationList").innerHTML =
    state.notifications
      .map(
        (notification) => `
          <div class="item">
            <div class="item-row">
              <strong>${notification.contract_number}</strong>
              ${pill(notification.type === "overdue" ? "overdue" : "pending")}
            </div>
            <div>${notification.message}</div>
            <span class="muted">К оплате: ${money(notification.amount_due)} · дата: ${notification.due_date}</span>
          </div>
        `,
      )
      .join("") || `<div class="empty">Нет ближайших или просроченных платежей.</div>`;
}

function renderClientPortal() {
  const contracts = state.clientPortal?.contracts || [];
  $("clientPortalPanel").innerHTML =
    contracts
      .map(({ contract, product, merchant, schedule, yookassa_enabled: yookassaEnabled }) => {
        const yookassa = Boolean(yookassaEnabled);
        const next = schedule.find((item) => item.status !== "paid");
        const nextDue = next ? next.total_amount + next.penalty_amount - next.paid_amount : 0;
        return `
          <div class="item">
            <div class="item-row">
              <strong>${contract.number}</strong>
              ${pill(contract.status)}
            </div>
            <p>${product?.name || "Товар"} · ${merchant?.name || "Продавец"}</p>
            <p>Остаток: <b>${money(contract.remaining_amount)} ${contract.currency}</b></p>
            <p>Ежемесячно: ${money(contract.monthly_payment)} · срок до ${contract.end_date}</p>
            <p>Следующий платеж: ${next ? `${next.due_date}, ${money(nextDue)}` : "нет"}</p>
            ${next && yookassa ? `<button type="button" class="primary" data-pay-installment="${contract.id}:${next.id}">Оплатить ${money(nextDue)} через ЮKassa</button>` : ""}
            ${next && !yookassa ? `<p class="muted">Онлайн-оплата появится, когда продавец подключит ЮKassa в настройках.</p>` : ""}
            <details>
              <summary>Все сроки оплаты</summary>
              <div class="table-wrap">
                ${table(
                  ["#", "Дата", "Сумма", "Оплачено", "Статус", ""],
                  schedule.map((item) => {
                    const due = item.total_amount + item.penalty_amount - item.paid_amount;
                    const payBtn = item.status !== "paid" && yookassa && due > 0
                      ? `<button type="button" class="secondary" data-pay-installment="${contract.id}:${item.id}">ЮKassa</button>`
                      : "-";
                    return [
                      item.installment_number,
                      item.due_date,
                      money(item.total_amount + item.penalty_amount),
                      money(item.paid_amount),
                      pill(item.status),
                      payBtn,
                    ];
                  }),
                  "Графика нет.",
                )}
              </div>
            </details>
          </div>
        `;
      })
      .join("") || `<div class="empty">У клиента нет рассрочек.</div>`;
  document.querySelectorAll("[data-pay-installment]").forEach((button) => {
    button.addEventListener("click", () => {
      const [contractId, scheduleId] = button.dataset.payInstallment.split(":");
      payClientInstallment(contractId, scheduleId);
    });
  });
}

function renderScoringClients() {
  $("scoringClient").innerHTML = state.clients
    .map((client) => `<option value="${client.id}">${client.first_name} ${client.last_name} · ${client.email}</option>`)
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
  state.contractDetail = await api(`/api/contracts/${state.selectedContractId}/detail`);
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
  const { contract, client, product, merchant, investor, investors, payments } = state.contractDetail;
  const investorRows = (investors?.length ? investors : contract.investor_allocations || []).map((row) => {
    const name = row.name || state.investors.find((item) => item.id === row.investor_id)?.name || shortId(row.investor_id);
    const incomePct = row.income_percent ?? 100;
    return `<li>${name} — ${money(row.amount)} · доход ${incomePct}%</li>`;
  });
  const existingReview = contractReview(contract.id);
  const clientReviews = (state.clientReviews || []).filter((review) => review.client_id === client?.id);
  badge.textContent = contract.number;
  badge.className = "pill success";
  panel.className = "list";
  panel.innerHTML = `
    <div class="grid two">
      <div class="item">
        <div class="item-row"><strong>Клиент</strong><button data-edit-client="${client?.id}" class="secondary">Редактировать</button></div>
        <p>${client?.first_name || ""} ${client?.last_name || ""}</p>
        <p>Телефон: ${client?.phone || "-"}</p>
        <p>Паспорт: ${client?.passport || "-"}</p>
        <p>Адрес: ${client?.address || client?.registration_address || "-"}</p>
        <div class="account">
          ${client?.phone ? `<a class="pill success" href="tel:${client.phone}">Позвонить</a><a class="pill success" href="https://wa.me/${client.phone.replace(/\\D/g, "")}" target="_blank">WhatsApp</a>` : ""}
          ${client?.email ? `<a class="pill neutral" href="mailto:${client.email}">Email</a>` : ""}
        </div>
      </div>
      <div class="item">
        <div class="item-row"><strong>Товар</strong><button data-edit-product="${product?.id}" class="secondary">Редактировать</button></div>
        <p>${product?.name || "-"}</p>
        <p>Цена: ${money(product?.price)} ${product?.currency || "RUB"}</p>
        <p>Наценки: ${(product?.installment_terms || []).map((term) => `${term.months} мес. ${term.markup_percent}%`).join(", ") || "-"}</p>
      </div>
      <div class="item">
        <div class="item-row"><strong>Продавец</strong><button data-edit-merchant="${merchant?.id}" class="secondary">Редактировать</button></div>
        <p>${merchant?.name || "-"}</p>
        <p>${merchant?.phone || ""} ${merchant?.email || ""}</p>
      </div>
      <div class="item">
        <div class="item-row"><strong>Инвесторы</strong>${investor ? `<button data-edit-investor="${investor.id}" class="secondary">Редактировать</button>` : ""}</div>
        ${
          investorRows.length
            ? `<ul class="investor-detail-list">${investorRows.join("")}</ul><p class="muted">Всего вложено ${money(contract.investor_funded)} (${contract.investor_share || 0}% тела) · доля дохода с наценки ${contract.investor_income_percent || 0}%</p>`
            : `<p>Без инвестора</p>`
        }
      </div>
    </div>
    <div class="item">
      <strong>Финансы договора</strong>
      <p>Сумма: ${money(contract.total_amount)} ${contract.currency} · оплачено ${money(contract.total_paid)} · остаток ${money(contract.remaining_amount)}</p>
      <p>Срок: ${contract.term_months} мес. · платеж ${money(contract.monthly_payment)} · наценка ${contract.interest_rate}%</p>
      <p>Платежей: ${payments?.length || 0}</p>
    </div>
    ${
      contract.status === "completed"
        ? existingReview
          ? `<div class="item"><strong>Ваш отзыв о клиенте</strong><p>Оценка: ${existingReview.rating}/5</p><p>${existingReview.text || "Без комментария"}</p></div>`
          : `<div class="item">
              <strong>Отзыв о клиенте</strong>
              <form id="clientReviewForm" class="form section-gap">
                <input type="hidden" name="client_id" value="${client?.id || ""}" />
                <input type="hidden" name="contract_id" value="${contract.id}" />
                <label>Оценка
                  <select name="rating" required>
                    <option value="5">5 — отлично</option>
                    <option value="4">4</option>
                    <option value="3">3</option>
                    <option value="2">2</option>
                    <option value="1">1 — плохо</option>
                  </select>
                </label>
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
            .map((review) => `<p>Оценка ${review.rating}/5 · ${review.text || "без комментария"}</p>`)
            .join("") || "<p class='muted'>Пока только ваш отзыв.</p>"}</div>`
        : ""
    }
  `;
  bindEditButtons();
  $("clientReviewForm")?.addEventListener("submit", submitClientReview);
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
    button.addEventListener("click", async () => {
      const amount = Number(prompt("Сумма платежа. Можно ввести больше текущего месяца, остаток уйдет на следующие месяцы.", button.dataset.amount) || "0");
      if (!amount) return;
      const mode = confirm("OK: зачислить переплату на следующий месяц. Cancel: сократить срок, закрывая будущие месяцы.") ? "next_month" : "reduce_term";
      await api("/api/payments", {
        method: "POST",
        body: JSON.stringify({
          contract_id: state.selectedContractId,
          schedule_id: button.dataset.pay,
          amount,
          method: "manual",
          overpayment_mode: mode,
        }),
      });
      showToast("Платеж записан", "success");
      await refreshAll();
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
  document.querySelectorAll("[data-page]").forEach((button) => {
    button.addEventListener("click", () => navigate(button.dataset.page));
  });
  document.querySelectorAll("[data-go]").forEach((button) => {
    button.addEventListener("click", () => navigate(button.dataset.go));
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
  $("loginForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const response = await api("/api/auth/login", {
        method: "POST",
        body: JSON.stringify(formData(event.target)),
      });
      applyAuthResponse(response);
      if (response.needs_email_verification) {
        showToast("Войдите и подтвердите Gmail для начала работы", "warning");
      } else {
        markFreshLogin();
        await refreshAll();
        showToast("Вход выполнен", "success");
        maybeShowTrialWelcome();
      }
    } catch (error) {
      showToast(`Ошибка входа: ${error.message}`, "danger");
    }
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

  $("investorForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    const name = String(data.name || "").trim();
    const email = String(data.email || "").trim();
    if (/@example\.com$/i.test(email) || /^investor\s+one$/i.test(name)) {
      showToast("Укажите реальные имя и email (не демо-значения из подсказки формы)", "warning");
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

  $("contractForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    if (!canCreateContract()) {
      showToast(`Пробный лимит исчерпан. Оформите тариф ${subscriptionPriceLabel()}/мес.`, "warning");
      navigate("settings");
      return;
    }
    const data = formData(event.target);
    try {
      const contract = await api("/api/contracts", {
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
          },
          product_id: data.product_id,
          adhoc_product_name: data.adhoc_product_name,
          adhoc_product_price: numberOrZero(data.adhoc_product_price),
          adhoc_markup_percent: numberOrZero(data.interest_rate),
          investor_allocations: collectContractInvestorAllocations(),
          term_months: numberOrZero(data.term_months),
          down_payment: numberOrZero(data.down_payment),
          interest_rate: numberOrZero(data.interest_rate),
          credit_limit: numberOrZero(data.credit_limit),
          notes: data.notes,
        }),
      });
      state.selectedContractId = contract.id;
      localStorage.setItem("installment_contract", contract.id);
      await refreshAll();
      showToast("Договор создан", "success");
      showContractForm(false);
    } catch (error) {
      if (handleSubscriptionError(error)) return;
      showToast(`Ошибка договора: ${error.message}`, "danger");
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
          credit_limit: numberOrZero(data.credit_limit),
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

  $("investorEditForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    try {
      const updated = await api(`/api/investors/${data.id}`, {
        method: "PUT",
        body: JSON.stringify({
          name: data.name,
          email: data.email,
          phone: data.phone,
        }),
      });
      const idx = state.investors.findIndex((item) => item.id === data.id);
      if (idx >= 0) state.investors[idx] = updated;
      $("investorFundsSummary").innerHTML = investorFundsHTML(updated);
      renderInvestors();
      showToast("Контакты инвестора обновлены", "success");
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

  $("clientEditForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const data = formData(event.target);
    try {
      await api(`/api/clients/${data.id}`, {
        method: "PUT",
        body: JSON.stringify({
          email: data.email,
          first_name: data.first_name,
          last_name: data.last_name,
          phone: data.phone,
          passport: data.passport,
          address: data.address,
        }),
      });
      $("clientModal").classList.add("hidden");
      showToast("Клиент обновлен", "success");
      await refreshAll();
      if (state.selectedContractId) await loadContractDetail();
    } catch (error) {
      showToast(`Ошибка клиента: ${error.message}`, "danger");
    }
  });

  $("importExcelForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const file = $("importExcelFile").files[0];
    if (!file) return;
    const body = new FormData();
    body.append("file", file);
    try {
      const response = await fetch("/api/import/excel", {
        method: "POST",
        headers: state.token ? { Authorization: `Bearer ${state.token}` } : {},
        body,
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Ошибка импорта");
      $("importExcelResult").className = "item";
      $("importExcelResult").innerHTML = `<strong>Импорт выполнен</strong><pre>${JSON.stringify(data.imported, null, 2)}</pre>`;
      await refreshAll();
      showToast("Excel импортирован", "success");
    } catch (error) {
      showToast(`Ошибка Excel: ${error.message}`, "danger");
    }
  });
}

$("logoutBtn").addEventListener("click", logout);
$("refreshBtn").addEventListener("click", () => refreshAll().then(() => showToast("Данные обновлены", "success")).catch((error) => showToast(error.message, "danger")));
$("loadNotificationsBtn").addEventListener("click", () => refreshAll().then(() => showToast("Уведомления обновлены", "success")).catch((error) => showToast(error.message, "danger")));
$("extractPassportBtn").addEventListener("click", extractPassport);
$("exportExcelBtn").addEventListener("click", exportExcel);
$("contractProduct").addEventListener("change", () => {
  applySelectedProductTerms();
  updateContractInvestorTotal();
});
$("contractTermMonths").addEventListener("change", updateMarkupForSelectedTerm);
$("contractDownPayment")?.addEventListener("input", updateContractInvestorTotal);
document.querySelector('[name="adhoc_product_price"]')?.addEventListener("input", updateContractInvestorTotal);
$("addContractInvestorRow")?.addEventListener("click", () => {
  state.contractInvestorRows.push({ investor_id: "", amount: "", income_percent: 100 });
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
$("toggleContractFormBtn").addEventListener("click", () => showContractForm(true));
$("closeContractFormBtn").addEventListener("click", () => showContractForm(false));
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
$("contractStatusFilter").addEventListener("change", renderContracts);
$("contractMinRemaining").addEventListener("input", renderContracts);
$("contractMaxRemaining").addEventListener("input", renderContracts);
$("paymentSearch").addEventListener("input", renderPayments);
$("closeInvestorModalBtn").addEventListener("click", () => $("investorModal").classList.add("hidden"));

$("investorForecastMonths")?.addEventListener("change", () => {
  loadInvestorAnalytics().catch((error) => showToast(error.message, "danger"));
});
$("closeMerchantModalBtn").addEventListener("click", () => $("merchantModal").classList.add("hidden"));
$("closeProductModalBtn").addEventListener("click", () => $("productModal").classList.add("hidden"));
$("closeClientModalBtn").addEventListener("click", () => $("clientModal").classList.add("hidden"));

async function exportExcel() {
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
  const page = pageFromLocation();
  if (!isValidPage(page) || page === state.page) return;
  if (state.token && state.user && platformReady(state.user) && !canAccessPage(page, state.user)) {
    return;
  }
  navigate(page, { skipURL: true });
});

bindNavigation();
bindAuthTabs();
bindPasswordToggles();
bindFilePickers();
bindForms();
bindCreateAccountForm();
bindTrialNotifications();
mountGlobalOverlays();
applyPageToDOM(state.page);
checkApi();
loadAuthProviders();
renderShell();
handleOAuthReturn()
  .then(() => handlePaymentReturn())
  .then(() => refreshSession())
  .then(() => refreshAll())
  .catch((error) => {
    if (state.token) showToast(`Не удалось загрузить данные: ${error.message}`, "danger");
  });
