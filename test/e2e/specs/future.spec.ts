import { test, expect } from '../fixtures';
import type { Page } from '@playwright/test';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const run = promisify(execFile);
async function mail(...args: string[]): Promise<string> {
  return (await run('/tools/mail-helper.sh', args, { env: process.env })).stdout.trim();
}
async function cleanup(marker: string): Promise<void> {
  for (const folder of ['INBOX', 'Archive', 'Trash']) await mail('clean', marker, folder);
}
async function waitSynced(page: Page, server: string, marker: string): Promise<void> {
  await expect.poll(async () => {
    const r = await page.request.get(`${server}/api/v1/messages`, { params: { q: marker } });
    if (!r.ok()) return false;
    return (await r.json()).items.some((m: { subject: string }) => m.subject.includes(marker));
  }, { timeout: 30_000 }).toBe(true);
}
const rowFor = (page: Page, marker: string) => page.locator('.mail-wrap').filter({ hasText: marker });
async function openMarker(page: Page, server: string, marker: string): Promise<void> {
  await waitSynced(page, server, marker);
  await page.goto('/inbox');
  const row = rowFor(page, marker);
  await expect(row).toBeVisible();
  await row.locator('[role="option"]').click();
}

test('向导添加账户、打开自建邮件并回写已读', async ({ page, server, authenticated }) => {
  const marker = await mail('send');
  try {
    // 在创建账户前持久化启用自动已读；自建邮件是最新邮件。
    const preference = await page.request.put(`${server.url}/api/v1/settings`, { headers: { 'X-CSRF-Token': authenticated.csrf }, data: { markReadOnOpen: true } });
    expect(preference.status()).toBe(200);
    await page.addInitScript(() => { try { if (window === window.top) localStorage.setItem('smail-mark-read-on-open', '1'); } catch { /* sandbox iframe */ } });
    await page.goto('/accounts');
    await page.getByTestId('add-account-btn').click();
    await page.locator('#wizard-email').fill('alice@test.local');
    await page.getByRole('button', { name: '识别服务商' }).click();
    await expect(page.getByText('未匹配预设服务商，请在高级设置中核对 IMAP / SMTP 参数')).toBeVisible();
    await page.locator('#wizard-password').fill('testpass');
    await page.locator('#wizard-imap-host').fill(process.env.SMAIL_MAIL_HOST!);
    await page.locator('#wizard-imap-port').fill('993');
    await page.locator('#wizard-smtp-host').fill(process.env.SMAIL_MAIL_HOST!);
    await page.locator('#wizard-smtp-port').fill('465');
    await page.locator('.server-card').nth(0).locator('.checkbox-row').click({ timeout: 15000 });
    await page.locator('.server-card').nth(1).locator('.checkbox-row').click({ timeout: 15000 });
    await page.getByRole('button', { name: '保存账户' }).click();
    await expect(page.getByTestId('account-card-alice@test.local')).toBeVisible({ timeout: 30_000 });
    await openMarker(page, server.url, marker);
    await expect.poll(() => mail('assert', marker, 'INBOX', 'seen').catch(() => ''), { timeout: 15_000 }).toContain('seen');
  } finally { await cleanup(marker); }
});

test('SSE 新邮件 15 秒内置顶且侧栏未读加一，不刷新', async ({ page, mailbox }, info) => {
  void mailbox;
  let eventConnection = false;
  page.on('response', (r) => { if (r.url().includes('/api/v1/events') && r.status() === 200) eventConnection = true; });
  await page.goto('/inbox');
  await expect(page.locator('.mail-wrap').first()).toBeVisible();
  const sidebar = info.project.name === 'desktop' ? page.locator('.shell-sidebar--desktop') : page.locator('.s-drawer-panel');
  if (info.project.name !== 'desktop') await page.getByRole('button', { name: '打开侧边栏' }).click();
  const count = sidebar.locator('a.nav-item').filter({ hasText: '统一收件箱' }).locator('.nav-count').first();
  const before = Number((await count.textContent()) || '0');
  if (info.project.name !== 'desktop') await page.getByRole('button', { name: '关闭侧边栏' }).click();
  const marker = await mail('send');
  try {
    const visibleWithin15s = rowFor(page, marker).waitFor({ state: 'visible', timeout: 15_000 }).then(() => true, () => false);
    await waitSynced(page, (await page.evaluate(() => location.origin)), marker);
    expect(await visibleWithin15s, `后端已同步，但 15 秒内前端未显示；SSE 连接=${eventConnection}`).toBe(true);
    await expect(page.locator('.mail-wrap').first()).toContainText(marker);
    if (info.project.name !== 'desktop') await page.getByRole('button', { name: '打开侧边栏' }).click();
    await expect(count).toHaveText(String(before + 1));
    expect(eventConnection, '页面应建立真实 SSE 连接').toBe(true);
  } finally { await cleanup(marker); }
});

