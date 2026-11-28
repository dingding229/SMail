import { test, expect, INITIAL_PASSWORD, NEXT_PASSWORD } from '../fixtures';
import { openSettings } from '../settings';

test('首次设置、退出、登录和修改密码', async ({ page, server }) => {
  await page.goto('/');
  await expect(page).toHaveURL(/\/setup$/);
  await page.locator('#setup-install-key').fill(server.installKey);
  await page.locator('#setup-username').fill('admin');
  await page.locator('#setup-email').fill('owner@example.invalid');
  await page.locator('#setup-password').fill(INITIAL_PASSWORD);
  await page.locator('#setup-confirm').fill(INITIAL_PASSWORD);
  await page.locator('button[type="submit"]').click();
  await expect(page).toHaveURL(/\/inbox$/);
  await openSettings(page, 'security');
  await page.getByRole('button', { name: '退出登录' }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.locator('#login-username').fill('admin');
  await page.locator('#login-password').fill(INITIAL_PASSWORD);
  await page.locator('button[type="submit"]').click();
  await expect(page).toHaveURL(/\/inbox$/);
  await openSettings(page, 'security');
  await page.locator('#settings-old-password').fill(INITIAL_PASSWORD);
  await page.locator('#settings-new-password').fill(NEXT_PASSWORD);
  await page.locator('#settings-confirm-password').fill(NEXT_PASSWORD);
  await page.getByRole('button', { name: '更新密码' }).click();
  await expect(page.locator('.alert--success')).toBeVisible();
  await page.getByRole('button', { name: '退出登录' }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.locator('#login-username').fill('admin');
  await page.locator('#login-password').fill(NEXT_PASSWORD);
  await page.locator('button[type="submit"]').click();
  await expect(page).toHaveURL(/\/inbox$/);
});

test('错误密码触发 429 和递减倒计时', async ({ page, authenticated }) => {
  void authenticated;
  await openSettings(page, 'security');
  await page.getByRole('button', { name: '退出登录' }).click();
  await expect(page).toHaveURL(/\/login$/);
  for (let i = 0; i < 6; i++) {
    await page.locator('#login-username').fill('admin');
  await page.locator('#login-password').fill('wrong-e2e-password');
    const response = page.waitForResponse((r) => r.url().endsWith('/api/v1/auth/login') && r.request().method() === 'POST');
    await page.locator('button[type="submit"]').click();
    expect((await response).status()).toBe(i < 5 ? 401 : 429);
  }
  const banner = page.getByTestId('rate-limit-banner');
  await expect(banner).toContainText('尝试次数过多');
  const seconds = async () => Number((await banner.innerText()).match(/(\d+) 秒/)?.[1] ?? -1);
  const first = await seconds();
  expect(first).toBeGreaterThan(0);
  await expect.poll(seconds, { timeout: 5000 }).toBeLessThan(first);
  await expect(page.locator('button[type="submit"]')).toBeDisabled();
});

test('系统、亮色、暗色主题切换并在刷新后保留', async ({ page, authenticated }) => {
  void authenticated;
  await page.emulateMedia({ colorScheme: 'dark' });
  await openSettings(page, 'appearance');
  const root = page.locator('html');
  const group = page.getByRole('group', { name: '界面主题' });
  const background = () => page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--color-bg-app').trim());
  await group.getByRole('button', { name: '暗色' }).click();
  await expect(root).toHaveAttribute('data-theme', 'dark');
  const dark = await background();
  await page.reload();
  await expect(root).toHaveAttribute('data-theme', 'dark');
  await group.getByRole('button', { name: '亮色' }).click();
  await expect(root).toHaveAttribute('data-theme', 'light');
  expect(await background()).not.toBe(dark);
  await page.reload();
  await expect(root).toHaveAttribute('data-theme', 'light');
  await group.getByRole('button', { name: '跟随系统' }).click();
  await expect(root).not.toHaveAttribute('data-theme', /.+/);
  expect(await background()).toBe(dark);
  await page.reload();
  await expect(group.getByRole('button', { name: '跟随系统' })).toHaveAttribute('aria-pressed', 'true');
  await expect(root).not.toHaveAttribute('data-theme', /.+/);
  expect(await background()).toBe(dark);
});

test('同步后的三种视口外框和抽屉无横向滚动', async ({ page, mailbox }, testInfo) => {
  expect(mailbox.accountId).toBeTruthy();
  await page.goto('/inbox');
  const desktop = page.locator('.shell-sidebar--desktop');
  const menu = page.getByRole('button', { name: '打开侧边栏' });
  const bottom = page.getByRole('navigation', { name: '底部主导航' });
  if (testInfo.project.name === 'desktop') {
    await expect(desktop).toBeVisible(); await expect(menu).toBeHidden(); await expect(bottom).toBeHidden();
  } else {
    await expect(desktop).toBeHidden(); await expect(menu).toBeVisible();
    if (testInfo.project.name === 'mobile') await expect(bottom).toBeVisible(); else await expect(bottom).toBeHidden();
    await menu.click();
    await expect(page.locator('.s-drawer-panel')).toHaveAttribute('aria-hidden', 'false');
    await page.getByRole('button', { name: '关闭侧边栏' }).click();
    await expect(page.locator('.s-drawer-panel')).toHaveAttribute('aria-hidden', 'true');
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});
