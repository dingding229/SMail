// T-35 桌面端滚动溢出测量脚本（修复前/修复后均使用同一脚本测量 1464x783、1440x900、1280x720）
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
const SHOT_OUT = process.env.SHOT_OUT_DIR
  ? path.resolve(process.cwd(), process.env.SHOT_OUT_DIR)
  : null;
if (SHOT_OUT) fs.mkdirSync(SHOT_OUT, { recursive: true });

const VIEWPORTS = [
  { w: 1464, h: 783, tag: '1464x783' },
  { w: 1440, h: 900, tag: '1440x900' },
  { w: 1280, h: 720, tag: '1280x720' },
];

const browser = await chromium.launch({ headless: true });

try {
  const ctx = await browser.newContext({
    viewport: { width: 1464, height: 783 },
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

  for (const vp of VIEWPORTS) {
    await page.setViewportSize({ width: vp.w, height: vp.h });
    await page.goto(`${REAL_URL}/inbox`, { waitUntil: 'domcontentloaded' });
    await page.waitForSelector('.mail-wrap');
    await page.waitForTimeout(500);
    // 尝试点击一封较长的邮件（如 HTML/长邮件）
    const longRow = page.locator('.mail-wrap').filter({ hasText: 'HTML' }).first();
    if ((await longRow.count()) > 0) {
      await longRow.locator('[role="option"]').click();
      await page.waitForTimeout(500);
    }
    const metrics = await page.evaluate(() => {
      const docOverflow = document.scrollingElement
        ? document.scrollingElement.scrollHeight - window.innerHeight
        : 0;
      const listEl = document.querySelector('.list-scroll');
      const readerEl = document.querySelector('.reader-scroll');
      const topbar = document.querySelector('.shell-topbar');
      return {
        docOverflow,
        docScrollHeight: document.scrollingElement?.scrollHeight ?? 0,
        innerHeight: window.innerHeight,
        listScrollable: listEl ? listEl.scrollHeight > listEl.clientHeight : false,
        readerScrollHeight: readerEl?.scrollHeight ?? 0,
        readerClientHeight: readerEl?.clientHeight ?? 0,
        topbarTop: topbar ? Math.round(topbar.getBoundingClientRect().top) : -1,
      };
    });
    console.log(`[T-35 Scroll ${vp.tag}] ${JSON.stringify(metrics)}`);

    // 若要求截图且为 1464x783，将列表滚动到中间并验证顶部栏仍在原位
    if (SHOT_OUT && vp.tag === '1464x783') {
      await page.evaluate(() => {
        const listEl = document.querySelector('.list-scroll');
        if (listEl) listEl.scrollTop = Math.round((listEl.scrollHeight - listEl.clientHeight) / 2);
      });
      await page.waitForTimeout(250);
      const afterScroll = await page.evaluate(() => ({
        docScrollTop: document.scrollingElement?.scrollTop ?? 0,
        topbarTop: Math.round(
          document.querySelector('.shell-topbar')?.getBoundingClientRect().top ?? -1,
        ),
        listScrollTop: Math.round(document.querySelector('.list-scroll')?.scrollTop ?? 0),
      }));
      console.log(`[T-35 Scrolled 1464x783] ${JSON.stringify(afterScroll)}`);
      await page.screenshot({ path: path.join(SHOT_OUT, 'inbox-1464x783-scrolled.png') });
    }
  }

  // 若要求截图，同时截取 settings-oauth-1440（亮/暗）和 settings-oauth-390
  if (SHOT_OUT) {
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
      const p = await ctx.newPage();
      await p.setViewportSize({ width: 1440, height: 900 });
      await p.addInitScript((t) => localStorage.setItem('smail-theme', t), theme);
      await p.goto(`${REAL_URL}/settings#oauth`, { waitUntil: 'domcontentloaded' });
      await p.waitForSelector('[data-testid="oauth-clients-section"]', { timeout: 15000 });
      await p.waitForFunction(
        (t) => document.documentElement.getAttribute('data-theme') === t,
        theme,
        { timeout: 10000 },
      );
      await p.locator('[data-testid="oauth-clients-section"]').scrollIntoViewIfNeeded();
      await p.waitForTimeout(350);
      const suffix = theme === 'dark' ? '-dark' : '';
      await p.screenshot({ path: path.join(SHOT_OUT, `settings-oauth-1440${suffix}.png`) });
      await p.close();
    }

    // settings-oauth-390 (light)
    await page.evaluate(
      async ({ token }) => {
        await fetch('/api/v1/settings', {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token },
          body: JSON.stringify({ theme: 'light' }),
        });
      },
      { token: csrf },
    );
    const p390 = await ctx.newPage();
    await p390.setViewportSize({ width: 390, height: 844 });
    await p390.addInitScript(() => localStorage.setItem('smail-theme', 'light'));
    await p390.goto(`${REAL_URL}/settings#oauth`, { waitUntil: 'domcontentloaded' });
    await p390.waitForSelector('[data-testid="oauth-clients-section"]', { timeout: 15000 });
    await p390.locator('[data-testid="oauth-clients-section"]').scrollIntoViewIfNeeded();
    await p390.waitForTimeout(350);
    await p390.screenshot({ path: path.join(SHOT_OUT, 'settings-oauth-390.png') });
    await p390.close();
    console.log('[T-35 Shots] 4 screenshots captured ✓');
  }

  await ctx.close();
} finally {
  await browser.close();
}
