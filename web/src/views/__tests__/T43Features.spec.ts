import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import {
  ApiError,
  aboutApi,
  accountsApi,
  authApi,
  backupsApi,
  backupSettingsApi,
  buildRestoreFormData,
  profileApi,
  setCsrfToken,
} from '@/api/client';
import AboutSection from '@/components/settings/AboutSection.vue';
import BackupSection from '@/components/settings/BackupSection.vue';
import ProfileSection from '@/components/settings/ProfileSection.vue';
import { useAboutStore } from '@/stores/about';
import { useAuthStore } from '@/stores/auth';
import ForgotPasswordView from '@/views/ForgotPasswordView.vue';
import LoginView from '@/views/LoginView.vue';
import SettingsView from '@/views/SettingsView.vue';
import SetupView from '@/views/SetupView.vue';

function makeAuthRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/setup', component: SetupView },
      { path: '/login', component: LoginView },
      { path: '/forgot-password', component: ForgotPasswordView },
      { path: '/inbox', component: { template: '<div>inbox</div>' } },
      { path: '/settings/:section', component: SettingsView },
    ],
  });
}

describe('T-43 初始化页 /setup', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
  });

  it('校验必填字段与格式，并通过时提交 installKey/username/password/email', async () => {
    const auth = useAuthStore();
    const setupSpy = vi.spyOn(auth, 'setup').mockResolvedValue(undefined);
    const router = makeAuthRouter();
    await router.push('/setup');
    await router.isReady();

    const wrapper = mount(SetupView, { global: { plugins: [router] } });

    // 空提交被拦截
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(setupSpy).not.toHaveBeenCalled();

    // 填写合法字段后提交
    await wrapper.find('#setup-install-key').setValue('INSTALL-KEY-2026');
    await wrapper.find('#setup-username').setValue('alex_admin');
    await wrapper.find('#setup-password').setValue('StrongPass123!');
    await wrapper.find('#setup-confirm').setValue('StrongPass123!');
    await wrapper.find('#setup-email').setValue('alex@example.com');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(setupSpy).toHaveBeenCalledWith({
      installKey: 'INSTALL-KEY-2026',
      username: 'alex_admin',
      password: 'StrongPass123!',
      email: 'alex@example.com',
    });
  });
});

describe('T-43 登录页 /login 与找回密码 /forgot-password', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('登录页提交 username 与 password，并展示忘记密码入口', async () => {
    const auth = useAuthStore();
    const loginSpy = vi.spyOn(auth, 'login').mockResolvedValue(undefined);
    const router = makeAuthRouter();
    await router.push('/login');
    await router.isReady();

    const wrapper = mount(LoginView, { global: { plugins: [router] } });
    expect(wrapper.find('[data-testid="forgot-password-link"]').attributes('href')).toBe(
      '/forgot-password',
    );

    await wrapper.find('#login-username').setValue('admin');
    await wrapper.find('#login-password').setValue('MySecret123');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(loginSpy).toHaveBeenCalledWith('admin', 'MySecret123', undefined);
  });

  it('找回密码：请求后总显示统一提示、60 秒冷却、确认成功跳转登录页', async () => {
    vi.useFakeTimers();
    const reqSpy = vi.spyOn(authApi, 'requestPasswordReset').mockResolvedValue(undefined);
    const confirmSpy = vi.spyOn(authApi, 'confirmPasswordReset').mockResolvedValue(undefined);
    const router = makeAuthRouter();
    await router.push('/forgot-password');
    await router.isReady();
    const replaceSpy = vi.spyOn(router, 'replace');

    const wrapper = mount(ForgotPasswordView, { global: { plugins: [router] } });
    await wrapper.find('#reset-identity').setValue('alex@example.com');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(reqSpy).toHaveBeenCalledWith({ email: 'alex@example.com' });
    expect(wrapper.find('[data-testid="reset-unified-notice"]').text()).toContain(
      '如果信息匹配且已配置发信邮箱，验证码已发送到注册邮箱，10 分钟内有效',
    );

    // 60s 冷却按钮禁用并递减
    const resendBtn = wrapper.find('[data-testid="reset-resend-btn"]');
    expect(resendBtn.attributes('disabled')).toBeDefined();
    expect(resendBtn.text()).toContain('60s');
    vi.advanceTimersByTime(3000);
    await flushPromises();
    expect(resendBtn.text()).toContain('57s');

    // 提交第 2 步确认重置
    await wrapper.find('#reset-code').setValue('123456');
    await wrapper.find('#reset-new-password').setValue('NewStrongPass123');
    await wrapper.find('#reset-confirm-password').setValue('NewStrongPass123');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(confirmSpy).toHaveBeenCalledWith({
      email: 'alex@example.com',
      code: '123456',
      newPassword: 'NewStrongPass123',
    });
    expect(replaceSpy).toHaveBeenCalledWith('/login');
  });
});

