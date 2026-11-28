import { describe, expect, it } from 'vitest';
import { isSettingsSection, resolveSettingsRedirect, SETTINGS_SECTIONS } from '@/router';

describe('设置页 10 模块路由与旧链接兼容跳转', () => {
  it('校验 10 个合法设置模块标识', () => {
    expect(SETTINGS_SECTIONS).toEqual([
      'appearance',
      'reading',
      'translation',
      'sync',
      'notifications',
      'telegram',
      'oauth',
      'security',
      'backup',
      'about',
    ]);
    for (const s of SETTINGS_SECTIONS) {
      expect(isSettingsSection(s)).toBe(true);
    }
    expect(isSettingsSection('unknown')).toBe(false);
  });

  it('桌面端 /settings 重定向至 /settings/appearance，手机端停留在索引页', () => {
    expect(
      resolveSettingsRedirect({ path: '/settings', params: {}, query: {}, hash: '' }, false),
    ).toEqual({ path: '/settings/appearance', query: {} });

    expect(
      resolveSettingsRedirect({ path: '/settings', params: {}, query: {}, hash: '' }, true),
    ).toBeNull();
  });

  it('旧链接 /settings?provider=outlook#oauth 无论桌面或手机均跳转至 /settings/oauth', () => {
    const legacy = {
      path: '/settings',
      params: {},
      query: { provider: 'outlook' },
      hash: '#oauth',
    };
    expect(resolveSettingsRedirect(legacy, false)).toEqual({
      path: '/settings/oauth',
      query: { provider: 'outlook' },
    });
    expect(resolveSettingsRedirect(legacy, true)).toEqual({
      path: '/settings/oauth',
      query: { provider: 'outlook' },
    });
  });

  it('非法子路径自动兜底重定向', () => {
    expect(
      resolveSettingsRedirect(
        { path: '/settings/not-exist', params: { section: 'not-exist' }, query: {}, hash: '' },
        false,
      ),
    ).toEqual({ path: '/settings/appearance' });

    expect(
      resolveSettingsRedirect(
        { path: '/settings/not-exist', params: { section: 'not-exist' }, query: {}, hash: '' },
        true,
      ),
    ).toEqual({ path: '/settings' });
  });
});
