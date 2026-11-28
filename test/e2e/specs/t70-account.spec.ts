import { test, expect, INITIAL_PASSWORD } from '../fixtures';
import { openSettings } from '../settings';

// All credentials and email addresses in this spec are synthetic; never print them.
test('T70 初始化、错误安装凭据与用户名大小写登录', async ({ page, server }, info) => {
  await page.goto('/setup');
  await page.locator('#setup-install-key').fill('invalid-install-fixture');
  await page.locator('#setup-username').fill('TestOwner');
  await page.locator('#setup-email').fill('owner@example.invalid');
  await page.locator('#setup-password').fill(INITIAL_PASSWORD);
  await page.locator('#setup-confirm').fill(INITIAL_PASSWORD);
  const denied = page.waitForResponse(r => r.url().endsWith('/api/v1/setup') && r.request().method() === 'POST');
  await page.getByTestId('setup-submit-btn').click();
  expect((await denied).status()).toBe(403);
  await page.locator('#setup-install-key').fill(server.installKey);
  await page.getByTestId('setup-submit-btn').click();
  await expect(page).toHaveURL(/\/inbox$/);
  await openSettings(page, 'security');
  await page.getByRole('button', { name: '退出登录' }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.locator('#login-username').fill('TESTOWNER');
  await page.locator('#login-password').fill(INITIAL_PASSWORD);
  await page.locator('button[type="submit"]').click();
  await expect(page).toHaveURL(/\/inbox$/);
  void info;
});

test('T70 账户页面视觉检查与本地更新检查禁用', async ({ page, server }, info) => {
  const capture = info.project.name === 'desktop' || info.project.name === 'mobile';
  async function shot(name: string) {
    if (!capture) return;
    for (const theme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: info.outputPath(`${info.project.name}-${name}-${theme}.png`), fullPage: true });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    }
  }
  await page.goto('/setup'); await expect(page.getByTestId('setup-card')).toBeVisible(); await shot('setup');
  const r = await page.request.post(`${server.url}/api/v1/setup`, { data: { installKey: server.installKey, username: 'admin', password: INITIAL_PASSWORD, email: 'owner@example.invalid' } });
  expect(r.status()).toBe(200);
  const { csrfToken } = await r.json();
  await page.request.post(`${server.url}/api/v1/auth/logout`, { headers: { 'X-CSRF-Token': csrfToken } });
  await page.goto('/login'); await shot('login');
  await page.goto('/forgot-password'); await expect(page.getByTestId('forgot-password-card')).toBeVisible(); await shot('forgot');
  await page.goto('/login'); await page.locator('#login-username').fill('admin'); await page.locator('#login-password').fill(INITIAL_PASSWORD); await page.locator('button[type="submit"]').click(); await expect(page).toHaveURL(/\/inbox$/);
  await page.goto('/settings/backup'); await expect(page.getByTestId('settings-section-backup')).toBeVisible(); await shot('backup');
  await page.goto('/settings/about'); await expect(page.getByTestId('about-version')).toBeVisible(); await shot('about');
});

test('T70 错误当前密码应保留资料对话框', async ({ page, authenticated }) => {
  void authenticated;
  await page.goto('/settings/security');
  await expect(page.getByTestId('profile-reset-unavailable')).toBeVisible();
  await page.locator('#profile-username').fill('t70owner');
  await page.locator('#profile-email').fill('new-owner@example.invalid');
  await page.getByTestId('profile-save-btn').click();
  await expect(page.getByTestId('profile-password-dialog')).toBeVisible();
  await page.locator('#profile-current-password').fill('invalid-test-value');
  const denied = page.waitForResponse(r => r.url().endsWith('/api/v1/settings/profile') && r.request().method() === 'PUT');
  await page.getByTestId('profile-confirm-save-btn').click();
  const response = await denied;
  expect(response.status()).toBe(403);
  expect((await response.json()).code).toBe('current_password_invalid');
  await expect(page.getByTestId('profile-password-dialog')).toBeVisible();
  await expect(page.getByTestId('profile-password-dialog').getByRole('alert')).toContainText('当前密码错误');
  await expect(page).toHaveURL(/\/settings\/security$/);
});