describe('T-43 账户资料设置', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
    vi.spyOn(accountsApi, 'list').mockResolvedValue([]);
  });

  it('resetAvailable=false 显示醒目提示，保存时弹窗要求当前密码', async () => {
    vi.spyOn(profileApi, 'get').mockResolvedValue({
      username: 'admin',
      email: '',
      resetAvailable: false,
    });
    const updateSpy = vi
      .spyOn(profileApi, 'update')
      .mockRejectedValueOnce(new ApiError(403, 'current_password_invalid', '当前密码错误'))
      .mockResolvedValue({
        username: 'alex',
        email: 'alex@example.com',
        notifyAccountId: '',
        resetAvailable: true,
      });

    const wrapper = mount(ProfileSection, {
      global: { stubs: { Teleport: true } },
    });
    await flushPromises();

    expect(wrapper.find('[data-testid="profile-reset-unavailable"]').text()).toContain(
      '邮件找回密码当前不可用',
    );

    await wrapper.find('#profile-username').setValue('alex');
    await wrapper.find('#profile-email').setValue('alex@example.com');
    await wrapper.find('[data-testid="profile-save-btn"]').trigger('click');
    await flushPromises();

    expect(updateSpy).not.toHaveBeenCalled();
    expect(wrapper.find('[data-testid="profile-password-dialog"]').exists()).toBe(true);

    await wrapper.find('#profile-current-password').setValue('WrongCurrentPassword');
    await wrapper.find('[data-testid="profile-password-dialog"] form').trigger('submit');
    await flushPromises();
    expect(wrapper.find('[data-testid="profile-password-dialog"] [role="alert"]').text()).toBe(
      '当前密码错误',
    );
    expect(wrapper.get<HTMLInputElement>('#profile-current-password').element.value).toBe(
      'WrongCurrentPassword',
    );
    expect(wrapper.get<HTMLInputElement>('#profile-username').element.value).toBe('alex');
    expect(wrapper.get<HTMLInputElement>('#profile-email').element.value).toBe('alex@example.com');

    await wrapper.find('#profile-current-password').setValue('CurrentPass123');
    await wrapper.find('[data-testid="profile-password-dialog"] form').trigger('submit');
    await flushPromises();

    expect(updateSpy).toHaveBeenCalledWith({
      username: 'alex',
      email: 'alex@example.com',
      notifyAccountId: '',
      currentPassword: 'CurrentPass123',
    });
  });
});

