import { createPinia, setActivePinia } from 'pinia';
import { mount } from '@vue/test-utils';
import { createMemoryHistory, createRouter } from 'vue-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { oauthApi, providersApi } from '@/api/client';
import AccountWizardDialog from '@/components/accounts/AccountWizardDialog.vue';

describe('AccountWizardDialog OAuth 未配置时“去设置”跳转', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  afterEach(() => {
    vi.restoreAllMocks();
    document.body.innerHTML = '';
  });

  it('识别 Outlook 且未配置 OAuth 时显示“去设置”，点击后关闭向导并跳转到设置页', async () => {
    vi.spyOn(oauthApi, 'getConfig').mockResolvedValue({ gmail: false, outlook: false });
    vi.spyOn(providersApi, 'detect').mockResolvedValue({
      provider: {
        id: 'outlook',
        name: 'Outlook / Microsoft 365',
        authTypes: ['oauth2'],
        oauthProvider: 'outlook',
      },
      imap: { host: 'outlook.office365.com', port: 993, security: 'tls', skipTlsVerify: false },
      smtp: { host: 'smtp.office365.com', port: 587, security: 'starttls', skipTlsVerify: false },
    });

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/accounts', component: { template: '<div />' } },
        { path: '/settings', component: { template: '<div />' } },
        { path: '/settings/:section', component: { template: '<div />' } },
      ],
    });
    await router.push('/accounts');
    await router.isReady();
    const pushSpy = vi.spyOn(router, 'push');

    const wrapper = mount(AccountWizardDialog, {
      props: { open: true },
      global: { plugins: [router] },
      attachTo: document.body,
    });

    const emailInput = document.body.querySelector('#wizard-email') as HTMLInputElement;
    expect(emailInput).not.toBeNull();
    emailInput.value = 'alice@outlook.com';
    emailInput.dispatchEvent(new Event('input'));

    const detectBtn = Array.from(document.body.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('识别服务商'),
    );
    detectBtn?.click();
    await new Promise((r) => setTimeout(r, 20));
    await wrapper.vm.$nextTick();

    const gotoBtn = document.body.querySelector(
      '[data-testid="goto-oauth-settings-outlook"]',
    ) as HTMLButtonElement | null;
    expect(gotoBtn).not.toBeNull();
    gotoBtn?.click();
    await wrapper.vm.$nextTick();

    expect(wrapper.emitted('close')).toBeTruthy();
    expect(pushSpy).toHaveBeenCalledWith({
      path: '/settings/oauth',
      query: { provider: 'outlook' },
    });

    wrapper.unmount();
  });
});
