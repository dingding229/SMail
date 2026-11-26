<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import {
  ApiError,
  type AISettingsUpdate,
  type AITestResult,
  type TranslationEngine,
  type TranslationSettingsUpdate,
} from '@/api/client';
import {
  SBadge,
  SButton,
  SIcon,
  SInput,
  SPasswordInput,
  SSegmented,
  SSwitch,
} from '@/components/ui';
import { useAITranslationStore } from '@/stores/aiTranslation';
import { useToastStore } from '@/stores/toast';
import {
  mapAITranslateError,
  TRANSLATION_ENGINE_OPTIONS,
  TRANSLATION_LANG_OPTIONS,
} from '@/utils/aiTranslate';

type KeyAction = 'keep' | 'replace' | 'clear';

const store = useAITranslationStore();
const toastStore = useToastStore();

// ---------- 翻译设置表单 ----------
const enabledEngines = ref<TranslationEngine[]>(['google', 'bing', 'mymemory']);
const defaultEngine = ref<TranslationEngine>('google');
const defaultTargetLang = ref('zh-CN');
const deeplKeySet = ref(false);
const deeplKeyAction = ref<KeyAction>('keep');
const deeplKeyInput = ref('');
const deeplTier = ref<'free' | 'pro'>('free');
const mymemoryEmail = ref('');
const transMaxChars = ref(8000);
const transDailyMaxChars = ref(200000);
const transTimeout = ref(15);
const savingTranslation = ref(false);

const deeplTierOptions: { label: string; value: 'free' | 'pro' }[] = [
  { label: 'Free 免费版', value: 'free' },
  { label: 'Pro 付费版', value: 'pro' },
];

const availableDefaultEngines = computed(() =>
  TRANSLATION_ENGINE_OPTIONS.filter((opt) => enabledEngines.value.includes(opt.value)),
);

function syncTranslationForm(): void {
  const s = store.translationSettings;
  if (!s) return;
  enabledEngines.value = [...(s.enabledEngines ?? [])];
  defaultEngine.value = s.defaultEngine || 'google';
  defaultTargetLang.value = s.defaultTargetLang || 'zh-CN';
  deeplKeySet.value = Boolean(s.deeplKeySet);
  deeplKeyAction.value = 'keep';
  deeplKeyInput.value = '';
  deeplTier.value = s.deeplTier === 'pro' ? 'pro' : 'free';
  mymemoryEmail.value = s.myMemoryEmail || '';
  transMaxChars.value = s.maxChars ?? 8000;
  transDailyMaxChars.value = s.dailyMaxChars ?? 200000;
  transTimeout.value = s.timeout ?? 15;
}

function toggleEngine(engine: TranslationEngine): void {
  const idx = enabledEngines.value.indexOf(engine);
  if (idx >= 0) {
    enabledEngines.value = enabledEngines.value.filter((e) => e !== engine);
    if (defaultEngine.value === engine && enabledEngines.value.length > 0) {
      defaultEngine.value = enabledEngines.value[0]!;
    }
  } else {
    enabledEngines.value = [...enabledEngines.value, engine];
    if (enabledEngines.value.length === 1) {
      defaultEngine.value = engine;
    }
  }
}

async function handleSaveTranslation(): Promise<void> {
  savingTranslation.value = true;
  try {
    const payload: TranslationSettingsUpdate = {
      enabledEngines: [...enabledEngines.value],
      defaultEngine: defaultEngine.value,
      defaultTargetLang: defaultTargetLang.value,
      deeplTier: deeplTier.value,
      myMemoryEmail: mymemoryEmail.value.trim(),
      maxChars: Number(transMaxChars.value) || 8000,
      dailyMaxChars: Number(transDailyMaxChars.value) || 200000,
      timeout: Number(transTimeout.value) || 15,
    };

    if (deeplKeyAction.value === 'clear') {
      payload.deeplKey = '';
    } else if (deeplKeyAction.value === 'replace') {
      const trimmed = deeplKeyInput.value.trim();
      if (trimmed) {
        payload.deeplKey = trimmed;
      }
    } else if (!deeplKeySet.value && deeplKeyInput.value.trim()) {
      payload.deeplKey = deeplKeyInput.value.trim();
    }

    await store.updateTranslationSettings(payload);
    syncTranslationForm();
    toastStore.show('翻译设置已保存', 'success');
  } catch (err) {
    toastStore.show(
      err instanceof ApiError ? mapAITranslateError(err.code, err.message) : '保存翻译设置失败',
      'danger',
    );
  } finally {
    savingTranslation.value = false;
  }
}

