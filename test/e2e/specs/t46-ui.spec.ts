import { execFile } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { createServer, request } from 'node:http';
import { promisify } from 'node:util';
import type { APIRequestContext, Locator, Page } from '@playwright/test';
import { expect, test } from '../fixtures';

test.use({ timezoneId: 'Pacific/Honolulu', serviceWorkers: 'block' });

const exec = promisify(execFile);
const rows = (page: Page) => page.locator('.mail-wrap[data-message-id]');
const row = (page: Page, id: string) => page.locator(`[data-message-id="${id}"]`);
const badge = (page: Page) => page.getByTestId('topbar-unread-badge');
const bodyPath = /^\/api\/v1\/messages\/[^/]+$/;

type Item = { id: string; subject: string; folderId: string; flags: { seen: boolean } };
type Box = { accountId: string; csrf: string };
type API = { request: APIRequestContext; url: string; box: Box };

async function list(api: API, params: Record<string, string> = {}): Promise<Item[]> {
  const items: Item[] = [];
  let cursor = '';
  do {
    const r = await api.request.get(`${api.url}/api/v1/messages`, { params: { limit: '200', accountId: api.box.accountId, ...params, ...(cursor ? { cursor } : {}) } });
    if (!r.ok()) throw Error(`邮件列表请求失败：${r.status()}`);
    const data = await r.json();
    items.push(...data.items);
    cursor = data.nextCursor;
  } while (cursor);
  return items;
}

async function settings(api: API, data: object) {
  const r = await api.request.put(`${api.url}/api/v1/settings`, { headers: { 'X-CSRF-Token': api.box.csrf }, data });
  expect(r.status()).toBe(200);
}

async function seeded(api: API, counts: [number,number,number], use: (marker: string, items: Item[]) => Promise<void>) {
  const marker = 't46' + randomBytes(8).toString('hex');
  const mail = (mode: string) => exec('python3', ['/work/e2e/t46-mail.py', mode, marker, ...counts.map(String)], { timeout: 100000 });
  try {
    await mail('seed');
    const sync = await api.request.post(`${api.url}/api/v1/accounts/${api.box.accountId}/sync`, { headers: { 'X-CSRF-Token': api.box.csrf } });
    expect(sync.ok()).toBe(true);
    let samples: Item[] = [];
    await expect.poll(async () => {
      samples = (await list(api, { q: marker })).filter(m => m.subject.startsWith(marker));
      return samples.length;
    }, { timeout: 100000 }).toBe(counts.reduce((a,b) => a+b));
    await use(marker, samples);
  } finally {
    await mail('clean');
  }
}

async function routeTo(page: Page, to: string) {
  await page.evaluate(url => {
    history.pushState(history.state, '', url);
    window.dispatchEvent(new PopStateEvent('popstate'));
  }, to);
  await expect(page).toHaveURL(new RegExp(to.replace(/[?]/g, '\\?') + '$'));
}

async function scrollEnd(page: Page) {
  await page.locator('.list-scroll').evaluate(el => { el.scrollTop = el.scrollHeight; });
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
}

async function readStates(api: API, marker: string): Promise<string[]> {
  return (await list(api, { q: marker })).filter(m => m.flags.seen).map(m => m.id).sort();
}

function watchBodies(page: Page) {
  const ids: string[] = [];
  page.on('request', req => {
    const path = new URL(req.url()).pathname;
    if (req.method() === 'GET' && bodyPath.test(path) && !path.endsWith('/batch')) ids.push(path.split('/').pop()!);
  });
  return ids;
}

async function swipeLeft(target: Locator) {
  await target.scrollIntoViewIfNeeded();
  await target.evaluate(el => {
    const finger = new Touch({ identifier: 1, target: el, clientX: 240, clientY: 300 });
    el.dispatchEvent(new TouchEvent('touchstart', { touches: [finger], bubbles: true }));
    const moved = new Touch({ identifier: 1, target: el, clientX: 90, clientY: 300 });
    el.dispatchEvent(new TouchEvent('touchmove', { touches: [moved], bubbles: true }));
    el.dispatchEvent(new TouchEvent('touchend', { changedTouches: [moved], bubbles: true }));
  });
}

