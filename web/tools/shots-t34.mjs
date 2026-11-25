// SMail T-34 视觉回归截图脚本：重截 inbox、compose、settings 在 1440 与 390 宽度下的亮色与暗色版本
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
let playwright;
for (const candidate of ['playwright-core', 'playwright', '/tmp/pw/node_modules/playwright-core']) {
  try {
    playwright = require(candidate);
    break;
  } catch {
    // try next
  }
}
if (!playwright) {
  throw new Error('Cannot resolve playwright module');
}

const { chromium } = playwright;
const REAL_URL = process.env.SMAIL_REAL_URL || 'http://localhost:8080';
const SHOT_OUT = path.resolve(process.cwd(), process.env.SHOT_OUT_DIR || 'web/screenshots_t34');
fs.mkdirSync(SHOT_OUT, { recursive: true });

const ROUTES = [
  { name: 'inbox', path: '/inbox', waitSel: '.mail-wrap' },
  { name: 'compose', path: '/compose', waitSel: '#compose-to' },
  { name: 'settings', path: '/settings', waitSel: '[data-testid="push-toggle"]' },
];

const VIEWPORTS = [
  { w: 1440, h: 900, tag: '1440' },
  { w: 390, h: 844, tag: '390' },
];

const browser = await chromium.launch({ headless: true });

try {
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 2,
  });
  const page = await ctx.newPage();

  // 初始化并添加 alice@test.local
  await page.goto(REAL_URL, { waitUntil: 'domcontentloaded' });
  await page.waitForURL('**/setup');
  await page.fill('#setup-password', 'TestPass#2026');
  await page.fill('#setup-confirm', 'TestPass#2026');
  await page.click('button[type="submit"]');
  await page.waitForURL('**/inbox');

  await page.goto(`${REAL_URL}/accounts`, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('[data-testid="add-account-btn"]');
  await page.click('[data-testid="add-account-btn"]');
  await page.fill('#wizard-email', 'alice@test.local');
  await page.getByRole('button', { name: '识别服务商' }).click();
  await page.waitForSelector('#wizard-imap-host');
  await page.fill('#wizard-label', '测试邮局 Alice');
  await page.fill('#wizard-display-name', 'Alice');
  await page.fill('#wizard-password', 'testpass');
  await page.fill('#wizard-imap-host', 'mail.smail.test');
  await page.fill('#wizard-imap-port', '993');
  await page.selectOption('#wizard-imap-security', 'tls');
  await page.fill('#wizard-smtp-host', 'mail.smail.test');
  await page.fill('#wizard-smtp-port', '465');
  await page.selectOption('#wizard-smtp-security', 'tls');
  const cbs = page.locator('.server-card input[type="checkbox"]');
  for (let i = 0; i < (await cbs.count()); i++) await cbs.nth(i).check();
  await page.getByRole('button', { name: '保存账户' }).click();
  await page.waitForSelector('[data-testid="account-card-alice@test.local"]');
  await page
    .locator('[data-testid="account-card-alice@test.local"]')
    .getByRole('button', { name: '立即同步' })
    .click();

  for (let i = 0; i < 30; i++) {
    const items = await page.evaluate(async () => {
      const r = await fetch('/api/v1/messages?role=inbox', { credentials: 'same-origin' });
      const d = r.ok ? await r.json() : { items: [] };
      return Array.isArray(d.items) ? d.items : [];
    });
    if (items.length > 0) break;
    await page.waitForTimeout(1000);
  }

  const csrf = await page.evaluate(async () => {
    const r = await fetch('/api/v1/auth/session');
    return r.ok ? (await r.json()).csrfToken : '';
  });

  for (const theme of ['light', 'dark']) {
    await page.evaluate(
      async ({ t, token }) => {
        await fetch('/api/v1/settings', {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token },
          body: JSON.stringify({ theme: t }),
        });
      },
      { t: theme, token: csrf },
    );
    for (const r of ROUTES) {
      for (const vp of VIEWPORTS) {
        const p = await ctx.newPage();
        await p.setViewportSize({ width: vp.w, height: vp.h });
        await p.addInitScript((t) => {
          localStorage.setItem('smail-theme', t);
        }, theme);
        await p.goto(`${REAL_URL}${r.path}`, { waitUntil: 'domcontentloaded' });
        await p.waitForSelector(r.waitSel, { timeout: 15000 });
        await p.waitForFunction(
          (t) => document.documentElement.getAttribute('data-theme') === t,
          theme,
          { timeout: 10000 },
        );
        await p.waitForTimeout(350);
        const suffix = theme === 'dark' ? '-dark' : '';
        await p.screenshot({ path: path.join(SHOT_OUT, `${r.name}-${vp.tag}${suffix}.png`) });
        await p.close();
      }
    }
  }
  console.log('[T-34 Shots] 12 screenshots captured ✓');
  await ctx.close();
} finally {
  await browser.close();
}
