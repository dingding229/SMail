import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import {
  aboutApi,
  ApiError,
  type AboutInfo,
  type AboutSettings,
  type AboutUpdate,
} from '@/api/client';

export const useAboutStore = defineStore('about', () => {
  const info = ref<AboutInfo | null>(null);
  const update = ref<AboutUpdate | null>(null);
  const settings = ref<AboutSettings>({ updateCheck: true });
  const envDisabled = ref(false);
  const checking = ref(false);
  const checkError = ref('');

  const updateAvailable = computed(() => Boolean(update.value?.updateAvailable));

  async function fetchInfo(): Promise<AboutInfo | null> {
    try {
      const data = await aboutApi.get();
      info.value = data;
      return data;
    } catch {
      return info.value;
    }
  }

  async function fetchSettings(): Promise<AboutSettings> {
    try {
      const data = await aboutApi.getSettings();
      settings.value = data;
      return data;
    } catch {
      return settings.value;
    }
  }

  async function setUpdateCheck(next: boolean): Promise<boolean> {
    try {
      const data = await aboutApi.updateSettings({ updateCheck: next });
      settings.value = data;
      envDisabled.value = false;
      if (!data.updateCheck) {
        update.value = null;
      }
      return true;
    } catch (err) {
      if (err instanceof ApiError && err.code === 'update_check_disabled') {
        envDisabled.value = true;
        settings.value = { updateCheck: false };
      }
      throw err;
    }
  }

  async function checkForUpdate(silent = false): Promise<AboutUpdate | null> {
    checking.value = true;
    checkError.value = '';
    try {
      const data = await aboutApi.checkUpdate();
      update.value = data;
      return data;
    } catch (err) {
      if (err instanceof ApiError && err.code === 'update_check_disabled') {
        envDisabled.value = true;
        settings.value = { updateCheck: false };
        if (!silent) {
          checkError.value = '当前实例已通过环境变量关闭更新检查';
        }
        return null;
      }
      if (!silent) {
        checkError.value = err instanceof ApiError ? err.message : '检查更新失败，请稍后重试';
      }
      return null;
    } finally {
      checking.value = false;
    }
  }

  return {
    info,
    update,
    settings,
    envDisabled,
    checking,
    checkError,
    updateAvailable,
    fetchInfo,
    fetchSettings,
    setUpdateCheck,
    checkForUpdate,
  };
});
