import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';
import { usePreferencesStore } from '@/stores/preferences';

describe('滑动手势首次提示', () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
  });

  it('首次可见，关闭后写入 localStorage 且重新初始化后不再出现', () => {
    const store1 = usePreferencesStore();
    expect(store1.swipeTipDismissed).toBe(false);

    store1.dismissSwipeTip();
    expect(store1.swipeTipDismissed).toBe(true);
    expect(localStorage.getItem('smail-swipe-tip-dismissed')).toBe('1');

    setActivePinia(createPinia());
    const store2 = usePreferencesStore();
    expect(store2.swipeTipDismissed).toBe(true);
  });
});
