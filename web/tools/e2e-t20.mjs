// SMail T-20 端到端验证与截图脚本（在测试服务器 Playwright 容器中运行）
// 环境变量：SMAIL_E2E_URL（如 http://smail-e2e-backend:8080）、SHOT_OUT_DIR、DESIGN_OUT_DIR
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
    // try next candidate
  }
}
if (!playwright) {
  throw new Error('Cannot resolve playwright module');
}

const { chromium } = playwright;
const BASE_URL = process.env.SMAIL_E2E_URL || 'http://smail-e2e-backend:8080';
const WORKDIR = process.cwd();
const SHOT_OUT = path.resolve(WORKDIR, process.env.SHOT_OUT_DIR || 'web/screenshots_t20');
const DESIGN_OUT = path.resolve(WORKDIR, process.env.DESIGN_OUT_DIR || 'design/screenshots_t20');
fs.mkdirSync(SHOT_OUT, { recursive: true });
fs.mkdirSync(DESIGN_OUT, { recursive: true });

const VIEWPORTS = [
  { w: 1440, h: 900, tag: '1440' },
  { w: 1024, h: 768, tag: '1024' },
  { w: 390, h: 844, tag: '390' },
];

async function capturePageStates(context, routePath, name) {
  for (const theme of ['light', 'dark']) {
    for (const vp of VIEWPORTS) {
      const page = await context.newPage();
      await page.setViewportSize({ width: vp.w, height: vp.h });
      await page.addInitScript((t) => {
        localStorage.setItem('smail-theme', t);
      }, theme);
      await page.goto(`${BASE_URL}${routePath}`, { waitUntil: 'networkidle' });
      await page.waitForTimeout(250);
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
      if (overflow) {
        throw new Error(`Horizontal overflow on ${name} (${vp.tag}, ${theme})`);
      }
      const suffix = theme === 'dark' ? '-dark' : '';
      await page.screenshot({ path: path.join(SHOT_OUT, `${name}-${vp.tag}${suffix}.png`) });
      await page.close();
    }
  }
}

const browser = await chromium.launch({ headless: true });

try {
  // 1. 截 /setup（初始化前）
  const setupCtx = await browser.newContext({ deviceScaleFactor: 2 });
  await capturePageStates(setupCtx, '/setup', 'setup');
  await setupCtx.close();

  // 2. E2E 主流程：首次 setup → 退出 → 登录 → 修改密码 → 退出 → 用新密码登录
  const e2eCtx = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2 });
  const page = await e2eCtx.newPage();

  const consoleErrors = [];
  page.on('pageerror', (err) => consoleErrors.push(`PageError: ${err.message}`));
  page.on('console', (msg) => {
    if (msg.type() === 'error') consoleErrors.push(`ConsoleError: ${msg.text()}`);
  });

  await page.goto(BASE_URL, { waitUntil: 'networkidle' });
  await page.waitForURL('**/setup');
  console.log('[E2E] 1. 未初始化自动跳转 /setup ✓');

  await page.fill('#setup-password', 'InitPass#2026');
  await page.fill('#setup-confirm', 'InitPass#2026');
  await page.click('button[type="submit"]');
  await page.waitForURL('**/inbox');
  console.log('[E2E] 2. 首次设置密码成功并进入 /inbox ✓');

  // 登录后截取 /inbox 和 /settings 亮/暗 3 尺寸
  await capturePageStates(e2eCtx, '/inbox', 'inbox');
  await capturePageStates(e2eCtx, '/settings', 'settings');
  console.log('[E2E] 3. 已截取 /inbox 与 /settings 亮暗三尺寸截图 ✓');

  // 进入 /settings 退出登录
  await page.goto(`${BASE_URL}/settings`, { waitUntil: 'networkidle' });
  await page.getByRole('button', { name: '退出登录' }).click();
  await page.waitForURL('**/login');
  console.log('[E2E] 4. 退出登录并跳转 /login ✓');

  // 截取 /login 亮/暗 3 尺寸
  await capturePageStates(e2eCtx, '/login', 'login');
  console.log('[E2E] 5. 已截取 /login 亮暗三尺寸截图 ✓');

  // 用初始密码重新登录
  await page.goto(`${BASE_URL}/login`, { waitUntil: 'networkidle' });
  await page.fill('#login-password', 'InitPass#2026');
  await page.click('button[type="submit"]');
  await page.waitForURL('**/inbox');
  console.log('[E2E] 6. 使用初始密码重新登录成功 ✓');

  // 进入 /settings 修改密码
  await page.goto(`${BASE_URL}/settings`, { waitUntil: 'networkidle' });
  await page.fill('#settings-old-password', 'InitPass#2026');
  await page.fill('#settings-new-password', 'NewPass#2026!');
  await page.fill('#settings-confirm-password', 'NewPass#2026!');
  await page.getByRole('button', { name: '更新密码' }).click();
  await page.waitForSelector('.alert--success');
  console.log('[E2E] 7. 修改管理员密码成功 ✓');

  // 退出并用新密码登录
  await page.getByRole('button', { name: '退出登录' }).click();
  await page.waitForURL('**/login');
  await page.fill('#login-password', 'NewPass#2026!');
  await page.click('button[type="submit"]');
  await page.waitForURL('**/inbox');
  console.log('[E2E] 8. 使用新密码重新登录成功 ✓');

  await e2eCtx.close();

  // 3. 同步更新设计稿 compose-1440.png 与 compose-1024.png
  const protoUrl = `file://${encodeURI(path.join(WORKDIR, 'design', 'prototype', 'compose.html'))}?theme=light`;
  for (const vp of [
    { w: 1440, h: 900, tag: '1440' },
    { w: 1024, h: 768, tag: '1024' },
  ]) {
    const ctx = await browser.newContext({ viewport: { width: vp.w, height: vp.h }, deviceScaleFactor: 2 });
    const p = await ctx.newPage();
    await p.goto(protoUrl, { waitUntil: 'load' });
    await p.waitForTimeout(200);
    await p.screenshot({ path: path.join(DESIGN_OUT, `compose-${vp.tag}.png`) });
    await ctx.close();
  }
  console.log('[E2E] 9. 已更新设计稿 compose-1440.png 与 compose-1024.png ✓');

  if (consoleErrors.length > 0) {
    console.error('Console/Page errors:', consoleErrors);
    process.exitCode = 1;
  } else {
    console.log('[E2E] Console/Page errors: 0');
  }
} finally {
  await browser.close();
}
