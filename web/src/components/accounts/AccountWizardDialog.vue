<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import {
  accountsApi,
  ApiError,
  providersApi,
  type AccountInput,
  type Provider,
  type Security,
  type TestResult,
} from '@/api/client';
import { SButton, SDialog, SIcon, SInput, SPasswordInput, SSelect } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { ACCOUNT_COLOR_PALETTE, useAccountsStore } from '@/stores/accounts';
import { useOAuthStore } from '@/stores/oauth';
import { useToastStore } from '@/stores/toast';
import { buildOAuthStartUrl } from '@/utils/oauth';

const props = defineProps<{
  open: boolean;
}>();

const emit = defineEmits<{
  close: [];
  created: [];
}>();

const router = useRouter();
const accountsStore = useAccountsStore();
const oauthStore = useOAuthStore();
const toastStore = useToastStore();

const securityOptions = [
  { label: 'SSL / TLS', value: 'tls' },
  { label: 'STARTTLS', value: 'starttls' },
  { label: '无加密', value: 'none' },
];

const form = reactive({
  email: '',
  label: '',
  displayName: '',
  username: '',
  password: '',
  color: ACCOUNT_COLOR_PALETTE[0] as string,
  providerId: null as string | null,
  imapHost: '',
  imapPort: '993',
  imapSecurity: 'tls' as Security,
  imapSkipTls: false,
  smtpHost: '',
  smtpPort: '465',
  smtpSecurity: 'tls' as Security,
  smtpSkipTls: false,
});

const detectedProvider = ref<Provider | null>(null);
const detectMessage = ref('');
const detecting = ref(false);
const showAdvanced = ref(false);
const testing = ref(false);
const saving = ref(false);
const testResult = ref<TestResult | null>(null);
const generalError = ref('');

const oauthProvider = computed<'gmail' | 'outlook' | null>(() => {
  const p = detectedProvider.value;
  if (!p) return null;
  if (p.oauthProvider === 'gmail' || p.id === 'gmail') return 'gmail';
  if (p.oauthProvider === 'outlook' || p.id === 'outlook') return 'outlook';
  return null;
});

const isOAuthOnly = computed(() => {
  const p = detectedProvider.value;
  if (!p) return false;
  if (p.id === 'outlook') return true;
  const authTypes = p.authTypes ?? [];
  return authTypes.length > 0 && !authTypes.includes('password');
});

const isOAuthConfigured = computed(() => {
  if (oauthProvider.value === 'gmail') return oauthStore.config.gmail;
  if (oauthProvider.value === 'outlook') return oauthStore.config.outlook;
  return false;
});

function startOAuth(provider: 'gmail' | 'outlook'): void {
  // 必须使用顶层整页跳转，不能用 fetch
  window.location.assign(buildOAuthStartUrl(provider));
}

function goToOAuthSettings(provider: 'gmail' | 'outlook'): void {
  emit('close');
  void router.push({ path: '/settings', query: { provider }, hash: '#oauth' });
}

async function loadOAuthConfig(): Promise<void> {
  await oauthStore.fetchConfig(true);
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      resetForm();
      void loadOAuthConfig();
    }
  },
);

function resetForm(): void {
  form.email = '';
  form.label = '';
  form.displayName = '';
  form.username = '';
  form.password = '';
  form.color = ACCOUNT_COLOR_PALETTE[accountsStore.items.length % ACCOUNT_COLOR_PALETTE.length];
  form.providerId = null;
  form.imapHost = '';
  form.imapPort = '993';
  form.imapSecurity = 'tls';
  form.imapSkipTls = false;
  form.smtpHost = '';
  form.smtpPort = '465';
  form.smtpSecurity = 'tls';
  form.smtpSkipTls = false;
  detectedProvider.value = null;
  detectMessage.value = '';
  showAdvanced.value = false;
  testResult.value = null;
  generalError.value = '';
}

async function detectProvider(): Promise<void> {
  const email = form.email.trim();
  if (!email || !email.includes('@')) return;
  detecting.value = true;
  detectMessage.value = '';
  generalError.value = '';
  try {
    const res = await providersApi.detect(email);
    detectedProvider.value = res.provider ?? null;
    form.providerId = res.provider?.id ?? null;
    if (res.imap) {
      form.imapHost = res.imap.host;
      form.imapPort = String(res.imap.port);
      form.imapSecurity = res.imap.security;
    }
    if (res.smtp) {
      form.smtpHost = res.smtp.host;
      form.smtpPort = String(res.smtp.port);
      form.smtpSecurity = res.smtp.security;
    }
    if (!form.label) {
      form.label = res.provider?.name ?? email;
    }
    if (res.provider) {
      detectMessage.value = messages.accounts.detectedProvider(
        res.provider.name ?? res.provider.id ?? '',
      );
    } else {
      detectMessage.value = messages.accounts.customProvider;
      showAdvanced.value = true;
    }
  } catch (err) {
    generalError.value = err instanceof ApiError ? err.message : messages.common.unknownError;
  } finally {
    detecting.value = false;
  }
}

