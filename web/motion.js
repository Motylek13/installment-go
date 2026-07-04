/* motion.js — управление слоем «v2» (анимации/новый дизайн).
 * Тумблер сохраняется в localStorage. v1 (текущий дизайн) — дефолт; v2 включается
 * пользователем и в любой момент выключается (откат). Не трогает данные/логику.
 */
(function () {
  "use strict";

  var KEY = "installment_motion";
  var reduce = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  function isOn() {
    return localStorage.getItem(KEY) === "v2";
  }

  function revealPage(pageEl) {
    if (!pageEl || reduce) return;
    var kids = pageEl.children;
    for (var i = 0; i < kids.length; i++) {
      var el = kids[i];
      if (el.classList && el.classList.contains("hidden")) continue;
      el.style.setProperty("--m-i", i);
      el.classList.remove("m-rise");
      // reflow для перезапуска анимации при каждом входе на страницу
      void el.offsetWidth;
      el.classList.add("m-rise");
    }
  }

  function apply(on) {
    document.body.classList.toggle("motion-v2", on);
    var t = document.getElementById("motionToggle");
    if (t) t.checked = on;
    if (on) {
      var active = document.querySelector(".page.active");
      if (active) revealPage(active);
    }
  }

  function enable() {
    localStorage.setItem(KEY, "v2");
    apply(true);
  }
  function disable() {
    localStorage.removeItem(KEY);
    apply(false);
    // снять временные классы анимаций
    document.querySelectorAll(".m-rise").forEach(function (el) {
      el.classList.remove("m-rise");
      el.style.removeProperty("--m-i");
    });
  }

  // Наблюдаем за активацией страниц → перезапускаем stagger при навигации.
  try {
    var obs = new MutationObserver(function (muts) {
      if (!isOn() || reduce) return;
      for (var i = 0; i < muts.length; i++) {
        var el = muts[i].target;
        if (el.classList && el.classList.contains("page") && el.classList.contains("active")) {
          revealPage(el);
        }
      }
    });
    document.querySelectorAll(".page").forEach(function (p) {
      obs.observe(p, { attributes: true, attributeFilter: ["class"] });
    });
  } catch (e) {
    /* MutationObserver всегда есть в целевых браузерах */
  }

  // Делегированный обработчик тумблера (настройки могут перерисовываться).
  document.addEventListener("change", function (e) {
    if (e.target && e.target.id === "motionToggle") {
      e.target.checked ? enable() : disable();
    }
  });

  window.Motion = { enable: enable, disable: disable, isOn: isOn, reveal: revealPage };

  // Инициализация при загрузке.
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", function () { apply(isOn()); });
  } else {
    apply(isOn());
  }
})();
