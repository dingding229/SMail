import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import {
  aiSettingsApi,
  ApiError,
  messagesApi,
  translationSettingsApi,
  type AISettings,
  type MailExtractionAI,
  type MailSummaryAI,
  type MailTranslation,
  type MessageSummary,
  type TranslationSettings,
} from '@/api/client';
import MailAIPanel from '@/components/mail/MailAIPanel.vue';
import MailListItem from '@/components/mail/MailListItem.vue';
import MailTranslationCard from '@/components/mail/MailTranslationCard.vue';
import OtpCard from '@/components/mail/OtpCard.vue';
import TranslationAISection from '@/components/settings/TranslationAISection.vue';
import { useAITranslationStore } from '@/stores/aiTranslation';
import { isSafeHttpUrl, mapAITranslateError } from '@/utils/aiTranslate';

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { template: '<div />' } },
      { path: '/compose', component: { template: '<div />' } },
      { path: '/settings/translation', component: { template: '<div />' } },
    ],
  });
}

const DEFAULT_TRANS_SETTINGS: TranslationSettings = {
  enabledEngines: ['google', 'deepl'],
  defaultEngine: 'google',
  defaultTargetLang: 'zh-CN',
  deeplKeySet: true,
  deeplTier: 'free',
  myMemoryEmail: '',
  maxChars: 8000,
  dailyMaxChars: 200000,
  timeout: 15,
};

const DEFAULT_AI_SETTINGS: AISettings = {
  enabled: true,
  baseUrl: 'https://api.openai.com/v1',
  model: 'gpt-4o-mini',
  apiKeySet: true,
  allowPrivateNetwork: false,
  timeout: 30,
};

describe('T-41 OTP v2：过期仍展示与低置信度提示', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('过期验证码仍展示并置灰，文案为可能已过期，且置信度 < 0.6 显示核对提示', () => {
    const expiredAt = new Date(Date.now() - 120_000).toISOString();
    const wrapper = mount(OtpCard, {
      props: {
        otp: {
          code: '482910',
          expiresAt: expiredAt,
          confidence: 0.52,
        },
      },
    });

    const card = wrapper.find('[data-testid="reader-otp-card"]');
    expect(card.exists()).toBe(true);
    expect(card.classes()).toContain('is-expired');
    expect(card.text()).toContain('482910');
    expect(card.text()).toContain('可能已过期');
    expect(wrapper.find('[data-testid="otp-low-confidence"]').text()).toContain(
      '识别置信度较低，请核对',
    );
    expect(wrapper.find('button').attributes('disabled')).toBeUndefined();
  });

  it('高置信度验证码不显示低置信度提示', () => {
    const futureAt = new Date(Date.now() + 300_000).toISOString();
    const wrapper = mount(OtpCard, {
      props: {
        otp: {
          code: '913572',
          expiresAt: futureAt,
          confidence: 0.92,
        },
      },
    });

    expect(wrapper.find('[data-testid="otp-low-confidence"]').exists()).toBe(false);
  });

  it('列表点击验证码徽章仅复制，不触发打开邮件', async () => {
    const item: MessageSummary = {
      id: 'msg-otp-1',
      accountId: 'acc-1',
      folderId: 'fld-1',
      subject: 'Your login code is 739104',
      from: { name: 'GitHub', address: 'noreply@github.com' },
      to: [{ address: 'me@example.com' }],
      date: new Date().toISOString(),
      snippet: 'Use 739104 to verify your login',
      flags: { seen: false, flagged: false },
      hasAttachments: false,
      otp: {
        code: '739104',
        expiresAt: new Date(Date.now() - 60_000).toISOString(),
        confidence: 0.55,
      },
    };

    const wrapper = mount(MailListItem, {
      props: {
        item,
        active: false,
        batchMode: false,
        checked: false,
        otpExtraction: true,
      },
    });

    const badge = wrapper.find('[data-testid="list-otp-badge"]');
    expect(badge.exists()).toBe(true);
    expect(badge.classes()).toContain('is-expired');
    expect(badge.text()).toContain('可能已过期');
    expect(wrapper.find('[data-testid="list-otp-low-confidence"]').exists()).toBe(true);

    await badge.trigger('click');
    expect(wrapper.emitted('open')).toBeUndefined();
  });
});

