import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import { useAuthStore } from '@/stores/auth';
import LoginView from '@/views/LoginView.vue';

const replaceMock = vi.fn();

vi.mock('vue-router', () => ({
  RouterLink: { template: '<a><slot /></a>' },
  useRouter: () => ({ replace: replaceMock }),
}));

describe('LoginView', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    setActivePinia(createPinia());
    replaceMock.mockReset();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('收到 429 与 Retry-After 时显示倒计时并在归零后解除锁定', async () => {
    const auth = useAuthStore();
    vi.spyOn(auth, 'login').mockRejectedValueOnce(
      new ApiError(429, 'rate_limited', '登录失败次数过多，请稍后重试', { retryAfter: 3 }),
    );

    const wrapper = mount(LoginView);
    await wrapper.find('#login-username').setValue('admin');
    await wrapper.find('#login-password').setValue('wrong-password');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(wrapper.find('[data-testid="rate-limit-banner"]').text()).toContain('3 秒');
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined();

    vi.advanceTimersByTime(1000);
    await flushPromises();
    expect(wrapper.find('[data-testid="rate-limit-banner"]').text()).toContain('2 秒');

    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(wrapper.find('[data-testid="rate-limit-banner"]').exists()).toBe(false);
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined();
  });
});
