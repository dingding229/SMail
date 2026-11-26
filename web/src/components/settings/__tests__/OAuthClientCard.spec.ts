import { createPinia, setActivePinia } from 'pinia';
import { mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it } from 'vitest';
import type { OAuthClient } from '@/api/client';
import OAuthClientCard from '@/components/settings/OAuthClientCard.vue';

describe('OAuthClientCard 三种状态渲染与保存校验', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('未配置状态（source=none）：显示“未配置”且首次保存需填 Secret', async () => {
    const client: OAuthClient = {
      provider: 'outlook',
      source: 'none',
      configured: false,
      clientId: '',
      hasSecret: false,
      tenant: 'common',
      redirectUri: 'https://mail.example.com/api/v1/oauth/outlook/callback',
    };
    const wrapper = mount(OAuthClientCard, { props: { client } });

    expect(wrapper.get('[data-testid="oauth-status-outlook"]').text()).toBe('未配置');
    expect(wrapper.find('[data-testid="oauth-delete-outlook"]').exists()).toBe(false);

    await wrapper.get('#oauth-outlook-client-id').setValue('ms-client-123');
    await wrapper.get('form').trigger('submit');
    // 未填 Secret 拦截提交
    expect(wrapper.emitted('save')).toBeFalsy();
    expect(wrapper.text()).toContain('首次保存必须填写 Client Secret');

    await wrapper.get('#oauth-outlook-client-secret').setValue('ms-secret-xyz');
    await wrapper.get('form').trigger('submit');
    expect(wrapper.emitted('save')?.[0]).toEqual([
      'outlook',
      { clientId: 'ms-client-123', clientSecret: 'ms-secret-xyz', tenant: 'common' },
    ]);
  });

  it('已配置（来自设置页）：Secret 留空时请求体不带 clientSecret', async () => {
    const client: OAuthClient = {
      provider: 'gmail',
      source: 'settings',
      configured: true,
      clientId: 'google-client-old',
      hasSecret: true,
      redirectUri: 'https://mail.example.com/api/v1/oauth/gmail/callback',
    };
    const wrapper = mount(OAuthClientCard, { props: { client } });

    expect(wrapper.get('[data-testid="oauth-status-gmail"]').text()).toBe('已配置（来自设置页）');
    expect(wrapper.find('[data-testid="oauth-delete-gmail"]').exists()).toBe(true);

    await wrapper.get('#oauth-gmail-client-id').setValue('google-client-new');
    // clientSecret 留空
    await wrapper.get('form').trigger('submit');
    const emitted = wrapper.emitted('save')?.[0];
    expect(emitted).toEqual(['gmail', { clientId: 'google-client-new' }]);
    expect('clientSecret' in (emitted?.[1] as unknown as Record<string, unknown>)).toBe(false);
  });

  it('已配置（来自环境变量 source=env）：只读显示 Client ID 且无任何可编辑控件', () => {
    const client: OAuthClient = {
      provider: 'gmail',
      source: 'env',
      configured: true,
      clientId: 'env-google-id',
      hasSecret: true,
      redirectUri: 'https://mail.example.com/api/v1/oauth/gmail/callback',
    };
    const wrapper = mount(OAuthClientCard, { props: { client } });

    expect(wrapper.get('[data-testid="oauth-status-gmail"]').text()).toBe('已配置（来自环境变量）');
    expect(wrapper.get('[data-testid="oauth-env-readonly"]').text()).toContain('env-google-id');
    expect(wrapper.find('form').exists()).toBe(false);
    expect(wrapper.findAll('input, select, textarea')).toHaveLength(0);
    expect(wrapper.find('[data-testid="oauth-save-gmail"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="oauth-delete-gmail"]').exists()).toBe(false);
  });
});