describe('T-41 翻译卡片：原文/译文切换与错误码提示', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
  });

  it('仅列出已启用引擎，支持切换显示原文/显示译文并展示 cached/truncated 标记', async () => {
    const store = useAITranslationStore();
    store.translationSettings = { ...DEFAULT_TRANS_SETTINGS };
    store.translationLoaded = true;

    const mockRes: MailTranslation = {
      subject: '测试航班更新通知',
      text: '您的航班已更新',
      engine: 'google',
      sourceLang: 'en',
      targetLang: 'zh-CN',
      cached: true,
      truncated: true,
    };
    vi.spyOn(messagesApi, 'translate').mockResolvedValue(mockRes);

    const router = createTestRouter();
    const wrapper = mount(MailTranslationCard, {
      props: { messageId: 'm-1' },
      global: { plugins: [router] },
    });
    await flushPromises();

    const engineOptions = wrapper
      .findAll('[data-testid="translation-engine-select"] option')
      .map((o) => o.attributes('value'));
    expect(engineOptions).toEqual(['google', 'deepl']);

    expect(wrapper.find('[data-testid="translation-subject"]').text()).toContain(
      '测试航班更新通知',
    );
    expect(wrapper.find('[data-testid="translation-cached-badge"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="translation-truncated-badge"]').exists()).toBe(true);

    const toggleBtn = wrapper.find('[data-testid="translation-toggle-original"]');
    expect(toggleBtn.text()).toBe('显示原文');
    await toggleBtn.trigger('click');
    expect(toggleBtn.text()).toBe('显示译文');
    expect(wrapper.find('[data-testid="translation-original-hint"]').exists()).toBe(true);

    const emittedShowOriginal = wrapper.emitted('update:showOriginal');
    expect(emittedShowOriginal?.[emittedShowOriginal.length - 1]).toEqual([true]);
  });

  it('按契约错误码展示中文错误提示', async () => {
    expect(mapAITranslateError('translation_disabled')).toContain('未启用');
    expect(mapAITranslateError('translation_quota_exceeded')).toContain('上限');
    expect(mapAITranslateError('upstream_rate_limited')).toContain('限流');
    expect(mapAITranslateError('upstream_auth_failed')).toContain('密钥');
    expect(mapAITranslateError('upstream_connection_failed')).toContain('连接');
    expect(mapAITranslateError('upstream_timeout')).toContain('超时');
    expect(mapAITranslateError('upstream_format_error')).toContain('格式');

    const store = useAITranslationStore();
    store.translationSettings = { ...DEFAULT_TRANS_SETTINGS };
    store.translationLoaded = true;
    vi.spyOn(messagesApi, 'translate').mockRejectedValue(
      new ApiError(429, 'translation_quota_exceeded', 'daily quota reached'),
    );

    const router = createTestRouter();
    const wrapper = mount(MailTranslationCard, {
      props: { messageId: 'm-2' },
      global: { plugins: [router] },
    });
    await flushPromises();

    expect(wrapper.find('[data-testid="translation-error"]').text()).toContain('上限');
  });

  it('阅读页点“显示图片”后，译文按 allowRemoteImages=true 重新获取', async () => {
    const store = useAITranslationStore();
    store.translationSettings = { ...DEFAULT_TRANS_SETTINGS };
    store.translationLoaded = true;
    const spy = vi.spyOn(messagesApi, 'translate').mockResolvedValue({
      subject: 's',
      html: '<p>译文</p>',
      engine: 'google',
      targetLang: 'zh-CN',
      cached: true,
      truncated: false,
    });

    const router = createTestRouter();
    const wrapper = mount(MailTranslationCard, {
      props: { messageId: 'm-3', allowRemoteImages: false },
      global: { plugins: [router] },
    });
    await flushPromises();
    expect(spy).toHaveBeenCalledTimes(1);
    expect(spy.mock.calls[0][1]).toMatchObject({ allowRemoteImages: false });

    await wrapper.setProps({ allowRemoteImages: true });
    await flushPromises();
    expect(spy).toHaveBeenCalledTimes(2);
    expect(spy.mock.calls[1][1]).toMatchObject({ allowRemoteImages: true });
  });
});

