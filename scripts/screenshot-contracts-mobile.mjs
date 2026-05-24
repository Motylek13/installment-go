#!/usr/bin/env node
import { chromium } from "playwright";
import { resolve, dirname } from "path";
import { fileURLToPath } from "url";

const __dirname = dirname(fileURLToPath(import.meta.url));
const root = resolve(__dirname, "..");
const outPath = resolve(root, "contracts-mobile-check.png");
const base = process.env.SCREENSHOT_BASE_URL || "http://127.0.0.1:8080";

const samples = [
  { number: "R-46", status: "active", subtitle: "Иван Петров", payment: "19 380,00", remaining: "155 040,00", term: 9 },
  { number: "R-45", status: "active", subtitle: "Samsung Galaxy S24", payment: "12 500,00", remaining: "87 500,00", term: 12 },
  { number: "R-44", status: "overdue", subtitle: "Мария Сидорова", payment: "8 200,00", remaining: "24 600,00", term: 6 },
  { number: "R-43", status: "active", subtitle: "MacBook Air M3", payment: "31 000,00", remaining: "248 000,00", term: 10 },
  { number: "R-42", status: "completed", subtitle: "Алексей К.", payment: "5 400,00", remaining: "0,00", term: 4 },
];

const statusClass = { active: "success", overdue: "warning", completed: "neutral" };

function cardHtml(c) {
  return `
  <button type="button" class="item contract-list-item">
    <div class="contract-list-head">
      <span class="contract-list-number">${c.number}</span>
      <span class="pill ${statusClass[c.status] || "neutral"}">${c.status}</span>
    </div>
    <div class="contract-list-body">
      <div class="contract-list-subtitle muted">${c.subtitle}</div>
      <div class="contract-list-payment">${c.payment} RUB / мес.</div>
      <div class="contract-list-meta muted">Остаток ${c.remaining} RUB · ${c.term} мес.</div>
    </div>
  </button>`;
}

const cards = samples.map(cardHtml).join("");

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 430, height: 932 } });
const css = await fetch(`${base}/styles.css?v=77`).then((r) => r.text());
await page.setContent(`<!DOCTYPE html><html><head><meta charset="utf-8"><style>${css}
body { margin: 0; background: var(--bg); padding: 16px; }
.panel { background: var(--panel); border-radius: 18px; padding: 16px; }
</style></head><body>
<div class="panel contracts-list-panel"><div id="contractList" class="list">${cards}</div></div>
</body></html>`);
await page.waitForTimeout(300);
await page.screenshot({ path: outPath, fullPage: true });
const boxes = await page.locator(".contract-list-item").evaluateAll((nodes) =>
  nodes.map((node) => {
    const r = node.getBoundingClientRect();
    return { top: Math.round(r.top), height: Math.round(r.height), bottom: Math.round(r.bottom) };
  }),
);
let overlap = false;
for (let i = 1; i < boxes.length; i++) {
  if (boxes[i].top < boxes[i - 1].bottom - 1) overlap = true;
}
console.log(JSON.stringify({ outPath, overlap, boxes }, null, 2));
await browser.close();
process.exit(overlap ? 2 : 0);
