import { chromium } from "playwright";
import fs from "node:fs/promises";

const base = process.env.BASE ?? "http://localhost:3311";
await fs.mkdir("screenshots", { recursive: true });

const pages = [
  { path: "/", slug: "home" },
  { path: "/docs", slug: "docs" },
  { path: "/contact", slug: "contact" },
  { path: "/terms", slug: "terms" },
  { path: "/privacy", slug: "privacy" },
  { path: "/guides", slug: "guides" },
  { path: "/guides/configuration", slug: "guide-configuration" },
  { path: "/guides/local-provider", slug: "guide-local-provider" },
  { path: "/guides/new-provider", slug: "guide-new-provider" },
  { path: "/guides/connect-provider", slug: "guide-connect-provider" },
];

const viewports = [
  { name: "desktop", width: 1440, height: 1000 },
  { name: "mobile", width: 390, height: 844 },
];

const report = [];
const browser = await chromium.launch();

/** Scrolls the page once so whileInView reveals fire. */
async function primeReveals(page) {
  await page.evaluate(async () => {
    const step = Math.round(window.innerHeight * 0.7);
    for (let y = 0; y < document.body.scrollHeight; y += step) {
      window.scrollTo(0, y);
      await new Promise((r) => setTimeout(r, 80));
    }
    window.scrollTo(0, 0);
  });
  await page.waitForTimeout(900);
}

/**
 * Chromium's fullPage capture goes blank on very tall pages with lots of
 * backdrop-filter layers, so capture the viewport at successive offsets.
 */
async function captureSegments(page, fileBase, vp) {
  const total = await page.evaluate(() => document.documentElement.scrollHeight);
  const step = Math.floor(vp.height * 0.9);
  let index = 0;
  for (let y = 0; y < total; y += step) {
    await page.evaluate((top) => window.scrollTo(0, top), y);
    await page.waitForTimeout(220);
    await page.screenshot({
      path: `screenshots/${fileBase}-${String(index).padStart(2, "0")}.png`,
      timeout: 60000,
      animations: "disabled",
    });
    index += 1;
  }
  await page.evaluate(() => window.scrollTo(0, 0));
  return index;
}

for (const scheme of ["light", "dark"]) {
  for (const vp of viewports) {
    const context = await browser.newContext({
      viewport: { width: vp.width, height: vp.height },
      colorScheme: scheme,
      deviceScaleFactor: 1,
    });
    const page = await context.newPage();
    const errors = [];
    page.on("pageerror", (e) => errors.push(String(e)));
    page.on("console", (m) => {
      if (m.type() === "error") errors.push(m.text().slice(0, 200));
    });

    for (const p of pages) {
      await page.goto(base + p.path, { waitUntil: "networkidle" });
      await page.waitForTimeout(400);
      await primeReveals(page);

      const segments = await captureSegments(page, `${p.slug}-${scheme}-${vp.name}`, vp);

      const info = await page.evaluate(() => {
        const w = window.innerWidth;
        const offenders = [];
        for (const el of document.querySelectorAll("body *")) {
          const r = el.getBoundingClientRect();
          if (r.width === 0 && r.height === 0) continue;
          if (el.closest(".ambient")) continue;
          if (r.right > w + 1 || r.left < -1) {
            let par = el.parentElement;
            let clipped = false;
            while (par && par !== document.body) {
              const ps = getComputedStyle(par);
              if (["hidden", "auto", "scroll", "clip"].includes(ps.overflowX)) {
                clipped = true;
                break;
              }
              par = par.parentElement;
            }
            if (clipped) continue;
            offenders.push({
              tag: el.tagName.toLowerCase(),
              cls: (el.getAttribute("class") || "").slice(0, 80),
              left: Math.round(r.left),
              right: Math.round(r.right),
            });
          }
        }
        const seen = new Set();
        return {
          overflow: document.documentElement.scrollWidth - w,
          dark: document.documentElement.classList.contains("dark"),
          offenders: offenders.filter((o) => {
            const k = o.tag + o.cls;
            if (seen.has(k)) return false;
            seen.add(k);
            return true;
          }).slice(0, 8),
        };
      });

      report.push({ scheme, vp: vp.name, path: p.path, segments, ...info, errors: errors.splice(0, 3) });
    }
    await context.close();
  }
}

// --- Contact form flow ---
{
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 } });
  const page = await context.newPage();
  await page.goto(base + "/contact", { waitUntil: "networkidle" });

  await page.getByRole("button", { name: /send message/i }).click();
  await page.waitForTimeout(400);

  await page.fill("#contact-name", "Ada Lovelace");
  await page.fill("#contact-email", "ada@example.com");
  await page.fill("#contact-subject", "Deployment question");
  await page.fill("#contact-message", "How do I run the server behind a reverse proxy?");
  await page.getByRole("button", { name: /send message/i }).click();
  await page.waitForTimeout(1400);
  const success = await page.getByText(/Message sent/i).isVisible().catch(() => false);

  const page2 = await context.newPage();
  await page2.goto(base + "/contact", { waitUntil: "networkidle" });
  await page2.fill("#contact-name", "Ada");
  await page2.fill("#contact-email", "not-an-email");
  await page2.fill("#contact-subject", "Hi");
  await page2.fill("#contact-message", "This message is long enough to pass.");
  await page2.getByRole("button", { name: /send message/i }).click();
  await page2.waitForTimeout(900);
  const errorVisible = await page2.getByText(/valid email address/i).isVisible().catch(() => false);

  report.push({ test: "contact-form", success, errorVisible });
  await context.close();
}

await browser.close();
console.log(JSON.stringify(report, null, 2));