// ---------- AI 设置表单 ----------
const aiEnabled = ref(false);
const aiBaseUrl = ref('https://api.openai.com/v1');
const aiModel = ref('gpt-4o-mini');
const aiApiKeySet = ref(false);
const aiKeyAction = ref<KeyAction>('keep');
const aiApiKeyInput = ref('');
const aiAllowPrivateNetwork = ref(false);
const aiTimeout = ref(30);
const savingAI = ref(false);
const testingAI = ref(false);
const testResult = ref<AITestResult | null>(null);

function syncAIForm(): void {
  const s = store.aiSettings;
  if (!s) return;
  aiEnabled.value = Boolean(s.enabled);
  aiBaseUrl.value = s.baseUrl || '';
  aiModel.value = s.model || '';
  aiApiKeySet.value = Boolean(s.apiKeySet);
  aiKeyAction.value = 'keep';
  aiApiKeyInput.value = '';
  aiAllowPrivateNetwork.value = Boolean(s.allowPrivateNetwork);
  aiTimeout.value = s.timeout ?? 30;
}

async function handleSaveAI(): Promise<void> {
  savingAI.value = true;
  try {
    const payload: AISettingsUpdate = {
      enabled: aiEnabled.value,
      baseUrl: aiBaseUrl.value.trim(),
      model: aiModel.value.trim(),
      allowPrivateNetwork: aiAllowPrivateNetwork.value,
      timeout: Number(aiTimeout.value) || 30,
    };

    if (aiKeyAction.value === 'clear') {
      payload.apiKey = '';
    } else if (aiKeyAction.value === 'replace') {
      const trimmed = aiApiKeyInput.value.trim();
      if (trimmed) {
        payload.apiKey = trimmed;
      }
    } else if (!aiApiKeySet.value && aiApiKeyInput.value.trim()) {
      payload.apiKey = aiApiKeyInput.value.trim();
    }

    await store.updateAISettings(payload);
    syncAIForm();
    toastStore.show('AI 设置已保存', 'success');
  } catch (err) {
    toastStore.show(
      err instanceof ApiError ? mapAITranslateError(err.code, err.message) : '保存 AI 设置失败',
      'danger',
    );
  } finally {
    savingAI.value = false;
  }
}

async function handleTestAI(): Promise<void> {
  testingAI.value = true;
  testResult.value = null;
  try {
    const res = await store.testAIConnection();
    testResult.value = res;
    if (res.ok) {
      toastStore.show(`AI 连接测试成功（${res.latencyMs} ms）`, 'success');
    } else {
      toastStore.show(
        mapAITranslateError(res.error?.code, res.error?.message || 'AI 连接测试失败'),
        'danger',
      );
    }
  } catch (err) {
    const msg =
      err instanceof ApiError ? mapAITranslateError(err.code, err.message) : 'AI 连接测试失败';
    testResult.value = {
      ok: false,
      model: aiModel.value,
      latencyMs: 0,
      error: { code: err instanceof ApiError ? err.code : 'error', message: msg },
    };
    toastStore.show(msg, 'danger');
  } finally {
    testingAI.value = false;
  }
}

onMounted(async () => {
  await Promise.all([store.fetchTranslationSettings(), store.fetchAISettings()]);
  syncTranslationForm();
  syncAIForm();
});
</script>

