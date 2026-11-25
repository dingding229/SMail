import { defineStore } from 'pinia';
import { computed, ref } from 'vue';

interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed'; platform: string }>;
}

export const usePwaStore = defineStore('pwa', () => {
  const isOffline = ref(typeof navigator !== 'undefined' ? !navigator.onLine : false);
  const needRefresh = ref(false);
  const waitingWorker = ref<ServiceWorker | null>(null);
  const deferredPrompt = ref<BeforeInstallPromptEvent | null>(null);
  const installed = ref(false);
  let initialized = false;
  let reloadingForUpdate = false;

  const isStandalone = computed(() => {
    if (typeof window === 'undefined') return false;
    const nav = navigator as Navigator & { standalone?: boolean };
    return (
      window.matchMedia?.('(display-mode: standalone)').matches === true || nav.standalone === true
    );
  });

  const isIosSafari = computed(() => {
    if (typeof navigator === 'undefined') return false;
    const ua = navigator.userAgent;
    const isIos = /iPhone|iPad|iPod/i.test(ua);
    const isSafari = /Safari/i.test(ua) && !/CriOS|FxiOS|EdgiOS/i.test(ua);
    return isIos && isSafari;
  });

  const canInstall = computed(() => Boolean(deferredPrompt.value) && !installed.value);

  function init(): void {
    if (initialized || typeof window === 'undefined') return;
    initialized = true;

    window.addEventListener('online', () => {
      isOffline.value = false;
    });
    window.addEventListener('offline', () => {
      isOffline.value = true;
    });
    window.addEventListener('beforeinstallprompt', (e) => {
      e.preventDefault();
      deferredPrompt.value = e as BeforeInstallPromptEvent;
    });
    window.addEventListener('appinstalled', () => {
      installed.value = true;
      deferredPrompt.value = null;
    });

    if ('serviceWorker' in navigator && import.meta.env.PROD) {
      void registerServiceWorker();
    }
  }

  async function registerServiceWorker(): Promise<void> {
    try {
      const reg = await navigator.serviceWorker.register('/sw.js', { scope: '/' });
      if (reg.waiting) {
        waitingWorker.value = reg.waiting;
        needRefresh.value = true;
      }
      reg.addEventListener('updatefound', () => {
        const installing = reg.installing;
        if (!installing) return;
        installing.addEventListener('statechange', () => {
          if (installing.state === 'installed' && navigator.serviceWorker.controller) {
            waitingWorker.value = installing;
            needRefresh.value = true;
          }
        });
      });
      navigator.serviceWorker.addEventListener('controllerchange', () => {
        if (reloadingForUpdate) {
          window.location.reload();
        }
      });
    } catch {
      // Service Worker 注册失败时不阻塞主应用
    }
  }

  function applyUpdate(): void {
    reloadingForUpdate = true;
    if (waitingWorker.value) {
      waitingWorker.value.postMessage({ type: 'SKIP_WAITING' });
    } else {
      window.location.reload();
    }
  }

  async function promptInstall(): Promise<'accepted' | 'dismissed' | 'unavailable'> {
    if (!deferredPrompt.value) return 'unavailable';
    await deferredPrompt.value.prompt();
    const { outcome } = await deferredPrompt.value.userChoice;
    deferredPrompt.value = null;
    if (outcome === 'accepted') {
      installed.value = true;
    }
    return outcome;
  }

  return {
    isOffline,
    needRefresh,
    isStandalone,
    isIosSafari,
    canInstall,
    installed,
    init,
    applyUpdate,
    promptInstall,
  };
});