test('T70 资料保存、加密备份下载与恢复', async ({ page, authenticated, server }) => {
  void authenticated;
  await page.goto('/settings/security');
  await expect(page.getByTestId('profile-reset-unavailable')).toBeVisible();
  await page.locator('#profile-username').fill('t70owner');
  await page.locator('#profile-email').fill('new-owner@example.invalid');
  await page.getByTestId('profile-save-btn').click();
  await expect(page.getByTestId('profile-password-dialog')).toBeVisible();
  await page.locator('#profile-current-password').fill(INITIAL_PASSWORD);
  await page.getByTestId('profile-confirm-save-btn').click();
  await expect(page.getByTestId('profile-password-dialog')).toBeHidden();
  await page.goto('/settings/backup');
  const phrase = 'synthetic-backup-passphrase-70';
  await page.locator('#backup-passphrase').fill(phrase);
  await page.locator('#backup-passphrase-confirm').fill(phrase);
  await page.locator('#backup-passphrase-pwd').fill(INITIAL_PASSWORD);
  await page.getByTestId('backup-save-passphrase-btn').click();
  await expect(page.getByTestId('backup-now-btn')).toBeEnabled();
  await page.getByTestId('backup-now-btn').click();
  const downloadButton = page.locator('[data-testid^="backup-download-"]').first();
  await expect(downloadButton).toBeVisible();
  const downloadEvent = page.waitForEvent('download');
  await downloadButton.click();
  const download = await downloadEvent;
  const path = await download.path();
  expect(path).toBeTruthy();
  const data = await (await import('node:fs/promises')).readFile(path!);
  expect(data.length).toBeGreaterThan(100);
  expect(data.subarray(0, 8).toString()).toBe('SMAILBK1');
  expect(data.includes(Buffer.from('SQLite format 3'))).toBe(false);
  await page.getByTestId('backup-restore-file').setInputFiles({ name: 'synthetic.smailbak', mimeType: 'application/octet-stream', buffer: data });
  await page.locator('#backup-restore-passphrase').fill('wrong-backup-phrase-70');
  await page.locator('#backup-restore-password').fill(INITIAL_PASSWORD);
  await page.getByTestId('backup-restore-btn').click();
  await page.getByTestId('backup-restore-confirm-btn').click();
  await expect(page.getByTestId('backup-restore-confirm-dialog').getByRole('alert')).toBeVisible();
  await page.getByTestId('backup-restore-confirm-dialog').getByRole('button', { name: '取消' }).click();
  await page.goto('/settings/security');
  await page.locator('#profile-username').fill('afterbackup');
  await page.getByTestId('profile-save-btn').click();
  await page.locator('#profile-current-password').fill(INITIAL_PASSWORD);
  await page.getByTestId('profile-confirm-save-btn').click();
  await expect(page.getByTestId('profile-password-dialog')).toBeHidden();
  await page.goto('/settings/backup');
  await page.getByTestId('backup-restore-file').setInputFiles({ name: 'synthetic.smailbak', mimeType: 'application/octet-stream', buffer: data });
  await page.locator('#backup-restore-passphrase').fill(phrase);
  await page.locator('#backup-restore-password').fill(INITIAL_PASSWORD);
  // Docker restart policies are armed after the backend has been up for a while.
  await page.waitForTimeout(12_000);
  await page.getByTestId('backup-restore-btn').click();
  const restore = page.waitForResponse(r => r.url().endsWith('/api/v1/backups/restore') && r.request().method() === 'POST');
  await page.getByTestId('backup-restore-confirm-btn').click();
  const response = await restore; expect(response.status()).toBe(202);
  const result = await response.json();
  expect(result.restartRequired).toBe(true);
  expect(JSON.stringify(result)).toContain('pre-restore');
  await server.restartAfterRestore();
  await expect(page).toHaveURL(/\/login$/, { timeout: 60_000 });
  await page.locator('#login-username').fill('t70owner');
  await page.locator('#login-password').fill(INITIAL_PASSWORD);
  await page.locator('button[type="submit"]').click();
  await expect(page).toHaveURL(/\/inbox$/, { timeout: 30_000 });
  await page.goto('/settings/security');
  await expect(page.locator('#profile-username')).toHaveValue('t70owner');
  await page.goto('/settings/backup');
  await expect(page.getByTestId('backup-list')).toContainText('恢复前');
});