function buildPayload(): AccountInput {
  return {
    email: form.email.trim(),
    label: form.label.trim() || form.email.trim(),
    displayName: form.displayName.trim() || undefined,
    username: form.username.trim() || form.email.trim(),
    password: form.password,
    color: /^#[0-9a-fA-F]{6}$/.test(form.color.trim())
      ? form.color.trim()
      : ACCOUNT_COLOR_PALETTE[0],
    providerId: form.providerId,
    authType: isOAuthOnly.value ? 'oauth2' : 'password',
    imap: {
      host: form.imapHost.trim(),
      port: Number(form.imapPort) || 993,
      security: form.imapSecurity,
      skipTlsVerify: form.imapSkipTls,
    },
    smtp: {
      host: form.smtpHost.trim(),
      port: Number(form.smtpPort) || 465,
      security: form.smtpSecurity,
      skipTlsVerify: form.smtpSkipTls,
    },
  };
}

async function handleTest(): Promise<void> {
  if (isOAuthOnly.value) return;
  testing.value = true;
  testResult.value = null;
  generalError.value = '';
  try {
    testResult.value = await accountsApi.test(buildPayload());
  } catch (err) {
    if (err instanceof ApiError && err.testResult) {
      testResult.value = err.testResult;
      showAdvanced.value = true;
    } else {
      generalError.value = err instanceof ApiError ? err.message : messages.common.unknownError;
    }
  } finally {
    testing.value = false;
  }
}