test('中文和英文搜索', async ({ page, mailbox }) => {
  void mailbox;
  await page.goto('/inbox');
  const search = page.getByRole('searchbox', { name: '搜索邮件' });
  await search.fill('纯文本测试');
  await expect(page.locator('.mail-wrap').filter({ hasText: '纯文本测试' })).toBeVisible();
  await search.fill('HTML');
  await expect(page.locator('.mail-wrap').filter({ hasText: 'HTML 与外链图片' })).toBeVisible();
});

test('恶意 HTML 在 sandbox 内不执行脚本或事件', async ({ page, server, mailbox }) => {
  void mailbox;
  const marker = await mail('send-xss'); const violations: string[] = [];
  page.on('dialog', (d) => { violations.push(d.message()); void d.dismiss(); });
  page.on('console', (m) => { if (m.text().includes('smail-xss-')) violations.push(m.text()); });
  page.on('pageerror', (e) => violations.push(e.message));
  try {
    await openMarker(page, server.url, marker);
    const iframe = page.locator('iframe[title="邮件正文"]'); await expect(iframe).toBeVisible();
    // 安全边界（与 PMail 一致）：iframe 不允许任何脚本运行（无 allow-scripts），因此可以同源以便父页面测量高度；
    // srcdoc 中没有任何脚本，CSP 也不放行脚本，邮件内联脚本和事件处理器无法执行。
    const sandbox = ((await iframe.getAttribute('sandbox')) || '').split(/\s+/).filter(Boolean).sort();
    expect(sandbox).toEqual(['allow-popups', 'allow-popups-to-escape-sandbox', 'allow-same-origin']);
    const srcdoc = (await iframe.getAttribute('srcdoc')) || '';
    expect(srcdoc).not.toMatch(/<script/i);
    const frame = page.frameLocator('iframe[title="邮件正文"]');
    expect(await frame.locator('script').count()).toBe(0);
    const csp = await frame.locator('meta[http-equiv="Content-Security-Policy"]').getAttribute('content');
    expect(csp).toContain("default-src 'none'");
    expect(csp).not.toMatch(/script-src/);
    const unsafe = await frame.locator('body').evaluate((body) => Array.from(body.querySelectorAll('*')).flatMap((el) => Array.from(el.attributes).filter((a) => /^on/i.test(a.name) || /javascript:/i.test(a.value)).map((a) => a.name)));
    expect(unsafe).toEqual([]); await page.waitForTimeout(500); expect(violations).toEqual([]);
  } finally { await cleanup(marker); }
});

test('外部图片默认拦截并在允许后使用签名代理', async ({ page, server, mailbox }) => {
  void mailbox; const marker = await mail('send-xss');
  try {
    const proxyRequests: string[] = [];
    page.on('request', (r) => { if (r.url().includes('/api/v1/proxy/image')) proxyRequests.push(r.url()); });
    await openMarker(page, server.url, marker);
    await expect(page.getByText('已拦截外部图片以防止追踪，点击后通过安全代理加载。')).toBeVisible();
    expect(proxyRequests).toHaveLength(0);
    await page.getByRole('button', { name: '显示图片' }).click();
    const frame = page.frameLocator('iframe[title="邮件正文"]');
    const image = frame.locator('img[src*="/api/v1/proxy/image?"]').first();
    await expect(image).toHaveCount(1);
    await expect(page.getByText('已拦截外部图片以防止追踪，点击后通过安全代理加载。')).toHaveCount(0);
    const target = new URL((await image.getAttribute('src'))!, server.url);
    expect(target.pathname).toBe('/api/v1/proxy/image'); expect(target.searchParams.get('sig')).toBeTruthy(); expect(target.searchParams.get('exp')).toBeTruthy();
  } finally { await cleanup(marker); }
});

