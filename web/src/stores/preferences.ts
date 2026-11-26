import { defineStore } from 'pinia';
import { ref } from 'vue';
import { settingsApi, type AppSettings, type HtmlDarkMode, type ListDensity } from '@/api/client';
import { useThemeStore } from './theme';

const MARK_READ_KEY = 'smail-mark-read-on-open';
const BLOCK_REMOTE_KEY = 'smail-block-remote-images';
const PAGE_SIZE_KEY = 'smail-page-size';
const SYNC_INTERVAL_KEY = 'smail-sync-interval-minutes';
const NOTIFICATIONS_KEY = 'smail-notifications';
const LIST_DENSITY_KEY = 'smail-list-density';
const SHOW_SNIPPET_KEY = 'smail-show-snippet';
const OTP_EXTRACTION_KEY = 'smail-otp-extraction';
const OTP_IN_NOTIF_KEY = 'smail-otp-in-notifications';
const HTML_DARK_MODE_KEY = 'smail-html-dark-mode';
const LANGUAGE_KEY = 'smail-language';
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

function readInt(key: string, fallback: number): number {
  try {
    const raw = localStorage.getItem(key);
    if (raw) {
      const n = Number.parseInt(raw, 10);
      if (Number.isFinite(n) && n > 0) return n;
    }
  } catch {
    // ignore
  }
  return fallback;
}

function readString<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  try {
    const val = localStorage.getItem(key) as T | null;
    if (val && allowed.includes(val)) return val;
  } catch {
    // ignore
  }
  return fallback;
}

function writeStorage(key: string, val: string): void {
  try {
    localStorage.setItem(key, val);
  } catch {
    // ignore
  }
}

