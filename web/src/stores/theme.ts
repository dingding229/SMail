import { defineStore } from 'pinia';
import { ref } from 'vue';

export type ThemeMode = 'system' | 'light' | 'dark';

const STORAGE_KEY = 'smail-theme';

function readStoredTheme(): ThemeMode {
  try {
    const value = localStorage.getItem(STORAGE_KEY);
    if (value === 'system' || value === 'light' || value === 'dark') {
      return value;
    }
  } catch {
    // ignore storage errors
  }
  return 'system';
}

function resolveSystemTheme(): 'light' | 'dark' {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }
  return 'light';
}

export const useThemeStore = defineStore('theme', () => {
  const mode = ref<ThemeMode>(readStoredTheme());
  const resolved = ref<'light' | 'dark'>('light');
  let listenerBound = false;

  function applyToDom(): void {
    const nextResolved = mode.value === 'system' ? resolveSystemTheme() : mode.value;
    resolved.value = nextResolved;
    if (typeof document !== 'undefined') {
      if (mode.value === 'system') {
        document.documentElement.removeAttribute('data-theme');
      } else {
        document.documentElement.setAttribute('data-theme', mode.value);
      }
    }
  }

  function init(): void {
    applyToDom();
    if (
      !listenerBound &&
      typeof window !== 'undefined' &&
      typeof window.matchMedia === 'function'
    ) {
      listenerBound = true;
      const mq = window.matchMedia('(prefers-color-scheme: dark)');
      const onChange = () => {
        if (mode.value === 'system') {
          applyToDom();
        }
      };
      if (typeof mq.addEventListener === 'function') {
        mq.addEventListener('change', onChange);
      }
    }
  }

  function setMode(next: ThemeMode): void {
    mode.value = next;
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // ignore
    }
    applyToDom();
  }

  return { mode, resolved, init, setMode };
});