const roleItems = (api: API, role: string) => list(api, { role });
const reader = (page: Page) => page.getByTestId('reader-header');

test('T46 分页、重试、切换文件夹与未读计数', async ({ page, server, mailbox }) => {
  test.setTimeout(150000);
  const api = { request: page.request, url: server.url, box: mailbox };
  await settings(api, { pageSize: 10 });
  await seeded(api, [24, 1, 0], async () => {
    const inbox = await roleItems(api, 'inbox');
    const expected = inbox.map(m => m.id);
    const unread = inbox.filter(m => !m.flags.seen).length;
    let failed = 0;
    await page.route(url => url.pathname === '/api/v1/messages' && url.searchParams.has('cursor'), async r => {
      if (!failed++) await r.fulfill({ status: 503, json: { code: 'fixture_failure', message: '测试下一页失败' } });
      else await r.continue();
    });
    await page.goto('/inbox');
    await expect(rows(page).first()).toBeAttached();
    await scrollEnd(page);
    await expect(page.getByTestId('load-more-error')).toBeVisible();
    expect(await rows(page).count()).toBeLessThan(expected.length);
    await expect(badge(page)).toHaveText(`${unread} 未读`);
    await page.getByTestId('load-more-retry').click();
    const verifyAll = async () => {
      for (let i = 0; i < 10 && await rows(page).count() < expected.length; i++) {
        const before = await rows(page).count();
        await expect.poll(async () => {
          // content-visibility may refine row heights when scrolling reveals them.
          // Keep scrolling the real container while waiting for the next page.
          await scrollEnd(page);
          return rows(page).count();
        }).toBeGreaterThan(before);
      }
      expect(await rows(page).evaluateAll(es => es.map(e => e.getAttribute('data-message-id')))).toEqual(expected);
    };
    await verifyAll();
    await expect(badge(page)).toHaveText(`${unread} 未读`);
    if (page.viewportSize()!.width < 1200) await page.getByRole('button', { name: '打开侧边栏' }).click();
    const sidebarInbox = page.locator('.nav-item:visible').filter({ has: page.locator('.nav-item-label', { hasText: '统一收件箱' }) });
    await expect(sidebarInbox.locator('.nav-count')).toHaveText(String(unread));
    if (page.viewportSize()!.width < 1200) await page.keyboard.press('Escape');
    await page.locator('.filter-chips').getByText('未读', { exact: true }).click();
    await expect(badge(page)).toHaveCount(0);
    await page.locator('.filter-chips').getByText('全部', { exact: true }).click();
    await page.getByRole('searchbox').fill('T46');
    await expect(page.locator('.search-banner')).toBeVisible();
    await expect(badge(page)).toHaveCount(0);
    await page.getByRole('button', { name: '清除搜索' }).click();
    await expect(page.locator('.search-banner')).toHaveCount(0);
    await routeTo(page, '/inbox?role=archive');
    await expect(rows(page)).toHaveCount((await roleItems(api, 'archive')).length);
    await routeTo(page, '/inbox');
    await expect(rows(page).first()).toBeAttached();
    await verifyAll();
  });
});

