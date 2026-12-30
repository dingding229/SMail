import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import {
  aiSettingsApi,
  ApiError,
  messagesApi,
  translationSettingsApi,
  type MessageDetail,
  type MessageSummary,
} from '@/api/client';
import MailReader from '@/components/mail/MailReader.vue';
import SDrawer from '@/components/ui/SDrawer.vue';
import { useAccountsStore } from '@/stores/accounts';
import { useFoldersStore } from '@/stores/folders';
import { useMessagesStore } from '@/stores/messages';
import { usePreferencesStore } from '@/stores/preferences';
import { useToastStore } from '@/stores/toast';
import { formatUtcScheduleToLocal } from '@/utils/date';
import { computeManifestCacheName } from '@/utils/swRules';
import InboxView from '@/views/InboxView.vue';

enableAutoUnmount(afterEach);

function makeMsg(
  id: string,
  opts: { accountId?: string; folderId?: string; seen?: boolean } = {},
): MessageSummary {
  return {
    id,
    accountId: opts.accountId ?? 'acc-1',
    folderId: opts.folderId ?? 'fld-inbox-1',
    subject: `Subject ${id}`,
    from: { name: 'Sender', address: 'sender@example.com' },
    to: [{ address: 'me@example.com' }],
    date: '2026-12-30T10:00:00Z',
    snippet: `Snippet ${id}`,
    flags: { seen: opts.seen ?? false, flagged: false },
    hasAttachments: false,
  };
}

function makeDetail(id: string, seen = false, folderId = 'fld-inbox-1'): MessageDetail {
  return {
    ...makeMsg(id, { seen, folderId }),
    text: `Body ${id}`,
    html: '',
    hasRemoteImages: false,
    attachments: [],
  };
}

function makeRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/inbox', component: InboxView },
      { path: '/message/:id', component: { template: '<div>msg</div>' } },
      { path: '/compose', component: { template: '<div>compose</div>' } },
    ],
  });
}

function setViewportWidth(width: number): void {
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    writable: true,
    value: width,
  });
  window.dispatchEvent(new Event('resize'));
}