<template>
  <div class="trans-ai-stack" data-testid="settings-section-translation">
    <!-- 翻译设置卡片 -->
    <section class="card" aria-label="翻译设置">
      <div class="card-header">
        <h2 class="card-title">邮件翻译</h2>
        <p class="card-subtitle">配置启用的翻译引擎、默认目标语言、DeepL 密钥及字符配额</p>
      </div>

      <div class="card-body">
        <div class="field-block">
          <div class="field-label">启用的翻译引擎</div>
          <div class="field-desc">勾选后可在阅读页翻译栏中选择对应引擎</div>
          <div class="engine-checkboxes">
            <label
              v-for="opt in TRANSLATION_ENGINE_OPTIONS"
              :key="opt.value"
              class="engine-check-item"
            >
              <input
                type="checkbox"
                :checked="enabledEngines.includes(opt.value)"
                :data-testid="`engine-checkbox-${opt.value}`"
                @change="toggleEngine(opt.value)"
              />
              <span>{{ opt.label }}</span>
            </label>
          </div>
        </div>

        <div class="field-grid-2">
          <label class="field-block">
            <span class="field-label">默认引擎</span>
            <select
              v-model="defaultEngine"
              class="setting-select"
              aria-label="默认翻译引擎"
              data-testid="translation-default-engine"
            >
              <option v-for="opt in availableDefaultEngines" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </option>
            </select>
          </label>

          <label class="field-block">
            <span class="field-label">默认目标语言</span>
            <select
              v-model="defaultTargetLang"
              class="setting-select"
              aria-label="默认目标语言"
              data-testid="translation-default-lang"
            >
              <option v-for="opt in TRANSLATION_LANG_OPTIONS" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </option>
            </select>
          </label>
        </div>

        <!-- DeepL Key 写只读状态 -->
        <div class="field-block">
          <div class="field-label-row">
            <span class="field-label">DeepL API Key</span>
            <SBadge v-if="deeplKeySet && deeplKeyAction !== 'clear'" variant="success">
              已设置
            </SBadge>
          </div>

          <div
            v-if="deeplKeySet && deeplKeyAction === 'keep'"
            class="key-status-bar"
            data-testid="deepl-key-status"
          >
            <span class="key-status-text">密钥已安全保存（保存时留空即保持不变）</span>
            <div class="key-status-actions">
              <SButton
                variant="secondary"
                size="sm"
                data-testid="deepl-key-replace-btn"
                @click="deeplKeyAction = 'replace'"
              >
                替换
              </SButton>
              <SButton
                variant="ghost"
                size="sm"
                data-testid="deepl-key-clear-btn"
                @click="deeplKeyAction = 'clear'"
              >
                清除
              </SButton>
            </div>
          </div>

          <div
            v-else-if="deeplKeyAction === 'clear'"
            class="key-status-bar key-status-bar--warn"
            data-testid="deepl-key-clearing"
          >
            <span class="key-status-text">保存后将清除已配置的 DeepL Key</span>
            <SButton variant="ghost" size="sm" @click="deeplKeyAction = 'keep'">撤销</SButton>
          </div>

          <div v-else class="key-input-wrap">
            <SPasswordInput
              id="settings-deepl-key"
              v-model="deeplKeyInput"
              label=""
              placeholder="输入 DeepL API Key"
              autocomplete="off"
              data-testid="deepl-key-input"
            />
            <SButton
              v-if="deeplKeySet"
              variant="ghost"
              size="sm"
              @click="
                deeplKeyAction = 'keep';
                deeplKeyInput = '';
              "
            >
              取消替换
            </SButton>
          </div>
        </div>

        <div class="field-grid-2">
          <div class="field-block">
            <span class="field-label">DeepL 套餐类型</span>
            <SSegmented
              v-model="deeplTier"
              :options="deeplTierOptions"
              aria-label="DeepL 套餐类型"
            />
          </div>

          <div class="field-block">
            <SInput
              id="settings-mymemory-email"
              v-model="mymemoryEmail"
              label="MyMemory 联系邮箱（可选）"
              placeholder="填写可提升每日免费额度"
              type="email"
            />
          </div>
        </div>

        <div class="field-grid-3">
          <label class="field-block">
            <span class="field-label">单封字符上限</span>
            <input
              v-model.number="transMaxChars"
              type="number"
              min="500"
              max="100000"
              class="setting-number"
              aria-label="单封字符上限"
            />
          </label>
          <label class="field-block">
            <span class="field-label">每日字符配额</span>
            <input
              v-model.number="transDailyMaxChars"
              type="number"
              min="1000"
              max="10000000"
              class="setting-number"
              aria-label="每日字符配额"
            />
          </label>
          <label class="field-block">
            <span class="field-label">超时（秒）</span>
            <input
              v-model.number="transTimeout"
              type="number"
              min="3"
              max="120"
              class="setting-number"
              aria-label="翻译超时秒数"
            />
          </label>
        </div>

        <div class="form-footer">
          <SButton
            variant="primary"
            size="sm"
            :loading="savingTranslation"
            data-testid="save-translation-btn"
            @click="handleSaveTranslation"
          >
            保存翻译设置
          </SButton>
        </div>
      </div>
    </section>

    <!-- AI 设置卡片 -->
    <section class="card" aria-label="AI 总结与提取设置">
      <div class="card-header">
        <h2 class="card-title">AI 总结与信息提取</h2>
        <p class="card-subtitle">
          接入任意 OpenAI 兼容接口，用于邮件总结、待办与关键信息提取及 AI 翻译
        </p>
      </div>

      <div class="setting-row setting-row--divider">
        <div class="setting-info">
          <div class="setting-name">启用 AI 功能</div>
          <div class="setting-desc">开启后在邮件阅读页显示「AI 总结」入口</div>
        </div>
        <SSwitch v-model="aiEnabled" label="启用 AI 功能" data-testid="ai-enabled-switch" />
      </div>

      <div class="card-body">
        <div class="field-grid-2">
          <SInput
            id="settings-ai-baseurl"
            v-model="aiBaseUrl"
            label="API Base URL"
            placeholder="https://api.openai.com/v1"
            data-testid="ai-baseurl-input"
          />
          <SInput
            id="settings-ai-model"
            v-model="aiModel"
            label="模型名称 (Model)"
            placeholder="gpt-4o-mini"
            data-testid="ai-model-input"
          />
        </div>

        <!-- AI API Key 写只读状态 -->
        <div class="field-block">
          <div class="field-label-row">
            <span class="field-label">API Key</span>
            <SBadge v-if="aiApiKeySet && aiKeyAction !== 'clear'" variant="success">
              已设置
            </SBadge>
          </div>

          <div
            v-if="aiApiKeySet && aiKeyAction === 'keep'"
            class="key-status-bar"
            data-testid="ai-key-status"
          >
            <span class="key-status-text">密钥已安全保存（保存时留空即保持不变）</span>
            <div class="key-status-actions">
              <SButton
                variant="secondary"
                size="sm"
                data-testid="ai-key-replace-btn"
                @click="aiKeyAction = 'replace'"
              >
                替换
              </SButton>
              <SButton
                variant="ghost"
                size="sm"
                data-testid="ai-key-clear-btn"
                @click="aiKeyAction = 'clear'"
              >
                清除
              </SButton>
            </div>
          </div>

          <div
            v-else-if="aiKeyAction === 'clear'"
            class="key-status-bar key-status-bar--warn"
            data-testid="ai-key-clearing"
          >
            <span class="key-status-text">保存后将清除已配置的 AI API Key</span>
            <SButton variant="ghost" size="sm" @click="aiKeyAction = 'keep'">撤销</SButton>
          </div>

          <div v-else class="key-input-wrap">
            <SPasswordInput
              id="settings-ai-apikey"
              v-model="aiApiKeyInput"
              label=""
              placeholder="输入 OpenAI 兼容 API Key"
              autocomplete="off"
              data-testid="ai-key-input"
            />
            <SButton
              v-if="aiApiKeySet"
              variant="ghost"
              size="sm"
              @click="
                aiKeyAction = 'keep';
                aiApiKeyInput = '';
              "
            >
              取消替换
            </SButton>
          </div>
        </div>

        <div class="setting-row-inline">
          <div class="setting-info">
            <div class="setting-name">允许访问内网 / 本地地址</div>
            <div class="setting-desc">仅在使用局域网 Ollama / vLLM 等本地模型服务时开启</div>
          </div>
          <SSwitch
            v-model="aiAllowPrivateNetwork"
            label="允许访问内网或本地地址"
            data-testid="ai-private-network-switch"
          />
        </div>

        <div
          v-if="aiAllowPrivateNetwork"
          class="risk-banner"
          role="note"
          data-testid="ai-private-network-warning"
        >
          <SIcon name="alert" :size="15" />
          <span>
            安全提示：允许访问内网地址可能带来 SSRF 风险，请确保 Base URL 指向受信任的本地推理服务。
          </span>
        </div>

        <div class="field-grid-2">
          <label class="field-block">
            <span class="field-label">请求超时（秒）</span>
            <input
              v-model.number="aiTimeout"
              type="number"
              min="5"
              max="180"
              class="setting-number"
              aria-label="AI 请求超时秒数"
            />
          </label>
        </div>

        <div
          v-if="testResult"
          :class="['test-banner', testResult.ok ? 'test-banner--ok' : 'test-banner--err']"
          role="status"
          data-testid="ai-test-result"
        >
          <SIcon :name="testResult.ok ? 'check' : 'alert'" :size="15" />
          <span v-if="testResult.ok">
            连接成功 · 模型 {{ testResult.model }} · 耗时 {{ testResult.latencyMs }} ms
          </span>
          <span v-else>
            连接失败：{{
              mapAITranslateError(testResult.error?.code, testResult.error?.message || '未知错误')
            }}
          </span>
        </div>

        <div class="form-footer">
          <SButton
            variant="secondary"
            size="sm"
            :loading="testingAI"
            data-testid="test-ai-btn"
            @click="handleTestAI"
          >
            测试连接
          </SButton>
          <SButton
            variant="primary"
            size="sm"
            :loading="savingAI"
            data-testid="save-ai-btn"
            @click="handleSaveAI"
          >
            保存 AI 设置
          </SButton>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.trans-ai-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.card {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.card-header {
  padding: 18px 20px 14px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.card-title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--weight-semibold);
}

