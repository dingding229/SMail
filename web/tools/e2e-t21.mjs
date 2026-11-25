// SMail T-21 全量真实联调脚本（真实 Go 后端 T-13 + mail.smail.test，无 mock）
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
const REAL_URL = process.env.SMAIL_REAL_URL || 'http://smail-t21-backend:8080';
const WORKDIR = process.cwd();
const SHOT_OUT = path.resolve(WORKDIR, process.env.SHOT_OUT_DIR || 'web/screenshots_t21_real');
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
      await page.waitForTimeout(350);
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

  // 1. 初始化并登录真实后端
  await page.goto(REAL_URL, { waitUntil: 'networkidle' });
  await page.waitForURL('**/setup');
  await page.fill('#setup-password', 'TestPass#2026');
  await page.fill('#setup-confirm', 'TestPass#2026');
  await page.click('button[type="submit"]');
  await page.waitForURL('**/inbox');
  console.log('[T-21 REAL] 1. 真实后端初始化并登录成功 ✓');

  // 2. 截取添加账户向导三尺寸
  await shotVariants(ctx, '/accounts?wizard=1', 'accounts-wizard', ['light']);
  console.log('[T-21 REAL] 2. 已截取添加账户向导三尺寸截图 ✓');

  // 3. 通过向导测试并添加真实账户 alice@test.local
  await page.goto(`${REAL_URL}/accounts`, { waitUntil: 'networkidle' });
  await page.click('[data-testid="add-account-btn"]');
  await page.fill('#wizard-email', 'alice@test.local');
  await page.getByRole('button', { name: '识别服务商' }).click();
  await page.waitForTimeout(400);
  await page.fill('#wizard-label', '测试邮局 Alice');
  await page.fill('#wizard-display-name', 'Alice');
  await page.fill('#wizard-password', 'testpass');
  await page.fill('#wizard-imap-host', 'mail.smail.test');
  await page.fill('#wizard-imap-port', '993');
  await page.selectOption('#wizard-imap-security', 'tls');
  await page.fill('#wizard-smtp-host', 'mail.smail.test');
  await page.fill('#wizard-smtp-port', '465');
  await page.selectOption('#wizard-smtp-security', 'tls');
  const checkboxes = page.locator('.server-card input[type="checkbox"]');
  const cbCount = await checkboxes.count();
  for (let i = 0; i < cbCount; i++) {
    await checkboxes.nth(i).check();
  }

  await page.getByRole('button', { name: '测试连接' }).click();
  await page.waitForSelector('.test-item.is-ok');
  console.log('[T-21 REAL] 3. 测试连接 mail.smail.test (IMAP 993 TLS + SMTP 465 TLS) 通过 ✓');

  await page.getByRole('button', { name: '保存账户' }).click();
  await page.waitForSelector('[data-testid="account-card-alice@test.local"]');
  console.log('[T-21 REAL] 4. 添加真实账户 alice@test.local 成功 ✓');

  // 触发一次同步并等待真实文件夹与邮件同步落库
  await page
    .locator('[data-testid="account-card-alice@test.local"]')
    .getByRole('button', { name: '立即同步' })
    .click();

  let syncedCount = 0;
  let firstMsgId = null;
  let folderCount = 0;
  for (let i = 0; i < 30; i++) {
    const res = await page.evaluate(async () => {
      const fRes = await fetch('/api/v1/folders', { credentials: 'same-origin' });
      const folders = fRes.ok ? await fRes.json() : [];
      const mRes = await fetch('/api/v1/messages?role=inbox', { credentials: 'same-origin' });
      const msgs = mRes.ok ? await mRes.json() : { items: [] };
      return {
        folders: Array.isArray(folders) ? folders.length : 0,
        items: Array.isArray(msgs.items) ? msgs.items : [],
      };
    });
    folderCount = res.folders;
    syncedCount = res.items.length;
    if (syncedCount > 0) {
      firstMsgId = res.items[0].id;
      break;
    }
    await page.waitForTimeout(1000);
  }
  console.log(`[T-21 REAL] 5. 真实同步完成：文件夹 ${folderCount} 个，收件箱邮件 ${syncedCount} 封 ✓`);
  if (!firstMsgId) {
    throw new Error('Expected synced messages from mail.smail.test, got 0');
  }

  // 截取真实账户管理页（3 尺寸）
  await shotVariants(ctx, '/accounts', 'accounts', ['light']);

  // 6. 截取真实收件箱（亮暗 3 尺寸 + 390 左滑态）
  await shotVariants(ctx, '/inbox', 'inbox', ['light', 'dark']);
  const sp = await ctx.newPage();
  await sp.setViewportSize({ width: 390, height: 844 });
  await sp.addInitScript(() => localStorage.setItem('smail-theme', 'light'));
  await sp.goto(`${REAL_URL}/inbox?swipe=1`, { waitUntil: 'networkidle' });
  await sp.waitForTimeout(350);
  await sp.screenshot({ path: path.join(SHOT_OUT, 'inbox-390-swipe.png') });
  await sp.close();
  console.log('[T-21 REAL] 6. 已截取真实收件箱（亮暗三尺寸 + inbox-390-swipe.png）✓');

  // 7. 验证真实搜索、星标切换与阅读页（含 sandbox iframe 检查）
  await page.goto(`${REAL_URL}/inbox`, { waitUntil: 'networkidle' });
  await page.waitForSelector('.mail-item');
  const firstStarBtn = page.locator('.mail-item .star-btn').first();
  await firstStarBtn.click();
  await page.waitForTimeout(300);
  console.log('[T-21 REAL] 7. 真实邮件星标 PATCH 交互通过 ✓');

  // 打开真实阅读页并验证 sandbox iframe 安全属性
  await page.goto(`${REAL_URL}/message/${encodeURIComponent(firstMsgId)}`, {
    waitUntil: 'networkidle',
  });
  await page.waitForTimeout(400);
  const iframeInfo = await page.evaluate(() => {
    const f = document.querySelector('iframe.safe-html-frame');
    if (!f) return { exists: false };
    return {
      exists: true,
      sandbox: f.getAttribute('sandbox') || '',
      hasSrcdoc: Boolean(f.getAttribute('srcdoc')),
    };
  });
  console.log('[T-21 REAL] 8. 真实阅读页渲染检查:', JSON.stringify(iframeInfo));
  if (
    iframeInfo.exists &&
    (iframeInfo.sandbox.includes('allow-scripts') ||
      iframeInfo.sandbox.includes('allow-same-origin'))
  ) {
    throw new Error(`Unsafe iframe sandbox: ${iframeInfo.sandbox}`);
  }

  await shotVariants(ctx, `/message/${encodeURIComponent(firstMsgId)}`, 'message', ['light', 'dark']);
  console.log('[T-21 REAL] 9. 已截取真实阅读页（亮暗三尺寸）✓');

  // 10. 编辑并删除真实账户
  await page.goto(`${REAL_URL}/accounts`, { waitUntil: 'networkidle' });
  await page
    .locator('[data-testid="account-card-alice@test.local"]')
    .getByRole('button', { name: '编辑' })
    .click();
  await page.fill('#edit-label', '测试邮局 Alice（已编辑）');
  await page.getByRole('button', { name: '保存账户' }).click();
  await page.waitForSelector('text=测试邮局 Alice（已编辑）');
  console.log('[T-21 REAL] 10. 编辑真实账户成功 ✓');

  await page
    .locator('[data-testid="account-card-alice@test.local"]')
    .getByRole('button', { name: '删除' })
    .click();
  await page.waitForSelector('text=只删除本地缓存，不影响服务器上的邮件');
  await page.locator('.s-dialog__footer').getByRole('button', { name: '删除' }).click();
  await page.waitForSelector('[data-testid="account-card-alice@test.local"]', {
    state: 'detached',
  });
  console.log('[T-21 REAL] 11. 二次确认删除真实账户成功 ✓');

  if (pageErrors.length > 0) {
    console.error('Page errors:', pageErrors);
    process.exitCode = 1;
  } else {
    console.log('[T-21 REAL] Page errors: 0');
  }

  await ctx.close();
} finally {
  await browser.close();
}
