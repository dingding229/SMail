import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Address } from '@/api/client';
import AddressChipInput from '@/components/compose/AddressChipInput.vue';

describe('AddressChipInput 联系人补全与键盘交互', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('150ms 防抖请求远程补全，支持 ArrowDown/ArrowUp 切换与 Enter 确认并高亮匹配', async () => {
    const fetchSuggestions = vi.fn().mockResolvedValue([
      { name: 'Bob Zhang', address: 'bob@test.local' },
      { name: 'Bobby Li', address: 'bobby@example.com' },
    ] satisfies Address[]);

    const wrapper = mount(AddressChipInput, {
      props: {
        modelValue: [],
        fetchSuggestions,
        debounceMs: 150,
      },
    });

    const input = wrapper.find('input.chip-input');
    await input.trigger('focus');
    await input.setValue('bob');

    // 未到 150ms 不发请求
    vi.advanceTimersByTime(100);
    expect(fetchSuggestions).not.toHaveBeenCalled();

    // 满 150ms 后触发一次请求
    vi.advanceTimersByTime(60);
    await Promise.resolve();
    await wrapper.vm.$nextTick();

    expect(fetchSuggestions).toHaveBeenCalledTimes(1);
    expect(fetchSuggestions).toHaveBeenCalledWith('bob');

    const items = wrapper.findAll('.suggest-item');
    expect(items).toHaveLength(2);
    // 默认高亮第 0 项，且包含 <mark> 高亮匹配子串
    expect(items[0]?.classes()).toContain('is-active');
    expect(wrapper.find('mark.suggest-mark').text().toLowerCase()).toBe('bob');

    // 按 ArrowDown 选中第 1 项，再按 Enter 确认
    await input.trigger('keydown', { key: 'ArrowDown' });
    expect(wrapper.findAll('.suggest-item')[1]?.classes()).toContain('is-active');

    await input.trigger('keydown', { key: 'Enter' });
    const emitted = wrapper.emitted('update:modelValue');
    expect(emitted).toBeTruthy();
    expect(emitted?.[0]?.[0]).toEqual([{ name: 'Bobby Li', address: 'bobby@example.com' }]);
  });
});