async function handleSave(): Promise<void> {
  if (isOAuthOnly.value) return;
  saving.value = true;
  generalError.value = '';
  testResult.value = null;
  try {
    await accountsStore.createAccount(buildPayload());
    toastStore.show(messages.accounts.createdSuccess, 'success');
    emit('created');
    emit('close');
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.status === 422 && err.testResult) {
        testResult.value = err.testResult;
        showAdvanced.value = true;
      }
      generalError.value = err.message;
    } else {
      generalError.value = messages.common.unknownError;
    }
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <SDialog :open="open" :title="messages.accounts.wizardTitle" @close="emit('close')">
    <form class="wizard-form" @submit.prevent="handleSave">
      <div class="email-row">
        <div class="email-row__input">
          <SInput
            id="wizard-email"
            v-model="form.email"
            type="email"
            :label="messages.accounts.emailLabel"
            :placeholder="messages.accounts.emailPlaceholder"
            mono
            required
            @blur="detectProvider"
          />
        </div>
        <SButton
          type="button"
          variant="secondary"
          class="email-row__btn"
          :loading="detecting"
          @click="detectProvider"
        >
          {{ detecting ? messages.accounts.detecting : messages.accounts.detectBtn }}
        </SButton>
      </div>

      <div v-if="detectMessage" class="info-box">
        <div>{{ detectMessage }}</div>
        <div v-if="detectedProvider?.helpText" class="info-box__sub">
          {{ detectedProvider.helpText }}
        </div>
        <a
          v-if="detectedProvider?.helpUrl"
          :href="detectedProvider.helpUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="info-box__link"
        >
          {{ messages.accounts.helpLinkText }}
        </a>
      </div>

      <!-- Outlook（仅 OAuth） -->
      <div v-if="isOAuthOnly" class="oauth-card">
        <template v-if="oauthProvider === 'outlook' && isOAuthConfigured">
          <p class="oauth-card__desc">
            Microsoft / Outlook 邮箱需通过 OAuth 2.0 授权接入，点击下方按钮将跳转至 Microsoft
            登录页完成授权。
          </p>
          <SButton
            type="button"
            variant="primary"
            data-testid="oauth-outlook-btn"
            @click="startOAuth('outlook')"
          >
            使用 Microsoft 授权
          </SButton>
        </template>
        <div v-else class="warn-box warn-box--action" role="alert">
          <div class="warn-box__text">
            <SIcon name="alert" :size="16" />
            <span>尚未配置 Microsoft OAuth 应用</span>
          </div>
          <SButton
            type="button"
            variant="secondary"
            size="sm"
            data-testid="goto-oauth-settings-outlook"
            @click="goToOAuthSettings('outlook')"
          >
            去设置
          </SButton>
        </div>
      </div>

      <template v-else>
        <!-- Gmail 场景：保留应用专用密码作为默认方式，同时支持 Google OAuth 或跳转配置 -->
        <div v-if="oauthProvider === 'gmail'" class="oauth-card">
          <div class="oauth-card__head">
            <strong>连接方式</strong>
            <span class="oauth-card__tag">默认：应用专用密码</span>
          </div>
          <p class="oauth-card__desc">
            个人长期使用推荐在 Google
            账户开启两步验证后生成「应用专用密码」填入下方密码框（稳定且不会在测试期 7 天失效）。
          </p>
          <div v-if="isOAuthConfigured" class="oauth-card__alt">
            <SButton
              type="button"
              variant="secondary"
              size="sm"
              data-testid="oauth-gmail-btn"
              @click="startOAuth('gmail')"
            >
              使用 Google 授权
            </SButton>
            <span class="oauth-card__hint">或直接跳转到 Google 页面 OAuth 授权</span>
          </div>
          <div v-else class="oauth-card__alt">
            <span class="oauth-card__hint">尚未配置 Google OAuth 应用</span>
            <SButton
              type="button"
              variant="ghost"
              size="sm"
              data-testid="goto-oauth-settings-gmail"
              @click="goToOAuthSettings('gmail')"
            >
              去设置
            </SButton>
          </div>
        </div>
        <div class="two-col">
          <SInput
            id="wizard-label"
            v-model="form.label"
            :label="messages.accounts.labelField"
            placeholder="例如：工作邮箱"
          />
          <SInput
            id="wizard-display-name"
            v-model="form.displayName"
            :label="messages.accounts.displayNameField"
            placeholder="例如：林晨"
          />
        </div>

        <SPasswordInput
          id="wizard-password"
          v-model="form.password"
          :label="messages.accounts.passwordField"
          placeholder="请输入密码或客户端授权码"
          autocomplete="new-password"
          required
        />

        <!-- 颜色选择 -->
        <div class="color-field">
          <span class="field-title">{{ messages.accounts.colorField }}</span>
          <div class="color-row">
            <button
              v-for="c in ACCOUNT_COLOR_PALETTE"
              :key="c"
              type="button"
              :aria-label="c"
              :class="['color-swatch', { 'is-active': form.color.toUpperCase() === c }]"
              :style="{ background: c }"
              @click="form.color = c"
            />
            <input
              v-model="form.color"
              class="custom-color-input mono"
              :placeholder="messages.accounts.customColorPlaceholder"
              maxlength="7"
              aria-label="自定义十六进制颜色"
            />
          </div>
        </div>

        <!-- 高级设置 -->
        <div class="advanced-section">
          <button type="button" class="advanced-toggle" @click="showAdvanced = !showAdvanced">
            <span>{{ messages.accounts.advancedToggle }}</span>
            <span>{{ showAdvanced ? '收起 ▲' : '展开 ▼' }}</span>
          </button>

          <div v-if="showAdvanced" class="advanced-body">
            <SInput
              id="wizard-username"
              v-model="form.username"
              :label="messages.accounts.usernameField"
              placeholder="留空默认使用邮箱地址"
              mono
            />

            <div class="server-card">
              <div class="server-card__title">{{ messages.accounts.imapSection }}</div>
              <div class="server-grid">
                <SInput
                  id="wizard-imap-host"
                  v-model="form.imapHost"
                  :placeholder="messages.accounts.hostPlaceholder"
                  mono
                  required
                />
                <SInput
                  id="wizard-imap-port"
                  v-model="form.imapPort"
                  type="number"
                  :placeholder="messages.accounts.portPlaceholder"
                  mono
                  required
                />
                <SSelect
                  id="wizard-imap-security"
                  v-model="form.imapSecurity"
                  :options="securityOptions"
                />
              </div>
              <label class="checkbox-row">
                <input v-model="form.imapSkipTls" type="checkbox" />
                <span>{{ messages.accounts.skipTlsLabel }}</span>
              </label>
              <p v-if="testResult?.imap && !testResult.imap.ok" class="field-err" role="alert">
                {{ messages.accounts.imapFail }}：{{
                  testResult.imap.error || testResult.imap.code
                }}
              </p>
            </div>

            <div class="server-card">
              <div class="server-card__title">{{ messages.accounts.smtpSection }}</div>
              <div class="server-grid">
                <SInput
                  id="wizard-smtp-host"
                  v-model="form.smtpHost"
                  :placeholder="messages.accounts.hostPlaceholder"
                  mono
                  required
                />
                <SInput
                  id="wizard-smtp-port"
                  v-model="form.smtpPort"
                  type="number"
                  :placeholder="messages.accounts.portPlaceholder"
                  mono
                  required
                />
                <SSelect
                  id="wizard-smtp-security"
                  v-model="form.smtpSecurity"
                  :options="securityOptions"
                />
              </div>
              <label class="checkbox-row">
                <input v-model="form.smtpSkipTls" type="checkbox" />
                <span>{{ messages.accounts.skipTlsLabel }}</span>
              </label>
              <p v-if="testResult?.smtp && !testResult.smtp.ok" class="field-err" role="alert">
                {{ messages.accounts.smtpFail }}：{{
                  testResult.smtp.error || testResult.smtp.code
                }}
              </p>
            </div>

            <div v-if="form.imapSkipTls || form.smtpSkipTls" class="warn-box">
              <SIcon name="alert" :size="16" />
              <span>{{ messages.accounts.skipTlsWarning }}</span>
            </div>
          </div>
        </div>

        <!-- 连通性测试结果摘要 -->
        <div v-if="testResult" class="test-grid">
          <div :class="['test-item', testResult.imap?.ok ? 'is-ok' : 'is-fail']">
            <strong>{{
              testResult.imap?.ok
                ? `✓ ${messages.accounts.imapOk}`
                : `✕ ${messages.accounts.imapFail}`
            }}</strong>
            <div v-if="testResult.imap?.error" class="test-item__err">
              {{ testResult.imap.error }}
            </div>
          </div>
          <div :class="['test-item', testResult.smtp?.ok ? 'is-ok' : 'is-fail']">
            <strong>{{
              testResult.smtp?.ok
                ? `✓ ${messages.accounts.smtpOk}`
                : `✕ ${messages.accounts.smtpFail}`
            }}</strong>
            <div v-if="testResult.smtp?.error" class="test-item__err">
              {{ testResult.smtp.error }}
            </div>
          </div>
        </div>
      </template>

      <div v-if="generalError" class="err-box" role="alert">
        <SIcon name="alert" :size="16" />
        <span>{{ generalError }}</span>
      </div>

      <div class="wizard-actions">
        <SButton type="button" variant="ghost" @click="emit('close')">
          {{ messages.common.cancel }}
        </SButton>
        <SButton
          type="button"
          variant="secondary"
          :disabled="isOAuthOnly || !form.email || !form.imapHost"
          :loading="testing"
          @click="handleTest"
        >
          {{ testing ? messages.accounts.testingBtn : messages.accounts.testBtn }}
        </SButton>
        <SButton type="submit" variant="primary" :disabled="isOAuthOnly" :loading="saving">
          {{ saving ? messages.accounts.savingBtn : messages.accounts.saveBtn }}
        </SButton>
      </div>
    </form>
  </SDialog>
