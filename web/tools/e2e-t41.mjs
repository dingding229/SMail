// SMail T-41 端到端联调与截图脚本：SSE 实时收信、PWA Manifest、离线壳、推送订阅接口、新版写信工具栏
import { execFileSync } from 'node:child_process';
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
const SHOT_OUT = path.resolve(WORKDIR, process.env.SHOT_OUT_DIR || 'web/screenshots_t41');
const MARKER = process.env.T41_MARKER || `t41-${Date.now()}`;
fs.mkdirSync(SHOT_OUT, { recursive: true });

function sendSmtpFromBob(subject, bodyText) {
  const py = `
import smtplib, ssl, sys
from email.message import EmailMessage
msg = EmailMessage()
msg["From"] = "Bob <bob@test.local>"
msg["To"] = "Alice <alice@test.local>"
msg["Subject"] = sys.argv[1]
msg.set_content(sys.argv[2])
ctx = ssl._create_unverified_context()
with smtplib.SMTP_SSL("mail.smail.test", 465, context=ctx, timeout=15) as s:
    s.login("bob@test.local", "testpass")
    s.send_message(msg)
print("SMTP_SENT_OK")
`;
  const out = execFileSync('python3', ['-c', py, subject, bodyText], { encoding: 'utf8' });
  if (!out.includes('SMTP_SENT_OK')) {
    throw new Error(`SMTP send failed: ${out}`);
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

  // 等待样例邮件同步完成
  for (let i = 0; i < 30; i++) {
    const items = await page.evaluate(async () => {
      const r = await fetch('/api/v1/messages?role=inbox', { credentials: 'same-origin' });
      const d = r.ok ? await r.json() : { items: [] };
      return Array.isArray(d.items) ? d.items : [];
    });
    if (items.length > 0) break;
    await page.waitForTimeout(1000);
  }
  console.log('[T-41 E2E] 1. 初始化并同步 alice@test.local 成功 ✓');

  // 2. 验证 PWA Manifest 可安装性（name/display/start_url/shortcuts/icons）
  const manifestCheck = await page.evaluate(async () => {
    const r = await fetch('/manifest.webmanifest');
    if (!r.ok) return { ok: false, reason: `HTTP ${r.status}` };
    const m = await r.json();
    const iconStatuses = [];
    for (const ic of m.icons || []) {
      const ir = await fetch(ic.src);
      iconStatuses.push({ src: ic.src, sizes: ic.sizes, purpose: ic.purpose, status: ir.status });
    }
    return {
      ok:
        m.name === 'SMail' &&
        m.display === 'standalone' &&
        m.start_url === '/inbox' &&
        Array.isArray(m.shortcuts) &&
        m.shortcuts.some((s) => s.url === '/compose') &&
        iconStatuses.length >= 4 &&
        iconStatuses.every((x) => x.status === 200),
      manifest: {
        name: m.name,
        display: m.display,
        start_url: m.start_url,
        shortcuts: (m.shortcuts || []).map((s) => `${s.name}:${s.url}`),
        icons: iconStatuses,
      },
    };
  });
  if (!manifestCheck.ok) {
    throw new Error(`Manifest check failed: ${JSON.stringify(manifestCheck)}`);
  }
  console.log(`[T-41 E2E] 2. PWA Manifest 校验通过: ${JSON.stringify(manifestCheck.manifest)} ✓`);

  // 3. 验证 SSE 实时更新：打开 /inbox，不刷新页面，bob 发信后 15 秒内出现在列表且未读数 +1
  await page.goto(`${REAL_URL}/inbox`, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('.mail-item');
  // 等待首封邮件自动标为已读与未读数同步稳定
  await page.waitForTimeout(1500);
  const beforeUnread = await page.evaluate(() => {
    const el = document.querySelector('.nav-count');
    return el ? Number.parseInt(el.textContent || '0', 10) : 0;
  });

  const liveSubject = `T41实时推送-${MARKER}`;
  sendSmtpFromBob(liveSubject, '你好 Alice，这是一封验证 SSE 实时到达的测试邮件。');

  // 不刷新页面，等待新邮件通过 SSE 自动出现且未读数 +1（上限 15 秒）
  await page.waitForSelector(`.mail-item:has-text("${liveSubject}")`, { timeout: 15000 });
  await page.waitForFunction(
    (expected) => {
      const el = document.querySelector('.nav-count');
      const n = el ? Number.parseInt(el.textContent || '0', 10) : 0;
      return n === expected;
    },
    beforeUnread + 1,
    { timeout: 10000 },
  );
  const afterUnread = beforeUnread + 1;
  console.log(
    `[T-41 E2E] 3. SSE 实时到达验证通过（未刷新页面，未读数 ${beforeUnread} -> ${afterUnread}）✓`,
  );

  // 4. 截取 inbox-1440-newmail.png（展示新邮件浮标）
  const pillPage = await ctx.newPage();
  await pillPage.setViewportSize({ width: 1440, height: 900 });
  await pillPage.goto(`${REAL_URL}/inbox?newmail=1`, { waitUntil: 'domcontentloaded' });
  await pillPage.waitForSelector('.mail-item');
  await pillPage.waitForSelector('[data-testid="new-mail-pill"]');
  await pillPage.waitForTimeout(300);
  await pillPage.screenshot({ path: path.join(SHOT_OUT, 'inbox-1440-newmail.png') });
  await pillPage.close();

  // 5. 验证 Web Push 订阅接口 + /settings 双向同步，并截取 settings-1440 / settings-390
  await page.goto(`${REAL_URL}/settings`, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('[data-testid="push-toggle"]');
  await page.waitForSelector('[data-testid="pwa-install-row"]');
  await page.waitForTimeout(400);
  await page.screenshot({ path: path.join(SHOT_OUT, 'settings-1440.png') });

  // 验证后端 VAPID 公钥 + 订阅注册（201）+ 取消订阅（204）+ 设置同步（200）
  const pushAndSettings = await page.evaluate(async (marker) => {
    const sess = await (await fetch('/api/v1/auth/session')).json();
    const csrf = sess.csrfToken;
    const vapidRes = await fetch('/api/v1/push/vapid-key');
    const vapid = await vapidRes.json();

    // 生成合法 P-256 公钥（65 字节未压缩格式，base64url）与 16 字节 auth
    const keyPair = await crypto.subtle.generateKey(
      { name: 'ECDH', namedCurve: 'P-256' },
      true,
      ['deriveBits'],
    );
    const rawPub = new Uint8Array(await crypto.subtle.exportKey('raw', keyPair.publicKey));
    const authBytes = crypto.getRandomValues(new Uint8Array(16));
    const toB64Url = (bytes) =>
      btoa(String.fromCharCode(...bytes))
        .replace(/\+/g, '-')
        .replace(/\//g, '_')
        .replace(/=+$/, '');

    const endpoint = `https://updates.push.services.mozilla.com/wpush/v2/smail-${marker}`;
    const subRes = await fetch('/api/v1/push/subscriptions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify({
        endpoint,
        deviceName: 'Playwright-T41',
        keys: { p256dh: toB64Url(rawPub), auth: toB64Url(authBytes) },
      }),
    });
    const unsubRes = await fetch('/api/v1/push/subscriptions', {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify({ endpoint }),
    });
    const putSetRes = await fetch('/api/v1/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify({ pageSize: 20, syncIntervalMinutes: 15, blockRemoteImages: true }),
    });
    const getSet = await (await fetch('/api/v1/settings')).json();
    return {
      vapidOk: vapidRes.status === 200 && typeof vapid.publicKey === 'string' && vapid.publicKey.length > 20,
      subStatus: subRes.status,
      unsubStatus: unsubRes.status,
      settingsOk:
        putSetRes.status === 200 &&
        getSet.pageSize === 20 &&
        getSet.syncIntervalMinutes === 15,
    };
  }, MARKER);
  if (
    !pushAndSettings.vapidOk ||
    pushAndSettings.subStatus !== 201 ||
    pushAndSettings.unsubStatus !== 204 ||
    !pushAndSettings.settingsOk
  ) {
    throw new Error(`Push/Settings verification failed: ${JSON.stringify(pushAndSettings)}`);
  }
  console.log(
    `[T-41 E2E] 4. Web Push 订阅(201)/退订(204)与 /settings 同步校验通过: ${JSON.stringify(pushAndSettings)} ✓`,
  );

  // 截取 settings-390.png
  const s390 = await ctx.newPage();
  await s390.setViewportSize({ width: 390, height: 844 });
  await s390.goto(`${REAL_URL}/settings`, { waitUntil: 'domcontentloaded' });
  await s390.waitForSelector('[data-testid="push-toggle"]');
  await s390.waitForTimeout(400);
  const s390Overflow = await s390.evaluate(
    () => document.documentElement.scrollWidth > window.innerWidth,
  );
  if (s390Overflow) throw new Error('Horizontal overflow on settings-390');
  await s390.screenshot({ path: path.join(SHOT_OUT, 'settings-390.png') });
  await s390.close();

  // 6. 截取新版 compose-390-keyboard.png（单行图标工具栏 + 隐藏底部 Tab 栏）
  const kbPage = await ctx.newPage();
  await kbPage.setViewportSize({ width: 390, height: 844 });
  await kbPage.goto(`${REAL_URL}/compose?keyboard=1`, { waitUntil: 'domcontentloaded' });
  await kbPage.waitForSelector('.editor-toolbar');
  await kbPage.waitForTimeout(400);
  const bottomBarCount = await kbPage.locator('.mobile-bottom-bar').count();
  if (bottomBarCount !== 0) {
    throw new Error(`Expected mobile-bottom-bar hidden on keyboard open, found ${bottomBarCount}`);
  }
  await kbPage.screenshot({ path: path.join(SHOT_OUT, 'compose-390-keyboard.png') });
  await kbPage.close();
  console.log('[T-41 E2E] 5. compose-390-keyboard 校验通过（单行图标工具栏 + 隐藏底部栏）✓');

  // 7. 验证离线壳（Service Worker）与“离线中”提示条（context.setOffline(true)），并截取 offline-390.png
  const offPage = await ctx.newPage();
  await offPage.setViewportSize({ width: 390, height: 844 });
  await offPage.goto(`${REAL_URL}/inbox`, { waitUntil: 'domcontentloaded' });
  await offPage.waitForSelector('.mail-item');
  const swCheck = await offPage.evaluate(async () => {
    if (!('serviceWorker' in navigator)) return { active: false, apiCached: [] };
    await navigator.serviceWorker.ready;
    const keys = await caches.keys();
    const apiCached = [];
    for (const k of keys) {
      const cache = await caches.open(k);
      const reqs = await cache.keys();
      for (const req of reqs) {
        if (new URL(req.url).pathname.startsWith('/api')) {
          apiCached.push(req.url);
        }
      }
    }
    return { active: true, cacheCount: keys.length, apiCached };
  });
  if (!swCheck.active || swCheck.apiCached.length > 0) {
    throw new Error(`Service Worker check failed: ${JSON.stringify(swCheck)}`);
  }
  await offPage.reload({ waitUntil: 'domcontentloaded' });
  await offPage.waitForSelector('.mail-item');
  await ctx.setOffline(true);
  await offPage.reload({ waitUntil: 'domcontentloaded' });
  await offPage.waitForSelector('[data-testid="offline-banner"]', { timeout: 10000 });
  await offPage.waitForTimeout(400);
  await offPage.screenshot({ path: path.join(SHOT_OUT, 'offline-390.png') });
  await ctx.setOffline(false);
  await offPage.close();
  console.log(
    `[T-41 E2E] 6. Service Worker 离线壳与“离线中”提示条校验通过 (caches=${swCheck.cacheCount}, apiCached=0) ✓`,
  );

  if (pageErrors.length > 0) {
    console.error('Page errors:', pageErrors);
    process.exitCode = 1;
  } else {
    console.log('[T-41 E2E] Page errors: 0');
  }

  await ctx.close();
} finally {
  await browser.close();
}
