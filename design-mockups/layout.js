/* layout.js — внедряет общий сайдбар и верхнюю панель.
 * Каждая страница: <body data-page="..." data-title="..."> +
 * <div id="sidebar-root"></div> и <main id="main-root">…</main>. */
(function () {
  const NAV = [
    { group: "ОПЕРАЦИИ", items: [
      ["dashboard", "Дашборд", "index.html", "dashboard"],
      ["description", "Договоры", "contracts.html", "contracts"],
      ["payments", "Платежи", "payments.html", "payments"],
      ["notifications", "Уведомления", "notifications.html", "notifications"],
      ["group", "Клиенты", "clients.html", "clients"],
    ]},
    { group: "КАТАЛОГ", items: [
      ["storefront", "Магазин", "store.html", "store"],
      ["inventory_2", "Товары", "products.html", "products"],
      ["fact_check", "Скоринг", "scoring.html", "scoring"],
    ]},
    { group: "ФИНАНСЫ", items: [
      ["handshake", "Инвесторы", "investors.html", "investors"],
      ["account_balance", "Учёт", "finance.html", "finance"],
      ["table_chart", "Excel", "excel.html", "excel"],
    ]},
    { group: "АККАУНТ", items: [
      ["loyalty", "Тариф", "billing.html", "billing"],
      ["settings", "Настройки", "settings.html", "settings"],
    ]},
  ];

  const page = document.body.dataset.page || "dashboard";
  const title = document.body.dataset.title || "Дашборд";

  const navGroups = NAV.map((g) => `
    <div>
      <h3 class="text-[#6B7280] text-[10px] font-bold tracking-widest px-sm mb-3 uppercase">${g.group}</h3>
      <ul class="space-y-1">
        ${g.items.map(([icon, label, href, key]) => {
          const active = key === page;
          return `<li><a href="${href}" class="flex items-center gap-3 px-sm py-2 rounded-lg transition-all ${
            active ? "text-white font-bold bg-white/10" : "text-[#6B7280] hover:text-white hover:bg-white/5"
          }"><span class="material-symbols-outlined text-[20px]">${icon}</span><span class="text-body-md font-body-md">${label}</span></a></li>`;
        }).join("")}
      </ul>
    </div>`).join("");

  const sidebar = `
    <aside class="w-[280px] h-screen fixed left-0 top-0 bg-[#1E1E24] flex flex-col z-50">
      <div class="flex flex-col h-full py-lg px-md">
        <div class="mb-xl px-sm">
          <h1 class="font-headline-md text-headline-md text-white font-extrabold tracking-tight">InstallmentGo</h1>
          <p class="text-white/40 text-[10px] tracking-widest uppercase font-bold mt-1">Back-office Suite</p>
        </div>
        <nav class="flex-grow overflow-y-auto space-y-8 scrollbar-hide">${navGroups}</nav>
        <div class="mt-auto pt-lg border-t border-white/5 flex items-center gap-3">
          <div class="w-10 h-10 rounded-lg bg-primary-container flex items-center justify-center text-white"><span class="material-symbols-outlined">person</span></div>
          <div><p class="text-white text-body-sm font-bold truncate">Демо Продавец</p><p class="text-[#6B7280] text-[10px] uppercase">seller</p></div>
        </div>
      </div>
    </aside>`;

  const topbar = `
    <header class="sticky top-0 z-40 h-16 bg-white border-b border-outline-variant flex items-center justify-between px-lg">
      <div class="flex flex-col">
        <span class="text-[10px] font-bold text-primary tracking-widest uppercase">BACKOFFICE</span>
        <h2 class="font-unbounded text-headline-md text-on-surface leading-none">${title}</h2>
      </div>
      <div class="flex items-center gap-6">
        <div class="flex items-center gap-2 text-on-surface-variant font-body-md">
          <span class="font-bold">Демо Продавец</span><span class="w-1 h-1 rounded-full bg-outline-variant"></span><span class="text-outline">seller</span>
        </div>
        <div class="flex items-center gap-3">
          <button class="p-2 text-on-surface-variant hover:bg-surface-container-high rounded-full transition-all active:scale-95"><span class="material-symbols-outlined">refresh</span></button>
          <button class="p-2 text-error hover:bg-error-container rounded-full transition-all active:scale-95"><span class="material-symbols-outlined">logout</span></button>
        </div>
      </div>
    </header>`;

  const sr = document.getElementById("sidebar-root");
  if (sr) sr.outerHTML = sidebar;
  const main = document.getElementById("main-root");
  if (main) main.insertAdjacentHTML("afterbegin", topbar);

  // лёгкая анимация появления контента
  document.querySelectorAll("[data-rise]").forEach((el, i) => {
    el.style.animationDelay = i * 50 + "ms";
    el.classList.add("m-rise");
  });
})();
