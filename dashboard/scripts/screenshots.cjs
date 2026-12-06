// Real-browser check of the running dashboard (not part of CI).
//
// Needs: gateway + demo site + `npm run dev` already running on 127.0.0.1, and
// Playwright with Chromium installed (e.g. `npx playwright@1.63.0 install chromium`).
//
//   SENTINEL_CHECK_TOKEN=<the ADMIN_TOKEN> node scripts/screenshots.cjs
//
// It visits every page, generates live traffic with scripts/generate-traffic.sh
// (localhost only), and:
//   1. saves screenshots to docs/screenshots/
//   2. runs axe-core (WCAG 2.2 AA incl. colour contrast) on each page
//   3. proves the token never reaches the browser: no request carries an Authorization
//      header and no response body the browser receives contains the token.
const { chromium } = require("playwright");
const { spawn } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");

const BASE = process.env.DASHBOARD_URL || "http://127.0.0.1:5173";
if (!/^http:\/\/(127\.0\.0\.1|localhost)(:\d+)?$/.test(BASE)) {
  console.error("refusing: DASHBOARD_URL must be a localhost URL");
  process.exit(1);
}
const TOKEN = process.env.SENTINEL_CHECK_TOKEN || "";
const ROOT = path.resolve(__dirname, "..", "..");
const OUT = path.join(ROOT, "docs", "screenshots");
const AXE = fs.readFileSync(require.resolve("axe-core/axe.min.js"), "utf8");
fs.mkdirSync(OUT, { recursive: true });

const report = { axe: {}, authHeaders: [], tokenInResponses: [], requests: 0 };

function traffic(rounds) {
  return new Promise((resolve) => {
    const p = spawn("bash", [path.join(ROOT, "scripts", "generate-traffic.sh"), String(rounds)], { stdio: "ignore" });
    p.on("exit", resolve);
  });
}

async function axe(page, name, selector) {
  await page.addScriptTag({ content: AXE });
  const res = await page.evaluate(async (sel) => {
    const r = await axe.run(sel ? document.querySelector(sel) : document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"] },
    });
    return {
      passes: r.passes.length,
      violations: r.violations.map((v) => ({ id: v.id, impact: v.impact, help: v.help, nodes: v.nodes.map((n) => n.target.join(" ")) })),
      incomplete: r.incomplete.map((v) => ({ id: v.id, nodes: v.nodes.length })),
    };
  }, selector || null);
  report.axe[name] = res;
}

function watch(page) {
  page.on("request", (req) => {
    report.requests++;
    const h = req.headers();
    if (h.authorization) report.authHeaders.push(req.url());
  });
  page.on("response", async (res) => {
    if (!TOKEN) return;
    try {
      const body = await res.text();
      if (body.includes(TOKEN)) report.tokenInResponses.push(res.url());
    } catch {
      // streaming (SSE) bodies can't be read in full; the stream only carries events
    }
  });
}

(async () => {
  const browser = await chromium.launch();
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2, reducedMotion: "reduce" });
  const page = await ctx.newPage();
  watch(page);

  // Live first, so traffic generated now also fills the other pages.
  await page.goto(BASE + "/live");
  await page.getByText("Live", { exact: true }).first().waitFor();
  await page.getByRole("status").filter({ hasText: "Live" }).waitFor({ timeout: 10_000 });
  await traffic(3);
  await page.waitForFunction(() => document.querySelectorAll("tbody tr").length >= 20, null, { timeout: 15_000 });
  report.liveRows = await page.locator("tbody tr").count();
  await page.screenshot({ path: path.join(OUT, "live.png") });
  await axe(page, "live");

  await page.goto(BASE + "/");
  await page.getByText(/requests, \d+ blocked/).first().waitFor();
  await page.screenshot({ path: path.join(OUT, "overview.png"), fullPage: true });
  await axe(page, "overview");

  await page.goto(BASE + "/events?action=blocked");
  await page.getByRole("button", { name: /^Details for/ }).first().waitFor();
  await page.screenshot({ path: path.join(OUT, "events.png") });
  await axe(page, "events");
  // Keyboard: Tab to the first row button and press Enter to open the detail panel.
  await page.getByRole("button", { name: /^Details for/ }).first().focus();
  await page.keyboard.press("Enter");
  await page.getByRole("dialog").waitFor();
  await page.getByRole("dialog").getByText(/^(sqli|xss|pt)-\d+$/).first().waitFor();
  await page.screenshot({ path: path.join(OUT, "event-detail.png") });
  await axe(page, "event-detail", "dialog");
  await page.keyboard.press("Escape");

  await page.goto(BASE + "/rules");
  await page.getByRole("heading", { name: /SQL injection/ }).waitFor();
  await page.screenshot({ path: path.join(OUT, "rules.png"), fullPage: true });
  await axe(page, "rules");

  // Tablet width.
  const tablet = await browser.newContext({ viewport: { width: 820, height: 1180 }, deviceScaleFactor: 2, reducedMotion: "reduce" });
  const tp = await tablet.newPage();
  watch(tp);
  await tp.goto(BASE + "/");
  await tp.getByText(/requests, \d+ blocked/).first().waitFor();
  await tp.screenshot({ path: path.join(OUT, "overview-tablet.png") });
  await axe(tp, "overview-tablet");

  await browser.close();
  console.log(JSON.stringify(report, null, 2));
  const violations = Object.values(report.axe).reduce((n, r) => n + r.violations.length, 0);
  if (report.authHeaders.length || report.tokenInResponses.length || violations) process.exit(1);
})().catch((err) => {
  console.error(err);
  console.log(JSON.stringify(report, null, 2));
  process.exit(1);
});
