import { mount } from '@vue/test-utils';
import { afterEach, describe, expect, it } from 'vitest';
import SDrawer from '@/components/ui/SDrawer.vue';

describe('SDrawer 抽屉关闭时的 inert 与无障碍属性', () => {
  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('关闭时面板带 inert 与 aria-hidden="true"，打开时移除 inert 并允许聚焦', async () => {
    const wrapper = mount(SDrawer, {
      props: { open: false },
      slots: { default: '<button id="drawer-btn">菜单项</button>' },
      attachTo: document.body,
    });

    const panel = document.body.querySelector('.s-drawer-panel') as HTMLElement | null;
    expect(panel).not.toBeNull();
    expect(panel?.getAttribute('aria-hidden')).toBe('true');
    expect(panel?.hasAttribute('inert')).toBe(true);

    await wrapper.setProps({ open: true });
    await wrapper.vm.$nextTick();
    expect(panel?.getAttribute('aria-hidden')).toBe('false');
    expect(panel?.hasAttribute('inert')).toBe(false);

    wrapper.unmount();
  });
});