describe('T-43 备份设置与恢复流程', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
    setCsrfToken('csrf-test-token');
  });

  afterEach(() => {
    vi.useRealTimers();
    setCsrfToken(null);
  });

  it('设置备份口令时在当前密码字段显示 403，保留填写内容并允许重试', async () => {
    const settings = {
      passphraseSet: false,
      schedule: { enabled: false, interval: 'daily' as const, time: '03:00', keep: 7 },
    };
    vi.spyOn(backupSettingsApi, 'get').mockResolvedValue(settings);
    vi.spyOn(backupsApi, 'list').mockResolvedValue([]);
    const update = vi
      .spyOn(backupSettingsApi, 'update')
      .mockRejectedValueOnce(new ApiError(403, 'current_password_invalid', '当前密码错误'))
      .mockResolvedValueOnce({ ...settings, passphraseSet: true });
    const router = makeAuthRouter();
    await router.push('/settings/backup');
    await router.isReady();
    const wrapper = mount(BackupSection, {
      global: { plugins: [router], stubs: { Teleport: true } },
    });
    await flushPromises();
    const form = wrapper.get('[data-testid="backup-passphrase-form"]');
    const value = 'synthetic-long-passphrase';
    await form.get('#backup-passphrase').setValue(value);
    await form.get('#backup-passphrase-confirm').setValue(value);
    await form.get('#backup-passphrase-pwd').setValue('WrongCurrentPassword');
    await form.trigger('submit');
    await flushPromises();

    expect(form.get('[role="alert"]').text()).toBe('当前密码错误');
    expect(form.get<HTMLInputElement>('#backup-passphrase').element.value).toBe(value);
    expect(form.get<HTMLInputElement>('#backup-passphrase-confirm').element.value).toBe(value);
    expect(form.get<HTMLInputElement>('#backup-passphrase-pwd').element.value).toBe(
      'WrongCurrentPassword',
    );
    expect(router.currentRoute.value.path).toBe('/settings/backup');
    await form.get('#backup-passphrase-pwd').setValue('CurrentPass123');
    await form.trigger('submit');
    await flushPromises();
    expect(update).toHaveBeenLastCalledWith({
      passphrase: value,
      currentPassword: 'CurrentPass123',
    });
    expect(wrapper.find('[data-testid="backup-passphrase-status"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it('未设口令时禁用立即备份；下载携带 X-CSRF-Token 头；恢复 multipart 字段顺序为 file 最后并在 202 后进入重启状态', async () => {
    // 1) multipart 字段顺序校验
    const sampleFile = new File(['encrypted-bytes'], 'demo.smailbak', {
      type: 'application/octet-stream',
    });
    const form = buildRestoreFormData({
      currentPassword: 'pwd',
      passphrase: 'passphrase-12-chars',
      file: sampleFile,
    });
    const keys = Array.from(form.keys());
    expect(keys).toEqual(['currentPassword', 'passphrase', 'file']);

    // 2) 下载携带 X-CSRF-Token 头
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValue(new Response(new Blob(['bak']), { status: 200 }));
    await backupsApi.download('smail-2026.smailbak');
    expect(fetchSpy).toHaveBeenCalledWith(
      '/api/v1/backups/smail-2026.smailbak/download',
      expect.objectContaining({
        method: 'GET',
        credentials: 'include',
        headers: { 'X-CSRF-Token': 'csrf-test-token' },
      }),
    );

    // 3) 未设口令时禁用立即备份
    vi.spyOn(backupSettingsApi, 'get').mockResolvedValueOnce({
      passphraseSet: false,
      schedule: { enabled: false, interval: 'daily', time: '03:00', keep: 7 },
    });
    vi.spyOn(backupsApi, 'list').mockResolvedValueOnce([]);
    const router = makeAuthRouter();
    await router.push('/settings/backup');
    await router.isReady();

    const wUnset = mount(BackupSection, {
      global: { plugins: [router], stubs: { Teleport: true } },
    });
    await flushPromises();
    expect(wUnset.find('[data-testid="backup-now-btn"]').attributes('disabled')).toBeDefined();

    // 4) 恢复返回 202 后进入重启等待状态
    vi.spyOn(backupSettingsApi, 'get').mockResolvedValueOnce({
      passphraseSet: true,
      schedule: { enabled: true, interval: 'daily', time: '03:00', keep: 7 },
    });
    vi.spyOn(backupsApi, 'list').mockResolvedValueOnce([]);
    const restoreSpy = vi
      .spyOn(backupsApi, 'restore')
      .mockRejectedValueOnce(new ApiError(403, 'current_password_invalid', '当前密码错误'))
      .mockResolvedValueOnce({
        restartRequired: true,
        preRestoreBackup: {
          name: 'pre-restore-1.smailbak',
          size: 1024,
          createdAt: '2026-11-28T01:00:00Z',
          source: 'pre-restore',
        },
      });

    const wRestore = mount(BackupSection, {
      global: { plugins: [router], stubs: { Teleport: true } },
    });
    await flushPromises();

    // 注入文件与密码并确认恢复
    const fileInput = wRestore.find('#backup-restore-file').element as HTMLInputElement;
    Object.defineProperty(fileInput, 'files', { value: [sampleFile] });
    await wRestore.find('#backup-restore-file').trigger('change');
    await wRestore.find('#backup-restore-passphrase').setValue('passphrase-12-chars');
    await wRestore.find('#backup-restore-password').setValue('WrongCurrentPassword');
    await wRestore.find('[data-testid="backup-restore-btn"]').trigger('click');
    await flushPromises();
    const dialog = () => wRestore.get('[data-testid="backup-restore-confirm-dialog"]');
    await dialog().trigger('submit');
    await flushPromises();

    expect(restoreSpy).toHaveBeenCalledTimes(1);
    expect(dialog().get('[role="alert"]').text()).toBe('当前密码错误');
    expect(dialog().text()).toContain('demo.smailbak');
    expect(wRestore.find('[data-testid="backup-restarting"]').exists()).toBe(false);
    expect(router.currentRoute.value.path).toBe('/settings/backup');
    const retry = dialog().get<HTMLInputElement>('#backup-restore-retry-password');
    expect(retry.element.value).toBe('WrongCurrentPassword');
    expect(wRestore.get<HTMLInputElement>('#backup-restore-passphrase').element.value).toBe(
      'passphrase-12-chars',
    );
    await retry.setValue('CurrentPass123');
    await dialog().trigger('submit');
    await flushPromises();
    expect(restoreSpy.mock.calls[1]?.[0]).toEqual({
      file: sampleFile,
      passphrase: 'passphrase-12-chars',
      currentPassword: 'CurrentPass123',
    });

    expect(wRestore.find('[data-testid="backup-restarting"]').exists()).toBe(true);
    expect(wRestore.find('[data-testid="backup-restarting"]').text()).toContain('正在重启');
    wRestore.unmount();
  });
});