</template>

<style scoped>
.wizard-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.wizard-form > * {
  flex-shrink: 0;
}

.oauth-card {
  padding: 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-default);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.oauth-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: var(--text-sm);
}

.oauth-card__tag {
  font-size: var(--text-xs);
  color: var(--color-brand-text);
  background: var(--color-brand-soft);
  padding: 2px 8px;
  border-radius: var(--radius-full);
}

.oauth-card__desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: var(--leading-normal);
}

.oauth-card__alt {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.oauth-card__hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.email-row {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}

.email-row__input {
  flex: 1;
  min-width: 0;
}

.email-row__btn {
  height: 40px;
}

.two-col {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.info-box {
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-info-soft);
  border: 1px solid var(--color-info-border);
  color: var(--color-info-text);
  font-size: var(--text-xs);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.info-box__sub {
  color: var(--color-text-secondary);
}

.info-box__link {
  font-weight: var(--weight-medium);
}

.warn-box {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
}

.warn-box--action {
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
}

.warn-box__text {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.err-box {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.color-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-title {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
}

.color-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.color-swatch {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  border: 2px solid transparent;
}

.color-swatch.is-active {
  box-shadow:
    0 0 0 2px var(--color-bg-surface),
    0 0 0 4px var(--color-brand);
}

.custom-color-input {
  width: 92px;
  height: 30px;
  padding: 0 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  font-size: var(--text-xs);
}

.advanced-section {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  flex-shrink: 0;
}

.advanced-toggle {
  width: 100%;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
  color: var(--color-text-secondary);
}

.advanced-body {
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.server-card {
  padding: 10px;
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.server-card__title {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-secondary);
}

.server-grid {
  display: grid;
  grid-template-columns: 2fr 1fr 1fr;
  gap: 8px;
}

.checkbox-row {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.field-err {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-danger-text);
}

.test-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.test-item {
  padding: 10px;
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  border: 1px solid transparent;
}

.test-item.is-ok {
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
  color: var(--color-success-text);
}

.test-item.is-fail {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
}

.test-item__err {
  margin-top: 4px;
}

.wizard-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--color-border-subtle);
  flex-wrap: wrap;
}

@media (max-width: 767px) {
  .two-col,
  .server-grid,
  .test-grid {
    grid-template-columns: 1fr;
  }
  .email-row {
    flex-direction: column;
    align-items: stretch;
  }
  .advanced-toggle {
    min-height: var(--touch-target);
  }
}
</style>
