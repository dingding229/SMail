import { defineStore } from 'pinia';
import { ref } from 'vue';

const MARK_READ_KEY = 'smail-mark-read-on-open';
const SWIPE_TIP_KEY = 'smail-swipe-tip-dismissed';

function readBool(key: string, fallback: boolean): boolean {
  try {
    const val = localStorage.getItem(key);
    if (val === '1' || val === 'true') return true;
    if (val === '0' || val === 'false') return false;
  } catch {
    // ignore storage errors
  }
  return fallback;
}

export const usePreferencesStore = defineStore('preferences', () => {
  const markReadOnOpen = ref<boolean>(readBool(MARK_READ_KEY, true));
  const swipeTipDismissed = ref<boolean>(readBool(SWIPE_TIP_KEY, false));

  function setMarkReadOnOpen(next: boolean): void {
    markReadOnOpen.value = next;
    try {
      localStorage.setItem(MARK_READ_KEY, next ? '1' : '0');
    } catch {
      // ignore
    }
  }

  function dismissSwipeTip(): void {
    swipeTipDismissed.value = true;
    try {
      localStorage.setItem(SWIPE_TIP_KEY, '1');
    } catch {
      // ignore
    }
  }

  return {
    markReadOnOpen,
    swipeTipDismissed,
    setMarkReadOnOpen,
    dismissSwipeTip,
  };
});
