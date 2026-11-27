import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import {
  accountsApi,
  telegramSettingsApi,
  type MessageDetail,
  type TelegramSettings,
} from '@/api/client';
import TelegramSection from '@/components/settings/TelegramSection.vue';
import TelegramMailView from '@/views/TelegramMailView.vue';

const BASE_UNBOUND_SETTINGS: TelegramSettings = {
  enabled: true,
  botTokenSet: true,
  botUsername: 'smail_notify_bot',
  proxySet: false,
  accounts: [{ accountId: 'acc-1', enabled: true }],
  webAppAvailable: false,
};

const BASE_BOUND_SETTINGS: TelegramSettings = {
  ...BASE_UNBOUND_SETTINGS,
  webAppAvailable: true,
  binding: {
    chatId: '987654321',
    title: 'Alex Telegram',
    boundAt: '2026-11-27T08:00:00Z',
  },
};

function makeTmaRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/tma/mail/:id', component: TelegramMailView, meta: { public: true, tma: true } },
    ],
  });
}

describe('T-42 Telegram 设置页', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
    vi.spyOn(accountsApi, 'list').mockResolvedValue([
      {
        id: 'acc-1',
        email: 'alex@example.com',
        label: '工作邮箱',
        authType: 'password',
        status: 'ok',
        color: '#2563eb',
      },
    ]);
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('Bot Token 支持保留（不传字段）、替换（新值）、清除（空串）以及测试连接成功与失败', async () => {
    vi.spyOn(telegramSettingsApi, 'get').mockResolvedValue({ ...BASE_UNBOUND_SETTINGS });
    const updateSpy = vi.spyOn(telegramSettingsApi, 'update').mockImplementation(async (patch) => ({
      ...BASE_UNBOUND_SETTINGS,
      botTokenSet: patch.botToken === '' ? false : true,
    }));
    const testSpy = vi
      .spyOn(telegramSettingsApi, 'test')
      .mockResolvedValueOnce({ ok: true, botUsername: 'smail_notify_bot', latencyMs: 142 })
      .mockResolvedValueOnce({
        ok: false,
        botUsername: '',
        latencyMs: 0,
        error: { code: 'telegram_auth_failed', message: 'Unauthorized' },
      });

    const wrapper = mount(TelegramSection);
    await flushPromises();

    // 未配置 HTTPS 提示可见
    expect(wrapper.find('[data-testid="tg-webapp-warning"]').exists()).toBe(true);

    // 1) 保留 Token：直接保存不提交 botToken 字段
    await wrapper.find('[data-testid="tg-save-bot-btn"]').trigger('click');
    await flushPromises();
    expect(updateSpy).toHaveBeenCalledTimes(1);
    expect('botToken' in (updateSpy.mock.calls[0]?.[0] ?? {})).toBe(false);

    // 2) 替换 Token
    await wrapper.find('[data-testid="tg-token-replace-btn"]').trigger('click');
    await wrapper.find('#settings-tg-token').setValue('123456:NEW_TOKEN_VALUE');
    await wrapper.find('[data-testid="tg-save-bot-btn"]').trigger('click');
    await flushPromises();
    expect(updateSpy.mock.calls[1]?.[0]?.botToken).toBe('123456:NEW_TOKEN_VALUE');

    // 3) 清除 Token
    await wrapper.find('[data-testid="tg-token-clear-btn"]').trigger('click');
    await wrapper.find('[data-testid="tg-save-bot-btn"]').trigger('click');
    await flushPromises();
    expect(updateSpy.mock.calls[2]?.[0]?.botToken).toBe('');

    // 4) 测试连接成功与失败
    await wrapper.find('[data-testid="tg-test-btn"]').trigger('click');
    await flushPromises();
    expect(testSpy).toHaveBeenCalledTimes(1);
    expect(wrapper.find('[data-testid="tg-test-result"]').text()).toContain('@smail_notify_bot');
    expect(wrapper.find('[data-testid="tg-test-result"]').text()).toContain('142 ms');

    await wrapper.find('[data-testid="tg-test-btn"]').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="tg-test-result"]').text()).toContain('Bot Token 无效');
  });

  it('生成绑定码显示倒计时，轮询检测到绑定成功后自动切换为已绑定状态', async () => {
    vi.useFakeTimers();
    const getSpy = vi
      .spyOn(telegramSettingsApi, 'get')
      .mockResolvedValueOnce({ ...BASE_UNBOUND_SETTINGS })
      .mockResolvedValueOnce({ ...BASE_BOUND_SETTINGS });
    vi.spyOn(telegramSettingsApi, 'createBindCode').mockResolvedValue({
      code: 'ABCDEF1234567890ABCDEF12',
      deepLink: 'https://t.me/smail_notify_bot?start=ABCDEF1234567890ABCDEF12',
      expiresAt: new Date(Date.now() + 600_000).toISOString(),
    });

    const wrapper = mount(TelegramSection);
    await flushPromises();

    await wrapper.find('[data-testid="tg-bind-code-btn"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-testid="tg-bind-code-value"]').text()).toContain(
      'ABCDEF1234567890ABCDEF12',
    );
    expect(wrapper.find('[data-testid="tg-bind-countdown"]').text()).toContain('后过期');
    expect(wrapper.find('[data-testid="tg-deeplink-btn"]').attributes('href')).toBe(
      'https://t.me/smail_notify_bot?start=ABCDEF1234567890ABCDEF12',
    );

    // 推进 3 秒触发轮询
    await vi.advanceTimersByTimeAsync(3100);
    await flushPromises();

    expect(getSpy).toHaveBeenCalledTimes(2);
    expect(wrapper.find('[data-testid="tg-binding-card"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="tg-binding-card"]').text()).toContain('Alex Telegram');
    wrapper.unmount();
  });

  it('已绑定态点击解绑弹出二次确认，确认后调用解绑接口并切回未绑定态', async () => {
    vi.spyOn(telegramSettingsApi, 'get')
      .mockResolvedValueOnce({ ...BASE_BOUND_SETTINGS })
      .mockResolvedValueOnce({ ...BASE_UNBOUND_SETTINGS });
    const unbindSpy = vi.spyOn(telegramSettingsApi, 'unbind').mockResolvedValue(undefined);

    const wrapper = mount(TelegramSection, {
      global: {
        stubs: { Teleport: true },
      },
    });
    await flushPromises();

    expect(wrapper.find('[data-testid="tg-binding-card"]').exists()).toBe(true);
    await wrapper.find('[data-testid="tg-unbind-btn"]').trigger('click');
    await flushPromises();

    // 弹窗打开前不应触发 unbind
    expect(unbindSpy).not.toHaveBeenCalled();
    expect(wrapper.find('[data-testid="tg-unbind-confirm-dialog"]').exists()).toBe(true);

    await wrapper.find('[data-testid="tg-unbind-confirm-btn"]').trigger('click');
    await flushPromises();

    expect(unbindSpy).toHaveBeenCalledTimes(1);
    expect(wrapper.find('[data-testid="tg-unbound-box"]').exists()).toBe(true);
  });
});

