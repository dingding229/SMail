import { test as base, expect } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdtemp, rm, readFile, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createServer } from 'node:net';
import { createServer as createHttpServer, request as httpRequest } from 'node:http';

export const INITIAL_PASSWORD = 'Smail-E2E-Initial-2026';
export const NEXT_PASSWORD = 'Smail-E2E-Changed-2026';

type Fixtures = {
  server: { url: string; secret: Buffer; installKey: string; restartAfterRestore: () => Promise<void> };
  authenticated: { csrf: string };
  mailbox: { accountId: string; csrf: string };
  cspGuard: void;
};

async function freePort(): Promise<number> {
  const socket = createServer();
  await new Promise<void>((resolve, reject) => socket.listen(0, '127.0.0.1', resolve).once('error', reject));
  const address = socket.address();
  if (!address || typeof address === 'string') throw new Error('无法分配端口');
  const port = address.port;
  await new Promise<void>((resolve, reject) => socket.close((err) => err ? reject(err) : resolve()));
  return port;
}
async function stop(child: ChildProcess): Promise<void> {
  if (child.exitCode !== null || child.signalCode !== null) return;
  const ended = new Promise<void>((resolve) => child.once('exit', () => resolve()));
  child.kill('SIGTERM');
  const timer = setTimeout(() => child.kill('SIGKILL'), 20_000);
  try { await ended; } finally { clearTimeout(timer); }
}

