import { mount } from '@vue/test-utils';
import { defineComponent, ref } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useFocusTrap } from '@/composables/useFocusTrap';

describe('useFocusTrap 焦点陷阱与背景 inert', () => {
  let appRoot: HTMLDivElement;

  beforeEach(() => {
    appRoot = document.createElement('div');
    appRoot.id = 'app';
    document.body.appendChild(appRoot);
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('打开时聚焦首个输入框、将 #app 设为 inert、Tab 在内部循环、Esc 关闭并还原焦点', async () => {
    const trigger = document.createElement('button');
    trigger.textContent = '打开';
    appRoot.appendChild(trigger);
    trigger.focus();

    const onEscape = vi.fn();
    const open = ref(false);

    const Host = defineComponent({
      setup() {
        const box = ref<HTMLElement | null>(null);
        useFocusTrap(box, open, onEscape);
        return { box, open };
      },
      template: `
        <div v-if="open" ref="box" role="dialog" tabindex="-1">
          <h2>标题</h2>
          <input id="first-input" type="text" />
          <button id="last-btn" type="button">确定</button>
        </div>
      `,
    });

    const wrapper = mount(Host, { attachTo: document.body });

    open.value = true;
    await wrapper.vm.$nextTick();
    await wrapper.vm.$nextTick();

    expect(appRoot.hasAttribute('inert')).toBe(true);
    expect(document.activeElement?.id).toBe('first-input');

    // 从最后一个元素按 Tab 应循环回到首个元素
    const lastBtn = document.getElementById('last-btn')!;
    lastBtn.focus();
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', cancelable: true }));
    expect(document.activeElement?.id).toBe('first-input');

    // 从首个元素按 Shift+Tab 应循环到最后一个元素
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, cancelable: true }),
    );
    expect(document.activeElement?.id).toBe('last-btn');

    // 按 Esc 触发关闭回调
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }));
    expect(onEscape).toHaveBeenCalledTimes(1);

    // 关闭后移除背景 inert 并还原焦点到触发按钮
    open.value = false;
    await wrapper.vm.$nextTick();
    expect(appRoot.hasAttribute('inert')).toBe(false);
    expect(document.activeElement).toBe(trigger);

    wrapper.unmount();
  });
});
