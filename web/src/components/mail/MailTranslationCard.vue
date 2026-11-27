<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import {
  ApiError,
  messagesApi,
  type MailTranslation,
  type TranslateRequest,
  type TranslationEngine,
} from '@/api/client';
import { SBadge, SButton, SIcon, SSkeleton } from '@/components/ui';
import { useAITranslationStore } from '@/stores/aiTranslation';
import {
  mapAITranslateError,
  TRANSLATION_ENGINE_OPTIONS,
  TRANSLATION_LANG_OPTIONS,
} from '@/utils/aiTranslate';
import { mapTelegramError } from '@/utils/telegram';

const props = defineProps<{
  messageId: string;
  /** 阅读页当前是否已允许外部图片；变化时重新取译文（服务端缓存命中，不重复调用引擎） */
  allowRemoteImages?: boolean;
  translateFn?: (req: TranslateRequest) => Promise<MailTranslation>;
  hideSettingsLink?: boolean;
}>();

const emit = defineEmits<{
  'update:result': [result: MailTranslation | null];
  'update:showOriginal': [showOriginal: boolean];
  ticketExpired: [];
  close: [];
}>();

const store = useAITranslationStore();

const targetLang = ref<string>('auto');
const selectedEngine = ref<TranslationEngine | ''>('');
const showOriginal = ref(false);
const loading = ref(false);
const errorMsg = ref('');
const errorCode = ref('');
const result = ref<MailTranslation | null>(null);

let reqSeq = 0;

const isCustomMode = computed(() => typeof props.translateFn === 'function');

const enabledEngineOptions = computed(() => {
  if (isCustomMode.value) return [];
  const enabled = new Set(store.enabledTranslationEngines);
  return TRANSLATION_ENGINE_OPTIONS.filter((opt) => enabled.has(opt.value));
});

const effectiveTargetLang = computed(() => {
  if (targetLang.value && targetLang.value !== 'auto') {
    return targetLang.value;
  }
  if (isCustomMode.value) {
    return 'auto';
  }
  return store.translationSettings?.defaultTargetLang || 'zh-CN';
});

const effectiveEngine = computed<TranslationEngine | undefined>(() => {
  if (isCustomMode.value) return undefined;
  if (selectedEngine.value) {
    return selectedEngine.value;
  }
  const def = store.translationSettings?.defaultEngine;
  if (def && store.enabledTranslationEngines.includes(def)) {
    return def;
  }
  return store.enabledTranslationEngines[0];
});

const needsSettingsLink = computed(
  () =>
    !props.hideSettingsLink &&
    (errorCode.value === 'translation_disabled' || errorCode.value === 'ai_disabled'),
);

const engineLabel = computed(() => {
  const eng = result.value?.engine;
  if (!eng) return '';
  return TRANSLATION_ENGINE_OPTIONS.find((o) => o.value === eng)?.label ?? eng;
});

function syncDefaultSelections(): void {
  const def = store.translationSettings?.defaultEngine;
  if (def && store.enabledTranslationEngines.includes(def)) {
    selectedEngine.value = def;
  } else {
    selectedEngine.value = store.enabledTranslationEngines[0] ?? '';
  }
}

async function runTranslate(): Promise<void> {
  const seq = ++reqSeq;
  loading.value = true;
  errorMsg.value = '';
  errorCode.value = '';

  try {
    let res: MailTranslation;
    if (props.translateFn) {
      res = await props.translateFn({
        targetLang: effectiveTargetLang.value,
        allowRemoteImages: Boolean(props.allowRemoteImages),
      });
    } else {
      if (!store.translationLoaded) {
        await store.fetchTranslationSettings();
        syncDefaultSelections();
      }

      if (store.enabledTranslationEngines.length === 0) {
        if (seq !== reqSeq) return;
        errorCode.value = 'translation_disabled';
        errorMsg.value = mapAITranslateError('translation_disabled');
        result.value = null;
        emit('update:result', null);
        return;
      }

      res = await messagesApi.translate(props.messageId, {
        targetLang: effectiveTargetLang.value,
        engine: effectiveEngine.value,
        allowRemoteImages: Boolean(props.allowRemoteImages),
      });
    }
    if (seq !== reqSeq) return;
    result.value = res;
    showOriginal.value = false;
    emit('update:result', res);
    emit('update:showOriginal', false);
  } catch (err) {
    if (seq !== reqSeq) return;
    result.value = null;
    emit('update:result', null);
    if (err instanceof ApiError) {
      errorCode.value = err.code;
      if (err.code === 'telegram_ticket_invalid') {
        errorMsg.value = mapTelegramError(err.code, err.message);
        emit('ticketExpired');
      } else {
        errorMsg.value = mapAITranslateError(err.code, err.message);
      }
    } else {
      errorCode.value = 'unknown';
      errorMsg.value = '翻译失败，请稍后重试';
    }
  } finally {
    if (seq === reqSeq) {
      loading.value = false;
    }
  }
}

function onTargetLangChange(e: Event): void {
  targetLang.value = (e.target as HTMLSelectElement).value;
  void runTranslate();
}

function onEngineChange(e: Event): void {
  selectedEngine.value = (e.target as HTMLSelectElement).value as TranslationEngine;
  void runTranslate();
}