describe('T-43 关于与更新日志', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
  });

  it('纯文本渲染更新日志（无 v-html），有新版本时展示提示与侧栏红点', async () => {
    const xss = '<img src=x onerror=alert(1)>';
    vi.spyOn(aboutApi, 'get').mockResolvedValue({
      version: 'v1.2.0',
      commit: 'abcdef1234567890',
      builtAt: '2026-11-28T01:00:00Z',
      changelog: [
        {
          version: 'v1.2.0',
          date: '2026-11-28',
          sections: [{ title: '新增', items: [`支持加密备份 ${xss}`] }],
        },
        {
          version: 'v1.1.0',
          date: '2026-11-20',
          sections: [{ title: '优化', items: ['提升阅读页加载速度'] }],
        },
      ],
    });
    vi.spyOn(aboutApi, 'getSettings').mockResolvedValue({ updateCheck: true });
    vi.spyOn(aboutApi, 'checkUpdate').mockResolvedValue({
      checkedAt: '2026-11-28T01:05:00Z',
      latestVersion: 'v1.3.0',
      releaseUrl: 'https://github.com/smail-app/smail/releases/tag/v1.3.0',
      notes: `新版本说明 ${xss}`,
      updateAvailable: true,
    });

    const wrapper = mount(AboutSection);
    await flushPromises();

    // 无注入 img 标签，纯文本渲染
    expect(wrapper.findAll('img').length).toBe(0);
    expect(wrapper.find('[data-testid="about-changelog"]').text()).toContain(xss);
    expect(wrapper.find('[data-testid="about-update-banner"]').text()).toContain('v1.3.0');
    expect(wrapper.find('[data-testid="about-release-link"]').attributes('rel')).toBe(
      'noopener noreferrer',
    );

    // 验证设置页侧栏红点
    const aboutStore = useAboutStore();
    expect(aboutStore.updateAvailable).toBe(true);
    const router = makeAuthRouter();
    await router.push('/settings/about');
    await router.isReady();
    const settingsWrapper = mount(SettingsView, {
      global: {
        plugins: [router],
        stubs: { AppShell: { template: '<div><slot /></div>' } },
      },
    });
    await flushPromises();
    expect(settingsWrapper.find('[data-testid="settings-about-update-dot"]').exists()).toBe(true);
  });
});
