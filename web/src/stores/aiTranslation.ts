import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import {
  aiSettingsApi,
  translationSettingsApi,
  type AISettings,
  type AISettingsUpdate,
  type AITestResult,
  type TranslationEngine,
  type TranslationSettings,
  type TranslationSettingsUpdate,
} from '@/api/client';

export const useAITranslationStore = defineStore('aiTranslation', () => {
  const translationSettings = ref<TranslationSettings | null>(null);
  const aiSettings = ref<AISettings | null>(null);
  const translationLoaded = ref(false);
  const aiLoaded = ref(false);

  const aiAvailable = computed(() => Boolean(aiSettings.value?.enabled));
  const aiConfigured = computed(() =>
    Boolean(aiSettings.value?.enabled && aiSettings.value?.apiKeySet),
  );
  const enabledTranslationEngines = computed<TranslationEngine[]>(
    () => translationSettings.value?.enabledEngines ?? ['google', 'bing', 'mymemory'],
  );

  async function fetchTranslationSettings(force = false): Promise<TranslationSettings | null> {
    if (translationLoaded.value && !force) return translationSettings.value;
    try {
      const data = await translationSettingsApi.get();
      translationSettings.value = data;
      translationLoaded.value = true;
      return data;
    } catch {
      return translationSettings.value;
    }
  }

  async function updateTranslationSettings(
    patch: TranslationSettingsUpdate,
  ): Promise<TranslationSettings> {
    const data = await translationSettingsApi.update(patch);
    translationSettings.value = data;
    translationLoaded.value = true;
    return data;
  }

  async function fetchAISettings(force = false): Promise<AISettings | null> {
    if (aiLoaded.value && !force) return aiSettings.value;
    try {
      const data = await aiSettingsApi.get();
      aiSettings.value = data;
      aiLoaded.value = true;
      return data;
    } catch {
      return aiSettings.value;
    }
  }

  async function updateAISettings(patch: AISettingsUpdate): Promise<AISettings> {
    const data = await aiSettingsApi.update(patch);
    aiSettings.value = data;
    aiLoaded.value = true;
    return data;
  }

  async function testAIConnection(): Promise<AITestResult> {
    return aiSettingsApi.test();
  }

  return {
    translationSettings,
    aiSettings,
    translationLoaded,
    aiLoaded,
    aiAvailable,
    aiConfigured,
    enabledTranslationEngines,
    fetchTranslationSettings,
    updateTranslationSettings,
    fetchAISettings,
    updateAISettings,
    testAIConnection,
  };
});