describe('T-45 第一部分：7 项缺陷修复回归测试', () => {
  const originalIO = globalThis.IntersectionObserver;

  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
    setViewportWidth(1440);
    vi.spyOn(messagesApi, 'getLatestOtp').mockResolvedValue(null);
    vi.spyOn(translationSettingsApi, 'get').mockResolvedValue({
      enabledEngines: ['google'],
      defaultEngine: 'google',
      defaultTargetLang: 'zh-CN',
      deeplTier: 'free',
      myMemoryEmail: '',
      maxChars: 8000,
      dailyMaxChars: 200000,
      timeout: 15,
      deeplKeySet: false,
    });
    vi.spyOn(aiSettingsApi, 'get').mockResolvedValue({
      enabled: false,
      baseUrl: '',
      model: '',
      allowPrivateNetwork: false,
      timeout: 30,
      apiKeySet: false,
    });
  });

  afterEach(() => {
    globalThis.IntersectionObserver = originalIO;
    setViewportWidth(1440);
  });

  it('1. 首次加载完成后自动绑定哨兵观察器可加载第二页，加载失败可点击重试', async () => {
    const ioState: { cb: ((entries: IntersectionObserverEntry[]) => void) | null } = { cb: null };
    const observeMock = vi.fn();
    const disconnectMock = vi.fn();

    class MockIO {
      constructor(cb: (entries: IntersectionObserverEntry[]) => void) {
        ioState.cb = cb;
      }
      observe = observeMock;
      disconnect = disconnectMock;
      unobserve = vi.fn();
      takeRecords = vi.fn(() => []);
      root = null;
      rootMargin = '';
      thresholds = [];
    }
    globalThis.IntersectionObserver = MockIO as unknown as typeof IntersectionObserver;

    const listSpy = vi
      .spyOn(messagesApi, 'list')
      .mockResolvedValueOnce({ items: [makeMsg('m1'), makeMsg('m2')], nextCursor: 'cur-2' })
      .mockRejectedValueOnce(new ApiError(500, 'internal', '下一页加载失败'))
      .mockResolvedValueOnce({ items: [makeMsg('m3')], nextCursor: null });
    vi.spyOn(messagesApi, 'get').mockResolvedValue(makeDetail('m1'));

    const router = makeRouter();
    await router.push('/inbox');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot name="topbar-badge" /><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    expect(observeMock).toHaveBeenCalledTimes(1);
    // 触发哨兵可见 -> 第 2 页失败 -> 显示重试按钮
    ioState.cb?.([{ isIntersecting: true } as IntersectionObserverEntry]);
    await flushPromises();
    expect(wrapper.find('[data-testid="load-more-error"]').text()).toContain('下一页加载失败');

    // 点击重试按钮 -> 成功追加 m3
    await wrapper.find('[data-testid="load-more-retry"]').trigger('click');
    await flushPromises();
    expect(listSpy).toHaveBeenCalledTimes(3);
    expect(useMessagesStore().items.map((m) => m.id)).toEqual(['m1', 'm2', 'm3']);
    wrapper.unmount();
  });

  it('切换列表后滚动到末尾，即使观察器没有新通知也继续加载', async () => {
    const list = vi
      .spyOn(messagesApi, 'list')
      .mockResolvedValueOnce({ items: [makeMsg('m1')], nextCursor: null })
      .mockResolvedValueOnce({ items: [makeMsg('m2')], nextCursor: 'next' })
      .mockResolvedValueOnce({ items: [makeMsg('m3')], nextCursor: null });
    setViewportWidth(390);
    const router = makeRouter();
    await router.push('/inbox?role=archive');
    await router.isReady();
    const wrapper = mount(InboxView, {
      global: { plugins: [router], stubs: { AppShell: { template: '<div><slot /></div>' } } },
    });
    await flushPromises();
    await router.push('/inbox');
    await flushPromises();
    const listScroll = wrapper.find('.list-scroll');
    Object.defineProperties(listScroll.element, {
      clientHeight: { value: 480 },
      scrollHeight: { value: 1000 },
      scrollTop: { value: 520, writable: true },
    });
    await listScroll.trigger('scroll');
    await flushPromises();
    expect(list).toHaveBeenCalledTimes(3);
    expect(list).toHaveBeenLastCalledWith(
      expect.objectContaining({ role: 'inbox', cursor: 'next' }),
    );
    expect(wrapper.find('[data-message-id="m3"]').exists()).toBe(true);
  });

  it('2. 手机/平板窄屏（<1200px）不挂载桌面阅读区，不请求正文也不误标已读', async () => {
    setViewportWidth(390);
    vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [makeMsg('m1', { seen: false })],
      nextCursor: null,
    });
    const getSpy = vi.spyOn(messagesApi, 'get').mockResolvedValue(makeDetail('m1', false));
    const patchSpy = vi.spyOn(messagesApi, 'patch').mockResolvedValue(undefined);

    const router = makeRouter();
    await router.push('/inbox');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    expect(wrapper.find('.desktop-reader').exists()).toBe(false);
    expect(getSpy).not.toHaveBeenCalled();
    expect(patchSpy).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it('3. 桌面端自动选中不标已读，用户点击才标已读；归档/删除后顺延相邻邮件', async () => {
    setViewportWidth(1440);
    vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [
        makeMsg('m1', { seen: false }),
        makeMsg('m2', { seen: false }),
        makeMsg('m3', { seen: false }),
      ],
      nextCursor: null,
    });
    vi.spyOn(messagesApi, 'get').mockImplementation(async (id) => makeDetail(id, false));
    const patchSpy = vi.spyOn(messagesApi, 'patch').mockResolvedValue(undefined);
    vi.spyOn(messagesApi, 'batch').mockResolvedValue({ succeeded: ['m2'], failed: [] });

    const router = makeRouter();
    await router.push('/inbox');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    const store = useMessagesStore();
    expect(store.activeId).toBe('m1');
    expect(store.activeSelectionSource).toBe('auto');
    expect(patchSpy).not.toHaveBeenCalled();

    // 用户点击第二封 m2 -> 仅标记 m2 为已读，绝不误标 m1
    await wrapper.findAll('.mail-body')[1]!.trigger('click');
    await flushPromises();
    expect(store.activeId).toBe('m2');
    expect(store.activeSelectionSource).toBe('user');
    expect(patchSpy).toHaveBeenCalledTimes(1);
    expect(patchSpy).toHaveBeenCalledWith('m2', { seen: true });
    expect(patchSpy).not.toHaveBeenCalledWith('m1', expect.anything());

    // 归档 m2 -> 顺延到下一封 m3（不是跳回 m1），且顺延为 auto 不触发标已读
    patchSpy.mockClear();
    await store.batchOptimistic(['m2'], 'archive');
    await flushPromises();
    expect(store.activeId).toBe('m3');
    expect(store.activeSelectionSource).toBe('auto');
    expect(patchSpy).not.toHaveBeenCalled();

    // 归档最后一封 m3 -> 顺延到上一封 m1
    await store.batchOptimistic(['m3'], 'archive');
    expect(store.activeId).toBe('m1');
    wrapper.unmount();
  });

  it('3b. 自动选中 m1 后直接点击 m1，仍会标记 m1 为已读', async () => {
    setViewportWidth(1440);
    vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [makeMsg('m1', { seen: false }), makeMsg('m2', { seen: false })],
      nextCursor: null,
    });
    vi.spyOn(messagesApi, 'get').mockImplementation(async (id) => makeDetail(id, false));
    const patchSpy = vi.spyOn(messagesApi, 'patch').mockResolvedValue(undefined);

    const router = makeRouter();
    await router.push('/inbox');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    expect(useMessagesStore().activeId).toBe('m1');
    expect(patchSpy).not.toHaveBeenCalled();

    // 用户点击同一封 m1 -> 标记 m1 为已读
    await wrapper.findAll('.mail-body')[0]!.trigger('click');
    await flushPromises();
    expect(patchSpy).toHaveBeenCalledTimes(1);
    expect(patchSpy).toHaveBeenCalledWith('m1', { seen: true });
    wrapper.unmount();
  });

  it('4. 列表请求竞态保护与 loadMore 使用 pageSize', async () => {
    const prefs = usePreferencesStore();
    prefs.pageSize = 20;
    const store = useMessagesStore();

    let resolveFirst!: (val: { items: MessageSummary[]; nextCursor: string | null }) => void;
    const firstPromise = new Promise<{ items: MessageSummary[]; nextCursor: string | null }>(
      (r) => {
        resolveFirst = r;
      },
    );

    const listSpy = vi
      .spyOn(messagesApi, 'list')
      .mockReturnValueOnce(firstPromise)
      .mockResolvedValueOnce({ items: [makeMsg('new-1')], nextCursor: 'cur-new' })
      .mockResolvedValueOnce({ items: [makeMsg('new-2')], nextCursor: null });

    const p1 = store.fetchList({ role: 'inbox' });
    const p2 = store.fetchList({ role: 'archive' });
    await p2;

    // 旧请求晚到，不得覆盖新列表
    resolveFirst({ items: [makeMsg('stale-1')], nextCursor: 'cur-stale' });
    await p1;

    expect(store.items.map((m) => m.id)).toEqual(['new-1']);
    expect(store.nextCursor).toBe('cur-new');

    // loadMore 应传递与首页一致的 limit=20
    await store.loadMore();
    expect(listSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ cursor: 'cur-new', limit: 20 }),
    );
    expect(store.items.map((m) => m.id)).toEqual(['new-1', 'new-2']);
  });

  it('5. 顶部未读徽标使用服务端计数，筛选/搜索视图不显示', async () => {
    const folders = useFoldersStore();
    folders.items = [
      {
        id: 'fld-inbox-1',
        accountId: 'acc-1',
        name: 'INBOX',
        path: 'INBOX',
        role: 'inbox',
        unreadCount: 11,
      },
    ];
    vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [makeMsg('m1', { seen: false }), makeMsg('m2', { seen: false })],
      nextCursor: null,
    });
    vi.spyOn(messagesApi, 'get').mockResolvedValue(makeDetail('m1', false));

    const router = makeRouter();
    await router.push('/inbox');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot name="topbar-badge" /><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    // 列表仅加载 2 封未读，但顶部徽标显示服务端计数 11
    expect(wrapper.find('[data-testid="topbar-unread-badge"]').text()).toContain('11 未读');

    // 切换到「有附件」筛选 -> 无可靠总数 -> 不显示未读徽标
    const chips = wrapper.findAll('.filter-chips .s-chip');
    await chips[3]!.trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="topbar-unread-badge"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it('6. SDrawer 收起时不带 is-open 类且隐藏不可交互，打开时恢复可见', async () => {
    const wrapper = mount(SDrawer, {
      props: { open: false },
      global: { stubs: { Teleport: true } },
    });
    expect(wrapper.find('.s-drawer-panel').classes()).not.toContain('is-open');
    expect(wrapper.find('.s-drawer-panel').attributes('aria-hidden')).toBe('true');

    await wrapper.setProps({ open: true });
    await flushPromises();
    expect(wrapper.find('.s-drawer-panel').classes()).toContain('is-open');
    expect(wrapper.find('.s-drawer-panel').attributes('aria-hidden')).toBe('false');
    wrapper.unmount();
  });

  it('7. Service Worker 清单哈希覆盖完整清单，超过 64 字符后的差异生成不同缓存名', () => {
    const sharedPrefix = [
      { url: '/assets/very-long-shared-chunk-name-aaaaaaaaaaaaaa.js', revision: 'rev-1' },
      { url: '/assets/second-long-shared-chunk-name-bbbbbbbbbbbb.js', revision: 'rev-2' },
    ];
    const cacheA = computeManifestCacheName([
      ...sharedPrefix,
      { url: '/assets/app-v1.js', revision: 'hash-aaa' },
    ]);
    const cacheB = computeManifestCacheName([
      ...sharedPrefix,
      { url: '/assets/app-v2.js', revision: 'hash-bbb' },
    ]);
    expect(cacheA).not.toBe(cacheB);
    expect(cacheA.startsWith('smail-shell-')).toBe(true);
  });
});

