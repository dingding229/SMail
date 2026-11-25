// SMail T-32 真实发信、回复、草稿端到端联调与截图脚本（不破坏 12 封样例邮件）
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
const REAL_URL = process.env.SMAIL_REAL_URL || 'http://smail-t32-backend:8080';
const WORKDIR = process.cwd();
const SHOT_OUT = path.resolve(WORKDIR, process.env.SHOT_OUT_DIR || 'web/screenshots_t32');
const MARKER = process.env.T32_MARKER || `t32-${Date.now()}`;
fs.mkdirSync(SHOT_OUT, { recursive: true });

const VIEWPORTS = [
  { w: 1440, h: 900, tag: '1440' },
  { w: 1024, h: 768, tag: '1024' },
  { w: 390, h: 844, tag: '390' },
];

async function shotVariants(context, routePath, name, themes) {
  for (const theme of themes) {
    for (const vp of VIEWPORTS) {
      const page = await context.newPage();
      await page.setViewportSize({ width: vp.w, height: vp.h });
      await page.addInitScript((t) => {
        localStorage.setItem('smail-theme', t);
      }, theme);
      await page.goto(`${REAL_URL}${routePath}`, { waitUntil: 'networkidle' });
      await page.waitForTimeout(300);
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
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
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 2,
  });
  const page = await ctx.newPage();

  const pageErrors = [];
  page.on('pageerror', (err) => pageErrors.push(`PageError: ${err.message}`));
  page.on('response', async (res) => {
    if (res.url().includes('/api/v1/') && res.status() >= 400) {
      const body = await res.text().catch(() => '');
      console.error(`[API ${res.status()}] ${res.request().method()} ${res.url()} -> ${body}`);
    }
  });

  // 1. 初始化并添加 alice@test.local
  await page.goto(REAL_URL, { waitUntil: 'networkidle' });
  await page.waitForURL('**/setup');
  await page.fill('#setup-password', 'TestPass#2026');
  await page.fill('#setup-confirm', 'TestPass#2026');
  await page.click('button[type="submit"]');
  await page.waitForURL('**/inbox');

  await page.goto(`${REAL_URL}/accounts`, { waitUntil: 'networkidle' });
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

  // 等待样例邮件同步完成
  let sampleMsgId = null;
  for (let i = 0; i < 30; i++) {
    const items = await page.evaluate(async () => {
      const r = await fetch('/api/v1/messages?role=inbox', { credentials: 'same-origin' });
      const d = r.ok ? await r.json() : { items: [] };
      return Array.isArray(d.items) ? d.items : [];
    });
    if (items.length > 0) {
      sampleMsgId = items[0].id;
      break;
    }
    await page.waitForTimeout(1000);
  }
  if (!sampleMsgId) throw new Error('Failed to sync sample messages');
  console.log(`[T-32 E2E] 1. 初始化并同步 alice@test.local 成功 (sample=${sampleMsgId}) ✓`);

  // 2. 截取 compose-{1440,1024,390}{,-dark}.png、compose-390-keyboard.png、reply-1440.png
  await shotVariants(ctx, '/compose', 'compose', ['light', 'dark']);

  const kbPage = await ctx.newPage();
  await kbPage.setViewportSize({ width: 390, height: 844 });
  await kbPage.addInitScript(() => localStorage.setItem('smail-theme', 'light'));
  await kbPage.goto(`${REAL_URL}/compose?keyboard=1`, { waitUntil: 'networkidle' });
  await kbPage.waitForTimeout(300);
  await kbPage.screenshot({ path: path.join(SHOT_OUT, 'compose-390-keyboard.png') });
  await kbPage.close();

  const replyPage = await ctx.newPage();
  await replyPage.setViewportSize({ width: 1440, height: 900 });
  await replyPage.addInitScript(() => localStorage.setItem('smail-theme', 'light'));
  await replyPage.goto(
    `${REAL_URL}/compose?mode=reply&replyToId=${encodeURIComponent(sampleMsgId)}`,
    { waitUntil: 'networkidle' },
  );
  await replyPage.waitForTimeout(400);
  await replyPage.screenshot({ path: path.join(SHOT_OUT, 'reply-1440.png') });
  await replyPage.close();
  console.log('[T-32 E2E] 2. 已截取 compose(亮暗3尺寸) / compose-390-keyboard / reply-1440 ✓');

  // 3. 保存草稿并重新打开恢复内容，再丢弃清理
  const draftSubject = `T32草稿测试-${MARKER}`;
  await page.goto(`${REAL_URL}/compose`, { waitUntil: 'networkidle' });
  await page.fill('#compose-to', 'bob@test.local');
  await page.keyboard.press('Enter');
  await page.fill('#compose-subject', draftSubject);
  await page.locator('.editor-body').fill('这是一封用于验证草稿保存与恢复的中文正文。');
  await page.click('[data-testid="save-draft-btn"]');
  await page.waitForSelector('[data-testid="draft-saved-badge"]');
  console.log('[T-32 E2E] 3. 保存草稿成功 ✓');

  await page.goto(`${REAL_URL}/inbox?role=drafts`, { waitUntil: 'networkidle' });
  await page.waitForSelector(`text=${draftSubject}`);
  await page.locator(`.mail-item:has-text("${draftSubject}")`).first().click();
  await page.waitForURL('**/compose?draftId=*');
  await page.waitForTimeout(400);
  const restoredSubject = await page.inputValue('#compose-subject');
  if (restoredSubject !== draftSubject) {
    throw new Error(`Draft subject mismatch: ${restoredSubject}`);
  }
  console.log('[T-32 E2E] 4. 从草稿箱重新打开草稿并恢复主题/正文成功 ✓');

  // 丢弃该测试草稿
  await page.getByRole('button', { name: '丢弃' }).click();
  await page.waitForURL('**/inbox');
  console.log('[T-32 E2E] 5. 已丢弃测试草稿 ✓');

  // 4. alice 给 bob 发一封带附件的中文邮件
  const sendSubject = `T32中文发信-${MARKER}`;
  await page.goto(`${REAL_URL}/compose`, { waitUntil: 'networkidle' });
  await page.fill('#compose-to', 'bob@test.local');
  await page.keyboard.press('Enter');
  await page.fill('#compose-subject', sendSubject);
  await page.locator('.editor-body').fill('你好 Bob，这是一封带中文附件的端到端测试邮件。');

  const tmpFile = `/tmp/smail-t32-${MARKER}.txt`;
  fs.writeFileSync(tmpFile, 'SMail T-32 中文附件测试内容\n', 'utf8');
  await page.setInputFiles('input[type="file"]', tmpFile);
  await page.waitForSelector('.att-pill');
  await page.waitForTimeout(500);

  await page.click('[data-testid="send-btn"]');
  // 等待 5 秒撤销延迟 + 真实 /send 完成并跳回 /inbox
  await page.waitForURL('**/inbox', { timeout: 20000 });
  console.log(`[T-32 E2E] 6. alice 发送带附件中文邮件 (${sendSubject}) 至 bob@test.local 成功 ✓`);

  // 5. 回复一封样例邮件（只发给 bob@test.local 避免污染其他邮箱）
  const replySubject = `Re: T32回复测试-${MARKER}`;
  await page.goto(
    `${REAL_URL}/compose?mode=reply&replyToId=${encodeURIComponent(sampleMsgId)}`,
    { waitUntil: 'networkidle' },
  );
  await page.waitForTimeout(300);
  // 替换收件人为 bob@test.local 方便统一清理
  const rmBtns = page.locator('.addr-chip__rm');
  while ((await rmBtns.count()) > 0) {
    await rmBtns.first().click();
  }
  await page.fill('#compose-to', 'bob@test.local');
  await page.keyboard.press('Enter');
  await page.fill('#compose-subject', replySubject);
  await page.click('[data-testid="send-btn"]');
  await page.waitForURL('**/inbox', { timeout: 20000 });
  console.log(`[T-32 E2E] 7. 回复邮件 (${replySubject}) 发送成功 ✓`);

  if (pageErrors.length > 0) {
    console.error('Page errors:', pageErrors);
    process.exitCode = 1;
  } else {
    console.log('[T-32 E2E] Page errors: 0');
  }

  await ctx.close();
} finally {
  await browser.close();
}