describe('T-42 TMA 查看邮件页', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
    delete window.Telegram;
  });

  afterEach(() => {
    delete window.Telegram;
  });

  it('无 initData 时显示中文提示且不发起换票据请求', async () => {
    window.Telegram = {
      WebApp: {
        initData: '',
        colorScheme: 'light',
        themeParams: {},
        ready: vi.fn(),
        expand: vi.fn(),
      },
    };
    const fetchSpy = vi.spyOn(globalThis, 'fetch');

    const router = makeTmaRouter();
    await router.push('/tma/mail/msg-1');
    await router.isReady();

    const wrapper = mount(TelegramMailView, { global: { plugins: [router] } });
    await flushPromises();

    expect(fetchSpy).not.toHaveBeenCalled();
    expect(wrapper.find('[data-testid="tma-error"]').text()).toContain('Telegram');
  });

  it('换票据成功后渲染邮件，且翻译与 AI 总结均走票据接口', async () => {
    const readyFn = vi.fn();
    const expandFn = vi.fn();
    window.Telegram = {
      WebApp: {
        initData: 'user=%7B%22id%22%3A123%7D&hash=abc',
        colorScheme: 'dark',
        themeParams: {
          bg_color: '#18222d',
          text_color: '#f5f5f5',
          button_color: '#2ea6ff',
        },
        ready: readyFn,
        expand: expandFn,
      },
    };

    const mockDetail: MessageDetail = {
      id: 'msg-42',
      accountId: 'acc-1',
      folderId: 'fld-1',
      subject: 'Invoice #2026-42',
      from: { name: 'Cloudflare', address: 'billing@cloudflare.com' },
      to: [{ name: 'Alex', address: 'alex@example.com' }],
      date: '2026-11-27T09:00:00Z',
      flags: { seen: true, flagged: false },
      text: 'Hello Alex, please review invoice #2026-42.',
      html: '',
      hasRemoteImages: false,
      otp: {
        code: '551920',
        expiresAt: new Date(Date.now() + 300_000).toISOString(),
        confidence: 0.95,
      },
      attachments: [
        {
          id: 'att-1',
          filename: 'invoice.pdf',
          contentType: 'application/pdf',
          size: 4096,
          downloadUrl: '/api/v1/telegram/webapp/attachments/signed-1',
        },
      ],
    };

    const requestedUrls: string[] = [];
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedUrls.push(url);
      if (url === '/api/v1/telegram/webapp/session') {
        return new Response(
          JSON.stringify({ ticket: 'tkt-xyz', expiresAt: '2026-11-27T09:15:00Z' }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url.startsWith('/api/v1/telegram/webapp/messages/msg-42?ticket=tkt-xyz')) {
        return new Response(JSON.stringify(mockDetail), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      if (url === '/api/v1/telegram/webapp/messages/msg-42/translate?ticket=tkt-xyz') {
        return new Response(
          JSON.stringify({
            subject: '账单 #2026-42',
            text: '你好 Alex，请核对账单。',
            engine: 'google',
            targetLang: 'zh-CN',
            cached: false,
            truncated: false,
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/telegram/webapp/messages/msg-42/ai/summary?ticket=tkt-xyz') {
        return new Response(
          JSON.stringify({
            summary: '这是一封账单通知邮件。',
            keyPoints: ['账单编号 #2026-42'],
            model: 'gpt-4o-mini',
            cached: true,
            truncated: false,
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({ code: 'not_found', message: 'not found' }), {
        status: 404,
      });
    });

    const router = makeTmaRouter();
    await router.push('/tma/mail/msg-42');
    await router.isReady();

    const wrapper = mount(TelegramMailView, { global: { plugins: [router] } });
    await flushPromises();

    expect(readyFn).toHaveBeenCalledTimes(1);
    expect(expandFn).toHaveBeenCalledTimes(1);
    expect(wrapper.find('[data-testid="tma-mail-view"]').attributes('data-theme')).toBe('dark');
    expect(wrapper.find('[data-testid="tma-subject"]').text()).toBe('Invoice #2026-42');
    expect(wrapper.find('[data-testid="reader-otp-card"]').text()).toContain('551920');
    expect(wrapper.find('[data-testid="tma-attach-download"]').attributes('href')).toBe(
      '/api/v1/telegram/webapp/attachments/signed-1',
    );

    // 点击翻译与 AI 总结，断言均走 /api/v1/telegram/webapp/messages/msg-42/...?ticket=tkt-xyz
    await wrapper.find('[data-testid="tma-translate-btn"]').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="translation-subject"]').text()).toContain('账单 #2026-42');

    await wrapper.find('[data-testid="tma-ai-btn"]').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="ai-summary-card"]').text()).toContain('账单通知邮件');

    expect(requestedUrls).toContain('/api/v1/telegram/webapp/session');
    expect(requestedUrls).toContain('/api/v1/telegram/webapp/messages/msg-42?ticket=tkt-xyz');
    expect(requestedUrls).toContain(
      '/api/v1/telegram/webapp/messages/msg-42/translate?ticket=tkt-xyz',
    );
    expect(requestedUrls).toContain(
      '/api/v1/telegram/webapp/messages/msg-42/ai/summary?ticket=tkt-xyz',
    );
    // 绝不调用主站设置接口
    expect(requestedUrls.some((u) => u.startsWith('/api/v1/settings'))).toBe(false);
  });

  it('票据过期返回 telegram_ticket_invalid 时展示中文过期提示', async () => {
    window.Telegram = {
      WebApp: {
        initData: 'user=1&hash=abc',
        colorScheme: 'light',
        themeParams: {},
        ready: vi.fn(),
        expand: vi.fn(),
      },
    };

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/v1/telegram/webapp/session') {
        return new Response(
          JSON.stringify({ ticket: 'tkt-old', expiresAt: '2026-11-27T09:15:00Z' }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response(
        JSON.stringify({ code: 'telegram_ticket_invalid', message: 'ticket expired' }),
        { status: 403, headers: { 'Content-Type': 'application/json' } },
      );
    });

    const router = makeTmaRouter();
    await router.push('/tma/mail/msg-expired');
    await router.isReady();

    const wrapper = mount(TelegramMailView, { global: { plugins: [router] } });
    await flushPromises();

    expect(wrapper.find('[data-testid="tma-error"]').text()).toContain(
      '链接已过期，请回到 Telegram 重新打开',
    );
  });
});
