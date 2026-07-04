/* head.js — общий <head> для всех макетов InstallmentGo v2.
 * Подключается первым тегом в <head>: внедряет шрифты, Tailwind CDN и токены
 * дизайн-системы (как в дашборде от Stitch). */
(function () {
  window.__twcfg = {
    darkMode: "class",
    theme: {
      extend: {
        colors: {
          "on-primary": "#ffffff",
          "surface-container-low": "#f3f4f6",
          "surface-container": "#edeef0",
          "surface-dim": "#d9dadc",
          "outline": "#737688",
          "outline-variant": "#c3c5d9",
          "on-background": "#191c1e",
          "surface-container-highest": "#e1e2e4",
          "primary": "#0046d4",
          "primary-fixed": "#dce1ff",
          "on-surface": "#191c1e",
          "secondary-container": "#e4e1ea",
          "surface-container-high": "#e7e8ea",
          "surface": "#f8f9fb",
          "surface-container-lowest": "#ffffff",
          "error-container": "#ffdad6",
          "primary-fixed-dim": "#b6c4ff",
          "on-surface-variant": "#434656",
          "inverse-primary": "#b6c4ff",
          "primary-container": "#1f5eff",
          "secondary": "#5e5e65",
          "background": "#f8f9fb",
          "surface-variant": "#e1e2e4",
          "error": "#ba1a1a",
          "on-error": "#ffffff",
        },
        borderRadius: { DEFAULT: "0.25rem", lg: "0.5rem", xl: "0.75rem", full: "9999px" },
        spacing: { "container-margin": "32px", gutter: "20px", lg: "24px", sm: "8px", md: "16px", base: "4px", xl: "32px", xs: "4px" },
        fontFamily: {
          "body-lg": ["Hanken Grotesk"], "body-md": ["Hanken Grotesk"], "data-mono": ["Hanken Grotesk"],
          "headline-lg": ["Plus Jakarta Sans"], "headline-md": ["Plus Jakarta Sans"],
          "body-sm": ["Hanken Grotesk"], "headline-xl": ["Plus Jakarta Sans"], "label-caps": ["Hanken Grotesk"],
        },
        fontSize: {
          "body-lg": ["16px", { lineHeight: "1.6", fontWeight: "400" }],
          "body-md": ["14px", { lineHeight: "1.5", fontWeight: "400" }],
          "data-mono": ["14px", { lineHeight: "1", fontWeight: "600" }],
          "headline-lg": ["28px", { lineHeight: "1.2", fontWeight: "700" }],
          "headline-md": ["20px", { lineHeight: "1.4", fontWeight: "600" }],
          "body-sm": ["12px", { lineHeight: "1.4", fontWeight: "400" }],
          "headline-xl": ["36px", { lineHeight: "1.2", letterSpacing: "-0.02em", fontWeight: "700" }],
          "label-caps": ["11px", { lineHeight: "1", letterSpacing: "0.05em", fontWeight: "600" }],
        },
      },
    },
  };

  document.write(
    '<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Hanken+Grotesk:wght@400;600;700&family=Plus+Jakarta+Sans:wght@600;700;800&family=Unbounded:wght@700&display=swap"/>' +
    '<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Material+Symbols+Outlined:wght,FILL@100..700,0..1&display=swap"/>' +
    '<scr' + 'ipt src="https://cdn.tailwindcss.com?plugins=forms,container-queries"></scr' + 'ipt>' +
    '<scr' + 'ipt>tailwind.config = window.__twcfg;</scr' + 'ipt>' +
    '<style>' +
    ".material-symbols-outlined{font-variation-settings:'FILL' 0,'wght' 400,'GRAD' 0,'opsz' 24;vertical-align:middle;}" +
    "body{font-family:'Hanken Grotesk',sans-serif;background-color:#F3F4F6;}" +
    ".font-unbounded{font-family:'Unbounded',cursive;}" +
    ".scrollbar-hide::-webkit-scrollbar{display:none;}.scrollbar-hide{-ms-overflow-style:none;scrollbar-width:none;}" +
    "@keyframes m-rise{from{opacity:0;transform:translateY(14px)}to{opacity:1;transform:none}}" +
    ".m-rise{animation:m-rise .45s cubic-bezier(.22,.61,.36,1) both}" +
    "</style>"
  );
})();
