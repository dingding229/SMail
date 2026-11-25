import { test, expect } from '../fixtures';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { createHmac, hkdfSync } from 'node:crypto';

const run = promisify(execFile);
async function mail(...args: string[]): Promise<string> {
  return (await run('/tools/mail-helper.sh', args, { env: process.env })).stdout.trim();
}
function sign(secret: Buffer, u: URL, keyName: string, exp: number): string {
  const value = u.searchParams.get(keyName);
  if (!value) throw new Error('缺少签名业务参数');
  const key = Buffer.from(hkdfSync('sha256', secret, Buffer.alloc(0), Buffer.from('smail/media-url/v1'), 32));
  const business = new URLSearchParams(); business.set(keyName, value);
  const sig = createHmac('sha256', key).update(`GET\n${u.pathname}\n${business.toString()}\n${exp}`).digest('base64url');
  const result = new URL(u); result.search = business.toString();
  result.searchParams.set('exp', String(exp)); result.searchParams.set('sig', sig);
  return result.toString();
}

test('签名媒体可匿名访问且篡改、过期及跨接口签名被拒绝', async ({ page, browser, server, mailbox }) => {
  void mailbox;
  const marker = await mail('send-xss');
  try {
    let id = '';
    await expect.poll(async () => {
      const r = await page.request.get(`${server.url}/api/v1/messages`, { params: { q: marker } });
      if (!r.ok()) return false;
      const result = await r.json();
      id = result.items.find((m: { subject: string }) => m.subject.includes(marker))?.id ?? '';
      return !!id;
    }, { timeout: 45_000 }).toBe(true);
    const detail = await page.request.get(`${server.url}/api/v1/messages/${id}?allowRemoteImages=true`);
    expect(detail.status()).toBe(200);
    const result = await detail.json();
    const sources = await page.evaluate((content) => {
      const parsed = new DOMParser().parseFromString(content, 'text/html');
      return Array.from(parsed.querySelectorAll('img')).map((img) => img.getAttribute('src') || '');
    }, result.html as string);
    const attachment = new URL(sources.find((s) => s.includes('/attachments/'))!, server.url);
    const proxy = new URL(sources.find((s) => s.includes('/proxy/image'))!, server.url);
    const anonymous = await browser.newContext();
    try {
      expect(await anonymous.cookies()).toHaveLength(0);
      expect((await anonymous.request.get(attachment.toString())).status()).toBe(200);
      expect((await anonymous.request.get(`${server.url}${attachment.pathname}?inline=true`)).status()).toBe(401);
      for (const [url, name] of [[attachment, 'inline'], [proxy, 'url']] as const) {
        const bad = new URL(url); bad.searchParams.set('sig', 'A'.repeat(43));
        expect((await anonymous.request.get(bad.toString())).status()).toBe(403);
        expect((await anonymous.request.get(sign(server.secret, url, name, Math.floor(Date.now()/1000)-1))).status()).toBe(403);
      }
      const modified = new URL(proxy); modified.searchParams.set('url', 'http://127.0.0.1/');
      expect((await anonymous.request.get(modified.toString())).status()).toBe(403);
      const crossed = new URL(proxy); crossed.searchParams.set('sig', attachment.searchParams.get('sig')!);
      expect((await anonymous.request.get(crossed.toString())).status()).toBe(403);
      // 外链 example.invalid 故意无法解析：有效签名应进入上游并返回 502，不能冒充成功图片。
      expect((await anonymous.request.get(proxy.toString())).status()).toBe(502);
    } finally { await anonymous.close(); }
  } finally { await mail('clean', marker, 'INBOX'); }
});