test('T46 阅读意图决定已读，窄屏仅在打开时请求正文', async ({ page, server, mailbox }) => {
  test.setTimeout(150000);
  const api = { request: page.request, url: server.url, box: mailbox };
  await settings(api, { markReadOnOpen: true, pageSize: 20 });
  await seeded(api, [4, 0, 0], async (marker) => {
    const mail = (await roleItems(api, 'inbox')).filter(m => m.subject.startsWith(marker));
    const detail = watchBodies(page);
    await page.goto('/inbox');
    await expect(row(page, mail[0].id)).toBeVisible();
    expect(await readStates(api, marker)).toEqual([]);
    if (page.viewportSize()!.width < 1200) {
      await expect(page.locator('.desktop-reader')).toHaveCount(0);
      await expect(page.locator('.mobile-bottom-bar')).toBeVisible();
      expect(detail).toEqual([]);
      await row(page, mail[0].id).getByRole('option').click();
      await expect(reader(page)).toContainText(mail[0].subject);
      await expect.poll(() => readStates(api, marker)).toEqual([mail[0].id]);
      expect(detail).toContain(mail[0].id);
      await expect(page.locator('.mobile-bottom-bar')).toHaveCount(0);
      const area = page.locator('.reader-scroll');
      await area.evaluate(el => el.scrollTop = el.scrollHeight);
      await expect.poll(() => page.locator('.reader-body').getByText('正文末尾标记', { exact: false }).last().evaluate(el => {
        const range = document.createRange();
        range.selectNodeContents(el);
        const lines = range.getClientRects();
        const last = lines[lines.length - 1];
        const bar = document.querySelector('.reader-toolbar')!.getBoundingClientRect();
        return !!last && last.bottom <= bar.top + 2 && last.bottom > 0;
      })).toBe(true);
      await page.getByRole('button', { name: '返回收件箱' }).click();
      await expect(page).toHaveURL(/\/inbox$/);
    } else {
      await expect(reader(page)).toContainText(mail[0].subject);
      expect(detail).toContain(mail[0].id);
      expect(await readStates(api, marker)).toEqual([]);
      await row(page, mail[1].id).getByRole('option').click();
      await expect(reader(page)).toContainText(mail[1].subject);
      await expect.poll(() => readStates(api, marker)).toEqual([mail[1].id]);
      await page.keyboard.press('e');
      await expect(reader(page)).toContainText(mail[2].subject);
      await expect.poll(async () => (await roleItems(api, 'archive')).some(m => m.subject === mail[1].subject && m.flags.seen)).toBe(true);
      expect((await list(api, { q: marker })).filter(m => m.flags.seen).map(m => m.subject)).toEqual([mail[1].subject]);
    }
  });
});

test('T46 旧文件夹响应晚到不会覆盖或追加', async ({ page, server, mailbox }) => {
  test.setTimeout(150000);
  const api = { request: page.request, url: server.url, box: mailbox };
  await settings(api, { pageSize: 10 });
  await seeded(api, [21, 10, 1], async () => {
    for (const nextPage of [false, true]) {
      let release!: () => void;
      const blocked = new Promise<void>(resolve => release = resolve);
      let captured!: () => void;
      const ready = new Promise<void>(resolve => captured = resolve);
      let delivered!: () => void;
      const done = new Promise<void>(resolve => delivered = resolve);
      const match = (url: URL) => url.pathname === '/api/v1/messages' && url.searchParams.get('role') === (nextPage ? 'inbox' : 'archive') && url.searchParams.has('cursor') === nextPage;
      const handler: Parameters<Page['route']>[1] = async r => {
        const response = await r.fetch();
        captured();
        await blocked;
        try { await r.fulfill({ response }); } finally { delivered(); }
      };
      await page.route(match, handler, { times: 1 });
      try {
        await page.goto('/inbox');
        await expect(rows(page).first()).toBeAttached();
        if (nextPage) await scrollEnd(page);
        else await routeTo(page, '/inbox?role=archive');
        await ready;
        await routeTo(page, '/inbox?role=trash');
        const trash = (await roleItems(api, 'trash')).map(m => m.id);
        await expect.poll(() => rows(page).evaluateAll(es => es.map(e => e.getAttribute('data-message-id')))).toEqual(trash);
        release();
        await done;
        await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
        expect(await rows(page).evaluateAll(es => es.map(e => e.getAttribute('data-message-id')))).toEqual(trash);
      } finally { release(); await page.unroute(match, handler); }
    }
  });
});

async function enterBatch(page: Page) {
  const button = page.locator('.desktop-batch-btn');
  if (await button.isVisible()) await button.click();
  else {
    await page.getByRole('button', { name: '更多操作', exact: true }).first().click();
    await page.getByRole('menuitem', { name: '批量选择' }).click();
  }
  await expect(page.getByTestId('batch-bar')).toBeVisible();
}

