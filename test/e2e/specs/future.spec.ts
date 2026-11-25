import { test, expect } from '../fixtures';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { createHmac, hkdfSync } from 'node:crypto';

const run = promisify(execFile);
async function mail(...args: string[]): Promise<string> {
  const { stdout } = await run('/tools/mail-helper.sh', args, { env: process.env });
  return stdout.trim();
}

// 这些测试依赖尚未合入的 T-13/T-21；启用时请与最终 UI 文案和可控外链图片源对齐。
test.fixme('向导添加账户、打开邮件并回写已读', async ({ page, authenticated }) => {
  void authenticated;
  const marker = await mail('send');
  try {
    await page.goto('/accounts');
    await page.getByRole('button', { name: /添加账户/ }).click();
    await page.getByLabel('邮箱地址').fill('alice@test.local');
    await page.getByLabel('密码').fill('testpass');
    await page.getByRole('button', { name: /保存账户/ }).click();
    await page.goto('/inbox');
    await expect(page.getByText(marker)).toBeVisible({ timeout: 30_000 });
    await page.getByText(marker).click();
    await expect.poll(() => mail('assert', marker, 'INBOX', 'seen'), { timeout: 30_000 }).toContain('seen');
  } finally { await mail('clean', marker, 'INBOX'); }
});

test.fixme('Bob 发信后 30 秒内在前端出现', async ({ page, mailbox }) => {
  void mailbox;
  await page.goto('/inbox');
  const marker = await mail('send');
  try {
    await expect.poll(async () => { await page.reload(); return page.getByText(marker).count(); }, { timeout: 30_000, intervals: [1000] }).toBeGreaterThan(0);
  } finally { await mail('clean', marker, 'INBOX'); }
});

test.fixme('中文搜索', async ({ page, mailbox }) => {
  void mailbox;
  await page.goto('/inbox');
  await page.getByRole('searchbox').fill('纯文本测试');
  await page.getByRole('searchbox').press('Enter');
  await expect(page.getByText('纯文本测试')).toBeVisible();
});

test.fixme('恶意 HTML 不执行脚本、事件或 javascript 链接', async ({ page, mailbox }) => {
  void mailbox;
  const marker = await mail('send-xss');
  const violations: string[] = [];
  page.on('dialog', (dialog) => { violations.push(dialog.message()); void dialog.dismiss(); });
  page.on('console', (msg) => { if (msg.text().includes('smail-xss-')) violations.push(msg.text()); });
  try {
    await page.goto('/inbox');
    await expect.poll(async () => { await page.reload(); return page.getByText(marker).count(); }, { timeout: 30_000 }).toBeGreaterThan(0);
    await page.getByText(marker).click();
    const iframe = page.locator('iframe');
    await expect(iframe).toBeVisible();
    const frame = page.frameLocator('iframe');
    await expect(frame.locator('script, [onerror], a[href^="javascript:"]')).toHaveCount(0);
    await expect.poll(() => violations.length).toBe(0);
  } finally { await mail('clean', marker, 'INBOX'); }
});

test.fixme('远程图片默认被拦截，允许后由代理加载', async ({ page, mailbox }) => {
  void mailbox;
  const marker = await mail('send-xss');
  try {
    const proxyRequests: string[] = [];
    page.on('request', (request) => { if (request.url().includes('/api/v1/proxy/image')) proxyRequests.push(request.url()); });
    await page.goto('/inbox');
    await expect.poll(async () => { await page.reload(); return page.getByText(marker).count(); }, { timeout: 30_000 }).toBeGreaterThan(0);
    await page.getByText(marker).click();
    expect(proxyRequests).toHaveLength(0);
    const proxied = page.waitForResponse((r) => r.url().includes('/api/v1/proxy/image'));
    await page.getByRole('button', { name: /显示图片/ }).click();
    expect((await proxied).status()).toBe(200); // 启用前须提供可由 SSRF 策略允许的可控外链图片源。
  } finally { await mail('clean', marker, 'INBOX'); }
});

test.fixme('签名媒体 URL：无 Cookie 有效签名 200，篡改或有效过期签名 403', async ({ page, browser, server, mailbox }) => {
  void mailbox;
  const marker = await mail('send-xss');
  try {
    await page.goto('/inbox');
    await expect.poll(async () => { await page.reload(); return page.getByText(marker).count(); }, { timeout: 30_000 }).toBeGreaterThan(0);
    await page.getByText(marker).click();
    const src = await page.frameLocator('iframe').locator('img[src*="/attachments/"]').first().getAttribute('src');
    expect(src).toBeTruthy();
    const signed = new URL(src!, server.url);
    const anonymous = await browser.newContext();
    try {
      expect((await anonymous.request.get(signed.toString())).status()).toBe(200);
      const tampered = new URL(signed); tampered.searchParams.set('sig', 'A'.repeat(43));
      expect((await anonymous.request.get(tampered.toString())).status()).toBe(403);
      // 独立计算已过期但 MAC 正确的签名，避免把篡改 exp 误当作过期验证。
      const exp = String(Math.floor(Date.now() / 1000) - 1);
      const key = Buffer.from(hkdfSync('sha256', server.secret, Buffer.alloc(0), Buffer.from('smail/media-url/v1'), 32));
      const params = new URLSearchParams(); params.set('inline', 'true');
      const signature = createHmac('sha256', key).update(`GET\n${signed.pathname}\n${params.toString()}\n${exp}`).digest('base64url');
      const expired = new URL(signed); expired.searchParams.set('exp', exp); expired.searchParams.set('sig', signature);
      expect((await anonymous.request.get(expired.toString())).status()).toBe(403);
      expect(await anonymous.cookies()).toHaveLength(0);

      // 图片代理同样需要无 Cookie 的有效、篡改和 MAC 正确的过期签名。
      // 该用例启用前必须把 XSS 样本中的 example.invalid 替换为受控公网图片源。
      const proxyResponse = page.waitForResponse((response) => response.url().includes('/api/v1/proxy/image'));
      await page.getByRole('button', { name: /显示图片/ }).click();
      const proxy = new URL((await proxyResponse).url());
      expect((await anonymous.request.get(proxy.toString())).status()).toBe(200);
      const badProxy = new URL(proxy); badProxy.searchParams.set('sig', 'A'.repeat(43));
      expect((await anonymous.request.get(badProxy.toString())).status()).toBe(403);
      const proxyParams = new URLSearchParams(); proxyParams.set('url', proxy.searchParams.get('url')!);
      const proxyMAC = createHmac('sha256', key).update(`GET\n${proxy.pathname}\n${proxyParams.toString()}\n${exp}`).digest('base64url');
      const expiredProxy = new URL(proxy); expiredProxy.searchParams.set('exp', exp); expiredProxy.searchParams.set('sig', proxyMAC);
      expect((await anonymous.request.get(expiredProxy.toString())).status()).toBe(403);
    } finally { await anonymous.close(); }
  } finally { await mail('clean', marker, 'INBOX'); }
});