export const usePreferencesStore = defineStore('preferences', () => {
  const language = ref<'zh-CN' | 'en'>(readString(LANGUAGE_KEY, ['zh-CN', 'en'] as const, 'zh-CN'));
  const markReadOnOpen = ref<boolean>(readBool(MARK_READ_KEY, true));
  const blockRemoteImages = ref<boolean>(readBool(BLOCK_REMOTE_KEY, true));
  const pageSize = ref<number>(readInt(PAGE_SIZE_KEY, 50));
  const syncIntervalMinutes = ref<number>(readInt(SYNC_INTERVAL_KEY, 5));
  const notifications = ref<boolean>(readBool(NOTIFICATIONS_KEY, true));
  const listDensity = ref<ListDensity>(
    readString(LIST_DENSITY_KEY, ['comfortable', 'compact'] as const, 'comfortable'),
  );
  const showSnippet = ref<boolean>(readBool(SHOW_SNIPPET_KEY, true));
  const otpExtraction = ref<boolean>(readBool(OTP_EXTRACTION_KEY, true));
  const otpInNotifications = ref<boolean>(readBool(OTP_IN_NOTIF_KEY, true));
  const htmlDarkMode = ref<HtmlDarkMode>(
    readString(HTML_DARK_MODE_KEY, ['smart', 'original'] as const, 'smart'),
  );
  const swipeTipDismissed = ref<boolean>(readBool(SWIPE_TIP_KEY, false));
  const loadedFromServer = ref(false);

  function applySettings(s: AppSettings): void {
    if (s.language === 'zh-CN' || s.language === 'en') {
      language.value = s.language;
      writeStorage(LANGUAGE_KEY, s.language);
    }
    markReadOnOpen.value = s.markReadOnOpen;
    blockRemoteImages.value = s.blockRemoteImages;
    pageSize.value = s.pageSize;
    syncIntervalMinutes.value = s.syncIntervalMinutes;
    notifications.value = s.notifications;
    if (s.listDensity === 'comfortable' || s.listDensity === 'compact') {
      listDensity.value = s.listDensity;
      writeStorage(LIST_DENSITY_KEY, s.listDensity);
    }
    if (typeof s.showSnippet === 'boolean') {
      showSnippet.value = s.showSnippet;
      writeStorage(SHOW_SNIPPET_KEY, s.showSnippet ? '1' : '0');
    }
    if (typeof s.otpExtraction === 'boolean') {
      otpExtraction.value = s.otpExtraction;
      writeStorage(OTP_EXTRACTION_KEY, s.otpExtraction ? '1' : '0');
    }
    if (typeof s.otpInNotifications === 'boolean') {
      otpInNotifications.value = s.otpInNotifications;
      writeStorage(OTP_IN_NOTIF_KEY, s.otpInNotifications ? '1' : '0');
    }
    if (s.htmlDarkMode === 'smart' || s.htmlDarkMode === 'original') {
      htmlDarkMode.value = s.htmlDarkMode;
      writeStorage(HTML_DARK_MODE_KEY, s.htmlDarkMode);
    }
    writeStorage(MARK_READ_KEY, s.markReadOnOpen ? '1' : '0');
    writeStorage(BLOCK_REMOTE_KEY, s.blockRemoteImages ? '1' : '0');
    writeStorage(PAGE_SIZE_KEY, String(s.pageSize));
    writeStorage(SYNC_INTERVAL_KEY, String(s.syncIntervalMinutes));
    writeStorage(NOTIFICATIONS_KEY, s.notifications ? '1' : '0');
    if (s.theme === 'system' || s.theme === 'light' || s.theme === 'dark') {
      const themeStore = useThemeStore();
      if (themeStore.mode !== s.theme) {
        themeStore.setMode(s.theme);
      }
    }
  }

  async function loadFromServer(): Promise<void> {
    try {
      const s = await settingsApi.get();
      applySettings(s);
      loadedFromServer.value = true;
    } catch {
      // 离线或未登录时保留本地缓存值
    }
  }

  async function syncPatch(patch: Partial<AppSettings>): Promise<void> {
    try {
      const updated = await settingsApi.update(patch);
      applySettings(updated);
    } catch {
      // 失败时交由调用方或保持本地状态
    }
  }

  function setLanguage(next: 'zh-CN' | 'en'): void {
    language.value = next;
    writeStorage(LANGUAGE_KEY, next);
    void syncPatch({ language: next });
  }

  function setMarkReadOnOpen(next: boolean): void {
    markReadOnOpen.value = next;
    writeStorage(MARK_READ_KEY, next ? '1' : '0');
    void syncPatch({ markReadOnOpen: next });
  }

  function setBlockRemoteImages(next: boolean): void {
    blockRemoteImages.value = next;
    writeStorage(BLOCK_REMOTE_KEY, next ? '1' : '0');
    void syncPatch({ blockRemoteImages: next });
  }

  function setPageSize(next: number): void {
    pageSize.value = next;
    writeStorage(PAGE_SIZE_KEY, String(next));
    void syncPatch({ pageSize: next });
  }

  function setSyncIntervalMinutes(next: number): void {
    syncIntervalMinutes.value = next;
    writeStorage(SYNC_INTERVAL_KEY, String(next));
    void syncPatch({ syncIntervalMinutes: next });
  }

  function setListDensity(next: ListDensity): void {
    listDensity.value = next;
    writeStorage(LIST_DENSITY_KEY, next);
    void syncPatch({ listDensity: next });
  }

  function setShowSnippet(next: boolean): void {
    showSnippet.value = next;
    writeStorage(SHOW_SNIPPET_KEY, next ? '1' : '0');
    void syncPatch({ showSnippet: next });
  }

  function setOtpExtraction(next: boolean): void {
    otpExtraction.value = next;
    writeStorage(OTP_EXTRACTION_KEY, next ? '1' : '0');
    void syncPatch({ otpExtraction: next });
  }

  function setOtpInNotifications(next: boolean): void {
    otpInNotifications.value = next;
    writeStorage(OTP_IN_NOTIF_KEY, next ? '1' : '0');
    void syncPatch({ otpInNotifications: next });
  }

  function setHtmlDarkMode(next: HtmlDarkMode): void {
    htmlDarkMode.value = next;
    writeStorage(HTML_DARK_MODE_KEY, next);
    void syncPatch({ htmlDarkMode: next });
  }

  async function setNotifications(next: boolean): Promise<void> {
    notifications.value = next;
    writeStorage(NOTIFICATIONS_KEY, next ? '1' : '0');
    const updated = await settingsApi.update({ notifications: next });
    applySettings(updated);
  }

  function dismissSwipeTip(): void {
    swipeTipDismissed.value = true;
    writeStorage(SWIPE_TIP_KEY, '1');
  }

  return {
    language,
    markReadOnOpen,
    blockRemoteImages,
    pageSize,
    syncIntervalMinutes,
    notifications,
    listDensity,
    showSnippet,
    otpExtraction,
    otpInNotifications,
    htmlDarkMode,
    swipeTipDismissed,
    loadedFromServer,
    loadFromServer,
    syncPatch,
    setLanguage,
    setMarkReadOnOpen,
    setBlockRemoteImages,
    setPageSize,
    setSyncIntervalMinutes,
    setListDensity,
    setShowSnippet,
    setOtpExtraction,
    setOtpInNotifications,
    setHtmlDarkMode,
    setNotifications,
    dismissSwipeTip,
  };
});