function toggleOriginal(): void {
  showOriginal.value = !showOriginal.value;
  emit('update:showOriginal', showOriginal.value);
}

function handleClose(): void {
  reqSeq += 1;
  result.value = null;
  showOriginal.value = false;
  emit('update:result', null);
  emit('update:showOriginal', false);
  emit('close');
}

watch(
  () => props.messageId,
  () => {
    result.value = null;
    showOriginal.value = false;
    emit('update:result', null);
    emit('update:showOriginal', false);
    void runTranslate();
  },
);

watch(
  () => props.allowRemoteImages,
  (now, before) => {
    if (Boolean(now) !== Boolean(before) && result.value) {
      void runTranslate();
    }
  },
);

onMounted(() => {
  syncDefaultSelections();
  void runTranslate();
});
</script>

<template>
  <section class="translate-card" data-testid="mail-translation-card" aria-label="邮件翻译">
    <div class="translate-card__bar">
      <div class="translate-card__title">
        <SIcon name="languages" :size="15" />
        <span>邮件翻译</span>
        <SBadge v-if="engineLabel" variant="neutral">{{ engineLabel }}</SBadge>
        <SBadge v-if="result?.cached" variant="info" data-testid="translation-cached-badge">
          已缓存
        </SBadge>
        <SBadge
          v-if="result?.truncated"
          variant="warning"
          data-testid="translation-truncated-badge"
        >
          已截断
        </SBadge>
      </div>

      <div class="translate-card__controls">
        <select
          class="translate-select"
          aria-label="目标语言"
          data-testid="translation-lang-select"
          :value="targetLang"
          :disabled="loading"
          @change="onTargetLangChange"
        >
          <option value="auto">
            跟随默认 ({{ store.translationSettings?.defaultTargetLang || 'zh-CN' }})
          </option>
          <option v-for="opt in TRANSLATION_LANG_OPTIONS" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </option>
        </select>

        <select
          v-if="enabledEngineOptions.length > 0"
          class="translate-select"
          aria-label="翻译引擎"
          data-testid="translation-engine-select"
          :value="effectiveEngine"
          :disabled="loading"
          @change="onEngineChange"
        >
          <option v-for="opt in enabledEngineOptions" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </option>
        </select>

        <SButton
          v-if="result"
          variant="secondary"
          size="sm"
          data-testid="translation-toggle-original"
          @click="toggleOriginal"
        >
          {{ showOriginal ? '显示译文' : '显示原文' }}
        </SButton>

        <button
          type="button"
          class="translate-close-btn"
          aria-label="关闭翻译"
          data-testid="translation-close"
          @click="handleClose"
        >
          <SIcon name="close" :size="15" />
        </button>
      </div>
    </div>

    <div
      v-if="loading"
      class="translate-card__loading"
      data-testid="translation-loading"
      aria-busy="true"
      aria-label="正在翻译邮件"
    >
      <SSkeleton height="14px" width="60%" />
      <SSkeleton height="14px" width="85%" />
    </div>

    <div
      v-else-if="errorMsg"
      class="translate-card__error"
      role="alert"
      data-testid="translation-error"
    >
      <div class="translate-card__error-main">
        <SIcon name="alert" :size="15" />
        <span>{{ errorMsg }}</span>
      </div>
      <div class="translate-card__error-actions">
        <RouterLink
          v-if="needsSettingsLink"
          to="/settings/translation"
          class="translate-settings-link"
        >
          前往设置
        </RouterLink>
        <SButton variant="secondary" size="sm" @click="runTranslate">重试</SButton>
      </div>
    </div>

    <div
      v-else-if="result && !showOriginal && result.subject"
      class="translate-card__subject"
      data-testid="translation-subject"
    >
      <span class="translate-card__subject-label">译文主题</span>
      <span class="translate-card__subject-text">{{ result.subject }}</span>
    </div>

    <div
      v-else-if="result && showOriginal"
      class="translate-card__hint"
      data-testid="translation-original-hint"
    >
      当前正在查看原文，点击「显示译文」可切回翻译结果。
    </div>
  </section>
</template>

<style scoped>
.translate-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-default);
}

.translate-card__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.translate-card__title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
  flex-wrap: wrap;
}

.translate-card__controls {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.translate-select {
  height: 30px;
  padding: 0 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
}

.translate-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: var(--radius-xs);
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.translate-close-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.translate-card__loading {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 2px 0;
}

.translate-card__error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 8px 10px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.translate-card__error-main {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.translate-card__error-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.translate-settings-link {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-brand-text);
  text-decoration: underline;
}

.translate-card__subject {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding-top: 6px;
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
}

.translate-card__subject-label {
  flex-shrink: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.translate-card__subject-text {
  color: var(--color-text-primary);
  font-weight: var(--weight-medium);
  word-break: break-word;
}

.translate-card__hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

@media (max-width: 767px) {
  .translate-card {
    padding: 10px 12px;
  }

  .translate-card__controls {
    width: 100%;
    justify-content: flex-start;
  }

  .translate-select {
    flex: 1;
    min-width: 110px;
  }
}
</style>