describe('T-41 AI 面板：纯文本安全渲染与链接协议白名单', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
  });

  it('AI 总结与要点中的 HTML 负载仅作为纯文本渲染，且非 http(s) 链接不渲染为 <a>', async () => {
    const xssPayload = '<img src=x onerror=alert(1)>';
    const mockSummary: MailSummaryAI = {
      summary: `请核对账单 ${xssPayload}`,
      keyPoints: [`要点一 ${xssPayload}`],
      model: 'gpt-4o-mini',
      cached: true,
      truncated: false,
    };
    const mockExtract: MailExtractionAI = {
      actionItems: [{ text: '完成发票确认', due: '2026-11-30' }],
      dates: [],
      amounts: [{ text: '应付金额', value: 128, currency: 'USD' }],
      links: [
        { text: '官方账单', url: 'https://example.com/invoice/1' },
        { text: '恶意脚本', url: 'javascript:alert(1)' },
        { text: '数据链接', url: 'data:text/html,<script>alert(1)</script>' },
      ],
      codes: [{ type: 'order', value: 'INV-9981' }],
      contacts: [{ name: 'Billing Team', email: 'billing@example.com' }],
      model: 'gpt-4o-mini',
      cached: true,
      truncated: false,
    };

    vi.spyOn(messagesApi, 'aiSummary').mockResolvedValue(mockSummary);
    vi.spyOn(messagesApi, 'aiExtract').mockResolvedValue(mockExtract);

    const router = createTestRouter();
    const wrapper = mount(MailAIPanel, {
      props: { messageId: 'm-ai-1', accountId: 'acc-1' },
      global: { plugins: [router] },
    });
    await flushPromises();

    // 严格纯文本：页面中不允许出现任何被注入的 <img> 标签
    expect(wrapper.findAll('img').length).toBe(0);
    expect(wrapper.find('[data-testid="ai-summary-card"]').text()).toContain(xssPayload);

    // 链接协议校验：仅 https 渲染为 <a>，javascript: 和 data: 渲染为纯文本 span
    const anchors = wrapper.findAll('[data-testid="ai-group-links"] a');
    expect(anchors.length).toBe(1);
    expect(anchors[0]?.attributes('href')).toBe('https://example.com/invoice/1');
    expect(anchors[0]?.attributes('target')).toBe('_blank');
    expect(anchors[0]?.attributes('rel')).toBe('noopener noreferrer');
    expect(wrapper.findAll('[data-testid="ai-unsafe-link"]').length).toBe(2);

    // 空分组（dates）不渲染
    expect(wrapper.find('[data-testid="ai-group-dates"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="ai-group-amounts"]').exists()).toBe(true);

    // 工具函数边界校验
    expect(isSafeHttpUrl('https://a.com')).toBe(true);
    expect(isSafeHttpUrl('http://a.com/x')).toBe(true);
    expect(isSafeHttpUrl('javascript:alert(1)')).toBe(false);
    expect(isSafeHttpUrl('data:text/html,hi')).toBe(false);
  });

  it('429 ai_busy 显示并发提示，ai_disabled 显示配置引导链接', async () => {
    vi.spyOn(messagesApi, 'aiSummary').mockRejectedValue(new ApiError(429, 'ai_busy', 'busy'));
    vi.spyOn(messagesApi, 'aiExtract').mockRejectedValue(new ApiError(429, 'ai_busy', 'busy'));

    const router = createTestRouter();
    const w1 = mount(MailAIPanel, {
      props: { messageId: 'm-busy' },
      global: { plugins: [router] },
    });
    await flushPromises();
    expect(w1.find('[data-testid="ai-error"]').text()).toContain('AI 正忙，请稍后再试');

    vi.spyOn(messagesApi, 'aiSummary').mockRejectedValue(
      new ApiError(400, 'ai_disabled', 'disabled'),
    );
    const w2 = mount(MailAIPanel, {
      props: { messageId: 'm-disabled' },
      global: { plugins: [router] },
    });
    await flushPromises();
    expect(w2.find('[data-testid="ai-error"]').text()).toContain('请先在设置中配置 AI');
    expect(w2.find('[data-testid="ai-settings-link"]').exists()).toBe(true);
  });
});

