import { test, expect, INITIAL_PASSWORD } from '../fixtures';
import { execFile } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { promisify } from 'node:util';

const run = promisify(execFile);
async function mail(...args: string[]): Promise<string> { return (await run('/tools/mail-helper.sh', args, { env: process.env })).stdout.trim(); }

test('WebKit iPhone 登录、列表、阅读、发信与 manifest', async ({ page, server, mailbox }) => {
  const marker = await mail('send');
  const outgoing = `t55-${randomBytes(12).toString('hex')}`;
  try {
    await expect.poll(async () => { const r=await page.request.get(`${server.url}/api/v1/messages`,{params:{q:marker}}); return r.ok() && (await r.json()).items.some((m:{subject:string})=>m.subject.includes(marker)); }, { timeout: 30_000 }).toBe(true);
    expect((await page.request.post(`${server.url}/api/v1/auth/logout`,{headers:{'X-CSRF-Token':mailbox.csrf}})).status()).toBe(204);
    await page.goto('/login'); await page.waitForLoadState('networkidle');
    await page.locator('#login-password').fill(INITIAL_PASSWORD); await expect(page.locator('#login-password')).toHaveValue(INITIAL_PASSWORD);
    const login = page.waitForResponse((r) => r.url().endsWith('/api/v1/auth/login') && r.request().method() === 'POST');
    await page.locator('button[type="submit"]').click(); expect((await login).status()).toBe(200); await expect(page).toHaveURL(/\/inbox$/);
    await page.locator('.mail-wrap').filter({hasText:marker}).locator('[role="option"]').click(); await expect(page).toHaveURL(/\/message\//);
    await expect(page.getByText(marker).first()).toBeVisible();
    await page.goto('/compose'); await page.locator('#compose-to').fill('bob@test.local'); await page.locator('#compose-to').press('Enter');
    await page.locator('#compose-subject').fill(`WebKit 冒烟 ${outgoing}`); await page.locator('[contenteditable="true"]').fill('WebKit 正文'); await page.getByTestId('send-btn').click();
    await expect.poll(async () => JSON.parse((await run('python3',['/seed/compose_probe.py','bob','INBOX',outgoing],{env:{...process.env,SMAIL_T54_MAIL_HOST:process.env.SMAIL_MAIL_HOST}})).stdout).length, {timeout:30_000}).toBe(1);
    const href=await page.locator('link[rel="manifest"]').getAttribute('href');expect(href).toBeTruthy();const res=await page.request.get(new URL(href!,server.url).toString());expect(res.status()).toBe(200);expect((await res.json()).name).toBeTruthy();
  } finally { await mail('clean',marker,'INBOX'); }
});

test('WebKit：HTML 正文辅助脚本执行并按实际内容撑开 iframe', async ({ page, server, mailbox }) => {
  void mailbox; const marker = await mail('send-tall-html');
  const csp: string[] = []; page.on('console', (m) => { if (/Content Security Policy|Refused/i.test(m.text())) csp.push(m.text()); });
  try {
    await expect.poll(async () => { const r=await page.request.get(`${server.url}/api/v1/messages`,{params:{q:marker}}); return r.ok() && (await r.json()).items.some((m:{subject:string})=>m.subject.includes(marker)); }, { timeout: 30_000 }).toBe(true);
    await page.goto('/inbox'); await page.locator('.mail-wrap').filter({hasText:marker}).locator('[role="option"]').click();
    const iframe = page.locator('iframe[title="邮件正文"]'); await expect(iframe).toBeVisible();
    await expect.poll(async () => (await iframe.boundingBox())?.height ?? 0, { timeout: 10_000 }).toBeGreaterThan(2000);
    const src = await page.frameLocator('iframe[title="邮件正文"]').locator('script').first().getAttribute('src');
    expect(src).toMatch(/\/frame-helper\.js\?v=[0-9a-f]{12}$/);
    const head = await page.request.get(new URL('/frame-helper.js', server.url).toString());
    expect(head.headers()['cache-control']).toBe('no-cache');
    expect(csp, 'iframe 内不应出现 CSP 拦截').toEqual([]);
  } finally { await mail('clean',marker,'INBOX'); }
});

test.skip('Web Push：需真实 iOS 安装态和系统权限，模拟 WebKit 不验证', async () => {});