test('T46 普通删除与回收站三个入口及混合选择', async ({ page, server, mailbox }) => {
  test.setTimeout(150000);
  const api = { request: page.request, url: server.url, box: mailbox };
  await seeded(api, [2, 0, 4], async (marker, samples) => {
    const inbox = samples.filter(m => m.subject.includes(' INBOX '));
    const trash = samples.filter(m => m.subject.includes(' Trash '));
    const inRole = async (item: Item, role: string) => (await roleItems(api, role)).some(m => m.subject === item.subject);
    const absent = async (id: string) => (await page.request.get(`${server.url}/api/v1/messages/${id}`)).status() === 404;
    const batchDelete = page.getByTestId('batch-delete');
    const batchDialog = page.getByTestId('permanent-delete-dialog');
    const rowDelete = async (id: string) => {
      const target = row(page, id);
      await swipeLeft(target);
      await target.getByRole('button', { name: '删除', exact: true }).click();
    };
    const cancel = async (locator: ReturnType<Page['getByTestId']>) => {
      await expect(locator).toBeVisible();
      await page.getByRole('dialog', { name: '确认永久删除' }).getByRole('button', { name: '取消', exact: true }).click();
      await expect(locator).toHaveCount(0);
    };
    await page.goto('/inbox');
    await rowDelete(inbox[0].id);
    await expect(batchDialog).toHaveCount(0);
    await expect.poll(() => inRole(inbox[0], 'trash')).toBe(true);

    await page.goto('/inbox?role=trash');
    await rowDelete(trash[0].id);
    await cancel(batchDialog);
    expect(await inRole(trash[0], 'trash')).toBe(true);
    await rowDelete(trash[0].id);
    await page.getByTestId('permanent-delete-confirm').click();
    await expect.poll(() => absent(trash[0].id)).toBe(true);

    await enterBatch(page);
    await row(page, trash[1].id).getByRole('checkbox').check();
    await batchDelete.click();
    await cancel(batchDialog);
    expect(await inRole(trash[1], 'trash')).toBe(true);
    await batchDelete.click();
    await page.getByTestId('permanent-delete-confirm').click();
    await expect.poll(() => absent(trash[1].id)).toBe(true);

    await page.goto(`/message/${trash[2].id}`);
    const readerDelete = page.getByRole('toolbar').getByRole('button', { name: '删除', exact: true });
    const readerDialog = page.getByTestId('reader-permanent-delete-dialog');
    await readerDelete.click();
    await cancel(readerDialog);
    expect(await inRole(trash[2], 'trash')).toBe(true);
    await readerDelete.click();
    await page.getByTestId('reader-permanent-delete-confirm').click();
    await expect.poll(() => absent(trash[2].id)).toBe(true);

    await page.goto(`/inbox?accountId=${mailbox.accountId}`);
    await page.getByRole('searchbox').fill(marker);
    await expect(page.locator('.search-banner')).toBeVisible();
    await enterBatch(page);
    for (const m of [inbox[1], trash[3]]) await row(page, m.id).getByRole('checkbox').check();
    await batchDelete.click();
    await expect(batchDialog).toContainText('永久删除这 1 封');
    await expect(batchDialog).toContainText('其余 1 封邮件将移至回收站');
    await cancel(batchDialog);
    expect(await inRole(inbox[1], 'inbox')).toBe(true);
    expect(await inRole(trash[3], 'trash')).toBe(true);
    await batchDelete.click();
    await page.getByTestId('permanent-delete-confirm').click();
    await expect.poll(() => absent(trash[3].id)).toBe(true);
    await expect.poll(() => inRole(inbox[1], 'trash')).toBe(true);
  });
});