describe('T-41 设置页：密钥保留/替换/清除与 AI 测试连接', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
  });

  it('密钥保留时不传字段，替换传新值，清除传空字符串；测试连接展示延迟或错误', async () => {
    vi.spyOn(translationSettingsApi, 'get').mockResolvedValue({ ...DEFAULT_TRANS_SETTINGS });
    vi.spyOn(aiSettingsApi, 'get').mockResolvedValue({ ...DEFAULT_AI_SETTINGS });

    const updateTransSpy = vi
      .spyOn(translationSettingsApi, 'update')
      .mockImplementation(async (patch) => ({
        ...DEFAULT_TRANS_SETTINGS,
        deeplKeySet: patch.deeplKey === '' ? false : true,
      }));
    const updateAISpy = vi.spyOn(aiSettingsApi, 'update').mockImplementation(async (patch) => ({
      ...DEFAULT_AI_SETTINGS,
      apiKeySet: patch.apiKey === '' ? false : true,
    }));
    const testAISpy = vi
      .spyOn(aiSettingsApi, 'test')
      .mockResolvedValueOnce({ ok: true, model: 'gpt-4o-mini', latencyMs: 186 })
      .mockResolvedValueOnce({
        ok: false,
        model: 'gpt-4o-mini',
        latencyMs: 0,
        error: { code: 'upstream_auth_failed', message: 'invalid key' },
      });

    const wrapper = mount(TranslationAISection);
    await flushPromises();

    // 1) 保留密钥：直接保存不传 deeplKey / apiKey
    await wrapper.find('[data-testid="save-translation-btn"]').trigger('click');
    await flushPromises();
    expect(updateTransSpy).toHaveBeenCalledTimes(1);
    expect('deeplKey' in (updateTransSpy.mock.calls[0]?.[0] ?? {})).toBe(false);

    await wrapper.find('[data-testid="save-ai-btn"]').trigger('click');
    await flushPromises();
    expect(updateAISpy).toHaveBeenCalledTimes(1);
    expect('apiKey' in (updateAISpy.mock.calls[0]?.[0] ?? {})).toBe(false);

    // 2) 替换密钥
    await wrapper.find('[data-testid="ai-key-replace-btn"]').trigger('click');
    await wrapper.find('#settings-ai-apikey').setValue('sk-new-secret-key');
    await wrapper.find('[data-testid="save-ai-btn"]').trigger('click');
    await flushPromises();
    expect(updateAISpy.mock.calls[1]?.[0]?.apiKey).toBe('sk-new-secret-key');

    // 3) 清除密钥
    await wrapper.find('[data-testid="deepl-key-clear-btn"]').trigger('click');
    await wrapper.find('[data-testid="save-translation-btn"]').trigger('click');
    await flushPromises();
    expect(updateTransSpy.mock.calls[1]?.[0]?.deeplKey).toBe('');

    // 4) 测试连接成功与失败
    await wrapper.find('[data-testid="test-ai-btn"]').trigger('click');
    await flushPromises();
    expect(testAISpy).toHaveBeenCalledTimes(1);
    expect(wrapper.find('[data-testid="ai-test-result"]').text()).toContain('186 ms');

    await wrapper.find('[data-testid="test-ai-btn"]').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="ai-test-result"]').text()).toContain('鉴权失败');
  });
});