describe('T-45 第二部分：体验优化单元测试', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
    setViewportWidth(1440);
    vi.spyOn(messagesApi, 'getLatestOtp').mockResolvedValue(null);
    vi.spyOn(translationSettingsApi, 'get').mockResolvedValue({
      enabledEngines: ['google'],
      defaultEngine: 'google',
      defaultTargetLang: 'zh-CN',
      deeplTier: 'free',
      myMemoryEmail: '',
      maxChars: 8000,
      dailyMaxChars: 200000,
      timeout: 15,
      deeplKeySet: false,
    });
    vi.spyOn(aiSettingsApi, 'get').mockResolvedValue({
      enabled: false,
      baseUrl: '',
      model: '',
      allowPrivateNetwork: false,
      timeout: 30,
      apiKeySet: false,
    });
  });

  it('1 & 2. 列表行含 data-message-id；无选中项时 j 选第一封并滚动可见；批量模式/弹窗打开时不误触发归档删除', async () => {
    vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [makeMsg('m1'), makeMsg('m2')],
      nextCursor: null,
    });
    vi.spyOn(messagesApi, 'get').mockImplementation(async (id) => makeDetail(id));
    const batchSpy = vi
      .spyOn(messagesApi, 'batch')
      .mockResolvedValue({ succeeded: [], failed: [] });

    const router = makeRouter();
    await router.push('/inbox');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    const store = useMessagesStore();
    store.setActive(null, 'auto');

    const rowEl = wrapper.find('[data-message-id="m1"]').element as HTMLElement;
    const scrollIntoViewMock = vi.fn();
    rowEl.scrollIntoView = scrollIntoViewMock;

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j' }));
    await flushPromises();
    expect(store.activeId).toBe('m1');
    expect(scrollIntoViewMock).toHaveBeenCalledWith({ block: 'nearest' });

    // 进入批量选择模式后，按 e / # 不应触发单封归档或删除
    await wrapper.find('.desktop-batch-btn').trigger('click');
    await flushPromises();
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'e' }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: '#' }));
    await flushPromises();
    expect(batchSpy).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it('3. 批量操作：空选禁用、全选已加载、跨账户禁用移动、切换筛选清空选择', async () => {
    const accounts = useAccountsStore();
    accounts.items = [
      { id: 'acc-1', email: 'a@example.com', label: 'A', authType: 'password', status: 'ok' },
      { id: 'acc-2', email: 'b@example.com', label: 'B', authType: 'password', status: 'ok' },
    ];
    const folders = useFoldersStore();
    folders.items = [
      { id: 'f1', accountId: 'acc-1', name: 'Work', path: 'Work', role: 'other' },
      { id: 'f2', accountId: 'acc-2', name: 'Personal', path: 'Personal', role: 'other' },
    ];

    vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [makeMsg('m1', { accountId: 'acc-1' }), makeMsg('m2', { accountId: 'acc-2' })],
      nextCursor: null,
    });
    vi.spyOn(messagesApi, 'get').mockImplementation(async (id) => makeDetail(id));

    const router = makeRouter();
    await router.push('/inbox');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    // 进入批量模式：初始未选，按钮全部禁用
    await wrapper.find('.desktop-batch-btn').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="batch-archive"]').attributes('disabled')).toBeDefined();
    expect(wrapper.find('[data-testid="batch-move"]').attributes('disabled')).toBeDefined();

    // 点击「全选已加载」-> 跨两账户 -> 移动按钮保持禁用并展示跨账户提示
    await wrapper.find('[data-testid="batch-select-all"]').trigger('click');
    await flushPromises();
    expect(useMessagesStore().selectedIds).toEqual(['m1', 'm2']);
    expect(wrapper.find('[data-testid="batch-archive"]').attributes('disabled')).toBeUndefined();
    expect(wrapper.find('[data-testid="batch-move"]').attributes('disabled')).toBeDefined();
    expect(wrapper.find('[data-testid="batch-cross-account-hint"]').exists()).toBe(true);

    // 切换筛选条件 -> 自动清空选择并退出批量模式
    await wrapper.findAll('.filter-chips .s-chip')[1]!.trigger('click');
    await flushPromises();
    expect(useMessagesStore().selectedIds).toEqual([]);
    expect(wrapper.find('[data-testid="batch-bar"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it('4. 回收站删除弹出永久删除确认框（含数量与不可恢复说明），普通收件箱删除直接执行', async () => {
    const folders = useFoldersStore();
    folders.items = [
      { id: 'fld-trash', accountId: 'acc-1', name: 'Trash', path: 'Trash', role: 'trash' },
    ];
    vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [makeMsg('t1', { folderId: 'fld-trash' }), makeMsg('t2', { folderId: 'fld-trash' })],
      nextCursor: null,
    });
    vi.spyOn(messagesApi, 'get').mockImplementation(async (id) =>
      makeDetail(id, true, 'fld-trash'),
    );
    const batchSpy = vi
      .spyOn(messagesApi, 'batch')
      .mockResolvedValue({ succeeded: ['t1', 't2'], failed: [] });

    const router = makeRouter();
    await router.push('/inbox?role=trash');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    // 批量全选并在回收站点击删除 -> 弹出确认框，确认前不调用 API
    await wrapper.find('.desktop-batch-btn').trigger('click');
    await wrapper.find('[data-testid="batch-select-all"]').trigger('click');
    await wrapper.find('[data-testid="batch-delete"]').trigger('click');
    await flushPromises();

    expect(batchSpy).not.toHaveBeenCalled();
    const dlg = wrapper.find('[data-testid="permanent-delete-dialog"]');
    expect(dlg.exists()).toBe(true);
    expect(dlg.text()).toContain('2');
    expect(dlg.text()).toContain('无法恢复');

    // 点击确认 -> 调用 delete
    await wrapper.find('[data-testid="permanent-delete-confirm"]').trigger('click');
    await flushPromises();
    expect(batchSpy).toHaveBeenCalledWith({
      ids: ['t1', 't2'],
      action: 'delete',
      targetFolderId: undefined,
    });
    wrapper.unmount();
  });

  it('8. 定时备份 UTC 换算本地时间，周计划跨日时标明正确本地星期几', () => {
    // UTC+8 (getTimezoneOffset = -480)
    expect(formatUtcScheduleToLocal('03:00', 'daily', -480)).toBe('本地时间 11:00');
    expect(formatUtcScheduleToLocal('03:00', 'weekly', -480)).toBe('本地时间 周一 11:00');
    // UTC 周一 20:00 在 UTC+8 跨日为周二 04:00
    expect(formatUtcScheduleToLocal('20:00', 'weekly', -480)).toBe('本地时间 周二 04:00');
    // UTC 周一 02:00 在 UTC-5 (getTimezoneOffset = +300) 跨日为周日 21:00
    expect(formatUtcScheduleToLocal('02:00', 'weekly', 300)).toBe('本地时间 周日 21:00');
  });

  it('返工2. MailReader 永久删除锁定目标 id，切换 messageId 时自动关闭弹窗', async () => {
    const folders = useFoldersStore();
    folders.items = [
      { id: 'fld-trash', accountId: 'acc-1', name: 'Trash', path: 'Trash', role: 'trash' },
    ];
    const store = useMessagesStore();
    store.items = [
      makeMsg('t1', { folderId: 'fld-trash', seen: true }),
      makeMsg('t2', { folderId: 'fld-trash', seen: true }),
    ];
    vi.spyOn(messagesApi, 'get').mockImplementation(async (id) =>
      makeDetail(id, true, 'fld-trash'),
    );
    const batchSpy = vi
      .spyOn(messagesApi, 'batch')
      .mockResolvedValue({ succeeded: ['t1'], failed: [] });

    const router = makeRouter();
    await router.push('/inbox?role=trash');
    await router.isReady();

    const wrapper = mount(MailReader, {
      props: { messageId: 't1', autoMarkRead: false },
      global: {
        plugins: [router],
        stubs: { Teleport: true },
      },
    });
    await flushPromises();

    // 点击删除 -> 弹出确认框
    await wrapper.find('[aria-label="删除"]').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="reader-permanent-delete-dialog"]').exists()).toBe(true);
    expect(batchSpy).not.toHaveBeenCalled();

    // 切换 messageId -> 确认框自动关闭，不误删
    await wrapper.setProps({ messageId: 't2' });
    await flushPromises();
    expect(wrapper.find('[data-testid="reader-permanent-delete-dialog"]').exists()).toBe(false);
    expect(batchSpy).not.toHaveBeenCalled();

    // 在 t2 上再次打开确认框并点击确认 -> 精确删除 t2
    await wrapper.find('[aria-label="删除"]').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="reader-permanent-delete-dialog"]').exists()).toBe(true);
    await wrapper.find('[data-testid="reader-permanent-delete-confirm"]').trigger('click');
    await flushPromises();
    expect(batchSpy).toHaveBeenCalledTimes(1);
    expect(batchSpy).toHaveBeenCalledWith({
      ids: ['t2'],
      action: 'delete',
      targetFolderId: undefined,
    });
    wrapper.unmount();
  });

  it('返工3. 下拉刷新提示与触发阈值一致，且 touchcancel 正确复位不触发刷新', async () => {
    setViewportWidth(390);
    const listSpy = vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [makeMsg('m1')],
      nextCursor: null,
    });

    const router = makeRouter();
    await router.push('/inbox');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();
    expect(listSpy).toHaveBeenCalledTimes(1);

    const scroller = wrapper.find('.list-scroll');

    // 下拉 50px（< 70px）：显示“下拉刷新”，松手不触发刷新
    await scroller.trigger('touchstart', { touches: [{ clientY: 100 }] });
    await scroller.trigger('touchmove', { touches: [{ clientY: 150 }] });
    expect(wrapper.find('[data-testid="pull-refresh-banner"]').text()).toBe('下拉刷新');
    await scroller.trigger('touchend', { changedTouches: [{ clientY: 150 }] });
    await flushPromises();
    expect(wrapper.find('[data-testid="pull-refresh-banner"]').exists()).toBe(false);
    expect(listSpy).toHaveBeenCalledTimes(1);

    // 下拉 75px（>= 70px）：显示“释放立即刷新”，touchcancel 复位且不触发刷新
    await scroller.trigger('touchstart', { touches: [{ clientY: 100 }] });
    await scroller.trigger('touchmove', { touches: [{ clientY: 175 }] });
    expect(wrapper.find('[data-testid="pull-refresh-banner"]').text()).toBe('释放立即刷新');
    await scroller.trigger('touchcancel');
    await flushPromises();
    expect(wrapper.find('[data-testid="pull-refresh-banner"]').exists()).toBe(false);
    expect(listSpy).toHaveBeenCalledTimes(1);

    // 再次下拉 75px 后正常松手：触发刷新
    await scroller.trigger('touchstart', { touches: [{ clientY: 100 }] });
    await scroller.trigger('touchmove', { touches: [{ clientY: 175 }] });
    expect(wrapper.find('[data-testid="pull-refresh-banner"]').text()).toBe('释放立即刷新');
    await scroller.trigger('touchend', { changedTouches: [{ clientY: 175 }] });
    await flushPromises();
    expect(listSpy).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });

  it('返工4. 账户视图混合删除回收站与普通邮件时，准确区分永久删除与移至回收站数量及提示', async () => {
    const folders = useFoldersStore();
    folders.items = [
      { id: 'fld-inbox-1', accountId: 'acc-1', name: 'INBOX', path: 'INBOX', role: 'inbox' },
      { id: 'fld-trash', accountId: 'acc-1', name: 'Trash', path: 'Trash', role: 'trash' },
    ];
    vi.spyOn(messagesApi, 'list').mockResolvedValue({
      items: [
        makeMsg('t1', { folderId: 'fld-trash', seen: true }),
        makeMsg('m1', { folderId: 'fld-inbox-1', seen: true }),
        makeMsg('m2', { folderId: 'fld-inbox-1', seen: true }),
      ],
      nextCursor: null,
    });
    vi.spyOn(messagesApi, 'get').mockImplementation(async (id) =>
      makeDetail(id, true, id === 't1' ? 'fld-trash' : 'fld-inbox-1'),
    );
    const batchSpy = vi
      .spyOn(messagesApi, 'batch')
      .mockResolvedValue({ succeeded: ['t1', 'm1', 'm2'], failed: [] });

    const router = makeRouter();
    await router.push('/inbox?accountId=acc-1');
    await router.isReady();

    const wrapper = mount(InboxView, {
      global: {
        plugins: [router],
        stubs: {
          AppShell: { template: '<div><slot /></div>' },
          Teleport: true,
        },
      },
    });
    await flushPromises();

    await wrapper.find('.desktop-batch-btn').trigger('click');
    await wrapper.find('[data-testid="batch-select-all"]').trigger('click');
    await wrapper.find('[data-testid="batch-delete"]').trigger('click');
    await flushPromises();

    expect(batchSpy).not.toHaveBeenCalled();
    const dlg = wrapper.find('[data-testid="permanent-delete-dialog"]');
    expect(dlg.exists()).toBe(true);
    expect(dlg.text()).toContain('1 封回收站中的邮件');
    expect(dlg.text()).toContain('无法恢复');
    expect(dlg.text()).toContain('其余 2 封邮件将移至回收站');

    await wrapper.find('[data-testid="permanent-delete-confirm"]').trigger('click');
    await flushPromises();
    expect(batchSpy).toHaveBeenCalledWith({
      ids: ['t1', 'm1', 'm2'],
      action: 'delete',
      targetFolderId: undefined,
    });
    const toasts = useToastStore().items.map((t) => t.message);
    expect(toasts).toContain('已永久删除 1 封邮件，其余 2 封已移至回收站');
    wrapper.unmount();
  });
});
