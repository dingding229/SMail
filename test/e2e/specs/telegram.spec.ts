import { createHmac } from 'node:crypto';
import { test, expect } from '../fixtures';

// Only synthetic values are used. Session and mail responses are intercepted:
// the real signature verification and Bot interactions are covered by T20's contract test.
const token = '123456789:fake_telegram_token_t20_0123456';
function signedInitData(): string {
  const fields = new URLSearchParams({ auth_date: String(Math.floor(Date.now() / 1000)), query_id: 't67-test', user: JSON.stringify({ id: 49281350, first_name: '测试用户' }) });
  const check = [...fields.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([k, v]) => `${k}=${v}`).join('\n');
  const secret = createHmac('sha256', 'WebAppData').update(token).digest();
  fields.set('hash', createHmac('sha256', secret).update(check).digest('hex'));
  return fields.toString();
}

for (const tampered of [false, true]) {
  test(`TMA：${tampered ? '篡改签名显示身份错误' : '签名数据进入页面并渲染主题和正文'}（拦截后端）`, async ({ page }) => {
    const signed = signedInitData();
    const data = tampered ? signed.replace('query_id=t67-test', 'query_id=t67-tampered') : signed;
    const calls: string[] = [];
    await page.addInitScript((initData) => {
      Object.defineProperty(window, 'Telegram', { configurable: true, value: { WebApp: { initData, colorScheme: 'light', themeParams: {}, ready() {}, expand() {} } } });
    }, data);
    // Prevent even an accidental SDK request from reaching Telegram.
    await page.route('https://telegram.org/**', (route) => route.abort());
    await page.route('**/api/v1/telegram/webapp/**', async (route) => {
      const url = new URL(route.request().url());
      calls.push(url.pathname);
      if (url.pathname.endsWith('/session')) {
        const body = route.request().postDataJSON() as { initData: string; messageId: string };
        expect(body.initData).toBe(data);
        expect(body.messageId).toBe('msg-t67');
        if (body.initData !== signed) {
          await route.fulfill({ status: 403, json: { code: 'telegram_init_invalid', message: 'invalid init data' } });
        } else {
          await route.fulfill({ status: 200, json: { ticket: 'synthetic-ticket', expiresAt: new Date(Date.now() + 900_000).toISOString() } });
        }
      } else if (url.pathname.endsWith('/messages/msg-t67')) {
        expect(url.searchParams.get('ticket')).toBe('synthetic-ticket');
        await route.fulfill({ status: 200, json: { id: 'msg-t67', accountId: 'test-account', folderId: 'test-inbox', subject: 'T67 测试邮件主题', from: { name: '测试发件人', address: 'sender@example.test' }, to: [{ name: '测试收件人', address: 'recipient@example.test' }], date: '2026-11-27T09:00:00Z', flags: { seen: true, flagged: false }, text: 'T67 合成邮件正文', html: '', hasRemoteImages: false, attachments: [] } });
      } else {
        await route.fulfill({ status: 404, json: { code: 'not_found', message: 'not found' } });
      }
    });
    await page.goto('/tma/mail/msg-t67');
    if (tampered) {
      await expect(page.getByTestId('tma-error')).toContainText('Telegram 身份校验失败');
      expect(calls).toEqual(['/api/v1/telegram/webapp/session']);
    } else {
      await expect(page.getByTestId('tma-subject')).toHaveText('T67 测试邮件主题');
      await expect(page.getByTestId('tma-mail-content')).toContainText('T67 合成邮件正文');
      expect(calls).toEqual(['/api/v1/telegram/webapp/session', '/api/v1/telegram/webapp/messages/msg-t67']);
    }
  });
}
