import { createPinia, setActivePinia } from 'pinia';
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils';
import { createMemoryHistory, createRouter } from 'vue-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { messagesApi, type MessageDetail, type MessageSummary } from '@/api/client';
import MailReader from '@/components/mail/MailReader.vue';
import { useAccountsStore } from '@/stores/accounts';
import { useMessagesStore } from '@/stores/messages';

enableAutoUnmount(afterEach);

function makeSummary(id: string, subject: string): MessageSummary {
  return {
    id,
    accountId: 'acc-1',
    folderId: 'f-inbox',
    subject,
    from: { name: `发件人-${id}`, address: `${id}@test.local` },
    to: [{ name: 'Alice', address: 'alice@test.local' }],
    date: '2026-11-26T08:00:00Z',
    snippet: `摘要-${id}`,
    flags: { seen: true, flagged: false, answered: false, draft: false },
    hasAttachments: false,
  };
}

function makeDetail(id: string, subject: string, text: string): MessageDetail {
  return {
    ...makeSummary(id, subject),
    html: '',
    text,
    attachments: [],
    hasRemoteImages: false,
  };
}

describe('MailReader 切换即时响应、过期丢弃与预取缓存（T-38）', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  async function mountReader(initialId: string) {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/inbox', component: { template: '<div />' } }],
    });
    await router.push('/inbox');
    await router.isReady();

    const accountsStore = useAccountsStore();
    accountsStore.items = [
      {
        id: 'acc-1',
        email: 'alice@test.local',
        label: '工作邮箱',
        color: '#2563EB',
        authType: 'password',
        status: 'ok',
      },
    ];

    const messagesStore = useMessagesStore();
    messagesStore.items = [
      makeSummary('m1', '第一封邮件'),
      makeSummary('m2', '第二封邮件'),
      makeSummary('m3', '第三封邮件'),
    ];

    const wrapper = mount(MailReader, {
      props: { messageId: initialId },
      global: { plugins: [router] },
    });
    return { wrapper, messagesStore };
  }

  it('切换邮件时立即用列表摘要渲染头部，正文区展示骨架屏，不残留上一封正文', async () => {
    let resolveM2: ((v: MessageDetail) => void) | null = null;
    vi.spyOn(messagesApi, 'get').mockImplementation((id) => {
      if (id === 'm1') {
        return Promise.resolve(makeDetail('m1', '第一封邮件', '第一封正文内容'));
      }
      return new Promise<MessageDetail>((resolve) => {
        resolveM2 = resolve;
      });
    });

    const { wrapper } = await mountReader('m1');
    await flushPromises();
    expect(wrapper.text()).toContain('第一封正文内容');

    // 切换到 m2：请求尚未返回前，立即显示 m2 头部 + 骨架屏，不再显示 m1 正文
    await wrapper.setProps({ messageId: 'm2' });
    expect(wrapper.find('[data-testid="reader-header"]').text()).toContain('第二封邮件');
    expect(wrapper.find('[data-testid="reader-body-skeleton"]').exists()).toBe(true);
    expect(wrapper.text()).not.toContain('第一封正文内容');

    resolveM2!(makeDetail('m2', '第二封邮件', '第二封正文内容'));
    await flushPromises();
    expect(wrapper.find('[data-testid="reader-body-skeleton"]').exists()).toBe(false);
    expect(wrapper.text()).toContain('第二封正文内容');

    wrapper.unmount();
  });

  it('快速连续切换时，后返回的旧请求响应会被丢弃而不覆盖新邮件', async () => {
    const resolvers: Record<string, (v: MessageDetail) => void> = {};
    vi.spyOn(messagesApi, 'get').mockImplementation(
      (id) =>
        new Promise<MessageDetail>((resolve) => {
          resolvers[id] = resolve;
        }),
    );

    const { wrapper } = await mountReader('m1');
    await wrapper.setProps({ messageId: 'm2' });
    await wrapper.setProps({ messageId: 'm3' });

    // m3 先返回
    resolvers.m3?.(makeDetail('m3', '第三封邮件', '最新第三封正文'));
    await flushPromises();
    expect(wrapper.text()).toContain('最新第三封正文');

    // 过期的 m1 / m2 后返回，必须被丢弃
    resolvers.m1?.(makeDetail('m1', '第一封邮件', '过期第一封正文'));
    resolvers.m2?.(makeDetail('m2', '第二封邮件', '过期第二封正文'));
    await flushPromises();

    expect(wrapper.find('[data-testid="reader-header"]').text()).toContain('第三封邮件');
    expect(wrapper.text()).toContain('最新第三封正文');
    expect(wrapper.text()).not.toContain('过期第一封正文');
    expect(wrapper.text()).not.toContain('过期第二封正文');

    wrapper.unmount();
  });

  it('预取命中 LRU 缓存后切换到相邻邮件不再发请求', async () => {
    const getSpy = vi
      .spyOn(messagesApi, 'get')
      .mockImplementation((id) => Promise.resolve(makeDetail(id, `主题-${id}`, `正文-${id}`)));

    const { wrapper, messagesStore } = await mountReader('m1');
    await flushPromises();

    // 模拟预取已将 m2 写入缓存
    messagesStore.setCachedDetail(makeDetail('m2', '第二封邮件', '预取缓存正文'), false);
    const callsBeforeSwitch = getSpy.mock.calls.filter(([id]) => id === 'm2').length;

    await wrapper.setProps({ messageId: 'm2' });
    await flushPromises();

    expect(wrapper.text()).toContain('预取缓存正文');
    const callsAfterSwitch = getSpy.mock.calls.filter(([id]) => id === 'm2').length;
    expect(callsAfterSwitch).toBe(callsBeforeSwitch);

    wrapper.unmount();
  });

  it('阅读器卸载后取消已排队的相邻正文预取', async () => {
    let queued: IdleRequestCallback | undefined;
    vi.stubGlobal('requestIdleCallback', (callback: IdleRequestCallback) => {
      queued = callback;
      return 42;
    });
    const cancel = vi.fn();
    vi.stubGlobal('cancelIdleCallback', cancel);
    const get = vi
      .spyOn(messagesApi, 'get')
      .mockImplementation(async (id) => makeDetail(id, `主题-${id}`, `正文-${id}`));
    const { wrapper } = await mountReader('m1');
    await flushPromises();
    expect(queued).toBeDefined();
    wrapper.unmount();
    expect(cancel).toHaveBeenCalledWith(42);
    queued?.({ didTimeout: true, timeRemaining: () => 0 });
    expect(get.mock.calls.map(([id]) => id)).toEqual(['m1']);
  });
});