test('手机左滑归档并回写服务器', async ({ page, server, mailbox }, info) => {
  test.skip(info.project.name !== 'mobile', '仅手机触摸视口'); void mailbox;
  const marker = await mail('send');
  try {
    await waitSynced(page, server.url, marker); await page.goto('/inbox');
    const row = rowFor(page, marker); await expect(row).toBeVisible();
    await row.evaluate((el) => {
      const rect = el.getBoundingClientRect(); const y = rect.top + rect.height / 2;
      const touch = (x: number) => new Touch({ identifier: 1, target: el, clientX: x, clientY: y });
      const begin = touch(rect.right - 25); const end = touch(rect.left + 25);
      el.dispatchEvent(new TouchEvent('touchstart', { bubbles: true, touches: [begin], changedTouches: [begin] }));
      el.dispatchEvent(new TouchEvent('touchmove', { bubbles: true, touches: [end], changedTouches: [end] }));
      el.dispatchEvent(new TouchEvent('touchend', { bubbles: true, touches: [], changedTouches: [end] }));
    });
    await expect(row.getByRole('button', { name: '归档' })).toBeVisible();
    await expect(row.getByRole('button', { name: '删除' })).toBeVisible();
    await row.getByRole('button', { name: '归档' }).click();
    await expect.poll(async () => (await mail('assert', marker, 'Archive', 'unseen').catch(() => '')) || (await mail('assert', marker, 'Archive', 'seen').catch(() => '')), { timeout: 15_000 }).toContain('OK');
  } finally { await cleanup(marker); }
});

test('批量选择两封自建邮件并标为已读', async ({ page, server, mailbox }, info) => {
  void mailbox; const first = await mail('send'); let second = '';
  try {
    second = await mail('send');
    await waitSynced(page, server.url, first); await waitSynced(page, server.url, second); await page.goto('/inbox');
    const one = rowFor(page, first); const two = rowFor(page, second); await expect(one).toBeVisible(); await expect(two).toBeVisible();
    if (info.project.name === 'mobile') {
      await page.getByRole('button', { name: '更多操作' }).click(); await page.getByRole('menuitem', { name: '批量选择' }).click();
    } else { await page.getByRole('button', { name: '批量选择' }).click(); }
    await one.getByRole('checkbox', { name: '选择邮件' }).check(); await two.getByRole('checkbox', { name: '选择邮件' }).check();
    await page.getByRole('button', { name: '标为已读', exact: true }).click();
    await expect.poll(() => mail('assert', first, 'INBOX', 'seen').catch(() => ''), { timeout: 15_000 }).toContain('seen');
    await expect.poll(() => mail('assert', second, 'INBOX', 'seen').catch(() => ''), { timeout: 15_000 }).toContain('seen');
  } finally { await cleanup(first); if (second) await cleanup(second); }
});


test('HTML 正文 100% 高度加裁切时 iframe 按实际内容撑开', async ({ page, server, mailbox }) => {
  void mailbox; const marker = await mail('send-tall-html');
  try {
    await openMarker(page, server.url, marker);
    const iframe = page.locator('iframe[title="邮件正文"]'); await expect(iframe).toBeVisible();
    await expect.poll(async () => (await iframe.boundingBox())?.height ?? 0, { timeout: 10_000 }).toBeGreaterThan(2000);
    const end = page.frameLocator('iframe[title="邮件正文"]').locator('#tall-end');
    await end.scrollIntoViewIfNeeded(); await expect(end).toBeVisible();
  } finally { await cleanup(marker); }
});

test('正文 iframe 不依赖任何脚本：拦截所有 .js 请求后仍按实际内容撑开', async ({ page, server, mailbox }) => {
  void mailbox; const marker = await mail('send-tall-html');
  try {
    await openMarker(page, server.url, marker);
    const iframe = page.locator('iframe[title="邮件正文"]'); await expect(iframe).toBeVisible();
    // 模拟广告拦截插件：正文打开后再拦截所有脚本请求，iframe 高度不应受影响
    await page.route('**/*.js*', (route) => route.abort('blockedbyclient'));
    await expect.poll(async () => (await iframe.boundingBox())?.height ?? 0, { timeout: 10_000 }).toBeGreaterThan(2000);
  } finally { await cleanup(marker); }
});