test('T46 抽屉关闭状态、设置深链和跨日本地时间', async ({ page, authenticated }) => {
  void authenticated;
  await page.goto('/inbox');
  const open = page.getByRole('button', { name: '打开侧边栏' });
  // 桌面布局隐藏入口；同一测试显式切入窄屏验证抽屉，再恢复当前项目宽度。
  const viewport = page.viewportSize()!;
  if (viewport.width >= 1200) await page.setViewportSize({ width: 390, height: viewport.height });
  const drawer = page.locator('.s-drawer-panel');
  await expect(open).toBeVisible();
  await open.click();
  await expect(drawer).toBeVisible();
  await expect(drawer).toHaveCSS('visibility', 'visible');
  await drawer.getByRole('button', { name: '关闭侧边栏' }).click();
  await expect(drawer).toHaveAttribute('inert', '');
  await expect(drawer).toHaveCSS('visibility', 'hidden');
  await expect(drawer).toHaveCSS('box-shadow', 'none');
  expect(await drawer.evaluate(el => { el.focus(); return el.contains(document.activeElement); })).toBe(false);
  await open.click();
  await expect(drawer).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
  await page.setViewportSize(viewport);

  for (const section of ['appearance','reading','translation','sync','notifications','telegram','oauth','security','backup','about']) {
    await page.goto(`/settings/${section}`);
    await expect(page).toHaveURL(new RegExp(`/settings/${section}$`));
    await expect(page.locator('.settings-panel h2:visible').first()).toBeVisible();
    const title = await page.locator('.settings-panel h2:visible').first().innerText();
    await page.reload();
    await expect(page.locator('.settings-panel h2:visible').first()).toHaveText(title);
  }
  await page.goto('/settings/backup');
  await page.getByTestId('backup-schedule-switch').click();
  await page.getByText('每周（周一）', { exact: true }).click();
  await page.getByLabel('备份执行时间').fill('01:15');
  const offset = await page.evaluate(() => new Date().getTimezoneOffset());
  expect(offset).toBe(600);
  await expect(page.getByTestId('backup-local-time-hint')).toHaveText('本地时间 周日 15:15');
});

test('T46 五百封长列表、日期吸顶、左滑及键盘防误触', async ({ page, server, mailbox }) => {
  test.setTimeout(220000);
  const api = { request: page.request, url: server.url, box: mailbox };
  // 后续每页保持与首页一致；逐页加载真实后端中的正文索引。
  await settings(api, { pageSize: 100 });
  await seeded(api, [500, 0, 0], async (marker) => {
    const expected = (await roleItems(api, 'inbox')).map(m => m.id);
    await page.goto('/inbox');
    await expect(rows(page).first()).toBeAttached();
    for (let i = 0; i < 8 && (await rows(page).count()) < expected.length; i++) {
      const before = await rows(page).count();
      await scrollEnd(page);
      await expect.poll(() => rows(page).count(), { timeout: 20000 }).toBeGreaterThan(before);
    }
    expect(await rows(page).evaluateAll(es => es.map(e => e.getAttribute('data-message-id')))).toEqual(expected);
    const scroll = page.locator('.list-scroll');
    await scroll.evaluate(el => { el.scrollTop = 1700; });
    await expect.poll(() => scroll.evaluate(el => {
      const head = el.querySelector('.date-group-header');
      return !!head && Math.abs(head.getBoundingClientRect().top - el.getBoundingClientRect().top) < 16;
    })).toBe(true);
    const stable = await scroll.evaluate(el => el.scrollTop);
    await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    expect(Math.abs(await scroll.evaluate(el => el.scrollTop) - stable)).toBeLessThanOrEqual(2);
    if (page.viewportSize()!.width < 1200) {
      const target = row(page, expected[30]);
      await swipeLeft(target);
      await expect(target.getByRole('button', { name: '删除', exact: true })).toBeVisible();
    } else {
      const selected = page.locator('.mail-item.is-active');
      for (let i = 0; i < 14; i++) await page.keyboard.press('j');
      await expect(selected).toBeInViewport();
      await page.keyboard.press('k');
      await expect(selected).toBeInViewport();
      const selectedID = await selected.locator('..').getAttribute('data-message-id');
      const before = (await list(api, { q: marker })).map(m => [m.id, m.folderId]);
      let mutations = 0;
      page.on('request', req => { if (req.method() === 'POST' && new URL(req.url()).pathname === '/api/v1/messages/batch') mutations++; });
      const more = page.getByRole('button', { name: '更多操作', exact: true }).first();
      async function noShortcuts() {
        await page.keyboard.press('e'); await page.keyboard.press('#');
        expect(mutations).toBe(0);
      }
      await more.click();
      await expect(page.getByRole('menu')).toBeVisible();
      await noShortcuts();
      await page.getByRole('menuitem', { name: '键盘快捷键' }).click();
      await expect(page.getByRole('dialog')).toBeVisible();
      await noShortcuts();
      await page.keyboard.press('Escape');
      await expect(page.getByRole('dialog')).toBeHidden();
      await enterBatch(page);
      await noShortcuts();
      await page.locator('.desktop-batch-btn').click();
      expect((await list(api, { q: marker })).map(m => [m.id, m.folderId])).toEqual(before);
      const opt = row(page, selectedID!).getByRole('option');
      await opt.focus();
      await page.keyboard.press('Tab');
      await expect.poll(() => page.evaluate(() => {
        const a = document.activeElement as HTMLElement;
        const s = getComputedStyle(a);
        return a.matches(':focus-visible') && (s.outlineStyle !== 'none' || s.boxShadow !== 'none');
      })).toBe(true);
    }
  });
});