export const test = base.extend<Fixtures>({
  cspGuard: [async ({ context }, use) => {
    const violations: string[] = [];
    await context.exposeBinding('__smailCSPViolation', (_source, directive: string) => { violations.push(`directive=${directive}`); });
    await context.addInitScript(() => {
      document.addEventListener('securitypolicyviolation', (event) => {
        try { void (window as unknown as { __smailCSPViolation: (value: string) => Promise<void> }).__smailCSPViolation(event.violatedDirective); } catch { /* sandbox iframe */ }
      });
    });
    const watch = (page: import('@playwright/test').Page) => page.on('console', (message) => {
      if (/content security policy|violates.*csp directive|refused to .*csp/i.test(message.text())) violations.push('console CSP');
    });
    for (const page of context.pages()) watch(page);
    context.on('page', watch);
    await use();
    context.off('page', watch);
    expect(violations, '出现 CSP 违规').toEqual([]);
  }, { auto: true }],
  server: async ({}, use) => {
    const prefix = process.env.SMAIL_IMAGE_PREFIX;
    if (prefix) {
      const index = Number(await readFile('/work/slot', 'utf8'));
      const slots = Number(process.env.SMAIL_E2E_SLOTS || 40);
      if (!Number.isInteger(index) || index < 0 || index >= slots) throw new Error('正式镜像测试后端槽位不足');
      await writeFile('/work/slot', String(index + 1));
      const secret = Buffer.from((await readFile(`/work/keys/${index}`, 'utf8')).trim(), 'hex');
      const url = `http://${prefix}-${index}:8080`;
      await expect.poll(async () => { try { return (await fetch(`${url}/api/v1/health`)).status; } catch { return 0; } }, { timeout: 30_000 }).toBe(200);
      // 浏览器经同容器 loopback 代理访问真实镜像；localhost 为浏览器可信上下文，
      // 可验证真实剪贴板，无需模拟或暴露宿主机端口。
      const proxy = createHttpServer((incoming, outgoing) => {
        const upstream = httpRequest(url + (incoming.url || '/'), { method: incoming.method, headers: incoming.headers }, (response) => {
          outgoing.writeHead(response.statusCode || 502, response.headers);
          response.pipe(outgoing);
        });
        upstream.on('error', () => { if (!outgoing.headersSent) outgoing.writeHead(502); outgoing.end(); });
        incoming.pipe(upstream);
        outgoing.on('close', () => upstream.destroy());
      });
      await new Promise<void>((resolve) => proxy.listen(0, '127.0.0.1', resolve));
      const address = proxy.address();
      if (!address || typeof address === 'string') throw new Error('无法启动本地镜像代理');
      try { await use({ url: `http://127.0.0.1:${address.port}`, secret, installKey: (await readFile(`/work/install-keys/${index}`, 'utf8')).trim(), restartAfterRestore: async () => {} }); }
      finally { proxy.closeAllConnections(); await new Promise<void>((resolve) => proxy.close(() => resolve())); }
      return;
    }
    const binary = process.env.SMAIL_BINARY;
    const web = process.env.SMAIL_WEB_DIR;
    if (!binary || !web) throw new Error('缺少隔离后端或前端构建产物');
    const dir = await mkdtemp(join(tmpdir(), 'smail-e2e-data-'));
    const port = await freePort();
    const url = `http://127.0.0.1:${port}`;
    const secret = randomBytes(32);
    const options = {
      env: { ...process.env, SMAIL_LISTEN: `127.0.0.1:${port}`, SMAIL_BASE_URL: url,
        SMAIL_DATA_DIR: dir, SMAIL_DB_DSN: join(dir, 'smail.db'), SMAIL_WEB_DIR: web,
        SMAIL_SECRET_KEY: secret.toString('hex'), SMAIL_ALLOW_LOOPBACK_MAIL: 'true', SMAIL_UPDATE_CHECK: 'false' },
      stdio: ['ignore', 'pipe', 'pipe'] as const,
    };
    let child = spawn(binary, [], options);
    const restartAfterRestore = async () => {
      if (child.exitCode === null && child.signalCode === null) await new Promise<void>(resolve => child.once('exit', () => resolve()));
      child = spawn(binary, [], options);
    };
    try {
      await expect.poll(async () => {
        if (child.exitCode !== null) throw new Error('后端启动失败');
        try { return (await fetch(`${url}/api/v1/health`)).status; } catch { return 0; }
      }, { timeout: 30_000, intervals: [100, 250, 500] }).toBe(200);
      await use({ url, secret, installKey: (await readFile(join(dir, 'install-key.txt'), 'utf8')).trim(), restartAfterRestore });
    } catch (error) {
      // 后端日志不应含凭据；测试只使用固定虚构数据。
      console.error('隔离后端执行失败（后端日志已隐藏）');
      throw error;
    } finally {
      await stop(child);
      await rm(dir, { recursive: true, force: true });
    }
  },
  baseURL: async ({ server }, use) => { await use(server.url); },
  authenticated: async ({ page, server }, use) => {
    // 测试不能因桌面自动预览而改动播种样例的已读状态。
    await page.addInitScript(() => { try { if (window === window.top && localStorage.getItem('smail-mark-read-on-open') === null) localStorage.setItem('smail-mark-read-on-open', '0'); } catch { /* 忽略 sandbox iframe */ } });
    const response = await page.request.post(`${server.url}/api/v1/setup`, { data: { installKey: server.installKey, username: 'admin', password: INITIAL_PASSWORD, email: 'owner@example.invalid' } });
    expect(response.status()).toBe(200);
    const session = await response.json();
    expect(session.csrfToken).toBeTruthy();
    // 服务器设置可能覆盖 localStorage，先持久化关闭自动已读以保护播种邮件。
    const preferences = await page.request.put(`${server.url}/api/v1/settings`, { headers: { 'X-CSRF-Token': session.csrfToken }, data: { markReadOnOpen: false } });
    expect(preferences.status()).toBe(200);
    await use({ csrf: session.csrfToken });
  },
  mailbox: async ({ page, server, authenticated }, use) => {
    const response = await page.request.post(`${server.url}/api/v1/accounts`, {
      headers: { 'X-CSRF-Token': authenticated.csrf },
      data: { email: 'alice@test.local', label: 'Alice', authType: 'password', username: 'alice@test.local',
        password: 'testpass', imap: { host: process.env.SMAIL_MAIL_HOST || 'mail.smail.test', port: 993, security: 'tls', skipTlsVerify: true },
        smtp: { host: process.env.SMAIL_MAIL_HOST || 'mail.smail.test', port: 465, security: 'tls', skipTlsVerify: true } },
    });
    expect(response.status()).toBe(201);
    const account = await response.json();
    await expect.poll(async () => {
      const r = await page.request.get(`${server.url}/api/v1/accounts/${account.id}`);
      if (!r.ok()) return false;
      const value = await r.json();
      return Boolean(value.lastSyncAt);
    }, { timeout: 60_000, intervals: [500, 1000, 2000], message: '等待账户首次同步完成' }).toBe(true);
    await use({ accountId: account.id, csrf: authenticated.csrf });
  },
});
export { expect };
