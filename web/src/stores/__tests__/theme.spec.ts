import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';
import { useThemeStore } from '@/stores/theme';

describe('useThemeStore', () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.removeAttribute('data-theme');
    setActivePinia(createPinia());
  });

  it('默认跟随系统并支持切换亮色、暗色与持久化', () => {
    const store = useThemeStore();
    store.init();
    expect(store.mode).toBe('system');
    expect(document.documentElement.getAttribute('data-theme')).toBeNull();

    store.setMode('dark');
    expect(store.mode).toBe('dark');
    expect(localStorage.getItem('smail-theme')).toBe('dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');

    store.setMode('light');
    expect(store.mode).toBe('light');
    expect(localStorage.getItem('smail-theme')).toBe('light');
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');

    store.setMode('system');
    expect(localStorage.getItem('smail-theme')).toBe('system');
    expect(document.documentElement.getAttribute('data-theme')).toBeNull();
  });
});