test.describe('T46 PWA', () => {
  test.use({ serviceWorkers: 'allow' });
  test('T46 两次构建更新 SW、提示刷新并回收旧缓存', async ({ page, server, authenticated, context }) => {
  void authenticated;
  const update = await readFile('/work/sw-update.js');
  const fixture = await readFile('/work/t46-version.svg');
  const first = await readFile('/work/web/dist/sw.js');
  expect(update.equals(first)).toBe(false);
  let upgraded = false;
  const proxy = createServer((incoming, outgoing) => {
    const path = incoming.url || '/';
    if (path === '/sw.js' && upgraded) {
      outgoing.writeHead(200, { 'Content-Type': 'text/javascript', 'Cache-Control': 'no-store' });
      outgoing.end(update);
    } else if (path === '/t46-version.svg') {
      outgoing.writeHead(200, { 'Content-Type': 'image/svg+xml' });
      outgoing.end(fixture);
    } else {
      const upstream = request(server.url + path, { headers: incoming.headers, method: incoming.method }, reply => {
        outgoing.writeHead(reply.statusCode ?? 502, reply.headers);
        reply.pipe(outgoing);
      });
      upstream.on('error', () => outgoing.destroy());
      incoming.pipe(upstream);
      outgoing.on('close', () => upstream.destroy());
    }
  });
  await new Promise<void>(resolve => proxy.listen(0, '127.0.0.1', resolve));
  try {
    const address = proxy.address();
    if (!address || typeof address === 'string') throw Error('SW 夹具代理未启动');
    // Cookie 按主机而非端口匹配，使用真实后端的登录会话。
    expect((await context.cookies(`${server.url}/api/v1`)).length).toBeGreaterThan(0);
    await page.goto(`http://127.0.0.1:${address.port}/inbox`);
    await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true);
    const cachesForApp = () => page.evaluate(async () => (await caches.keys()).filter(k => k.startsWith('smail-shell-')).sort());
    const old = await cachesForApp();
    expect(old).toHaveLength(1);
    upgraded = true;
    await page.evaluate(async () => { await (await navigator.serviceWorker.ready).update(); });
    const banner = page.getByTestId('update-banner');
    await expect(banner).toBeVisible();
    const waiting = await cachesForApp();
    expect(waiting).toHaveLength(2);
    expect(waiting).toContain(old[0]);
    const next = waiting.filter(k => k !== old[0]);
    await Promise.all([page.waitForEvent('load'), banner.getByRole('button', { name: '点击刷新' }).click()]);
    await expect.poll(cachesForApp).toEqual(next);
    await expect(banner).toHaveCount(0);
  } finally {
    proxy.closeAllConnections();
    await new Promise<void>(resolve => proxy.close(() => resolve()));
  }
});
});
