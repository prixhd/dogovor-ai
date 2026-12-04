// Draws the 1200x630 share image (public/og.png) in the site's own fonts and
// colours: opens the running site (fonts loaded by next/font), swaps the page
// for the card below and takes a screenshot. Run with the dev server up:
//   node scripts/og-image.mjs [http://localhost:3000]
// TITLE follows the home page h1 and lib/seo.ts (SHARE_IMAGE alt); SUBTITLE
// is a short description of the service for link previews.
import { chromium } from "@playwright/test";
import { fileURLToPath } from "node:url";

const BASE = process.argv[2] || "http://localhost:3000";
const OUT = fileURLToPath(new URL("../public/og.png", import.meta.url));
const TITLE = ["Конструктор", "юридических", "документов"];
const SUBTITLE = "Шаблоны по российскому праву, заполнение по карточкам сторон и ИИ-помощник";

const lines = (n, from) =>
  Array.from({ length: n }, (_, i) => `<div style="height:13px;border-radius:7px;background:var(--line);width:${[100, 88, 96, 78, 92, 70][(i + from) % 6]}%;margin-top:24px"></div>`).join("");

const card = `
<div style="position:fixed;inset:0;width:1200px;height:630px;overflow:hidden;background:var(--bg);color:var(--text);font-family:var(--font-inter),sans-serif">
  <div style="position:absolute;left:84px;top:74px;display:flex;align-items:center;gap:18px;font-family:var(--font-manrope),sans-serif;font-weight:800;font-size:42px;letter-spacing:-0.02em">
    <svg viewBox="0 0 32 32" width="58" height="58"><rect x="4" y="2" width="20" height="26" rx="5" fill="var(--accent)"/><rect x="9" y="6" width="20" height="24" rx="5" fill="var(--text)"/><path d="M14 14h10M14 18.5h10M14 23h6" stroke="var(--bg)" stroke-width="2" stroke-linecap="round"/></svg>
    <span>договор<span style="color:var(--accent)">.ai</span></span>
  </div>
  <h1 style="position:absolute;left:84px;top:178px;margin:0;font-family:var(--font-manrope),sans-serif;font-weight:800;font-size:78px;line-height:1.04;letter-spacing:-0.03em">${TITLE.join("<br>")}</h1>
  <p style="position:absolute;left:84px;top:470px;width:640px;margin:0;font-size:27px;line-height:1.45;color:var(--text-2)">${SUBTITLE}</p>
  <div style="position:absolute;left:820px;top:70px;width:440px;height:560px;border-radius:36px;background:var(--surface);box-shadow:0 30px 60px rgba(60,48,30,.12);transform:rotate(-3deg);padding:56px 48px;box-sizing:border-box">
    <div style="height:15px;width:58%;border-radius:8px;background:var(--text)"></div>
    ${lines(6, 0)}
    <div style="height:13px;width:44%;border-radius:7px;background:var(--accent);margin-top:34px"></div>
    ${lines(2, 2)}
  </div>
</div>`;

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1200, height: 630 }, colorScheme: "light" });
await page.goto(BASE, { waitUntil: "networkidle" });
await page.evaluate((html) => {
  document.documentElement.setAttribute("data-theme", "light");
  document.documentElement.classList.remove("dark");
  document.body.innerHTML = html;
}, card);
await page.evaluate(() => document.fonts.ready);
await page.screenshot({ path: OUT, clip: { x: 0, y: 0, width: 1200, height: 630 } });
await browser.close();
console.log("written", OUT);