test('T70 错误用户名或密码显示统一提示', async ({ page, authenticated }) => {
  void authenticated;
  await openSettings(page, 'security');
  await page.getByRole('button', { name: '退出登录' }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.locator('#login-username').fill('unknown-user');
  await page.locator('#login-password').fill('synthetic-incorrect');
  await page.locator('button[type="submit"]').click();
  const alert = page.locator('.auth-alert[role="alert"]');
  await expect(alert).toBeVisible();
  const first = await alert.innerText();
  await page.locator('#login-username').fill('admin');
  await page.locator('button[type="submit"]').click();
  await expect(alert).toBeVisible();
  await expect(alert).toHaveText(first);
});

test('T70 本地假 SMTP 密码找回及统一提示', async ({ page, server, authenticated, browser }) => {
  const { createServer } = await import('node:net');
  let received = '';
  const smtp = createServer(socket => {
    socket.setEncoding('utf8'); socket.write('220 test.invalid ESMTP\r\n');
    let pending = ''; let data = false; let message = '';
    socket.on('data', chunk => {
      pending += chunk;
      for (;;) {
        const pos = pending.indexOf('\r\n'); if (pos < 0) break;
        const line = pending.slice(0, pos); pending = pending.slice(pos + 2);
        if (data) {
          if (line === '.') {
            const body = message.split(/\r\n\r\n/).slice(1).join('\r\n\r\n').replace(/\s/g, '');
            received = Buffer.from(body, 'base64').toString('utf8'); data = false; socket.write('250 queued\r\n');
          } else message += line + '\r\n';
        } else if (/^EHLO/i.test(line)) socket.write('250-test.invalid\r\n250 AUTH PLAIN\r\n');
        else if (/^AUTH PLAIN/i.test(line)) socket.write('235 ok\r\n');
        else if (/^DATA/i.test(line)) { data = true; message = ''; socket.write('354 continue\r\n'); }
        else if (/^QUIT/i.test(line)) socket.end('221 bye\r\n');
        else socket.write('250 ok\r\n');
      }
    });
  });
  await new Promise<void>((resolve, reject) => smtp.listen(25034, '0.0.0.0', resolve).once('error', reject));
  let resetContext: Awaited<ReturnType<typeof browser.newContext>> | undefined;
  try {
    const account = await page.request.post(`${server.url}/api/v1/accounts`, { headers: { 'X-CSRF-Token': authenticated.csrf }, data: {
      email: 'alice@test.local', label: 'T70 mock sender', authType: 'password', username: 'alice@test.local', password: 'testpass',
      imap: { host: process.env.SMAIL_MAIL_HOST, port: 993, security: 'tls', skipTlsVerify: true },
      smtp: { host: process.env.SMAIL_E2E_SMTP_HOST, port: 25034, security: 'none', skipTlsVerify: false },
    } });
    expect(account.status()).toBe(201);
    const accountId = (await account.json()).id;
    const profile = await page.request.put(`${server.url}/api/v1/settings/profile`, { headers: { 'X-CSRF-Token': authenticated.csrf }, data: { username: 'admin', email: 'owner@example.invalid', notifyAccountId: accountId, currentPassword: INITIAL_PASSWORD } });
    expect(profile.status()).toBe(200); expect((await profile.json()).resetAvailable).toBe(true);
    resetContext = await browser.newContext({ baseURL: server.url });
    const resetPage = await resetContext.newPage();
    await resetPage.goto('/forgot-password');
    await resetPage.locator('#reset-identity').fill('missing-account');
    await resetPage.getByTestId('reset-request-btn').click();
    const notice = await resetPage.getByTestId('reset-unified-notice').innerText();
    await resetPage.goto('/forgot-password');
    await resetPage.locator('#reset-identity').fill('admin');
    await resetPage.getByTestId('reset-request-btn').click();
    await expect(resetPage.getByTestId('reset-unified-notice')).toHaveText(notice);
    await expect.poll(() => /\d{6}/.test(received), { timeout: 30_000 }).toBe(true);
    const code = received.match(/\d{6}/)?.[0]; expect(code).toBeTruthy();
    await resetPage.locator('#reset-code').fill(code!);
    await resetPage.locator('#reset-new-password').fill('synthetic-reset-password-70');
    await resetPage.locator('#reset-confirm-password').fill('synthetic-reset-password-70');
    await resetPage.getByTestId('reset-confirm-btn').click();
    await expect(resetPage).toHaveURL(/\/login$/);
    const oldSession = await page.request.get(`${server.url}/api/v1/auth/session`); expect(oldSession.status()).toBe(401);
    await resetPage.locator('#login-username').fill('admin');
    await resetPage.locator('#login-password').fill('synthetic-reset-password-70');
    await resetPage.locator('button[type="submit"]').click(); await expect(resetPage).toHaveURL(/\/inbox$/);
  } finally {
    await resetContext?.close();
    await new Promise<void>(resolve => smtp.close(() => resolve()));
  }
});

test('T70 关于页本地假更新提示和关闭检查（拦截更新接口）', async ({ page, authenticated }, info) => {
  void authenticated;
  const { createServer } = await import('node:http');
  let calls = 0; let enabled = true;
  const fake = createServer((_req, res) => {
    calls++;
    res.writeHead(200, { 'content-type': 'application/json' });
    res.end(JSON.stringify({ currentVersion: 'v1.0.0', latestVersion: 'v99.0.0', latestCommit: '', updateAvailable: true, releaseUrl: '', notes: '合成更新' }));
  });
  await new Promise<void>((resolve, reject) => fake.listen(25036, '127.0.0.1', resolve).once('error', reject));
  try {
    await page.route('**/api/v1/settings/about', async route => {
      if (route.request().method() === 'PUT') enabled = Boolean(route.request().postDataJSON().updateCheck);
      await route.fulfill({ status: 200, json: { updateCheck: enabled } });
    });
    await page.route('**/api/v1/about/update', async route => {
      const result = await fetch('http://127.0.0.1:25036/update');
      await route.fulfill({ status: 200, json: await result.json() });
    });
    await page.goto('/settings/about');
    await expect(page.getByTestId('about-update-banner')).toContainText('v99.0.0');
    if (info.project.name === 'mobile') {
      await page.goto('/settings'); await expect(page.getByTestId('settings-about-update-dot-mobile')).toBeVisible();
      await page.goto('/settings/about');
    } else await expect(page.getByTestId('settings-about-update-dot')).toBeVisible();
    await page.getByTestId('about-update-switch').click();
    await expect(page.getByTestId('about-update-banner')).toBeHidden();
    const before = calls; await page.reload();
    await expect(page.getByTestId('about-check-update-btn')).toBeDisabled();
    await page.waitForTimeout(500); expect(calls).toBe(before);
  } finally {
    fake.closeAllConnections();
    await new Promise<void>(resolve => fake.close(() => resolve()));
  }
});