.card-subtitle {
  margin: 4px 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.card-body {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.setting-row {
  padding: 14px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.setting-row--divider {
  border-bottom: 1px solid var(--color-border-subtle);
}

.setting-row-inline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
}

.setting-info {
  flex: 1;
  min-width: 200px;
}

.setting-name {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
}

.setting-desc {
  margin-top: 2px;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.field-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.field-label {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-secondary);
}

.field-desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.engine-checkboxes {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 16px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
}

.engine-check-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  cursor: pointer;
}

.engine-check-item input[type='checkbox'] {
  width: 16px;
  height: 16px;
  accent-color: var(--color-brand);
}

.field-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.field-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.setting-select,
.setting-number {
  height: 36px;
  padding: 0 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.key-status-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 8px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-default);
}

.key-status-bar--warn {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

.key-status-text {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.key-status-bar--warn .key-status-text {
  color: var(--color-warning-text);
}

.key-status-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.key-input-wrap {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}

.key-input-wrap > :first-child {
  flex: 1;
}

.risk-banner {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.test-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
}

.test-banner--ok {
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
}

.test-banner--err {
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
}

.form-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding-top: 4px;
}

@media (max-width: 767px) {
  .field-grid-2,
  .field-grid-3 {
    grid-template-columns: 1fr;
  }
}
</style>
