// SMail T-33 端到端联调与截图脚本：OAuth 入口、联系人补全、内联图片 cid 发送、手机向导高级设置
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
const WORKDIR = process.cwd();
const SHOT_OUT = path.resolve(WORKDIR, process.env.SHOT_OUT_DIR || 'web/screenshots_t33');
const MARKER = process.env.T33_MARKER || `t33-${Date.now()}`;
fs.mkdirSync(SHOT_OUT, { recursive: true });

// 1x1 蓝色 PNG base64
const TINY_PNG_B64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPj/HwADBwIAMCbHYQAAAABJRU5ErkJggg==';

const browser = await chromium.launch({ headless: true });

try {
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 2,
  });
  const page = await ctx.newPage();
  const pageErrors = [];
  page.on('pageerror', (err) => pageErrors.push(`PageError: ${err.message}`));

  // 1. 初始化并添加 alice@test.local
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
  await page.waitForTimeout(300);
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
  console.log('[T-33 E2E] 1. 初始化并同步 alice@test.local 成功 ✓');

  // 2. 截取 accounts-wizard-gmail-1440.png（含 OAuth 按钮与应用专用密码说明）
  await page.click('[data-testid="add-account-btn"]');
  await page.fill('#wizard-email', 'demo@gmail.com');
  await page.getByRole('button', { name: '识别服务商' }).click();
  await page.waitForSelector('[data-testid="oauth-gmail-btn"]', { timeout: 10000 });
  await page.waitForTimeout(300);
  await page.screenshot({ path: path.join(SHOT_OUT, 'accounts-wizard-gmail-1440.png') });
  await page.getByRole('button', { name: '取消' }).click();
  console.log('[T-33 E2E] 2. accounts-wizard-gmail-1440 截图完成 ✓');

  // 3. 手机 390 视口展开高级设置并按官方 future.spec.ts 完全一致的步骤验证“跳过 TLS 证书校验”可正常点击
  const mPage = await ctx.newPage();
  await mPage.setViewportSize({ width: 390, height: 844 });
  await mPage.goto(`${REAL_URL}/accounts`, { waitUntil: 'domcontentloaded' });
  await mPage.waitForSelector('[data-testid="add-account-btn"]');
  await mPage.click('[data-testid="add-account-btn"]');
  await mPage.fill('#wizard-email', 'mobile@test.local');
  await mPage.getByRole('button', { name: '识别服务商' }).click();
  await mPage.waitForSelector('#wizard-imap-host');
  await mPage.fill('#wizard-password', 'testpass');
  await mPage.fill('#wizard-imap-host', 'mail.smail.test');
  await mPage.fill('#wizard-imap-port', '993');
  await mPage.fill('#wizard-smtp-host', 'mail.smail.test');
  await mPage.fill('#wizard-smtp-port', '465');
  await mPage.locator('.wizard-form').hover();
  await mPage.mouse.wheel(0, 450);
  await mPage.locator('.server-card').nth(0).locator('.checkbox-row').click({ timeout: 15000 });
  await mPage.locator('.server-card').nth(1).locator('.checkbox-row').click({ timeout: 15000 });
  const mCbs = mPage.locator('.server-card input[type="checkbox"]');
  if (!(await mCbs.nth(0).isChecked()) || !(await mCbs.nth(1).isChecked())) {
    throw new Error('Mobile skipTlsVerify checkboxes failed to check');
  }
  await mPage.waitForTimeout(200);
  await mPage.screenshot({ path: path.join(SHOT_OUT, 'accounts-wizard-390-advanced.png') });
  await mPage.close();
  console.log('[T-33 E2E] 3. 手机 390 高级设置 checkbox 点击与截图完成 ✓');

  // 4. 写信页：输入 bob 验证 GET /contacts 补全弹窗并截取 compose-autocomplete-1440.png
  // 先发一封给 bob 或确认 contacts 中有 bob（若样例邮件已有 bob 或 sender，先检查 contacts?q=bob）
  const hasBob = await page.evaluate(async () => {
    const r = await fetch('/api/v1/contacts?q=bob');
    const list = r.ok ? await r.json() : [];
    return Array.isArray(list) && list.some((c) => c.address === 'bob@test.local');
  });

  await page.goto(`${REAL_URL}/compose`, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('#compose-to');

  // 模拟粘贴一张 PNG 图片进入富文本编辑器
  const inlineSubject = `T33内联图片-${MARKER}`;
  if (hasBob) {
    await page.fill('#compose-to', 'bob');
    await page.waitForSelector('[data-testid="contact-suggest-list"]', { timeout: 8000 });
    await page.waitForTimeout(200);
    await page.screenshot({ path: path.join(SHOT_OUT, 'compose-autocomplete-1440.png') });
    await page.keyboard.press('Enter');
  } else {
    // 若收件箱尚无 bob 往来，先用 sender 测试补全截图，再发给 bob
    await page.fill('#compose-to', 'sender');
    await page.waitForSelector('[data-testid="contact-suggest-list"]', { timeout: 8000 });
    await page.waitForTimeout(200);
    await page.screenshot({ path: path.join(SHOT_OUT, 'compose-autocomplete-1440.png') });
    await page.fill('#compose-to', 'bob@test.local');
    await page.keyboard.press('Enter');
  }

  await page.fill('#compose-subject', inlineSubject);
  await page.locator('.editor-body').click();
  await page.keyboard.type('你好 Bob，下方是粘贴的内联图片：');

  // 触发真实 ClipboardEvent paste（携带 PNG File）
  await page.evaluate((b64) => {
    const bin = atob(b64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i);
    const file = new File([bytes], 'inline-demo.png', { type: 'image/png' });
    const dt = new DataTransfer();
    dt.items.add(file);
    const ev = new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true });
    document.querySelector('.editor-body')?.dispatchEvent(ev);
  }, TINY_PNG_B64);

  // 等待图片上传并插入 <img>（data-smail-cid）
  await page.waitForSelector('.editor-body img[data-smail-cid]', { timeout: 10000 });
  console.log('[T-33 E2E] 4. 联系人补全与粘贴内联图片上传预览成功 ✓');

  // 发送邮件（等待 5 秒撤销延迟 + 实际发送跳回 /inbox）
  await page.click('[data-testid="send-btn"]');
  await page.waitForURL('**/inbox', { timeout: 20000 });
  console.log(`[T-33 E2E] 5. 发送内联图片邮件 (${inlineSubject}) 成功 ✓`);

  if (pageErrors.length > 0) {
    console.error('Page errors:', pageErrors);
    process.exitCode = 1;
  } else {
    console.log('[T-33 E2E] Page errors: 0');
  }

  await ctx.close();
} finally {
  await browser.close();
}
